# OCI and Docker registry

Status: built, R-OCI-038 (the upstream catalogue and the delivery rules of a remote, [remote-curation.md](../remote-curation.md)) among it; phase T-16, FULL.md block B F4:
local, remote (modes `pullThrough` and `mirror`) and virtual repositories for container images and other OCI content, Docker CLI and
Podman as tested clients; what stays is in [Deferred](#deferred) and in [What this does not cover](#what-this-does-not-cover).
The part [Model artifacts](#model-artifacts) (FULL.md block L4) is built: Docker models, ModelPacks, KitOps ModelKits and ORAS
artifacts known as what they are, a model's facts, files and clients, and its layers up to 150 GiB. The part
[F4's rest and F5](#f4s-rest-and-f5) (R-OCI-053 to R-OCI-060: build caches, WebAssembly, attachment tags, foreign layers, exposure rules,
a tag's earlier images, copying an image, and Helm charts as OCI artifacts) is built.

This page specifies how Quader serves container images: the OCI distribution API under `/v2/` for local, remote and virtual
repositories of the format `oci`, which serves Docker image manifests and OCI manifests alike; the registry's token service and
how it maps onto Quader tokens and permissions; blob uploads over several requests and replicas; manifests, image indexes and
multi-platform images; tags, digests and the referrers API; deletion and the collection of unreferenced blobs; proxying Docker
Hub and other registries, in both modes of a remote repository; what a mirror of a registry discovers and keeps; virtual
resolution of image names; the bound host of a Docker Engine mirror; the limits on untrusted content; operation on
interchangeable replicas; and the test suites. Mechanisms shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, virtual resolution, remote request path, mirror engine, bounds, throttling | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-001 to R-REPO-060) |
| Items, blobs, the upload pipeline, multi-request upload sessions, garbage collection, quotas | [storage.md](../storage.md) (R-STOR-003 to R-STOR-011, R-STOR-024, R-STOR-039) |
| Credential sources, token types, challenges, anonymous access | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002, R-AUTH-022, R-AUTH-023, R-AUTH-037) |
| Actions, evaluation, ownership, populate rules, virtual gate | [authorization.md](../authorization.md) (R-AUTHZ-005 to R-AUTHZ-009, R-AUTHZ-015, R-AUTHZ-016, R-AUTHZ-018) |
| Format contract, listeners, routes, the `/v2/` reservation, untrusted input, jobs | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-009, R-ARCH-016, R-ARCH-021, R-ARCH-028) |
| Endpoints, host-root bindings | [endpoints.md](../endpoints.md) (R-EP-005 to R-EP-007) |
| Edge routing of `/v2` to the role `packages`, proxy requirements | [ha-and-helm.md](../ha-and-helm.md) (R-HA-037, R-HA-039, R-HA-041) |

Covers: [formats/docker.md](../../features/formats/docker.md) (`PKG-DOCKER-*`) and [formats/oci.md](../../features/formats/oci.md)
(`PKG-OCI-*`); the section [Catalog coverage](#catalog-coverage) lists every entry of both pages with what this phase builds,
what stays in FULL.md F4 and what is not offered.

External references, normative wherever this page does not say otherwise:
[OCI distribution specification v1.1.1](https://github.com/opencontainers/distribution-spec/blob/v1.1.1/spec.md),
[OCI image specification v1.1](https://github.com/opencontainers/image-spec/blob/v1.1.1/spec.md),
[Docker image manifest v2, schema 2](https://distribution.github.io/distribution/spec/manifest-v2-2/),
[Docker registry token authentication](https://distribution.github.io/distribution/spec/auth/token/) and its
[scope grammar](https://distribution.github.io/distribution/spec/auth/scope/).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<base>` | Quader's public base URL of the endpoint the request arrived on; `https://quader.example.com` in examples (# example) |
| `<host>` | the host (and port) of `<base>`: `quader.example.com` (# example) |
| `<name>` | an image name in the OCI grammar, below the repository: `library/nginx`, `app` (# example) |
| `<ref>` | a tag or a digest |
| `$TOKEN` | a Quader token (`qdr_pat_…`, `qdr_sat_…` or `qdr_cit_…`, INV-8) |

Project and repository keys used in examples (# example): the project `web` with `docker-local` (local), `docker-hub` (remote of
Docker Hub, mode `pullThrough`), `docker-hub-mirror` (remote of Docker Hub, mode `mirror`) and `docker` (virtual over
`docker-local` and `docker-hub`, deploy target `docker-local`). An image reference therefore reads
`quader.example.com/web/docker/library/nginx:1.29`: registry host, project key, repository key, image name, tag.

Priorities: every requirement below is **P1** (block B of the roadmap) unless it says otherwise; what this phase leaves to F4 is
in [Deferred](#deferred).

## Requirements

### R-OCI-001 · The format `oci`, its classes and the registry address
Priority: **P1** · Covers: PKG-DOCKER-001, PKG-DOCKER-004, PKG-DOCKER-005, PKG-DOCKER-006, PKG-DOCKER-016, PKG-OCI-001, PKG-OCI-005

Quader MUST offer the format `oci` for all three repository classes of INV-5. One format serves Docker images (Docker image
manifest v2 schema 2 and the Docker manifest list) and OCI content (image manifests, image indexes and artifacts of any type);
there is no separate Docker format and no per-repository protocol version: every repository speaks the OCI distribution API,
which is a superset of the Docker registry HTTP API V2 (Q-OCI-1).

Format registration (R-REPO-003): name `oci`, display name `OCI (Docker)`; classes `local`, `remote`, `virtual`; protocol
base path template `/v2/{project}/{key}/` (the registry root of R-ARCH-005, Q-OCI-4); upstream presets ([R-REPO-062](../repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format)) Docker Hub
(`docker-hub`, `https://registry-1.docker.io/`, the default, with `auth.docker.io` receiving the credential), Quay (`quay`,
`https://quay.io/`), GitHub (ghcr.io) (`ghcr`, `https://ghcr.io/`) and GitLab (`gitlab`, `https://registry.gitlab.com/`, with
`gitlab.com` receiving the credential), the hosts of R-OCI-021; default metadata period 300 s and not-found period
300 s (R-OCI-022); pattern subject `name` (the image name, R-REPO-005); priority members, pin rules and namespace claims
supported; package name = image name; package version = tag (R-STOR-039), decided as its image on the tags list's path
([authorization.md](../authorization.md) Q-AUTHZ-255: a path pattern below `<name>/_tags/`, `_manifests/` or `_blobs/` is refused
at the save);
package-document path `<name>/_taglist` (R-OCI-024); `VerifyAnnouncedDigests: true`, because every artifact is addressed by its SHA-256 (R-REPO-041).

**Address.** Docker and OCI clients fix the API at `/v2/` on the root of a host (R-HA-041). The repository is named by the
first two path segments after `/v2/`, the project key and the repository key, exactly as below `/api/<format>/`
(R-REPO-002, Q-HA-4); the rest of the path is the image name followed by the operation:

| Request | Meaning |
|---|---|
| `GET /v2/web/docker/library/nginx/manifests/1.29` | Repository `web/docker`, image `library/nginx`, tag `1.29` |
| `GET /v2/web/docker-local/app/blobs/sha256:<hex>` | Repository `web/docker-local`, image `app`, a blob |
| `GET /v2/web/docker-local/team/app/tags/list` | Repository `web/docker-local`, image `team/app`, its tags |

- An image reference is `<host>/<projectKey>/<repoKey>/<name>[:<tag>|@<digest>]`. One `docker login <host>` covers every
  repository of every project on that host, because they share one host.
- On a host whose root is bound to one repository (R-EP-006), `/v2/<name>/…` addresses that repository (R-OCI-029).
- Subdomain and port addressing per repository are not offered: an endpoint with its own listener and a host-root binding
  gives the port form where it is needed (R-EP-006, R-EP-007), and a host label cannot carry project and key
  ([endpoints.md](../endpoints.md) Q-EP-76).
- The repository-less routes below `/v2/` (`/v2/`, `/v2/_catalog`, `/v2/_token`) belong to the core, not to a repository
  (R-OCI-003). A path below `/v2/` with fewer than three segments after `/v2/`, or whose project or repository segment does
  not name a readable repository of the format, answers 404 with code `NAME_UNKNOWN`, the same for a project or repository
  that does not exist and one the caller cannot see (R-AUTHZ-016).
- A path with an empty segment or a `.` or `..` segment below `/v2/` (`a//b`, `a/../b`) answers 400 `NAME_INVALID` before the
  decision point is asked, in the registry's shape and not with the router's redirect; the repository segments themselves are
  matched on the escaped path, so a `%` in a project or repository key names no repository (404 `NAME_UNKNOWN`).
- Raw file access (`/files/<projectKey>/<repoKey>/<path>`, INV-6) reads the storage layout of R-OCI-007; a raw deploy into an
  OCI repository answers 409, as for every format that is not served at `/files/` ([architecture.md](../architecture.md)
  Q-ARCH-223, the NuGet case is Q-NUGET-13), so manifests and tags are only written through the protocol. A raw delete runs the
  cascade and the refusals of R-OCI-018.

Acceptance criteria:

- `curl -s <base>/api/v1/formats | jq '.[] | select(.name=="oci")'` lists the classes `local`, `remote`, `virtual`, the
  protocol base path `/v2/{project}/{key}/` and the four upstream presets above, `docker-hub` the default.
- `docker push quader.example.com/web/docker-local/app:1` followed by `docker pull quader.example.com/web/docker/app:1` on
  another machine succeeds.
- `GET /v2/web/nope/app/manifests/1`, `GET /v2/nope/docker-local/app/manifests/1` and `GET /v2/web/docker-local` each answer
  404 with an OCI error body whose code is `NAME_UNKNOWN`.
- `curl -X PUT --data-binary @m.json <base>/files/web/docker-local/app/_tags/1` answers 409 and stores nothing.

### R-OCI-002 · Keys, image names, tags and digests
Priority: **P1** · Covers: PKG-DOCKER-002, PKG-DOCKER-026, PKG-OCI-001

- **Keys.** A project key and a repository key are path components of every image reference, so both MUST be valid OCI name
  components. INV-5 and R-AUTHZ-026 are tightened for every format (Q-OCI-3): a repository key matches
  `^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$` with 2 to 64 characters, a project key `^[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$` with 2
  to 32 characters. The rules "no `..`" and "no trailing `.`" of R-REPO-002 follow from the grammar.
- **Image names** match the component grammar of the distribution specification,
  `[a-z0-9]+((\.|_|__|-+)[a-z0-9]+)*(\/[a-z0-9]+((\.|_|__|-+)[a-z0-9]+)*)*`. The whole name as a client sends it,
  `<projectKey>/<repoKey>/<name>`, is at most 255 bytes, the bound many clients apply to host and name together. A name
  outside the grammar or the bound answers 400 `NAME_INVALID`. Upper-case letters are refused, never folded.
- **Tags** match `[a-zA-Z0-9_][a-zA-Z0-9._-]{0,127}`; another tag answers 400 `TAG_INVALID` on push and 404
  `MANIFEST_UNKNOWN` on pull. Tags are case-sensitive.
- **Digests** are `sha256:` followed by 64 lower-case hex digits (Q-OCI-9). Any other algorithm, an upper-case hex digit or a
  wrong length answers 400 `DIGEST_INVALID`, and `?digest-algorithm=` with another value than `sha256` answers 400
  `UNSUPPORTED`.
- Names, tags and digests are validated on the escaped path before any lookup; `%` in a name answers 400 `NAME_INVALID`.

Acceptance criteria:

- Creating repositories with the keys `docker-`, `a.-b`, `a._b` and `a___b` answers 422 `key`; `docker-local`,
  `docker.hub` and `a__b` are accepted; a project key `web-` answers 422 `key` (unit tests of both grammars against
  the distribution specification's regular expression).
- `PUT /v2/web/docker-local/App/manifests/1` answers 400 `NAME_INVALID`; a name that makes the whole name 256 bytes long
  answers 400 `NAME_INVALID`; `PUT …/app/manifests/-x` answers 400 `TAG_INVALID`.
- `GET …/app/blobs/sha512:<128 hex>` and `GET …/app/blobs/sha256:<63 hex>` answer 400 `DIGEST_INVALID`.

### R-OCI-003 · The registry root: version check, catalog and token endpoint
Priority: **P1** · Covers: PKG-DOCKER-012, PKG-DOCKER-016, PKG-DOCKER-022

| Route | Answer |
|---|---|
| `GET`, `HEAD /v2/` | 200 with `{}` for a request with a valid credential of any kind, the anonymous registry token included; 401 with the challenge of R-OCI-004 for a request without a credential (Q-OCI-20); 401 `UNAUTHORIZED` for an invalid one |
| `GET /v2/_catalog?n=&last=` | Image names the caller may read (R-OCI-017) |
| `GET`, `POST /v2/_token` | The token service (R-OCI-004, R-OCI-005) |

- Every response below `/v2/` carries `Docker-Distribution-API-Version: registry/2.0`, which Docker clients read to recognise
  a version 2 registry.
- Every error below `/v2/` has the OCI body `{"errors":[{"code":…,"message":…,"detail":…}]}` with the codes of the
  distribution specification (R-OCI-008), including the refusals of the middleware chain (`401` of step 6, `429` of step 7,
  `503 server_busy` of step 4; R-ARCH-005, Q-ARCH-214).
- Everything below `/v2/` is served below two patterns of the router on one handler, `/v2` and `/v2/{rest...}`, which the core
  registers on every endpoint whose surface holds `packages` (R-EP-005) through the enforcement point of the registry tokens' grants
  (Q-OCI-56). The
  dispatcher's handler for it matches the request itself, with the function the enforcement point asks too, and serves the
  route that match names: the three routes of this table through their handlers, every other path through the repository
  routes of the format. They are the only patterns under `/v2/`, and the route-table test of R-ARCH-005 admits exactly these two
  (Q-OCI-4, Q-OCI-100, Q-ARCH-390).
- The version check and the catalog answer `GET` and `HEAD`; another method is 405 `UNSUPPORTED` with `Allow: GET, HEAD`. `/v2`
  without the slash is the version check as well (the second pattern), not a redirect.
- Names starting with `_` cannot be project keys (R-OCI-002), so `_catalog` and `_token` never collide with a repository
  address.

Acceptance criteria:

- `curl -si <base>/v2/` answers 401 with `WWW-Authenticate: Bearer realm="<base>/v2/_token",service="<host>"` and
  `Docker-Distribution-API-Version: registry/2.0`; `curl -si -u x:$TOKEN <base>/v2/` answers 200 with `{}`.
- The route-table test fails on a fixture plug-in that registers `GET /v2/x`, and passes with the OCI format registered.
- `GET /v2/%5Fcatalog` and `GET /v2/_catalog/` answer 404 `NAME_UNKNOWN`; they reach no core route, whatever the router does with
  an escaped literal.
- While some repository is `public` ([authorization.md](../authorization.md) R-AUTHZ-033), `curl -si <base>/v2/` answers the same
  401 from the version check's own handler, and the anonymous registry token of the token service opens it (Q-OCI-20). The
  registry serves no wiki content apart from the blobs; a Helm chart's README is wiki content of the version's page (R-OCI-042,
  [authorization.md](../authorization.md) R-AUTHZ-034), so the format's facts say `Wiki: true` and a repository's settings offer its
  wiki level.

### R-OCI-004 · Authentication challenge and token service
Priority: **P1** · Covers: PKG-DOCKER-011, PKG-DOCKER-012, PKG-DOCKER-015, PKG-DOCKER-052, PKG-OCI-005

The registry uses the token flow of the Docker registry token authentication specification (Q-OCI-5):

1. A request without a credential that needs one, and the version check, answer 401 with
   `WWW-Authenticate: Bearer realm="<base>/v2/_token",service="<host>"`; on a repository route the challenge adds
   `scope="repository:<full name>:<actions>"` naming what the request needs, so the client asks for the right token.
2. The client calls `GET <base>/v2/_token?service=<host>&scope=…` with `Authorization: Basic base64(<user>:<quader token>)`, or
   without credentials for an anonymous token. `POST /v2/_token` with the form fields `grant_type=password`, `username`,
   `password`, `service`, `scope` and `client_id` (the OAuth 2.0 form that containerd tries first) is answered the same way. A
   `POST` carries its credential in the form only: a form without `grant_type` or without `password`, a form that is not
   `application/x-www-form-urlencoded` or larger than 16 KiB, and a `POST` with an `Authorization` header as well answer 400
   `invalid_request`; a `grant_type` other than `password` (`refresh_token` among them) answers 400 `unsupported_grant_type`.
   A `service` other than `<host>` answers 400 `invalid_request`. A 400 of the token service carries the error list of
   R-OCI-008 with the code `UNSUPPORTED` and, in the same object, the members `error` and `error_description` of
   [RFC 6749](https://www.rfc-editor.org/rfc/rfc6749) §5.2 (Q-OCI-52).
3. The token service authenticates the credential through the authentication stage of R-AUTH-001 (the Basic user name is
   recorded and ignored, INV-8): an invalid one answers 401 `UNAUTHORIZED` with `WWW-Authenticate: Basic realm="quader"`;
   none yields the anonymous principal where the endpoint allows anonymous requests (R-AUTH-037, R-EP-010), else 401. The
   chain does not authenticate `/v2/_token`: the token service presents the one credential of the request, the
   `Authorization` header or the form's password, to the stage itself, which applies every rule of R-AUTH-001 and of the
   endpoint to it (Q-OCI-51). A registry token is no credential of the token service, so a registry token cannot renew itself.
   The form's password is a Basic presentation of the Quader token: with `auth.clients.basic.enabled: false` the token service
   refuses it like a `GET` with `Basic`, and no registry client gets a token (Q-OCI-57).
4. It grants per scope entry the actions the caller may perform (R-OCI-006) and answers 200 with
   `{"token": "<registry token>", "access_token": "<the same>", "expires_in": <seconds>, "issued_at": "<RFC 3339>"}`. A
   partial or empty grant is not an error. No refresh token is issued, whatever `offline_token` says, so Docker stores the
   Quader token itself as it does for any registry without refresh tokens. A caller whose budget is spent (the endpoint's class, a
   request figure, a block) gets 429 with `Retry-After` instead ([usage-and-limits.md](../usage-and-limits.md) R-LIM-003).
5. The client repeats the request with `Authorization: Bearer <registry token>`.

- **Direct credentials.** A Quader token is also accepted directly on every `/v2/` route, as `Basic` with any user name or as
  `Bearer` (R-AUTH-001): clients that send credentials up front (`curl -u`, a cloud registry's pass-through repository,
  PKG-DOCKER-052) need no token round trip. The session cookie is not accepted below `/v2/`.
- **Token requests carry the scope grammar** `repository:<full name>:<action>[,<action>…]` (R-OCI-006). Docker sends one
  `scope` per resource; at most 16 entries are read, more answer 400 `invalid_request`.
- **Insufficient scope.** A request whose registry token lacks the action the route needs answers 401 with the challenge of
  step 1 and `error="insufficient_scope"`, so the client fetches a new token. The message names the scope the request needs
  and, for a personal or service-account token that inherits its owner's rights without administrator rights, says that such a
  token acts as a non-administrator also for an administrator owner ([Q-OCI-220](#q-oci-220--the-refusal-of-a-registry-token-names-the-scope-and-tells-a-token-without-administrator-rights-why-an-administrator-is-refused));
  it never depends on whether the repository exists or is readable. A request whose credential allows the action by
  the token but not by the decision point answers 403 `DENIED`, or 404 `NAME_UNKNOWN` where the repository is hidden
  (R-AUTHZ-016).
- **Realm.** The realm is built from the response base URL of the endpoint the request arrived on (R-EP-003), so it is
  reachable under every host the endpoint serves; on a bound host it is that host's own `/v2/_token` (R-EP-007). Through a Bastion it
  is the Bastion's `/v2/_token`, which forwards a token request with a credential to this token service ([bastion.md](../bastion.md#r-bas-051--the-registry-root-at-a-bastion)
  R-BAS-051) and answers an anonymous one with a token of its own that every Bastion drops and this token service never sees
  ([bastion.md](../bastion.md#r-bas-094--what-an-anonymous-request-may-cause-at-the-main-installation) R-BAS-094).
- **Kubernetes** pulls with an image pull secret whose password is a Quader token (PKG-DOCKER-015); the kubelet's container
  runtime follows the same flow.

Acceptance criteria:

- `echo "$TOKEN" | docker login quader.example.com -u ci --password-stdin` succeeds; `podman login` likewise.
- `curl -s "<base>/v2/_token?service=<host>&scope=repository:web/docker-local/app:pull,push" -u x:$TOKEN` for a caller with
  `read` and `deploy` on `web/docker-local` returns a token whose verified grant lists `pull` and `push` for that name; the same
  for a caller with `read` only lists `pull`; with a revoked `$TOKEN` it answers 401.
- Anonymous: with anonymous `read` on `docker-hub`, `docker pull quader.example.com/web/docker-hub/library/alpine:3` without
  login succeeds; `docker push` to `docker-local` without login fails with `unauthorized`.
- `curl -s -X POST <base>/v2/_token -d grant_type=password -d username=x -d password=$TOKEN -d service=<host> -d
  scope=repository:web/docker-local/app:pull` answers 200 with `access_token`.
- `curl -s -o /dev/null -w '%{http_code}' -u x:$TOKEN <base>/v2/web/docker-local/app/manifests/1` answers 200 without a token
  request (direct credential).
- A registry token granted `pull` only, used for `POST …/app/blobs/uploads/`, answers 401 with `error="insufficient_scope"`
  and `scope="repository:web/docker-local/app:push"` in the challenge.

### R-OCI-005 · Registry tokens
Priority: **P1** · Covers: PKG-DOCKER-012

A registry token is a short-lived, self-contained credential that Quader issues and verifies itself (Q-OCI-5). It narrows a
principal's access; it never widens it. Its second kind, the scan token that a worker issues for the image scanning's pull, has
claims and rules of its own (R-OCI-037); every rule of this requirement holds for it unless R-OCI-037 says otherwise. Its third kind,
the Xet token a Hugging Face token route issues for hf_xet's CAS requests, carries the readable claim `x` and one grant entry of `pull`
or `push` (an anonymous one `pull` alone), lives at most 900 s, never past the Quader token it narrows, and is accepted only on a route that declares `Route.XetToken`,
where no other registry token is; below `/v2/` it is refused ([formats/huggingface.md](huggingface.md) R-HF-029,
[Q-HF-69](huggingface.md#q-hf-69--the-xet-access-token-is-a-registry-token-of-its-own-kind); built by FC-17, its `push` by FC-15, in
[xet.go](../../../internal/auth/registrytoken/xet.go)).

- **Content.** Version, the key ID of the key that signed it, the principal (kind and ID; the anonymous principal has no ID),
  the Quader token that authenticated the token request, named by its ID, its type and the SHA-256 of its secret (none for
  anonymous; Q-OCI-50), the endpoint, the issue and expiry times, and the grant: at most 16 entries of qualified repository,
  image name and actions (`pull`, `push`, `delete`), and the catalog entry.
- **Form.** `qdr_rgt_` + base64url(payload) + `.` + base64url(HMAC-SHA-256(key, `qdr_rgt_` + base64url(payload))), at most
  4 KiB, base64url without padding ([RFC 4648](https://www.rfc-editor.org/rfc/rfc4648) §5). The payload is
  `3:<opaque key id>:<readable claims>:<sealed claims>`: the key ID stands before the claims, so the verifier finds the key and checks
  the MAC before it parses anything the client sent (Q-OCI-54). `a`, `exp`, `g`, on a scan or blob token `s`, and on a Xet token `x` are readable; every
  other claim (the endpoint, the principal, the underlying token's ID, type and hash, the issue time) is sealed: a random nonce of 12
  bytes and the AES-256-GCM ciphertext, with the payload before it as additional data, so a caller, and a Bastion it passes through,
  reads nothing of the main installation beyond its own grant and expiry ([bastion.md](../bastion.md)
  [Q-BAS-339](../bastion.md#q-bas-339--a-registry-token-seals-the-claims-that-name-the-main-installation-and-keeps-readable-those-a-bastion-reads),
  [Q-BAS-388](../bastion.md#q-bas-388--the-sealed-part-of-a-registry-token-is-encrypted-under-a-key-of-the-ring-not-a-reference)). The
  opaque key ID is the first 8 bytes, in hexadecimal, of an HMAC of the ring key's ID under its MAC key. A grant that does not fit in
  4 KiB is refused with 400 `invalid_request`, never cut. The token is not a reference token (R-AUTH-022): it is never stored,
  and the scanner pattern of R-AUTH-022 does not match it.
- **Keys.** Derived with HKDF-SHA-256 from each key of the stored-secret key ring (R-ARCH-021) and the installation's incarnation
  ([backup-and-restore.md](../backup-and-restore.md) R-BAK-022):

  | Key | HKDF info |
  |---|---|
  | MAC | `quader registry token v3 <incarnation>` |
  | seal | `quader registry token seal v3 <incarnation>` |

  The active key signs, every key of the ring verifies, so a rotation of the ring needs no new secret and old tokens end with their
  lifetime or with the removal of their key from the ring. A copy restored with the same ring, and the installation after a restore,
  derive other keys and refuse a token of another incarnation at its key ID, before the MAC
  ([Q-OCI-282](#q-oci-282--a-registry-token-is-bound-to-the-installations-incarnation)). A replica reads the incarnation once at
  start-up, as it reads the keyspace; no replica runs across a restore (R-BAK-021). Payload versions 1 and 2 are refused as any
  malformed token ([Q-OCI-283](#q-oci-283--payload-versions-1-and-2-are-refused)).
- **Lifetime.** `oci.token_lifetime` (# default (proposed) `300s`, range 60 s to 3600 s), never beyond the expiry of the token
  that authenticated the request. `expires_in` says it.
- **Verification** happens in the authentication stage (R-AUTH-001) and never touches PostgreSQL on its own: the MAC with the
  named key, the expiry, the endpoint of the request (R-EP-002), and then the state of the token that authenticated the token
  request through the token cache of R-AUTH-023, by the hash the registry token carries (step 2 of R-AUTH-023; revoked,
  expired, owner disabled answer 401 `UNAUTHORIZED`), so a revocation stops its registry tokens within the bound that holds for
  the token itself. The endpoint's token types and bindings (R-EP-010) apply to that token as if it were presented itself. An
  anonymous registry token is accepted while the endpoint and the runtime switch allow anonymous requests (R-AUTH-037).
- **Use.** A request carrying a registry token is a request of its principal with the token's credential scope (R-AUTH-024)
  and the grant as a further ceiling: the route's action on the request's repository and image name must be in the grant
  (R-OCI-004 for the answer otherwise), and then the decision point decides as for every request (R-AUTHZ-015). A grant is
  therefore never a permission of its own. One enforcement point checks the grant in front of every handler below `/v2/`:
  mounting through it is the only way to put a handler there (the route table admits no other `/v2/` pattern, R-ARCH-005),
  and it learns the route of a request from the dispatcher's own match. A registry token on a route without an entry, on an
  address the match cannot read, or on a route whose action no token action maps answers 401 `insufficient_scope` (error
  code `oci_insufficient_scope`), so a route that is not registered fails closed. The version check passes any registry
  token, on `/v2/` itself only. The cache view of a remote repository (`<key>~cache`) is granted and checked under its base
  repository, and the source of a cross-repository mount needs `pull` there, action by action (Q-OCI-56).
- **Lifetime of the claims.** A token whose claims span more than `oci.token_lifetime`, or whose issue time lies more than one
  minute ahead of the verifying replica's clock, is refused like a forged one, so even claims signed with the key ring verify for
  at most the configured lifetime.
- Logs redact the whole value, as for every `Authorization` header (R-AUTH-001); the request log records the principal and the
  ID of the authenticating token.

Acceptance criteria:

- Flipping one character of a registry token, presenting it after its expiry, or presenting it on another endpoint answers 401
  without a database query (integration test with the query counter of R-AUTH-001).
- Revoking the PAT behind a registry token makes the next request with that registry token answer 401 on every replica
  within the bound of R-AUTH-023.
- Removing the caller's `deploy` grant after the token was issued makes the next `PUT …/manifests/…` with that token answer 403
  `DENIED`.
- After a key-ring rotation (new active key, the old one still in the ring), a token signed before the rotation is accepted
  until it expires, and new tokens name the new key ID.
- A token signed under one incarnation is refused under another with the same ring, and a token of payload version 1 or 2 is
  refused though its MAC verifies (`TestR_OCI_005_ARegistryTokenBelongsToOneIncarnationAndPayloadVersion3`).

### R-OCI-006 · Permissions per operation
Priority: **P1** · Covers: PKG-DOCKER-003, PKG-DOCKER-017, PKG-DOCKER-018, PKG-DOCKER-027, PKG-DOCKER-031

The coordinate of every request is the repository, the image name as the package and, for a tag, the tag as the version
(R-AUTHZ-007 rules; this table joins it for the OCI format):

| Client operation | Coordinate | Actions | Token scope action |
|---|---|---|---|
| Version check `/v2/` | none | a valid credential, or none (answered 401) | — |
| Catalog | per repository and name, filtered | `read` | `registry:catalog:*` |
| Manifest or blob `GET`/`HEAD`, tags list, referrers | name (and tag) | `read`; a remote fill also its `cacheFillAction` (R-AUTHZ-008) | `pull` |
| Start, continue, finish, query or cancel a blob upload | name | `deploy` | `push` |
| Mount a blob from another name | target name; source repository and name | `deploy` on the target, `read` on the source | `push` on the target, `pull` on the source |
| Push a manifest by digest, or under a tag that does not exist or already points at the same digest | name, tag | `deploy`; for the first own version of the name in the repository also the shadowing check (R-REPO-048; the same manifest again under a copied tag is none) | `push` |
| Push a manifest under a tag that points at another digest | name, tag | `deploy` and `overwrite`; an attachment tag whose new manifest extends the old, `deploy` (R-OCI-055) | `push` |
| `DELETE` a tag, a manifest or a blob | name | `delete` | `delete` |

- Writes pass the ownership check of R-AUTHZ-018 with the image name as the package, as npm and NuGet do; the repository's
  `packageOwnership` decides. A blob upload, a monolithic upload and a mount ask it without a publish before a body is read, and the `PUT` that finishes a session asks it
  again; a name with no live version is the first version ([Q-OCI-115](#q-oci-115--blob-uploads-and-mounts-ask-the-ownership-rule-without-a-publish-before-a-body-is-read)).
  A session is decided on the package's document path `<name>/_taglist` ([Q-OCI-116](#q-oci-116--a-session-is-decided-on-the-packages-document-path)).
- **How the token service grants.** For each scope entry it runs the coarse check of the route kind on the named repository
  (R-ARCH-008: may the caller do this action for the image, decided on the path of its package document
  `<name>/_taglist` with the name as package, Q-OCI-140): `pull` → `read`, `push` → `deploy`, `delete` → `delete`, `*` → all three.
  It asks it as a question on the request's index that writes no audit event (Q-OCI-55): a grant that leaves an entry out is
  no refusal, and the request that later needs the action is decided and audited on its own. A virtual repository without a deploy target
  grants `push` to a caller with `read` on it, so the push reaches its 405 ([Q-REPO-549](../repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)).
  A repository that does not exist, is not of the format or is hidden from the caller grants nothing and is not reported
  (Q-OCI-6). `registry:catalog:*` is granted to every authenticated caller and to anonymous where the endpoint allows anonymous
  requests; what the catalog lists is decided per name (R-OCI-017).
- **Paths (Q-OCI-140).** A decision names the canonical path of the item: a manifest `<name>/_manifests/sha256:<hex>`, a tag
  `<name>/_tags/<tag>`, a blob `<name>/_blobs/sha256:<hex>`. The tags list and each catalog name are decided on the package
  document `<name>/_taglist`, referrers on the manifest path of their subject; each tag and each referrer is still filtered on its
  own path. A push by tag is decided on the tag path and on the manifest path, and its ownership claim names the tag path (a push by
  digest the manifest path). A path set that covers the item folders and not `<name>/_taglist` therefore pushes and pulls with a Quader token directly, lists
  no tags and is granted no registry token.
- A grant is a ceiling only; each request is decided again (R-OCI-005). `push` covers `overwrite` as a ceiling; the decision
  point still requires `overwrite` for a moved tag.
- Image names visible to a reader are the names it may read: the catalog and the tags list never show a name a path- or
  package-scoped grant hides (PKG-DOCKER-003 decided the strict way).

Acceptance criteria (`TestR_AUTHZ_007_OCIActionMap`, one test per row, principals with exactly the action against one without
it, repositories with `packageOwnership: off`):

- With `read` and `deploy` but not `overwrite` on `docker-local`, pushing `app:1` succeeds, pushing the same image again
  succeeds, and pushing a different image as `app:1` fails with `denied`.
- With `deploy` but not `delete`, `DELETE …/app/manifests/1` answers 403 `DENIED`.
- A token with `read` on `docker-local` scoped to the package pattern `team/*` gets `team/app` in the catalog and not `other/x`.

### R-OCI-007 · Storage layout, packages and the format's tables
Priority: **P1** · Covers: PKG-DOCKER-019, PKG-DOCKER-043, PKG-OCI-008, PKG-OCI-010

Every manifest and blob is an item of the repository; a tag is an item whose content is the manifest it points at, so the
blob store's SHA-256 is the manifest's digest and nothing is stored twice (Q-OCI-7). Segments that start with `_` cannot be
name components (R-OCI-002), so the layout never collides with an image name:

| Item path | Content | Path kind (R-ARCH-008) |
|---|---|---|
| `<name>/_manifests/sha256:<hex>` | the manifest's bytes exactly as pushed or fetched; `media_type` is its media type | `Content` |
| `<name>/_tags/<tag>` | the bytes of the manifest the tag points at (the same blob) | `Metadata` |
| `<name>/_taglist` | remote only: the upstream's tags list document (R-OCI-024) | `Metadata` |
| `<name>/_blobs/sha256:<hex>` | a layer, a config or any other blob of the name | `Content` |

- **Packages.** The package is the image name (`packages.name`); a version is a tag (`package_versions.version`) whose lead
  item is the tag item (R-STOR-039). A manifest without a tag (a platform manifest of an index, a referrer) has no version
  row; it belongs to the units of R-STOR-039 through the format's references.
- **The names of the files** ([R-UI-283](../api-and-ui.md#r-ui-283--a-hash-is-a-detail), Q-UI-158560): in the files browser a manifest is named
  by the tags its caller is listed, or by its platform and such a tag of its index, and every other file named by a digest by its image
  (`FileNames` of [file_names.go](../../../internal/formats/oci/file_names.go); unit
  `TestR_UI_283_AManifestIsNamedByTheTagsTheCallerIsListed`, integration
  `TestR_UI_283_TheFilesBrowserNamesAManifestByTheTagsItsCallerIsListed`).
- **The format's tables** (data port `internal/formatdata/oci`, Q-OCI-7): a row per manifest of a name with its media type,
  `artifactType`, `subject`, size, the summed size of its config and layers and the annotations a referrers answer needs (at most
  64 KiB, the rest is cut and the cut is recorded in `annotations_cut`); a row per reference from a manifest to a manifest or a
  blob of the same name, which carries the platform where an index names one for the child (the fact belongs to the edge: only the
  index knows it, Q-OCI-28). They carry no blob reference (no `blob_sha256`
  column, R-STOR-003 rule 1), so they never hold a blob against garbage collection; the items do.

```sql
CREATE TABLE oci_manifests (
  repo_id        bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name           text COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 1 AND 255),
  digest         bytea NOT NULL CHECK (octet_length(digest) = 32),   -- the manifest item's blob_sha256
  media_type     text NOT NULL CHECK (length(media_type) <= 255),
  artifact_type  text CHECK (length(artifact_type) <= 255),
  subject        bytea CHECK (subject IS NULL OR octet_length(subject) = 32),
  size           bigint NOT NULL CHECK (size >= 0),
  content_size   bigint NOT NULL DEFAULT 0 CHECK (content_size >= 0), -- config and layers of an image manifest
  annotations    jsonb CHECK (annotations IS NULL OR octet_length(annotations::text) <= 65536),
  annotations_cut boolean NOT NULL DEFAULT false,                       -- the annotations were cut at 64 KiB
  created_at     timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (repo_id, name, digest)
);
CREATE INDEX oci_manifests_subject ON oci_manifests (repo_id, name, subject, digest) WHERE subject IS NOT NULL;

CREATE TABLE oci_references (
  repo_id   bigint NOT NULL,
  name      text COLLATE "C" NOT NULL,
  manifest  bytea NOT NULL,
  target    bytea NOT NULL CHECK (octet_length(target) = 32),
  kind      text NOT NULL CHECK (kind IN ('manifest', 'blob')),
  platform  text CHECK (length(platform) <= 128),             -- os/arch[/variant], on the edge from an index to a child
  PRIMARY KEY (repo_id, name, manifest, target),
  CHECK (kind = 'manifest' OR platform IS NULL),
  FOREIGN KEY (repo_id, name, manifest) REFERENCES oci_manifests (repo_id, name, digest) ON DELETE CASCADE
);
CREATE INDEX oci_references_target ON oci_references (repo_id, name, target);

ALTER TABLE remote_cache_entries ADD COLUMN media_type text CHECK (length(media_type) <= 255);  -- R-OCI-022
```

- The rows are written by the storage hooks (`OnCommit` for a push and a remote fill, `OnItemsRemoved` for a removal) in the
  transaction that writes the items, and every change increments the package's `rev_seq` (R-STOR-003). A hook that has to remove
  more than the item it was told of (the tags of a deleted manifest, the children nobody else names) does so through
  `ItemsEvent.Cascade`, which removes in the same transaction and runs the hook again for those items (Q-OCI-24); the hook that
  records a manifest keeps one reference row per target, however often the manifest names it (the empty descriptor as config and as
  a layer).
- The rows stay while an item is in the trash can, as NuGet's do, and go when the item is removed for good: a restore from the
  trash needs no hook for them. The rows of a remote repository are tied to the alias item `<name>/_manifests/<digest>` that its fill
  entered (R-OCI-022, Q-OCI-25): the eviction of a metadata entry (the tag document) reaches no format hook, but the removal of an
  item does, so the hook removes the rows of a manifest with its alias item. The tag documents and the tags list are metadata
  entries and own no row; the package screens list the tags of a remote from the entries (R-OCI-036).
- Layer deduplication across names and repositories is the blob store's: a blob item references the one object of its
  SHA-256 (R-STOR-005).
- **The column `attachment`** (stage 3 of the signatures, built: [signatures.md](../signatures.md) R-SIG-063,
  [Q-SIG-82](../signatures.md#q-sig-82--oci-the-gate-is-on-manifests-an-index-covers-its-children-and-an-attachment-is-known-by-its-content)):
  `oci_manifests.attachment boolean NOT NULL DEFAULT false`, set by the hook that records a manifest when every layer has a media type of
  R-SIG-023 (its config and `artifactType` as R-SIG-063's table says), or for an index whose every entry is such a manifest's descriptor
  with an `artifactType` of R-SIG-023 and no platform. Under an image's config its layers are read first;
  `oci_manifests.layers_unread boolean NOT NULL DEFAULT false` marks a manifest whose layers are not
  ([Q-SIG-96210](../signatures.md#q-sig-96210--under-an-images-config-the-bytes-of-the-layers-tell-an-attachment)). A repository's signature gate passes such a manifest and judges every other manifest
  as an artifact, by its own signatures and those of the indexes of the name that list it; a tag's name decides nothing. Beside it,
  `oci_manifests.image` says the manifest is a container image the image scanning scans
  ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-033).

Acceptance criteria:

- After `docker push …/docker-local/app:1`, `GET /files/web/docker-local/app/_tags/1` returns bytes whose SHA-256 is the
  digest `docker push` printed, and `/files/web/docker-local/app/_manifests/<that digest>` returns the same bytes; the blob
  store holds one object for both.
- Pushing the same layer to `app` and `other` in two repositories stores one object (`blobs` count grows by one).

### R-OCI-008 · Error codes and response headers
Priority: **P1** · Covers: PKG-DOCKER-016, PKG-OCI-006

The format's `WriteError` (R-ARCH-008) maps every core error onto the distribution specification's codes:

| Core outcome | Status | Code |
|---|---|---|
| Name, tag or digest invalid | 400 | `NAME_INVALID`, `TAG_INVALID`, `DIGEST_INVALID` |
| Repository unknown or hidden; name unknown | 404 | `NAME_UNKNOWN` |
| Manifest unknown | 404 | `MANIFEST_UNKNOWN` |
| Blob unknown | 404 | `BLOB_UNKNOWN` |
| Upload session unknown, expired or of another principal | 404 | `BLOB_UPLOAD_UNKNOWN` |
| Chunk out of order, claim held by another request | 416 | `BLOB_UPLOAD_INVALID` with `Range` |
| Manifest invalid, refused media type | 400 | `MANIFEST_INVALID` |
| Manifest references what the repository lacks | 400 | `MANIFEST_BLOB_UNKNOWN` |
| Too large (manifest, blob, a storage quota of [storage.md](../storage.md) R-STOR-029, a full object store of R-STOR-036: `quota_exceeded`) | 413 | `SIZE_INVALID` with the refusal's detail as `message` |
| No credential, invalid credential, insufficient scope | 401 | `UNAUTHORIZED` with the challenge of R-OCI-004 |
| Denied by the decision point | 403 | `DENIED` |
| A refusal of the registry itself: a deletion that would leave a dangling reference (R-OCI-018) | 409 | `DENIED` |
| Operation not offered (write to a remote, a delete through a virtual repository, an unsupported parameter) | 405 or 400 | `UNSUPPORTED` |
| Rate limit (R-ARCH-005 step 7), and every refusal of the download limits (`rate_limited`, `download_limit_reached`, `upstream_limit_reached`, `too_many_parallel_transfers`, `caller_blocked`, [usage-and-limits.md](../usage-and-limits.md) R-LIM-020), the staged-bytes bound of the upload sessions (`upload_staging_limit`, [storage.md](../storage.md) R-STOR-011) | 429 | `TOOMANYREQUESTS` with `Retry-After`; the limit's `detail` as `message` |
| Upstream rate limit without a stored copy (R-REPO-029: 503 with `Retry-After`) | 503 | `TOOMANYREQUESTS` |
| Upstream failure, offline, circuit open, object lost | 502, 503, 504 | `UNAVAILABLE` (distribution's code; the specification allows registry-specific codes) |

- A `404` a route's handler answers takes its code from the route, not from where it was decided: a manifest route (get and delete)
  `MANIFEST_UNKNOWN`, a blob route `BLOB_UNKNOWN`, the tags list and the referrers `NAME_UNKNOWN`; the message is "The resource does not
  exist." So a manifest a grant hides answers what a manifest the repository lacks answers, byte for byte
  ([authorization.md](../authorization.md) R-AUTHZ-016, Q-ARCH-1260; `formats.RouteOf`). A repository that is unknown or hidden is refused
  before a route runs and answers `NAME_UNKNOWN` on every route alike.
- `Retry-After` is the engine's wait in whole seconds, at least 1, and is never cut: a client told 60 s for a wait of six hours
  would retry into the same refusal, and the throttling of an upstream (R-REPO-054) is exactly such a wait.
- `Docker-Content-Digest` is set on every successful manifest and blob response and on `201` of a push; `Content-Length` on
  every `HEAD`; `ETag` of a manifest or blob is `"sha256:<hex>"`, so `If-None-Match` gives 304.
- `Content-Type` of a manifest response is the stored media type without parameters; a blob is
  `application/octet-stream`. The content headers of R-ARCH-007 (`nosniff`, the sandbox policy) apply to every response.

Acceptance criteria:

- A conformance-kit test drives each row of the table through the format's `WriteError` and checks status, code and headers.

### R-OCI-009 · Pulling manifests
Priority: **P1** · Covers: PKG-DOCKER-017, PKG-OCI-007

- `GET` and `HEAD /v2/<p>/<r>/<name>/manifests/<ref>` with a tag read `<name>/_tags/<tag>`, with a digest
  `<name>/_manifests/<digest>`, and answer the stored bytes with their media type and digest (R-OCI-008).
- **No conversion, no negotiation by rewriting** (Q-OCI-8). The stored manifest is served as it is, whatever `Accept` says, so
  its digest stays the digest the client verifies. Every client this phase supports accepts all four manifest types.
- A tag is resolved at request time; a client that pulls by digest (Kubernetes does, PKG-DOCKER-015) gets the manifest as long
  as it is stored, whether a tag still points at it or not (untagged manifests stay, R-OCI-018).
- Read-your-writes (R-ARCH-012): a push answered `201` on one replica is served by the next pull on any replica.
- **A repository's signature gate** (built: [signatures.md](../signatures.md) R-SIG-063, R-SIG-064) judges every `GET` and
  `HEAD` of a manifest by tag and by digest, in every class, where the image block of the vulnerability scanning is asked: a manifest that
  is no attachment passes on its own verified signature or on that of an index of the name that lists it, and is refused `403 DENIED` with
  the gate's text otherwise, or answered `503 UNAVAILABLE` with `Retry-After` while its signatures are being checked. Blobs are not judged.
- A reader of metadata (`content:metadata-read` alone) reads a manifest by its tag, never by its digest, and that read is no pull
  (Q-OCI-222; kit `TestR_OCI_009_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing`). A manifest that embeds a blob's content (`data`,
  other than `{}`) is refused to a caller who may not read that blob ([Q-OCI-47190](#q-oci-47190--a-manifest-that-embeds-a-blobs-content-is-refused-by-its-tag-to-who-may-not-read-the-blob);
  kit `TestR_OCI_009_AManifestThatEmbedsABlobIsReadByWhoMayReadTheBlob`).

Acceptance criteria:

- `curl -sI -H "Authorization: Bearer $RT" …/app/manifests/1` answers 200 with `Docker-Content-Digest`, `Content-Length` and
  the pushed `Content-Type`, and no body; the `GET` returns bytes whose SHA-256 is that digest.
- A manifest pushed as `application/vnd.docker.distribution.manifest.v2+json` is served with that type to a request whose
  `Accept` lists only `application/vnd.oci.image.manifest.v1+json`.

### R-OCI-010 · Pulling blobs
Priority: **P1** · Covers: PKG-DOCKER-017, PKG-OCI-006

- `GET` and `HEAD /v2/<p>/<r>/<name>/blobs/<digest>` read `<name>/_blobs/<digest>`: a blob is readable through a name only
  when an item of that name holds it (pushed, mounted or fetched for it), never because another name or repository holds the
  same bytes.
- `Range` requests are answered with 206 (R-STOR-012). With the installation's delivery by signed links on
  ([storage.md](../storage.md) R-STOR-014), a `GET` of a blob that meets the conditions of R-STOR-070 is answered `307` to a link of
  the object store: the route `oci.blob.get` declares that the clients check the digest in its path (R-STOR-071), and the links' host is
  no host of Quader nor below one, so the image clients written in Go do not carry their `Authorization` to it (R-STOR-072). A `HEAD`
  and a manifest are always answered by Quader. H-601 (every blob was streamed through a replica while the delivery by signed links was
  not built) is closed: the route declares `blobClientDigest` ([routes.go](../../../internal/formats/oci/routes.go)), and a download
  that does not meet the conditions of R-STOR-070 is streamed as before.
- Download integrity (R-STOR-013) applies: a blob whose stored bytes do not match their SHA-256 ends the response.

Acceptance criteria:

- `curl -H 'Range: bytes=0-99'` on a layer answers 206 with 100 bytes.
- A layer pushed only to `web/docker-local/app` answers 404 `BLOB_UNKNOWN` through `web/docker-local/other`, although the blob
  store holds it.

### R-OCI-011 · Blob uploads across requests and replicas
Priority: **P1** · Covers: PKG-DOCKER-018, PKG-OCI-006

Uploads follow the distribution specification; an upload of several requests is an upload session of R-STOR-011, so any
replica continues it and none keeps anything of it between requests (INV-18):

| Request | Answer |
|---|---|
| `POST …/<name>/blobs/uploads/` | 202, `Location: /v2/<p>/<r>/<name>/blobs/uploads/<session id>`, `Range: 0-0`, `OCI-Chunk-Min-Length: <storage.uploads.part_size>`, `Docker-Upload-UUID` |
| `POST …/<name>/blobs/uploads/?digest=<d>` with the whole blob | 201 with `Location` of the blob and `Docker-Content-Digest`: a single-request upload through the upload pipeline of R-STOR-004, no session |
| `PATCH <location>` with `Content-Range: <start>-<end>` or a streamed body | 202 with `Range: 0-<received − 1>` and `Location`; a start other than the received count answers 416 `BLOB_UPLOAD_INVALID` |
| `PUT <location>?digest=<d>`, optionally with the last bytes | 201 with the blob's `Location` and `Docker-Content-Digest`; a mismatch answers 400 `DIGEST_INVALID` and keeps the session open |
| `GET <location>` | 204 with `Range` and `Location` |
| `DELETE <location>` | 204; the session is aborted |

- The session row records the repository the client addressed, the target repository it writes to (R-OCI-028), the image
  name and the principal; a request of another principal, or for another name, answers 404 `BLOB_UPLOAD_UNKNOWN` (R-STOR-011
  step 1). The name and the repository are checked again on every request with `deploy` (R-OCI-006).
- The finalize commits the item `<name>/_blobs/<digest>` in the transaction of the commit protocol (R-STOR-005, R-STOR-011
  finalize); a blob already stored is deduplicated without a copy.
- **Drain.** A `PATCH` cut by a drain releases its claim first (R-STOR-004 step 8); the client either asks for the status
  and continues on any replica, or starts the blob again (Docker and Podman restart a failed blob push with a new session).
  An abandoned session expires (R-STOR-011 *Expiry*) and leaves no object.
- Sizes: the effective maximum upload size of R-STOR-004 bounds a blob; beyond it the request answers 413 `SIZE_INVALID` and
  the session is aborted.
- **Ownership** ([Q-OCI-115](#q-oci-115--blob-uploads-and-mounts-ask-the-ownership-rule-without-a-publish-before-a-body-is-read)). The start of a session, a monolithic upload and a `PUT` that finishes a session ask the
  ownership rule of R-AUTHZ-018 for the image name, as a write that is no publish, after `deploy` is decided and before a body is read. A `416` of a finalize carries the received count the port returns with the refusal.
- **Details of the handlers** ([Q-OCI-111](#q-oci-111--a-chunks-content-range-is-read-strictly-and-a-416-carries-the-range-the-session-holds), [Q-OCI-112](#q-oci-112--a-monolithic-upload-compares-the-digest-after-the-spool-and-answers-400-digest_invalid)).
  `Content-Range` is `<start>-<end>` in decimal and covers as many bytes as the body holds; anything else is 400 `BLOB_UPLOAD_INVALID`
  and reaches no session. A 416 carries `Range` (`0-<received − 1>`, `0-0` for none), `Location` and `Docker-Upload-UUID`. The last bytes of a `PUT`
  with a `Content-Range` are held to the same start rule, decided under the session's claim (the port's `Finalize` takes the offset as `Append` does), so a request between a client's check and its finalize cannot move the end. `GET` of a session also answers `OCI-Chunk-Min-Length`. A session id that is no UUID is
  404 `BLOB_UPLOAD_UNKNOWN`. A monolithic `POST` compares the digest after the body is spooled: 400 `DIGEST_INVALID` and nothing is stored (the
  pipeline's own digest check would answer 409). `Location` is the absolute URL of the link builder.

Acceptance criteria:

- A three-chunk upload whose requests reach three different replicas (integration, pinned per request) yields a blob whose
  SHA-256 is the file's, answered 201.
- `docker push` of an image with a 300 MiB layer while the `packages` pod receiving its `PATCH` is drained exits 0, the
  pulled image has the pushed digest, and after `storage.uploads.session_ttl` plus a collection run
  `aws s3api list-multipart-uploads` lists no upload of the abandoned session (e2e set `oci-long`).
- A `PATCH` with `Content-Range: 10-19` on a session that has received nothing answers 416 `BLOB_UPLOAD_INVALID` with
  `Range: 0-0`, the form the distribution specification uses for a session without bytes.
- The OCI distribution conformance suite's push category passes (R-OCI-035).

### R-OCI-012 · Cross-repository blob mount
Priority: **P1** · Covers: PKG-DOCKER-019, PKG-OCI-006

- `POST …/<name>/blobs/uploads/?mount=<digest>&from=<source>` with `<source>` a full name `<projectKey>/<repoKey>/<name>`
  (on a bound host: a name of the bound repository) creates `<name>/_blobs/<digest>` from the source's item and answers 201,
  when the caller may `read` the source name and the source holds the blob; otherwise it opens an upload session and answers
  202, saying nothing about whether the source exists (Q-OCI-12).
- A request that carries a registry token (R-OCI-005) also needs `pull` on the source name in the token's grant: the enforcement
  point checks it before the handler runs and, when the grant lacks it, removes `mount` and `from` from the request, so the handler
  opens a session and answers 202 as it does for a source the caller may not read (Q-OCI-102). A direct Quader token is checked by the
  handler alone.
- The source may be any repository of the format on the same installation the caller can read, a remote's cache included;
  through a virtual source the member resolution of R-OCI-027 applies, without an upstream request.
- `mount` without `from` opens a session and answers 202: there is no automatic mount, because it would tell a caller that a
  blob exists somewhere it may not read.
- **What decides, and what is said** ([Q-OCI-110](#q-oci-110--a-mount-that-cannot-be-served-opens-a-session-and-says-nothing-more-and-one-function-parses-its-source),
  [Q-OCI-113](#q-oci-113--a-blob-item-must-hold-the-content-its-digest-names-checked-by-the-commit-hook),
  [Q-OCI-114](#q-oci-114--the-grant-on-the-source-of-a-mount-is-the-registry-roots-check-the-read-right-is-the-hosts-link)). The target needs `deploy` on
  `<name>/_blobs/<digest>` (403 as for any push) and the ownership rule without a publish ([Q-OCI-115](#q-oci-115--blob-uploads-and-mounts-ask-the-ownership-rule-without-a-publish-before-a-body-is-read)). The source is linked by `Ingestor.Link` by its repository name and the path `<source name>/_blobs/<digest>`; the host
  refuses a repository of another format than the target's and decides `read` for the caller as a read of the source is decided (the decision, the include and exclude patterns, the refusal of a claimed
  name for a remote; for a virtual source the routing and the per-member check) and checks the item, then asks what a pull of it from the source would answer the caller
  now, without a wait (the source's delivery rules, signature gate, malware gate and vulnerability block, R-STOR-008). A repository, a name or a blob that does not exist, a source the caller may not read, a blob a
  finding blocks, a blob a pull from the source would not be served now, a `from` that names no image, a digest that names a manifest, and a `mount` without `from` are all the same answer: 202 with a new session, with the
  same headers and no other difference than the session id. A `mount` that is not a sha256 digest is 400 `DIGEST_INVALID`. On a bound host `from` is an image name of the bound repository; a key
  with the cache suffix is the cache view of a remote repository. The blob item the mount commits must hold the content its digest names, whatever the source (409 `DENIED`
  otherwise). The registry token's `pull` on the source is checked by the registry root with the parser the format exports (`oci.MountSource`;
  every format with a mount below `/v2/` has its own, [Q-OCI-920](#q-oci-920--the-pull-check-on-a-mounts-source-is-made-for-every-route-that-takes-a-mount)).
- **What the source's log says.** With `audit.record_downloads` a mount that stored the blob writes `artifact.downloaded` at the source, by
  the caller, with `delivery: mount`; through a virtual source it stands at the member that holds the blob. It is no download in the
  statistics ([storage.md](../storage.md) R-STOR-015). It does not name the target. A mount answered `202`, one of a blob the target holds
  already and a link inside one repository write none
  ([Q-OCI-57050](#q-oci-57050--a-mount-is-recorded-at-its-source-and-counts-no-download)).

Acceptance criteria:

- With `read` on `web/docker-local/base` and `deploy` on `web/team-local/app`, a mount of the base layer answers 201 and
  `GET /v2/web/team-local/app/blobs/<d>` answers 200; without `read` on the source it answers 202.
- `mount` without `from` for a blob the installation holds answers 202.
- With a registry token that grants `push` on `web/team-local/app` and no `pull` on `web/docker-local/base`, the same mount answers
  202 and links nothing (the unit test of the enforcement point proves the strip; the end-to-end case waits for the mount handler).
- A mount from a repository the caller may not read, from one that does not exist and for a blob the source lacks answer the same 202, and none stores an item
  (integration, three replicas).
- A mount uploads no bytes: the object store receives no object, no session is opened, and the blob is served through the target name on every replica.

### R-OCI-013 · Pushing manifests and tags
Priority: **P1** · Covers: PKG-DOCKER-020, PKG-DOCKER-021, PKG-DOCKER-026, PKG-DOCKER-027, PKG-OCI-007, PKG-OCI-008

`PUT /v2/<p>/<r>/<name>/manifests/<ref>` with `Content-Type` set to the manifest's media type:

1. **Admit before reading** (R-ARCH-005): the coarse `deploy` check runs before the body is read; a body above 4 MiB answers
   413 `SIZE_INVALID` (Q-OCI-8).
2. **Media type.** Accepted are `application/vnd.oci.image.manifest.v1+json`, `application/vnd.oci.image.index.v1+json`,
   `application/vnd.docker.distribution.manifest.v2+json` and `application/vnd.docker.distribution.manifest.list.v2+json`.
   Docker schema 1 (`…manifest.v1+json`, `…manifest.v1+prettyjws`) and every other type answer 400 `MANIFEST_INVALID`. When
   the document has a `mediaType` field it must equal `Content-Type`; an OCI manifest without one is read by its
   `Content-Type`.
3. **Parse** with the untrusted-input helpers (R-OCI-020): `schemaVersion` 2, the shape of the type (an image manifest has
   `config` and `layers`; an index has `manifests`, and a document that has both shapes is refused), every descriptor with a
   valid digest, a non-negative integer size and a media type in the form RFC 6838 gives (no parameters). Config and layer media
   types and `artifactType` are not restricted beyond that form: the registry stores any OCI content (PKG-OCI-008). The reader is
   strict where a second reader could interpret the document differently (Q-OCI-60): an object with the same key twice, a key that
   only differs in case from one the registry reads, a document that is not UTF-8 or has data after its value, and a size that is
   not a plain integer are `MANIFEST_INVALID`; unknown fields are accepted and ignored (the bytes are stored as they came). The
   `data` of a descriptor must be the standard base64 of exactly the content its size and digest name, `urls` must be absolute
   `http` or `https` URLs, and the `platform` of an index entry names an `os` and an `architecture` in a short plain form. A config,
   layer or index entry of a foreign media type is `MANIFEST_INVALID` naming it (R-OCI-056), and so is a digest that two of them name
   with different sizes ([Q-OCI-366](#q-oci-366--a-manifest-that-names-one-digest-with-two-sizes-is-refused)).
4. **References.** Every config, layer and index entry must be stored under the name (`MANIFEST_BLOB_UNKNOWN` otherwise), whatever
   its `urls`: an index entry of a manifest type as a manifest, one of any other type as a blob (R-OCI-053). The `subject` is the
   exception: it may name a manifest that does not exist (yet). The check runs before anything is stored and again in the commit transaction, on rows held against a removal
   (Q-OCI-61). A stored target must have the size its descriptor declares (`MANIFEST_INVALID` naming the digest otherwise), so the
   sizes the screens sum are the stored ones.
5. **Digest.** The digest is the SHA-256 of the received bytes. A `PUT` by digest whose digest differs answers 400
   `DIGEST_INVALID`.
6. **Tag.** A `PUT` by tag points the tag at the manifest: a new tag or one that points at the same digest needs `deploy`,
   one that points at another digest also `overwrite` (R-OCI-006). The answer is 201 with `Location`
   (`/v2/<p>/<r>/<name>/manifests/<digest>`) and `Docker-Content-Digest`.
7. **Subject.** A manifest with `subject` is answered with `OCI-Subject: <subject digest>` (the registry processed the
   referrer, R-OCI-016).
8. **Commit.** The manifest item, the tag item (for a `PUT` by tag), the format's rows and the package version are written in
   one transaction (R-STOR-005); a concurrent push of the same tag ends with one of the two digests, never with a tag item and
   a version row that disagree.

- Pushing a tag that did not exist writes the audit event of a version publish; moving a tag writes the event of an
  overwrite (R-OCI-034): the commit of the tag item records `artifact.deployed` with `overwritten` set for a moved tag, and the
  write decisions `deploy` and `overwrite` are recorded with it (Q-OCI-65).
- A push by tag whose manifest is stored already links the tag item to the stored manifest and writes no second copy; the
  commit of a new manifest is the tag item as the lead and the manifest item as its companion (Q-OCI-61).
- The name's first push, by digest or by tag, creates its package row and is the first version for the ownership rule and the
  shadowing check (Q-OCI-63); a push by digest creates no version, a tag does.
- Extra tags in the query (`?tag=`) are not supported in this phase: the parameter answers 400 `UNSUPPORTED`; clients fall back
  to one `PUT` per tag.

Acceptance criteria:

- A schema 1 manifest answers 400 `MANIFEST_INVALID`; a 4 MiB + 1 byte manifest answers 413 `SIZE_INVALID`; a 4 MiB manifest
  is accepted.
- A manifest whose layer was never uploaded answers 400 `MANIFEST_BLOB_UNKNOWN`; the same manifest with that layer carrying
  `urls` and the media type `application/vnd.docker.image.rootfs.foreign.diff.tar.gzip` answers 400 `MANIFEST_INVALID` (R-OCI-056).
- A manifest that declares a stored layer at another size than the stored one answers 400 `MANIFEST_INVALID`, and so does one that names
  the layer twice and is right the first time only (`TestR_OCI_013_ADigestNamedWithTwoSizesIsRefused`).
- A manifest whose `mediaType` field says `…index.v1+json` sent with `Content-Type: …manifest.v1+json` answers 400
  `MANIFEST_INVALID`.
- An artifact manifest with `artifactType: application/vnd.example+json` and the empty config descriptor is accepted and pulled
  back byte for byte.
- Two concurrent pushes of different manifests as `app:1` leave one digest under the tag and one version row naming it.

### R-OCI-014 · Multi-platform images
Priority: **P1** · Covers: PKG-DOCKER-023, PKG-DOCKER-025

- An index (OCI image index or Docker manifest list) is pushed after the manifests it lists, each by digest; its entries'
  `platform` objects are recorded on the references from the index to the children (R-OCI-007).
- Index entries that point at attestation manifests (`platform` `unknown/unknown` with the annotation
  `vnd.docker.reference.type: attestation-manifest`) are ordinary entries for the registry.
- An index and the children only it references form one unit for deletion (R-OCI-018) and retention (R-STOR-039).
- Overwriting a tag that points at an index with another index or with a single-platform manifest moves only the tag; the old
  index and its children stay as untagged manifests (R-OCI-018).

Acceptance criteria:

- `docker buildx build --platform linux/amd64,linux/arm64 -t quader.example.com/web/docker-local/multi:1 --push .` (a `FROM
  scratch` image, no emulation needed) succeeds; `docker pull --platform linux/arm64 …/multi:1` pulls the arm64 manifest;
  `podman manifest inspect …/multi:1` lists both platforms.
- `podman manifest create`, `podman build --platform linux/amd64,linux/arm64 --manifest m .` and `podman manifest push --all m
  …/docker-local/pm:1` store an OCI image index; `docker manifest create … --amend …` and `docker manifest push` store a Docker
  manifest list.

### R-OCI-015 · Tags list
Priority: **P1** · Covers: PKG-DOCKER-022, PKG-OCI-006

- `GET …/<name>/tags/list?n=<int>&last=<tag>` answers `{"name": "<p>/<r>/<name>", "tags": [...]}` in lexical (byte) order;
  `n` caps the page at 1,000 and defaults to 1,000; `last` starts after that tag. When more tags follow, the answer carries
  `Link: </v2/<p>/<r>/<name>/tags/list?n=<n>&last=<last tag>>; rel="next"`. `n=0` answers an empty list.
- A `Link` is set only if a further tag the caller may read follows, or if none was found within the 10,000 tags one request reads
  ([Q-OCI-47280](#q-oci-47280--a-page-of-tags-links-to-a-next-page-only-if-the-caller-finds-a-tag-there)).
- A name the repository holds no tag of, but some manifest of, answers an empty list; a name it holds nothing of answers 404
  `NAME_UNKNOWN`.
- Only tags the caller may read are listed (R-OCI-006).
- A page carries a strong `ETag` of its body and its `Link` and answers `If-None-Match` with `304`, so a client or a Bastion
  revalidates it ([bastion.md](../bastion.md) R-BAS-058).

Acceptance criteria:

- With the tags `a`, `b`, `c`, `n=2` answers `a`, `b` and a `Link` to `last=b`; following it answers `c` without `Link`. For a caller who may
  not read `c` the first answer has no `Link` (`TestR_OCI_015_ALinkIsSetOnlyIfAReadableTagFollows`, unit).
- The conformance suite's content-discovery category passes (R-OCI-035).

### R-OCI-016 · Referrers API
Priority: **P1** · Covers: PKG-OCI-009, PKG-OCI-010, PKG-OCI-011

- `GET …/<name>/referrers/<digest>` answers 200 with an OCI image index (`Content-Type: application/vnd.oci.image.index.v1+json`)
  of one descriptor per manifest of the name whose `subject` is the digest: `mediaType`, `size`, `digest`, `artifactType` (the
  manifest's own, else its config's media type; none for an index without one) and its `annotations`.
- No referrer, or a subject that does not exist: an empty index with 200. An invalid digest answers 400 `DIGEST_INVALID`.
- `?artifactType=<type>` filters and the answer carries `OCI-Filters-Applied: artifactType`.
- Pages hold at most 1,000 descriptors or 4 MiB, the index around them counted; a longer list continues with `Link: <…>; rel="next"`, which repeats the
  `artifactType` filter and carries `last=<digest>`, the digest the page ended at (the list is in digest order). An answer that
  holds a manifest whose annotations were cut at 64 KiB when it was recorded (R-OCI-007) carries `Quader-Annotations-Cut: true`
  (Q-OCI-70). A referrer in the trash can is not listed.
- The list is read from the rows of R-OCI-007, so concurrent pushes of referrers to one subject never lose one: each push
  inserts its own row.
- The referrers tag schema (`sha256-<hex>` tags) is not maintained by Quader: the API exists from the start, so clients never
  fall back to it. A client that pushes such a tag stores it, and it is listed and served like every tag. **Superseded in part by
  [signatures.md](../signatures.md) R-SIG-024 (built):** that tag and cosign's tags `sha256-<hex>.sig`, `.att` and
  `.sbom` are attachment tags of the digest they name: on the wire unchanged, without a version row (a push of such a tag
  writes no version, [hooks.go](../../../internal/formats/oci/hooks.go)), shown at their image and removed with it (R-SIG-025, built for a
  delete, an eviction and the hook's side of the trash; the platform's trash, retention and copy do not exist yet;
  [Q-SIG-32](../signatures.md#q-sig-32--an-attachment-tag-is-recognised-by-its-name-and-gets-no-version)).
- **Quader's own referrer** (stage 2, [signatures.md](../signatures.md) R-SIG-054, built): while the installation has a
  signing identity, Quader stores a receipt attestation of every top-level manifest of a local repository as a referrer of it (a Sigstore
  bundle, the form cosign writes), listed here like any referrer; a remote's and a virtual's images are attested through the API alone
  ([Q-SIG-183](../signatures.md#q-sig-183--the-referrer-stands-in-a-local-repository-only-a-remotes-and-a-virtuals-images-are-attested-through-the-api)).
  It is not written for a digest that a `sha256-<hex>.sig` or `.att` tag names, and it is removed when such a tag arrives, because cosign
  stops reading those tags once a bundle stands among the referrers
  ([Q-SIG-66](../signatures.md#q-sig-66--quaders-referrer-never-stands-where-cosign-would-stop-reading-an-older-signature)).

Acceptance criteria:

- Two signatures pushed concurrently with `subject` set to `app:1`'s digest both appear in `GET …/app/referrers/<d>`; with
  `?artifactType=application/vnd.dev.cosign.artifact.sig.v1+json` only matching ones are listed and the header is set.
- The conformance suite's referrers specifications pass (R-OCI-035).

### R-OCI-017 · Catalog
Priority: **P1** · Covers: PKG-DOCKER-003, PKG-DOCKER-022

- `GET /v2/_catalog?n=&last=` answers `{"repositories": [...]}` with the full names `<projectKey>/<repoKey>/<name>` of every
  image name the caller may read in local repositories and in the caches of remote repositories of the format (a remote's name only
  while its delivery rules deliver some version of it, R-OCI-038; the upstream's names are the upstream catalogue's, a surface of the
  management API, [remote-curation.md](../remote-curation.md) R-CUR-007), in lexical
  order, with `n` capped at 1,000 and the `Link` rule of R-OCI-015 (Q-OCI-19). Virtual repositories are not expanded: their
  members appear under their own names.
- The data port gives the registry root one page per repository: the image names that hold a manifest which is not in the trash can, in byte
  order after a cursor (Q-OCI-75, [Q-OCI-360](#q-oci-360--the-catalog-names-an-image-only-while-a-manifest-of-it-is-live)); the root merges the pages of the repositories the caller may read and decides each name.
- On a bound host the catalog lists the names of the bound repository only, without the prefix.
- A registry token needs the `registry:catalog:*` grant; a direct Quader token needs nothing more than its read grants. The grant
  opens the route and nothing more: the names are those the caller's Quader token may read, not only those the token's other
  scope entries name (H-649).
- `last` is the full name the previous page ended with (on a bound host the name without the prefix) and need not exist; `n` is
  a non-negative integer, 0 is an empty list, a value above 1,000 is 1,000, and anything else is 400 `UNSUPPORTED`. The
  repositories are walked in the order of their name prefix `<projectKey>/<repoKey>/`, so the names of all repositories come in
  byte order as a whole. The `Link` is `</v2/_catalog?last=<last name>&n=<n>>; rel="next"` and is present only when a further
  readable name exists. The names of one repository come from the format's data port in pages (`CatalogNames`, the image names
  that hold a manifest); each name is decided on its own, so a grant scoped to a package pattern lists exactly the names it
  matches (Q-OCI-101). One request reads at most 10,000 names: past that the page ends at its last listed name with a `Link`, or is
  400 `UNSUPPORTED` when it listed none (H-645).

Acceptance criteria:

- A caller with `read` on `web/docker-local` only gets `web/docker-local/app` and no name of `web/team-local`; a caller without a
  credential gets 200 and an empty list while no repository's artifacts are `public` ([authorization.md](../authorization.md)
  R-AUTHZ-033).
- A token whose scope grants `read` on `web/docker-local` for the packages `team/*` lists `web/docker-local/team/app` and no other
  name; with `n=1` the answer carries a `Link` whose `last` is that name, and following it ends without a `Link`.

### R-OCI-018 · Deletion
Priority: **P1** · Covers: PKG-DOCKER-025, PKG-DOCKER-031, PKG-OCI-006, PKG-OCI-012

The content-management category of the distribution specification is supported (Q-OCI-11):

| Request | Effect | Answer |
|---|---|---|
| `DELETE …/manifests/<tag>` | removes the tag item and its version; the manifest stays | 202 |
| `DELETE …/manifests/<digest>` | removes the manifest, every tag of the name that points at it, its referrers, and, for an index, every child manifest that no other manifest or tag of the name references | 202 |
| `DELETE …/manifests/<digest>` of a manifest that an index of the name lists | refused, the index must go first | 409 `DENIED` |
| `DELETE …/blobs/<digest>` of a blob no manifest of the name references | removes the blob item | 202 |
| `DELETE …/blobs/<digest>` of a blob a live manifest references | refused (a manifest in the trash can is no reference, [Q-OCI-340](#q-oci-340--a-manifest-in-the-trash-can-holds-nothing-against-a-deletion)) | 409 `DENIED` |
| `DELETE` of a manifest or a blob on a remote or a virtual repository | not offered: a remote's cache is evicted through `/files/` or the management API (R-REPO-045), a virtual repository routes no deletes (cancelling an upload session is not a deletion, R-OCI-011) | 405 `UNSUPPORTED` |

- Removals go through the item store and the hook `OnItemsRemoved`, so a removal through the package screens, `/files/` or a
  retention policy (R-STOR-039) applies the same cascade and the same refusals.
- Removed items go to the trash can when it is enabled (R-STOR-022). The format's rows stay while an item is in the trash (R-OCI-007),
  so a restore from it brings the item back with its rows. A manifest in the trash holds nothing against a deletion, and its restore is
  refused with `oci_manifest_blob_unknown` while what it names is not live (Q-OCI-340). A hook that cascades follows the reason of its
  event: a manifest that goes to the trash takes its tags to the trash with it and not out of the repository for good
  (`ItemsEvent.Cascade`, Q-OCI-24, [Q-STOR-744](../storage.md#q-stor-744--a-cascade-follows-the-reason-of-its-removal)). The trash writes `oci.manifest.deleted`
  ([Q-STOR-760](../storage.md#q-stor-760--the-trash-is-the-deletion-a-purge-frees-what-an-operation-holds)); the purge removes the rows,
  records nothing more, and leaves alone a manifest that was pushed again or lies there from another deletion ([Q-STOR-757](../storage.md#q-stor-757--a-purge-leaves-a-path-that-holds-a-live-item-again)).
- **A push and a removal at once.** A push locks the item of its path first and the name's package row after it; a removal and the sweep
  of R-OCI-019 take the package row first ([Q-OCI-61](#q-oci-61--a-push-is-checked-before-it-is-stored-and-again-in-the-commit-transaction-on-rows-held-against-a-removal)).
  A removal of blobs alone takes no package row before the blobs' rows, and a delete job's batch of blobs takes it later, when the cascade
  reaches the manifests that name them. A tag moved and deleted at the same moment, or a new manifest pushed by tag and by digest at once,
  can therefore wait on each other. PostgreSQL ends the cycle and the transaction runner repeats the loser up to three times
  ([architecture.md](../architecture.md) R-ARCH-019), counted by `quader_db_retries_total{kind="serialization"}`; a push that loses every
  round answers `503 unavailable`, and the client pushes again.
- A removal that has no request (a retention run, the purge of the trash, `/files/` through a job) runs the same hook with the same
  cascade, recorded as the system actor `removal` (Q-OCI-24).
- The refusals and the cascade are the hook's (Q-OCI-73): a manifest an index of the name lists, and a blob a manifest references, are
  refused with 409 `DENIED` unless the same removal takes the referencing manifest as well; a referrer that an index lists stays when
  its subject goes; each removed manifest writes `oci.manifest.deleted`. Deleting a tag removes its version; deleting a
  blob changes no row of the format and raises no revision.
- **Untagged manifests are kept for a window, then removed** (W-82, the owner's O1 of 2026-12-05: "Das muss konfigurierbar sein, ne?
  Mach den Default gerne auf 90Tage"; [Q-OCI-281](#q-oci-281--an-untagged-manifest-goes-when-its-mark-and-its-last-pull-are-older-than-the-window)).
  A tag moved away leaves its old manifest pullable by digest. In a local repository the task `oci-sweep` (R-OCI-019) removes a manifest
  once it has been reachable from no tag for at least the window **and** was last pulled by digest (or, never pulled, created) at least
  the window ago, counted from the later of the two: an image still pulled by digest is in use. Reachable is what a tag item other than
  an attachment tag names, what an index reachable from it lists, a referrer whose subject is reachable, and what the attachment tags
  (`sha256-<hex>` and cosign's `.sig`, `.att`, `.sbom`, R-SIG-024) of a reachable digest name, each to any depth. A tag in the trash
  reaches as a live one does, and a manifest in the trash is reachable, until its entry leaves the trash: a restore finds the image whole
  ([Q-STOR-744](../storage.md#q-stor-744--a-cascade-follows-the-reason-of-its-removal)).
  - The window is the repository's `oci.untaggedManifestRetentionDays` (1 to 3650; empty: the installation's; a stored value that is no
    plain integer counts as empty and stops no other repository's sweep,
    [Q-REPO-735](../repositories-and-proxy.md#q-repo-735--a-whole-number-of-a-formats-settings-is-stored-as-a-plain-integer)), else
    `oci.untagged_manifest_retention` of the configuration (a whole number of days; `0s`, the default, declares nothing), else the
    administrator's setting (`GET` and `PUT /api/v1/settings/oci`, `90` days until changed). A value the configuration declares is
    read-only in the UI and the API (`409 managed_by_config`, Q-AUTHZ-235).
  - The sweep marks a manifest (`oci_manifests.unreachable_since`, migration 00206) the first time it finds it unreachable and clears
    the mark when a tag reaches it again; nothing is written on the push path, so the mark is at most one sweep interval late.
  - It removes the roots of the unreachable set (no manifest of the name lists them, they follow no subject the name holds) whose every
    unreachable manifest below them is due, each through the item store with the system actor `removal` under the name's package lock,
    so the hook's cascade applies (the children nothing else names, the referrers, the attachment tags) and every manifest writes
    `oci.manifest.deleted`; the layers go in the sweep's blob phase, and the journal names both ([Q-OCI-359](#q-oci-359--a-replayed-removal-is-refused-by-nothing-and-a-withheld-image-takes-its-layers-with-it)). A child pulled by digest within the window
    keeps its whole image.
  - **A window saved on a repository holds at once**, also for a run in progress: every removing transaction reads the window again, the
    repository's own under the lock of its settings; where it changed the run removes no further untagged manifest in that repository and
    names it under `held` ([Q-ARCH-114060](../architecture.md#q-arch-114060--a-saved-retention-holds-for-the-next-removal-of-a-run)). The
    administrator's value of the installation is read again too, under a shared lock of its row, and then holds in the same way; a run
    stores the 90 days where nothing was saved yet, so there is a row from the first run on. A dry run stores nothing. A save waits for a
    removal that goes by the value; a wait that runs out answers `503 change_in_progress` with `waitedFor: "oci_settings"`.
    A value the configuration declares changes with the process and is not read again.
  - A run removes at most 10,000 manifests (a constant): the first run after the window of many marks ran out leaves the rest to the
    next hourly run. **An operator runs the task with `{"dryRun": true}` first** (`POST /api/v1/system/tasks/oci-sweep/run`): its
    result counts what no tag reaches, what it would mark and what it would remove. On an installation that holds untagged manifests
    when this is first deployed, the first run only marks them, so they go a window later, all on the same day.
  - A pull by digest a Bastion serves from its cache reaches the main installation by the Bastion's reports ([bastion.md](../bastion.md)
    R-BAS-140). While a registration that distributes the repository is overdue (`BastionServedUnknown`: its last report older than
    15 minutes) or lost a download it served within the window, the pulls of the window are not known: the manifest phase removes
    nothing in that repository, the run's result names it under `held` with the reason and the run logs it, and a later run sweeps it once
    the reports go through ([served.go](../../../internal/formatdata/oci/served.go)). The blob phase is not held: no pull by digest
    reaches a layer no manifest references.
  - A remote repository's manifests are cache entries and are never removed by the window (D11); its cache cleanup is R-STOR-045
    and the cleanup rules (W-82). H-580 closed on 2026-12-05.

Acceptance criteria:

- Deleting a multi-platform index by digest removes the index and both children; a child that a second index also lists stays.
- `DELETE` of a child digest while its index exists answers 409 `DENIED`.
- The conformance suite's content-management category passes with `OCI_DELETE_MANIFEST_BEFORE_BLOBS=1` (R-OCI-035).

### R-OCI-019 · Unreferenced blobs
Priority: **P1** · Covers: PKG-DOCKER-019, PKG-DOCKER-031

- A blob item of a name that no manifest of the name references, and that is older than
  `oci.unreferenced_blob_grace` (# default (proposed) `24h`; it must exceed `storage.uploads.session_max_age`), is removed by
  the periodic job `oci-sweep` (queue `maintenance`, every hour, `exclusive`; R-ARCH-016). The grace keeps the blobs of a push
  whose manifest has not arrived yet, measured from the creation of the blob item: a blob that is older and is reused is not
  protected ([H-643](../../security/oci-content.md#h-643--a-blob-reused-after-the-grace-can-be-swept-before-its-manifest-arrives)).
- The job removes the blob items of a name in a transaction of their own that locks the package row of the image name when it has one (a name
  that holds only blobs has none, and none is made: the rows of the blobs arbitrate) and reads the references again, and it leaves a blob whose digest an unfinished upload session of the name holds (Q-OCI-71); it removes through
  the item store as the system actor `removal`, so the audit trail and the refusals of R-OCI-018 apply. The task `oci-sweep` is
  scheduled in `maintenance.tasks` (default `0 * * * *`), and `quader_oci_sweep_blobs_removed_total` counts what it removed
  (R-OCI-034).
- The frame is [layersweep](../../../internal/formatdata/layersweep/layersweep.go), which Ollama's sweep shares
  ([ollama.md](ollama.md) Q-OLL-80): `artifact.deleted` carries `reason: unreferenced`, and while deletions are paused (R-HA-025) neither phase
  removes anything and the run ends with `paused`.
- **A name that holds a manifest without its row keeps every file** ([Q-OCI-71](#q-oci-71--the-sweep-removes-one-blob-item-per-transaction-under-the-lock-of-the-names-package-and-reads-the-references-again)):
  the row says which layers the image names, so without it neither phase removes or marks anything below the name. The run logs the name once
  at `warn` and lists the repository in `held`. At its end it **reads the stored manifest again and writes the row its bytes say**
  ([Q-OCI-362](#q-oci-362--the-sweep-writes-the-row-a-stored-manifest-lost)), and the next run sweeps the name again. A manifest it cannot read
  again, or whose layers are gone, is logged with the reason; a push of the image writes its row.
- The blob object itself is collected by the garbage collection of R-STOR-024 once no item references it.
- A remote's cached blobs are not swept: they are cache entries, evicted by R-STOR-045.
- The same task's first phase is the retention of untagged manifests (R-OCI-018): the manifests it removes free their layers for the
  blob phase of the same run. Its result holds `scanned`, `removed` and `kept` of the blobs and `manifestsUnreachable`,
  `manifestsMarked`, `manifestsRemoved`, `manifestsKept` and `bounded`, and `held`, the repositories it left in part with the reason;
  `{"dryRun": true}` (`dryRun` in the result) counts and changes nothing. `quader_oci_sweep_manifests_removed_total` counts the manifests it removed.

Acceptance criteria:

- A blob uploaded and never referenced is gone from `<name>/_blobs/` after the grace and a sweep (fake clock), and the object
  after the next collection; a blob referenced by a manifest stays.
- An image, or an index, without its row keeps every layer and every image of its name through a dry run and a run, the neighbour name is
  swept, and the run that reads the image again leaves the name to the next one, which sweeps it as before; an image deleted twice whose one deletion was purged and whose other
  one was restored is served whole after a sweep (`TestR_OCI_019_TheSweepRemovesOnlyUnreferencedBlobsAfterTheGrace`, `ocilocal`).
- An untagged manifest marked and created longer than the window ago is removed with its layer in one run; one pulled by digest within
  the window stays and counts as kept; a tag pushed again clears the mark; a dry run changes nothing; a repository's own value wins
  (`TestR_OCI_018_AnUntaggedImageGoesAfterTheWindowUnlessPulledByDigest`, `test/integration/ocilocal`, about 4 s, bytes; the decision
  over the graph `TestR_OCI_018_*` in [untagged_test.go](../../../internal/formatdata/oci/untagged_test.go), milliseconds).
- A tag in the trash keeps its manifest, and a manifest in the trash is neither marked nor removed, nor is a layer it alone names; a mark
  from before the trash is cleared; a run while deletions are paused removes nothing (`TestR_OCI_018_WhatTheTrashHoldsIsReachable`, `test/integration/ocilocal`, about 3 s, bytes).

### R-OCI-020 · Limits for untrusted content
Priority: **P1** · Covers: PKG-OCI-007

Every manifest, pushed or fetched, is untrusted input (R-ARCH-028):

- A manifest is read by the manifest parser (`internal/formats/oci/manifest`, Q-OCI-60) within 4 MiB (`Descriptor.MaxDocumentBytes`),
  JSON nesting of 32 levels, at most 10,000 descriptors and 100,000 JSON values, after the scan of `untrusted.CheckJSON`; annotations
  count towards the bytes. A bound that is crossed is 413 `SIZE_INVALID`, a document the parser will not read 400 `MANIFEST_INVALID`.
- Every parse of a manifest, at a push, a remote's fetch, the link of a member's manifest and on a screen, is charged to the replica's
  memory guard before it starts: 600 bytes for each value and twice the body
  ([Q-ARCH-169340](../architecture.md#q-arch-169340--the-parse-of-a-manifest-is-charged-by-its-number-of-values)). A push that finds
  no room within 2 s is 503 `UNAVAILABLE` with `Retry-After: 1` ([architecture.md](../architecture.md) R-ARCH-005,
  [Q-ARCH-1080](../architecture.md#q-arch-1080--the-work-memory-of-a-request-is-charged-to-the-guard-before-the-work-starts)).
- Every digest in a descriptor is validated by the grammar of R-OCI-002 before it is used as a path segment; nothing of a
  manifest is ever used as a file-system path.
- A layer is stored by its digest and never opened by Quader, so the symbolic links a layer holds are never met by its readers; the image
  scan's analyser reads layers in its own unit (Q-ANS-91 of [ansible.md](ansible.md#q-ans-91--a-symbolic-link-that-stays-inside-a-collection-is-admitted-and-never-followed)
  needs no counterpart here).
- A fetched manifest is accepted only when its SHA-256 equals the digest it was asked by, or the `Docker-Content-Digest` the
  upstream announced for a tag; otherwise the fill answers 502 and stores nothing (R-REPO-041,
  [Q-OCI-120](#q-oci-120--the-digest-a-tag-announces-is-checked-by-a-reader-around-the-response-body)).
- Tags list and catalog documents of an upstream are read within 4 MiB and 100,000 entries; a referrers answer of an upstream
  within 4 MiB.
- Token responses of an upstream's realm are read within 64 KiB; a token longer than 16 KiB is refused.
- Blobs are not parsed by the registry; layers are never unpacked.

Acceptance criteria:

- The conformance kit's crafted inputs for the format (a manifest nested 100,000 deep, one with 20,000 layers, a 5 MiB index,
  a descriptor digest `sha256:../../x`) are refused with 400 or 413 by the parser's bounds, before any referenced blob is looked up
  (which is what keeps a refusal within 5 s, [Q-OCI-151](#q-oci-151--refused-within-5-s-is-proven-by-where-the-refusal-happens-not-by-a-wall-clock-on-a-shared-runner)),
  and the replica's RSS stays within 512 MiB of its baseline.

### R-OCI-021 · Remote repository: upstream and its token handshake
Priority: **P1** · Covers: PKG-DOCKER-033, PKG-DOCKER-038, PKG-OCI-003

- `remote.url` is the registry's origin, optionally with a path that is a **namespace prefix**: every image name is requested
  as `<path>/<name>` (`https://ghcr.io/acme` serves `app` from `ghcr.io/acme/app`; another Quader's virtual repository is
  `https://other.example.com/web/docker`) (Q-OCI-13).
- **Token handshake** (R-REPO-033: the protocol's handshake belongs to the format, its I/O to the core). An upstream answer 401
  with `WWW-Authenticate: Bearer realm=…,service=…[,scope=…]` makes the remote engine ask the format for the token request
  (the realm, the service, the scope `repository:<prefixed name>:pull`), send it through the repository's upstream client and
  retry the request once with `Authorization: Bearer <token>`. The realm's host must be the upstream origin or an
  `extraHosts` entry (`foreign_host_denied` otherwise); the repository's credential goes to the realm as Basic only when that
  host is the upstream origin or an `extraHosts` entry with `sendCredentials: true` (R-REPO-033), otherwise the request is
  anonymous. A `Basic` challenge is answered with the repository's credential under the same host rule.
- **Upstream tokens** are kept in the replica's memory per repository, configuration version, scope, token service and credential,
  until 10 s before the answer's `expires_in` (60 s when absent); they are never written to PostgreSQL or Valkey (R-OCI-032). The
  engine remembers the last challenge of the repository and asks the format before a request, so that only the first request of a
  replica and configuration version is challenged ([Q-OCI-82](#q-oci-82--the-engine-asks-the-format-before-a-request-with-the-last-challenge-so-only-the-first-request-of-a-replica-is-challenged)): the
  adapter takes the scope from the request and only the realm and the service from the challenge, the engine uses a token of that
  scope from the cache or fetches one first, and sends the request with it. The remembered challenge is only a hint and never the
  answer: when the pre-emptive handshake fails the request is sent without a token, and a `401` runs the handshake with its own
  challenge, which replaces the remembered one. A cached token that the registry refuses is dropped and the handshake runs once more;
  a fresh token that is refused leaves the `401` as the answer when the `401`'s own challenge names the same token service and key.
  The token goes to the registry's origin only (R-REPO-033).
- **The presets' hosts** (R-REPO-062, R-REPO-024): Docker Hub's `auth.docker.io` and GitLab's `gitlab.com`, each with
  `sendCredentials: true` (the registry's realm); Quay's and ghcr.io's realms are on the registry's origin. The host Docker Hub redirects blob downloads to (`production.cloudfront.docker.com`, seen on 2026-11-08 with one
  anonymous request: a blob `GET` answered `307` to it) is not listed, because `extraHosts` does not gate redirects
  ([Q-OCI-125](#q-oci-125--extrahosts-do-not-gate-redirects-so-the-docker-hub-defaults-list-the-realm-only));
  each preset names the hosts that receive credentials (`catalog.UpstreamPreset.ExtraHosts`, Q-OCI-13, Q-REPO-322).
- **The upstream test** (R-REPO-024) requests `/v2/` at the root of the host: the path of `remote.url` is the namespace prefix of image names, not a
  base of the API ([Q-REPO-281](../repositories-and-proxy.md#q-repo-281--the-probe-of-the-registry-root-format-is-at-the-root-of-the-host)). A registry answers it `401` with a
  Bearer challenge to a client with no token; that passes the stage HTTP, and the stage Credential reads the challenge's realm and asks the
  token service once without a scope for a typed credential, as R-REPO-064 says
  ([R-REPO-064](../repositories-and-proxy.md#r-repo-064--the-upstream-test-follows-a-token-handshake-and-names-the-token-service),
  [Q-REPO-325](../repositories-and-proxy.md#q-repo-325--the-upstream-test-runs-a-registrys-login-for-a-typed-credential)); with
  `authMode: bearer` there is no handshake and the same answer means the stored token was refused (the stage Credential fails with
  `credential_refused`).
  A web page below `500` at `/v2/` without a Bearer challenge gives the hint `oci_registry_expected` (Quay answers `401` with the
  challenge and a `text/html` body, which is a registry's answer [V-live 2026-12-17]) ([ADR-329](../../decisions.md#adr-329--the-upstream-test-asks-the-format-what-the-probes-answer-says-of-the-address)): the host is a website, not a
  registry's API (`https://docker.io/` answers one with `200`; Docker Hub's API is `https://registry-1.docker.io/`).
- `authMode: bearer` sends the stored secret as a static bearer token and runs no handshake.
- A write (blob upload, manifest push) to a remote repository answers 405 `UNSUPPORTED`.

Acceptance criteria (integration, the counting stub registry of R-OCI-035):

- Against the stub with its realm on a second host and `authMode: basic`, a pull through `docker-hub` succeeds; the realm records
  `Authorization: Basic …` and the registry host records only `Bearer` after the first 401.
- With the realm host not in `extraHosts`, the fill answers 502 `foreign_host_denied` and the realm host records nothing.
- Within the token's lifetime a second pull of another layer sends no token request; on another replica it sends one.

### R-OCI-022 · Remote repository: manifests by tag and by digest
Priority: **P1** · Covers: PKG-DOCKER-017, PKG-DOCKER-034

- A manifest by tag is the metadata document `<name>/_tags/<tag>`: fetched with `GET /v2/<prefix/name>/manifests/<tag>` and
  `Accept` listing the four manifest types of R-OCI-013 (so the upstream returns its index, not a platform manifest it picked),
  stored byte for byte with the upstream's `Content-Type` (kept in the cache entry's `media_type` and served as the stored media
  type), and fresh for the metadata period (# default (proposed) 300 s).
- **Revalidation by `HEAD`** (Q-OCI-13). An expired tag document is revalidated with `HEAD` on the same URL: a
  `Docker-Content-Digest` equal to the stored manifest's digest renews its freshness without a body; another digest, or an
  answer without the header, fetches the manifest with a `GET` that carries no validator of the stored copy; a `404`, `410`, `429` or `5xx` to the `HEAD` is read by the engine's
  rules for a failed revalidation ([Q-OCI-81](#q-oci-81--a-head-that-is-not-a-2xx-is-the-engines-answer-and-a-2xx-that-is-not-unchanged-is-a-get)).
  Docker Hub counts `GET` of manifests against its pull limit and
  not `HEAD` ([Docker Hub usage](https://docs.docker.com/docker-hub/usage/pulls/)), so an unchanged tag costs no pull.
- A manifest fetched by tag is also served by its digest from the cache: a later `GET …/manifests/<digest>` sends no upstream
  request. The format names the digest path as an alias of the fetched document (`Prepared.Aliases`), and the engine enters it in
  the fill transaction as an item for the same blob and an artifact cache entry (Q-OCI-25); the manifest row is written for the alias
  by the hook, with the origin `fill`.
- A manifest by digest is content: fetched once, verified against the digest (R-OCI-020), never revalidated.
- A read by tag or digest that `onMissingData: block` refuses until the image is scanned starts the image's download in the background
  ([Q-REPO-8570](../repositories-and-proxy.md#q-repo-8570--a-read-refused-until-its-image-is-scanned-downloads-the-image)), so a later try passes or is refused on a verdict.
  A digest the repository does not hold is first fetched from the upstream and stored, into nobody's response: one the upstream does not
  have answers `404 MANIFEST_UNKNOWN` and is not "not scanned yet"; one it has is judged as stored, so an index or an artifact that is no
  image is served at once and an image is refused and downloaded
  ([Q-OCI-70660](#q-oci-70660--a-digest-is-called-not-scanned-yet-only-when-the-repository-or-its-upstream-has-it)).
- **A remote that passes artifacts through** (`cache.storeArtifacts: false`, [repositories-and-proxy.md](../repositories-and-proxy.md)
  R-REPO-044) passes a manifest by digest and a blob (R-OCI-023) through and keeps a tag's manifest as above, a metadata document with its
  digest's alias, so a pull by tag costs the tag's period one request and the manifest's row is written; it fetches no signature and its
  images are not scanned ([Q-OCI-352](#q-oci-352--a-remote-that-passes-artifacts-through-keeps-a-tags-manifest-and-passes-the-rest)).
- A tag the upstream does not have answers 404 `MANIFEST_UNKNOWN` and is remembered for the not-found period (# default
  (proposed) 300 s, R-REPO-028).
- The upstream's schema 1 manifests are not served: the fill answers 502 with `MANIFEST_INVALID` in the detail and stores
  nothing.
- A manifest is filled only as the type it is: its `Content-Type` is one of the four manifest types, and the document reads as that
  type (its `mediaType` member, or by its fields when it has none), as a push requires (R-OCI-013). Otherwise the fill answers 502
  with `MANIFEST_INVALID` in the detail and stores nothing, so the type stored and served is the type the rows read.

Acceptance criteria:

- `docker pull …/docker-hub/library/alpine:3` twice within 300 s: the stub records one `GET` of the tag manifest. After 300 s
  with the tag unchanged, the next pull records one `HEAD` and no `GET`; after the stub moves the tag, one `HEAD` and one
  `GET`.
- `crane manifest …/docker-hub/library/alpine@<digest of the tag>` after the tag pull records no upstream request.
- The stub answering a tag with bytes whose SHA-256 differs from its `Docker-Content-Digest` makes the pull fail with 502 and
  stores nothing.

### R-OCI-023 · Remote repository: blobs
Priority: **P1** · Covers: PKG-DOCKER-017, PKG-DOCKER-019

- A blob is content `<name>/_blobs/<digest>`, filled through the remote request path (R-REPO-025) with the cross-replica
  flight of R-REPO-026: concurrent pulls of one layer on several replicas cause one upstream request. The fill verifies the
  SHA-256 against the digest (R-REPO-041, `VerifyAnnouncedDigests`). A pull that asks for a layer while the background download of its own
  probe (R-REPO-065) transfers it takes that fetch over, unless it is almost done or has staged what the pull asks for (R-REPO-078 rule 1): the
  upstream then sees a cut request and the client's
  ([Q-OCI-361](#q-oci-361--the-layers-of-a-pull-are-counted-at-a-remote-without-the-probes-download)).
- A blob is fetched once per remote, not once per image name: when a manifest recorded for the name names the digest and another name
  of the same remote holds it, the stored blob is linked to `<name>/_blobs/<digest>` without an upstream request or a copy
  ([Q-OCI-280](#q-oci-280--a-remote-links-a-blob-another-image-name-holds-instead-of-fetching-it-again)).
- Upstream redirects (R-REPO-039) are followed up to `proxy.max_redirects` hops, over `https`, through the egress rules; `extraHosts` does not
  gate them (Q-OCI-125). Credentials never go to a redirect target that is not a `sendCredentials` host, and a token goes to the origin only.
- `HEAD` of a blob that is not cached is answered from the upstream's `HEAD` without a fill.
- An upstream manifest that names a foreign layer is not stored and answers 502 (R-OCI-056); Quader never fetches `urls`
  ([Q-OCI-315](#q-oci-315--foreign-by-media-type-only-and-no-url-is-ever-fetched)).

Acceptance criteria:

- Six concurrent `docker pull` of one image through `docker` on three replicas, the remote's `downloadOnProbe` off: the stub records each
  layer once.
- The stub redirecting blobs to its third host (the blob CDN, after the registry and the realm): the layer is cached and the CDN host records no `Authorization`.
- `library/app:1` and then `app:1`, one image under two names, through one remote: the stub records each blob once and no blob request under
  `app` (`TestR_OCI_023_TwoImageNamesSharingALayerFetchItOnce`).

### R-OCI-024 · Remote repository: tags list and referrers
Priority: **P1** · Covers: PKG-DOCKER-022, PKG-OCI-009

- The tags list of a name is the metadata document `<name>/_taglist`: the upstream's answer to `tags/list?n=10000`, kept for the
  metadata period, with the member `x-quader-truncated` added when the upstream cut its answer
  ([Q-OCI-122](#q-oci-122--a-stored-tags-list-records-that-the-upstream-cut-it)). It is the package document of the format (R-ARCH-008): an upstream 404 marks the name gone (R-REPO-029) and
  it is what the shadowing check probes (R-REPO-048).
- The tags list a remote serves, directly and to a virtual repository's merge, is the stored list plus the tags whose documents the
  remote holds and the list lacks (`OCIRemoteHeldTags`, one indexed statement), so a tag the upstream removed stays listed while it is
  served ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-494).
- A client's `tags/list` with `n` and `last` is answered from that document. The page is filled from the tags the caller may read, in
  chunks, as the local class does (Q-OCI-76): a tag the caller may not read is in no page and its name in no `Link`, and the `Link` names the last
  tag listed. When the upstream cut its answer and the window reaches the end of the stored tags, the page is continued with the upstream's own
  pages after the last tag taken, at most eight for one request of a client (Q-OCI-150), passed through as volatile queries (R-ARCH-013, `n` 1,000, kept for the metadata period); the upstream's `Link`
  does not reach the format, so Quader's `Link` is set only if a further tag the caller may read follows, or if none was found within the eight
  upstream pages or the 10,000 tags one request reads, or the upstream failed while a full page asked it for one
  ([Q-OCI-47280](#q-oci-47280--a-page-of-tags-links-to-a-next-page-only-if-the-caller-finds-a-tag-there)). An empty page of the upstream
  ends the list. Offline, with the circuit open, or for a caller who may not fill the repository, the stored window answers and no
  pass-through is sent ([Q-OCI-128](#q-oci-128--a-remote-that-cannot-ask-its-upstream-answers-with-what-it-stores)).
- Referrers of a remote are the first page of the upstream's answer, at most 1,000 descriptors and 4 MiB, passed through as a volatile
  query, cached for the metadata period and filtered for the caller (Q-OCI-123); a `Link` of the upstream to a further page is not followed;
  a descriptor is listed without content it embeds (`data`), which the client fetches by the digest (Q-OCI-47190);
  an upstream 404 is answered 404, so that the client falls back to the tag schema through the same remote (Q-OCI-15), and so is an answer that
  cannot be had (offline, circuit open, a caller who may not fill, or an upstream that was asked and failed, [Q-OCI-204](#q-oci-204--the-referrers-of-a-remote-whose-upstream-was-asked-and-failed-are-404)): an empty index would say that nothing refers to the digest (Q-OCI-128). The
  manifests a client then fetches by digest are cached like every manifest. Quader writes no receipt referrer in a remote and appends
  none to an upstream's answer ([signatures.md](../signatures.md) R-SIG-054,
  [Q-SIG-183](../signatures.md#q-sig-183--the-referrer-stands-in-a-local-repository-only-a-remotes-and-a-virtuals-images-are-attested-through-the-api)):
  a remote's image is attested through the API, so no answer of Quader's own hides the upstream's tag schema.

Acceptance criteria:

- `curl …/docker-hub/library/alpine/tags/list?n=5` answers the stub's first five tags and a `Link` to Quader's address; the
  stub records one request for the document within the period. A full page links only to a page with a tag of the caller's
  (`TestR_OCI_024_ALinkIsSetOnlyIfAReadableTagFollows`, unit).
- Against a stub without the referrers API, `GET …/referrers/<d>` answers 404; against one with it, the stub's index.

### R-OCI-025 · Remote repository: Docker Hub
Priority: **P1** · Covers: PKG-DOCKER-034, PKG-DOCKER-035

- **`library/`.** For a remote whose upstream host is `registry-1.docker.io`, a one-component name `<n>` is the name
  `library/<n>`: in the upstream request, in the cached path and in the package row, so `…/docker-hub/nginx` and
  `…/docker-hub/library/nginx` resolve to one cached copy (Q-OCI-14). No other upstream gets the mapping, and neither does a Docker Hub URL with a
  namespace prefix (`https://registry-1.docker.io/bitnami`: `nginx` is `bitnami/nginx`) ([Q-OCI-129](#q-oci-129--the-library-mapping-is-for-docker-hub-itself-and-a-read-is-decided-on-both-spellings-of-the-name)).
- **One package.** `library/<n>` is the image's name everywhere: every decision of a read, the package rows, a delivery rule, a
  registry token's grant and the package a Bastion's answer names; through a virtual repository that package is the name the client typed. A rule written for either spelling applies to it: a pattern or an
  exclude of a grant, a token scope or an exposure rule, a claim, a delivery rule and the mirror's scope
  ([Q-OCI-279](#q-oci-279--an-official-image-of-docker-hub-is-one-package-and-a-rule-of-either-spelling-applies-to-it)).
- **Rate limits.** An upstream `429` reaches clients as R-REPO-029 says (the stored copy while it lasts, else 503 with
  `Retry-After`, code `TOOMANYREQUESTS`, R-OCI-008) and reaches a mirror as a rate-limit answer of R-REPO-054. The quota header
  `RateLimit-Remaining` is read by its integer before the first `;`, so Docker Hub's `0;w=21600` counts as 0 (a correction of the
  parser of R-REPO-054 that every format shares).
- Authenticating the remote to Docker Hub (`authMode: basic` with a Docker Hub user and access token) is what the guide
  recommends for every Docker Hub remote that serves more than a few pulls per hour, and for every mirror (R-OCI-030).

Acceptance criteria:

- `docker pull …/docker-hub/nginx:1` and `docker pull …/docker-hub/library/nginx:1` store one tag item
  `library/nginx/_tags/1`; the stub (configured as `registry-1.docker.io` through the test resolver) records one manifest `GET`.
- The stub answering `429` with `RateLimit-Remaining: 0;w=21600` and no `Retry-After` to a pass is counted with the reason
  `quota_header` in `quader_mirror_rate_limited_total`.

### R-OCI-026 · Mirror settings of an OCI remote
Priority: **P1** · Covers: quader-only

A remote repository of the format runs in either mode of R-REPO-050. What a mirror of a registry discovers and keeps is in the
section [Mirror discovery](#mirror-discovery) (Q-OCI-16); its own settings are the member `oci.mirror` of the repository's
format settings (R-REPO-004), present in both modes and effective in mode `mirror`, and the member `oci.platforms`, which a pass and
the background download of a probed tag read ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-065,
[Q-OCI-223](#q-oci-223--the-platforms-of-an-index-are-one-list-per-remote-repository-linuxamd64-and-linuxarm64-by-default)):

| Member (`oci.mirror.…`) | Meaning | Default (proposed) | Range |
|---|---|---|---|
| `tags` | Tag patterns (`*` and `?`, R-AUTHZ-005 syntax) a tag must match to be mirrored; a pattern without a wildcard names a tag that is always kept | `["latest"]` | 1–64 patterns |
| `excludeTags` | Tag patterns that are never mirrored | `[]` | 0–64 |

| Member (`oci.…`) | Meaning | Default | Range |
|---|---|---|---|
| `platforms` | Platforms (`os/arch` or `os/arch/variant`) of an index whose manifests the repository downloads ahead: a mirror's passes and the background download of a probed tag; empty is every platform | `["linux/amd64", "linux/arm64"]` (the owner, 2026-11-19) | 0–32 |

- The generic members keep their meaning: `maxVersionsPerPackage` is the number of newest tags kept per image among the tags
  matched by a wildcard pattern, by the tag order of Q-OCI-17 (a tag an exact pattern names is kept besides them, Q-OCI-180); `includePrereleases` decides about tags the tag order marks as
  pre-releases; `maxBytes` bounds the repository's bytes (R-REPO-052).
- `oci.mirror` decides what the mirror covers like `remote.mirror.include` does ([remote-curation.md](../remote-curation.md) R-CUR-017), so the rule of
  R-REPO-050 that keeps `remote.mirror.include`, `remote.url` and `remote.extraHosts` for an Owner without `repositories:write-config` keeps
  `<format>.mirror` as well (Q-OCI-22).
- Docker Hub as upstream: R-REPO-052's bound applies unchanged (`remote.mirror.include` names images, or `maxBytes`); the default
  `tags: ["latest"]` bounds the tags of each image.

Acceptance criteria:

- A remote created without `oci` mirrors with `{"tags": ["latest"], "excludeTags": []}` and the platforms `["linux/amd64", "linux/arm64"]`:
  the format reads the defaults of a member the document leaves out (the stored document stays without it, Q-OCI-184).
- `"platforms": ["linux"]` answers 422 `invalid_value` at `/oci/platforms/0`; `oci.mirror.platforms` is no member (422 at `/oci/mirror`).
- An Owner of project `web` without `repositories:write-config` patching `oci.mirror.tags` of the mirror `docker-hub-mirror`
  gets 422 `admin_only`.

### R-OCI-027 · Virtual repository: resolution
Priority: **P1** · Covers: PKG-DOCKER-039, PKG-OCI-004

Virtual resolution follows R-REPO-019 with these format rules (Q-OCI-18):

| Request | Strategy |
|---|---|
| Manifest by tag (`GET`, `HEAD`) | The first member that has the tag, local members first in member order, then remote members in member order, each remote through the remote request path (fresh copy, revalidation or upstream fetch for a caller who may fill it, R-REPO-025); a remote member's stored tag is not preferred over an earlier member's upstream |
| Manifest or blob by digest | The three artifact tiers of R-REPO-019 step 6: identical bytes wherever they are found |
| Tags list | The union of the members' tags of the name, sorted, deduplicated, paged by R-OCI-015 |
| Referrers | The union of the members' descriptors for the digest, deduplicated by digest, filtered and paged by R-OCI-016 |
| Catalog | Not answered for a virtual repository (R-OCI-017) |

- Pin rules and namespace claims (R-REPO-023) apply to image names as the client addresses them at the virtual repository:
  a claim of `acme/*` for `docker-local` keeps every remote member from serving `acme/app` through `docker` (dependency
  confusion for images). For a member that is a remote of Docker Hub a claim or a pin rule on `nginx` or on `library/nginx` decides both
  names, since they are one image there; for every other member it decides the name as written ([Q-OCI-37920](#q-oci-37920--a-claim-or-a-pin-rule-on-either-name-of-an-official-image-decides-both-for-a-docker-hub-member)).
- `Quader-Resolved-From` names the member that answered (R-REPO-019); an endpoint with exposure rules sends none and words a member's failure and a
  member's refusal by its delivery rules as the addressed repository's (R-EP-018).
- Tag resolution by push time across members (PKG-DOCKER-040) is not offered
  ([Q-OCI-316](#q-oci-316--no-tag-resolution-by-push-time)).
- **How the walk answers** ([Q-OCI-160](#q-oci-160--the-virtual-class-walks-the-members-itself-and-merges-one-document-the-tags-list),
  [Q-OCI-162](#q-oci-162--a-miss-goes-on-to-the-next-member-a-failure-is-the-answer-only-when-nothing-serves)). The request is decided on the virtual
  repository first (grants, the endpoint's exposure, the repository's patterns), then planned: the pin rules, the claims and each repository's
  patterns in the names of the member they decide; every member answers
  through the handler a direct request meets, on a request made for the member, so the addressed repository of each decision stays the virtual one. A rule of the virtual repository is read in the names of the member it decides: `nginx` and `library/nginx` are one image
  for a Docker Hub remote and two for every other member ([Q-OCI-29060](#q-oci-29060--a-rule-of-a-virtual-repository-is-read-in-the-names-of-the-member-it-decides)). The walk goes on only at an answer it names ([Q-OCI-245](#q-oci-245--the-walk-goes-on-only-at-a-miss-or-a-failure-it-names)).
  A member that does not have the item (`404`), that the caller may not read in (`403 forbidden`), or whose cache the caller may not fill
  (`403 populate_not_permitted`), is a miss and the walk goes on; a member that cannot be asked (`502`, `504`, `503` with
  `upstream_assumed_offline`, `upstream_pause`, `upstream_rate_limited` or `unavailable`) or whose stored object is lost (`content_unavailable`) is
  remembered, and its failure is the answer only when no member serves the item (`404` would be a false statement about an item that may
  exist). Every other answer of a member ends the walk with that answer: a block (`403` with `vulnerability_blocked`,
  `vulnerability_data_missing`, `malware_found` or `malware_not_checked`), a pending malware verdict (`503 malware_check_pending`), the
  signature gate's `403 signature_not_verified` and `503 signature_check_pending`, and any refusal written later, because the member that
  holds the item decides ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-015, [malware-scanning.md](../malware-scanning.md)
  R-MAL-018, [signatures.md](../signatures.md) R-SIG-065, [Q-OCI-240](#q-oci-240--a-block-of-a-member-ends-the-walk)). A remote member answers `vulnerability_data_missing` only for a manifest that it or its upstream has
  ([Q-OCI-70660](#q-oci-70660--a-digest-is-called-not-scanned-yet-only-when-the-repository-or-its-upstream-has-it)).
  A member that cannot be asked holds nothing of the digest: the walk goes on as by tag, and the member that serves decides under its own
  setting. A virtual repository holds images back until their scan only where each of its remote members is set to. A digest is taken in three passes: the local members, the caches of the remote members, then the upstreams of
  the remote members the caller may fill.
- **Lists** ([Q-OCI-161](#q-oci-161--the-tags-list-and-the-referrers-of-a-virtual-repository-are-unions-decided-for-the-caller-in-every-member-and-on-the-virtual-repository)).
  The tags list is the union of the tags each member holds and the caller may read in it, read again on the virtual repository itself, sorted, without repeats,
  paged as R-OCI-015 (`404 NAME_UNKNOWN` when no member holds anything of the name). A remote member contributes the tags list it stores (or, for a caller
  who may fill it, what its upstream answers for the metadata period) and not the upstream's further pages. A remote member the caller may not fill
  contributes only the tags whose manifest it has stored, the tags the caller can pull from it
  ([endpoints.md](../endpoints.md) Q-EP-97). The referrers are the union of the members'
  descriptors, deduplicated by digest, in digest order, filtered and paged as R-OCI-016; a virtual repository without a local member whose remote members
  have no referrers API answers `404`, as a remote does.

Acceptance criteria:

- `app:1` in `docker-local` and in the stub behind `docker-hub`: `docker pull …/docker/app:1` gets the local image
  (`Quader-Resolved-From: docker-local`).
- A claim `acme/*` for `docker-local`: `…/docker/acme/tool:1`, which only the stub has, answers 404, and the stub records no
  request.
- `tags/list` through `docker` lists the union of `docker-local`'s and the stub's tags of the name.
- A manifest blocked by a confirmed finding in `docker-local`, while the stub behind `docker-hub` serves the same tag, answers `403 DENIED` through `docker`,
  and the stub records no request (the OCI area, about 2 s, bytes; the malware gate's case is [malware-scanning.md](../malware-scanning.md) R-MAL-018's).
- With two remote members, the first in member order is asked first although the second holds a stored copy of the tag; a digest that only the second
  holds in its cache is served from it before the first member's upstream is asked, and the first member's stub records no request.
- With two remote members, the first with `onMissingData: block`: a digest only the second's upstream has is served by the second, the
  first's stub records one `GET`, and no `vulnerability.download_blocked` is written; a digest both have answers `403 DENIED` with one
  event, and the second's stub records no request (area `ocivirtual`, about 2 s, kilobytes).

### R-OCI-028 · Virtual repository: pushes through a virtual repository
Priority: **P1** · Covers: PKG-DOCKER-018, PKG-DOCKER-039

- Uploads, mounts and manifest pushes to a virtual repository are executed on its deploy target (R-REPO-021). The write routes serve the class
  virtual and the handler resolves the target ([ADR-180](../../decisions.md#adr-180--the-oci-write-routes-serve-the-class-virtual-and-the-handler-resolves-the-deployment-target)),
  so the repository the client addressed stays the addressed one: upload locations stay below the virtual repository's address and the
  session records it as the addressed repository and the target as the repository it writes to (R-OCI-011). A virtual repository without a deploy
  target takes no write: the decision point answers it 405 `UNSUPPORTED` (`no_deploy_target`) before a handler runs, and a registry token
  carries `push` for a caller with `pull` on it so that the push reaches that answer ([Q-REPO-549](../repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)); the handler's 405 is the defence
  behind it.
- **Linking from members** (Q-OCI-18). Docker asks `HEAD …/blobs/<d>` before uploading and skips a blob the virtual answers
  200 for, which a member other than the target may have answered. A manifest push through the virtual repository therefore
  links each referenced blob or manifest that the target lacks from the member that holds it (a local member, or a remote
  member's cache, never an upstream fetch), when the caller may read it there, before the reference check of R-OCI-013 step 4;
  only then is a missing one `MANIFEST_BLOB_UNKNOWN`. The source of the link is the virtual repository by name, so it is resolved as a pull would
  be (the routing of the name, the per-member read check, the claims, the block of a finding); an index's manifests are linked after the blobs
  they name, to a depth of four ([Q-OCI-164](#q-oci-164--the-link-step-reads-the-virtual-repository-by-name-and-links-an-indexs-manifests-after-their-blobs)).
- `DELETE` of a manifest or a blob through a virtual repository answers 405 `UNSUPPORTED`; cancelling an upload session
  through it acts on the session's target (R-OCI-011).

Acceptance criteria:

- `docker push …/docker/app:2` stores the image in `docker-local`; an image based on a layer that `docker-hub` cached is pushed
  through `docker` without uploading that layer, and `docker pull …/docker-local/app:2` succeeds.
- With the deploy target removed, `docker push …/docker/app:3` fails with 405 `UNSUPPORTED`, whose message says that `docker` has no deployment
  target, with a registry token and with a Quader token alike.
- A first upload through `docker` records `docker` as the addressed repository and `docker-local` as the target, its `Location` names `…/docker/…`, and
  cancelling it through `docker` acts on the session. `DELETE …/docker/app/manifests/1` answers 405 `UNSUPPORTED` and deletes nothing.

### R-OCI-029 · Bound hosts: the Docker Engine mirror
Priority: **P1** · Covers: PKG-DOCKER-005, PKG-DOCKER-008

- On a host whose root is bound to an OCI repository R (`host_roots`, R-EP-006), `/v2/<name>/…` is the distribution API of R
  with the image name as sent, the token service and the version check are that host's, and scopes name `<name>` without a
  prefix (R-EP-007). A Docker Engine with `registry-mirrors: ["https://mirror.example.com"]` pulls Docker Hub images through R.
- The format declares `/v2/` as its bound-host prefix; the core's dispatcher fixes the repository from the binding and runs
  authorization and exposure on it exactly as for an unbound address. A Bastion whose base URL is a bound host serves the mirror too: the
  handshake names the bound repository ([bastion.md](../bastion.md#r-bas-057--format-facts-at-the-bastion-the-handshakes-format-table-and-bound-hosts)
  R-BAS-057).
- A binding to a repository that does not exist or is not of the format behaves as no binding (R-EP-006): the dispatcher reads
  it per request, through the repository reader, in one function (`BoundRepository`) that the match of `/v2/`, the token
  service's scope grammar and the catalog all call, so the address of a request, the scopes of its token and the names of its
  catalog never name different repositories. On such a host the path keeps its unbound meaning (`/v2/<projectKey>/<repoKey>/…`).
  A repository that is being deleted or is disabled stays bound and answers its own 404 (Q-EP-80).

Acceptance criteria:

- With `host_roots: {mirror.example.com: web/docker-hub}`, a Docker Engine configured with that mirror pulls `alpine:3`, and the
  stub records one manifest request (R-EP-007).
- On `mirror.example.com`, `GET /v2/web/docker-hub/library/alpine/manifests/3` reads the name `web/docker-hub/library/alpine` in
  R and answers 404 (the remote asks its upstream for that name as sent; Q-OCI-202); on a local repository the code is `NAME_UNKNOWN`.
- With `host_roots: {plain.example.com: web/files}` (a generic repository), `GET /v2/library/alpine/manifests/3` on
  `plain.example.com` answers 404 `NAME_UNKNOWN` and `GET /v2/web/docker-local/app/manifests/1` there reaches `web/docker-local`.
- A host bound to a virtual repository whose remote member serves Docker Hub's names answers a Docker Engine mirror's
  `GET /v2/library/app/manifests/1` through the member, after the challenge and the host's own token service; the same virtual repository
  answers containerd's and Podman's mirror requests by its path (`TestR_OCI_029_AVirtualRepositoryIsAMirrorOfItsMembers` of
  [mirror_test.go](../../../test/integration/ocivirtual/mirror_test.go), integration, about 2 s, one stub image of kilobytes), and
  Podman pulls through such a mirror (`TestOCIVirtual`, set `oci`); containerd and CRI-O are not run ([endpoints.md](../endpoints.md) H-3923).

### R-OCI-030 · Client setup snippets and guide
Priority: **P1** · Covers: PKG-DOCKER-011, PKG-DOCKER-013, PKG-DOCKER-015, PKG-DOCKER-046, PKG-OCI-013, PKG-OCI-014, PKG-OCI-019

- Clients registered (`Descriptor.Clients`, FMT-002): `docker` (Docker CLI with Buildx) and `podman`, each with the versions
  the e2e suite pins (R-OCI-035), and `helm` for the charts the format holds (R-OCI-042; no e2e leg runs Helm, its version is the
  major the snippets are written for).
- Setup templates (R-API-030; no credential field, the token only by reference): `configure` (`docker login <host> -u <user>
  --password-stdin` reading `$QUADER_TOKEN`; `podman login` the same), `install` (`docker pull <image prefix>/<name>:<tag>`),
  `publish` (`docker tag` and `docker push`; `podman push`; a multi-platform `docker buildx build --push`), and a Kubernetes
  image pull secret (`kubectl create secret generic --type=kubernetes.io/dockerconfigjson` reading a docker config file that the shell's `printf` builds from the token variable and hands over on standard input, so the token is in no argument list). The image prefix
  `<host>/<projectKey>/<repoKey>` comes from the new field `SetupData.ImagePrefix`, filled by the core for the format whose
  base path is the registry root (Q-OCI-4).
- **At a Bastion** (`bastion=<name>`, [bastion.md](../bastion.md) R-BAS-007, R-BAS-104): a repository open to anonymous readers has no
  configure snippet for Docker, Podman or Helm, not even the interactive login, and no image pull secret: a public image pulls without one,
  and the login exists only to push, which a Bastion refuses (R-BAS-095). The templates render nothing for `.Bastion` without
  `.RequiresAuth`, and the API drops the empty snippet (R-API-030), so Set up client starts at Install, at the Bastion and at the main
  installation's Set up client with a Bastion chosen ([Q-OCI-277](#q-oci-277--a-bastions-set-up-of-a-public-image-repository-has-no-login)).
  A repository a reader needs a token for keeps the login that sends it.
- The guide (R-UI-049) covers every class and every client with the required topics (kit check 8): what each class is, login,
  pull, push and multi-platform push, the Kubernetes secret, a host bound to the repository and, for Docker and a remote or virtual
  repository, its Docker Engine mirror (in the section "Pull an image": the section `oci.endpoint` says only what an endpoint with
  exposure rules does not serve, and is left out on every other endpoint, R-API-053), Docker Hub rate limits
  and why a remote of Docker Hub should be authenticated, and troubleshooting (`x509` without the CA, `denied` for a moved tag
  without `overwrite`). Helm's sections speak of charts and Helm's commands alone: the login to the host and Helm's own credential
  file, the CA by `--ca-file`, pull and install by `oci://` with `--version`, and the push whose reference names no chart
  ("Pull a chart", "Push a chart"); the models' are R-OCI-050.
- A virtual repository's guide says, for Docker and Podman, that an image named without a registry passes Quader by, and how it is named
  through the repository (its prefix, then the name at its registry: `…/library/nginx:1.27`); Docker's adds that `registry-mirrors`
  covers Docker Hub and pulls alone, at a host an administrator binds to the repository (R-OCI-029,
  [Q-UI-2199](../api-and-ui.md#q-ui-2199--a-virtual-guide-says-how-the-clients-own-defaults-come-through-it)).

Acceptance criteria:

- The setup API for `docker-local` and client `docker` answers snippets whose image references start with
  `quader.example.com/web/docker-local/`; the e2e suite runs every rendered snippet (as the npm matrix does) and each succeeds.
- With `bastion=<name>` the set-up of a public OCI repository has no configure snippet for `docker`, `podman` and `helm`, with and without a
  credential; a private repository's keeps the login with the token, and the main installation's own set-up of the public repository keeps
  the interactive login (`TestR_OCI_030_ABastionsSetUpOfAPublicRepositoryHasNoLogin`, unit, milliseconds).
- The guide's sections for Docker, Podman and Helm, in every class, name that client's commands, and a section written for a client
  names no command, path or flag of another (`TestR_OCI_030_TheGuideOfEachClientNamesItsCommandsAndNoOtherClients`, unit,
  milliseconds).

*Built on 2026-12-12:* Helm's own sections of the guide, `oci.helm.install` and `oci.helm.publish`
([helm-install.md](../../../internal/formats/oci/guide/helm-install.md), [helm-publish.md](../../../internal/formats/oci/guide/helm-publish.md)),
and Helm's branch of [configure.md](../../../internal/formats/oci/guide/configure.md); until then Helm read Podman's sign-in and the
images' pull and push.

*Built on 2026-11-27 (W40-P3):* the Bastion's case: `{{else if not .Bastion}}` of the configure templates of
[setup.go](../../../internal/formats/oci/setup.go), `renderSnippets` of
[setup_snippets.go](../../../internal/api/v1/setup_snippets.go).

### R-OCI-031 · Package screens
Priority: **P1** · Covers: PKG-DOCKER-041, PKG-DOCKER-023

The format's view adapter (R-API-029) shows an image name as a package and its tags as versions, newest first by the tag order: the
tags that are versions (`5.4.7`, `v2.1`, `1.0-rc1`) by their numbers, so `4.16.6` comes before `4.2.8`, and below them the tags that are no
version (`latest`, `main`, `sha-5ccfd1a`), newest first by push time in a local repository and by fetch time in a remote one
([Q-OCI-269](#q-oci-269--a-tag-that-is-no-version-is-no-version-of-the-format-and-the-lists-order-such-tags-by-time); the exposure's
`Stored` keeps push order; the precedence of two tags, `Compare`, is the tag order, and decides which tag is "latest": the highest tag
that is no pre-release, the highest pre-release while the image has none, and for an image without a version tag its newest other tag,
[Q-OCI-270](#q-oci-270--an-image-tag-with-a-pre-release-suffix-is-a-pre-release-on-the-screens-and-is-not-the-latest-while-a-release-is);
a commit tag only while the image has no other tag, [Q-OCI-357](#q-oci-357--a-commit-tag-is-an-images-latest-only-where-the-image-has-no-other-tag)): per tag the digest, the media type, the summed size, and for an index its
platforms with each child's digest and size, from the rows of R-OCI-007. The `sizeBytes` of the version, in the list and in the details, is the same summed size (Q-OCI-130), not the size of the tag item; of an index the sum over the platforms the repository holds, with `sizePartial` while some are missing and `null` while none is (Q-OCI-221, R-API-080). The image's description, licence and links, its configuration, layers and history, the word for its kind and its files are [R-OCI-039 to R-OCI-041](#an-images-facts).
The version `metadata` of a tag holds `digest`, `mediaType`, `size` (the summed size of the config and the layers; of an index the sum over the platforms held, absent while none is, with `sizePartial` while some are missing, Q-OCI-221;
at any depth), `artifactType` (the manifest's own, else the media type of its config, so every image shows its config type) and `kind` (R-OCI-041); an index adds `platforms`, one object per child with
`platform` (`os/arch[/variant]`, `unknown/unknown` for an attestation, `""` for a child the index names without a platform), `digest`, `stored` and, when stored, `mediaType` and `size`. At most 100 children of an index are listed, the platforms in their order, then the attestations; `platformsMore` and `attestationsMore` count the others, `platformsStored` the platforms held of all, and the page says "100 of 240 platforms are shown." (Q-OCI-86080). `Compare` is the tag order
of the format (Q-OCI-17, Q-OCI-64) for the versions; a tag that is no version and a string that is no tag are no version of the format
(`versionkey.NotVersion`) and sort before every version and among themselves by their bytes, and the lists order them by their time
(Q-OCI-269).
The tags of a remote repository are listed the same way, read from its cache entries (R-OCI-036). With `group=content` the version list holds one entry per
manifest, led by its first tag in this order, with the image's other tags as `aliases` ([api-and-ui.md](../api-and-ui.md) R-API-029,
Q-API-432); a local tag's version row stores its manifest's digest for it (ADR-280).

Acceptance criteria:

- The package screen of `docker-local/multi` shows the tag `1` with two platforms; the API returns them in `metadata`.
- The version list and the details of tag `1` of an image show the size of its config and layers as `sizeBytes`, not the size of the manifest
  document.
- The version list of an image with the tags `4.2.8`, `4.16.6`, `latest` and `sha-5ccfd1a`, without a `sort`, lists `4.16.6`, `4.2.8`, then
  the other two newest first by their push or fetch time; the key of a tag that is no version has the class NotVersion
  (`TestR_OCI_031_ATagThatIsNoVersionIsNoVersionOfTheFormat`, unit; `TestR_API_010_APageOfARemotesTagsReadsNoTagPastItsLimit`, area
  `ociremote`, for the remote's statements).
- An image with the tags `1.16.6` and `2.0.0-rc.1` lists `2.0.0-rc.1` first with `prerelease: true`, alone and as the leading tag of its
  row with `group=content`, and its `latestVersion` is `1.16.6`, in a local and in a remote repository (Q-OCI-270;
  `TestR_API_029_AnImageTagIsAPrereleaseByTheTagOrder`, unit; the latest tag's candidates of
  `TestR_API_010_APageOfARemotesTagsReadsNoTagPastItsLimit`, area `ociremote`).
- An image tagged `main`, `edge` and `latest`, then by five newer builds named by their commit alone, has `latest` as its `latestVersion`; an
  image of commit tags alone its newest commit tag (Q-OCI-357; `TestR_OCI_031_ACommitTagIsTheLatestOnlyOfAnImageThatHasNothingElse`, area
  `postgres`, about 0.6 s, rows of bytes). The filters `deprecated` and `signed` and the sort `grade` of the package list read the same
  latest: an image whose newest tag is a build cache is found by `signed` when its `main` is signed (the same test).
- A list reads of each tag's manifest and of its first platform the media types and the description, its first 4,096 characters; the page
  of an index reads the bounded number of platforms, says how many there are, and counts and sums over all of them (Q-OCI-86080;
  `TestR_OCI_031_AListReadsTheFirstPlatformOfAnIndex`, `TestR_OCI_031_APageReadsABoundedNumberOfPlatforms`,
  `TestR_OCI_031_ATagThatMovesWhileItIsReadIsChargedWhole`, area `oci`; `TestR_OCI_031_AnIndexOfMorePlatformsThanThePageReadsSaysHowMany`, unit).

### R-OCI-032 · OCI on n replicas, without Valkey and during a drain
Priority: **P1** · Covers: quader-only

| State | Where | Across replicas | Valkey unavailable | Drain or crash of the replica |
|---|---|---|---|---|
| Manifests, tags, blobs, the format's rows | PostgreSQL and S3 | One copy | Unaffected | Unaffected; a cut push is retried by the client and commits once |
| Upload sessions | PostgreSQL and one S3 multipart upload (R-STOR-011) | Any replica continues | Unaffected | The claim is released on a drain, expires after a crash; the client resumes or restarts |
| Registry tokens | Nowhere: self-contained, verified with the key ring | Every replica verifies | Unaffected | Unaffected |
| Upstream tokens of remotes | The replica's memory | Each replica fetches its own | Unaffected | Gone; the next request runs the handshake |
| Concurrent fills of one blob | The cross-replica flight of R-REPO-026 | One upstream request | Each replica fetches once (R-ARCH-033) | The flight is released |

- Valkey grants nothing for the format: no manifest, tag, blob, session or permission is read from it.
- No session affinity is needed (INV-12): every request of a push may reach another replica.

Acceptance criteria:

- The e2e set `oci` runs in the `scatter` profile (R-ARCH-032): every push and pull of the client matrix succeeds with every
  request on another `packages` replica.
- With Valkey stopped, `docker push` and `docker pull` through local, remote and virtual repositories succeed (closing run).

### R-OCI-033 · OCI data in backups and restores
Priority: **P1** · Covers: quader-only

- `oci_manifests` and `oci_references` have the backup export class `data`; `upload_sessions` and `upload_session_parts` are `transient`
  (R-STOR-011): a client restarts an upload after a restore.
- **After a restore a local repository serves every tag, manifest and referrer as the source did** (R-HA-054). The files of an image follow
  the platform's journal ([storage.md](../storage.md) Q-STOR-792), and its replay moves them through the trash can
  ([Q-OCI-358](#q-oci-358--an-images-files-follow-the-platforms-journal-and-a-push-is-journaled-by-the-file-it-was-about)):

| After the backup | After the restore |
|---|---|
| an image, a tag or a referrer was deleted, or a sweep removed it | in the trash can; pulls answer 404 `MANIFEST_UNKNOWN`. An administrator restores it from there |
| it was restored from the trash can, or pushed again | served, also where the backup held it in the trash can |
| a tag was moved to an image the backup holds | the tag names that image |
| a tag was moved to an image first pushed after the backup | the tag names the image of the backup; the new image is lost with the time since the backup |
| that tag was then deleted | the tag is gone |

- **A withheld image is gone as a whole** (the owner's Q-OCI-278): its config and the layers no live manifest of the name names go to the trash
  can with it and answer 404 `BLOB_UNKNOWN`; a layer a kept image shares stays. A restore from the trash can, or a push the journal names,
  brings an image back with everything it names, or not at all.
- **The replay deletes nothing** and no manifest is ever served over a missing layer: while it runs, each entry's transaction takes or
  brings back a file with all that names it or all it names, and the sweeps count what the trash can keeps (R-OCI-019).
- Only signed entries are replayed (R-HA-054), and the replay checks each against the stored files: an entry may withhold an image or move a tag to
  another stored one, never bring in other bytes ([H-4751](../../security/backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)).
- The serve check (`ServeCheck`) refuses a manifest or a tag item whose manifest row is missing with 404 `MANIFEST_UNKNOWN`, on `/v2/` and on
  `/files/`, from the fact the item lookup read (R-ARCH-027, Q-OCI-33).

Built: [linker.go](../../../internal/formats/oci/linker.go), [hooks_remove.go](../../../internal/formats/oci/hooks_remove.go),
[hooks.go](../../../internal/formats/oci/hooks.go), [sweep.go](../../../internal/formatdata/oci/sweep.go),
[00344_oci_replay_trash.sql](../../../internal/meta/postgres/migrations/00344_oci_replay_trash.sql).

Acceptance criteria:

- The restore drill of R-BAK-029 includes an image pushed before the snapshot: after the restore `docker pull` by tag and by
  digest succeeds and `tags/list` lists its tags.
- After `quader admin post-restore` on a copy of the database, the tags list, every manifest by tag and by digest, the referrers and the
  layers of each sequence in the table are what the source served, and nothing served names a missing file
  (`TestR_OCI_033_APostRestoreServesEveryImageAsTheSourceDid`, area `ocilocal`).

### R-OCI-034 · Audit events and metrics
Priority: **P1** · Covers: quader-only

- Writes record the authorization events of R-AUTHZ-029 like every format (`authz.write.allowed` with `deploy`, `overwrite` or
  `delete`; a remote fill with `populate`). Tag moves are writes with `overwrite`.
- A push that gives an image name a version writes `package.published` (`package`, `version`, `files`): a new tag, with the tag as the
  version, and the first manifest of a name pushed by its digest, with the digest; the name's first version carries the auto claim's
  outcome and `shadowCheck: undetermined`, and the security event `repository.remote_package_shadowed` when it shadows a remote member's
  name ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-048, Q-REPO-431).
- The token service writes `auth.registry_token.denied` for a token request the authentication stage refused with 401, as an
  access event with the endpoint in its column, deduplicated per client address, endpoint, reason and form of the credential
  within `audit.token_rejection_dedup_window` (R-OPS-015), and no event per issued token; issued tokens are counted. A rejected
  credential also counts in the failed-credential throttle of R-AUTH-038 when a lookup rejected it; one refused by its form and a
  request without a credential do not (Q-OCI-53).

| Metric | Type | Labels | Meaning |
|---|---|---|---|
| `quader_oci_registry_tokens_total` | counter | `outcome` (`issued`, `anonymous`, `denied`) | Token service answers |
| `quader_storage_upload_sessions_total` | counter | `outcome` (`completed`, `aborted`, `expired`) | Upload sessions by how they ended; a storage family, counted where the sessions end ([Q-STOR-173](../storage.md#q-stor-173--the-sessions-are-counted-by-quader_storage_upload_sessions_total-not-by-an-oci-metric)) |
| `quader_oci_upstream_token_requests_total` | counter | `repo`, `outcome` (`ok`, `denied`, `failed`) | Handshakes of remote repositories |
| `quader_oci_sweep_blobs_removed_total` | counter | — | Blob items removed by `oci-sweep` |

Acceptance criteria:

- After the e2e matrix, `quader_oci_registry_tokens_total{outcome="issued"}` grew and the request log contains no
  `qdr_rgt_` substring followed by more than 4 characters.

### R-OCI-035 · Test suites
Priority: **P1** · Covers: quader-only

- **Unit**: the grammars of R-OCI-002, the manifest parser and its crafted inputs (R-OCI-020), the registry token's form and
  verification (R-OCI-005), the scope grammar, the tag order of Q-OCI-17 against a table of real tag sets, the mirror plan
  against fixtures, the format conformance kit of R-ARCH-010 with no check skipped.
- **Counting stub registry** (`test/ocistub`): a deterministic image set generated in code (single-platform images and indexes
  in Docker and OCI media types, attestation entries, an image with 2,500 tags in four pages, artifacts with `subject`), a token
  realm on a second host with anonymous and Basic modes, blob redirects to a third host, `_catalog` and the referrers API each
  behind a switch, counters per host, method and path, and failure modes: down, a delay per response, a tag moved, a manifest
  whose bytes do not match its `Docker-Content-Digest`, a blob whose bytes do not match its digest, and the throttling modes of
  R-REPO-059 with `429` in Docker Hub's headers and no `Retry-After`. A schema 1 manifest and one under the other type of its family
  are unit cases of the remote's fetch, not stub modes.
- **Integration** (`test/integration/oci`, against the stack of R-HA-051: PostgreSQL, Valkey with Sentinel, S3, several
  replicas): every acceptance criterion of this page that names the protocol, through HTTP; the action map
  (`TestR_AUTHZ_007_OCIActionMap`); remote and virtual against the stub; mirror passes in `test/integration/mirror` (the OCI
  criteria of [Mirror discovery](#mirror-discovery)).
- **The OCI distribution conformance suite** (`github.com/opencontainers/distribution-spec/conformance`, tag `v1.1.1`, Apache
  License 2.0): built with `go test -c` by the repository's Go toolchain (`make oci-conformance`, the tag pinned once in the
  Makefile; the module has no version tags of its own, so it is fetched at the commit the repository's tag points at, Q-OCI-210),
  and run by `test/integration/oci` (`TestOCIConformance`, build tag `ociconformance`) against one replica of the integration
  stack with `OCI_TEST_PULL`, `OCI_TEST_PUSH`, `OCI_TEST_CONTENT_DISCOVERY` and `OCI_TEST_CONTENT_MANAGEMENT` set,
  `OCI_NAMESPACE=it/oci-local/conformance`, `OCI_CROSSMOUNT_NAMESPACE=it/oci-other/conformance`, `OCI_AUTOMATIC_CROSSMOUNT=0`,
  `OCI_DELETE_MANIFEST_BEFORE_BLOBS=1`, `OCI_HIDE_SKIPPED_WORKFLOWS=0`; a run through a virtual repository's address as well
  (`OCI_NAMESPACE=it/oci-virtual/conformance`) with pull, push and content discovery: content management is not run through
  the virtual address because a delete through it is refused by design (R-OCI-028, Q-OCI-211). Its JUnit reports are a CI
  artifact; every specification passes and none is skipped beyond the switches above and the two specs that read their data
  from the environment (Q-OCI-21, Q-OCI-211).
- **e2e** (kind, chart, the `scatter` profile, three `packages` replicas): a client pod with the Docker CLI (dockerd in the pod,
  Buildx included) and Podman, both pinned in the Makefile and trusting the dev CA. Set `oci` (every change that touches the
  format or the registry root): login, push and pull with both clients through local, remote `pullThrough`, remote `mirror`
  and virtual repositories; multi-platform push with Buildx, `docker manifest` and Podman; push through the virtual repository;
  anonymous pull; a Kubernetes pod whose image comes from the virtual repository with an image pull secret; the Docker Engine
  mirror of a bound host; Podman's mirror with a path (R-OCI-029); the rendered setup snippets. Set `oci-long` (nightly, R-HA-052): a push whose upload is cut by a
  drain (R-OCI-011). The set `oci` carries an OCI mirror of the stub on two worker processes while clients pull through it, and
  `oci-long` the drain of the node of the process that runs an OCI pass (R-REPO-058, R-REPO-059, Q-REPO-306).
- **As built (WP11).** The sets, the rows and the clients are in [docs/developer/e2e.md](../../developer/e2e.md#the-oci-tests): `oci` (per change that touches the registry: login with both clients, push and pull through local, remote `pullThrough`, remote `mirror` with the stub stopped, virtual and bound-host repositories, Buildx, `docker manifest`, Podman manifests, anonymous pull, a Kubernetes pod with the image pull secret of the snippet, the Docker Engine mirror, the rendered snippets, six concurrent pulls on three replicas), `oci-long` (a push cut by the drain of the receiving pod, with the multipart check), the OCI mirror tests in `oci` and `oci-long` (an OCI pass while clients pull, the drain of its node, Q-REPO-306) and `oci-closing` (Valkey stopped, Docker Hub read-only without the count of Q-OCI-203). The clients are `docker:29.9.3-dind` and `quay.io/podman/stable:v5.8.9`, both by digest (`E2E_OCICLIENTS_DOCKER_IMAGE`, `E2E_OCICLIENTS_PODMAN_IMAGE`), in privileged pods of the namespace `quader-e2e-clients` (Q-OCI-21 held; the cluster admitted the level; [H-750](../../security/oci-registry.md#h-750--the-oci-client-pods-of-the-e2e-tier-are-privileged-and-the-dev-ca-is-added-to-a-nodes-containerd), Q-OCI-200, Q-OCI-201). The conformance suite, the integration tier and the criteria that need no client are not these sets.
- **Closing run** (the full run of Test and Release on the commit that closes the phase): the set `oci` with Valkey stopped,
  and a read-only check against Docker Hub through a `pullThrough` remote and a mirror of `library/busybox` with `tags:
  ["latest"]` (at most six manifest `GET` requests in total, anonymous).

Acceptance criteria: the suites are green in CI for every change that touches the format, the registry root or the token
service, and the closing run is green.

### R-OCI-036 · The tags of a remote repository on the package screens
Priority: **P1** · Covers: quader-only

A remote repository of the format, in mode `pullThrough` or `mirror`, lists the images and tags it holds on the package screens, the list API
and the content page of [R-UI-052](../api-and-ui.md#r-ui-052--repository-content-page), as a local repository does (R-OCI-031).

- **What is listed.** A tag is listed as a version of its image name while the cache holds its tag document (the metadata entry
  `<name>/_tags/<tag>`, R-OCI-007; also one the upstream deleted, which stays served, R-REPO-029), the manifest row of its digest exists, and a
  client fetched it through the repository (a download of its manifest by the tag or by its digest, R-API-079) or the repository is in mode
  `mirror` (R-API-081, Q-OCI-222): a `HEAD` of a tag stores its document and lists nothing. An attachment tag (`sha256-<64 hex>`, with
  or without `.sig`, `.att` or `.sbom`, [signatures.md](../signatures.md) R-SIG-024) is never listed, whatever fetched it
  ([Q-OCI-268](#q-oci-268--an-attachment-tag-is-listed-in-no-remote-and-offered-by-no-upstream-catalogue)).
  The first two are the conditions under which the remote address serves the tag from its cache, so the screen lists what a pull of the tag
  would answer without asking the upstream. An image name with no listed tag is not listed: a name whose manifests were fetched by digest only
  has no tag to show.
- **The list is what the cache holds, not an inventory of the upstream.** A tag nobody pulled and no mirror pass fetched is not listed
  though the upstream has it, and a tag whose entry the cleanup of unused cache content removed (R-REPO-046) leaves the list though its
  blobs may remain. No tag is added to it from the upstream's tag list (Q-OCI-216), which the tab **Upstream** offers
  ([remote-curation.md](../remote-curation.md)).
- **Where it is read.** The listing reads the cache entries; the fill transaction, the mirror pass and the eviction write nothing for it
  (Q-OCI-215). A pull that stores a tag, a mirror pass that fetches its tag documents (R-REPO-050) and an eviction of the entry change the listing
  in the statement that changes the cache.
- **What a listed tag shows.** The version is the tag; `publishedAt` is the time the stored tag document was fetched, so the tag
  that moved upstream is listed with the time of the fetch that stored the new document; the metadata is that of R-OCI-031 (`digest`,
  `mediaType`, `size`, `artifactType`, `platforms`), read from the manifest row of the entry's document. `downloadCount` and `lastDownloadedAt`
  are the pulls of the tag's manifest through the repository (Q-OCI-222). A tag is never a pre-release. Its `files` are the stored item
  of the manifest document it names (`<name>/_manifests/sha256:<digest>`), with the member `malware` of that file, as a local tag lists its
  tag item ([malware-scanning.md](../malware-scanning.md) R-MAL-024, Q-MAL-111).
- **A tag that moved, expired or vanished upstream** (Q-OCI-216). A tag shows the digest of the document the cache holds: a moved tag
  shows its old digest until a request revalidates it and the fill stores the new document (R-OCI-022), then the new one, with a new
  time. An entry past its metadata period is still listed (it is still served stale, R-REPO-029). A tag the upstream answered 404 or 410 for at
  revalidation stays listed, as it stays served (Q-REPO-494); a tag whose entry was evicted (R-REPO-046) is not listed.
- **The mark of a tag the registry no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a stored tag list names every tag of the name (unless it is truncated)
  and a tag's manifest its own tag, so a held tag the whole list leaves out is marked and one either names again loses the mark; the
  registry's 404 or 410 for a tag's manifest marks that tag. A person's screen of the image renews the tag list and, on a tag's screen,
  the tag's manifest, each stored past its period, in the background ([Q-REPO-627](../repositories-and-proxy.md#q-repo-627--every-remote-format-names-the-pages-its-screens-show-the-upstreams-state-from)); a manifest by digest never changes.
- **Who sees what.** The listing uses the read scope of R-API-029 and nothing of its own: a repository's include and exclude patterns
  (R-REPO-005) and a caller's grants narrowed by package or path patterns are decided for each image name and tag as for a local
  repository, so an image or tag the caller may not read is not listed, counted or found by a search, and its details answer 404.
- **Virtual repositories** list the union of their members' versions as before; a tag held by a local and a remote member is one version
  with both repositories.
- Findings (R-VULN-020) of a remote image are counted per tag as for a local one.
- **A cleanup rule** on the repository selects the listed tags by its conditions and removes a selected one as the cache evicts it: the
  entry, and the manifests and blobs no other tag entry of the image name reaches ([storage.md](../storage.md) R-STOR-039, Q-OCI-342). A
  listed tag's version page shows its manifest's properties ([storage.md](../storage.md) Q-STOR-799) and the mark a rule set on it.

Acceptance criteria:

- After `GET /v2/it/oci-anon/library/alpine/manifests/3.19`, `GET /api/v1/packages?repository=it/oci-anon` lists `library/alpine` with the
  version count 1, and `GET /api/v1/packages/{id}/versions?repository=it/oci-anon&include=digest` lists `3.19` with the digest the pull answered.
- After the upstream moved the tag and a revalidation fetched the new document, the list shows the new digest, once the GET that fetched it
  is counted, and no second version.
- A `HEAD` of a tag lists nothing; the GET of the tag lists it with one download (R-API-081).
- A caller whose grant is narrowed to the package pattern `acme/*` lists `acme/a` and not `library/alpine`; a caller with no grant on the
  repository lists nothing and gets 404 for the package.
- A tag whose cache entry is marked gone stays listed, as it stays served ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-029,
  Q-REPO-494); a tag whose entry is deleted is not listed.
- After a client's GET of an image's `.sig` tag through the remote, and in a mirror whose signature fetch stored the image's referrers tag and
  `.sig` tag, the version list holds the image's tag alone (`TestR_SIG_026_…`).

### R-OCI-037 · Scan tokens: the registry token of the image scanning's pull
Priority: **P1** · Covers: quader-only

The owner's decision of 2026-11-20 ([ADR-212](../../decisions.md#adr-212--the-image-analysis-runs-in-a-role-scanner-that-holds-no-secret)):
the worker calls the scanner with a registry token, pull only, for that one repository, valid for minutes, and the scanner pulls the
image through Quader's own registry with it ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-041, R-VULN-042). The
token is a scan token, a second kind of the registry token of R-OCI-005
([ADR-213](../../decisions.md#adr-213--a-scan-token-is-a-registry-token-a-worker-issues-for-one-manifest-used-only-on-the-scan-listener)).

- **Who issues it** (Q-OCI-226). The worker, in process, for each call, with the `Signer` of R-OCI-005 (the keys derived from the active
  key of the key ring and the incarnation it read at start-up). There is no request to the token service, no Quader token behind it and no
  principal row: the worker holds the key ring already, and the scanner, which receives the token, holds none.
- **Claims.** The payload form of R-OCI-005 with these members, and no other:

  | Member | Content |
  |---|---|
  | `s` | `vuln-scanner-trivy`: the system subject of the token, the name of the unit that reads ([ha-and-helm.md](../ha-and-helm.md#q-ha-373--every-name-an-operator-or-an-auditor-reads-of-a-scanner-unit-carries-its-tool) Q-HA-373); its presence makes the token a scan token |
  | `sid` | the scan's ID, 128 random bits in base64url: what joins the worker's log line, the scanner's and the scan listener's request log; it is no secret |
  | `e` | `scan`, the endpoint of the scan listener ([architecture.md](../architecture.md) R-ARCH-037) |
  | `iat`, `exp` | the issue time and `iat + vulnerabilities.images.pull_timeout` (10 minutes by default, 1 minute to 1 hour) |
  | `g` | exactly one entry: the qualified name of the repository that holds the manifest (local or remote, never a cache view and never a virtual repository), the image name, the action `pull` |
  | `d` | the manifest's digest, `sha256:<64 hex>` |

  Both sides check the rule: a token with `s` names no principal and no Quader token, is not anonymous, has exactly that one entry with `pull`
  alone, a digest, no catalog, and the endpoint `scan`; a token without `s` carries neither `sid` nor `d`. Anything else is malformed.
- **Verification** (the stage, steps 1 to 4 of R-OCI-005): the length, the form, the key, the MAC, the strict claims, the expiry, the issue
  time at most one minute ahead, the span at most `vulnerabilities.images.pull_timeout` (Q-OCI-229; not `oci.token_lifetime`), and the endpoint.
  There is no step through the token cache, because no Quader token stands behind it: a scan token costs no query. The result is the
  principal of the kind `system` with the name `vuln-scanner-trivy` and no ID, and the grant with its digest pin and the scan ID.
- **Where it is used.** Only on the scan listener, whose endpoint is `scan`; every other listener refuses it at the endpoint check with
  `401` `invalid_token`, and the scan listener refuses every other credential (R-ARCH-037). The scan listener applies no failed-credential
  throttle (R-AUTH-038): a refused scan token costs one HMAC and no query.
- **What it reaches** (Q-OCI-227). The enforcement point admits exactly `GET` and `HEAD` of the route `oci.manifest.get.digest` for the pinned
  digest under the entry's name, and `GET` and `HEAD` of `oci.blob.get` under the entry's name. A manifest by tag or by another digest, the
  tags list, referrers, the catalog and every write answer `401` with `error="insufficient_scope"`. A blob under the name is reachable by its
  digest, as the image's layers must be; its manifest is not.
- **How the request is decided** (Q-OCI-228). The decision point decides a request of the subject `system:vuln-scanner-trivy` by one fixed rule,
  without grants, policies, visibility levels or exposure rules: `read` on the repository the grant names, while that repository exists, is
  of the format `oci`, is local or remote and is not disabled; never `populate`, so a remote answers from what it holds, a layer it lacks
  with `403` `populate_not_permitted`, and starts no fetch and no background download; never a write and never a capability. A refusal is
  the `404` of a repository the caller cannot see. The rule is stated once, with the subject, in [authorization.md](../authorization.md)
  R-AUTHZ-002 and R-AUTHZ-015; why the level `internal` does not serve here is said there too.
- **What it is not** (Q-OCI-230). A scan token's request is no delivery: the gate of the vulnerability block (`RefuseImage`,
  [vulnerability-scanning.md](../vulnerability-scanning.md) Q-VULN-138) is not asked, it counts no download and moves no `lastDownloadedAt`
  (R-STOR-015, Q-OCI-222), it is no probe (R-REPO-065), and stage 7 charges it to the subject `system`, recorded under the repository and
  limited by nothing ([usage-and-limits.md](../usage-and-limits.md) R-LIM-001, Q-LIM-66).
- **Lifetime and revocation.** A scan token is not revoked one by one: it runs out within `pull_timeout`, and it ends with the removal of
  its key from the ring like every registry token. Whoever holds it can pull that one manifest and the blobs of its name until then
  ([H-1041](../../security/oci-registry.md#h-1041--a-scan-token-is-a-bearer-credential-for-one-image-until-it-runs-out)).
- **Where it is never written.** The worker holds the token in a type whose `String`, `GoString` and `LogValue` render nothing of it; it is
  no member of a job's arguments or result, of a scan row, of an error text or of an audit event. The call carries it in its body
  (R-VULN-041), which neither side logs; the scanner sends it as `Authorization: Bearer`, which every log redacts (R-AUTH-001); the request
  log of the scan listener records the principal `system:vuln-scanner-trivy` and the scan ID.
- **Audit.** No event per token or per request: a read is not audited per request, and the scan row and the job record the scan. A scan
  token that is refused counts in `quader_auth_attempts_total` with its reason, as every refused registry token does.

Acceptance criteria:

- Unit (`internal/auth/registrytoken`, under a second): a scan token is issued and verified with its claims; one with two entries, `push`, the
  catalog, a principal, a binding, no digest, a span above `pull_timeout`, or the endpoint `default` is refused at issue and at verification; a
  client's registry token with `d` or `sid` is malformed.
- Unit (`internal/api/registry`, under a second): the enforcement point admits a scan token on `oci.manifest.get.digest` of its digest and on
  `oci.blob.get` of its name, and answers the manifest by tag, another digest, the tags list, referrers, the catalog, an upload start and a
  delete with `insufficient_scope`.
- Unit (`internal/authz`, under a second): the scan subject is allowed `read` on a private repository and on a remote, refused `populate` on
  the remote, refused on a disabled repository and on a repository of another format.
- Integration: the criteria of R-VULN-042 and R-ARCH-037.

## Mirror discovery

What an OCI remote in mode `mirror` discovers and stores ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-050
to R-REPO-052; tests name R-REPO-051). The engine, the bounds and the throttling are the core's; this section is what the format
contributes through the mirror lister (R-ARCH-008, the optional interface `MirrorLister`). A registry cannot be mirrored
whole: Docker Hub alone holds millions of image names and many of them thousands of tags. The mirror keeps what the operator
named (Q-OCI-16).

- **What a registry offers.** The distribution specification has no change feed. `GET /v2/_catalog` lists names with `n` and
  `last` where a registry offers it; Docker Hub does not. `GET /v2/<name>/tags/list` lists the tags of one name, in pages with
  `n`, `last` and `Link`. A manifest names its blobs; an index names one manifest per platform.
- **Methods** (`discover.Method`):
  - `feed`: not offered.
  - `listing`, offered when the upstream answers `GET /v2/_catalog?n=1` with 200 and a `repositories` array: pages of
    `n=1000` following `Link`, else `last`; each name below the remote's namespace prefix (R-OCI-021) loses the prefix, is
    checked against the include and exclude patterns and the claims, and is returned. A catalog that ends with a page shorter
    than `n` and no `Link` is complete. Every pass is full.
  - `names`: the patterns of `remote.mirror.include` without a wildcard (and the names the delivery rules allow, R-CUR-017), read as image names (`library/nginx`, `bitnami/redis`), and, as for every
    method, the names the repository holds. For Docker Hub this is the only method; a one-component pattern `nginx` is the name
    `library/nginx` (R-OCI-025): the name stays `nginx` through the discovery, where the engine checks it against the patterns
    again, and the plan asks for `library/nginx` and stores below it (Q-OCI-183).
- **The plan of a name.** The format reads the tags list through `discover.Upstream.Get` (pages of 1,000 by `last`, on Docker Hub of
  10,000 ([Q-OCI-355](#q-oci-355--an-images-tags-are-read-whole-in-the-largest-pages-the-upstream-gives-and-kept-per-replica)), at most 100,000 tags;
  a name with more fails its plan with the reason `too_many_tags`; a name the upstream answers `404` for, or `401` with
  `insufficient_scope` after the handshake, has an empty plan), keeps the tags that match `oci.mirror.tags` and none of
  `oci.mirror.excludeTags`, and orders them: the tags a wildcard pattern matched first, newest first by the tag order of Q-OCI-17,
  then the tags an exact pattern names, also newest first, marked `Pinned` (Q-OCI-180). A tag the engine would drop (beyond
  `maxVersionsPerPackage`, or a pre-release with `includePrereleases: false`) is not read, so it costs no manifest request
  (Q-OCI-182). For each kept tag:
  1. the tag document `<name>/_tags/<tag>` through `discover.Upstream.Document` (stored before the attempt: revalidated by `HEAD`,
     R-OCI-022, so an unchanged tag costs no manifest `GET`); a manifest the registry does not accept (Docker schema 1, a document
     the reader refuses) gives the tag no items and does not fail the name; the plan names it in `Skipped` with the refusal, which the
     engine logs, counts as `versionsSkipped` and lists on the mirror's status (Q-OCI-182);
  2. for an index, the child manifests whose platform is in `oci.platforms` (all when empty), plus each attestation entry
     whose `vnd.docker.reference.digest` names a kept child, each read through `discover.Upstream.Artifact` (filled and
     verified like any artifact, then read back within 4 MiB; a stored one costs no request). `os/arch` matches every variant of
     the architecture, `os/arch/variant` that variant, and an entry without a variant is the architecture's default (arm64 is
     v8, arm is v7) (Q-OCI-181). A child that is an index is read the same way, one level deep; an index nested deeper is
     planned as a manifest only. A child that several entries name, in the tag's index or in a nested one, is read and walked
     once per tag. An index names at most 1,000 manifests; one with more fails its plan (`too_many_children`);
  3. the items: the selected child manifests and, of every selected image manifest, its config and its layers, each with the
     `Size` its descriptor announces, so that `maxBytes` (R-REPO-052) is checked before a fetch, and an index's entries of no manifest
     type, whatever the platforms (R-OCI-053). A tag whose manifest names a foreign layer is skipped with the refusal as its reason, and
     an index's child that names one is left out with what it names (R-OCI-056, [Q-OCI-345](#q-oci-345--an-index-keeps-its-platforms-only-the-one-with-a-foreign-layer-is-refused));
     no `urls` is fetched.

  Every item of a tag carries the tag as its `Version`; the engine counts versions, not items, for `maxVersionsPerPackage`
  (a correction of `SelectItems` that changes nothing for npm and NuGet, whose plans have one item per version). A
  single-platform image is kept whatever `platforms` says, because its platform is only in its config.
- **Moving tags.** Every pass is full and re-plans every name, so a tag moved upstream is found by the `HEAD` of step 1 and its
  new manifest and blobs are stored; the old manifest stays (the mirror deletes nothing, R-REPO-051).
- **Referrers** are not mirrored; they stay pull-through (R-OCI-024). **Superseded by [signatures.md](../signatures.md) R-SIG-025 and
  R-SIG-026 (built):** a pass asks for the signatures of each kept top-level manifest as the background fetch does (the referrers, the
  `.sig` and `.att` tags by `HEAD`, the referrers tag where the API answers 404) and stores what it finds; an attachment tag of the
  upstream's list is no version of the plan ([signatures.md](../signatures.md) Q-SIG-99).
- **Hosts.** The catalog and the tags lists are on the upstream origin; the format adds no host of its own (`MirrorHosts` is
  empty). The token handshake of R-OCI-021 applies to every request of a pass.
- **Rate limits.** Docker Hub's answers are rate-limit answers of R-REPO-054 (R-OCI-025). The plan's manifest `GET` requests are
  the only requests Docker Hub counts as pulls; `HEAD`, tags lists and blobs are not counted. A first pass of n tags costs about n
  manifest `GET` requests plus one per kept platform manifest; later passes cost one per moved tag.
- **Anonymous or authenticated.** With `authMode: none` the handshake asks the realm for anonymous tokens, and the mirror draws on
  Docker's anonymous allowance of the installation's egress address, which every client of that address shares. With `authMode:
  basic` (a Docker Hub user and access token; the realm `auth.docker.io` is a credential host by default, R-OCI-021) it draws on
  that account's allowance. The guide recommends an authenticated remote for every mirror of Docker Hub (R-OCI-030); the
  numbers are Docker's and change, so Quader names none.
- **Cursor.** A listing pass keeps `{"last": "<name>"}` within the pass (at most 4 KiB); there is no cursor between passes.

Acceptance criteria (integration, the OCI stub of R-OCI-035):

- A stub with `_catalog` listing `acme/a`, `acme/b` and `other/c`, and a mirror with `includePatterns: ["acme/*"]`,
  `oci.mirror.tags: ["1.*", "latest"]` and `maxVersionsPerPackage: 2`, where `acme/a` has the tags `1.0`, `1.1`, `1.2`, `2.0` and
  `latest`: the pass stores `1.2`, `1.1` and `latest` of `acme/a` with their manifests and blobs; the stub records no request for
  `other/c` and no manifest request for `1.0` or `2.0`.
- A stub without `_catalog` and `includePatterns: ["acme/a"]`: the pass takes `names` and stores the same.
- `oci.platforms: ["linux/arm64"]` on an index with `linux/amd64`, `linux/arm64` and two attestation entries: the pass
  stores the index, the arm64 manifest, its attestation manifest and their blobs, and no amd64 layer.
- A second pass with nothing changed upstream records one `HEAD` per kept tag, the tags lists, and no manifest `GET`; after the
  stub moves `latest`, the next pass records one manifest `GET` for it and stores its new blobs.
- With `maxBytes` below the image's size, the pass ends `bound_reached` and `docker pull` of an unstored layer through the remote
  still succeeds by pull-through.
- After a pass, with the stub stopped, `docker pull` of a mirrored tag through the remote succeeds.
- A Docker Hub remote (the stub under Docker Hub's names) with `includePatterns: ["nginx"]`: the pass stores `library/nginx`, nothing below
  `nginx/`; when the stub answers the first manifest `GET` with Docker Hub's `429` (`RateLimit-Remaining: 0;w=21600`, no `Retry-After`), the
  pass counts it in `quader_mirror_rate_limited_total` with the reason `quota_header` and goes on.

## Test plan

Where each requirement is proven (R-OCI-035 has the suites; the testing rule of the phase run asks for integration over HTTP
against PostgreSQL, Valkey with Sentinel and S3 plus the conformance kit, and e2e with the real clients on several replicas):

| Requirements | Unit | Integration (`test/integration/oci`, `…/mirror`) | Conformance | e2e set |
|---|---|---|---|---|
| R-OCI-001 to R-OCI-003 (address, keys, root) | grammars | routes, 404 shapes, route table | pull category | `oci` |
| R-OCI-004 to R-OCI-006 (token service, tokens, action map) | token form, scope grammar | token flow, revocation, query counter, `TestR_AUTHZ_007_OCIActionMap` | all categories with credentials | `oci` (login, anonymous pull, Kubernetes secret) |
| R-OCI-007 to R-OCI-010 (layout, errors, pulls) | `WriteError` table | layout, read-your-writes across replicas | pull | `oci` |
| R-OCI-011, R-OCI-012 (uploads, mount) | — | three replicas per session, fault injection of R-STOR-011, mount rules | push | `oci`; `oci-long` (drain during a push) |
| R-OCI-013, R-OCI-014 (manifests, indexes) | parser, crafted inputs | references, overwrite, concurrent tag push | push | `oci` (Buildx, `docker manifest`, Podman manifests) |
| R-OCI-015 to R-OCI-019 (tags, referrers, catalog, deletion, sweep) | tag order | paging, concurrent referrers, cascades, sweep with a fake clock | discovery, management | `oci` |
| R-OCI-020 (untrusted input) | crafted inputs (kit) | — | — | — |
| R-OCI-021 to R-OCI-025 (remote) | handshake parser, `library/` | the counting stub: realm, `HEAD` revalidation, flights, redirects, 429 | — | `oci` (remote `pullThrough`) |
| R-OCI-026, Mirror discovery | plan against fixtures | stub passes (catalog, names, platforms, moved tag, bound) | — | `oci` (OCI pass on two worker processes while clients pull), `oci-long` (drain) |
| R-OCI-027, R-OCI-028 (virtual) | — | resolution order, claims, union lists, link step | pull, push and content discovery through a virtual address (content management: Q-OCI-211) | `oci` (pull and push through `docker`) |
| R-OCI-029 (bound host) | — | dispatch on a bound host | — | `oci` (Docker Engine mirror) |
| R-OCI-030, R-OCI-031 (setup, screens) | templates render | view API | — | `oci` (rendered snippets), browser journey of the package screen |
| R-OCI-036 (tags of a remote on the screens) | content page component | `test/integration/ociremote`: list and versions through the API, a moved tag, a gone tag, read scope | — | — |
| R-OCI-032 to R-OCI-034 (replicas, backups, metrics) | — | Valkey stopped, metrics | — | `oci` in `scatter`; closing run with Valkey stopped; restore drill (R-BAK-029) |
| R-OCI-053 (index form), R-OCI-056 | BuildKit's two cache forms as fixtures (`manifest/testdata/buildcache`); a foreign layer refused by media type; the plan and the probe of both; a stored foreign image not served, copied or restored (the twin) | `TestProtocol`: both cache forms pushed and pulled, an unstored layer with `urls` refused, a foreign layer refused, a stored one not served, no URL requested; `ociremote`: an upstream's foreign image answers 502 | — | — |
| R-OCI-053 (kind), R-OCI-054 | `TestR_OCI_053_…` and `TestR_OCI_054_…` of `internal/formats/oci` and its `manifest`: both cache forms no image and never the latest, Buildx's and `wkg`'s snippets, the recorded `wkg` configs and manifests (`testdata/wasm`); web unit `clients.spec.ts`, `version-command.spec.ts`, `wasm-facts.spec.ts` | `TestR_OCI_053_ABuildCacheIsNeverTheLatestOfItsImage` (area `oci`, about 1 s); for `wkg` none: its recording showed nothing the area does not (R-OCI-054) | — | — |
| R-OCI-055 | `TestR_OCI_055_…` of `internal/formats/oci` and its `manifest`: a growing move with `deploy`, decided again after a race, `Extends` | `TestProtocol`: a second signature with `deploy`; `files`: the item store refuses content the commit did not name | — | — |
| R-OCI-060 (Helm's case) | the readers of `internal/formats/chartarchive` | — | — | `oci`: `TestOCI_R_OCI_060_…`, login, two pushes, `install --verify` without `--version` through a virtual repository, about 2 s |
| R-OCI-057 | `TestR_OCI_057_…` of `internal/formats/oci`: the range grammar, `InRange` and `Prerelease`, the reach of a fixture graph; the kit's checks 29 and 35 | `TestProtocol`: an endpoint's range over `app:1.0` and `app:2.0`, a referrer, the catalog, a push refused | — | — |
| R-OCI-060 (an OCI chart) | `TestR_OCI_060_…` of `internal/formats/oci`: the images, a cut annotation, the provenance candidate and the kit's case; of `internal/signatures/scheme/openpgp`: a provenance held to its chart layer, a layer not stored a check that could not run; the remote's fetch of the layer; web unit `chart-facts.spec.ts` | `TestR_OCI_060_AChartsProvenanceLayerIsCheckedAndGated` (area `oci`, about 4 s): a provenance valid, one over another chart invalid, the gate refuses that one; `TestR_OCI_060_ARemoteFetchesAChartsProvenanceWithItsSignatures` (area `ociremote`, about 3 s): a remote's chart read without `--verify` valid and gated | — | — |
| R-OCI-058 | `TestR_OCI_058_…` of `internal/formats/oci`: a moved tag's rows, the view data, the guide; web unit of the block | `TestR_OCI_058_ATagsEarlierImageStandsWithItUntilTheRetentionRemovesIt` (area `oci`, about 2 s) | — | — |

## Catalog coverage

Every entry of the two catalog pages, with what this phase does (Q-OCI-2). "Built" means specified on this page and built in
T-16; "F4" means it stays in FULL.md F4 for a later phase; "Not offered" means Quader decided against it.

<details>
<summary>PKG-DOCKER-001 to PKG-DOCKER-052</summary>

| Entry | Decision | Where |
|---|---|---|
| PKG-DOCKER-001 Three classes | Built | R-OCI-001 |
| PKG-DOCKER-002 Keys as registry names | Built (grammar tightened for every format; no soft limit, no subdomains) | R-OCI-002, Q-OCI-3 |
| PKG-DOCKER-003 Image-name visibility | Built, strict: names filtered by read | R-OCI-006, R-OCI-017 |
| PKG-DOCKER-004 API version per repository | Not offered: version 2 only | R-OCI-001, Q-OCI-1 |
| PKG-DOCKER-005 Access methods | Built: repository path; the port form through an endpoint with a bound host | R-OCI-001, R-OCI-029 |
| PKG-DOCKER-006 Repository path method | Built | R-OCI-001 |
| PKG-DOCKER-007 Subdomain method | Not offered | Q-EP-76 |
| PKG-DOCKER-008 Port method | Built as an endpoint with a bound host | R-OCI-029 |
| PKG-DOCKER-009 Proxy configuration generator | Not offered: the chart renders the edge | R-HA-037, R-HA-039 |
| PKG-DOCKER-010 Hosted address formats | Not offered (out of scope) | — |
| PKG-DOCKER-011 Login, stored credentials | Built | R-OCI-004, R-OCI-030 |
| PKG-DOCKER-012 Authentication challenge | Built: token service | R-OCI-004, R-OCI-005, Q-OCI-5 |
| PKG-DOCKER-013 Credential snippet operation | Built as setup snippets without a credential | R-OCI-030 |
| PKG-DOCKER-014 Login through a browser session | F4 | Deferred |
| PKG-DOCKER-015 Kubernetes pull secrets | Built | R-OCI-004, R-OCI-030 |
| PKG-DOCKER-016 Registry API v2 | Built | R-OCI-001, R-OCI-003 |
| PKG-DOCKER-017 Pulling | Built | R-OCI-009, R-OCI-010 |
| PKG-DOCKER-018 Pushing layers | Built | R-OCI-011, R-OCI-028 |
| PKG-DOCKER-019 Deduplication, mount | Built | R-OCI-007, R-OCI-012 |
| PKG-DOCKER-020 Pushing manifests | Built; labels as properties not offered | R-OCI-013, Q-OCI-317 |
| PKG-DOCKER-021 Schema 1 blocking | Built as a fixed refusal | R-OCI-013, Q-OCI-8 |
| PKG-DOCKER-022 Catalog and tags | Built; the system-level remote catalog cache is not offered | R-OCI-015, R-OCI-017, R-OCI-024 |
| PKG-DOCKER-023 Indexes | Built; the nested-manifest table as package metadata | R-OCI-014, R-OCI-031 |
| PKG-DOCKER-024 OS-qualified extra tag | Not offered | Q-OCI-2 |
| PKG-DOCKER-025 Delete a multi-platform tag | Built through `DELETE` by digest and the item store | R-OCI-018 |
| PKG-DOCKER-026 Tag syntax | Built | R-OCI-002 |
| PKG-DOCKER-027 Overwrite permission | Built through `overwrite` | R-OCI-006, R-OCI-013 |
| PKG-DOCKER-028 Maximum unique tags | A cleanup rule's `keepNewest` bounds the tags of each image; there are no repository caps | [storage.md](../storage.md) R-STOR-038, Q-STOR-643 |
| PKG-DOCKER-029 Retention of overwritten tags | The manifest an overwritten tag pointed at is kept for the untagged retention; no count of kept revisions; the tag's earlier images shown on its version page | R-OCI-018, R-OCI-058, [storage.md](../storage.md) Q-STOR-643, Q-OCI-318 |
| PKG-DOCKER-030 Shared download statistics | F4 | Deferred |
| PKG-DOCKER-031 Deleting images and tags | Built | R-OCI-018, R-OCI-019 |
| PKG-DOCKER-032 Promotion | Built as the copy of a version, renaming included | R-OCI-059, [storage.md](../storage.md) R-STOR-119 |
| PKG-DOCKER-033 Proxying registries | Built | R-OCI-021 to R-OCI-024 |
| PKG-DOCKER-034 Docker Hub rate limits | Built | R-OCI-022, R-OCI-025 |
| PKG-DOCKER-035 `library/` | Built | R-OCI-025 |
| PKG-DOCKER-036 Foreign layers | Not offered: an image with a foreign layer is refused, by media type; no URL is ever fetched (the owner's rule that no client is sent outside Quader) | R-OCI-056, Q-OCI-344 |
| PKG-DOCKER-037 Project scope for a cloud registry | Not offered: the namespace prefix of the URL covers it | R-OCI-021 |
| PKG-DOCKER-038 Chaining to another instance | Built as a plain remote with a namespace prefix | R-OCI-021 |
| PKG-DOCKER-039 Virtual registry | Built | R-OCI-027, R-OCI-028 |
| PKG-DOCKER-040 Tags by latest timestamp | Not offered: member order | R-OCI-027, Q-OCI-316 |
| PKG-DOCKER-041 Tag details | Built: the layers, the configuration and the history per platform | R-OCI-031, R-OCI-040 |
| PKG-DOCKER-042 Labels as properties | Not offered: the labels are shown on the version page | R-OCI-040, Q-OCI-317 |
| PKG-DOCKER-043 Storage layout | Built (Quader's layout) | R-OCI-007 |
| PKG-DOCKER-044 Docker Content Trust | Built by nature: signatures live on a separate server | — |
| PKG-DOCKER-045 Supported clients | Built: Docker CLI with Buildx, Podman, Kubernetes; Kaniko and OpenShift F4 | R-OCI-035 |
| PKG-DOCKER-046 Setup instructions | Built for Docker and Podman | R-OCI-030 |
| PKG-DOCKER-047 Build metadata through a companion CLI | Not offered | — |
| PKG-DOCKER-048 Local scanning through a companion CLI | Not offered | — |
| PKG-DOCKER-049 Registry API v1 | Not offered | Q-OCI-1 |
| PKG-DOCKER-050 Migrating v1 to v2 | Not offered | Q-OCI-1 |
| PKG-DOCKER-051 Container-only profile | Not offered (out of scope) | — |
| PKG-DOCKER-052 Upstream for a cloud registry's pass-through repository | Built: Basic credentials on `/v2/` | R-OCI-004 |

</details>

<details>
<summary>PKG-OCI-001 to PKG-OCI-020</summary>

| Entry | Decision | Where |
|---|---|---|
| PKG-OCI-001 Three classes | Built; one format for Docker and OCI | R-OCI-001, Q-OCI-1 |
| PKG-OCI-002 Local settings (tag limits, retention) | The cleanup rules and the untagged retention; no tag limit among the settings | R-OCI-018, [storage.md](../storage.md) R-STOR-038, Q-STOR-643 |
| PKG-OCI-003 Proxying OCI registries | Built; the `ns` parameter is ignored | R-OCI-021, Q-OCI-13 |
| PKG-OCI-004 Virtual repositories | Built; the lists are merged per request, decided for the caller in every member (Q-OCI-161) | R-OCI-027 |
| PKG-OCI-005 Addressing | Built | R-OCI-001 |
| PKG-OCI-006 Distribution endpoints | Built: pull, push, discovery and management; extra tags in the query F4 | R-OCI-003, R-OCI-009 to R-OCI-018 |
| PKG-OCI-007 Manifest kinds, negotiation | Built: no conversion | R-OCI-009, R-OCI-013, Q-OCI-8 |
| PKG-OCI-008 Non-image artifacts | Built on the registry side (content-agnostic), build caches of both forms included; ORAS built; a build cache and WebAssembly known as their kinds | R-OCI-013, R-OCI-050, R-OCI-053, R-OCI-054 |
| PKG-OCI-009 Referrers API | Built | R-OCI-016, R-OCI-024 |
| PKG-OCI-010 Referrer storage | Built (rows, no index item) | R-OCI-007, R-OCI-016 |
| PKG-OCI-011 Referrers tag schema | Built by not needing it; remotes pass the upstream's 404 | R-OCI-016, R-OCI-024 |
| PKG-OCI-012 Moving referrers with their subject | Built: a copied image takes its referrers and attachment tags | R-OCI-059, Q-OCI-323 |
| PKG-OCI-013 Podman | Built | R-OCI-030, R-OCI-035 |
| PKG-OCI-014 Docker Buildx | Built for multi-platform push and registry build caches of both forms, with the cache's kind and Buildx's commands | R-OCI-014, R-OCI-035, R-OCI-053 |
| PKG-OCI-015 BuildKit and registry caches | Built: both forms stored and pulled, kind `build-cache`, not scanned, never the latest; Buildx's commands | R-OCI-053, Q-OCI-311 |
| PKG-OCI-016 WebAssembly modules | Built with `wkg`: kind `wasm`, the config's facts, `wkg`'s snippets; `wasm-to-oci`'s artifacts known, the tool not offered | R-OCI-054, Q-OCI-312, Q-OCI-326, Q-OCI-327 |
| PKG-OCI-017 ORAS | Built: a client of the format with its snippets, offered for an artifact that is no image, chart or model; not run in the e2e set (Q-OCI-304) | R-OCI-050, Q-OCI-306 |
| PKG-OCI-018 Helm charts in OCI repositories | Built read-only: a chart's facts, README, values and Helm's commands, and Helm's e2e case; its images and its provenance, verified and gated; the index-based flavor is the format `helm` | R-OCI-042, R-OCI-060 |
| PKG-OCI-019 Setup instructions | Built for Docker (with Buildx's cache commands), Podman, Helm, the four model clients and `wkg` | R-OCI-030, R-OCI-050, R-OCI-053, R-OCI-054 |
| PKG-OCI-020 Scanning limited to images | [vulnerability-scanning.md](../vulnerability-scanning.md#images) R-VULN-033 | Built |

</details>

## Changes to other pages

The decisions of this page change other pages. Each change is made by the work package that builds its mechanism, in the same
change as its code, because several of the blocks are held equal to the code by tests (the contract blocks of R-ARCH-008 and
R-ARCH-009 by `TestR_ARCH_008_TheWrittenContractEqualsTheCode`):

| Page | Change | Decision |
|---|---|---|
| [README.md](../README.md) | INV-5: the key grammar; INV-6: `/v2/` served by the format `oci`, `_catalog` and `_token` at the registry root | Q-OCI-3, Q-OCI-4 |
| [architecture.md](../architecture.md) | R-ARCH-005: the `/v2/` row and the route-table rule admit the format's prefix and the core's three root routes; R-ARCH-008: `ProtocolBasePath` may be `/v2/{project}/{key}/` for the one format that declares the registry root, `Refusal.Registry` and the link builder render the base path, the optional remote interfaces `Authenticator` and `Revalidator`, `discover.Upstream.Artifact`, the optional `discover.Bounded`, `catalog.Facts.UpstreamPresets` (formerly the default credential hosts, ADR-198), `SetupData.ImagePrefix`; R-ARCH-009: the upload-session port of the host; R-ARCH-032: the state rows of R-OCI-032 | Q-OCI-4, Q-OCI-12, Q-OCI-13, Q-OCI-16, Q-ARCH-415 |
| [identity-and-authentication.md](../identity-and-authentication.md) | R-AUTH-001: the registry token as a credential of the `Authorization` header on `/v2/`, no session cookie there, `/v2/_token` among the routes whose credential the handler presents; R-AUTH-002: the `/v2/` rows of the challenge table; R-AUTH-022: the registry token, its form and that it is not a reference token; R-AUTH-023: a registry token enters the validation at step 2 with the hash it carries; R-AUTH-033: the Basic switch covers the token service; R-AUTH-041: the event `auth.registry_token.denied` (made with the token service) | Q-OCI-5, Q-OCI-50, Q-OCI-51, Q-OCI-53, Q-OCI-57 |
| [authorization.md](../authorization.md) | R-AUTHZ-007: the OCI table of R-OCI-006 (made with the token service); R-AUTHZ-026: the project key grammar | Q-OCI-3, Q-OCI-6 |
| [operations-and-observability.md](../operations-and-observability.md) | R-OPS-015: `auth.registry_token.denied` deduplicated like `token.rejected`; the event registry's row of `auth.registry_token.denied`; the metric `quader_oci_registry_tokens_total` (made with the token service) | Q-OCI-53 |
| [repositories-and-proxy.md](../repositories-and-proxy.md) | R-REPO-002: the key grammar; R-REPO-033: the token handshake's credential rule; R-REPO-050: `<format>.mirror` kept for an Owner without `repositories:write-config`, OCI among the formats that can mirror; R-REPO-051: versions are counted per version, not per item; R-REPO-054: the quota header is read by its integer before `;`; R-REPO-024: the probe reads a Bearer challenge as reachable, at the root of the host for the registry-root format | Q-OCI-3, Q-OCI-13, Q-OCI-16, Q-OCI-22, Q-REPO-280, Q-REPO-281, Q-REPO-295 |
| [storage.md](../storage.md) | R-STOR-011: status built, with the OCI page as its first user; the session row gains the repository the client addressed and a binding the format names (the OCI image name), both checked on every request | Q-OCI-12 |
| [endpoints.md](../endpoints.md) | R-EP-007: the Docker Engine mirror points at R-OCI-029 | — |
| [ha-and-helm.md](../ha-and-helm.md) | R-HA-041: the acceptance criterion points at the e2e set `oci` | — |
| [vulnerability-scanning.md](../vulnerability-scanning.md) | [Images](../vulnerability-scanning.md#images) (R-VULN-033 to R-VULN-037): each image manifest is scanned, an image's findings carry its digest, and a blocked pull answers `DENIED` | Q-OCI-2, Q-VULN-134 |
| [storage.md](../storage.md) | R-STOR-119: the copy of a version, with a format's closure (made on 2026-12-12; built by OC-P2) | Q-STOR-740 |
| [api-and-ui.md](../api-and-ui.md) | R-API-036: the reserved `images/promote` route is R-STOR-119's copy of a version (made on 2026-12-12) | Q-STOR-740 |
| [architecture.md](../architecture.md) | Q-ARCH-1210: Helm's image and provenance readers move into the leaf `internal/formats/chartarchive` (OC-P1) | Q-OCI-320 |
| [signatures.md](../signatures.md) | R-SIG-002: the OCI row names a chart's provenance layer (made on 2026-12-12; built by OC-4) | Q-SIG-470 |
| [endpoints.md](../endpoints.md) | R-EP-018: OCI implements the exposure adapter (made and built by OC-6) | Q-OCI-319 |

## Curation of a remote

### R-OCI-038 · The upstream catalogue and the delivery rules of an OCI remote
Priority: **P1** · Covers: quader-only

What an OCI remote answers to the catalogue and the rules of [remote-curation.md](../remote-curation.md) (R-CUR-003, R-CUR-007), from the
protocol research of 2026-11-23. The distribution specification has no search and no listing (its text does not contain `_catalog`);
what more a registry offers is its operator's, so the capabilities are the preset's (Q-CUR-15), and so is the hint under the
search field, a code the screen says in its language ([Q-CUR-166](../remote-curation.md#q-cur-166--the-hint-under-the-upstream-search-is-a-code-the-screen-says-in-its-language)):

| Upstream | Search | Levels | Versions (tags) and sizes |
|---|---|---|---|
| A registry without a preset | `none` (hint `ociRegistry`) | the root lists the names of `GET /v2/_catalog` (the mirror's listing, `mirror_listing.go`) where the registry answers it, else none | `tags/list`, `n=1000` a page; no size, time or digest per tag; a tag's digest by a `HEAD` of its manifest when its row is opened (a `HEAD` is no pull on Docker Hub) — sizes `unknown` |
| Docker Hub (`docker-hub`; catalogue host `hub.docker.com`, no credential) | `upstream`: `GET /v2/search/repositories/?query=&page_size=50` on the Hub API, which its operator does not document: used with the fallback of R-CUR-008; hint `dockerHub`, `dockerHubUnavailable` while the fallback has the search off | `namespace` → images: `GET /v2/namespaces/{namespace}/repositories` (documented); the namespaces themselves are not listable; official images are the namespace `library`; a namespace that lists nothing is unknown when `HEAD /v2/users/{namespace}` answers 404, and a name with a character outside `[a-z0-9_]` is not asked for, with the name without it suggested when Docker Hub has it (Q-CUR-165) | `GET /v2/namespaces/{namespace}/repositories/{image}/tags` (documented path; `full_size`, `last_updated`, `digest`, per architecture `size`, observed), the newest five pages of 100; the rest from `tags/list?n=10000` (Q-OCI-354) — sizes `known` |
| Quay (`quay`, same host) | `upstream`: `GET /api/v1/find/repositories?query=` (10 a page); hint `quay` | `namespace` → images: `GET /api/v1/repository?public=true&namespace=`; a namespace that lists nothing is unknown when `/api/v1/organization/{namespace}` and `/api/v1/users/{namespace}` answer 404 (Q-CUR-165) | `GET /api/v1/repository/{namespace}/{image}/tag/` (100 a page, `manifest_digest`, `last_modified`; no size for an index), read whole: its `tags/list` gives 100 a page too (Q-OCI-355) — sizes `perVersion` |
| GitHub (`ghcr`) | `none` (hint `ghcr`) | none: its listing needs a GitHub token with `read:packages`, which a registry credential is not | `tags/list`, 1,000 a page whatever `n` asks, in no order (Q-OCI-355) — sizes `unknown` |
| GitLab (`gitlab`; catalogue host `gitlab.com`, no credential) | `none` (hint `gitlab`) | `project` → images: `GET /api/v4/projects/{url-encoded path}/registry/repositories` for a public project; a group's listing needs a token and is not offered; its `404 Project Not Found` is an unknown project (Q-CUR-165) | `tags/list`; a tag's `total_size` from the project API when its row is opened — sizes `perVersion` |

- **The lookup** ([R-CUR-029](../remote-curation.md#r-cur-029--where-the-upstream-answers-no-search-the-tab-upstream-links-the-providers-own-search-and-says-how-to-enter-a-name)) takes an image's name and a pull reference: the registry's
  host before it and a `:tag` or `@digest` after it are left out. Where the search is `none`, ghcr.io links GitHub's search of
  packages and GitLab its projects' explore page; a registry without a preset links none.
- **Documentation** ([R-CUR-028](../remote-curation.md#r-cur-028--an-opened-package-of-the-tab-upstream-shows-its-documentation-and-the-facts-of-its-newest-version-read-through-and-not-stored), [Q-CUR-263](../remote-curation.md#q-cur-263--an-image-shows-no-readme-and-nothing-is-fetched-for-one)): none.
  An image carries no README, and the catalogue reads no manifest of an image it lists (the tag lists and the operators' APIs only), so
  its annotations (the description, the licence, the source) are not read before a version is stored, where R-OCI-039 shows them; a
  Helm chart's README lives in the chart's layer and is not fetched. The tab says so in one line.
- **The order of the tags** is the format's on every upstream ([remote-curation.md](../remote-curation.md)
  [Q-CUR-180](../remote-curation.md#q-cur-180--docker-hubs-and-quays-tags-are-listed-in-the-tag-order)): versions by the tag order, newest
  first, then the tags that are no version, newest first by the upstream's time (`last_updated`, `last_modified`) and else by their bytes.
  An image's tags are read whole as the table says and kept per replica, so the next page of the tab and a retry cost no request
  ([Q-OCI-355](#q-oci-355--an-images-tags-are-read-whole-in-the-largest-pages-the-upstream-gives-and-kept-per-replica)); a read the budget stops
  answers the part it read and the next call reads on ([Q-CUR-299](../remote-curation.md#q-cur-299--a-list-the-budget-stops-is-answered-in-part-and-read-on-where-it-stopped)).
  A tag named by a digest (`sha256-<64 hex>` with `.sig`, `.att`, `.sbom`, any other suffix or none)
  is offered by no upstream and counted in no total (Q-OCI-268, [Q-OCI-353](#q-oci-353--a-tag-named-by-a-digest-is-no-version-of-the-upstream-catalogue-and-shows-as-a-flag-of-the-version-it-belongs-to));
  where Docker Hub's or Quay's API tells the digests, the version whose digest (on Docker Hub also a platform's) it names shows **Signature**,
  **Attestation**, **SBOM** or **Attachment**; on an image with more tags than Docker Hub's five pages, the tags of those pages
  ([Q-OCI-354](#q-oci-354--the-attachments-docker-hubs-pages-tell-flag-their-tags-the-rest-come-from-the-tags-list-without-flags)).
  A tag that is a hash (a git commit, short or whole, alone or after `sha-`) is a version flagged `commit`, listed after every other tag and counted in
  `commitTags`; the tab shows it under **Commit tags** ([Q-OCI-356](#q-oci-356--a-tag-that-is-a-hash-is-a-commit-tag-a-detail-never-a-name)).
- **The version is the tag** (Q-CUR-10); its canon is the tag as given. A manifest by digest is delivered when the image is delivered with
  no version rule of it and no range of versions of its allow ([remote-curation.md](../remote-curation.md) R-CUR-026, Q-CUR-230), or when a delivered tag's stored
  document names the digest, directly or through a stored index (`oci_references`); otherwise it answers the refusal with the reason an
  emptied tags list gives (`outsideRange` under a range); a blob by digest when some version of the image is delivered. Under a range a tag
  that is no version of the tag order (`latest`, `main`) lies outside it (Q-CUR-223): `docker pull` without a tag is refused until
  `latest` is switched on by a version rule of its own. A tag that moves upstream delivers what it names when it
  is read.
- **Of an image with a request** a reader who does not decide is shown a manifest, a layer or an attachment only while a delivered
  tag holds it. What a waiting tag holds alone, and what no tag holds any more, is the deciders' until the decision
  ([Q-CUR-108150](../remote-curation.md#q-cur-108150--of-an-image-with-a-request-what-no-delivered-tag-holds-is-withheld)).
- **One version's download** is the probe's content (R-REPO-065, Q-OCI-224): the tag's manifest; of an index the manifests of
  `oci.platforms` with their attestations; their configs and layers.
- **Documents:** the tags list (the stored list and the pass-through pages of R-OCI-024) lists the delivered tags, filtered by the format on
  the name the cache knows (`deliveredMask` in `internal/formats/oci/delivery.go`; `Host.PathsAllowed` does not join the rules, because OCI
  asks it for both spellings of a Docker Hub name and a rule names one, [Q-CUR-42](../remote-curation.md#q-cur-42--the-places-the-rules-decide-as-built-kit-check-23-oci-and-debian-in-the-kit)); the catalog (R-OCI-017) lists a remote's image only while some version of it is delivered;
  the referrers of a refused manifest answer the refusal.
- **A referrers tag follows its subject** ([Q-CUR-160](../remote-curation.md#q-cur-160--an-oci-referrers-tag-is-no-version-it-follows-its-subject)):
  a tag of the referrers tag schema (`sha256-<hex of the subject>`) is no version of the image (`Classify` gives it none) and is delivered
  when its subject's digest is, by the rule above; Docker with the containerd image store asks for it after every pull whose referrers
  answer is a 404, and a refusal there failed the pull of an allowed tag.
- **What `docker` shows** (Docker 29, measured on 2026-11-24 by the leg `oci`): `Error response from daemon: error from registry: <image>
  <tag> is not allowed in <project>/<repo>: …`: Docker prints the message of the `DENIED` error and not its code.
- **Limits the downloads meet** (the preview says them): Docker Hub allows an anonymous caller 100 manifest pulls per window (observed as
  one hour on 2026-11-23, documented as six), counted per architecture of a multi-platform pull, and its Hub API answered with a limit of
  180 requests a minute; GitLab allows 500 unauthenticated requests a minute; Quay and ghcr.io name no number.

Acceptance criteria:

- Unit (kit checks 22 and 23, milliseconds): each preset's capabilities from its declaration; the tags list without a refused tag; a
  manifest by the digest of a refused tag answers the refusal while a delivered tag's digest is served.
- Unit (`internal/formats/oci`, milliseconds): the Hub search's fallback when the canned answer is a `404` or does not parse; an image's
  tags read once and paged from what was read, a read the budget stops answered in part and read on, Docker Hub's flags beside the
  tags list's rest (`TestR_OCI_038_AnImagesTagsAreReadOnceAndPagedFromWhatWasRead`,
  `TestR_CUR_008_AReadTheBudgetStopsAnswersWhatItReadAndReadsOn`, `TestR_OCI_038_DockerHubsPagesFlagTheirTagsAndTheTagsListAddsTheRest`).
- Integration (area `ociremote`, `TestR_OCI_038_AnAllowedTagsManifestIsServedByItsDigestAndAReferrersTagFollowsItsSubject`, about 1 s): the allowed tag's
  manifest by its digest is served, and the referrers tag of that manifest is asked upstream while that of a manifest no allowed tag names
  is refused.
- End-to-end (the leg `oci`, `TestOCICuration_R_CUR_004_…`): `docker pull` of a refused tag through the remote prints the text; the
  allowed multi-platform tag pulls; a tag downloaded ahead and allowed pulls from the cache.

## An image's facts

What `docker inspect`, `docker history` and a registry's tag page tell a person about an image, on the version's page (the owner's rule of
2026-11-25: metadata that is there is used and shown). The facts are the image's own: the annotations of its manifests, which are part of
the manifests every reader of the tag reads, and its configuration, the config blob's content, which a page shows only to a caller who
may read that blob.

### R-OCI-039 · The description, the licence and the links from annotations and labels
Priority: **P1** · Covers: quader-only

The keys `org.opencontainers.image.*` of the image specification become the facts every format shows: `description` the description,
`licenses` the licence (an SPDX expression, kept as one entry of `licenses`), `url`, `documentation` and `source` the links Homepage,
Documentation and Source repository, and `title`, `revision`, `created`, `version`, `vendor`, `authors`, `base.name` and `base.digest`
facts of the version.

- **Where they are read, in this order** ([Q-OCI-274](#q-oci-274--an-images-description-licence-and-links-come-from-the-annotations-first-and-the-labels-second)):
  the annotations of the tag's manifest; for an index, then the annotations of its first platform's manifest (the first child in platform
  order that the repository holds and that is no attestation); then the labels of that platform's configuration (of the image's own for an
  image manifest). **An annotation wins over a label**, key by key.
- **What the API sends.** The version's `metadata` holds the annotations' facts as `description`, `title`, `homepage`, `documentationUrl`,
  `repositoryUrl`, `revision`, `created`, `imageVersion`, `vendor`, `authors`, `baseName` and `baseDigest`, and their licence in the
  version's `licenses`. The labels' facts, for the keys the annotations did not give, are the member `labeled` with the same names and
  `licenses`; `labeled` is content of the config blob (R-OCI-040). Each value is bounded at 4 KiB.
- **The package list** shows the description of the annotations (the summary of R-API-029), never one of a label, and **its search**
  finds an image by that description, whatever the case (`Find`, the statement `OCIFindVersions`: the tag's manifest's annotation, else
  its first platform's, in the order above): a list and a search carry nothing of a config blob. The statement scans the repositories'
  manifest rows without an index, as Debian's search of its control data does.
- **On the screen** the description stands where every format's stands, under the name; the licence and the links where they stand for
  every format (`version-metadata.ts`). A link is a link only when its address is `https` or `http`; any other value (`git@…`,
  `javascript:…`) is shown as text. Every value is text, never markup.
- An image stored before the change keeps its annotations (they were stored with the manifest's row, R-OCI-007) and so shows the facts
  of its annotations at once; the labels' facts come with the configuration (R-OCI-040).

Acceptance criteria:

- Unit (`internal/formats/oci`, milliseconds, `TestR_OCI_039_AnnotationsWinOverLabelsAndLabelsAreContent`): an index's annotation wins
  over its platform's, which wins over a label; a label gives what no annotation gives; the summary is the annotations' description alone.
- Integration (area `oci`, `TestR_OCI_040_AnImagesFactsStandOnItsPageForWhoMayReadItsConfig`, about 2 s): the pushed image's
  annotation description stands on its page and in the package list, the label's licence and source in `labeled`; the search finds the
  image by its description in another case, and not by a label's text.
- Unit (`TestR_OCI_039_TheSearchFindsAnImageByTheDescriptionOfItsAnnotations`): `Find` asks the statement for a text search only.

### R-OCI-040 · The configuration, the layers and the history
Priority: **P1** · Covers: PKG-DOCKER-041

- **The layers.** An image manifest's config and layers are kept with its row in the manifest's order, each with its digest, media type
  and compressed size (`oci_manifests.blobs`, migration 00133), at most 1,000 layers and 200 KiB; the version's
  `metadata.blobs` maps the digest of each held image manifest (the tag's own, or each platform an index's repository holds) to
  `{config, layers, more}`. The layers are the manifest's, which every reader of the tag reads.
- **The configuration** of an image (a config of the media type `application/vnd.oci.image.config.v1+json` or
  `application/vnd.docker.container.image.v1+json`; a Helm chart's or an artifact's config is not read) is read by a bounded, strict
  reader ([Q-OCI-272](#q-oci-272--an-images-configuration-is-read-by-the-strict-reader-of-the-manifests-within-bounds-of-its-own)) into
  `oci_manifests.config_facts`: the created time, the author, the platform (`os`, `os.version`, `architecture`, `variant`), the user, the
  working directory, the stop signal, the entrypoint, the command, the shell, `ONBUILD`, the exposed ports, the volumes, the health check,
  the environment in its order, the labels by key, and the history oldest first (`created`, `created_by`, `comment`, `author`,
  `empty_layer`). What a bound left out is counted per list, a cut string is marked.
- **When it is read** ([Q-OCI-271](#q-oci-271--an-images-configuration-is-read-where-the-registry-holds-it-at-a-push-and-by-a-job-queued-when-the-config-is-stored)):
  a push reads it from the repository before it commits (the client uploaded it before the manifest) and writes it with the manifest's
  row, for every platform manifest of an index as it is pushed. Every other way a configuration comes to be stored (a remote's fill, whose
  client fetches the manifest before the config; a mirror's download and a download ahead, which no client fetches; a mount) passes the
  commit of the blob, which queues the job `oci-describe` (queue `index`, coalesce per repository, name and manifest, key
  `oci-describe:<repository id>:<name>:<hex>`, 5 attempts, 2 minutes) for every manifest of the name that waits for it, in the commit's
  transaction; a manifest stored while its config is stored already queues it in its own commit. The job reads the stored blob, never an
  upstream, and completes every row of the name that names it. A manifest whose config another row of the name read already takes that
  reading. Each commit of a blob asks one indexed question whether a manifest waits for it; a client's fetch reads nothing. A config the
  store cannot open now stays unread, and the job tries again; one that cannot be read is recorded with the reason (`too-large`,
  `invalid`) and not read again. What the job records raises the package's revision ([bastion.md](../bastion.md) R-BAS-105).
- **Who sees it** ([Q-OCI-273](#q-oci-273--an-images-configuration-and-labels-go-to-a-caller-who-may-read-its-config-blob)): the
  configurations are the member `metadata.configs` (the digest of each held image manifest to `{kind, unreadable, image}`; `unreadable`
  `not-read` while the repository holds the config and the job has not read it, `not-stored` while the repository does not hold it: a
  remote's config is stored when a client pulls the image through the repository), sent with `labeled` only to a caller who may read every config blob they were read from, the
  decision of a `GET` of `<name>/_blobs/<digest>` (the view's `ContentMetadata` and `ContentPaths`,
  [api-and-ui.md](../api-and-ui.md) R-API-058), and only while a download of each of those config blobs would be served to that caller
  now: the serve point decides it with the checks of the download (the malware gate, the vulnerability block, the delivery rules, the
  signature gate), and a configuration held so is absent with `metadata.contentHeld` naming the code the download would answer; the page
  says it is held, in the words of that refused download. The environment and the labels can hold what a builder baked into an image:
  they are in no list, no search hit, no audit event and no log
  ([docs/security/oci-image-facts.md](../../security/oci-image-facts.md)).
- **On the screen** (details on demand): the layers and the configuration with the history stand on the tab **Details**, per platform,
  each opened from the platform's row; nothing of them scrolls on its own, a long list grows the page.
- **A configuration left unread** (a job `oci-describe` that ended after its attempts) is read from what the repository holds: the task
  `describe` ([operations-and-observability.md](../operations-and-observability.md) R-OPS-019), which a worker queues when it
  starts while such a manifest exists, queues `oci-describe` for every manifest of a local or a remote repository whose stored
  configuration is not read, within its bounds (batches of 100 by the id of the manifest's item, at most 1,000 a run, none while 200
  describe jobs wait, the run after it in 5 minutes from its cursor, priority 200 after the jobs a commit queues). Every image manifest
  is written with its layers, so the job reads only the stored configuration. A run over a described store queues nothing.

Acceptance criteria:

- Unit (`internal/formats/oci/manifest`, milliseconds): `TestR_OCI_040_ReadsTheConfigurationBuildxWrote` reads the configuration Docker
  Buildx of Docker 28 wrote (`testdata/buildx-config.json`); `…_RefusesWhatTwoReadersCouldReadDifferently`, `…_ReadsKeysAsTheRuntimeDoes`
  and `…_BoundsWhatItKeeps` pin the strict reading and the bounds.
- Unit (`internal/formats/oci`, milliseconds, `TestR_OCI_040_APushReadsTheConfigAndTheConfigsCommitQueuesARowWithout`): a push records
  the configuration and the blobs; for a row without a configuration, the commit of its config queues the read, a layer's commit and a
  client's fetch do not.
- Unit (`internal/formatdata/oci`, milliseconds, `TestR_OCI_040_TheDescriptionReadsOnlyWhatTheRepositoryHolds`): the job reads a stored
  configuration not read, and nothing of an index, an artifact's config, a config read already or one the repository does not hold.
- Unit (`internal/authz`, milliseconds, `TestR_OCI_040_AFileOfAVersionIsDecidedOnItsPath`): the read of a file by its path follows a
  grant's path pattern while the version stays readable.
- Integration (area `oci`, about 2 s): the pushed configuration of the Buildx fixture stands on the version's page; a person whose grant
  excludes `**/_blobs/**` reads the version, its layers and its annotations and none of `configs` or `labeled`.
- Integration (area `oci`, `TestR_OCI_040_AConfigurationLeftUnreadIsDescribedFromWhatTheRepositoryHolds`, about 9 s with a worker's
  start): a row whose configuration was left unread gets it from the task a starting worker queues; a second run queues nothing.
- Unit (`internal/signatures/gate`, milliseconds, `TestR_OCI_040_AScreenIsHeldByTheDecisionOfTheDownload`): the hold answers the code a
  download answers for every refusal, and a pending check's code, at once and without recording; (`internal/packages/view`,
  `TestR_OCI_040_ContentGoesOnlyWhereItsDownloadWouldBeServed`) a held config drops `configs` and `labeled` and names the code.
- Integration (area `ociremote`, `TestR_OCI_040_ARemotesConfigurationIsReadOnceItIsStored`, about 5 s with a worker, on a remote with
  `downloadOnProbe` off so that no background download of the tag's probe stores the configuration first): `not-stored` after
  the tag's fetch, the stub's labels and history once the fetch of the config stored it, and the configuration held with
  `not_allowed_in_repository` once the remote's rules block the image.

### R-OCI-041 · The version page's head, the commands and the files of an image
Priority: **P1** · Covers: quader-only

- **The other tags of the digest** stand in the version page's head beside the tag (the tags the lists show of the same image, R-API-029
  `group=content`), each a link to its own page. The version details carry them as `aliases` and `aliasesMore`, read and decided as the
  list by content reads an entry's ([api-and-ui.md](../api-and-ui.md) R-API-029): a tag the reader may not read is not named.
- **Pull by digest** is the second line of Docker's and of Podman's tab in the panel of a version's commands ([api-and-ui.md](../api-and-ui.md)
  Q-UI-1240), wherever the panel stands (the head of the version's page, a repository's row, a version's row):
  `docker pull <host>/<project>/<repo>/<name>@sha256:…`, and Podman's alike; the digest is the version's. A chart's panel has none.
- **The tab Files** lists what the image is made of by name and size: the manifest (an index's and each held platform's), each
  platform's config and its layers, in the manifest's order, each digest behind its checksums button; the tag item's path
  (`<name>/_tags/<tag>`) is not shown there.
- **The files in a layer.** A layer whose media type is a tar without compression (it ends with `.tar`: the folders of KitOps, ModelPack
  and Docker Model Runner, and an image built without compression) offers **Show files**. The files stand below the table: path, size, and a
  link's target; folders are left out. `GET /api/v1/packages/{packageId}/versions/{version}/layers/{layerDigest}/files` reads them from the
  stored layer, a page at a time, by the walk the model check reads a tar with ([malware-scanning.md](../malware-scanning.md) R-MAL-046)
  ([Q-OCI-21020](#q-oci-21020--the-files-of-a-tar-layer-are-read-from-the-stored-layer-page-by-page)):

  | Answer | When | The page says |
  |---|---|---|
  | `listed`, `complete: true` | the layer is an uncompressed tar | the files, 100 at first and 100 more with **Show more** |
  | `listed`, `complete: false` | the tar breaks off, or holds a header the reader refuses | the files before it, and that the list ends there |
  | `not_a_tar` | anything else, a compressed layer included ([H-5187](#h-5187--the-files-in-a-compressed-layer-are-not-listed)) | that its files are not listed |
  | `held` with the code | a download of the layer would be refused now, or waits for a check | the words of that refusal; it asks again while the page is seen |
  | `404` | the version names no such layer, or no repository the caller may read it in stores it | that the layer is not stored where the reader may read it |

  A Bastion's page offers no **Show files**: its catalogue holds no such document.
- **The kind of artifact** is a word, with the media type as its title: an image, a Helm chart, a signature, an SBOM, an attestation or
  another artifact (`metadata.kind`: `image`, `helm-chart`, `signature`, `sbom`, `attestation`, `other`). What is scanned as an image
  (`oci_manifests.image`) is an image, whatever type it or its config names; everything else is read from the media type and
  the artifact type (the manifest's own, else its config's;
  [Q-OCI-2590](#q-oci-2590--what-is-scanned-reads-as-an-image-and-the-two-exempt-configs-stay-exempt)). A remote's build cache reads as an
  image until its config is stored (R-OCI-053). A Helm chart's facts, README and values are R-OCI-042.

Acceptance criteria:

- Unit (`internal/formats/oci`, milliseconds, `TestR_OCI_041_KindOfArtifact`): the words for the media types of an image, an index, a
  Docker image, a Helm chart, a cosign signature, an SPDX document, a Sigstore bundle and an unknown artifact; an image under a chart's, an
  SBOM's or an unknown `artifactType`, and image layers under an unknown or a chart's config, are images.
- Integration (area `oci`, in `TestR_OCI_040_AnImagesFactsStandOnItsPageForWhoMayReadItsConfig`): a second tag of the image is the
  version's `aliases`.
- The files in a layer. Unit (`internal/malware/modelcheck`, milliseconds, `TestR_OCI_041_*`): the pages of a tar joined are its files, a
  compressed tar is none, an entry with holes does not end the list, a page stops at each of its bounds. Integration (area `oci`, in
  `TestR_OCI_047_…`): a KitOps model's folder in two pages; `404` for a grant without `**/_blobs/**` and for another version's layer, `400`
  for another layer's cursor, `not_a_tar` for a GGUF. Integration (area `ociremote`, in `TestR_OCI_040_ARemotes…`): `404` before the layer
  is stored, `held` under a rule that blocks the image. Web unit (`layer-files.spec.ts`, and one case in `package-version.spec.ts`).
- Web unit (`image-facts.spec.ts`, milliseconds): the facts, the parts, the history matched to its layers, the hidden and the unread
  configuration, the kind's word, the cut digest; the details component with a history of more steps than it shows at first.
- Renders (`package-version-oci-*`): the head with the other tags, the panel's digest line, the tab Files and the details per platform;
  `package-version-oci-layer-files`: a layer's files, and a list longer than its first page.

### R-OCI-042 · A Helm chart's facts, README and values, and Helm's commands
Priority: **P1** · Covers: PKG-OCI-018

The owner's decision of 2026-11-25 ([Q-OCI-275](#q-oci-275--a-helm-chart-in-an-oci-repository-shows-its-facts-its-readme-and-its-values-read-only)):
a Helm chart an OCI repository holds is shown as a chart, read-only, with Helm's commands. A chart is stored, served and removed as every
OCI artifact is; the index-based flavor (`index.yaml`, `helm repo add`) is the format `helm` ([helm.md](helm.md) R-HELM-001),
whose version page shows the same blocks ([api-and-ui.md](../api-and-ui.md) Q-UI-2030).

- **What a chart is.** A manifest whose config is of the media type `application/vnd.cncf.helm.config.v1+json` and whose layer is the
  chart's package (`application/vnd.cncf.helm.chart.content.v1.tar+gzip`), as `helm push` writes it. Its kind is `helm-chart`, the word
  "Helm chart" (R-OCI-041). A provenance layer (`…provenance.v1.prov`) is listed among its files and not read.
- **Its facts** are its Chart.yaml, which `helm push` stores as the config blob in JSON, read at the push and by the job `oci-describe`
  once a remote's config is stored, by the reader of R-OCI-040 (the same strict reading, the same bounds of a string and of the kept JSON; at most 64
  keywords, 32 sources, 64 maintainers, 128 dependencies and 128 annotations): the name, the version, the app version, the description,
  the type, the Kubernetes version, the keywords, the home, the sources, the maintainers, the dependencies (name, version range,
  repository, condition, alias), the annotations and `deprecated`. They are `metadata.configs[<digest>].chart`, content of the config blob
  as an image's configuration is (Q-OCI-273). The description, the home, the first source and the licence the annotation
  `artifacthub.io/license` names fill `labeled` for what the manifest's annotations leave (R-OCI-039: Helm writes the title, the version,
  the description and the address as annotations already); the version page shows them where every format shows them, the
  dependencies as a list. `deprecated` alone is read with every summary, outside the gated configuration: a deprecated chart carries the
  mark and the banner every format's deprecated version carries ("Deprecated.") in every list, the switch, the search suggestions and on
  its page, and the filter `deprecated` finds it ([api-and-ui.md](../api-and-ui.md) R-API-085, Q-API-444). The tab Upstream shows no mark
  for a chart the remote has not cached: the registry's catalogue carries no chart's configuration. The Kubernetes version (`kubeVersion`)
  is read the same way by the grades, a local tag's and a remote's alike: it is the runtime of the chart's grade, which names Kubernetes
  with its end of life beside N/A ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-056,
  [Q-VULN-340](../vulnerability-scanning.md#q-vuln-340--a-charts-kubeversion-is-read-from-its-facts-and-a-debian-suite-is-judged-by-its-codename)).
- **Its README and its `values.yaml`** are read once from the content layer the repository holds, never unpacked to disk, by the
  bounded reader of untrusted archives (R-ARCH-028) in the leaf `internal/formats/chartarchive`, which the format `helm` shares
  ([architecture.md](../architecture.md) Q-ARCH-1195): at most 10,000 entries, 256 MiB declared and 256 KiB read, the first `README.md` (else `README.markdown`, `README.txt`, `README`) and the first `values.yaml` at the chart's root only (a
  subchart's or a template folder's are not the chart's), each cut at 64 KiB and marked; a link entry is never followed (one that
  points out of the archive refuses the read), and a file packed twice counts once where its copies are equal ([helm.md](helm.md#q-helm-46--a-file-a-chart-archive-holds-twice-with-the-same-content-counts-once)
  Q-HELM-46). The README is wiki content (R-AUTHZ-034): `hasReadme` and the README operation
  (R-API-029), rendered and sanitized by the README renderer as every format's. The values are `metadata.chartFiles` (`values`,
  `valuesCut`, `hasValues`), content of the layer (Q-OCI-273), shown on a tab Values in the code window of the snippets, which highlights
  YAML already (`code-syntax.ts`). A layer the repository does not hold (a
  remote's that no client fetched) gives neither. The text read, or the reason it could not be read, is kept as JSON with the manifest's
  row (`oci_manifests.chart_files`): a push reads it before its commit, and a layer stored after its manifest is read by the job
  `oci-describe` its commit queues; a copy, a promotion and the trash's restore carry it, and a view reads the row and never opens the
  layer ([Q-OCI-348](#q-oci-348--a-charts-readme-and-values-are-read-once-and-kept-with-the-manifests-row)). A row whose text was
  not read shows neither until the job or the task `describe` reads it
  ([Q-OCI-349](#q-oci-349--a-chart-stored-before-its-text-was-kept-is-read-by-the-task-describe-not-by-its-page)).
- **The page leads with its documentation** ([Q-OCI-276](#q-oci-276--a-charts-version-page-opens-on-its-readme-an-images-keeps-its-page)):
  a chart's version page opens on its tab README where it has one; an image's page is unchanged, and the repository's list is unchanged.
- **Helm's commands.** The format registers the client `helm` (`Descriptor.Clients`, R-OCI-030) with the templates `configure`
  (`helm registry login <host>` reading `$QUADER_TOKEN` on standard input, `--username quader`; interactive where the repository is open to
  anonymous readers), `install` (`helm pull oci://<image prefix>/<name> --version <version>` and `helm install my-release oci://<image
  prefix>/<name> --version <version>`) and `publish` (`helm package ./mychart` and `helm push mychart-0.1.0.tgz oci://<image prefix>`). The
  host of the login is the image prefix's host and port (the template function `registryhost`): Helm signs in to a host, not to a path.
  A chart's commands offer Helm alone, an image's never (`clientsOfKind` of the web application); **Set up client** lists Helm beside
  Docker and Podman.
- **Who builds on it** ([api-and-ui.md](../api-and-ui.md) R-API-086, [Q-OCI-13060](#q-oci-13060--a-charts-dependency-in-oci-is-the-image-name-its-address-leads-to-on-this-installation)):
  the page's section **Used by** lists the charts in OCI repositories of this installation that name the chart as a dependency at its
  `oci://` address here, each by its name and version with the range; an image has no such section.

Acceptance criteria:

- Unit (`internal/formats/oci/manifest`, milliseconds, `TestR_OCI_042_ReadsAChartsConfiguration`): the facts, the bound of the
  dependencies, a value of a type Helm refuses.
- Unit (`internal/formats/chartarchive`, milliseconds): the README and the values at the root, a subchart's README and a template folder's
  not, a link entry not followed, a link out of the archive refusing the read, a file over the bound cut, no archive.
- Unit (`internal/formats/oci`, milliseconds, `TestR_OCI_042_HelmSignsInToTheHostAndPullsByAnOCIReference`).
- Integration (area `oci`, `TestR_OCI_042_AChartsPageShowsItsFactsReadmeAndValues`, about 4 s): a chart pushed as Helm's client pushes
  one (in process, no `helm` binary) is `helm-chart` with its facts, its README rendered, its values and the charts that use it.
- Renders (`package-version-oci-chart*`): the README with a table and code, values of 200 lines, the dependencies, a deprecated chart.

## Model artifacts

Status: built on 2026-12-12 (FULL.md block L4). A model
artifact is stored, served, signed, mirrored and removed as every OCI artifact; this part says what differs: what makes a manifest a model,
its facts and files on the screens, its clients, and its sizes. Read on 2026-12-11 from the clients' sources at their current release and
from Docker Hub's `ai/smollm2` (manifests and configs only) [V]:

| Packaging | Written by | `artifactType` | Config | Layers | A layer's path |
|---|---|---|---|---|---|
| Docker model | `docker model package` (Model Runner v1.2.11) | none | `application/vnd.docker.ai.model.config.v0.1+json`, `…v0.2+json` | `application/vnd.docker.ai.` + `gguf.v3`, `safetensors`, `dduf`, `license`, `mmproj`, `chat.template.jinja`, `model.file`, `vllm.config.tar`, `dir.tar` | `org.cncf.model.filepath` |
| ModelPack | `modctl` on `main`, `docker model package --format cncf`, `kit pack --use-model-pack`; Docker Hub's `ai/smollm2:360m` and `:360m-safetensors` | `application/vnd.cncf.model.manifest.v1+json` | `application/vnd.cncf.model.config.v1+json` | `application/vnd.cncf.model.` + `weight`, `weight.config`, `doc`, `code`, `dataset` + `.v1.raw`, `.v1.tar`, `+gzip`, `+zstd` | `org.cncf.model.filepath` |
| ModelPack, first names | `modctl` v0.2.1 to v0.2.3, every release so far | `application/vnd.cnai.model.manifest.v1+json` | `application/vnd.cnai.model.config.v1+json`, the same document | `application/vnd.cnai.model.` + `weight`, `weight.config`, `code`, `doc` + `.v1.raw`, `.v1.tar` | `org.cnai.model.filepath` |
| KitOps ModelKit | `kit pack` v1.17.0 | `application/vnd.kitops.modelkit.manifest.v1+json` | `application/vnd.kitops.modelkit.config.v1+json`, the Kitfile in JSON | `application/vnd.kitops.modelkit.` + `model`, `modelpart`, `dataset`, `code`, `docs`, `mcpb` + `.v1.tar` (default, uncompressed) or `.v1.raw`, `+gzip`, `+zstd` | the Kitfile's path of the layer [I] |
| ORAS artifact | `oras push` v1.4.0 | `--artifact-type`, else `application/vnd.unknown.artifact.v1` | the empty descriptor `application/vnd.oci.empty.v1+json` | a file `application/vnd.oci.image.layer.v1.tar` whatever it holds; a folder `…tar+gzip` | `org.opencontainers.image.title` |
| ORAS artifact, older layout (image specification 1.0) | `oras-go` v2.6.3 | none | the blob `{}` under `application/vnd.unknown.config.v1+json` or the artifact's own type | a file `application/vnd.oci.image.layer.v1.tar` whatever it holds | `org.opencontainers.image.title` |
| Modelcar, RamaLama `car` and `raw` | `docker build`, `podman build`, `ramalama push --type car\|raw` | none | an image's | an image's | — (an image) |

Docker Hub's `ai/smollm2:latest` is a Docker model (a GGUF layer of 270,590,624 bytes and a licence); its `:360m` (one GGUF) and
`:360m-safetensors` are ModelPack with raw layers. No `ai/` tag read was an index; which packaging the other tags carry was not read.

### R-OCI-047 · What a model is, and that it is no image
Priority: **P1** · Covers: quader-only

Status: **Built** (OM-1; an image that calls itself a model, SRF-OCI-1; EROFS layers, SRF-EROFS-1; the empty config by its digest, SRF-EXEMPTCONFIG-1, in an OCI manifest, SRF-OLDARTIFACTCONFIG-1): `PackagingOf` of [manifest/model.go](../../../internal/formats/oci/manifest/model.go),
`IsImage` of [signatures_gate.go](../../../internal/formats/oci/signatures_gate.go), `setKind` of
[view_facts.go](../../../internal/formats/oci/view_facts.go); unit `TestR_OCI_047_R_VULN_059_AModelIsNoImage`, integration
`TestR_OCI_047_AModelIsStoredAndNotScannedAsAnImage`.

- **A model** is an image manifest (OCI or Docker, no index) that is no attachment ([signatures.md](../signatures.md#r-sig-063--what-the-gate-judges-the-format-names-it)
  R-SIG-063) and no image (below), and whose config is one of the five model configs of the table above, or whose `artifactType` is one
  of the three model manifest types; an index whose `artifactType` is KitOps' `application/vnd.kitops.modelkit.index.v1+json` is one too. Its kind
  (R-OCI-041) is `model`, the word "Model", and the version's `metadata.modelPackaging` names the packaging: `docker`, `modelpack`
  (both ModelPack spellings) or `kitops`
  ([Q-OCI-300](#q-oci-300--a-model-is-known-by-its-config-or-its-artifacttype-and-the-empty-config-makes-no-image)). A list reads the
  row's `artifact_type` (the manifest's own, else its config's) and the config's media type its `blobs` keep, so either names a model,
  and `oci_manifests.image`, which says that the manifest is none.
- **What a runtime would run is an image, whatever the manifest calls itself**
  ([Q-OCI-364](#q-oci-364--a-manifest-that-calls-itself-a-model-is-an-image-while-it-holds-what-a-runtime-runs)). Only a model's **config** takes a
  manifest out of the image scan, and only while no layer is a root filesystem's (`application/vnd.oci.image.layer.*`,
  `application/vnd.docker.image.rootfs.*`, `application/vnd.erofs.layer.*`, encrypted or not: [Q-OCI-367](#q-oci-367--every-layer-type-a-runtime-unpacks-makes-an-image-erofs-and-encrypted-layers-included)); an
  `artifactType` never does. So an image under a model's `artifactType`, and a model's config
  over image layers, are images: scanned, held by `onMissingData: block` until their scan, of the kind `image` and without
  `metadata.modelPackaging`. A model pushed by hand with ORAS under a model's config keeps ORAS's default layer type
  `application/vnd.oci.image.layer.v1.tar` and is therefore an image whose scan fails; with the packaging's own layer types it is a model.
- **A model is no image.** `oci_manifests.image` is false (`IsImage`) for every packaging of the table, so no image
  scanner pulls it ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-059), though Docker's `application/vnd.docker.ai.*`
  layers begin like Docker's image layers. The empty configuration is one blob, `{}`, known by its digest
  (`sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a`). It leaves a manifest out of the scan, whatever its layers, under
  every configuration type but those a runtime reads as an image's. So an ORAS artifact, whose file layer is
  `application/vnd.oci.image.layer.v1.tar`, is no image in either layout; its kind stays what its `artifactType` says (`other` unless known).
  Other bytes under such a type exempt nothing: its layers decide. All of this holds in an OCI image manifest alone; under Docker's manifest
  type the config's type, else the layers decide
  ([Q-OCI-5740](#q-oci-5740--a-config-takes-a-manifest-out-of-the-image-scan-by-its-bytes-not-by-its-type)). A row stored before keeps the `image` it was given; a push of the manifest again does not change it.
- **An image stays an image.** A modelcar (KServe), a RamaLama `car` or `raw` image and any image whose layers hold a model carry an image
  config: they are images and scanned as images ([vulnerability-scanning.md](../vulnerability-scanning.md#h-3143--a-modelcar-larger-than-the-image-bound-fails-its-vulnerability-scan)
  H-3143).
- **What applies unchanged:** the push, the pull, mounts, the referrers and the signatures of a model, tags and their order, deletes and
  the untagged sweep, the cleanup rules (a model's tag such as `360m` or `latest` is in no version line, so the version-line rules never
  select it), virtual repositories, curation, quotas, replication, the Bastion, bound hosts and the Docker Hub preset: Docker Hub's
  `ai/smollm2:360m` is `<image prefix of the remote>/ai/smollm2:360m`, two segments, so no `library/` is added (Q-OCI-14). The malware scan
  reads a model's layers as every blob's, with the model check ([malware-scanning.md](../malware-scanning.md) R-MAL-044, R-MAL-046).

Acceptance criteria:

- Unit (`internal/formats/oci`, milliseconds, `TestR_OCI_047_R_VULN_059_AModelIsNoImage`): Docker Hub's `ai/smollm2:latest` and `:360m` as Docker
  Hub serves them (`testdata/models/`), and the shapes `docker model package` in both formats, `modctl` v0.2.3 and `main`, `kit pack` with
  and without `--use-model-pack` and `oras push` of a file and a folder write (assembled by the test from the tools' sources; each a few
  hundred bytes, a GGUF of 112 bytes, no weights) are `model` with their packaging, or `other`, and none is an image; a modelcar built
  `FROM busybox` and an image with a `application/vnd.docker.ai.gguf.v3` layer under an image config stay images. Each `artifactType` that
  names a model over an image's config, and each model config over an OCI, a Docker, an encrypted or an EROFS layer, is an image of the
  kind `image`.
- Integration (area `oci`, `TestR_OCI_047_AModelIsStoredAndNotScannedAsAnImage`, about 3 s, a GGUF of 112 bytes): a Docker model, a
  ModelPack and an ORAS file pushed in process are `model` or `other`, `oci_manifests.image` is false and no `vuln_image_scan` row is made;
  an image pushed under a ModelPack's `artifactType`, and an image's configuration under the empty or the cache config's type, are of the
  kind `image` in the version and the package list and have their scan rows.

### R-OCI-048 · A model's facts
Priority: **P2** · Covers: quader-only

Status: **Built** (OM-2): the reader of [manifest/model_config.go](../../../internal/formats/oci/manifest/model_config.go),
`modelFactsOf` of [model_facts.go](../../../internal/formats/oci/model_facts.go); unit `TestR_OCI_048_ReadsAModelsConfig`,
`TestR_OCI_048_AModelsFactsStandForWhoMayReadItsConfig`, integration in `TestR_OCI_047_AModelIsStoredAndNotScannedAsAnImage`.

A model's config is read as an image's is (R-OCI-040: the strict reader, its bounds, at the push and by the job `oci-describe`), as a
third kind of `ConfigKind`, `model`, into `oci_manifests.config_facts` and the member `metadata.configs[<digest>].model`, content of the
config blob for whoever may read it (Q-OCI-273); the version's `metadata.modelFacts` lists them for the screens as label and value, in the
order of the table below (the four of the facts line marked `plain`), under the same gate. A config is at most 1 MiB; a string is cut at 256 bytes and marked, a list at 16 items;
Docker's maps (`gguf`, `safetensors`, `diffusers`) are not read
([Q-OCI-301](#q-oci-301--a-models-facts-are-read-from-its-config-not-from-its-weights)).

| Fact | Docker model | ModelPack (both spellings) | KitOps | Where it stands (R-UI-287) |
|---|---|---|---|---|
| Parameters | `config.parameters` (`361.82 M`) | `config.paramSize` (`8b`) | — | the facts line |
| Quantisation | `config.quantization` (`IQ2_XXS/Q4_K_M`) | `config.quantization` | — | the facts line |
| Format | `config.format` (`gguf`) | `config.format` | `model.format`, else `model.framework` | the facts line |
| Architecture | `config.architecture` (`llama`) | `config.architecture` | — | the facts line |
| Context size | `config.context_size` | — | — | Details |
| Precision | — | `config.precision` | — | Details |
| Capabilities | — | `config.capabilities` (input and output types, tool usage, reasoning, languages) | — | Details |
| Name, family, version, vendor | — | `descriptor.name`, `family`, `version`, `vendor` | `model.name`, else `package.name`; `model.version`, else `package.version` | Details |
| Created | `descriptor.created` | `descriptor.createdAt` | — | Details, where the manifest's annotation `org.opencontainers.image.created` names none |
| Description, licence, links | a licence layer, listed as a file | `descriptor.description`, `licenses`, `docURL`, `sourceURL` | `package.description`, `package.license`, `model.license` | `labeled` for what the manifest's annotations leave (R-OCI-039) |

Acceptance criteria:

- Unit (`internal/formats/oci/manifest`, milliseconds, `TestR_OCI_048_ReadsAModelsConfig`): the facts of each fixture of R-OCI-047, a cut
  string, a list over its bound, a config of 2 MiB unread with `too-large`, a value of a type the producer would not write.
- Unit (`internal/formats/oci`, milliseconds, `TestR_OCI_048_AModelsFactsStandForWhoMayReadItsConfig`): the `modelFacts` of the Docker
  model and the ModelPack, and a ModelPack's licence in `labeled`.
- Integration (area `oci`, in `TestR_OCI_047_…`): the pushed Docker model's parameters and quantisation stand in the version's
  `metadata.configs` and `modelFacts`; a reader whose grant excludes `**/_blobs/**` reads the version, its kind and its layers, and none of
  them.

### R-OCI-049 · A model's files are named by their path or their role
Priority: **P2** · Covers: quader-only

Status: **Built** (OM-2, OM-3): the path in `Descriptor.Path` of [manifest/manifest.go](../../../internal/formats/oci/manifest/manifest.go)
and `BlobDescriptor.Path` of [rows/facts.go](../../../internal/formats/oci/rows/facts.go), a KitOps layer's path in the config's `files`;
the names of the tab Files by `layerNames` of [model-layers.ts](../../../web/src/app/views/packages/model-layers.ts).

- **By path.** The tab Files lists a model's layers by the path a layer names: `org.cncf.model.filepath`, `org.cnai.model.filepath`,
  `org.opencontainers.image.title`, else the Kitfile's path of the layer. The path is kept with the layer in `oci_manifests.blobs`
  (`path`, at most 512 bytes, cut and marked `pathCut`); the Kitfile's path is matched by the layer's digest the Kitfile stores and, as
  content of the config, read only by whoever may read the config (`metadata.configs[<digest>].model.files`) ([Q-OCI-302](#q-oci-302--a-models-file-is-named-by-the-path-its-layer-names-else-by-its-role)).
- **By role** where no path is named: Docker's types as "Weights (GGUF)", "Weights (safetensors)", "Weights (DDUF)", "License",
  "Multimodal projector", "Chat template", "Model file", "vLLM configuration", "Folder"; ModelPack's as "Weights", "Weight configuration",
  "Documentation", "Code", "Dataset"; KitOps' as "Model", "Model part", "Dataset", "Code", "Documentation", "MCP bundle"; a second layer of
  one role is numbered ("Weights 2"). A layer of another artifact that names a path (an ORAS file) is named by it too; one of neither
  stays "Layer 3".
- **A hash is a detail** ([api-and-ui.md](../api-and-ui.md#r-ui-283--a-hash-is-a-detail) R-UI-283): the config and the manifest are
  "Config" and "Manifest" as an image's; each row's digest opens from its checksums button.
- **A folder** packed as an uncompressed tar is one row, whose files open below the table (R-OCI-041).

Acceptance criteria: unit (`internal/formats/oci`, milliseconds, `TestR_OCI_049_ALayerKeepsThePathItNames`) for each fixture and a path
of 600 bytes cut; integration (in `TestR_OCI_047_…`) the ModelPack's layer path in `metadata.blobs`; web unit
(`model-layers.spec.ts`, milliseconds) the names by path, by role and numbered; renders `package-version-oci-model*` with the check
`hash-primary`.

### R-OCI-050 · The clients of models
Priority: **P2** · Covers: PKG-OCI-017

Status: **Built** (OM-4): `clients` and `modelTemplates` of [setup.go](../../../internal/formats/oci/setup.go), the part "Models" of
[guide.go](../../../internal/formats/oci/guide.go) ([guide/models.md](../../../internal/formats/oci/guide/models.md) and its three
sections), `clientsOfKind` of [clients.ts](../../../web/src/app/features/setup/clients.ts) over `modelPackaging` of the lists; unit
`TestR_OCI_050_TheModelClientsSnippets` and `TestR_OCI_050_TheRealmIsOnTheAuthorityTheRequestArrivedOn`, kit check 8, web unit
`clients.spec.ts` and `version-command.spec.ts`.

| Client | `configure` | `install` | `publish` |
|---|---|---|---|
| `docker-model`: Docker Model Runner (`docker model`, standalone `dmr`) | `docker login <host> --username quader --password-stdin`; Model Runner reads `~/.docker/config.json` (or `DOCKER_USERNAME` and `DOCKER_PASSWORD`) [V] | `docker model pull <image prefix>/<name>:<version>` | `docker model package --gguf "$PWD/model.gguf" --push <image prefix>/<name>:<version>` (the path is absolute) |
| `modctl` | `modctl login --authfile /dev/stdin <host>` reading a credentials document of the token on standard input ([Q-OCI-307](#q-oci-307--modctl-signs-in-with-a-credentials-document-on-standard-input)) | `modctl pull <image prefix>/<name>:<version>` | `modctl build -f Modelfile -t <image prefix>/<name>:<version> .` and `modctl push …` |
| `kit` | `kit login <host> --username quader --password-stdin` | `kit pull <image prefix>/<name>:<version>` and `kit unpack … -d ./model` | `kit pack . -t <image prefix>/<name>:<version>` and `kit push …` |
| `oras` | `oras login <host> --username quader --password-stdin` | `oras pull <image prefix>/<name>:<version>` | `oras push <image prefix>/<name>:<version> ./model.gguf` |

- **Registered** in `Descriptor.Clients` after `docker`, `podman` and `helm` (R-OCI-030), with the templates above and the same rules:
  the token only by reference; `<host>` is the registry host of the image prefix, as Helm's; anonymous access signs in without the
  token; at a Bastion no `configure`. Only Model Runner runs in the e2e set (R-OCI-052); the others are registered for the major their
  snippets are written for, as Helm is.
- **The version's commands** (R-OCI-041) offer the clients of its packaging: a Docker model Model Runner; a ModelPack Model Runner and
  `modctl`; KitOps `kit`; a model whose packaging the row does not carry all four; an artifact that is no image, chart or model (the
  empty config's, a signature, an SBOM, an attestation) `oras` ([Q-OCI-306](#q-oci-306--an-artifact-that-is-no-image-chart-or-model-is-offered-oras));
  a model no `docker pull` and no pull by digest ([Q-OCI-303](#q-oci-303--a-models-commands-are-its-packagings-clients)). The package
  list carries `modelPackaging` of the latest version and the version list with `include=kind` that of each version
  ([api-and-ui.md](../api-and-ui.md) R-API-029), so that a row's menu offers the same clients as the version page.
- **Model Runner's realm guard** [V, `transport.go` of `pkg/distribution/oci/remote` at v1.2.10 and v1.2.11]: Model Runner refuses a
  token realm on `localhost`, a Docker-internal name, or a host that resolves to a private, loopback or link-local address, and from
  v1.2.11 allows one on the registry's own authority (host and port), cloud metadata addresses never. Quader's realm is on the authority the
  request arrived on (R-OCI-003, "Realm"), so Model Runner v1.2.11 and later signs in to a Quader on a private network, also
  anonymously; earlier versions do not and pull nothing from it, and no setting of Quader changes that, because the realm must be on the
  address the client resolves. Every version speaks plain HTTP to a registry named `localhost` or `*.local`, with no switch to HTTPS [V,
  `Scheme` of `pkg/distribution/oci/reference/reference.go`]: a Quader served over HTTPS under such a name is named by another of its names,
  the base URL's host or an additional base URL ([endpoints.md](../endpoints.md) R-EP-003), and the realm follows that name.
- **Model Runner's mirror**: `MODEL_RUNNER_REGISTRY_MIRRORS` sends Docker Hub's names to a mirror whose `/v2/` is the URL's path plus
  `/v2` [V]; only a bound host of a Docker Hub remote ([R-OCI-029](#r-oci-029--bound-hosts-the-docker-engine-mirror)) serves `/v2/` at its
  root, so the guide names that, and Set up client of a remote repository with a bound host adds the snippet
  `export MODEL_RUNNER_REGISTRY_MIRRORS=https://<bound host>` beside the sign-in.
- **The guide** (R-UI-049) gains a part "Models": the packagings, the four clients, Model Runner's minimum version and mirror, and that a
  model is no image to the vulnerability scanning.
- Not a client of this format: RamaLama v0.26.0 reads a ModelPack artifact only from a public repository, because its reader of artifacts
  asks the realm for a token without a credential [V, `ramalama/transports/oci/oci_artifact.py`] and a private repository answers `401`; its
  `car` and `raw` images go through Podman, which is one.

Acceptance criteria: unit (`internal/formats/oci`, milliseconds, `TestR_OCI_050_TheModelClientsSnippets`) the snippets of the four
clients on a host and a bound host, the Bastion's case; unit (`TestR_OCI_050_TheRealmIsOnTheAuthorityTheRequestArrivedOn`) the
challenge's realm authority equals the request's for an endpoint and a bound host; kit check 8 with the guide's part; web unit
(`clients.spec.ts`) the clients of each packaging.

### R-OCI-051 · Large layers
Priority: **P2** · Covers: quader-only

Built (packages OM-P1, OM-P2 and OM-6 of the OCI model artifacts): the session's bound of [storage.md](../storage.md) R-STOR-117, the
staged fill of R-STOR-118, and `DefaultMaxArtifactBytes` of [format.go](../../../internal/formats/oci/format.go) for a new remote.

| Way in | What it is on the wire [V] | Bounded by |
|---|---|---|
| A push by Model Runner, `modctl`, `oras` | `POST`, then the whole layer in one `PUT` (containerd's pusher; oras-go's monolithic push), Model Runner 5 layers at once | an upload session: `storage.uploads.max_size`, 150 GiB, and the repository's limit ([storage.md](../storage.md) R-STOR-117) |
| A push by `kit` | `POST`, then `PATCH` chunks of 100 MiB with `Content-Range: <start>-<end>` for a layer of 100 MiB or more (not toward ghcr.io and two cloud providers' registries), each answer's `Range` read as exactly `0-<end>`, `OCI-Chunk-Min-Length` ignored, a 416 not handled, a 401 answered by one new token | the same session; the session's answers (R-OCI-011, Q-OCI-111) are what `kit` reads |
| A single-request upload (`POST …?digest=`) | none of the four uses it | `storage.upload.max_size` and the spool, unchanged |
| A remote's fill (Docker Hub's `ai/`) | the engine's fetch of the blob | the remote's `limits.maxArtifactBytes`: a new OCI remote holds 150 GiB ([Q-OCI-305](#q-oci-305--a-models-layer-is-bounded-at-150-gib-on-the-way-in-and-through-a-remote)); a fill above one part is staged in the object store, not in the spool ([storage.md](../storage.md) R-STOR-118) |
| A pull's resume (Model Runner) | `Range: bytes=<offset>-`, a 206 required with a `Content-Range` from that offset, a redirect followed with the header kept | a stored blob answers 206 (R-OCI-010, R-STOR-012); a blob a remote has not stored is read while it arrives (R-REPO-026), or, above one part and passed by the fetch, waits for the whole fill ([repositories-and-proxy.md](../repositories-and-proxy.md#h-2928--a-range-of-an-artifact-that-is-not-stored-waits-for-the-whole-artifact) H-2928) |

The distribution specification's `POST` declares no length of the blob, so an OCI session starts without one; each chunk's and the
closing `PUT`'s `Content-Length` is checked against the bound before its body ([storage.md](../storage.md) R-STOR-117).

A push of 150 GiB at 50 MB/s takes about 54 minutes [I], longer than a registry token's 300 s: a request is decided when it starts, and
`kit` asks for a new token when a chunk answers 401. The commit deadline (`storage.upload.commit_deadline`) runs from the object write,
which for a session is the server-side copy of its finalize (R-STOR-011), not from the upload's start.

Acceptance criteria: those of R-STOR-117 and R-STOR-118; integration (area `oci`, `TestR_OCI_051_KitsChunkedPushIsAnswered`, about
5 s on one replica, three chunks of 1 KiB with `kit`'s headers): every answer's `Range` is `0-<end>`, a chunk after a token's expiry answers
401 and the same chunk with a new token is accepted, and the closing `PUT` stores the blob. The registry token expires with its Quader
token, set two seconds ahead, since `oci.token_lifetime` is at least 60 s; the wait for it is most of the run. Unit (`internal/formats/oci`,
`TestR_OCI_051_ANewRemoteHoldsALayerOf150GiB`) the default limit of a new remote.

### R-OCI-052 · The model clients' tests
Priority: **P2** · Covers: quader-only

Status: **Built** (OM-5): `dmr` of the pinned release built from source by [ociclients/build.sh](../../../test/e2e/ociclients/build.sh)
into the image of [Dockerfile.dmr](../../../test/e2e/ociclients/Dockerfile.dmr) (`E2E_OCICLIENTS_DMR_VERSION` and its module sum in
[tools/versions.env](../../../tools/versions.env), checked by [check-pins.mjs](../../../test/e2e/ociclients/check-pins.mjs)), copied to
the node beside `cosign`; e2e `TestOCI_R_OCI_052_ModelRunnerPushesAndPullsAModel` of
[oci_clients_test.go](../../../test/e2e/oci_clients_test.go) and the closing run's `TestOCIClosingModels` of
[oci_closing_test.go](../../../test/e2e/oci_closing_test.go).

As few clients as show a difference on the wire, each at the cheapest tier that shows it
([Q-OCI-304](#q-oci-304--model-runner-is-the-one-model-client-of-the-e2e-set-the-others-are-proven-by-their-fixtures)):

| Client | What it does differently on the wire | Already answered [V] | Tier |
|---|---|---|---|
| Model Runner v1.2.11 (`dmr`) | containerd's resolver and pusher; a token asked ahead for `pull,push` with Basic; the realm guard; 5 layers at once; `Range` resume | the realm on the request's authority (R-OCI-003); sessions (R-OCI-011); 206 (R-OCI-010) | e2e set `oci`: one pod, `dmr serve` and the rendered snippets of `docker-model` with `dmr` for `docker model` (the same command tree [V]); a Docker model and a ModelPack (`--format cncf`) of a 112-byte GGUF pushed, pulled and listed through a private repository, the installation named `oci-models.quader.localhost` (R-OCI-050) |
| `kit` v1.17.0 | 100 MiB `PATCH` chunks only above 100 MiB; otherwise oras-go's | the strict `Content-Range` and the `Range` of each answer (Q-OCI-111) | fixture (unit) and the chunk sequence replayed in process (integration, R-OCI-051) |
| `modctl` v0.2.3 and `main` | none: oras-go's `HEAD`, monolithic push, manifest by digest then by tag | the conformance suite's push and pull (R-OCI-035) | fixtures of both spellings (unit) |
| `oras` v1.4.0 | none beyond OCI 1.1: the empty config, `artifactType`, referrers with `OCI-Subject` | the conformance suite | fixtures of a file and a folder (unit) |
| Docker Hub `ai/` | — | the Docker Hub preset (R-OCI-021) | the closing run: the manifests and configs of `ai/smollm2:latest` and `:360m` through a Docker Hub remote whose download on a probe is off, no weights (`TestOCIClosingModels`) |
| RamaLama, KServe | Podman's and the kubelet's pulls of images | the format's Podman and Kubernetes cases | none of their own |

Acceptance criteria: the e2e case `TestOCI_R_OCI_052_ModelRunnerPushesAndPullsAModel` passes in the set `oci`; the closing run's case
passes once on its dispatch.

## F4's rest and F5

Status: specified on 2026-12-12; built: R-OCI-053's index form and R-OCI-056 (OC-1), R-OCI-055 (OC-2), R-OCI-053 and R-OCI-054 (OC-3),
R-OCI-057 to R-OCI-060 (OC-P1 and OC-4 to OC-9, each with its status line). What FULL.md's F4 and F5
still name, read on 2026-12-12 from each client's sources [V-live] and against the code [V]:

| Client or topic | What it does on the wire | What Quader does today | Requirement |
|---|---|---|---|
| BuildKit's registry cache, `image-manifest=true` (BuildKit's default since v0.21, with `oci-mediatypes=true`) | An image manifest: config `application/vnd.buildkit.cacheconfig.v0`, the build's layers, under a tag such as `buildcache` | Stored; kind `build-cache`, no image, never the latest (OC-3) | R-OCI-053 |
| The same, `image-manifest=false` or `oci-mediatypes=false` | An index (or Docker list) whose entries are the layer blobs and the cache config | Stored, its entries held as blobs (`References` of [manifest.go](../../../internal/formats/oci/manifest/manifest.go)); kind `build-cache` (OC-3) | R-OCI-053 |
| ORAS v1.4.0 | The empty config, `artifactType`, `subject` | Answered, proven by fixtures (R-OCI-013, R-OCI-050) | none |
| Cosign v3, referrers (its default) | Sigstore bundles as referrers | Read (signatures.md R-SIG-023 to R-SIG-027); e2e `cosign sign` and `verify-attestation` | none |
| Cosign, the tag scheme (`--registry-referrers-mode=legacy`, older releases) | A second signature appends a layer to `sha256-<hex>.sig` and moves the tag (R-OCI-055) | A move that keeps every layer needs `deploy` only (built) | R-OCI-055 |
| `wkg` (the CNCF Wasm layout) | Config `application/vnd.wasm.config.v0+json`, layer `application/wasm` | Stored; kind `wasm` with its facts, `wkg` and `oras` (OC-3) | R-OCI-054 |
| `wasm-to-oci` (unchanged since 2023-02-07) | Config `application/vnd.wasm.config.v1+json`, layer `application/vnd.wasm.content.layer.v1+wasm` | Stored; kind `wasm`, no facts (OC-3) | R-OCI-054 |
| Docker, foreign layers | `application/vnd.docker.image.rootfs.foreign.diff.tar.gzip`, or without `.gzip`, with `urls` | Refused, by its media type alone (`Descriptor.Foreign`); its `urls` never fetched | R-OCI-056 |
| Endpoints with exposure rules | — | Served: tags by globs and a range over the tag order, digests by what an exposed tag reaches (Q-OCI-319) | R-OCI-057 |
| A tag pushed again | — | The earlier manifest stays pullable by digest for the untagged retention; the tag's version page lists it with its digest in the details, the guide names `oras tag` and `docker buildx imagetools create` | R-OCI-058 |
| Promotion | — | The copy of a version with its closure, renaming included; the guide's part "Promote an image" names it and the client-side copies through a mount | R-OCI-059, [storage.md](../storage.md) R-STOR-119 |
| Helm v4.3.3 (`helm push`, `pull`/`install oci://`, `registry login`) | See R-OCI-060 | Stored and shown as a chart (R-OCI-042) with its images and its verified provenance; login, push and `install --verify` through a virtual repository in the set `oci` | R-OCI-060 |
| Tag resolution by push time; labels as properties | — | Member order (Q-OCI-18); labels on the version page (R-OCI-040) | not offered: Q-OCI-316, Q-OCI-317 |

### R-OCI-053 · BuildKit's registry cache
Priority: **P1** · Covers: PKG-OCI-014, PKG-OCI-015

Status: **Built** for the index form (OC-1): `IsManifestType` and `References` of [manifest.go](../../../internal/formats/oci/manifest/manifest.go),
`indexBlobs` and `selectChildren` of [mirror_plan.go](../../../internal/formats/oci/mirror_plan.go), which the probe
([probe.go](../../../internal/formats/oci/probe.go)) shares; an index's own content size is its blob entries' (`ContentSize`), its children's
added in the store. **Built** for the kind and its commands (OC-3): `BuildCache` and `RowArtifactType` of
[manifest/config.go](../../../internal/formats/oci/manifest/config.go), which the row records as the index form's artifact type; `IsImage` of
[signatures_gate.go](../../../internal/formats/oci/signatures_gate.go) with `ReadCacheConfig` of
[manifest/cacheconfig.go](../../../internal/formats/oci/manifest/cacheconfig.go) (SRF-EXEMPTCONFIG-1); `artifactKind` of [view_facts.go](../../../internal/formats/oci/view_facts.go);
[view_latest.go](../../../internal/formats/oci/view_latest.go) over the data port's `NamedLatest` (`OCINamedLatest` of
[oci_manifests.sql](../../../internal/meta/postgres/queries/oci_manifests.sql)); `cacheTemplates` of [setup.go](../../../internal/formats/oci/setup.go)
and the guide's part "Build caches" ([guide/build-caches.md](../../../internal/formats/oci/guide/build-caches.md)); `clientsOfKind` and
`installFormLabel` of [clients.ts](../../../web/src/app/features/setup/clients.ts); the list's mark ([kind-mark.ts](../../../web/src/app/views/packages/kind-mark.ts)).

- **An index entry that is no manifest** (its media type none of the OCI manifest and index, the Docker manifest and list) is a blob
  ([Q-OCI-310](#q-oci-310--an-index-entry-that-is-no-manifest-is-a-blob-the-index-needs)): it must be stored at `<name>/_blobs/<digest>` at its
  declared size (`MANIFEST_BLOB_UNKNOWN` otherwise), has no platform, and is held by the index as a config or a layer is: the reference rows,
  the untagged sweep, a remote's fill, the mirror plan and the probe read it as a blob.
- **A build cache** is an image manifest whose config, or an index one of whose blob entries, has the media type
  `application/vnd.buildkit.cacheconfig.v0` ([Q-OCI-311](#q-oci-311--a-build-cache-is-a-kind-of-its-own-no-image-and-never-the-latest)). Its kind
  (R-OCI-041) is `build-cache`, the word "Build cache". It is no image (`IsImage` false): not scanned (R-VULN-033), so no finding blocks a
  `--cache-from`. For the image form the config's **bytes** say so, not its type
  ([Q-OCI-5740](#q-oci-5740--a-config-takes-a-manifest-out-of-the-image-scan-by-its-bytes-not-by-its-type)): one JSON object of at most 4 MiB
  that names no root filesystem (no member `rootfs`). Any other config of that type exempts nothing, and the layers decide as under a config
  Quader does not know; one above 4 MiB is not opened, and its scan ends `manifest_invalid`. Its tag is never the image's latest while another tag is (the format's `ViewLatestNamer`, R-API-029).
- **A cache read through a remote waits for its config**, since the manifest is stored first. Until the config is stored it is an image
  (`oci_manifests.cache_config_unread`): not scanned yet, so refused under `onMissingData: block`. The job `oci-describe` then reads the
  config once. The refused read starts the download, as every image's does (R-OCI-022), so a later build reads the cache.
- **Its commands** are Buildx's, two forms of the Docker CLI's install for the kind `build-cache` (the select **Form**: "Read the cache", "Read
  and write the cache"): `docker buildx build --cache-from type=registry,ref=<image prefix>/<name>:<tag> .`, and the same with
  `--cache-to type=registry,ref=<image prefix>/<name>:<tag>,mode=max`; no `docker pull`. The version page offers the Docker CLI alone; the list
  marks a cache **Build cache**. The guide gains a part "Build caches". Nothing of the cache config is kept or shown: it is BuildKit's record of a
  build graph, not a person's.

Acceptance criteria:

- Unit (`internal/formats/oci/manifest` and `internal/formats/oci`, milliseconds, fixtures of both forms written once from BuildKit's sources and one recorded from Buildx, `manifest/testdata/buildcache`):
  `References` lists a cache index's entries as blobs without a platform; `checkReferences` refuses one unstored blob entry with
  `MANIFEST_BLOB_UNKNOWN`; both forms are kind `build-cache` and no image (`TestR_OCI_053_ABuildCacheIsNoImage`,
  `TestR_OCI_053_BothFormsOfABuildCacheAreKindBuildCache`); `ViewLatest` passes over a cache tag (`TestR_OCI_053_ABuildCacheIsNeverTheLatest`);
  Buildx's two forms (`TestR_OCI_053_BuildxReadsAndWritesTheCache`); the config's bytes and the bound (`TestR_OCI_053_ACacheConfigIsKnownByItsBytes`,
  `TestR_OCI_053_ACacheConfigAboveTheBoundIsNotOpened`).
- Integration (area `vulnimage`, about 5 s, `TestR_OCI_053_ACacheOfARemoteIsHeldUntilItsConfigIsRead`): a remote's cache is refused under
  `onMissingData: block` until its config is stored, then passes and loses its scan row; asked by its tag alone, it passes without another
  request for the config; a config that names a root filesystem stays an image. A
  copy of a manifest that waits queues the job in the target (area `files`, in `TestR_OCI_059_ASignedIndexIsPromotedWithItsSignatures`).
- Integration (area `oci`, about 2 s, payloads of a few hundred bytes): both forms are pushed and pulled back by tag; a cache index's
  blobs are held by its reference rows, which the untagged sweep reads, so a `DELETE` of one is refused while the index exists. A remote's
  fill reads them as blobs through the mirror plan and the probe, shown at the unit tier against a fake upstream
  (`TestR_OCI_053_TheMirrorAndTheProbeReadACacheIndexsEntriesAsBlobs`). An image's `main` and its newer cache `buildcache`: the package
  list names `main` through the statement `OCINamedLatest` (`TestR_OCI_053_ABuildCacheIsNeverTheLatestOfItsImage`, about 1 s).
- Web unit (`clients.spec.ts`, `version-command.spec.ts`, `wasm-facts.spec.ts`): the kind offers Buildx's two commands and is marked in a list.
  Render `package-version-oci-build-cache`.

### R-OCI-054 · WebAssembly components and modules
Priority: **P2** · Covers: PKG-OCI-016

Status: **Built** (OC-3): [manifest/wasm.go](../../../internal/formats/oci/manifest/wasm.go) (`IsWasm`, the reader of the v0 config) and its
`ReadConfig` branch, `artifactKind` of [view_facts.go](../../../internal/formats/oci/view_facts.go), `wkgTemplates` of
[setup.go](../../../internal/formats/oci/setup.go) and the guide's part "WebAssembly" ([guide/wasm.md](../../../internal/formats/oci/guide/wasm.md)
and its three sections); the page's block of [wasm-facts.ts](../../../web/src/app/views/packages/wasm-facts.ts), `clientsOfKind` of
[clients.ts](../../../web/src/app/features/setup/clients.ts).

The CNCF layout ([wasm-oci-artifact](https://github.com/cncf/tag-runtime/blob/main/wgs/wasm/deliverables/wasm-oci-artifact/index.md)) is
what current tools write and read (`wkg`, cargo-component; containerd, Spin, wasmCloud) [V-live 2026-12-12]
([Q-OCI-312](#q-oci-312--webassembly-follows-the-cncf-layout-with-wkg-as-its-client)):

| Written by | Config | Layer |
|---|---|---|
| `wkg oci push` (wkg v0.16.3), cargo-component | `application/vnd.wasm.config.v0+json`: `created`, `author`, `architecture` `wasm`, `os` `wasip1` or `wasip2`, `layerDigests`, `component` (`exports`, `imports`, `target`); wkg v0.16.3 writes `os` `wasip2` and an empty `component` for a core module too, `author` and `target` `null` unless given [V, the recording below] | `application/wasm`, titled by the file's name |
| `wasm-to-oci push` (oras-go v0.4.0) | `application/vnd.wasm.config.v1+json`, oras-go's empty document [I] | `application/vnd.wasm.content.layer.v1+wasm` |

- **What it is.** An image manifest with either config: kind `wasm`, the word "WebAssembly" in a list's mark, and on the version page
  "WebAssembly component" when the config names a target world, an export or an import, else "WebAssembly module"
  ([Q-OCI-327](#q-oci-327--a-component-is-told-by-its-world-and-interfaces-not-by-os)). It is no image (`IsImage`: neither config nor layer is a
  runtime's [V]).
- **Its facts**, of the v0 config, as configuration content (Q-OCI-273) by R-OCI-040's reader and bounds (a string 1 KiB, at most 256 exports
  and 256 imports, what is left out counted): the created time, the author, `os` and `architecture`, the target world, the exports and the
  imports as lists, in the tab Details. The layer's file is named by its title annotation (R-OCI-049), which `wkg` always writes; a layer
  without one is named as an image's.
- **Its client** is `wkg`: `install` `wkg oci pull <image prefix>/<name>:<tag> -o component.wasm`, `publish` `wkg oci push
  <image prefix>/<name>:<tag> component.wasm`, `configure` the two variables `wkg` reads, `WKG_OCI_USERNAME` and `WKG_OCI_PASSWORD`, the
  token by reference ([Q-OCI-326](#q-oci-326--wkg-signs-in-through-its-two-variables)); without them `wkg` reads Docker's configuration and
  credential store [V, `wkg oci push --help` of v0.16.3]. The version page offers `wkg` and `oras`. `wasm-to-oci` is no registered client: its
  artifacts are known, the tool is not offered.
- **Its tests** ([Q-OCI-313](#q-oci-313--wkgs-requests-are-recorded-once-and-no-client-of-it-runs-in-the-e2e-set)): `wkg`'s requests for a
  push and a pull of a module of a few hundred bytes are recorded once against a local stack and written down; a difference from what the
  integration area already shows becomes one replayed case there; no client runs in the e2e set (H-3342).

The recording [V, 2026-12-12; `wkg` v0.16.3 `aarch64-apple-darwin`, its SHA-256 checked against the release's published digest; against a local
stack of this tree; a component of 1,935 bytes and a core module of 529 bytes built with `wasm-tools` 1.264.0]:

```mermaid
sequenceDiagram
    participant W as wkg
    participant Q as Quader
    W->>Q: GET /v2/ (401, Bearer challenge)
    W->>Q: GET realm, Basic WKG_OCI_USERNAME:WKG_OCI_PASSWORD (200)
    loop the layer, then the config
        W->>Q: POST …/blobs/uploads/ (202)
        W->>Q: PATCH the whole blob, Content-Range 0-(n-1) (202)
        W->>Q: PUT …?digest= (201)
    end
    W->>Q: PUT …/manifests/<tag> (201)
    Note over W,Q: pull: GET /v2/, the realm, the manifest by tag, the config blob, the layer blob
```

| Act | Requests | Time (wkg's own) | Quader |
|---|---|---|---|
| `wkg oci push` of the component, of the module | 8 each; no `HEAD` of a blob, no mount, one `PATCH` per blob | 0.39 s, 0.43 s | 201 for each; kind `wasm`, the facts read, the layer named by its title |
| `wkg oci pull` of each | 5 each; the config blob is read | 0.07 s, 0.08 s | 200 for each; the files' SHA-256 equal the pushed ones |

Nothing differed from what the area `oci` already shows (the upload in one `PATCH` with a bare `Content-Range` is kit's case and
`TestProtocol`'s), so no case was added. The instance's realm names its base URL, which no server answered during the recording: a logging
proxy on the loopback served `wkg` over plain HTTP (`WKG_OCI_INSECURE`) and pointed the realm and the upload `Location` at itself; the
requests are otherwise `wkg`'s own. The two configs and manifests are the fixtures of `internal/formats/oci/testdata/wasm`.

Acceptance criteria: unit (`internal/formats/oci` and its `manifest`, milliseconds): the recorded manifests and wasm-to-oci's give kind
`wasm` and no image (`TestR_OCI_054_BothWasmLayoutsAreKindWasm`); the recorded configs give the facts, a core module no component, and a
config above the bounds is cut and marked (`TestR_OCI_054_ReadsAWasmConfig`); `wkg`'s snippets on a host, a bound host and a Bastion
(`TestR_OCI_054_TheWkgSnippets`). Web unit (`clients.spec.ts`, `wasm-facts.spec.ts`): the kind offers `wkg` and `oras`, the facts and the word.
Renders `package-version-oci-wasm` (the head's commands), `package-version-oci-wasm-facts` (Details) and `setup-oci-wkg`.

### R-OCI-055 · An attachment tag that only grows moves with deploy
Priority: **P1** · Covers: quader-only

Status: **Built** (OC-2): `moveDecision` of [handlers_manifest.go](../../../internal/formats/oci/handlers_manifest.go),
`Extends` of [manifest/extends.go](../../../internal/formats/oci/manifest/extends.go), `MayReplace` of the commit
([host.go](../../../internal/formats/host.go), [items/commit.go](../../../internal/items/commit.go)).

- A push that moves an attachment tag (`sha256-<hex>`, `sha256-<hex>.sig`, `.att`, `.sbom`; [signatures.md](../signatures.md) R-SIG-024) to a
  manifest that **extends** the one it named needs `deploy` only
  ([Q-OCI-314](#q-oci-314--an-attachment-tag-that-keeps-everything-it-held-moves-with-deploy)). Any other move needs `overwrite`, as for every
  tag (R-OCI-006). The audit event is `artifact.deployed` with `overwritten` set and the decision `deploy`.
- **Extends:** the same media type, `artifactType` and `subject`, and the old layers (an image manifest) or entries (an index) are the new
  one's first ones, in order, each descriptor equal in every field, its annotations included (a cosign signature is the annotation of its
  layer). The config and the manifest's own annotations may change.
- **Decided for what was read** ([Q-OCI-328](#q-oci-328--a-growing-moves-commit-replaces-only-the-content-it-was-decided-for)): the commit may
  replace only the content the tag held when it was decided (`MayReplace`); a concurrent move makes it refuse, and the tag is read and decided
  again.
- Why: Cosign's tag scheme adds a signature by appending to the document the tag names [V-live 2026-12-12, cosign v3.1.6 (`252f10a`)
  `pkg/oci/mutate/mutate.go` `dedupeAndReplace`, which calls `AppendSignatures` of `pkg/oci/mutate/signatures.go` (go-containerregistry's
  `mutate.Append` over the stored manifest, its layers kept) unless the signature is there already or a replace was asked (`cosign attest
  --replace`, which rewrites and needs `overwrite`); `WriteSignatures` of `pkg/oci/remote/write.go` puts the whole manifest under the tag].
  The referrers tag's index grows the same way. Refusing the second signer `deploy` would make every signer an overwriter.

```mermaid
flowchart LR
  P["PUT …/manifests/sha256-‹hex›.sig"] --> M{"tag moves?"}
  M -- no --> D["deploy"]
  M -- yes --> A{"attachment tag and<br/>Extends(old, new)?"}
  A -- yes --> DR["deploy; commit replaces only the old content"]
  A -- no --> O["deploy and overwrite"]
```

Acceptance criteria:

- Unit (`internal/formats/oci` and its `manifest` package, milliseconds, manifests built by the test):
  `TestR_OCI_055_AnAttachmentTagThatOnlyGrowsMovesWithDeploy`: a `.sig` tag moved to a manifest with one more layer is decided `deploy`; a
  layer fewer, a signature replaced under the same digest, the layers reordered, or an index in its place need `overwrite`; the referrers tag's
  index the same; a tag of no attachment form still needs `overwrite`. `TestR_OCI_055_AGrowingMoveIsDecidedAgainWhenTheTagMovedMeanwhile`: a
  push decided against the content it read is refused when another push moved the tag meanwhile. `TestR_OCI_055_ExtendsKeepsEveryLayerOrEntryInOrder`.
- Integration (area `oci`, `TestProtocol/R-OCI-055_…`, about a second, bytes): a person with `deploy` and without `overwrite` pushes a second
  signature to an existing `.sig` tag (201) and cannot drop the first (403 `DENIED`). The item store's `MayReplace` against PostgreSQL is a
  step of `TestR_ARCH_009_ItemStoreRunsTheStorageHooksInItsTransaction` (area `files`).

### R-OCI-056 · An image with a foreign layer is not served
Priority: **P2** · Covers: PKG-DOCKER-036

Status: **Built** (OC-1; refusal since LO-120, 2026-12-15): `Descriptor.Foreign` and `ForeignLayerError` of
[manifest.go](../../../internal/formats/oci/manifest/manifest.go), read by `Parse`; the stored side in
[foreign.go](../../../internal/formats/oci/foreign.go) (`ServeFacts` of the data port). No code path of the format requests a
descriptor's `urls`.

By the owner's rule (2026-12-15): no client is sent to an address outside Quader; a download is answered from what Quader holds.
A client fetches a foreign layer from the `urls` of its descriptor, never from the registry, so the registry holds no such image
([Q-OCI-344](#q-oci-344--an-image-with-a-foreign-layer-is-refused-and-foreign-is-the-media-type)).

- **Foreign** is a layer of the media type `application/vnd.docker.image.rootfs.foreign.diff.tar` (also `.gzip`) or
  `application/vnd.oci.image.layer.nondistributable.v1.tar` (also `+gzip`, `+zstd`). `urls` alone make nothing foreign: a layer, a
  config or an index entry with `urls` and another media type is stored as every other ([Q-OCI-315](#q-oci-315--foreign-by-media-type-only-and-no-url-is-ever-fetched)).
  The image specification says so [V-live, image-spec v1.1.1 `layer.md`: "the presence of the `urls` field SHOULD NOT be used to
  determine whether or not a layer is non-distributable"].
- **Refused where a manifest enters.** A config, layer or index entry of a foreign media type makes the manifest `MANIFEST_INVALID`,
  the answer naming the layer and saying that its bytes are outside the registry:

  | Path | Answer | Stored |
  |---|---|---|
  | Push, local or through a virtual repository | 400 `MANIFEST_INVALID` | nothing |
  | A remote's fill, by tag or by digest | 502, `MANIFEST_INVALID` in the detail | nothing |
  | A mirror's plan, a probe | the tag skipped with the refusal as its reason; a refused child of an index left out | nothing of it |
  | The link step of a push through a virtual repository | 400 `MANIFEST_INVALID` | nothing |

- **An index** names no layers: it is not refused for a child that has a foreign layer. That child is refused when it is pushed,
  fetched or planned, so a client pulling another platform is served and one pulling that platform gets the refusal
  ([Q-OCI-345](#q-oci-345--an-index-keeps-its-platforms-only-the-one-with-a-foreign-layer-is-refused)). A local index cannot name it,
  because every child must be stored first.
- **Stored before** (pre-alpha, no migration): a manifest whose row records a layer of a foreign media type is refused wherever it
  would leave the repository: a pull by tag or digest of a local repository answers as the push (400), one of a remote's cache as the
  fill (502), a virtual repository's member answers the same; a copy of its tag is refused on the manifest with
  `oci_manifest_invalid` (R-STOR-119); its restore from the trash can is refused the same way
  ([Q-OCI-346](#q-oci-346--what-is-stored-already-is-refused-by-the-layers-its-row-records)).
- **No URL is ever fetched** by Quader: not on a push, not in a remote's fill, a mirror's plan or a probe.
- The version page shows no foreign layer: none is served.

Acceptance criteria: unit (`internal/formats/oci/manifest`, milliseconds, documents of a few hundred bytes):
`TestR_OCI_056_AManifestWithAForeignLayerIsRefused`, each of the five types as a layer, a config and an index entry refused, naming the
descriptor; a distributable layer, a config and an index entry with `urls` are references the repository must hold. Unit
(`internal/formats/oci`, milliseconds, the twin): `TestR_OCI_056_AnImageStoredWithAForeignLayerIsNotServedCopiedOrRestored`,
`TestR_OCI_056_ARemoteServesNoStoredImageWithAForeignLayer`, `TestR_OCI_056_AMirrorPlanAndAProbeLeaveAForeignImageOutAndFetchNoURL`.
Integration (area `oci`, `TestProtocol/R-OCI-056_…`, about 1 s, bytes): a manifest whose distributable layer carries `urls` and was not
uploaded answers `400 MANIFEST_BLOB_UNKNOWN`; a Docker foreign and an OCI non-distributable layer answer `400 MANIFEST_INVALID` naming
the layer and nothing is stored; a stored image whose row records a foreign layer answers the same by tag and by digest; the listener a
descriptor's URL names records no request. Integration (area `ociremote`, about 1 s, one manifest):
`TestR_OCI_056_AnUpstreamImageWithAForeignLayerIsRefusedAndItsURLNeverAsked`, 502 by tag and by digest, nothing stored, the URL never
asked.

### R-OCI-057 · The exposure rules of the format
Priority: **P1** · Covers: quader-only

Status: **Built** (OC-6, 2026-12-13): [exposure.go](../../../internal/formats/oci/exposure.go), the graph read
[exposed.go](../../../internal/formatdata/oci/exposed.go). Closes H-642 and supersedes Q-OCI-23's statement about exposure rules
([Q-OCI-319](#q-oci-319--exposure-the-tags-are-the-versions-a-digest-is-exposed-by-what-reaches-it)).

| Dimension ([endpoints.md](../endpoints.md) R-EP-012) | For OCI |
|---|---|
| `packages` | image names |
| `paths` | the image name is the package's path; a pattern inside a name (`app/_manifests/*`) is refused 422 `invalid_pattern` |
| `versions` | globs over tags; `range`: comparators `>`, `>=`, `<`, `<=`, `=` with versions of the tag order, joined by single spaces (`>=1.25 <1.27`), at most 256 bytes; a tag that is no version (`latest`) lies in no range and is no pre-release, so only globs match it ([Q-OCI-331](#q-oci-331--a-tag-that-is-no-version-is-matched-by-globs-alone)) |
| `prereleases` | the tag order's pre-release (Q-OCI-270) |
| `distTags` | not offered: a tag is a version |

- **A tag** that is a version is decided by the decision point. An attachment tag (`sha256-<hex>`, `.sig`, `.att`, `.sbom`) names no
  version (`Classify`) and follows its subject, as a digest does.
- **A digest** (a manifest by digest, a blob, a referrer) is exposed when an exposed tag reaches it in the repository that serves it: the
  tag's manifest, an index's children, their configs and layers, the referrers of a reached manifest, the attachment tags of a reached digest.
  The set is computed from the name's manifest, reference and tag rows once per name, package revision and exposure fingerprint, and kept as
  a rendition (`endpointView.reach`); each of the three reads stops at 100,000 rows (H-3341). A target a stored manifest names counts whether it is
  stored or not, so a remote fetches a reached layer. A remote's referrer counts once it is stored: until a client's pull or the background
  signature fetch (R-SIG-026) stores it, a pull of it by digest answers as for what does not exist and the referrers list leaves it out,
  which exposes less and never more. A referrer Quader wrote into a member is reached through a virtual repository only where a rule of the
  endpoint is on the member (R-SIG-054, [Q-EP-53990](../endpoints.md#q-ep-53990--quaders-receipt-of-a-members-file-is-served-through-a-virtual-repository-where-a-rule-is-on-the-member)).
  The commit of Quader's referrer raises the name's revision, so what an endpoint exposes of the name is computed again.
- **Filtered**: the tags list, the referrers list (a subject that is not exposed lists none), the catalog (names a rule admits,
  [Q-OCI-332](#q-oci-332--the-catalog-names-the-names-a-rule-admits)) and the package screens (their read scope decides each tag as a
  version). A virtual repository filters each member's part with its own rules.
- **The stored files** (`/files/` and the items operations of [endpoints.md](../endpoints.md) R-EP-014) follow the same set: a manifest, a
  layer or an attachment tag no exposed tag reaches answers the `404` of a missing file, and no listing or search names it; a remote's
  stored tags list is not exposed as a file (`Unexposed`,
  [Q-EP-119](../endpoints.md#q-ep-119--a-file-stored-under-a-digest-is-exposed-as-the-format-exposes-the-digest)).
- **Answers.** What is not exposed answers 404 as what does not exist: `MANIFEST_UNKNOWN`, `BLOB_UNKNOWN` (R-EP-013). A tag the rules
  refuse in a name they expose answers `MANIFEST_UNKNOWN` to a caller who reads the name's manifests (`unexposedTag`); every other refusal
  stays the decision point's, so a repository the caller cannot read answers as on every endpoint. A write answers 403 `DENIED`
  (`endpoint_read_only`).

```mermaid
flowchart LR
  T1["tag 1.0<br/>in the range"] --> IX["index"]
  IX --> P1["platform manifests"] --> B1["configs, layers"]
  RF["referrer"] -- subject --> IX
  SG["sha256-…sig"] -- subject --> IX
  T2["tag 2.0<br/>outside"] --> M2["manifest, layers:<br/>404 on this endpoint"]
```

Acceptance criteria: unit (`internal/formats/oci`, milliseconds): the range grammar, `InRange` and `Prerelease` over a table of tags; the
exposed set of a fixture graph (an index of two platforms, a referrer, a `.sig` tag) and its rendition
(`TestR_OCI_057_RangeGrammar`, `TestR_OCI_057_InRangeAndPrerelease`, `TestR_OCI_057_ReachOfAFixtureGraph`); per class, a tags list on an
endpoint with rules leaves out the `.sig` tag of a version the view refuses, in a local repository, a remote's stored list and a virtual
repository over a remote member (`TestR_OCI_057_ALocalTagsListNamesOnlyWhatTheEndpointExposes`, `…ARemote…`, `…AVirtual…`); a stored path is
exposed as the protocol answers it (`TestR_OCI_057_AStoredPathIsExposedAsTheProtocolAnswersIt`). The kit's exposure check
([architecture.md](../architecture.md) R-ARCH-010 check 29) over OCI's fixture. Integration (area `oci`, under a second): an endpoint whose
rule on `oci-local` sets `versions.range` `>=1.0 <2`, with `expo/app:1.0`, `2.0`, a referrer of `1.0` and a `.sig` tag of `2.0`: the tags
list names `1.0` alone; `2.0` by tag and by digest, its `.sig` tag and its layer answer 404 `MANIFEST_UNKNOWN` and `BLOB_UNKNOWN`; `1.0`,
its layer and its referrer answer 200 and the referrer is listed, `2.0`'s referrers list is empty; `_catalog` names `expo/app`; a push answers
403 `DENIED`; the default endpoint serves `2.0` (`TestProtocol/R-OCI-057_an_endpoint_…`). A rule with the same range on the virtual
`oci-virtual` over `oci-local`: through the virtual the tags list names `1.0` alone, `1.0` and its layer answer 200, `2.0` by tag and by digest
and its layer 404; the member's own address on the endpoint answers 404 for the name, as the rule is the addressed repository's
([endpoints.md](../endpoints.md) Q-EP-11; `TestProtocol/R-OCI-057_a_virtual_…`).

### R-OCI-058 · The earlier images of a tag
Priority: **P1** · Covers: PKG-DOCKER-029

Status: **Built** (OC-7): `recordMoved` of [hooks.go](../../../internal/formats/oci/hooks.go) and `recordRemovedTag` of
[hooks_remove.go](../../../internal/formats/oci/hooks_remove.go), on the item store's `CommitEvent.ReplacedSHA256` (the replaced content, read
under the path's lock); the table of migration 00254 and [store_tag_history.go](../../../internal/formatdata/oci/store_tag_history.go);
`earlierImages` of [view.go](../../../internal/formats/oci/view.go); the block of
[earlier-images.ts](../../../web/src/app/views/packages/earlier-images.ts); the guide's part "Set a tag back"
([guide/set-back.md](../../../internal/formats/oci/guide/set-back.md)). No count of kept revisions
([Q-OCI-318](#q-oci-318--no-count-of-kept-revisions-a-tags-earlier-images-are-shown-while-they-are-held), [storage.md](../storage.md) Q-STOR-643).

```mermaid
flowchart LR
  P["PUT …/manifests/‹tag›<br/>or DELETE of the tag"] --> H["storage hook, in the commit's transaction"]
  H -- "the tag named another digest" --> R["oci_tag_history<br/>(name, tag, digest, time, principal)"]
  R -- "foreign key" --> M["oci_manifests"]
  S["untagged retention's sweep"] -- "removes the manifest" --> M
  R --> V["version page: Earlier images of this tag"]
```

- **Recorded.** A push that moves a tag of a local repository, and a removal of a tag, record the manifest it named as an earlier image of the
  tag: name, tag, digest, time, principal. A table `oci_tag_history` written by the storage hook in the commit's transaction, one row per tag
  and digest (a tag that returns to a digest renews its row), with a foreign key to `oci_manifests` that removes the row with its manifest: the
  untagged retention (R-OCI-018, Q-OCI-281) bounds what is kept. No blob reference. A remote records none. A removal records for a delete
  and a move to the trash; a tag removed with the manifest it names records nothing, since the row would go with the manifest.
- **Shown** on the tag's version page, below its content: **Earlier images of this tag**, newest first, each row named by when it was replaced
  and, to an internal caller, by whom ([Q-SIG-2240](../signatures.md#q-sig-2240--who-is-shown-who-uploaded-a-file)), with its size, its platforms and, in the column Kept, "until <date>" (or "while another tag names it"); its digest, with a copy action, and
  `docker pull <image prefix>/<name>@<digest>` stand in the row's details (R-UI-283). Ten rows, **Show all** grows the page in place
  (R-UI-215); the block comes with its page's data, so it reads again with its page (R-UI-213) and loads under the page's spinner (R-UI-217)
  with no read of its own. A tag never moved shows no block.
- **Kept until** is the later of the sweep's mark (else the replacement) and the manifest's last pull by digest (else its creation), plus the
  retention of the repository (else the installation's); "while another tag names it" when a tag of the name, or an index a tag names,
  holds the digest. A row whose manifest is in the trash is not listed.
- **API**: the version's view data gain `metadata.earlier` (at most the 100 newest: `replacedAt`, `replacedBy`, `digest`, `size`, `platforms`,
  `keptUntil`; `replacedBy`, `size` and `keptUntil` absent when unknown or not counting, `replacedBy` also for a caller who is not internal) and `metadata.earlierCount`. `platforms` are an
  index's entries, at most 100 with the number of the others in `platformsMore` (Q-OCI-86080), a single image's the `os/architecture` of its configuration; that pair is no member of the configuration Q-OCI-273 keeps
  from a caller who may not read the config blob. No act of its own: a tag is set back by a push (`oras tag`, `docker buildx imagetools create`), which the
  guide's part "Set a tag back" names.

Acceptance criteria:

- Unit (`internal/formats/oci`, the in-memory host and the twin of the data port, milliseconds):
  `TestR_OCI_058_AMovedTagRecordsTheImageItNamed`: a moved tag writes one row with its pusher, a push of the same digest none, a tag that
  returns renews its row, an attachment tag none, a removed tag one. `TestR_OCI_058_AVersionPageListsTheTagsEarlierImages`: the view data's
  fields, absent ones left out, and the list of an outside caller without the pusher. `TestR_OCI_058_TheGuideNamesHowToSetATagBack`.
- Integration (area `oci`, `TestR_OCI_058_ATagsEarlierImageStandsWithItUntilTheRetentionRemovesIt`, about 2 s, bytes): `app:1` pushed as
  first, second, first, second lists the first digest once, with its pusher, its size, its platform and a "kept until" 90 days on; the sweep
  with a clock 91 days on removes the manifest and the row with it, and the page lists none.
- Web unit (`earlier-images.spec.ts`): rows named by time and principal, the digest only in the details, ten rows then Show all.
- Renders `package-version-oci-earlier-none`, `package-version-oci-earlier` (three, one still tagged; the details) and
  `package-version-oci-earlier-many` (150 seeded rows: ten, then the 100 newest), both schemes, wide and narrow, English and German.

### R-OCI-059 · An image copied to another repository takes its whole closure along
Priority: **P1** · Covers: PKG-DOCKER-032, PKG-OCI-012

Status: **Built** (package OC-8, which is M8-4 of [m8-plan.md](../../projektplan/plans/m8-plan.md)), on the copy of a version of
[storage.md](../storage.md) R-STOR-119: `VersionClosure` and `OnItemsCopied` of [copy.go](../../../internal/formats/oci/copy.go), the rows
copied by `OCICopyManifests` and `OCICopyReferences` of [oci_manifests.sql](../../../internal/meta/postgres/queries/oci_manifests.sql), the
signature attachments by the platform ([storage.md](../storage.md) Q-STOR-764). The guide's part "Promote an image"
([guide/promote.md](../../../internal/formats/oci/guide/promote.md)) names the copy and, beside it, the copies a client makes through a mount.

```mermaid
flowchart LR
  T["app/_tags/1.0"] --> I["index"]
  I --> A["amd64 manifest"] --> AB["config, layer"]
  I --> B["arm64 manifest"] --> BB["config, layer"]
  R["referrer (subject: index)"] --> I
  S["app/_tags/sha256-….sig"] --> SM["signature manifest"]
```

- **The closure** of a tag ([Q-OCI-323](#q-oci-323--a-copied-tag-takes-its-manifests-blobs-referrers-and-attachment-tags)): its manifest; an
  index's children at every depth; the config and the layers of each; the referrers of each copied digest with their closures; the attachment
  tags of each copied digest with their manifests. Quader's own attestation of a copied digest stays behind: it says where Quader received
  the image. The target gets its own from the copy's signing work ([signatures.md](../signatures.md) R-SIG-053); a move removes the source's
  with the image ([Q-OCI-57110](#q-oci-57110--a-copy-leaves-quaders-receipt-behind-and-the-target-gets-its-own)).
  A manifest whose row records a foreign layer refuses the copy (R-OCI-056). The format names it through R-STOR-119's `VersionCopier`; the
  platform links every item, no byte moves. A closure of more than 4,096 manifests answers `422 oci_unsupported`.
- **Renaming**: the target name and tag may differ (`docker-staging/app:1.4.0-rc.2` → `docker-release/app:1.4.0`). Digests stay, so every
  signature still holds.
- **In the target** the copy is decided as a push: `deploy` on each target path, `overwrite` for a tag that names another digest, the
  shadowing check of a fresh name, the target's patterns, the claim and the
  first version's auto claim (none for a version a remote fetched that keeps its name and tag, R-REPO-023), `package.published` with `copiedFrom`, and a tag that named another image records it (R-OCI-058). The rows
  of each manifest are the source's under the target's repository and name ([Q-OCI-337](#q-oci-337--a-copied-manifests-rows-are-the-sources-under-the-target-name)).
  A target name or tag a push would refuse answers `oci_name_invalid` or `oci_tag_invalid`; an attachment tag is no version and is copied
  only with its subject ([Q-OCI-338](#q-oci-338--the-target-name-and-tag-are-checked-as-a-push-checks-them)).
- **A move** takes from the source what the tag alone holds: a manifest another tag or a kept manifest names stays with its attachment tags
  and referrers, and a layer or config a kept manifest names stays, each reported as `kept_in_source` (`KeptByMove` of
  [move.go](../../../internal/formats/oci/move.go), [storage.md](../storage.md) Q-STOR-778); Quader's receipt of a manifest that goes holds
  nothing there and is deleted with it; integration
  `TestR_STOR_119_AMoveLeavesWhatAKeptTagNamesInTheSource` of [oci_move_test.go](../../../test/integration/files/oci_move_test.go).
- **A remote source** copies only what it holds: its tag is the cached document, so the target's tag is linked to the manifest item it names;
  a closure item the cache does not hold is refused per item with `oci_not_cached`, and the rest of the unit with the first refusal's code ([Q-OCI-336](#q-oci-336--a-closure-item-the-source-cannot-give-refuses-the-version-item-by-item)).

Acceptance criteria: integration (area `files`, in process, about 1 s, where the object store's requests are counted): `app:1.0`, an index
of two platforms with a Cosign signature by referrer and by `.sig` tag, copied from `oci-local` to `oci-release` as `app:1.0`: a pull
through the target returns the same digest; both signatures are listed, with their attachments; the object store counts no request; a dry
run without `deploy` on the target lists `forbidden` per item and changes nothing; Quader's receipt of the index, its bundle and its entry
among the signatures are not in the target
(`TestR_OCI_059_ASignedIndexIsPromotedWithItsSignatures` of [oci_copy_test.go](../../../test/integration/files/oci_copy_test.go)). Out
of a remote (area `ociremote`, about 2 s): an image pulled whole is promoted under another name and tag and pulls with the remote's digest,
an index whose second platform no client pulled is refused with `oci_not_cached` naming that platform and stores nothing, and the
promotion wakes `vuln-grade` (`TestR_OCI_059_ARemoteCopiesWhatItCachedAndRefusesWhatNoClientPulled` of
[copy_test.go](../../../test/integration/ociremote/copy_test.go)). The closure, the remote's refusals and the target's rows are unit
tests of [copy_test.go](../../../internal/formats/oci/copy_test.go); check 31 of the format contract's kit copies the view fixture's
newest tag.

### R-OCI-060 · A Helm chart's images and provenance, and Helm's case
Priority: **P1** · Covers: PKG-OCI-018

Status: **Built** (OC-P1, OC-5, OC-4, OC-9, 2026-12-13): the two readers, `ImagesOf` and `ParseProvenance`, in the leaf both formats import
([chartarchive](../../../internal/formats/chartarchive/chartarchive.go), Q-ARCH-1210); Helm's case in the set `oci`
([oci_helm_test.go](../../../test/e2e/oci_helm_test.go)), which needed no change of Quader; the images (`chartImagesOf` of
[view_facts.go](../../../internal/formats/oci/view_facts.go)) and the provenance layer as a signature candidate
([chart_provenance.go](../../../internal/formats/oci/chart_provenance.go)), held to its chart layer by the OpenPGP check's locator
`provenance:sha256:<chart layer>` ([content.go](../../../internal/signatures/scheme/openpgp/content.go),
[Q-SIG-473](../signatures.md#q-sig-473--an-oci-charts-provenance-is-held-to-its-chart-layer-by-the-openpgp-checks-locator)). A cut images
annotation (above 4 KiB, R-OCI-042) lists its whole entries and counts one more as omitted; only a provenance layer's first signature packet
is named, as Helm writes one. A remote's chart is checked as a local one: the remote's fetch of its signatures (R-SIG-026) also stores its
provenance layer, which Helm without `--verify` never fetches (`fetchChartProvenance` of
[signatures_fetch.go](../../../internal/formats/oci/signatures_fetch.go)), and its commit makes the check due
([Q-OCI-335](#q-oci-335--a-provenance-layer-not-stored-yet-is-a-check-that-could-not-run)).

What Helm v4.3.3 does on the wire [V-live 2026-12-12: `pkg/pusher/ocipusher.go`, `pkg/registry/client.go`]:

| Act | On the wire | Quader today [V] |
|---|---|---|
| `helm registry login <host> --password-stdin` | An OAuth2 password grant `POST` to the realm first (`ForceAttemptOAuth2`), then the `GET` with Basic | The token service answers both (Q-OCI-52, Q-OCI-57) |
| `helm push app-0.2.0+b.1.tgz oci://<host>/web/docker` | The chart layer and, when `app-0.2.0+b.1.tgz.prov` lies beside it, a provenance layer; the tag `0.2.0_b.1` (`+` written `_`) | A push through a virtual lands in its deploy target (R-OCI-028) |
| `helm pull`/`install oci://<host>/web/docker/app` without `--version` | `GET …/tags/list`; each tag read as SemVer with `_` as `+`; the highest taken | The virtual's tags list is the members' union (R-OCI-027) |
| `--verify --keyring <file>` | The provenance layer fetched and checked | Stored, served as a blob, and verified as the publisher's signature |

- **Images.** The chart's `artifacthub.io/images` annotation (in its Chart.yaml, read with its facts, R-OCI-042) is shown as the block
  **Images** of [api-and-ui.md](../api-and-ui.md) Q-UI-2030, by the reader Helm's format uses ([helm.md](helm.md) R-HELM-022), moved into the leaf
  `internal/formats/chartarchive` ([architecture.md](../architecture.md) Q-ARCH-1210). Each leads to the version held here with its grade, as
  in a Helm repository ([Q-HELM-11660](helm.md#q-helm-11660--an-image-of-a-chart-leads-to-the-version-held-here)).
- **How a reference is read** (`ReadReference`, `ReferencedAt` of [references.go](../../../internal/formats/oci/references.go),
  [ADR-938](../../decisions.md#adr-938--a-format-reads-the-texts-other-formats-documents-name-its-artifacts-by)):
  `[host[:port]/]name[:tag][@digest]`. The first component is a host when it holds a dot or a colon or is `localhost`; without one the image is
  Docker Hub's (`docker.io`, with `index.docker.io` and `registry-1.docker.io` one registry), whose names of one component stand below
  `library/`; without a tag and a digest it is `latest`. A remote holds it when its upstream has the same host and its namespace prefix, if
  any, is the beginning of the name. A text outside the grammar (an upper-case name, a template expression) is no reference.
- **Provenance.** A chart's layer of the media type `application/vnd.cncf.helm.chart.provenance.v1.prov` is read by the reader of
  [helm.md](helm.md) R-HELM-023 (the same leaf): an OpenPGP signature, role `publisher`, whose subject is the chart's manifest, valid only when its
  signed text names the SHA-256 of the manifest's chart layer ([signatures.md](../signatures.md) Q-SIG-470). The layer is one cleartext
  message: text before or after it is `malformed`
  ([Q-SIG-1251](../signatures.md#q-sig-1251--the-signed-text-of-an-inline-signature-is-the-message-the-object-itself-is)). It is verified, shown in the block
  **Provenance** of Q-UI-2030, and judged by a signature gate as Helm's `.prov` is
  ([Q-OCI-320](#q-oci-320--an-oci-chart-shows-its-images-and-its-provenance-as-a-helm-repositorys-chart-does)).
- **A remote's provenance layer.** The background fetch of a chart's manifest reads the stored manifest and asks the upstream for each
  provenance layer of at most 64 KiB, one `GET` (R-SIG-026), stored as a client's pull stores it; no other layer is fetched. What the check
  says meanwhile:

  | The layer | The check |
  |---|---|
  | stored | read and verified as above |
  | not stored yet (the fetch has not run, failed, or the upstream lacks it) | could not run: `pending`, tried again after the back-off of R-SIG-011, `failed` after the last attempt, which the daily retry of failed checks takes up; the layer's commit (the fetch, a client's `--verify`) makes it due at once |
  | above 64 KiB | not fetched, not read: `malformed`, `limits_exceeded` |

  ```mermaid
  sequenceDiagram
    participant H as helm pull (no --verify)
    participant R as remote
    participant J as worker
    participant U as upstream
    H->>R: manifest, chart layer
    R->>J: candidate named, fetch queued
    J->>J: check: no layer, an attempt spent (pending)
    J->>U: GET provenance layer
    J->>J: layer committed: check due, valid
  ```
- Nothing else changes: the chart's tags keep the format's tag order
  ([Q-OCI-321](#q-oci-321--a-charts-tags-keep-the-formats-tag-order)); a chart is no image.

Acceptance criteria:

- Unit (`internal/formats/oci`, milliseconds, fixtures of `helm push`: a chart of about 400 bytes, a `.prov` of about 600 bytes): the image
  list; a provenance whose digest names another layer is invalid, one with a line before its signed message `malformed`
  (`TestR_OCI_060_AChartsProvenanceIsHeldToItsChartLayer` of `internal/signatures/scheme/openpgp`).
- Integration (area `oci`, about 1 s): a chart pushed with its provenance layer lists the publisher's OpenPGP signature, verified against a
  key the repository trusts.
- Unit (`TestR_OCI_060_TheFetchStoresAChartsProvenanceLayer` of `internal/formats/oci`, `TestR_OCI_060_AProvenanceLayerAboveTheBoundIsRefusedUnread`
  of `internal/signatures/scheme/openpgp`, `TestR_SIG_011_AnObjectNotStoredYetIsACheckThatCouldNotRun` of `internal/signatures/job`,
  milliseconds): the fetch stores a chart's provenance layer with one request, not one above 64 KiB, none of an image; a layer not stored
  is a check that could not run, which the job tells before the OpenPGP check reads
  ([signatures.md](../signatures.md#q-sig-496--an-object-recorded-before-it-is-stored-is-a-check-that-could-not-run) Q-SIG-496), one above
  the bound `malformed`, `limits_exceeded`, stored or not.
- Integration (area `ociremote`, `TestR_OCI_060_ARemoteFetchesAChartsProvenanceWithItsSignatures`, about 4 s, two charts under 1 KiB): a
  signed chart read through a remote without `--verify` has its provenance layer fetched once, checked `valid` and passed by the gate; at a
  remote whose fetch is off the check waits with an attempt spent, and a client's fetch of the layer makes it valid at once.
- e2e (set `oci`, `TestOCI_R_OCI_060_…` of `test/e2e/oci_helm_test.go`, about 2 s, the runner's helm, no client image,
  [Q-OCI-322](#q-oci-322--helms-case-runs-in-the-set-oci-with-the-runners-helm-through-a-virtual-repository)): `helm registry login` with a
  token on standard input; `helm push` of a chart at 0.1.0, and at 0.2.0+b.1 with its `.prov`, to a virtual repository of the set lands in
  its local member, the deploy target, the second as the tag `0.2.0_b.1` with its provenance layer; `helm install --dry-run=client --verify
  --keyring <key> rel oci://<host>/<virtual>/<chart>` without `--version` takes 0.2.0+b.1 and verifies it.

## Cleanup rules

A cleanup rule ([storage.md](../storage.md) R-STOR-038, [ADR-331](../../decisions.md#adr-331--the-format-contract-gains-the-version-line-and-the-protections-of-the-cleanup-rules)) selects tags. A tag is in a version line when it looks like a semantic version: two or three numbers with an
optional `v` and suffix (`1.25`, `v1.2.3`); a pre-release suffix (Q-OCI-270) keeps it in its release's line, any other suffix is the line
(`1.25-alpine` is compared with the `alpine` tags only). `latest`, `sha-…`, a single number (`20`, a date `20240315`) and four numbers have
no line, so "not in the current major" and "older patch of an older minor" never select them (the owner's answer to O3 of W-82;
`VersionLine` of [cleanup.go](../../../internal/formats/oci/cleanup.go)). A tag version's only file is its tag item: a rule removes the
tag, and the manifest it pointed at stays pullable by digest until the untagged retention removes it.

## The registry root's services for another format

The token service, the registry tokens and their enforcement point below `/v2/` (R-OCI-003 to R-OCI-005) are the core's. Block L's L2
puts a second format behind `/v2/` on a host bound to one of its repositories ([endpoints.md](../endpoints.md) R-EP-022): the Ollama
format ([formats/ollama.md](ollama.md)). This section says what that changes for the core's services; the OCI format's own routes,
tables and code do not change.

### R-OCI-043 · The registry root's services for the format bound to a host
Priority: **P2** · Covers: quader-only

Built (2026-12-12, package OL-P1 of the Ollama plan; the signed token request in OL-P2): `TokenOptions.Bound` is
`dispatch.Dispatcher.RegistryBinding` and the token service reads the bound format's names (`namesOf` of
[token.go](../../../internal/api/registry/token.go)); `registry.Register` mounts `BoundRegistryRoutes` through the enforcement point
([enforce.go](../../../internal/api/registry/enforce.go)). Needed by [formats/ollama.md](ollama.md) R-OLL-006.

- **Scopes.** On a host bound to a repository of a format that declares `BoundRegistry`, the token service resolves the name of a scope
  `repository:<name>:<actions>` in that repository, through the one reading of the binding (`BoundRepository` with the bound repository's
  format, R-EP-006), as it does for an OCI repository bound to a host (R-OCI-029). The actions are those of R-OCI-006 (`pull` →
  `read`, `push` → `deploy`, `delete` → `delete`, each decided on the name's package); the registry token's grant names the bound repository and the name
  ([Q-OCI-284](#q-oci-284--one-token-service-and-one-enforcement-point-serve-every-format-below-v2)).
- **The enforcement point** learns the routes of such a format from the dispatcher's own match, as it learns the OCI format's, and maps
  each route's action to a token action; a route without a mapping fails closed with 401 `insufficient_scope` (R-OCI-005).
- **The challenge** of a request on such a host is R-OCI-004 step 1's, with the bound host's own realm: Ollama refuses a realm on another
  host [V-code, formats/ollama.md].
- **The credential of a token request** may be an Ollama key's signature (`Authorization: <public key>:<signature>`,
  [identity-and-authentication.md](../identity-and-authentication.md) R-AUTH-050) beside R-OCI-004 step 2's; the registry token then
  names the key as the Quader credential it narrows (R-OCI-005's content), and its verification reads the key's state through the token
  cache by that name, as for any credential.
- Everything else of R-OCI-003 to R-OCI-005 holds unchanged, for both formats.

Acceptance criteria:

- Unit (`internal/api/registry`, the fixture format `testformat.Registry`): on a host bound to its repository a token request for
  `repository:ns/m:pull` grants `pull` on that repository's name `ns/m` (`TestR_OCI_043_TheTokenServiceServesTheBoundFormat`); the
  fixture's push route with a pull-only token answers 401 `insufficient_scope` naming `repository:ns/m:push` on the bound host's realm
  (`TestR_OCI_043_TheEnforcementPointServesTheBoundFormat`).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-DOCKER-014 | P2 | Docker login through a browser session (a credential helper); tokens from the UI cover it. |
| PKG-DOCKER-030 | P2 | Download statistics shared across the tags of a digest. |
| PKG-DOCKER-045 (Kaniko, OpenShift) | P2 | Further producers, no registry behaviour of their own. |
| PKG-OCI-006 (extra tags in the query) | P2 | `PUT …/manifests/<digest>?tag=…`; answered 400 `UNSUPPORTED` until then. |
| A build cache's kind, WebAssembly, attachment tags, a tag's earlier images, promotion, Helm charts | P1, P2 | *Built:* specified in [F4's rest and F5](#f4s-rest-and-f5) (R-OCI-053 to R-OCI-060) and built by OC-P1 and OC-1 to OC-9; tag resolution by push time and labels as properties are not offered (Q-OCI-316, Q-OCI-317). |
| Cosign beyond referrers | — | *Built:* Notation, Sigstore and the older cosign layout are stage 1 of [signatures.md](../signatures.md) (R-SIG-023 to R-SIG-027), a policy that refuses stage 3; a second signature by the tag scheme moves the `.sig` tag with `deploy` (R-OCI-055). |
| OCI through the Bastion | — | *Superseded on 2026-11-22:* a Bastion serves the registry root and its token flow ([bastion.md](../bastion.md#r-bas-051--the-registry-root-at-a-bastion) R-BAS-051 to R-BAS-054, MVP; built). |

## Security notes

- **The long-lived credential crosses the wire once per token.** Clients send the Quader token to `/v2/_token` and use a
  registry token of at most `oci.token_lifetime` that names only the repositories and actions they asked for. A registry token
  that leaks from a client's debug log is worth minutes and those actions; it never widens what its principal may do, because
  every request is decided again (R-OCI-005).
- **Registry tokens are self-contained** and verified without the database. Their MAC key is derived from the stored-secret key
  ring, so whoever holds a key of the ring and the hash of a live Quader token can mint registry tokens for that token's
  principal; that is the same trust the ring already carries for sealed upstream credentials
  ([H-579](#h-579--a-holder-of-the-stored-secret-key-ring-can-mint-registry-tokens)). A stolen registry token is usable from
  anywhere for its lifetime within its grant ([H-595](../../security/oci-registry.md#h-595--a-registry-token-is-a-bearer-credential-for-its-whole-lifetime)).
- **Revocation** of the Quader token behind a registry token takes effect within the bound of R-AUTH-023, not at the registry
  token's expiry, because verification reads the authenticating token's state.
- **No automatic cross-mount.** A mount names its source and needs `read` there; without `from` nothing is mounted, so the
  registry never tells a caller that bytes exist in a repository it cannot read (R-OCI-012).
- **Blobs belong to names.** A blob is served through a name only when an item of that name holds it (R-OCI-010), so knowing a
  digest gives no access to another team's layer.
- **Dependency confusion for images.** Claims and pin rules apply to image names through virtual repositories (R-OCI-027): an
  image name an organisation claims is never served from Docker Hub through the same virtual address.
- **Upstream credentials stay with their hosts.** The token handshake sends the repository's credential only to the upstream
  origin and `sendCredentials` hosts; a realm elsewhere gets an anonymous request or none (R-OCI-021).
- **Manifests are parsed within bounds**, digests are validated before they become path segments, and fetched manifests must
  match their digest (R-OCI-020).
- **Anonymous pulls hide identities.** With anonymous `read`, clients that are not logged in pull without credentials and are
  recorded as the anonymous principal; repositories whose usage must be attributable grant no anonymous `read`.

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the
owner objects.

### Q-OCI-1 · One format `oci` serves Docker and OCI content, on the page `formats/oci.md` with the prefix `R-OCI`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One format `oci`, display name "OCI (Docker)", one page `oci.md` (chosen) | Docker v2 schema 2 and OCI manifests in every repository, one implementation, one prefix | The wire protocol is one (OCI distribution is the Docker registry API V2 plus referrers); INV-6 reserves `/v2/` for "the OCI format"; F5 builds on it; no setting that only selects a subset | Users who search for "Docker" find the format by its display name, not its ID |
| (b) Formats `docker` and `oci`, pages `docker.md` and `oci.md` | The catalog's split | Mirrors the catalog's two pages | Two formats with one protocol and one route prefix that only one format can own (R-ARCH-005); repository settings that differ in nothing Quader builds (schema 1 blocking becomes a fixed rule, the v1 API is not offered) |
| (c) One format `docker` | The client name users know | Familiar | OCI artifacts, referrers and Helm charts are not Docker; the ID would mislead every non-Docker client |

**Choice:** (a). FULL.md F4's "spec pages `formats/oci.md` and `formats/docker.md`" becomes the one page `formats/oci.md`.

**Rationale:** one protocol, one route owner, one implementation; the catalog's differences between its Docker and OCI formats are
settings Quader does not offer (schema 1, v1, store-locally). The development agent would revisit a second format if a later
phase needs a repository that refuses one of the two manifest families as a matter of configuration.

**Applied in the spec:** R-OCI-001; [Catalog coverage](#catalog-coverage); [README.md](../README.md) pages table.

### Q-OCI-2 · What this phase builds and what stays in F4

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The registry for Docker CLI and Podman in full (the four API categories, token service, uploads across replicas, indexes, referrers, deletion, remote in both modes, virtual, bound hosts, Kubernetes pulls, Buildx multi-platform push); F4 keeps BuildKit caches, ORAS, wasm-to-oci, Cosign beyond referrers, image scanning, repository caps, promotion, foreign layers, timestamp resolution, labels and history (chosen) | The owner's minimum plus what the registry side needs anyway | Every API category the conformance suite tests is built once and fully; the deferred items are clients or features with machinery of their own (caps, copy and move, an analyser) | The catalog's P1 caps and promotion wait for their core features |
| (b) The owner's minimum only (pull, push, tags, one client) | Smallest phase | Fast | Deletion, referrers and the conformance suite would be half-built and re-opened |
| (c) All of F4 | One phase | Done at once | Image scanning needs an analyser decision of its own (Q-VULN-1); caps and promotion need core machinery that serves every format |

**Choice:** (a). Not offered at all: the v1 API, the OS-qualified extra tag, the proxy configuration generator, hosted address
formats, a companion CLI, a container-only profile, subdomain addressing.

**Rationale:** what a registry must answer is built completely, so the conformance suite runs every category; what depends on
other machinery or on a client of its own waits for it. The development agent would revisit an F4 item when an owner workload
needs it before its machinery exists.

**Applied in the spec:** [Catalog coverage](#catalog-coverage); [Deferred](#deferred); FULL.md F4 (status text, by the closing
change).

### Q-OCI-3 · Repository and project keys follow the OCI component grammar for every format

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Tighten INV-5 and the project key grammar for every format (chosen) | `^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$` (2–64) and `^[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$` (2–32) | INV-5 already claims keys are valid for container formats, which `docker-`, `a.-b` and `web-` disprove; one grammar, no per-format key rule, no special case in a move between projects | Keys like `npm-` that are valid today are refused (pre-alpha: no installations to keep) |
| (b) A key rule of the OCI format only | Refuse the bad keys at creation of an OCI repository | Other formats keep their freedom | A project key cannot depend on the formats of its repositories; a move (R-REPO-060) needs a second check; a catalog fact for one format |
| (c) Refuse at request time (`NAME_INVALID`) | No validation change | Nothing to build | A repository that can be created and never used |

**Choice:** (a), applied with a migration that changes the `CHECK` constraints and the OpenAPI patterns.

**Rationale:** the claim of INV-5 becomes true, and the rule lives in one place. The development agent would revisit it if a
format needs a character the grammar refuses.

**Applied in the spec:** R-OCI-002; the edits of [Changes to other pages](#changes-to-other-pages) (README INV-5, R-REPO-002,
R-AUTHZ-026).

### Q-OCI-4 · The registry root is mounted through the format contract, its repository-less routes are the core's

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `ProtocolBasePath` `/v2/{project}/{key}/` for the one format that declares the registry root; the dispatcher mounts it like `/api/<id>/`; `/v2/`, `/v2/_catalog` and `/v2/_token` are core routes (chosen) | The format keeps routes relative to the repository; the core owns authentication, the catalog over package rows and the token service | One dispatcher path (coarse check, exposure, refusal shape) for every format; the format runs no authentication and no cross-repository listing, as R-ARCH-008 requires | Three contract facts change (the base path rule, `Refusal.Registry`, the link builder) |
| (b) A rewrite at the edge from `/v2/` to `/api/oci/` | No contract change | Small | R-HA-041 forbids edge rewrites; pushes break where the rewrite and the server disagree; the `Location` headers would name `/api/oci/` |
| (c) A second dispatcher just for `/v2/` | Separate code path | Free of the format contract | Every check of the dispatcher duplicated; two places to secure |

**Choice:** (a). `SetupData` gains `ImagePrefix` (`<host>/<projectKey>/<repoKey>`), because a setup template cannot strip
`/v2/` from the registry URL.

**Rationale:** the reservation of Q-HA-4 was made for this; mounting through the contract keeps one request path. The
development agent would revisit it if a second format needs a host-root base path.

**Applied in the spec:** R-OCI-001, R-OCI-003, R-OCI-029, R-OCI-030; [Changes to other pages](#changes-to-other-pages)
(R-ARCH-005, R-ARCH-008).

### Q-OCI-5 · Bearer token service with short-lived self-contained registry tokens; Quader tokens also accepted directly

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Bearer` challenge, token service at `/v2/_token`, registry tokens signed with a key derived from the key ring, verified without the database, bound to the authenticating token's state; Quader tokens also accepted as `Basic` or `Bearer` (chosen) | The protocol's own flow | The scope grammar narrows each token to what the operation needs; the long-lived token crosses the wire once per lifetime; the flow every registry client implements first; `Basic` still works for clients that send it up front | A self-contained credential next to the reference tokens of R-AUTH-022; a key derivation; one more stage in authentication |
| (b) `Basic realm="quader"` challenge only | The challenge of the other formats (R-AUTH-002) | Nothing new: the authentication stage already accepts `user:token` | No scopes; the Quader token on every request; some tools follow bearer flows only as their tested path |
| (c) Bearer, the token service returns the presented Quader token as the bearer token | A token service without new tokens | Small | No anonymous token (an anonymous caller has nothing to return), no narrowing, and the long-lived token on every request again |
| (d) Bearer with reference registry tokens in PostgreSQL | Registry tokens as rows | Revocable by row | A row written per pull; a database write on the hottest path |

**Choice:** (a).

**Rationale:** the scope grammar exists to narrow each token, and self-containment is what makes the token flow cheap on every
replica; binding verification to the authenticating token keeps revocation where R-AUTH-023 puts it. The development agent
would revisit (b) if a supported client fails the token flow, and (d) if the bound of R-AUTH-023 turns out too slow for
registry tokens.

**Applied in the spec:** R-OCI-004, R-OCI-005, [Security notes](#security-notes); [Changes to other pages](#changes-to-other-pages)
(R-AUTH-001, R-AUTH-002, R-AUTH-022).

### Q-OCI-6 · A token grant is the coarse check per scope entry, and a ceiling only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The coarse check of the route kind per entry (`pull` → `read`, `push` → `deploy`, `delete` → `delete`), nothing reported for a hidden repository; each request decided again (chosen) | The token says what the caller may plausibly do; the decision point decides each request | Never under-grants a push that the decision point allows (a client would fail); never discloses a repository; no second evaluation algorithm | A token may name an action that a later request is denied for a particular tag (moved tag without `overwrite`) |
| (b) The full decision per entry, including the tag | Exact grants | Precise | The tag is unknown at token time; a push routed through a virtual repository is decided on the target |
| (c) Grant what was asked | No check at issue | Simplest | A token that names repositories the caller cannot see tells nothing, but invites useless round trips and hides `401`/`403` semantics |

**Choice:** (a).

**Rationale:** grants are ceilings and requests are decided anyway, so the grant only has to be generous within what the coarse
check allows. The development agent would revisit it if clients loop on `insufficient_scope`.

**Applied in the spec:** R-OCI-006.

### Q-OCI-7 · Manifests, tags and blobs are items, a tag item holds the manifest's bytes, and two side tables hold the graph

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Items `<name>/_manifests/<d>`, `<name>/_tags/<t>`, `<name>/_blobs/<d>`; `oci_manifests` and `oci_references` for media types, subjects, platforms and references (chosen) | The blob store's SHA-256 is the OCI digest; a tag is a file with the manifest's bytes | Garbage collection, trash, `/files/`, quotas and usage work unchanged; a tag lookup is one item read; the graph is queryable for referrers, cascades and the view | Two rows per tag push (manifest and tag item), both pointing at one blob |
| (b) Tags only in a side table | Tags as rows | One item per manifest | Tags invisible to the item store, the trash and retention (R-STOR-039 names the tag's item as the lead item) |
| (c) Blobs per repository instead of per name | Fewer items | Fewer rows | A digest would open another name's layer; the distribution specification scopes blobs per name |

**Choice:** (a).

**Rationale:** the content address of the blob store is exactly the OCI digest, so the format adds a graph and no storage of its
own. The development agent would revisit (c) if blob item counts become a measured cost.

**Applied in the spec:** R-OCI-007.

### Q-OCI-8 · Four manifest types, no schema 1, no conversion, 4 MiB

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) OCI manifest and index, Docker schema 2 and manifest list; schema 1 refused everywhere; stored bytes served whatever `Accept` says; 4 MiB per manifest (chosen) | The four types every current client uses | Digests stay stable; no signing problem of schema 1; 4 MiB is the specification's floor for what a registry should accept | A client that only understands schema 1 cannot pull (none is supported) |
| (b) Convert between types on `Accept` | Down-conversion as some registries do | Older clients | A converted manifest has another digest; signatures and pins break |
| (c) Accept schema 1 behind a switch | The catalog's setting | Old images | Signed schema 1 is deprecated since Docker 20.10; a switch nobody should turn on |

**Choice:** (a).

**Rationale:** byte-exact storage is what makes digests trustworthy. The development agent would revisit the size if a supported
producer pushes larger indexes.

**Applied in the spec:** R-OCI-009, R-OCI-013, R-OCI-020.

### Q-OCI-9 · SHA-256 is the only digest algorithm

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `sha256` only (chosen) | The blob store's address and the algorithm of every supported client | No second index over blobs; every digest is a content address | `sha512` digests are refused |
| (b) `sha256` and `sha512` | The store computes SHA-512 anyway | Wider | A lookup by SHA-512 needs an index on `blobs.sha512` and a second path form; no client in scope uses it |

**Choice:** (a).

**Rationale:** no supported client sends another algorithm. The development agent would revisit it when a client pushes
`sha512` by default.

**Applied in the spec:** R-OCI-002.

### Q-OCI-10 · References must exist, except a `subject` and foreign layers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every config, layer and index entry stored under the name, except `subject` and layers with `urls` or a non-distributable type (chosen) | What the distribution specification allows registries to require | A stored manifest is always pullable; garbage collection can trust the graph | A client that pushes a manifest before its blobs fails (none in scope does) |
| (b) No reference check | Store what arrives | Simple | Broken images; unreferenced blobs indistinguishable from pending ones |

**Choice:** (a).

**Rationale:** the referrers rule needs the `subject` exception, Windows images the foreign-layer one. The development agent would
revisit it if a supported producer pushes in another order. **Revised on 2026-12-12** by
[Q-OCI-315](#q-oci-315--foreign-by-media-type-only-and-no-url-is-ever-fetched): `urls` alone make no layer foreign (R-OCI-056); and
**on 2026-12-15** by [Q-OCI-344](#q-oci-344--an-image-with-a-foreign-layer-is-refused-and-foreign-is-the-media-type): a foreign layer
is no exception any more, the manifest is refused.

**Applied in the spec:** R-OCI-013.

### Q-OCI-11 · `DELETE` is supported with cascades and refusals; untagged manifests stay

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `DELETE` of tags, manifests (with tags, referrers and exclusive children) and unreferenced blobs; a referenced child or blob refused with 409; untagged manifests kept; unreferenced blob items swept after a grace (chosen) | The content-management category in full | Conformance in all four categories; the same cascade for every removal path; Kubernetes pulls by digest keep working after a tag moves | Untagged manifests accumulate until a retention policy removes them |
| (b) Deletion only through the management API | `405` on the protocol | Fewer paths | A category of the specification missing; tools that clean registries fail |
| (c) Delete untagged manifests at once | Storage stays small | Small | Running workloads that pull by digest break when a tag moves |

**Choice:** (a).

**Rationale:** the protocol's deletes and Quader's item store meet in one hook, so every path behaves alike. The development agent
would revisit untagged retention with the retention policies of M7.

**Applied in the spec:** R-OCI-018, R-OCI-019.

### Q-OCI-12 · Uploads use the sessions of R-STOR-011; mounts name their source; no automatic mount

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Sessions in PostgreSQL and one S3 multipart upload (R-STOR-011), single-request `POST` through the upload pipeline, mounts from any readable repository by `from`, `202` without it (chosen) | The design storage.md made for this protocol | Any replica continues a session; a drain loses at most a part; a mount copies nothing and leaks nothing | The upload-session port is a new part of the host contract |
| (b) Sessions in Valkey | Faster state | Small | A lost Valkey loses every running upload, more than R-ARCH-032 allows |
| (c) Automatic mount without `from` | Fewer uploads | Saves bandwidth | Tells a caller that bytes exist where it cannot read |

**Choice:** (a).

**Rationale:** the storage page already decided where session state lives; the format only uses it. The development agent would
revisit the automatic mount if it can be limited to repositories the caller reads without a disclosure.

**Applied in the spec:** R-OCI-011, R-OCI-012; [Changes to other pages](#changes-to-other-pages) (R-ARCH-009, R-STOR-011).

### Q-OCI-13 · Remotes: the handshake's I/O in the core, revalidation by `HEAD`, a namespace prefix in the URL

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Two optional interfaces of the remote adapter: `Authenticator` (the format builds the token request from a challenge and reads the answer; the engine sends it, caches the token per replica and retries) and `Revalidator` (a `HEAD` whose digest decides); the URL's path is a name prefix; the `ns` parameter is ignored (chosen) | The format knows the protocol, the core does the I/O (R-ARCH-008) | Formats still open no connection; the egress, host and credential rules apply to the realm; an unchanged tag costs no Docker Hub pull; chaining to another Quader and to an organisation's namespace is one URL | Two contract additions and an ADR |
| (b) Conditional `GET` with `If-None-Match` | The engine's revalidation | Nothing new | Whether a conditional manifest `GET` counts as a Docker Hub pull is not documented; `HEAD` is documented as not counted |
| (c) Static bearer tokens only (`authMode: bearer`) | No handshake | Nothing new | Docker Hub and most registries issue short-lived tokens per scope |

**Choice:** (a). The default extra hosts for Docker Hub include `auth.docker.io` with credentials, which needs the additive catalog
fact `DefaultCredentialHosts`; the blob redirect hosts are confirmed against Docker Hub by the remote work package.

**Rationale:** R-REPO-033 and Q-REPO-5 already placed the container token exchange in the format's handshake. The development agent
would revisit (b) if an upstream answers `HEAD` without `Docker-Content-Digest` often enough to double the requests.

**Applied in the spec:** R-OCI-021, R-OCI-022; [Changes to other pages](#changes-to-other-pages) (R-ARCH-008, R-REPO-033).

### Q-OCI-14 · `library/` only for the Docker Hub upstream

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One-component names map to `library/<n>` when the upstream host is `registry-1.docker.io`, in request, cache and package (chosen) | Docker's own normalisation, applied where it holds | Both spellings share one cached copy; no setting | Another mirror of Docker Hub (for example a cloud provider's) needs the full name |
| (b) A setting per remote | Explicit | Covers mirrors of Docker Hub | A setting for one convention of one registry |
| (c) No mapping | Clients spell `library/` | Nothing to build | `docker pull …/docker-hub/nginx` fails, the most common first test |

**Choice:** (a).

**Rationale:** only Docker Hub has the convention. The development agent would revisit (b) if operators proxy Docker Hub mirrors.

**Applied in the spec:** R-OCI-025.

### Q-OCI-15 · A remote's tags list is a cached document; its referrers are passed through

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `<name>/_taglist` as metadata (also the package document); referrers as a volatile query, the upstream's 404 passed on (chosen) | One cached list per name; referrers as the upstream answers | The gone rule and the shadowing probe get the document they need; clients fall back to the tag schema where the upstream lacks the API | A truncated upstream list needs pass-through for later windows |
| (b) Both volatile | No cache | Always current | No package document; offline nothing answers |
| (c) Referrers answered empty when the upstream lacks the API | Uniform answers | Simple | Hides signatures that the upstream keeps under the tag schema |

**Choice:** (a).

**Rationale:** the package document must be a cacheable metadata path (R-ARCH-008), and referrers must not hide what the upstream
holds. The development agent would revisit it if upstream lists beyond 10,000 tags are common.

**Applied in the spec:** R-OCI-024.

### Q-OCI-16 · What a mirror of a registry discovers and keeps

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Names from the catalog where the upstream has one, else the exact include patterns, plus held names; per name the tags that match `oci.mirror.tags` (default `latest`) minus `excludeTags`, the newest `maxVersionsPerPackage` of the wildcard matches by the format's tag order, exact tags always; per tag the index or manifest, the children of the chosen platforms with their attestations, configs and layers; no referrers (chosen) | The operator names images, tags and platforms; everything is bounded by default | Works on Docker Hub (no catalog) and on registries with one; an unchanged tag costs one `HEAD`; `maxBytes` is checked with announced sizes; a mirror with defaults keeps one tag per image | Tag patterns are a format setting next to the generic version bounds |
| (b) Every tag of every named image | The generic version bound only | No format setting | `library/node` alone has thousands of tags; a default that fills terabytes |
| (c) The newest n tags by push time | Recency by date | Matches intuition | The distribution API has no push time; reading every tag's config to learn it costs one manifest `GET` per tag, each a Docker Hub pull |
| (d) Referrers too | Signatures and SBOMs with their images | Complete | The referrers API is optional upstream; a second discovery per manifest; pull-through serves them on first use |

**Choice:** (a). Two core corrections come with it: `SelectItems` counts versions, not items; `discover.Upstream` gains
`Artifact`, so that a plan can read the child manifests it needs through the engine. The setting `oci.mirror` is format settings,
kept from Owners like the patterns (Q-OCI-22).

**Rationale:** the owner asked that a registry mirror keep named repositories, tag patterns, platforms and the newest n tags within
the bounds of R-REPO-051 and R-REPO-052; each is a setting here, with defaults that keep a mirror small until the operator widens
it. The development agent would revisit (c) if the tag order of Q-OCI-17 picks the wrong tags for the images in use, and (d) when
signature verification arrives (F4; specified since 2026-11-21 in [signatures.md](../signatures.md) R-SIG-025, which takes referrers along).

**Applied in the spec:** R-OCI-026; [Mirror discovery](#mirror-discovery); [Changes to other pages](#changes-to-other-pages)
(R-REPO-050, R-REPO-051).

### Q-OCI-17 · The tag order of the format

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Version-aware: a tag `v?N(.N)*` with an optional `-suffix` is a version, ordered by its numbers, then without suffix before with, then by suffix bytes; every other tag after all versions, by bytes descending; a suffix that starts with `alpha`, `beta`, `rc`, `pre` or `dev` (any case, optionally followed by digits and dots) marks a pre-release (chosen) | "Newest" from the tag itself | No request per tag; matches the release tags of most images (`1.29.3`, `v2.1`, `3.20`); deterministic | Variants of one version (`1.29.3-alpine`, `1.29.3-perl`) count as separate tags, so `tags` patterns pick a variant family |
| (b) Lexical order | The order of the tags list | Trivial | `9.0` after `10.0`; date tags only by accident |
| (c) Push time from the image config | Real recency | Correct | One manifest `GET` per tag (Q-OCI-16 (c)) |

**Choice:** (a). The view adapter's `Compare` uses the same order for the versions. **Revised on 2026-11-25** for the lists by
[Q-OCI-269](#q-oci-269--a-tag-that-is-no-version-is-no-version-of-the-format-and-the-lists-order-such-tags-by-time): a tag that is no
version is no version of the format and the lists order such tags by their time, not by bytes descending; the mirror's selection keeps
this order.

**Rationale:** the only order available without a request per tag. The development agent would revisit it if mirrors of the owner's
images keep the wrong tags.

**Applied in the spec:** [Mirror discovery](#mirror-discovery), R-OCI-026, R-OCI-031.

### Q-OCI-18 · Virtual resolution: tags by member order with locals first, digests by tiers, lists merged, missing blobs linked from members

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Tags: local members first, then remote members, each in member order, a remote through its own request path; digests: the three tiers; tags list and referrers: union; manifest push through the virtual links blobs the target lacks from readable members (chosen) | Mutable tags by order, immutable content wherever it is | A remote member's stale tag never shadows an earlier member's current one; content is identical by digest; Docker's `HEAD`-then-skip cannot leave the target without a layer | The link step reads members during a push |
| (b) The artifact tiers for tags too | One rule | Simple | A cached tag of a later remote beats a current one of an earlier remote |
| (c) Answer blob `HEAD` from the deploy target only | No link step | Simple | The same `HEAD` serves pulls; a pull through the virtual repository would miss every member's blob |

**Choice:** (a).

**Rationale:** tags are metadata, digests are content, and Docker's push protocol needs the link step. The development agent would
revisit (b) with tag resolution by push time (PKG-DOCKER-040).

**Applied in the spec:** R-OCI-027, R-OCI-028.

### Q-OCI-19 · The catalog lists readable names of local and remote repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Full names of local repositories and remote caches, filtered per name by `read`, virtual repositories not expanded (chosen) | A listing of what exists, as the caller may see it | No duplicates; another Quader can mirror by catalog listing; no name a grant hides | A virtual repository's address does not appear |
| (b) No catalog (`404`) | Many registries restrict it | Nothing to build | A Quader chained behind another cannot mirror by listing |
| (c) Names of every readable repository without per-name filtering | Catalog-style visibility | Cheaper | Discloses names a package-scoped grant hides (PKG-DOCKER-003's warning) |

**Choice:** (a).

**Rationale:** the read scope of R-ARCH-008 already filters rows per name. The development agent would revisit virtual expansion if
users browse virtual repositories through the catalog.

**Applied in the spec:** R-OCI-017.

### Q-OCI-20 · The version check answers 401 to a caller without credentials

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 401 with the challenge without credentials, whatever anonymous may read; 200 with any valid credential, the anonymous registry token included (chosen) | The client always learns the realm | Docker registers its token handler from the version check; a 200 there leaves it without one, so a later push fails without retrying | An anonymous client makes one token request before its first pull |
| (b) 200 when anonymous may read something | Fewer requests | One round trip less | Pushes after an anonymous version check fail |

**Choice:** (a).

**Rationale:** clients decide their authentication from this one answer. The development agent would revisit it if a client fails
on the anonymous token request.

**Applied in the spec:** R-OCI-003.

### Q-OCI-21 · The real clients and the conformance suite in the test tiers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One client pod with dockerd (Buildx included) and Podman in a namespace that admits privileged pods, both pinned and trusting the dev CA; the conformance suite built from its `v1.1.1` tag with the repository's Go and run in the integration tier and against a virtual address (chosen) | The real clients beside the cluster; the specification's own suite | dockerd needs privileges that Quader's namespace does not give; Podman alone would miss Docker's push order; the suite is Apache 2.0, a Go test binary, so the one Go version builds it | A privileged pod in the dev cluster |
| (b) The Docker daemon of the CI runner | No pod | Simpler | The runner's daemon is shared with kind; certificates go into the host's `/etc/docker` |
| (c) The suite's published container image | Prebuilt | No build | A second Go toolchain inside an image, against the rule of one version per tool |

**Choice:** (a).

**Rationale:** the clients must be real and isolated from the runner; the suite must be built by the pinned toolchain. The development
agent would revisit (b) if the privileged namespace is refused by the cluster's policy.

**Applied in the spec:** R-OCI-035.

### Q-OCI-22 · A format's mirror settings live in `<format>.mirror` and are kept like the patterns

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The member `oci.mirror` of the format settings; R-REPO-050's rule for Owners without `repositories:write-config` covers `<format>.mirror` of every format (chosen) | Format settings keep the generic `remote.mirror` free of format knowledge | Settings schema and UI are generated from the format's schema (R-UI-021); the restriction is one generic rule | A second place to look for a mirror's scope |
| (b) Members of `remote.mirror` for every format | One place | Visible together | Format-specific members in the generic section, against Q-REPO-5 |

**Choice:** (a).

**Rationale:** Q-REPO-5 keeps format settings under the format's member. The development agent would revisit it if a second format
needs the same members.

**Applied in the spec:** R-OCI-026.

### Q-OCI-180 · A tag is the version of everything below it, and the tags an exact pattern names are pinned and planned after the wildcard matches

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-OCI-16 plans one item per manifest, configuration and layer, and R-OCI-026 says `maxVersionsPerPackage` is the number of newest tags kept "among the tags
matched by a wildcard pattern", with a tag an exact pattern names "always kept". The engine's bound (R-REPO-051) counts the versions of a plan in the plan's order and
keeps a pinned version besides them, but a pinned version that lies within the bound takes one of its places (npm's `latest`, Q-NPM-71). The acceptance criterion has
`1.*` and `latest` with a bound of 2 keep `1.2`, `1.1` and `latest`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every item of a tag has the tag as its `Version`; the plan lists the wildcard matches newest first, then the exact tags newest first, marked `Pinned` (chosen) | The exact tags sit after the bound and take no place of it; the engine's rule is unchanged for npm and NuGet | One rule for every format; the criterion holds whichever way the tag order ranks `latest` | The plan is not one list ordered by newness |
| (b) One plan order, `latest` where the tag order puts it | Newest first as written | The wording of Q-OCI-16 | A non-version tag ranks below every version, so `latest` would come last anyway, but an exact `1.0` inside the window would take a place |
| (c) A new field on the item that exempts it from the count | Explicit | A contract field | A change of the leaf for one format |

**Choice:** (a).

**Rationale:** the order is only the engine's input; the pinned tags need only come where they cannot displace a wildcard match. The development agent would revisit it if a
format needs the order to be newest first for a reader of the plan other than the engine.

**Applied in the spec:** R-OCI-026, [Mirror discovery](#mirror-discovery), R-REPO-051 ([Q-REPO-295](../repositories-and-proxy.md#q-repo-295--the-version-bound-counts-versions-a-formats-mirror-member-is-kept-from-an-owner-and-an-artifact-is-filled-once-per-attempt)).
Code: `selectTags` in [mirror_tags.go](../../../internal/formats/oci/mirror_tags.go). Tests: `TestTheTagsAMirrorKeepsAreSelectedAndOrdered`.

### Q-OCI-181 · A platform filter without a variant matches every variant, an entry without one is the architecture's default, and an attestation follows the manifest it names

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the stub's `acme/b` has `linux/arm64/v8`, as Docker Hub writes it, and the mirror criterion filters on `linux/arm64`. `oci.mirror.platforms` allows `os/arch/variant`.
BuildKit's attestation manifests are index entries with the platform `unknown/unknown` and the annotation `vnd.docker.reference.digest` naming the manifest they attest.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `os/arch` matches every variant of the architecture; `os/arch/variant` matches that variant, and an entry without a variant counts as the default of its architecture (arm64 `v8`, arm `v7`); an attestation entry is selected when the entry it names is (chosen) | `linux/arm64` does what a person writing it means; a registry that omits `v8` is matched by `linux/arm64/v8` | Two registries spell one platform one way each, and the filter agrees | A person who wants `arm/v6` only must write the variant |
| (b) Exact string comparison | Simple | `linux/arm64` would match nothing on Docker Hub | A filter that silently stores nothing |
| (c) Normalise both sides as containerd does | Complete | The same | A table of defaults the format does not otherwise need |

**Choice:** (a).

**Rationale:** the filter exists to save bytes, so a filter that does not match is the worse mistake. The development agent would revisit the defaults for another architecture
whose variant a registry omits. A single-platform image has its platform in its configuration only and is kept whatever `platforms` says; an index entry without a platform that is
no attestation is not selected when a filter is set. The attestation relation is read from the index document itself, because the manifest parser keeps no descriptor annotations.

**Applied in the spec:** R-OCI-026, [Mirror discovery](#mirror-discovery). Code: `platformSelected`, `selectChildren` in [mirror_plan.go](../../../internal/formats/oci/mirror_plan.go). Tests:
`TestAPlatformFilterKeepsTheSelectedManifestsAndTheirAttestations`, `TestR_OCI_026_APlatformFilterKeepsTheArm64ManifestWithItsAttestationOnly`.

### Q-OCI-182 · The plan reads only the tags the engine keeps, and a tag the registry does not accept has no items

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the version bounds apply to the plan after it is made, but a tag costs a manifest `GET` to plan, and on Docker Hub that is a pull against the allowance. The acceptance criterion
has the stub record no manifest request for `1.0` or `2.0`, tags the bound drops. Docker Hub also holds old tags with a schema 1 manifest, which the registry refuses (R-OCI-022).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The Upstream the engine lends tells the plan the bounds (`discover.Bounded`, Q-ARCH-415); the plan leaves out the tags the engine would drop; a manifest the registry refuses (`MANIFEST_INVALID`) gives the tag no items (chosen) | A tag outside the bound costs nothing; one old tag does not fail an image every pass | The plan repeats the arithmetic of `SelectItems` for tags | The image lacks the tag; the mirror's status says which and why (Q-REPO-69110) |
| (b) Plan every tag and let the engine drop | No duplicate rule | | A first pass costs every selected tag, and Docker Hub counts them |
| (c) Fail the name on a refused manifest | Visible | | One schema 1 tag keeps an image from ever being mirrored |

**Choice:** (a).

**Rationale:** the bound is the operator's wish to spend less; a plan that reads first defeats it. The plan names a skipped tag with its reason (`discover.Plan.Skipped`): Docker schema 1, a layer outside the registry (R-OCI-056), or
another manifest the registry does not accept. The pass logs and counts it, and the mirror's status lists it
([Q-REPO-69110](../repositories-and-proxy.md#q-repo-69110--the-versions-a-mirror-left-out-are-rows-of-their-own-replaced-by-the-packages-next-plan)).

**Applied in the spec:** [Mirror discovery](#mirror-discovery). Code: `MirrorPlan`, `invalidManifest` in [mirror_plan.go](../../../internal/formats/oci/mirror_plan.go). Tests: `TestR_REPO_051_ThePlanOfAnImageReadsOnlyTheTagsTheEngineKeeps`,
`TestInvalidManifestsAreSkipped`, `TestR_REPO_053_TheVersionsAPlanSkipsAreCounted`, `TestR_OCI_026_ACatalogPassStoresTheSelectedTagsWithTheirBlobsAndSurvivesTheUpstream`.

### Q-OCI-183 · A name stays as the pattern spells it through the discovery, and the plan maps it to the Docker Hub name

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-025 maps `nginx` to `library/nginx` for a remote whose upstream is Docker Hub itself. The engine checks every pending name against the include patterns again before it plans
it (R-REPO-051), and the patterns are the operator's: `nginx` admits `nginx`, not `library/nginx`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `names` returns the exact patterns as written; `MirrorPlan` maps the name and every path it lists to `library/<n>` (chosen) | The engine's admission judges the spelling the operator wrote; the stored paths are the ones a client's read is stored under | The package row is `library/nginx`, the pending row `nginx` | |
| (b) `names` returns `library/nginx` | The same name throughout | The admission would refuse it unless the operator also wrote `library/nginx` | |
| (c) The host's admission tries both spellings | Either works | A format rule in the host's generic check | |

**Choice:** (a).

**Rationale:** the pattern is the operator's contract. The development agent would revisit it if the host's admission gains a spelling hook for another reason. The names the repository
holds are `library/nginx` once it is stored, and are admitted only when a pattern admits that spelling; the pattern `nginx` keeps the mirror current by itself.

**Applied in the spec:** [Mirror discovery](#mirror-discovery), R-OCI-025. Code: `mirrorExactNames`, `MirrorPlan` in [mirror.go](../../../internal/formats/oci/mirror.go) and [mirror_plan.go](../../../internal/formats/oci/mirror_plan.go).
Tests: `TestTheMirrorMapsAOneComponentNameOnDockerHubOnly`, `TestR_OCI_025_ADockerHubQuotaAnswerIsAQuotaHeaderRateLimitOfThePass`.

### Q-OCI-184 · A member the document leaves out is read as its defaults by the format; the stored document does not carry it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the first acceptance criterion of R-OCI-026 had a remote created without `oci` read back `{"oci": {"mirror": {…defaults}}}`. No format's settings are filled into the stored
document: the repository service validates the member against the schema and stores it canonically as written, and the formats read their defaults (`npm`, `nuget`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format reads the defaults; the criterion says what the mirror does (chosen) | The same as the other formats; a document sent back saves unchanged | The defaults are not visible in the document | |
| (b) The service fills format defaults from the schema | The document shows them | A schema-driven default filler in the repository service for every format, and a document an Owner cannot save unchanged when the filled member is `<format>.mirror` (Q-REPO-295) | |

**Choice:** (a).

**Rationale:** the Owner rule of Q-OCI-22 compares the written member with the stored one by value; a filled default would make a document read and sent back differ from the
stored one. The development agent would revisit it with the schema-driven forms of the UI (R-UI-021), which can show the schema's defaults without the store holding them.

**Applied in the spec:** R-OCI-026. Code: `mirrorMemberOf` in [settings.go](../../../internal/formats/oci/settings.go). Tests: `TestMirrorSettingsDefaults`, `TestMirrorSettingsMember`.

### Q-OCI-210 · The conformance suite is fetched at the commit its tag points at

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-035 named `go mod download github.com/opencontainers/distribution-spec/conformance@v1.1.1`. The conformance directory is a module of its own inside the
repository and the repository carries no `conformance/v1.1.1` tag, so the Go tool answers "unknown revision conformance/v1.1.1"; the module has pseudo-versions only.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The Makefile pins the repository's tag `v1.1.1` and the build resolves it with `git ls-remote` to its commit, then fetches the module at that commit (chosen) | One pin, the tag the project publishes; the module proxy and the checksum database verify what the commit yields | A network call to the repository at build time | |
| (b) The Makefile pins the commit as well as the tag | No resolution at build time | Two pins that can disagree | The rule of one pin per tool |
| (c) Clone the repository at the tag and build in its `conformance` directory | No module resolution | A checkout beside the module cache, outside the checksum database | |

**Choice:** (a).

**Rationale:** the tag is what a reader of the specification knows; the commit is derived from it, and the module download is checked against the checksum database on every
machine but the first. The development agent would revisit it if the project publishes `conformance/v*` tags.

**Applied in the spec:** R-OCI-035. Code: `OCI_CONFORMANCE_TAG` and `oci-conformance-build` in the [Makefile](../../../Makefile) (block `T16 oci-conformance`).

### Q-OCI-211 · The conformance suite runs all four categories through the local address and pull, push and discovery through the virtual address

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-035 asked for "a run of each category through a virtual repository's address as well", and R-OCI-028 refuses a delete through a virtual repository with 405
`UNSUPPORTED` ([Q-OCI-165](#q-oci-165--a-delete-through-a-virtual-repository-is-refused-by-the-handler)). The content-management category deletes manifests and expects 202; the first run
through the virtual address failed exactly there (the delete of a manifest by digest and the tags list that should reflect it), and nothing else.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The virtual run switches `OCI_TEST_CONTENT_MANAGEMENT` off; the local run covers the category (chosen) | The suite's own switch; the refusal stays a decision and a tested one (R-OCI-028) | The deletion path of a virtual repository is covered by the integration test of the 405 only | |
| (b) A delete through a virtual repository goes to the deployment target | The category passes through both addresses | It reverses [ADR-180](../../decisions.md#adr-180--the-oci-write-routes-serve-the-class-virtual-and-the-handler-resolves-the-deployment-target) and Q-OCI-165: a delete that would take a tag a member's cache also holds, or one the caller may read but the target does not hold, has no clear meaning | |

**Choice:** (a).

**Rationale:** the refusal is a product decision with its reasons in Q-OCI-165; the suite is to confirm the registry, not to overrule that. The runner (`TestOCIConformance`)
accepts a skipped specification only for the switches of R-OCI-035 and for these: the two setup specs that read their data from `OCI_TAG_NAME`/`OCI_MANIFEST_DIGEST`/`OCI_BLOB_DIGEST`
and `OCI_TAG_LIST` (they replace the suite's own pushes and run only when those are set; the runner sets none); the cross-mount spec for automatic discovery *enabled* (the
runner sets `OCI_AUTOMATIC_CROSSMOUNT=0`, so its twin for *disabled* runs); the cross-mount spec of a *nonexistent* blob, which runs only after a mount that answered 202 (a mount of
a blob the source holds answers 201); and, in the virtual run, the specs of the content-management category. The development agent would revisit (b) if the owner wants a delete
through a virtual repository (gap H-755 in [oci-virtual.md](../../security/oci-virtual.md#what-this-does-not-cover)).

**Applied in the spec:** R-OCI-035 and its test plan. Code: `TestOCIConformance`, `documentedSkip` in [conformance_run_test.go](../../../test/integration/oci/conformance_run_test.go).

### Q-OCI-212 · The challenge of a mount names the source's pull as well as the target's push

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the conformance suite's client takes the scope of its token request from the first challenge. A `POST …/blobs/uploads/?mount=<d>&from=<source>` was challenged with the target's
`push` only, so the token carried no `pull` on the source, the enforcement point dropped `mount` and `from` (Q-OCI-102) and answered 202: valid for the suite's "201 or 202", but the mount
was never performed and the specs that follow a 201 were skipped. Docker and containerd also ask for both scopes, from what the challenge tells them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The challenge of a mount request carries `repository:<target>:push repository:<source>:pull` (chosen) | A client that follows the challenge gets a token for the whole operation, as the distribution specification's token flow describes | The scope names the `from` the client sent; it tells nothing the request did not | |
| (b) A client asks for both scopes itself | No change | A client that does not (the suite's) never mounts | |

**Choice:** (a).

**Rationale:** the mount is an operation on two names and the token must be able to cover both. `Enforcer.Scope` and the challenge of a token without `push` add the source entry through
`Enforcer.mountScope` when the request is a mount whose `from` names an image; every other request is challenged as before. The development agent would revisit it if a client is found that
refuses a challenge with two scope entries.

**Applied in the spec:** R-OCI-004, R-OCI-012 read as before. Code: `mountScope` in [enforce.go](../../../internal/api/registry/enforce.go). Test: `TestTheChallengeOfAMountNamesTheSourcesPullToo`.

### Q-OCI-213 · A test name carries the ID of a requirement when it proves a whole acceptance criterion of it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: finding F-88 (the coverage report derives "implemented" from the IDs in test names): tests of the OCI packages were named with requirements whose criteria they only partly touch or
whose criteria need real clients, the conformance suite, the e2e runs or the restore drill.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A name carries an ID when the test proves at least one whole criterion (one bullet of "Acceptance criteria") of that requirement; mechanism tests name the ID in a comment with the reason (chosen) | The report says "implemented" for a requirement some test proves part of, and the comment says which part is left | A requirement with a criterion for a real client is "implemented" before the e2e row exists | |
| (b) Only a test that proves every criterion of a requirement carries its ID | "Implemented" means all criteria | Almost no requirement of the format would read as implemented until the e2e rows land | |
| (c) Every test keeps its IDs | No change | The finding itself | |

**Choice:** (a).

**Rationale:** the criteria are the unit the spec itself counts. A criterion that names a real client (R-OCI-014, R-OCI-030) is proven by no test of the integration tier, so no test name carries those two IDs
until the e2e rows (WP11) do. The comment each moved test carries says which criteria the requirement has and where they are proven. The development agent would revisit (b) once the e2e rows exist.

**Applied in the spec:** none (the spec's test plan already assigns the tiers). Code: the tests under `internal/formats/oci`, `internal/api/registry`, `internal/auth/registrytoken` and
`test/integration/oci*`, `test/integration/registry`; `docs/coverage/implemented.txt` and the checklist follow from the names.

### Q-OCI-214 · The protocol criteria run in `test/integration/oci` against replicas of the whole application

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-035 names `test/integration/oci` for the protocol criteria; the area holds the data port's tests already and `ocilocal` holds tests that start from items written by the item store
because the routes were not mounted then. The `/api/oci/` fixture in `test/integration/files` served the same purpose until `/v2/` existed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The protocol criteria go into `oci`, as subtests of one installation with three replicas, a plain HTTP client and a request pinned to a replica; `ocilocal`, `ociremote`, `ocivirtual` and `registry` keep theirs; the `/api/oci/` fixture stays for the tests that stage a lock or a guard (chosen) | One place for "what a client sees"; the criteria named in the spec are in the area the spec names | The installation is built once and the subtests share its state (each uses names of its own) | |
| (b) A new area `ociprotocol` | Isolated | A second area beside the one the spec names, and a shard-list entry | |
| (c) Into `ocilocal` | Beside the lists and the sweep | That area starts from seeded state by design | |

**Choice:** (a).

**Rationale:** no shard list changes (`oci` is in shard b by default). The valid reason for the fixture in `files` to stay is that a replica cannot hold the package lock or stand a delete job still. The
development agent would revisit it if the shared installation makes a subtest depend on another's state. "Valkey stopped" is the replicas' configuration pointing their Sentinel at an address that
answers nothing (`testenv.StackOptions.Valkey` false), so the stack's Valkey is never stopped and the failover lock is not needed.

**Applied in the spec:** the test plan of R-OCI-035. Code: [test/integration/oci](../../../test/integration/oci).

### Q-OCI-215 · The tags of a remote are listed from its cache entries by a database view, not from version rows

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the package screens, the list API and the content page of R-UI-052 read `package_versions`. A remote's tag is a metadata cache entry whose
document is the manifest (Q-OCI-121), so it owns no version row and the content page of a remote listed nothing. The earlier text named two roads:
a format adapter that reads the manifests of a remote, and version rows for its tags, and set the second aside because it changes the fill
transaction, which is reliability-critical. What the code does: `OnFill` writes the manifest row and the references of a tag, `OnCommit` those of a
digest, and a mirror pass fetches tag documents through the same fill (`Upstream.Document`, R-REPO-050), so a pass writes the same entries a pull
does. The eviction of a metadata entry (R-REPO-046) and the gone mark (R-REPO-029) reach no format hook.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Version rows written by `OnFill` for a tag (the second road) | A row per tag, created and moved in the fill transaction | The read model needs no change | Changes the fill transaction; the eviction and the gone mark reach no hook, so rows outlive the entries they stand for and the screen lists tags the remote address answers 404 for; every pull and every mirror pass writes one more row per tag under the package lock |
| (b) A format adapter that returns a remote's versions as Go values, merged into the read model | The first road | No schema change | The read model is a set of keyset statements over rows (counts, latest, sort, filters, scope); a second source in Go would repeat each of them, and the read scope of R-API-029 is passed to those statements as data |
| (c) A database view over the cache entries that presents a remote's tags as version rows, read by the same statements (chosen) | `oci_remote_tags` derives `(package, tag, fetch time, manifest digest)` from `remote_cache_entries` and the manifest rows; `package_version_listing` is the union with `package_versions`; the read statements read the union | The fill transaction, the mirror pass and the eviction are untouched; the listing is true by construction (it is the cache); the count, the latest tag, the sort, the filters and the read scope apply as they are | Generic statements read a name (`package_version_listing`) whose second branch is the format's; the entries of a remote OCI repository are matched by a pattern on the path for every statement that lists |
| (d) A separate endpoint for a remote's images | The content page asks another API | Free of the read model | The page, the package details, the install snippet and the findings of a tag would each need the same second path |

**Choice:** (c). The view `oci_remote_tags` ([00067](../../../internal/meta/postgres/migrations/00067_oci_remote_tag_versions.sql)) lists an entry of a remote
repository of the format whose path is `<name>/_tags/<tag>`, kind `metadata`, whose digest has a manifest row of the name (one the upstream deleted
included since [00190](../../../internal/meta/postgres/migrations/00190_remote_gone_served.sql), Q-REPO-494). Its id is
the negative of the entry's id: a listed tag of a remote is told from a `package_versions` row by its sign, so the format's reads by version id
(`OCITagViews`, `OCITagSizes`, `OCIChildPlatforms`) find either and the id spaces never meet. `package_version_listing` is the union with
`package_versions`; the statements of the view (`PackageViewList`, `PackageViewVersions`, `PackageViewCandidates`) and the version candidates of the
findings read it. The tag counts of the findings (`VulnImageTagCounts`, `VulnImageManifests`) take the tags of the view as well.

**Rationale:** it is the only road that leaves the fill path alone and cannot disagree with the cache: a listing built from rows would have to
learn of every eviction. The read scope is the existing one: `Candidates` hands the triples (repository, image, tag) of a repository with patterns or
a restricted caller to the decision point, which decides each as for a local tag. The development agent would revisit it if the read of the view
shows in the query budget of a large cache (H-829), when a derived table kept by the fill becomes worth its cost, or when a second format has tags
that are cache entries.

**Applied in the spec:** R-OCI-036 (new), R-OCI-007, R-OCI-031, [R-UI-052](../api-and-ui.md#r-ui-052--repository-content-page), R-API-029. Code: the migration, `package_view.sql`, `oci_manifests.sql`, `vuln_image.sql`, `vuln_api.sql` (all under `internal/meta/postgres`). Tests: `TestR_OCI_036_*` in [test/integration/ociremote](../../../test/integration/ociremote).

### Q-OCI-216 · A listed tag of a remote shows the document the cache holds; its time is the fetch, its downloads are 0

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a cache is not the upstream: a tag may have moved or gone since the entry was fetched, an entry may be past its period, and a remote counts the
downloads of an artifact, not of a tag document.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The entry as stored: digest of the document, `fetched_at` as the time, an expired entry listed, an evicted entry not (chosen) | The screen says what a pull would answer from the cache | No request on a read; the same rule the remote address applies (R-REPO-029) | A tag that moved upstream shows its old digest until a request revalidates it |
| (b) Revalidate on a read of the list | Always current | Current | A GET of the API asks the upstream for every tag: unbounded fan-out on a read, against the egress and the circuit rules |
| (c) List an expired entry only while it is fresh | The period decides | Looks newer | A tag that is still served stale would vanish and reappear |
| (d) The time is the first fetch of the tag | Stable | The pushed-time semantics of a local tag | The cache keeps one entry per tag, and the first fetch is not kept; a moved tag would show a time older than its document |

**Choice:** (a). A tag is not a pre-release. **Revised on 2026-11-19 (W-24):** `downloadCount` was 0 because the counts belonged to a lead item, which a
tag entry has none of; since Q-OCI-222 a tag's downloads are the pulls of its manifest, by the tag or by its digest, counted on the manifest item the
fill entered beside the entry, and a tag is listed once one was counted or the repository is in mirror mode (Q-OCI-222, R-API-081).
**Revised on 2026-12-02 by [Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted):** a
tag the upstream deleted was not listed; it stays served, so it stays listed.

**Rationale:** (a) is what a client asking the remote address gets, and it needs no request. The development agent would revisit it if the owner wants
the tag's pulls counted (a counter on the entry), or a "checked" column from `validated_at`.

**Applied in the spec:** R-OCI-036. Tests: `TestR_OCI_036_AMovedTagShowsTheNewDigestAndNoSecondVersion`, `TestR_OCI_036_AGoneTagIsListedAndAnEvictedOneIsNot`.

### Q-OCI-221 · The size of an image index is the sum of the platforms the repository holds, partial while some are missing, not known while none is

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. That a size that is not
known is shown as not known and not as 0 B is the owner's (2026-11-19, W-24, [api-and-ui.md](../api-and-ui.md) R-API-080).

Context: the size of a tag is the image's (Q-OCI-130): an image manifest names its config and layers with their sizes, an index names its platform
manifests, whose sizes are only the documents'. A remote stores an index when a client pulls the tag and a platform's manifest when a client pulls
that platform; a pull of `linux/amd64` never fetches `linux/arm64`, nor the attestation manifests BuildKit adds with the platform
`unknown/unknown`. The index's own row was summed once, when it was written (`OCISetIndexContentSize`), over the children stored then, so it stayed
0 in a remote whose platforms arrived later: the owner's **0 B**.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The sum over the platforms held, read when the size is read; partial (marked) while some are missing, not known while none is; attestations left out of the count (chosen) | `OCITagSizes` joins the references and the child rows | Every fetched image has a size, as the owner expected under option B; the mark says it counts part of the image; the read follows every later fetch | A partial number needs its mark wherever it is shown |
| (b) Not known until every platform is held | One rule | Never a partial number | A multi-platform image pulled for one platform, the common case, never shows a size |
| (c) The sum the index's row holds, as before | No change | No read | 0 or stale in a remote: the objection |

**Choice:** (a). An image manifest's size is known as soon as the manifest is: the manifest states the sizes of its config and layers and its digest
fixes them, so the size is the image's whether the layers are held or not. An index's size is the sum of the content sizes of the platform manifests
the repository holds; `sizePartial` is true while it holds fewer than the index names; `sizeBytes` is `null` while it holds none. Children with the
platform `unknown/unknown` are left out of both counts unless the index names nothing else. The version's details carry the same as the metadata's
`size` and `sizePartial`, and each platform `stored`, with its media type and size only when it is stored; the page shows "Not fetched" for the others.

**Rationale:** what a user of a cache wants to know is how much of the image it holds and whether that is all of it. The development agent revisits
(b) if a partial size is read as the image's size despite its mark.

**Applied in the spec:** R-OCI-031, R-API-080. Code: `OCITagSizes` and `OCIChildPlatforms` in `internal/meta/postgres/queries/oci_manifests.sql`,
`imageSize` in [view.go](../../../internal/formats/oci/view.go). Tests: `TestR_OCI_031_AnIndexCountsThePlatformsTheRepositoryHolds`, `TestTheViewReadsTheTagsTheirManifestsAndThePlatformsOfAnIndex`,
`TestR_API_081_ARemoteListsATagOnceAClientFetchedItAndEveryCellIsTrue`.

### Q-OCI-222 · A pull of a tag is the download of its manifest by the tag or by its digest, and a remote lists a tag once one was counted

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. That a remote lists what was
fetched through it and its downloads count the client's fetches is the owner's (2026-11-19, W-24, option A).

Context: Docker (moby's own distribution code) `GET`s a tag; containerd and Docker with the containerd image store `HEAD` the tag and `GET` the
index by its digest; both then `GET` the platform manifest by its digest. Clients also `HEAD` a tag to check it, without a pull. A local tag's
`GET` was counted on the tag item, its `GET` by digest on the manifest item, which no version row named; a remote tag's `GET` is answered from its
metadata entry and was counted nowhere, while a `HEAD` stored the entry and listed the tag.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The fetch of a tag is a `GET` of its manifest by the tag or by its digest (`FetchDocument`): the tag item and the manifest item under the digest, which a remote's `GET` by tag counts through `ItemStore.RecordDownload`; a remote lists a tag once its manifest item has a download, or the repository is in mirror mode (chosen) | One rule for both classes and both kinds of client | One pull is one download; a platform manifest is no second; a `HEAD` is none, as R-STOR-015 says | A pull by digest counts for every tag that points at the digest; a remote tag appears a flush interval after the pull, and a tag that moved disappears until its new manifest is pulled |
| (b) Count a `HEAD` of a tag too | Every check | Lists what was checked | A check is no download; `docker pull` of a current image would count |
| (c) A counter on the cache entry | A column | Exact per tag | A write on the serve path of every tag; local tags still need the digest rule |

**Choice:** (a). `oci_remote_tags` ([00079](../../../internal/meta/postgres/migrations/00079_version_fetches.sql)) keeps an entry whose manifest item
`<name>/_manifests/<digest>` has a download, or whose repository has a mirror state. **Applied in the spec:** R-OCI-036, R-API-079, R-API-081.
Code: `recordTagFetch` in [remote_handlers.go](../../../internal/formats/oci/remote_handlers.go), the migration, `package_view.sql`. Tests:
`TestR_API_079_AGetOfARemoteTagIsADownloadOfItsManifest`, `TestR_API_081_ARemoteListsATagOnceAClientFetchedItAndEveryCellIsTrue`.

**Amended 2026-12-30:** A pull is a read by a caller who may download the image. A read of a tag's manifest by a caller who is refused
its content (`content:metadata-read` alone, Q-AUTHZ-172) is the read of a document: at the main installation it counts no download,
lists no tag and starts no background download ([Q-AUTHZ-42960](../authorization.md#q-authz-42960--a-download-is-counted-for-a-caller-who-may-download-the-item)).

### Q-OCI-223 · The platforms of an index are one list per remote repository, linux/amd64 and linux/arm64 by default

Status: **Decided by the owner on 2026-11-19** (W-25, "Option A", from three: a list of platforms per repository with
`linux/amd64, linux/arm64` as the value in the field / every platform / none ahead, as today). Where the list lives in the document,
decided by the development agent — selected from the options below; it stands until the owner objects.

Context: the owner's list is the one the mirror reads, so the mirror's default changes from every platform to these two. The mirror's
list was `oci.mirror.platforms`, a member of the mirror's object, which the settings show in mode mirror only; the background download
of a probed tag runs in mode pull-through.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `oci.platforms`, a member of the format's settings for the class remote, default `["linux/amd64", "linux/arm64"]`; `oci.mirror.platforms` is gone (chosen) | One list, read by a pass and by a background download | Shown in both modes under the format's settings; the name says what it is | A document that named `oci.mirror.platforms` is refused (pre-alpha: no alias) |
| (b) Keep `oci.mirror.platforms` and read it in both modes | No move | No changed key | A mirror's member that is in effect without a mirror; hidden in the settings of a pull-through remote |

**Choice:** (a). An empty list is every platform, as before; a single-platform image is downloaded whatever the list says. **Applied
in the spec:** R-OCI-026, Mirror discovery, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-065. Code:
[settings.go](../../../internal/formats/oci/settings.go), [settings.schema.json](../../../internal/formats/oci/settings.schema.json).

### Q-OCI-224 · The probes of the registry and the content of an image

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. That the
manifest of a tag and a HEAD by digest are probes is the owner's first decision of W-25.

Context: which requests of the distribution specification name exactly one image or file without fetching its content, and what
"that version's content" is.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Probes: `GET` and `HEAD` of the manifest of a tag, `HEAD` of a manifest by digest, `HEAD` of a blob; content: the manifest, of an index the manifests of `oci.platforms` with their attestations (Q-OCI-181), of each image its config and its layers, without layers that name foreign `urls` (chosen) | `probes()` and `ProbeContent` in [probe.go](../../../internal/formats/oci/probe.go) | The `HEAD` of a file is a probe in every format (npm's tarball, APT's package file); a pull by digest and a `GET` of a blob fetch their own content; a foreign layer is fetched by the client from its `urls` | A `docker pull` asks the tag first and starts its own pull at once: the background download overlaps it and the flights collapse the two |
| (b) Only the `GET` of a tag's manifest | Narrowest | The case of the owner's wish | A `HEAD` by tag (`crane digest`, containerd's resolve) starts nothing |

**Choice:** (a). The probe of a tag names the manifest under its digest and what the stored manifest names, so that the decision reads
what is stored without a request (Q-REPO-364); the probe of a `HEAD` by digest names the manifest. When every named file is stored, the
decision runs `ProbeContent` over the cache alone, so that a stored platform manifest's missing layer starts the download too
([repositories-and-proxy.md](../repositories-and-proxy.md#q-repo-501--stored-already-counts-what-the-stored-manifests-name) Q-REPO-501). A remote OCI
tag is listed once its background download stored the whole content (R-API-081). Through a virtual repository the walk of R-OCI-027
answers a manifest or a blob from a remote member's own handler, which tells the host of the probe with the member's request: the
member's `oci.platforms` and settings decide ([repositories-and-proxy.md](../repositories-and-proxy.md#q-repo-367--a-probe-through-a-virtual-repository-starts-the-download-at-the-member-that-serves-it) Q-REPO-367).
**Revised on 2026-12-15** by [Q-OCI-344](#q-oci-344--an-image-with-a-foreign-layer-is-refused-and-foreign-is-the-media-type): an
image with a foreign layer is refused, so its content is nothing and no layer is left out for its `urls`.
**Added on 2026-12-26** by [Q-REPO-8570](../repositories-and-proxy.md#q-repo-8570--a-read-refused-until-its-image-is-scanned-downloads-the-image): a read by tag or digest that is refused until the image is
scanned hands over the same content, as a held read and no probe.
**Applied in the spec:** [repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-065, [api-and-ui.md](../api-and-ui.md) R-API-081. Tests: `TestR_REPO_065_WhatAProbeOfTheRegistryIs`,
`TestR_OCI_026_ATagOfAnIndexNamesThePlatformsOfTheRepositorysList`, `TestR_REPO_065_TheContentOfAProbedVersion` in
[probe_test.go](../../../internal/formats/oci/probe_test.go).

### Q-OCI-220 · The refusal of a registry token names the scope, and tells a token without administrator rights why an administrator is refused

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the owner created a personal token with **All permissions of the owner** as an administrator and `docker push` answered only `denied`. The token's scope is `{"inherit": true}`, which carries the owner's repository rights without administration (R-AUTH-024); an administrator holds no repository right except through the role, so the token service granted `push` for nothing and the request ended in 401 `insufficient_scope` with the text "The registry token does not grant this operation.", which says neither what is missing nor why. Two things bound what the answer may say: the token service withholds an action for a repository that does not exist and for one the caller may not read in the same way (Q-OCI-6, R-AUTHZ-016), so nothing in the answer may depend on the repository; and a caller without a credential, or with a token the stage refuses, is answered by the challenge alone.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Name the scope the request needs, and add one sentence built from the caller's own token scope when that scope is `inherit` without `admin` (chosen) | The message reads "The registry token does not grant repository:web/app/img:push." and, for a personal or service-account token of that scope, says that it carries no administrator rights, that it therefore acts as a non-administrator also for an owner who is an administrator, and that the token needs the scope Administrator | Built from the request's own address (already in the challenge) and the caller's own token; the same text for an existing, a hidden and a missing repository; says what an administrator has to do | The sentence is shown to every such token, also to a non-administrator, for whom it is irrelevant but true |
| (b) Say which right the owner lacks on the repository | "The owner holds no deploy right on web/app" | Exact | It tells a caller without read access that the repository exists, or, by the difference to a missing one, that it does not: the leak R-AUTHZ-016 forbids |
| (c) Ask the decision point for the owner's role and say it only to an administrator | The sentence only where it applies | No noise for a non-administrator | The enforcement point would hold the decision point and rebuild a subject from the registry token; a second path to the roles for one sentence of text |
| (d) Leave the answer as it is | `denied` | No change | The case stays unexplained at the one place the user looks |

**Choice:** (a), for a refusal of a registry token on a route that needs a scope (the 401 `insufficient_scope` of the enforcement point). The message of the 403 `DENIED` of the decision point for a Quader token presented directly already names the action and the target the caller sent (R-AUTHZ-016) and is unchanged; a 404 `NAME_UNKNOWN` stays byte-identical for a hidden and a missing repository. The sentence about administrator rights is added for the types `pat` and `sat` with `inherit` and no `admin`, and for no other credential: not for an anonymous caller, not for a CI token, not for a restricted scope, not for a token that has administrator rights. **Rationale:** the facts the message uses are facts about the caller's own token and the address the caller typed, so it is safe for an authenticated principal and is the same whether the repository exists or not. The development agent would revisit (a) for (c) if the sentence confuses non-administrators, or if the answer should state the owner's role.

**Applied in the spec:** R-OCI-004 (insufficient scope). Code: `insufficientText` in [enforce.go](../../../internal/api/registry/enforce.go). Tests: `TestTheInsufficientScopeRefusalSaysMoreWithoutLeaking` in [enforce_test.go](../../../internal/api/registry/enforce_test.go); `TestTheRefusalOfATokenWithoutRightsSaysWhyAndNothingAboutTheRepository` in [refusal_test.go](../../../test/integration/registry/refusal_test.go).

### Q-OCI-23 · No exposure rules and no Bastion for the format in this phase

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Exposure()` returns nil, so an endpoint with `exposure: rules` does not serve the format; the Bastion does not serve `/v2/` (chosen; the Bastion's part superseded on 2026-11-22, below) | Both stay deferred | The phase stays the registry; exposure of tags needs a decision about tag ranges | A customer endpoint cannot hand out images yet |
| (b) Exposure by image name only | Names, no tags | A first customer case | Half a rule set that a later tag dimension would change |

**Choice:** (a).

**Rationale:** R-ARCH-008 makes a format without the adapter unservable on such endpoints, which is safe. The development agent would
revisit it when a customer endpoint needs images.

**Superseded in part on 2026-11-22.** The owner decided that a Bastion serves every format as the main installation does ("Er soll alles
liefern wie die Hauptinstanz"). A Bastion connects to the default endpoint, which serves everything a caller may read (Q-BAS-4), so the
reason above, the exposure rules of tags, never applied to it. A Bastion serves `/v2/` at its own host root, its token flow through the
main installation's token service ([bastion.md](../bastion.md#r-bas-051--the-registry-root-at-a-bastion) R-BAS-051 to R-BAS-054,
Q-BAS-165 to Q-BAS-168; built).

**Superseded on 2026-12-13.** The statement about exposure rules is superseded by
[Q-OCI-319](#q-oci-319--exposure-the-tags-are-the-versions-a-digest-is-exposed-by-what-reaches-it): R-OCI-057 is built, and an endpoint
with exposure rules serves the format.

**Applied in the spec:** [Deferred](#deferred).

### Q-OCI-24 · A storage hook cascades through the host, and a removal without a request has a system actor

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `ItemsEvent.Cascade(ctx, paths…)` removes in the transaction of the event and runs the hook again; the actor is the removal's, or the system actor `removal` when there was no request; the sweep job `oci-sweep` lives in `internal/formatdata/oci` and removes through the item store as NuGet's index job does (chosen) | One road for every removal (route, `/files/`, retention, trash purge, job) | The tags and children of a deleted manifest cannot be missed by a removal that has no request | The contract grows a field of `ItemsEvent` |
| (b) Make `PackageWriter.DeleteItems` work for the writer of an event | No new member | Smaller contract | The writer of an event is bound to no request and has no actor; the hook would re-enter its own event by a path the host does not control |
| (c) The format cascades only in its routes | Nothing to add | Simplest | A removal through `/files/`, a retention run or the purge of the trash leaves tags that point at nothing |

**Choice:** (a).

**Rationale:** A format's removal rules (a manifest takes its tags, a tag takes the manifest nobody else names) must hold for every removal, and the host is the only party that knows the transaction and the actor. The development agent would revisit it if a second format needs a cascade that depends on the order of removal.

**Applied in the spec:** [R-OCI-007](#r-oci-007--storage-layout-packages-and-the-formats-tables), [R-OCI-018](#r-oci-018--deletion); [ADR-161](../../decisions.md#adr-161--the-format-contract-gains-the-registry-root-the-upstream-handshake-head-revalidation-and-upload-sessions).

### Q-OCI-25 · A remote manifest keeps its media type in the cache entry and is entered under its digest in the fill transaction

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `remote_cache_entries.media_type` filled from the upstream `Content-Type`, and `Prepared.Aliases`: the engine enters each alias as an item for the same blob and an artifact entry in the fill transaction (chosen) | A tag fetched once serves its digest and its type with no second request; the third bullet of R-OCI-022 holds | No second fetch; the type survives replicas and restarts | Two core changes (a column, the alias step) |
| (b) Derive the media type from the manifest's `mediaType` member | No column | Small | A Docker v2 manifest may omit it; the stored type must be the one the upstream sent, or the client's digest check of a re-encoded type fails |
| (c) Fetch the digest from the upstream on its first use | No engine change | Simplest | `crane manifest …@<digest>` right after a tag pull costs a pull against Docker Hub's limit, which R-OCI-022 forbids |

**Choice:** (a).

**Rationale:** The stored bytes are the only thing the client verifies, and the type is part of what the upstream served; both must come back as fetched. The development agent would revisit it if the alias step needs more than paths derived from the document's bytes.

**Applied in the spec:** [R-OCI-022](#r-oci-022--remote-repository-manifests-by-tag-and-by-digest), [R-OCI-007](#r-oci-007--storage-layout-packages-and-the-formats-tables).

### Q-OCI-26 · Upload session calls repeat a session reference, the host decides, and a 416 carries the received count as a value

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `SessionRef{ID, Binding}` on every call; the host decides principal, binding and `deploy` on the session's target on every call and validates the target at `Start`; `Append` returns the recorded count with a 416 and appends at the received count for an offset below zero (chosen) | A session cannot be continued by a request that names another image or lost its permission; the format renders `Range` from a typed value | The checks cannot be forgotten by a format | Every call carries two values |
| (b) The id alone; the format passes the binding at `Start` only | Smaller calls | Simple | A session id from one image name continues under another; the binding check would be the format's |
| (c) Parse the range out of the 416 error text | No signature change | Smallest | A text is not a contract |

**Choice:** (a).

**Rationale:** The checks that a continued upload still belongs to the caller are security checks and belong to the one party that cannot be bypassed. The development agent would revisit it if a format needs sessions without a binding.

**Applied in the spec:** [R-OCI-011](#r-oci-011--blob-uploads-across-requests-and-replicas), [storage.md](../storage.md) R-STOR-011.

### Q-OCI-27 · A link names the source item, and the host checks it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Ingestor.Link(ctx, rq, from ItemRef, c Commit)`: the host checks that the source is a live untrashed file whose blob is served, that no finding blocks it and that the caller may read it; size and digests come from the blob row; independent of `storage.deploy_by_checksum` (chosen) | A mount, the link step of a virtual push and a tag push share one checked road | A digest alone names nothing the caller may not read | The host side is built in the contract package, with the blob store's `LinkExisting` |
| (b) `Link(sha256, size, Commit)` as first drafted | One value pair | Small | A caller could link any blob that exists; the read check on the source would be the format's |
| (c) Re-upload the bytes through the spool | No new road | Nothing to build | A mount of a 5 GiB layer would pass through the replica |

**Choice:** (a).

**Rationale:** Deploy by checksum is the one thing that lets a caller reach a blob without holding its bytes, so the proof of a right to read is the item, not the digest. The development agent would revisit it if a mount source can be a blob that no item names.

**Applied in the spec:** [R-OCI-012](#r-oci-012--cross-repository-blob-mount), [R-OCI-013](#r-oci-013--pushing-manifests-and-tags), [storage.md](../storage.md) R-STOR-008.

### Q-OCI-28 · The platform is a fact of the reference from an index to a child; a few schema rules for the port

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `oci_references.platform` (NULL for blobs), `oci_manifests.annotations_cut`, the referrers index with the digest, one reference row per target, rows kept across the trash and removed with an evicted remote metadata entry (chosen) | The platform sits where it is known; a page of referrers is read in order from the index | A child that two indexes list has two platforms, one per edge | The row of a child no longer has a platform |
| (b) `oci_manifests.platform` as first drafted | One column | Simple | The child does not know its platform, only an index does; two indexes would overwrite each other |

**Choice:** (a).

**Rationale:** A fact belongs to the row that can know it. The development agent would revisit it if a referrers answer needs the platform of a manifest that no index lists.

**Applied in the spec:** [R-OCI-007](#r-oci-007--storage-layout-packages-and-the-formats-tables), [R-OCI-014](#r-oci-014--multi-platform-images).

### Q-OCI-29 · A route declares its package parameter, and the link builder knows a bound host

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Route.PackageParam`, `EndpointFacts.Bound`, `LinkBuilder.ClientName`; the registry URL of a bound host is `<base>/v2/` (chosen) | The core knows the image name without parsing an OCI path; the token grant and the challenge name the image; a bound host's links are right | One mechanism for any format that has a package in its path | Three small members |
| (b) The core parses `/v2/` paths | No contract change | Direct | The core would know a format's path grammar, against R-ARCH-008 |

**Choice:** (a).

**Rationale:** R-ARCH-008 keeps path grammars in the format. The development agent would revisit it if a route has two packages (a mount names a source name in a query, which the format reads itself).

**Applied in the spec:** [R-OCI-001](#r-oci-001--the-format-oci-its-classes-and-the-registry-address), [R-OCI-029](#r-oci-029--bound-hosts-the-docker-engine-mirror).

### Q-OCI-30 · The deletion of a manifest is journaled, so a restore does not serve a deleted image again

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.
Superseded on 2026-12-22 by
[Q-OCI-358](#q-oci-358--an-images-files-follow-the-platforms-journal-and-a-push-is-journaled-by-the-file-it-was-about): the platform's journal names the files, and
`oci.manifest.deleted` is an audit event without an entry.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The audit event `oci.manifest.deleted` with the revocation journal flag, registered now; the table `oci_tombstones` holds the manifests the replay withheld; the replay handler is built with the deletion (chosen) | A deleted, possibly malicious image is not served after a restore | The same road as npm's unpublish; replay never deletes (R-HA-054) | A journaled event without a handler is skipped on replay until the deletion is built |
| (b) No journal for OCI | Nothing to build | Simplest | A restore resurrects every image deleted since the snapshot, malicious ones included, against R-HA-054 |
| (c) The replay deletes the restored manifest | The image is really gone | Tidy | A forged or mistaken entry would destroy data; R-HA-054 allows nothing to be deleted by a replay |

**Choice:** (a).

**Rationale:** R-HA-054 asks the journal for every change that withdraws content where a format page asks for it, and this page does; withholding is reversible and costs availability only. The development agent would revisit it if tags need a journal of their own.

**Applied in the spec:** [R-OCI-018](#r-oci-018--deletion), [R-OCI-033](#r-oci-033--oci-data-in-backups-and-restores); the row of R-HA-054 in [ha-and-helm.md](../ha-and-helm.md).

### Q-OCI-31 · The key grammar migration adds its checks directly and folds the composite names

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 00056 adds the checks in their validated form, replaces the checks of the composite names that embed the project key (principal, policy, CI mapping tier), keeps the compatibility floor at 0.1.0 and says why; the remedy for a refused key is to delete the repository (a key is immutable) (chosen) | One rule for every table; a failing key stops the step with the constraint's name | The floor stays where the harnesses migrate | The step takes a scan lock on the tables |
| (b) `NOT VALID` and `VALIDATE` in one step | Looks gentler | Familiar | In one transaction it holds the stronger lock as long as the direct form and adds nothing |
| (c) Leave the composite names on the old grammar | Fewer statements | Smaller | A project key the project table refuses could appear in a service account name |

**Choice:** (a).

**Rationale:** Pre-alpha has no installation that must survive the step, and the rule should be the same everywhere. The development agent would revisit the floor at the first stable release.

**Applied in the spec:** [R-OCI-002](#r-oci-002--keys-image-names-tags-and-digests); migration 00056.

### Q-OCI-32 · A link names its source by repository name and path, and the host resolves it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Link(rq, from SourceRef{Repo qname.Repo, Path}, c)`: the host resolves the repository by name (id, class, format), finds the item (through the members of a virtual repository, in member order), decides the read on the named repository and runs the checks of R-STOR-008 (chosen) | A cross-repository mount has a road; a virtual source resolves as a read would; nothing the caller supplies is trusted | The format needs no repository snapshot of its own | The host side grows by a resolution |
| (b) `Link(from ItemRef)` with a repository reference the format builds | The format reads the repository | Smaller host side | The id and the name of the reference can disagree, and a format could name a repository it does not hold |

**Choice:** (a).

**Rationale:** The one party that may say which repository a name is, is the host; the answer to a caller who may not read is the same as for a missing item. The development agent would revisit it if a mount needs a source that is not an item (a blob a name does not hold).

**Applied in the spec:** [R-OCI-012](#r-oci-012--cross-repository-blob-mount).

### Q-OCI-33 · A manifest the journal replay withheld is refused by the serve check from facts read with the item, and an administrator reinstates it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.
Superseded in part on 2026-12-22 by
[Q-OCI-358](#q-oci-358--an-images-files-follow-the-platforms-journal-and-a-push-is-journaled-by-the-file-it-was-about): the kind `oci_local` returns the manifest row alone; the mark, the
refused push and `quader admin oci reinstate` are gone.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The serve-facts kind `oci_local` (R-ARCH-027): the one statement of the item lookup returns the manifest row and whether a tombstone withholds the item's digest; the replay writes the mark and deletes nothing; `quader admin oci reinstate` removes it; a push of a withheld digest is refused until then (chosen) | The hottest route costs no extra query; a restore never deletes; the way back is explicit | The same shape as npm's tombstone and reinstate | A column more in the lookup statement; an admin command to build |
| (b) The serve check queries the data port on every manifest pull | No contract addition | Smaller statement | A second statement on the hottest route, against R-ARCH-027 |
| (c) The replay deletes the manifest | Nothing to serve | Simple | A forged entry destroys data, against R-HA-054 |

**Choice:** (a).

**Rationale:** A restore must neither serve a deleted image nor destroy a possibly wrong entry's target. The development agent would revisit it if withholding needs more than a digest (a tag-level withhold). The owner extended the mark to the image's blobs
([Q-OCI-278](#q-oci-278--the-blobs-of-a-withheld-image-are-withheld-with-it)).

**Applied in the spec:** [R-OCI-033](#r-oci-033--oci-data-in-backups-and-restores), [R-OCI-013](#r-oci-013--pushing-manifests-and-tags); the row of R-HA-054 in [ha-and-helm.md](../ha-and-helm.md).

### Q-OCI-34 · The rows of a remote manifest are tied to its alias item

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The hook removes a remote's manifest rows when the alias item `<name>/_manifests/<digest>` is removed; tag documents and the tags list are metadata entries and own no row (chosen) | Eviction of a cached manifest reaches a format hook, because it removes an item | No new hook for metadata eviction | The rows depend on the alias item the fill enters |
| (b) A hook for the eviction of metadata entries | The rows follow the tag document | Direct | A new contract member for one format; the tag document is not the manifest |

**Choice:** (a).

**Rationale:** An item removal already runs the format's hook; a metadata eviction does not. The development agent would revisit it if a remote keeps a manifest that has no alias item.

**Applied in the spec:** [R-OCI-007](#r-oci-007--storage-layout-packages-and-the-formats-tables), [R-OCI-022](#r-oci-022--remote-repository-manifests-by-tag-and-by-digest).

### Q-OCI-50 · A registry token names its Quader token by the SHA-256 of its secret and is verified through the token cache

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The claims name the authenticating Quader token by its ID, its type and the SHA-256 of its secret; verification asks the token cache of R-AUTH-023 with the hash, exactly as for the Quader token presented itself (chosen) | One cache, one freshness gate, one invalidation, one throttle and one rejection event for both credentials | The revocation bound of the registry token is the Quader token's by construction; a client that logs in with the Quader token fills the entry its registry tokens use, so a pull costs no extra query; a holder of the key ring needs a live token's hash to forge (H-579) | The hash travels in every registry token; it allows no guess of the secret (256 bits, R-AUTH-023) and is what the database holds |
| (b) The claims name the Quader token by its ID only; a second cache keyed by ID and a query by ID | The content R-OCI-005 first listed | Nothing but an ID in the token | A fifth auth cache with its own fill, invalidation and gate; a query per replica and cache period that the Quader token's own lookup already paid; a ring holder forges with an ID that every listing and audit event shows |
| (c) The claims name the Quader token by its ID; every request reads its row | No cache | Simplest | A database read on the hottest route, against R-AUTH-023 and R-OCI-005 |

**Choice:** (a).

**Rationale:** the registry token is the Quader token narrowed by a grant and a lifetime, so it should be checked by the same steps;
reusing the cache key makes the revocation bound and the throttle identical rather than parallel. The development agent would revisit it
if the hash of a token had to be kept from the clients that hold its registry tokens (an encrypted payload would then carry it).

**Applied in the spec:** [R-OCI-005](#r-oci-005--registry-tokens), [H-579](#h-579--a-holder-of-the-stored-secret-key-ring-can-mint-registry-tokens);
R-AUTH-022 and R-AUTH-023 in [identity-and-authentication.md](../identity-and-authentication.md); ADR-163.

### Q-OCI-51 · The token service presents the credential of a token request to the authentication stage itself

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `/v2/_token` is a route whose credential the chain does not evaluate; the token service takes the one credential of the request (the `Authorization` header of a `GET`, the password of the form of a `POST`) and hands it to the stage (`AuthenticateTokenRequest`), which applies every rule of R-AUTH-001 and of the endpoint (chosen) | One path for both request forms; the stage stays the one place that checks a credential; the handler never reads a secret, it holds an opaque value whose hash binds the registry token | The form of a `POST` needs no body read in the stage | The chain's request log records the token request as anonymous unless the composition root records the caller the token service authenticated; a rate-limit class keyed by principal takes a token request from the bucket of its address, because the chain sees it as anonymous, until the token service moves it to the caller's (Q-EP-6670) |
| (b) The chain authenticates the `GET` as every route; the handler re-reads the header to bind the token | No new stage entry point | The chain logs the caller | The handler parses a credential (against R-AUTH-001), and a `POST` on an endpoint without anonymous requests is refused before its form is read |
| (c) The stage reads the form of a `POST /v2/_token` | Everything in the chain | One authentication per request | A body read before the rate limits of step 7 and before routing |

**Choice:** (a).

**Rationale:** the token service is a credential exchange like the CI exchange (R-AUTH-001 "Exchange endpoints"), and handing the
presented value to the stage keeps the rules of the endpoint, the throttle and the metrics in one place for both request forms. A
registry token is refused there by the syntax step of a Quader token, so it cannot renew itself. The development agent would revisit it
if a client sends its credential in another field of the form.

**Applied in the spec:** [R-OCI-004](#r-oci-004--authentication-challenge-and-token-service); R-AUTH-001 in
[identity-and-authentication.md](../identity-and-authentication.md).

### Q-OCI-52 · A malformed token request answers 400 in the distribution shape and the OAuth 2.0 shape at once

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One JSON object with the error list of R-OCI-008 (code `UNSUPPORTED`, the OAuth code first in the message) and the members `error` and `error_description` of RFC 6749 §5.2 (chosen) | Every error below `/v2/` keeps the body of R-OCI-003, and a client of the OAuth form reads its member | Both readers find what they parse; no client breaks on an unknown member | Two encodings of one refusal |
| (b) The error list of R-OCI-008 only | One shape below `/v2/` | Uniform | The codes `invalid_request` and `unsupported_grant_type` that R-OCI-004 names have no place |
| (c) The OAuth 2.0 body only | The form's own standard | RFC conformant | Breaks R-OCI-003 for one route |

**Choice:** (a).

**Rationale:** the token endpoint speaks two protocols; a body that satisfies both costs one member more. containerd falls back to a `GET`
on a 400 whatever the body says, so the body is read by people and tools. The development agent would revisit it if a client refuses an
object that carries both.

**Applied in the spec:** [R-OCI-004](#r-oci-004--authentication-challenge-and-token-service).

### Q-OCI-53 · `auth.registry_token.denied` is an access event deduplicated per client address, endpoint, reason and credential

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An asynchronous event per 401 of the token service with the endpoint in the event's column, deduplicated per replica, client address, endpoint, reason and form of the credential within `audit.token_rejection_dedup_window`; a rejected credential counts in the failed-credential throttle (chosen) | A client that loops on a wrong password writes one event and one summary per window and replica | Bounded volume whatever the request rate (at most three reasons times five forms per address and endpoint); a summary never folds an `invalid_token` or a `principal_disabled` under a harmless `credentials_required`, and a disabled owner's attempts, which write no `token.rejected`, keep a trail of their own | Up to n first events per window and key with n replicas (R-OPS-015) |
| (a') The same, keyed on the client address only | One key per address | Fewest rows | The first event's reason and form stand for the whole window: stuffing after a harmless refusal is hidden |
| (b) One event per refusal | Every attempt recorded | Complete | An anonymous caller fills the audit table at the throttle's rate |
| (c) A log record only, as `auth.credential.rejected` | No row | No volume | A login loop of a registry client leaves no trace in the trail |

**Choice:** (a).

**Rationale:** the deduplication of R-OPS-015 already bounds the token rejections; the token service's refusals are the same kind of
signal, and the key must keep apart what an investigation tells apart. The development agent would revisit it if the per-replica
summaries turn out too coarse for an investigation.

**Applied in the spec:** [R-OCI-034](#r-oci-034--audit-events-and-metrics); R-AUTH-041 in
[identity-and-authentication.md](../identity-and-authentication.md); R-OPS-015 in [operations-and-observability.md](../operations-and-observability.md).

### Q-OCI-54 · The key ID stands before the claims in the payload, so the MAC is checked before anything is parsed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) payload = `1:<key id>:<claims as JSON>`; the MAC covers `qdr_rgt_` + base64url(payload) as received (chosen) | The verifier reads the version and the key ID by two cuts, checks the MAC with the named key and parses the JSON only when it is authentic | No parser runs on forged input; no canonical form of the claims is needed | A form of its own instead of a JWT |
| (b) The key ID inside the JSON | One encoding | Plain | The JSON of every forged token is parsed before its MAC is known |
| (c) Every key of the ring is tried | No key ID | Simple | A forged token costs one MAC per key; an error cannot say which key |
| (d) A JWT (JWS compact) | A known format | Libraries | Header-driven algorithm choice and the JWS pitfalls for a token only Quader reads |

**Choice:** (a).

**Rationale:** authenticate before parse is the cheapest defence against crafted input on the hottest route. The development agent would
revisit it if another party had to verify registry tokens.

**Applied in the spec:** [R-OCI-005](#r-oci-005--registry-tokens).

### Q-OCI-55 · The grant asks the decision point as a question with the image name as the package

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Per scope entry and action, the listing form of the decision (`PathsAllowed`) on the request's index with the image name as the package and the request kind of the action (read: metadata; deploy and delete: write); no audit event (chosen) | The coarse check of R-OCI-006, with the token scope, the endpoint ceiling and the anonymous switch | No `authz.denied` for an action the client merely asked for; anonymous callers are decided like any other | Read is asked on metadata, so a holder of `content:metadata-read` alone gets `pull` and is refused per artifact request |
| (b) `DecideOn` per entry | The request's decision | Exact | Writes `authz.denied` for every scope a client asks for and is not granted |
| (c) The check API of R-AUTHZ-023 (`CheckOn`) | A question without audit | Built for it | Refuses an anonymous subject, so anonymous tokens would grant nothing |

**Choice:** (a).

**Rationale:** a grant is a ceiling that must not be stricter than the request's own decision (Q-OCI-6), and a question must not be
audited as a refusal. The development agent would revisit it if the decision point gains a question form for one coordinate.

**Applied in the spec:** [R-OCI-006](#r-oci-006--permissions-per-operation).

### Q-OCI-56 · One enforcement point in front of /v2/ checks a registry token's grant and fails closed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `registry.Enforcer` is the only way to mount below `/v2/`: `Mount(router, pattern, handler, routes...)` registers the routes a handler serves (kind, coarse-check action, an example request) and puts the handler behind the check in one call; the start-up route-table check admits exactly the patterns mounted through it; the route of a request is the dispatcher's own match (`dispatch.Dispatcher.RegistryTarget`, as the stage shares `APIKeyRoute`); a registry token on a route without an entry, on an address the match cannot read, or on a route whose action has no token action answers 401 `insufficient_scope` with the code `oci_insufficient_scope`; exactly one version check, `GET` or `HEAD` of `/v2/`, which passes on `/v2/` only; `registrytest.Walk` proves it through the endpoint's whole handler with real registry tokens (chosen) | One place decides the ceiling for every route, before any handler, and nothing below `/v2/` can be mounted around it | A route that forgets its entry is refused instead of handing the registry token its Quader token's full power; a handler mounted around the enforcer stops the start-up; one match cannot disagree with itself; the walk sees what a client sees: the stage, the conversion and the enforcer | The registry root mounts through an API of the registry package rather than the router directly |
| (a') The same with a separate `Register` and `Wrap` and a resolver of the caller's choice | Fewer constraints on the mount | Flexible | A handler that is registered but not wrapped, or wrapped with a second matcher that disagrees with the dispatcher, defeats the check; the walk cannot tell |
| (b) Each route calls `Allows` itself | The check where the route is | No table | A route that forgets the call grants everything the Quader token may do; the catalog, the tags list, the upload sessions and the mount's source are each a place to forget it |
| (c) The grant in `authz.Subject`, decided by the decision point | No new component | The decision point sees everything | A missing scope becomes 403 instead of the 401 `insufficient_scope` clients act on; `authz.denied` for every scope a client did not ask for; the catalog's per-name filtering would have to know the grant |

**Choice:** (a).

**Rationale:** the grant is a ceiling the decision point does not see, so it needs its own single point of enforcement, which must
fail closed for what it does not know and must not be avoidable by the way a handler is mounted. The cache view is granted under the
base repository because the dispatcher decides and serves it on the remote repository itself. `registrytest.Walk` checks that the
registered names are exactly the format's routes and the three core routes, that every `/v2/` pattern of the router was mounted
through the enforcer, that the dispatcher matches each example to its own route, that a real empty-grant token is refused on every
route but the version check, and, per repository route, that every token action but the route's is refused and exactly the route's
passes. The development agent would revisit it if a route below `/v2/` needs a ceiling the table cannot express (more than one image
name per request besides the mount's source, which `Enforcer.Also` checks action by action).

**Applied in the spec:** [R-OCI-005](#r-oci-005--registry-tokens); R-ARCH-005 in [architecture.md](../architecture.md); ADR-163.

### Q-OCI-57 · The password of the OAuth 2.0 form is a Basic presentation and follows `auth.clients.basic.enabled`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The form's password counts as Basic: with `auth.clients.basic.enabled: false` the token service refuses it, as it refuses a `GET` with `Basic` (chosen) | One switch for every presentation of a token as a password | The switch means what it says; an operator who turned Basic off for a reason does not find a second road | No registry client gets a token with Basic off (Docker and Podman send Basic on `GET`, containerd posts the form and falls back to Basic) |
| (b) The form is exempt from the switch | The form is a credential of its own | containerd works with Basic off | Docker and Podman still fail; a switch with an exception nobody expects |
| (c) The token service ignores the switch altogether | The registry always works | Every client works | The switch no longer turns off Basic presentation everywhere (IAM-036) |

**Choice:** (a).

**Rationale:** exempting only the form would make one client work and leave the two most common ones broken, at the price of a switch
that no longer covers every password presentation. The registry clients are named in the switch's description, the configuration
reference and the Basic switch of R-AUTH-033. The development agent would revisit it if an installation needs the registry with Basic
off (a client that presents the Quader token as `Bearer` at the token service, which the stage accepts, would be the road).

**Applied in the spec:** [R-OCI-004](#r-oci-004--authentication-challenge-and-token-service); the Basic switch of R-AUTH-033 in
[identity-and-authentication.md](../identity-and-authentication.md).

### Q-OCI-60 · A manifest is read by a strict reader that refuses what two readers could interpret differently

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A reader of its own over the JSON tokens: every object key once, a key that differs from a known key only in case refused, valid UTF-8, one value, sizes as plain integers, `data` verified against size and digest, unknown fields ignored (chosen) | The manifest is understood exactly one way | Clients decode with the standard decoder, which keeps the last of two equal keys and matches `Layers` to `layers`; a registry that reads such a document one way and a client another stores what the client then misreads (a digest-pinned policy check sees one manifest, the runtime pulls another) | A few documents the standard decoder accepts are refused; no supported producer writes them |
| (b) The standard decoder into structs | `encoding/json` after the depth scan | Least code | The differences above; the last duplicate wins silently |
| (c) (a) and refuse unknown fields | Closed schema | Strictest | The image specification is extensible, and a future field would break every push |

**Choice:** (a). Unknown fields are stored with the bytes (the manifest is stored as received) and ignored by the registry.

**Rationale:** the registry's reading of a manifest decides the rows that referrers, deletion and the sweep trust, and clients read the same bytes with other code. Refusing the ambiguous cases costs nothing a producer does. The development agent would revisit it if a supported producer emits a duplicate or a differently cased key.

**Applied in the spec:** [R-OCI-013](#r-oci-013--pushing-manifests-and-tags) step 3, [R-OCI-020](#r-oci-020--limits-for-untrusted-content). Code: `internal/formats/oci/manifest`.
**Extended on 2026-12-23** by [Q-OCI-366](#q-oci-366--a-manifest-that-names-one-digest-with-two-sizes-is-refused): one digest has one size.

### Q-OCI-61 · A push is checked before it is stored and again in the commit transaction, on rows held against a removal

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The references are checked before the commit, and in the hook under the package row lock with `FOR SHARE` on the named items; a new manifest commits as the tag item (lead) with the manifest item (companion), a stored one is linked (chosen) | A refused push stores nothing, and a blob cannot go between the check and the row | One round trip answers the common refusal before any object is written; the second check closes the race with a removal | Two queries per push, each over at most 10,000 paths |
| (b) Before the commit only | One check | A deletion between the check and the commit leaves a manifest that names a missing blob | The registry then serves an image that cannot be pulled |
| (c) In the hook only | One check, under the lock | The check is exact | The body is spooled and the object written before the client hears that a layer is missing |

**Choice:** (a).

**Rationale:** `FOR SHARE` on the item rows makes the removal of a named blob wait for the push's transaction; the hook takes the package row (`EnsureLocked`) before it locks the items it names. The order of all locks of a push is not one order: the item store has locked the item of the path first (the tag item of a push by tag, the manifest item of a push by digest), then the hook takes the package row, then the companion manifest item and the named items. A removal that takes the package row first and the item after it (the tag delete, the sweep) inverts the order against a push of the same tag, and a tag push and a digest push of the same new manifest invert it against each other; the database breaks such a cycle (40P01) and the transaction runner retries the loser (R-OCI-018). A removal must take the package row before it deletes the items a manifest names and read the references again after it has the lock. The development agent would revisit it if the second query shows in the latency of pushes of large indexes, or if retries of a cycle show in the metrics.

**Applied in the spec:** [R-OCI-013](#r-oci-013--pushing-manifests-and-tags) steps 4 and 8.

### Q-OCI-62 · The `ETag` of a manifest or a blob is the digest in quotes; the item store compares the hex

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The response carries `"sha256:<hex>"` (the spelling of R-OCI-008) and the conditional headers of the request are translated to the item store's `"<hex>"` before it evaluates them (chosen) | `Docker-Content-Digest` and `ETag` say the same | A client that sends back what it was given gets `304`; the item store stays as it is for every format | A copy of the request's headers when a validator of the registry's form is present |
| (b) Leave the item store's `"<hex>"` | No translation | Nothing to build | The documented `ETag` is wrong and a client's `If-None-Match` of the documented form never matches |
| (c) A second conditional evaluation in the format | The format answers `304` itself | Independent of the store | It skips the serve check and the download statistics |

**Choice:** (a).

**Rationale:** the validator is a presentation of the digest; translating at the boundary keeps one conditional and range implementation. The development agent would revisit it if the item store's `ETag` moves to the digest's own spelling.

**Applied in the spec:** [R-OCI-008](#r-oci-008--error-codes-and-response-headers).

### Q-OCI-63 · The first push of a name creates its package row and counts as its first version

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-164](../../decisions.md#adr-164--the-oci-push-path-is-one-transaction-with-its-reference-check-under-row-locks-and-the-formats-data-port-reads-items).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The first manifest that reaches a name, by digest or by tag, creates the package row, claims the name and runs the shadowing check while the name holds no live version; a tag is the only thing that makes a version; a moved tag is a change by an owner or a writer and never a claim (chosen) | The ownership rule and the shadowing check see the name when it first appears | The children of a multi-platform image are pushed by digest before any tag exists; without this the name would be unprotected until the tag | A push by digest to an unclaimed name claims it for the pusher, as the first tag would have |
| (b) Only a tag push creates the package | A package always has a version | Package rows without versions do not exist | The children of an image would be written to a name nobody owns, and a second pusher could claim it with the tag |
| (c) The ownership rule and the check run on tag pushes only | Fewer checks | Fewer calls | A push by digest is a write to the name |

**Choice:** (a). The shadowing check runs once while the name has no live version; a commit that finds the push to be the first after the check was skipped asks the client to try again, as NuGet's does.

**Rationale:** a name is protected from the first byte that is stored under it. The development agent would revisit it if package rows without versions show up as noise on the package screens.

**Applied in the spec:** [R-OCI-006](#r-oci-006--permissions-per-operation), [R-OCI-013](#r-oci-013--pushing-manifests-and-tags).

### Q-OCI-64 · The tag order ranks a release above its variants above its pre-releases

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Of Q-OCI-17 (a): equal numbers rank the release (no suffix) first, then a suffix that marks no pre-release (a variant such as `alpine`), then a pre-release, and within a rank by the bytes of the suffix; two different tags never compare equal (chosen) | `1.29.3`, `1.29.3-perl`, `1.29.3-alpine`, `1.29.3-rc1` | A variant of a release is newer than the release candidates before it; a total order, as the view contract asks | The relation of a variant to a later pre-release of the next version is by number first, as a reader expects |
| (b) Suffix bytes only | `-alpine` before `-rc1` by accident | Simplest | A pre-release above a variant of the final release |

**Choice:** (a). The package `internal/formats/oci/tagorder` is the one implementation; the package view's `Compare` uses it and the mirror's tag selection will.

**Rationale:** Q-OCI-17 leaves the rank of the suffixes open. The development agent would revisit it if mirrors of the owner's images keep the wrong tags.

**Applied in the spec:** [R-OCI-031](#r-oci-031--package-screens).

### Q-OCI-65 · The version publish and the overwrite of a tag are the events of the item commit

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The commit of the tag item records `artifact.deployed` with `overwritten` (true for a moved tag) and the write decisions `deploy` and `overwrite` are recorded in the same transaction (chosen) | The events the item store writes for every format | A tag move is visible to the audit as an overwrite with the digest it moved to; no event of the format's own to keep in step | The event names an artifact, not a package version |
| (b) A `package.published` event from the data port, as NuGet writes | The event of the other formats | One vocabulary for versions | A tag is mutable and has no immutable version identity; NuGet's event belongs to an immutable number |

**Choice:** (a).

**Rationale:** a tag is a pointer, and the event that records the pointer moving is the overwrite of its item. The development agent would revisit it if the audit screens need the package and version of a push.

**Applied in the spec:** [R-OCI-013](#r-oci-013--pushing-manifests-and-tags), [R-OCI-034](#r-oci-034--audit-events-and-metrics).

### Q-OCI-70 · The referrers answer pages by the last digest and reports a cut annotation set in a header

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The `Link` of a longer list carries `last=<digest>` (the digest the page ended at) next to the `artifactType` filter; an answer whose descriptors include a manifest whose annotations were cut at 64 KiB carries `Quader-Annotations-Cut: true` (chosen) | The cursor is the index order of R-OCI-007; the cut is told in a header | No state, no token to sign; a client follows the `Link` as it is; the cut is visible without changing a descriptor | A header that is Quader's own |
| (b) An opaque, signed cursor | The page position hides behind a token | A format may change its order | A key and a lifetime for a cursor that is a digest anyway |
| (c) Report the cut as an annotation of the descriptor | In the document | One place | Changes what the manifest says about itself and breaks a client that compares annotations |

**Choice:** (a).

**Rationale:** R-OCI-007 keeps the annotations a referrers answer needs and records the cut; the answer has to tell a client that what it reads is cut, and a header does so without touching the descriptors. The development agent would revisit it if the distribution specification adds a way to report a truncated descriptor.

**Applied in the spec:** R-OCI-016.

### Q-OCI-71 · The sweep removes one blob item per transaction, under the lock of the name's package, and reads the references again

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The job scans a repository in path order for blob items older than the grace that no manifest of the name references and no unfinished upload session holds the digest of; it removes each in a transaction of its own that first locks the package row of the image name, reads the references and the sessions again, and removes through the item store, so the storage hook runs (chosen) | A push that commits a reference while the sweep waits for the lock keeps its blob | The sweep and a push meet at the one lock every writer of the name takes; a removal is audited and refused like any other | One transaction per blob |
| (b) One statement deletes every candidate | Fast | Simple | No lock, no hook, no audit event: a manifest that commits between the scan and the delete loses its layer |
| (c) The sweep collects the blob objects itself | No item removal | Skips the item store | A second road to the blob store, against R-STOR-024 |

**Choice:** (a). The scan reads `items` by the parent path `…/_blobs`; it has no index of its own because the job runs once an hour and the grace bounds what it finds.

**Rationale:** the grace of R-OCI-019 keeps the blobs of a push whose manifest has not arrived yet, measured from the item's creation. The
lock and the second read close the window between a manifest's validation and its commit: for a name that has a package row the sweep
takes the same row a push takes first, and for a name that holds only blobs (no package row, and none is made for it) the rows of the
blobs arbitrate, because a push holds them `FOR SHARE` until its own rows are written and the hook of the removal reads the references the
push committed. What the grace does **not** protect is a blob that was created long ago, stayed unreferenced, and is reused: a client that
finds it with `HEAD`, or uploads the same bytes again (an identical commit changes no row), can see it swept before its manifest arrives;
the push then answers `MANIFEST_BLOB_UNKNOWN` and the client uploads again ([H-643](../../security/oci-content.md#h-643--a-blob-reused-after-the-grace-can-be-swept-before-its-manifest-arrives)). The development agent would revisit the scan with an index when a repository holds so many blob items that the hourly scan costs more than the job queue's lease, and the grace when a client is found that reuses blobs that late.

**Amended on 2026-12-22 (package SHARED-LAYER): a name that holds a manifest without its row is left whole.** Both phases read from the rows
what an image names. A lost row therefore turned the sweep into lost bytes: an image deleted twice lost its row with the purge of one
deletion, the restore of the other one brought it back, and the next run took its layers for good. That cause is fixed
([Q-OLL-81](ollama.md#q-oll-81--a-model-in-the-trash-can-refuses-no-deletion-into-it-and-keeps-its-rows-to-the-last-purge)); the next one, whatever
it is, must not cost data either.

| Option | For | Against |
|---|---|---|
| (a) The sweep leaves the name and says so (chosen) | Holds for every cause, known or not; asked in the transaction that removes, under the lock every writer and remover of a row takes first, so nothing changes between the answer and the removal | The name's loose layers stay until the image is pushed again or purged ([H-4735](../../security/oci-content.md#h-4735--a-manifest-without-its-row-waits-for-a-person)) |
| (b) A count by hand before a rollout | Nothing to build | Holds once, for one fault |
| (c) The run reads the stored manifest and writes its row | Heals | The parser is the format's, the sweep its data port's, which may not import it: a new hook through the composition root. Built beside (a): [Q-OCI-362](#q-oci-362--the-sweep-writes-the-row-a-stored-manifest-lost) |

- **What counts:** a file under `<name>/_manifests` whose digest has no row in `oci_manifests`. Before a layer goes, one in the trash can counts
  too: its restore brings back the manifest, not the layers. The first phase asks for live ones only: the images of an index without its row
  look untagged, those of an index in the trash can lie there with it.
- **What it says:** one line at `warn` per name and run with the repository, the name, the number of manifests and what helps, and one entry of
  `held` per repository. No metric: `quader_oci_sweep_blobs_removed_total` counts what went. The scrub (R-STOR-027) reads bytes, not rows.
- **A push writes the row.** The advice was wrong before: a push of bytes that are stored is an identical commit, which runs no hook, so it
  answered 201 and the image stayed `MANIFEST_UNKNOWN`. `recordStored` of
  [handlers_manifest.go](../../../internal/formats/oci/handlers_manifest.go) writes the row beside it, by tag and by digest
  (`TestR_OCI_007_APushWritesTheRowAStoredManifestLost`, unit).
- **Cost** [V, PostgreSQL 18, 860,000 items, 100,000 of them in the trash can]: 0.1 ms for a name of 20 manifests, 7 ms where the trash can is
  asked too (before [Q-STOR-860](../storage.md#q-stor-860--the-index-of-the-trash-can-begins-with-the-repository-and-the-path)), 27 to 31 ms for a name of 20,000. Once per name that has something to remove, not per layer.

**Applied in the spec:** R-OCI-019.

### Q-OCI-73 · Every removal path refuses what would leave a dangling reference, and the refusal is `409 DENIED`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The hook `OnItemsRemoved` holds the rules (a manifest an index of the name lists, and a blob a manifest references, are refused with a conflict unless the same removal takes the referencing manifest too; a removed manifest takes its tags, its referrers that no index lists, and the children no other manifest and no tag names; it writes `oci.manifest.deleted` per manifest); the routes check authorization, existence and ownership and let the hook decide; the registry maps a conflict to `409` `DENIED` (chosen) | One rule for the protocol, `/files/`, the items API, a retention run and the sweep | A removal through any path keeps the graph whole | A bulk removal of a subtree must be ordered by the item store only by the hook's own set of paths |
| (b) The routes check the references | Simple | Routes only | A raw delete leaves a dangling reference |
| (c) Cascade the referrers that an index lists as well | Tidier | Fewer leftovers | A deletion of a subject would delete a manifest an index still names |

**Choice:** (a). The item store tells the hook whether a referencing manifest belongs to the same removal (`ItemsEvent.InScope`): a delete of a whole image name reaches the hook in events of at most 5,000 files, or in the batches of the job above `storage.delete.max_sync_items`, and the blobs of a name sort before its manifests, so the hook would otherwise refuse the delete of a name with more than 5,000 files. A job commits its batches one by one, so the hook removes a blob **together with** the manifests of the same delete that reference it, in the transaction of the blob (and an index with the child it lists), through the cascade: a batch that is refused or a job that is cancelled afterwards leaves no manifest over a removed blob. A manifest outside the delete (pushed after it was authorized) refuses the blob, and the batch fails whole. The refusal carries the code `oci_referenced`, which the sweep alone treats as "kept". A referrer that an index lists stays (its subject is gone, which a manifest may allow); the trash can does not exist yet, so an event with the reason `trash` keeps the rows and cascades nothing but still refuses; the deletion of a blob changes no row of the format and raises no revision.

**Rationale:** the protocol's deletes and Quader's item store meet in one hook (Q-OCI-11, Q-OCI-24). The development agent would revisit the referrers rule if a client needs a subject's deletion to take every referrer.

**Applied in the spec:** R-OCI-018.

### Q-OCI-74 · The setup snippets log in to the image prefix, and the Kubernetes pull secret is a snippet of the Docker client

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-168](../../decisions.md#adr-168--the-oci-data-port-reads-and-removes-for-the-deletion-the-sweep-and-the-replay).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `docker login` and `podman login` name `<host>/<projectKey>/<repoKey>` (`SetupData.ImagePrefix`), the token is read from standard input, a reader without a credential gets the interactive login, and the Kubernetes pull secret (`kubectl create secret generic --type=kubernetes.io/dockerconfigjson`, the file on standard input) is a configure snippet of the Docker client with the same prefix as its server (chosen) | One spelling for the login, the pull and the push | No template function and no new `SetupData` field; Kubernetes matches a secret to the images below its server | The login names a path, which Docker keys by host |
| (b) A new `SetupData.Host` | The login names the host only | Exact | A contract change for one format, after ADR-161 |
| (c) A third client `kubernetes` | Its own tab | Clear | No client of the registry; the e2e suite pins only two |

**Choice:** (a). The tested majors are those of the e2e suite (R-OCI-035); until it pins them the descriptor names Docker 28 and Podman 5.

**Rationale:** the snippets are rendered over `SetupData` only, which has no host field. The development agent would revisit it with the first user who finds the path in the login confusing.

**Applied in the spec:** R-OCI-030.

### Q-OCI-75 · The store's catalog page lists the image names that hold a manifest, per repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-168](../../decisions.md#adr-168--the-oci-data-port-reads-and-removes-for-the-deletion-the-sweep-and-the-replay).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Store.CatalogNames(repo, after, limit)` returns the distinct names of the repository's manifest rows in byte order; the registry root merges the pages of the repositories the caller may read and decides each name (chosen) | A page is one index range | The rows exist for local repositories and for the cache of a remote one (R-OCI-007); no join with items | A name that only holds blobs, or only a tag document, is not listed |
| (b) Names from the packages table | Generic | Versions only | A manifest without a tag is not a version, so an untagged image would vanish |

**Choice:** (a).

**Rationale:** R-OCI-017 lists the names of images that can be pulled; a pullable image is a manifest. The development agent would revisit it if a name should appear before its first manifest.

**Applied in the spec:** R-OCI-017.

### Q-OCI-76 · A delete is decided by the path of every item it removes, and a delete by digest is refused when its cascade would take an item the caller may not delete

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The routes decide the item they remove by its package, version and **path**; the cascade of the hook is held to the grants of the caller by the host: every path a hook cascades to is decided for `delete` with the listing-form check `Host.PathsAllowed` (one evaluation per path, no audit event), at every depth, and the first refusal refuses the whole removal (403, rolled back); the same guard covers a delete through `/files/`; the tags list and the referrers answer decide their entries in one batch and leave out the ones the caller may not read, and a Link names the last entry **listed**, never a hidden one (chosen) | The registry route is as strict as `/files/`, and the check and the cascade are one list that cannot drift apart | A grant scoped by path (`**/_tags/keep`) holds on every road; nothing is removed or shown that the caller could not remove or read by another road; the audit trail gets no event per hidden entry | A cascade that reaches a path the grant excludes refuses a delete that the caller named innocently; a delete job and a retention run have no subject and cascade unchecked |
| (b) Decide the name only | The cascade is the hook's | Cheap | The registry route bypasses a path-scoped grant that `/files/` honours |
| (c) Let the delete by digest remove the excluded items and document it | Simpler | No refusal | A caller removes what its grant withholds |

**Choice:** (a). The decisions of a list are made in batches with the path of each entry; an entry the caller may not read is left out. The page is filled by reading on until `n` readable entries are found; a request that cannot find one within 10,000 tags (4,000 referrers) is refused with `400 UNSUPPORTED`, because the only cursor left would name a hidden entry (an opaque, sealed cursor needs a key derivation from the key ring and a new Host method: disproportionate for this case, [H-645](#h-645--a-list-with-more-than-10000-consecutive-tags-or-names-the-caller-may-not-read-is-refused)). The guard is installed by the request: the writer of `Host.Write` for the registry routes, and the files service for `/files/`.

**Rationale:** a grant is a statement about paths (R-AUTHZ-005); the protocol and `/files/` reach the same items, and a cascade removes items the caller never named. The audited decision writes one `authz.denied` event per hidden entry (its dedup key includes the path), up to 1,000 per page; the listing form writes none, so the audit volume and the latency of a page are both bounded. The development agent would revisit the refusal of an unpageable list when a deployment has more than 10,000 consecutive hidden tags, and the unguarded cascade of jobs when a retention run is given a subject.

**Applied in the spec:** R-OCI-006, R-OCI-015, R-OCI-016, R-OCI-018.

### Q-OCI-80 · The token cache is read after the challenge, and a rejected cached token is replaced once

Status: **Superseded by [Q-OCI-82](#q-oci-82--the-engine-asks-the-format-before-a-request-with-the-last-challenge-so-only-the-first-request-of-a-replica-is-challenged)** (decided by the development agent; it stands until the owner objects). The text below is what was decided first.

Context: the key of a token is the scope the format reads from the registry's challenge (`repository:<name>:pull`); the realm and the
service come from the same challenge. The contract (`Authenticator.TokenRequest`) therefore names the key only after a `401`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Ask the format after the `401`, look the key up, retry with the cached token without a request to the token service; a cached token that the retry shows rejected is dropped and one fresh handshake runs (chosen) | Every request to a registry that wants a token costs one challenged request | The contract stays as WP0 froze it; the engine guesses no scope; no token of another scope is sent | One extra request to the registry per request; the registry counts a `401` |
| (b) The engine remembers the key of the last handshake per repository and sends that token first | The first request carries a token | No challenged request when the guess is right | The guess is wrong for every image but the last; a token of another scope goes to the registry; the engine would have to know what a scope is |
| (c) A contract member that names the key before the request | The format derives the key from the path | No challenged request | The realm and service still come from a challenge, so the token request cannot be built without one |

**Choice:** (a).

**Rationale:** the acceptance criterion of R-OCI-021 is that a second pull within the token's lifetime sends no token request, which (a)
meets; the challenged request is a bodiless `401` that no registry counts against a pull quota. The development agent would revisit it if a
registry rates unauthenticated requests.

**Applied in the spec:** [R-OCI-021](#r-oci-021--remote-repository-upstream-and-its-token-handshake). Code: `Engine.token` and
`Engine.authenticate` in [authenticator.go](../../../internal/proxy/authenticator.go).

### Q-OCI-81 · A HEAD that is not a 2xx is the engine's answer, and a 2xx that is not unchanged is a GET

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `Revalidator.Unchanged` reads the answer of the format's revalidation request. The contract says the engine reads a status that
is not 2xx itself.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A 2xx goes to `Unchanged`: true renews the freshness, false fetches with the engine's `GET`; any other status follows the rules of a conditional `GET` (`404` and `410` mark the document gone, `429` and `5xx` serve the stored copy and count toward the circuit, a `401` runs the handshake first) (chosen) | One status table for both requests | The format reads only what it understands; a `HEAD` is never treated differently from a `GET` for failures | A `404` to the `HEAD` is final, without a confirming `GET` |
| (b) A `HEAD` that is not 2xx falls back to the `GET` | The `GET` decides | A proxy that answers `HEAD` badly cannot break a pull | A tag that is gone costs a `GET` that counts against the pull limit, which the `HEAD` exists to avoid |

**Choice:** (a). The renewal is recorded with the `HEAD`'s status in the `Cache-Status` (`fwd=stale; fwd-status=200`).

**Rationale:** a registry that answers `HEAD` and `GET` differently for the same URL violates the distribution specification. The
development agent would revisit it if Docker Hub or another well-known registry does.

**Applied in the spec:** [R-OCI-022](#r-oci-022--remote-repository-manifests-by-tag-and-by-digest). Code: `fetcher.revalidate` in
[revalidate.go](../../../internal/proxy/revalidate.go).

### Q-OCI-82 · The engine asks the format before a request with the last challenge, so only the first request of a replica is challenged

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Supersedes [Q-OCI-80](#q-oci-80--the-token-cache-is-read-after-the-challenge-and-a-rejected-cached-token-is-replaced-once).

Context: Q-OCI-80 read the token cache only after a `401` had named the key, so every request to a registry went out without a token,
was challenged and was sent again. The architecture review of the first build (a separate agent) showed what that costs, and that the
contract allows better: `TokenRequest` receives the request (`orig`) and a challenge, and the realm and the service of a challenge do
not depend on the request.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Ask after the `401` only (Q-OCI-80) | Every request is challenged once | The contract as WP0 froze it; nothing remembered | About twice the requests to the registry (below); the repository's long-lived credential goes to the registry on every challenged request; half of `quader_remote_upstream_requests_total` for a registry remote is `401`; an overall abuse limit per address that counts every request, `401` included, is met sooner |
| (b) Remember the last challenge per repository and configuration version; before a request call `TokenRequest(orig, p, rememberedChallenge)`, attach a token the replica holds under the key it returns, else fetch one first; a rejected pre-emptive token falls into the handshake of the `401`'s own challenge; any failure of the pre-emptive step sends the request without a token (chosen) | Only the first request of a replica and configuration version is challenged | No signature change; the existing fallback loop covers a stale challenge; the credential goes to the registry once | The contract needs one binding sentence: the format takes the scope from `orig` and `p`, and only the realm and the service from the challenge; a token is fetched for a request the registry might have served anonymously |
| (c) Use only tokens that are already cached, never fetch one pre-emptively | A cache hit saves the challenge | Simpler | Saves nothing on a cold pull of a new image: every layer of it is a new scope |

Cost for Docker Hub (a token lives 300 s, the engine uses it for 290 s; counted, not measured):

| Case | (a) | (b) |
|---|---|---|
| Cold pull of a new image (an index, a platform manifest, a config and 7 layers) | 2 × 10 requests to the registry and 1 token request: 21 | 10 and 1: 11 (one more for the first request of the replica) |
| One tag revalidated by `HEAD` every 300 s, its token expired | `HEAD` 401, token request, `HEAD` 200: 3 | token request, `HEAD`: 2 |
| Further tags of the same image within 290 s | 2 each | 1 each |

**Choice:** (b). The binding contract sentence is on `formats.Authenticator` and in R-ARCH-008: the format takes the scope (and so the
key) from `orig` and `p`, and only the realm and the service from the challenge. A format that reads the scope from the challenge is
wrong, because the remembered challenge belongs to an earlier request.

**Rationale:** the challenged request is the cost of a design that learns the scope from the answer, and the contract does not need
that. The remembered challenge is a hint and never the answer: a registry that moves its token service refuses the first pre-emptive
token, and the `401`'s own challenge is followed (one handshake, a different key) and remembered once its token is accepted; a token
service that is gone fails the pre-emptive step, which forgets the challenge and sends the request without a token, so the `401` runs
the normal handshake. A challenge is remembered only from the upstream's origin (not from a redirect target such as a blob host) and
only after the token it led to was accepted, and only a request to the origin is sent with a pre-emptive token. It is kept per
configuration version (a changed URL or credential asks again), for 5 minutes, and is bounded at 8 KiB; 5 minutes bound what a wrong
remembered challenge can cost even if everything else fails, and a registry that is used keeps relearning it. A `401` that stands (a refused fresh token with the same key) forgets the remembered challenge too, which only costs the next request one challenged request. The development agent would revisit it for a registry that serves some paths anonymously and some with a token (the
pre-emptive token request is then wasted for the anonymous ones), or if a registry rejects a token sent with a request that was not
challenged.

**Applied in the spec:** [R-OCI-021](#r-oci-021--remote-repository-upstream-and-its-token-handshake), R-REPO-033, R-ARCH-008 and R-ARCH-032 (the cache of challenges) in
[architecture.md](../architecture.md). Code: `Engine.preemptive`, `Engine.token`, `Engine.authenticate` in
[authenticator.go](../../../internal/proxy/authenticator.go). Tests: `TestR_REPO_033_SecondRequestOfAColdPullCarriesItsTokenWithoutAChallenge`,
`TestR_REPO_033_ARememberedChallengeBelongsToItsConfigurationVersion`, `TestR_REPO_033_RejectedPreemptiveTokenIsReplacedOnce`.

### Q-OCI-140 · Every OCI decision and claim names a path Classify places in the image: the tags list and the catalog on the tags list document, referrers on the subject, a push on the tag or the manifest

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: kit check 13 of R-ARCH-010 (Q-AUTHZ-250, finding F-82) fails the OCI format on the combined tree. The tags list and the
referrers gate named the folders `<name>/_tags` and `<name>/_manifests`, which `Classify` places in no package, and the ownership
claim of a manifest push named the image and no path. The claim without a path was not refused: `CheckTx` and `PrecheckWrite` complete a
coordinate that names a package and no path onto the package document's path `<name>/_taglist`. The defect was that the pre-check
decided the push on the tag or manifest path and the commit's claim on `<name>/_taglist`, so one push was decided on two paths; a path set
that admits the item folders and not the package document would have passed the pre-check and failed the commit. The catalog (R-OCI-017)
decided each name on the bare name, and the grant of the token service (R-OCI-006) asked with the name as package and no path, which
the layout does not classify and a path set refuses: a caller with any path pattern got an empty grant for every image.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Lists on the package document, claims on the item written | The tags list is decided on `<name>/_taglist`, the package document of R-OCI-001 (`PackageDocumentPath`), which `Classify` places in the image; each tag is still decided on its own path. A claim names the tag path for a push by tag and the manifest path for a push by digest | The rule of Q-AUTHZ-250 unchanged; one rule for npm, NuGet and OCI; nothing in `Classify` changes | A path set that covers the item folders (`<name>/_tags/**`, `_manifests/**`, `_blobs/**`) and not `<name>/_taglist` pushes and pulls with a Quader token directly, lists no tags, and is granted no registry token (the grant is asked on the package document); a pattern that excludes only `**/_tags/**` does not refuse the list gate, the tags it holds are filtered one by one so none is shown. Referrers on this path would refuse a grant for digests only, which the per-referrer decision admits |
| (b) Classify the collection folders | `<name>/_tags` and `<name>/_manifests` become paths of the image | The decision path is the folder it lists | A folder is no item; the layout of R-OCI-007 gains two paths no item has, and `/files/` would have to explain them |
| (c) Weaken check 13 for OCI | Accept a target without a path or outside `Classify` | No code change | Path patterns would admit or refuse OCI by accident: rejected |
| (d) Option (a) for the tags list and the catalog, the subject's manifest path for referrers (chosen) | A referrers request has an item of its own, the subject digest: its gate is `<name>/_manifests/sha256:<hex>` of the subject, parsed before the decision; each referrer is still filtered on its own path. The catalog decides each name of a repository, and the token service each scope entry, on `<name>/_taglist`, as a listing row is decided on its package document (Q-AUTHZ-250) | Every gate is a path in the image; a signature verifier with `**/_manifests/**` and `**/_blobs/**` lists referrers; the pre-check and the claim of a push agree | The same Against as (a) for the tags list and the catalog; a request for the referrers of a subject the repository does not hold is decided on a path with no item (it answers an empty index either way) |

**Choice:** (d). A push by tag is decided on the tag path and, as a companion of the same transaction, on the manifest path (both
`deploy`; the tag path also `overwrite` when it moves), and its claim names the tag path; a push by digest is decided and claimed on the
manifest path. So each file a push writes is decided on its own path and the operation is not on the list of H-586 in
[permissions.md](../../security/permissions.md).

**Rationale:** the tags list is the document a client fetches for the image, as npm's package document is, and the catalog lists
packages; deciding both on the package document keeps a listing equal to what Q-AUTHZ-250 does for the other package formats. A referrers
request asks about one item, its subject, so its path is that item's. The development agent would revisit the choice if an operator needs
to hide the tags list of an image while its tags stay pullable by name, or if a path set over the item folders only becomes common (the
list would then move to a path every item folder covers).

**Applied in the spec:** [R-OCI-006](#r-oci-006--permissions-per-operation) and R-AUTHZ-005 in [authorization.md](../authorization.md).
Code: `handleTagsList`, `handleReferrers`, the claims of `commitTagItem` and `commitManifestItem` in
[hooks.go](../../../internal/formats/oci/hooks.go), the catalog in [catalog.go](../../../internal/api/registry/catalog.go) and the grant in [grantor.go](../../../internal/api/registry/grantor.go), both through `registry.Documents` ([documents.go](../../../internal/api/registry/documents.go)) from the format's `PackageDocumentPath` and `Classify`. Tests:
`TestEveryDecisionNamesTheCanonicalPathOfTheItem`, `TestR_ARCH_010_Conformance` of the format,
`TestR_OCI_006_AnIncludePathSetPushesByTagAndByDigestAndReadsTheLists` and
`TestR_OCI_006_TheListsAreDecidedOnThePackageDocumentAndTheSubjectsPath` and `TestAPathScopedCallerGetsARegistryTokenForTheImagesItsPatternsAdmit` (integration), the catalog subtest of
`TestTheCatalogPagesOverRepositoriesInByteOrder`.

### Q-OCI-130 · The size of a tag in the package view is the size of its image, reported by the format

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the version list and the version details carry `sizeBytes`, which the core computes as the sum of the version's linked file items.
A tag links its lead item only (the tag item, whose blob is the manifest document), and the format never links blobs to a version
(R-OCI-013). So the tab "All versions" showed the size of the manifest, a few hundred bytes, for an image of tens of MiB (finding F-86;
reproduced by `TestR_OCI_031_AVersionOfATagIsTheSizeOfTheImage`: 397 and 549 bytes for images of 7 and 12 bytes of layers).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format reports the size through an optional interface of the format contract, `ViewSizer`, from the manifest rows of R-OCI-007 (chosen) | `ViewSizes` returns the size by version id; the core asks only a format that has the interface, once for a page of the list and once for the details, and uses the answer in place of the sum of files | No new column on the version, no change to storage or ownership; the number is the one `metadata.size` holds; one statement for a page of the version list (OCI only), the details add one to the two of `Describe`, none on a download (R-ARCH-027); `ContractVersion` stays 3 (ADR-178) and npm and NuGet are not touched or called (ADR-177) | The contract gains an interface and a capability field |
| (a') A new case of `ViewFields` and a `ViewData.SizeBytes` member (first build, rejected in review) | `Describe` answers the size when asked with a new field | No new interface | An existing method gains a case every adapter has to know and is called for it; against the rule that a new behaviour is added, never inserted (R-ARCH-025) |
| (b) Link the config and layer blobs to the version | The sum of linked files becomes the image size | The core stays unchanged | A blob shared by two tags or two names would be an item of several versions: it changes what an item belongs to, what a version delete removes and what the sweep keeps (R-OCI-018, R-OCI-020); the file list of a tag would list layers it has no path for |
| (c) A stored size column on the version | The push writes the size on the version row | Cheapest read | A second copy of a fact the manifest rows hold, and the version row is replaced when a tag moves. The size of an index cannot go stale for its required children, though: they are stored before it (R-OCI-013 step 4, held in the commit transaction), a listed child cannot be removed while the index exists (R-OCI-018), and only the push writes the rows. A foreign child (a descriptor with `urls`) was not required and could be pushed after the index; the screens add the children up at every read (Q-OCI-221), so only an inner index's stored size could miss one (H-672, closed since R-OCI-056 requires every child). That is why the push stores the index's size in the manifest's own row (the choice below) |
| (d) Add the manifest documents to the sum | Manifest + config + layers | Closer to "bytes stored for the tag" | Differs from `metadata.size` and from the number clients show (`docker images` sums config and layers); the manifests are a few hundred bytes of it |

**Choice:** (a). The version's `sizeBytes` is `metadata.size`: for an image manifest the summed declared size of its config and layers
(`oci_manifests.content_size`); for an index the sum over its children's, saturating at the largest `int64`, at any depth: the push of an index sets
its `content_size` to that sum in the transaction that writes its rows (`OCISetIndexContentSize`), after the rows of its edges, and a child that
is an index holds its own sum already. `ViewSizes` reads the stored value, one statement for a page (`OCITagSizes`); the children are read only for
the platform table of the details. No migration of rows stored before this decision (pre-alpha). A layer that two tags or two children share counts in each: it is the
size of the image, not of the repository's storage. The manifest documents are not part of it. The details' `files` stay the tag item's own file.


**Rationale:** the format already holds the image's facts in rows made for the screens, and R-API-029 gives the format the part of the view
the generic rows cannot answer. Nothing about ownership or the sweep is touched. The sizes are the stored ones (R-OCI-013 step 4), a
foreign layer's too since R-OCI-056 refuses it. The development agent would revisit it for a layer-level deduplication across the children of an index (a child that shares a layer with
another counts it twice today) once the layer references are read for the screens. The
version rows and the sizes of a page are read in separate transactions: a tag that is deleted between the two reads, or re-pushed so that its
version row is replaced (the purge), is absent from the sizes and shows the sum of its files (the manifest document) in that one answer; a tag
pushed after the first read is not on the page at all.

**Applied in the spec:** [R-OCI-031](#r-oci-031--package-screens) (text and the acceptance criterion on the size), `sizeBytes` in R-API-029
([api-and-ui.md](../api-and-ui.md)), the OpenAPI description of the field, R-ARCH-008 and R-ARCH-025 ([architecture.md](../architecture.md): the
contract block, the list of capabilities), [ADR-177](../../decisions.md#adr-177--the-format-contract-gains-the-optional-viewsizer-for-the-size-of-a-version-that-is-not-the-sum-of-its-files)
and H-600 (closed by R-OCI-056's refusal). Code: `ViewSizes` in
[view.go](../../../internal/formats/oci/view.go), `PutManifest` and `TagSizes` in [store_manifests.go](../../../internal/formatdata/oci/store_manifests.go) with `OCISetIndexContentSize` and `OCITagSizes` in [oci_manifests.sql](../../../internal/meta/postgres/queries/oci_manifests.sql), `formats.ViewSizer` and `Capabilities.ViewSizer`, `view.Sizer`, `Service.Versions` and
`Service.Version` in [service.go](../../../internal/packages/view/service.go), the bridge in [view.go](../../../internal/formathost/view.go), the check of the
conformance kit in [checks_view.go](../../../internal/formats/formattest/checks_view.go). Tests: `TestR_OCI_031_AVersionOfATagIsTheSizeOfTheImage` (the
evidence of the acceptance criterion), `TestTheSizesReadOnceAndAnswerForTheTagsAsked`, `TestR_OCI_031_TheMetadataSizeIsTheStoredImageSize`, `TestTheSizeOfAnIndexOfIndexesIsTheSumAtAnyDepth` (the store, with saturation), the index-of-indexes part of `TestR_OCI_031_AVersionOfATagIsTheSizeOfTheImage`,
`TestR_API_029_OnlyAFormatWithAViewSizerIsAskedForSizes`, `TestR_ARCH_010_Check11ViewSizer`.

### Q-OCI-110 · A mount that cannot be served opens a session and says nothing more, and one function parses its source

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-012 says a mount that is not allowed is a normal upload, and R-STOR-008 makes the host's link answer `errs.NotFound` for everything wrong with a
source. What the handler does with that answer, and with a `from` it cannot read, decides whether the mount is an oracle.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every `NotFound` of the link, a `from` that names no image and a `mount` without `from` are the same 202 with a new session; a malformed `mount` digest is 400 `DIGEST_INVALID`; `oci.MountSource` is the one parser of `from` and is exported (chosen) | The answer carries no fact about the source | What a client reads is what the specification allows; the root and the handler cannot read `from` two ways | A client that mounts from a name that never existed uploads the bytes (it would have anyway) |
| (b) 404 `BLOB_UNKNOWN` for a source the caller may not read | The client learns the mount failed | Honest | Tells a caller that a source it cannot read exists, unless the absent source answers 404 too, and clients treat a 404 on a mount as an error |
| (c) 202 only for a missing `from`; every other failure is its own error | More information for a legitimate client | Easier to debug | An oracle for the existence of a repository, a name and a blob |

**Choice:** (a).

**Rationale:** the digest is the caller's own claim, so refusing a malformed one says nothing about a repository. The development agent would revisit it if a
supported client turns out to treat the fallback as an error.

**Applied in the spec:** [R-OCI-012](#r-oci-012--cross-repository-blob-mount). Code: `handleMount`, `MountSource` in [handlers_mount.go](../../../internal/formats/oci/handlers_mount.go).

### Q-OCI-111 · A chunk's Content-Range is read strictly and a 416 carries the range the session holds

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the distribution specification writes `Content-Range: <start>-<end>` for a chunk. Clients differ in what else they send (`bytes `, a total).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Only `<start>-<end>` in decimal, no sign, no leading zero, end not before start, as many bytes as `Content-Length`; else 400 `BLOB_UPLOAD_INVALID`; the 416 gets `Range`, `Location` and `Docker-Upload-UUID` from the port's typed `received` (chosen) | One spelling | A second reader of the header cannot interpret it differently; the offset reaches the session as an integer | A client that sends `bytes 0-9/*` is refused (none of the supported ones does) |
| (b) Accept `bytes `, a total and whitespace | Lenient | More clients | Several spellings of one offset |
| (c) Ignore `Content-Range` and always append at the end | No parsing | Simple | A retried chunk is appended twice: a corrupt blob caught only by the digest |

**Choice:** (a).

**Rationale:** the 416 is the protocol's way to resynchronise a client; it needs the received count, which the port returns as a value and not in an error text
(Q-OCI-26). The development agent would revisit it if Docker, Podman, containerd, skopeo, crane or Buildx send another form.

**Applied in the spec:** [R-OCI-011](#r-oci-011--blob-uploads-across-requests-and-replicas). Code: `chunkStart`, `outOfOrder` in [handlers_upload.go](../../../internal/formats/oci/handlers_upload.go).

### Q-OCI-112 · A monolithic upload compares the digest after the spool and answers 400 DIGEST_INVALID

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a `POST` with `?digest=` sends the whole blob; the upload pipeline of R-STOR-004 can check a declared digest itself.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Spool the body, compare the computed SHA-256 with the named one, answer 400 `DIGEST_INVALID`, commit through the pipeline (chosen) | The format owns the answer | The same code as every other digest mismatch of R-OCI-011; nothing stored | The body is read to the end before the refusal |
| (b) Pass the digest to the spool as `Expect` | The pipeline refuses early | One pass | The pipeline answers 409 `conflict`, which the registry shape renders as `DENIED` |

**Choice:** (a).

**Rationale:** a digest that differs is `DIGEST_INVALID` on every path of the protocol, and a client's retry logic reads the code. The development agent would revisit it if the
pipeline's refusal gets a code the format can map.

**Applied in the spec:** [R-OCI-011](#r-oci-011--blob-uploads-across-requests-and-replicas). Code: `handleMonolithic`.

### Q-OCI-113 · A blob item must hold the content its digest names, checked by the commit hook

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a mount links the item of another repository without reading it, and `Ingestor.Link` takes size and digests from the source's blob row. The source is chosen by the caller:
the path `<name>/_blobs/<digest>` of a repository of any format is a valid source, and a raw file at that path with other content would be linked under a digest it does not have.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `OnCommit` of a blob path compares the item's SHA-256 with the digest in the path and refuses with 409 (chosen) | In the commit transaction | Holds for every road (upload, mount, fill, a raw write through `/files/`) | A few lines in the hook of the manifest package, which another work package owns |
| (b) The source must be a repository of the target's format, refused by the host's link | At the source | Explicit; the host resolves the repository, so it knows the format | Does not cover another road that commits a blob item |
| (c) Verify after the link and remove | After the fact | None | A window in which the item is served |

**Choice:** (a), and (b) as well: the link refuses a source of another format (`Host.linkSource`), so the cross-format surface is closed at the source and the hook is the defence in depth. The hook fails closed: a name that is no digest and a commit without a 32-byte SHA-256 are refused too.

**Rationale:** the digest in the name is what every client verifies; the layout must not hold anything else. The development agent would revisit it if a registry class stores blobs under another name.

**Applied in the spec:** [R-OCI-012](#r-oci-012--cross-repository-blob-mount). Code: `Format.OnCommit` in [hooks.go](../../../internal/formats/oci/hooks.go). Test: `TestAMountIsRefusedWhenTheSourceIsNotTheBlobItsDigestNames`.

### Q-OCI-114 · The grant on the source of a mount is the registry root's check; the read right is the host's link

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a mount needs `pull` on the source in a registry token ([R-OCI-006](#r-oci-006--permissions-per-operation)) and `read` on it for the principal. The enforcement point
(`internal/api/registry`) checks the token; a format cannot import it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format decides `read` by `Ingestor.Link`; the root's enforcement point checks the token's `pull` with the repository and name `oci.MountSource` returns for the bound repository the match read (`EndpointFacts.BoundRepo`), and drops `mount` and `from` when it is missing ([Q-OCI-102](#q-oci-102--the-pull-check-on-a-mounts-source-is-made-by-the-enforcement-point-and-answers-as-an-unreadable-source)) (chosen) | Each party checks what it can see | Works on `/api/oci/` and on `/v2/`; one parser, one bound repository | The match must carry the bound repository (a bool is not enough on a host bound to a virtual repository) |
| (b) The format reads the registry grant from the principal | Format-side | One place | The format would know the token's shape: a layer violation |
| (c) A hook on the route in the contract | Generic | Reusable | A contract change for one route |

**Choice:** (a). Built: `EndpointFacts.BoundRepo` (dispatcher `serveRoute`), `ociformat.MountSource` passed by the composition root, the integration test through `/v2/` on the shared and on a bound host.

**Rationale:** the root owns the token; the host owns the principal. A second format with a mount registers its own parser
([Q-OCI-920](#q-oci-920--the-pull-check-on-a-mounts-source-is-made-for-every-route-that-takes-a-mount)).

**Applied in the spec:** [R-OCI-006](#r-oci-006--permissions-per-operation), [R-OCI-012](#r-oci-012--cross-repository-blob-mount).

### Q-OCI-115 · Blob uploads and mounts ask the ownership rule without a publish before a body is read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-006 says writes pass the ownership check (R-AUTHZ-018). The manifest push asks it; the first build of the blob routes did not, so a holder of `deploy` could store
bytes under an image name whose owner is someone else. A blob is content-addressed, which is the argument that the rule does not apply to it. The rule (`authz.judge`) treats a name
with owners by its owners, a name that is unclaimed and holds no version as free to the holder of the action (`FirstVersion`), and every other name without owners as needing `manage`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not applicable: a blob is named by its digest and claims nothing | No change | Nothing to build | R-OCI-006 as written is not met; a writer of the name's storage who is not its owner can fill it; the unreferenced blob is only swept after the grace period |
| (b) `CheckOwnership` with `Publish: false` and `FirstVersion` computed from the live versions of the name (as the manifest push computes it), at the start of a session, at a monolithic upload, at a mount and at the `PUT` that finishes a session, before a body is read; a `PATCH` is decided for `deploy` only (chosen) | The read-only early form of the rule, on the name's document path for a session and on the blob's path otherwise | Meets R-OCI-006 where a caller can be refused before bytes cost anything; a plain deployer pushes a new image (a name without a version is its first version), is refused on a name another principal owns, and needs `manage` for a name that has versions and no owner, exactly as for the manifest | A name that gains an owner under a running upload does not stop the `PATCH`es that follow; the `PUT` that finishes it does (H-662) |
| (c) The same check on every request of a session | The rule at every request | No window | One more read of the ownership per `PATCH`, on the hottest write route |
| (d) `FirstVersion: false` always (the first build) | A blob never creates the name | Simple | Refuses every new image to a deployer without `manage`: the rule needs `manage` for a never-seen name when `FirstVersion` is false |

**Choice:** (b). (d) was the first build and was wrong.

**Rationale:** the rule exists to keep a name for its owner; the cheapest points that keep it are before the first byte and before the last one is committed. The development agent would revisit
it if the window of (b) matters (it is the time between a `PATCH` and the `PUT` of one upload, bounded by `storage.uploads.session_max_age`), or if a name's first version should be decided by the format's claim and not by its live versions.

**Applied in the spec:** [R-OCI-006](#r-oci-006--permissions-per-operation), [R-OCI-011](#r-oci-011--blob-uploads-across-requests-and-replicas) and [R-OCI-012](#r-oci-012--cross-repository-blob-mount) state it. Code: `checkOwnership` in
[handlers_upload.go](../../../internal/formats/oci/handlers_upload.go). Tests: `TestR_OCI_006_ADeployerPushesANewImageAndIsRefusedOnAnOwnedName` (the real rule, three replicas),
`TestABlobOfANameWithAVersionIsNoFirstVersion`, `TestAnUploadToAnOwnedNameIsRefusedBeforeABodyIsRead`.

### Q-OCI-116 · A session is decided on the package's document path

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a session has no blob yet, but the host decides `deploy` on every call of it, and every decision names a path (R-AUTHZ-005, conformance check 13). The first build named the image name itself, which no `Classify` places in a package.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The package's document path `<name>/_taglist` (`Format.PackageDocumentPath`) (chosen) | One path per name, of the package | A grant or a pattern scoped by path decides a session where it decides the name; the same path the tags list is decided on | A grant on `<name>/_blobs/**` alone allows the finalize and not the start |
| (b) A path under the blob directory | A session is a staged blob | A grant on blobs also starts sessions | Which digest is not known at the start; a made-up path |
| (c) The image name (the first build) | No change | None | Names no path of the package; a path grant cannot match it |

**Choice:** (a), decided before the ownership question at a session start (as at a monolithic upload and a mount), so that a caller a path grant refuses never learns that the name has an owner.

**Rationale:** the property is R-AUTHZ-005's; the document path is the one path every name has. [Q-OCI-140](#q-oci-140--every-oci-decision-and-claim-names-a-path-classify-places-in-the-image-the-tags-list-and-the-catalog-on-the-tags-list-document-referrers-on-the-subject-a-push-on-the-tag-or-the-manifest) names the same path for the lists, the claim of a push and the registry token's grant, so one grant on a name's paths decides the session, the lists and the token alike. The development agent would revisit it if a grant on the blob directory alone should start sessions.

**Applied in the spec:** [R-OCI-006](#r-oci-006--permissions-per-operation). Code: `sessions.decide` in [uploads.go](../../../internal/formathost/uploads.go), `startSession`. Tests:
`TestR_AUTHZ_005_EveryDecisionOfAnUploadRouteNamesAPathOfThePackage` (the session start's decision names the name's document path, which
Classify places in the image; the decision point's matching of include and exclude patterns on that path is `internal/authz`'s),
`TestADecisionThatRefusesComesBeforeTheOwnershipQuestion`.

### Q-OCI-120 · The digest a tag announces is checked by a reader around the response body

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-020 refuses a tag whose bytes are not the `Docker-Content-Digest` the upstream announced. `AcceptResponse` receives the
headers and no body, `PrepareFill` the body and no headers, and a metadata fill verifies no digest of its own (the engine's check is for
artifacts).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `AcceptResponse` puts a reader around the body that hashes what passes and fails at its end when the digest differs (chosen) | The check runs while the document is spooled, before anything is stored | No contract change; the failure is an upstream integrity error | The format replaces a field of the response it was only to inspect |
| (b) An additive optional interface that gives the format the response headers (found by `CapabilitiesOf`, [architecture.md](../architecture.md) Q-ARCH-284: an addition keeps the contract version and touches no other adapter) | The natural place | No wrapper | One more interface for a check one reader makes; the headers would reach `PrepareFill` for one format |
| (c) No check for a tag | The alias by digest is content-addressed | Nothing to build | A tag served with bytes of another digest is stored; R-OCI-020's acceptance criterion fails |

**Choice:** (a). The error is `upstream_integrity_mismatch` (502), nothing is stored, no entry and no row.

**Rationale:** the reader does not change a byte, so the announced length stays true, and its failure path holds: the error is an `*errs.Error`, which the spool
and `bodyFailure` return as it is, in memory and for a chunked body alike. It gives the verdict when the body ends, so it relies on the consumer reading to the end
(the spool reads a body of a known length through a reader that stops one byte past it, [blob/spool.go](../../../internal/blob/spool.go)); the test
`TestTheDigestOfATagIsCheckedWhicheverWayTheBodyIsRead` pins that. Option (b) is open (an addition, not a change of the frozen surface); the development
agent would take it when a second format needs the headers in `PrepareFill`. A mismatch raises the `proxy.integrity_mismatch` event and the counter an artifact's
mismatch has (`bodyFailure`), and counts nothing toward the circuit.

**Applied in the spec:** [R-OCI-020](#r-oci-020--limits-for-untrusted-content), [R-OCI-022](#r-oci-022--remote-repository-manifests-by-tag-and-by-digest). Code: `digestBody` in
[remote.go](../../../internal/formats/oci/remote.go). Tests: `TestAManifestWhoseDigestIsNotTheOneTheUpstreamAnnouncedIsRefused`,
`TestR_OCI_022_AManifestWhoseBytesAreNotTheirAnnouncedDigestIsNotStored`.

### Q-OCI-121 · The rows of a remote's manifest are written by `OnFill` for a tag and by `OnCommit` for a digest

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-007 and Q-OCI-34 tie the rows of a remote's manifest to its alias item. The alias item the engine enters in the fill transaction
is committed without an inspection or a payload, so its `OnCommit` cannot know the manifest.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `OnFill` of the tag document writes the rows from what `PrepareFill` parsed; a manifest fetched by digest carries its parsed form from `InspectFill` to `OnCommit` (chosen) | Each road writes the rows where it has the manifest | The rows and the entry commit together; the stored-later rule of `FillEvent` keeps rows and entry in step | Two places write rows |
| (b) The alias item re-reads its blob in `OnCommit` | One place | Reads the object store inside the transaction | The commit transaction reads an object |
| (c) No rows for a remote | Nothing to keep | The package screens and the catalog would show nothing of a cache | R-OCI-007, R-OCI-017, R-OCI-031 |

**Choice:** (a). A fill that lost to a later fetch (the stored entry is newer) writes no row. The media type a manifest is read as is its own
`mediaType` member, and for a document without one an index when it has `manifests` and an image manifest otherwise, because neither hook is told
the `Content-Type` (the member is optional in the image specification). The rows raise the revision of the image name's package; no version row is
written for a tag of a remote (the tag document is a metadata entry).

**Rationale:** the development agent would revisit it when the engine hands the alias commit a payload.

**Applied in the spec:** [R-OCI-007](#r-oci-007--storage-layout-packages-and-the-formats-tables), [R-OCI-022](#r-oci-022--remote-repository-manifests-by-tag-and-by-digest). Code: `OnFill`, `InspectFill`, `remoteCommit`.
Tests: `TestAFetchedTagIsEnteredUnderItsDigest`, `TestR_OCI_022_AManifestFetchedByTagIsServedByItsDigestWithoutARequest`.

### Q-OCI-122 · A stored tags list records that the upstream cut it

Status: **Decided by the development agent**; the way the fact is recorded is superseded by [Q-OCI-126](#q-oci-126--the-wrapper-that-records-the-cut-of-a-tags-list-drops-the-announced-length). It stands until the owner objects.

Context: R-OCI-024 answers a window from the stored document when it holds it and passes a window beyond a cut document through. Whether the
upstream cut its answer is the `Link` header, which neither `PrepareFill` nor the stored document keeps.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `AcceptResponse` adds the member `x-quader-truncated: true` to a document whose answer had a `Link` with `rel="next"` (chosen) | The fact is stored with the document | Every replica reads it from the entry; the grammar of a tags list names `name` and `tags` only | The stored bytes are the upstream's plus a member |
| (b) Pass every window with a `last` through | Nothing stored | Simple | A client paging a short list asks the upstream at every page |
| (c) Treat a document of 700 tags or more as cut | A heuristic | Nothing stored | The cut is at the upstream's choice (Docker Hub, GHCR and distribution differ) |

**Choice:** (a). A passed-through window is the engine's answer, kept per replica for the metadata period; its `Link` is Quader's, set when the page is full,
because the upstream's does not reach the format. The tags of a cut document are assumed to be in byte order (H-666).

**Rationale:** the development agent would revisit it when the pass-through carries the response headers.

**Applied in the spec:** [R-OCI-024](#r-oci-024--remote-repository-tags-list-and-referrers). Code: `truncatedBody`, `remoteTagsList`. Test: `TestATagsListTheUpstreamCutIsMarked`,
`TestR_OCI_024_TheTagsListIsOneStoredDocumentAndAWindowBeyondItIsPassedThrough`.

### Q-OCI-123 · Referrers of a remote are filtered here for the caller and for `artifactType`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the pass-through returns the upstream's index as received, which names manifests the caller may not read under a path-scoped grant, and
which an older registry may not have filtered by `artifactType`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Parse the index, drop a descriptor whose digest is not a digest, whose `artifactType` differs from the filter, or whose manifest path the caller may not read; send `OCI-Filters-Applied` when a filter was asked (chosen) | The answer is what the header says and what the caller may see | The same rule as the local class (R-OCI-016, Q-OCI-76) | The answer is re-encoded; unknown members of the index (not of its descriptors) are not kept |
| (b) Pass the bytes through | Cheapest | Byte for byte | A descriptor the caller may not read is listed; the header can be false |

**Choice:** (a).

**Rationale:** the development agent would revisit it for an index member that clients need.

**Applied in the spec:** [R-OCI-024](#r-oci-024--remote-repository-tags-list-and-referrers). Code: `remoteReferrers`, `readableReferrers`. Test:
`TestReferrersArePassedThroughAndFiltered`.

### Q-OCI-124 · The default extra hosts of Docker Hub are the hosts it was seen to use

Status: **Superseded by [Q-OCI-125](#q-oci-125--extrahosts-do-not-gate-redirects-so-the-docker-hub-defaults-list-the-realm-only)** (decided by the development agent; it stands until the owner objects). The check of the redirect host stands; listing it does not.

Its entry in the decision log: [ADR-176](../../decisions.md#adr-176--the-oci-remote-adapter-works-inside-the-contract-and-adds-a-catalog-fact-and-an-optional-interface).

Context: R-OCI-021 proposes the hosts Docker Hub redirects blob downloads to, to be confirmed before the default ships.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The host of one anonymous request on 2026-11-08: a blob `GET` answered `307` to `production.cloudfront.docker.com` (chosen) | Only what was seen | Nothing the registry did not do | Docker Hub has used other hosts before and can again |
| (b) Also the hosts older documentation names (`production.cloudflare.docker.com`, `*.r2.cloudflarestorage.com`) | Wider | Survives a change back | A default that trusts hosts nobody confirmed |

**Choice:** (a). The check was a token request to `auth.docker.io`, a `GET` of the index of `library/hello-world:latest` and of its linux/amd64 manifest, and a
`GET` of its first layer (2 manifest `GET` requests of the pull limit). A repository whose blob redirects go elsewhere answers 502 `foreign_host_denied`
and its owner adds the host.

**Rationale:** the development agent would revisit it when a pull of a current Docker Hub image through Quader is refused for a host.

**Applied in the spec:** [R-OCI-021](#r-oci-021--remote-repository-upstream-and-its-token-handshake). Code: `Descriptor` in [format.go](../../../internal/formats/oci/format.go). Test:
`TestDescriptorDeclaresTheRegistryRoot`.

### Q-OCI-125 · `extraHosts` do not gate redirects, so the Docker Hub defaults list the realm only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Supersedes [Q-OCI-124](#q-oci-124--the-default-extra-hosts-of-docker-hub-are-the-hosts-it-was-seen-to-use).

Context: the audit of the first build found that `extraHosts` gates the hosts a token realm may name and the addresses a document names
(R-REPO-043), and not the redirects of a download: the redirect check of the upstream client counts hops and refuses `https` to `http`
([factory.go](../../../internal/outbound/factory.go)), as R-REPO-039 says. Q-OCI-124 and the security page said the CDN host had to be listed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The defaults list `auth.docker.io` only; the CDN host is named in the spec as the host seen (chosen) | What the list does is what it says | A list an operator reads is not longer than what it gates; one trusted host less for a realm to name | A repository whose operator expects the CDN host in the list finds it absent |
| (b) Keep the CDN host with the true rationale | A default that matches what Docker Hub did | Nothing changes for an existing repository | A host listed that gates nothing, and that widens the hosts a realm may name |
| (c) Make `extraHosts` gate redirects | The list means what the documents said | The operator decides where downloads may come from | A change of R-REPO-039 for every format, and of every registry that redirects to a signed URL on a host nobody lists |

**Choice:** (a). `TestHopPolicy` follows a redirect to a host no list names, and `TestR_REPO_062_TheOCIPresetsAreTheFourRegistriesTheOwnerNamed` holds that the defaults list no CDN.

**Rationale:** the development agent would revisit it if R-REPO-039 gates redirects by `extraHosts`; the CDN host then returns to the defaults.

**Applied in the spec:** [R-OCI-021](#r-oci-021--remote-repository-upstream-and-its-token-handshake), [R-OCI-023](#r-oci-023--remote-repository-blobs).
Code: `Descriptor` in [format.go](../../../internal/formats/oci/format.go).

### Q-OCI-126 · The wrapper that records the cut of a tags list drops the announced length

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Supersedes the recording of Q-OCI-122.

Context: the review of the first build showed that the reader which adds `x-quader-truncated` makes the body longer than the `Content-Length` the
upstream announced, and the spool's strict length check refused it with 400: a cut list sent with a length (every small page has one) could not be stored.
The 700-tag page of the test was chunked and hid it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An additive optional interface that gives the format the response headers or lets it annotate the stored document | The upstream's bytes stay as they are | No wrapper that changes bytes | An interface and a field of `Capabilities` for one fact of one format |
| (b) Keep the wrapper, set `resp.ContentLength` to -1 and delete the `Content-Length` header; `AcceptResponse` may wrap the body (chosen) | The body is no longer announced with a length it does not have | A few lines; the spool reads a body of unknown length to its end, bounded by the size limit | The stored tags list is the upstream's plus a member |
| (c) Store the fact elsewhere (a table, the entry) | The document stays the upstream's | | A migration and a row for a fact of a cache entry |

**Choice:** (b). An upstream defect (a list that is no JSON object, above the bound) is a 502 from `PrepareFill`, never a 400.
`TestTheSpoolStoresACutTagsListThatTheWrapperExtended` and `TestACutTagsListHasNoLengthTheSpoolCouldCheck` hold a cut page sent with a length.

**Rationale:** option (a) is open and would keep the stored bytes the upstream's; the development agent would take it for a second fact of this kind. ADR-176
records that `AcceptResponse` may wrap the body.

**Applied in the spec:** [R-OCI-024](#r-oci-024--remote-repository-tags-list-and-referrers). Code: `truncatedBody` and `AcceptResponse` in
[remote.go](../../../internal/formats/oci/remote.go). Test: `TestACutTagsListHasNoLengthTheSpoolCouldCheck`.

### Q-OCI-127 · A stood `401` with `insufficient_scope` is a missing image and keeps the remembered challenge

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Docker Hub answers `401` with `error="insufficient_scope"` to a valid token for a repository that does not exist or is private. The engine let
the `401` stand (`upstream_auth_failed`, 502), forgot the challenge it had remembered for the repository, and wrote no negative entry, so every repeat cost a
token request and two registry requests and the repository went back to the challenge-every-request path.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An optional interface `StoodChallengeReader` on the `Authenticator`: the format says that a stood `401` means "missing"; the engine then answers a 404 with a negative entry and keeps the challenge (chosen) | The registry's convention stays in the format | `MANIFEST_UNKNOWN` as Docker clients expect; the repeat is a negative entry | An additive interface (the contract version stays 2) |
| (b) The engine reads `insufficient_scope` itself | No interface | Smaller | Registry knowledge in the engine |
| (c) Leave the 502 | | Nothing to build | A pull of a typo costs three requests every time |

**Choice:** (a). `StoodMissing` is true for a Bearer challenge with `error="insufficient_scope"` and nothing else. The credential's own failure
(`invalid_token`, a Basic challenge, a token service that refuses) stays `upstream_auth_failed`. Three limits of the reading, from the re-audit:

- It is asked only when the handshake sent a token and the upstream refused it (`handshake.refused`): with `authMode: bearer`, with a challenge that has no
  realm and with a request that carried no token, the same header says nothing of the resource.
- It answers a miss only: a request that revalidates a stored document is not read as missing, so the 401 stays a failure of the revalidation and the stored
  copy keeps serving stale, and no gone mark is set from a 401 (a gone tags list would stop serving the cached manifests and blobs of the image, R-REPO-029).
- The negative entry it writes is keyed as every negative entry is, by repository and path, without the credential: a credential that was the cause (a
  token for another account) is not forgotten at once when the secret is rotated, and the entry ends with the not-found period or with
  `POST …/cache/invalidate` of the repository (`invalidateRepositoryCache`), which is the remedy; keying the entry on the credential's fingerprint would add a
  column and a lookup to every negative entry of every format for a case that one call clears.

`Register` reads the interface into `RemoteCaps.Stood` and refuses an adapter that has it without an `Authenticator`.

**Rationale:** the development agent would revisit it for a registry that answers `insufficient_scope` for a repository that exists and is allowed once the
token is refreshed.

**Applied in the spec:** [R-OCI-021](#r-oci-021--remote-repository-upstream-and-its-token-handshake), R-ARCH-008 (the interface). Code: `StoodChallengeReader` in
[remote.go](../../../internal/formats/remote.go), `fetcher.stoodMissing` in [fetch.go](../../../internal/proxy/fetch.go). Test:
`TestR_OCI_021_AQueryThatTheRegistryDeniesToAValidTokenIsMissingAndKeepsTheChallenge`, `TestAStoodChallengeWithInsufficientScopeIsAMissingImage`.

### Q-OCI-128 · A remote that cannot ask its upstream answers with what it stores

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-024 says that, offline or with the circuit open, the stored tags list answers. The pass-through of a window and the referrers got
`formats.ErrOffline` (a repository in offline mode, `proxy.global_offline`, a caller without the fill permission with nothing cached) or
`upstream_assumed_offline` (the circuit open) and answered 500.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A tags list ends at the stored window, without a `Link`; referrers answer 404 (chosen) | The client falls back to the tag schema through the same remote, whose manifests are cached | The answer is true to what is known; an empty index would say that nothing refers to the digest | A client that reads the 404 as "no referrers" sees fewer signatures |
| (b) Referrers answer an empty index | The client sees "none" | Looks complete | A verifier that treats "none" as "unsigned" is told something nobody found out |
| (c) 503 `UNAVAILABLE` | The truth | The client retries | The distribution API has no "not asked yet" for referrers, and clients stop at an error |

**Choice:** (a), for the repository offline, the installation offline, a caller who may not fill and the circuit open alike.

**Rationale:** the development agent would revisit the referrers answer when clients handle `503` there.

**Applied in the spec:** [R-OCI-024](#r-oci-024--remote-repository-tags-list-and-referrers). Code: `tagSource.pass`, `unreachable`, `remoteReferrers`. Test:
`TestOfflineTheStoredWindowAnswersAndReferrersAre404`.

### Q-OCI-129 · The `library/` mapping is for Docker Hub itself, and a read is decided on both spellings of the name

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by
[Q-OCI-279](#q-oci-279--an-official-image-of-docker-hub-is-one-package-and-a-rule-of-either-spelling-applies-to-it)**: the mapping stands; a read is
decided once, on `library/<n>`, and a rule of either spelling applies to it. The text below is what was decided first.

Context: the mapping turned `nginx` into `library/nginx` for any URL whose host is `registry-1.docker.io`, so a Docker Hub URL with a namespace prefix
(`https://registry-1.docker.io/bitnami`) asked for `bitnami/library/nginx`. The cache, the package rows, the screens and the audit trail know the image
as `library/nginx`, and the populate check of a fill is decided on it, while the client types `nginx` or `library/nginx`. A read that is decided on the
typed spelling only let an exclusion written for `library/nginx` (a token scope, a policy, an exposure rule) be passed by `…/hub/nginx` for a cached image, and
the reverse for an exclusion written for `nginx`; a grant on `nginx` read a cached image and was refused for an uncached one.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Map only a URL without a namespace prefix; every read is allowed on **both** spellings: `Authorize` on the typed one, and a non-auditing decision-point check (`PathsAllowed`: grants, patterns, claims) on the other, for each route and for each tag and referrer a list shows; the populate check stays on the mapped name (chosen) | An exclusion written for either spelling holds whatever the client types, cold or warm | Fails closed; one rule, no spelling that is preferred; the screens' `library/<n>` and the client's `<n>` are both honoured | A path- or package-scoped grant on a Docker Hub remote has to name both spellings (an include-all grant covers both anyway) |
| (b) One canonical spelling, `library/<n>`, for every decision (the token service maps the scope name) | One name to write rules for | Matches the cache and the screens | An exclusion written on the short name is never asked, so the bypass remains in the other direction; the token service must know each repository's upstream |
| (c) The typed spelling only (the first build) | Nothing to build | | The bypass above, in both directions |

**Choice:** (a). The tags list is gated on its document `<name>/_taglist` and the referrers on the subject's manifest path (Q-OCI-140), each tag and each
referrer on its own path, on both spellings. The token service keeps deciding on the typed name, as a ceiling: the handler decides both, so a token that the
service grants for `nginx` is still refused where an exclusion holds for `library/nginx`. A cross-repository mount whose source is a Docker Hub remote's cache applies
the same rule to the source through the format's `SourceSpeller` (`linkSource` asks `SourceSpellings` for the other paths and checks each with `PathsAllowed`).

**Rationale:** the development agent rejected (b) because the exclusion written for the spelling nobody asks about is the one that would be missed. The cost of
(a) is on the operator who writes a narrow grant: for `nginx` on a Docker Hub remote it names `nginx` and `library/nginx`. The development agent would revisit it for
an operator who wants one grant to cover both spellings.

**Applied in the spec:** [R-OCI-025](#r-oci-025--remote-repository-docker-hub), [R-OCI-012](#r-oci-012--cross-repository-blob-mount). Code: `libraryName`, `otherSpelling`, `gateRemote`, `bothAllow`,
`Format.SourceSpellings` in [remote_handlers.go](../../../internal/formats/oci/remote_handlers.go), `linkSource` in [ingest.go](../../../internal/formathost/ingest.go). Tests:
`TestTheLibraryMappingNeedsDockerHubWithoutANamespacePrefix`, `TestADecisionOnADockerHubRemoteIsMadeOnBothSpellings`,
`TestR_OCI_038_ARuleOfEitherSpellingDecidesAnOfficialImage` (a remote's delivery rules replaced its exclude patterns, remote-curation.md R-CUR-002), `TestAMountFromADockerHubRemoteIsDecidedOnBothSpellingsOfTheSource`.

### Q-OCI-150 · One request of a client costs at most eight pages of the upstream's tags list

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a page of the tags list a client asks for is filled from the stored document and, when the upstream cut its answer, from the upstream's own pages.
The tags the caller may not read are walked past, and the registry decides how large its pages are (a few hundred; two in the test stub), so one page can cost
(n + hidden tags) / page size requests, limited only by the 10,000-tag scan budget of the local class: about 500 requests for `n=1000` against a page size of two.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) At most eight upstream pages per client request; the ninth is not asked and the page ends early with a `Link` (chosen) | One request costs eight upstream requests at most | A bound that does not depend on the registry's page size or on what is hidden; the client continues | A page can be shorter than `n` while more follow (the `Link` says so) |
| (b) Only the scan budget | The local class's rule | One rule | Hundreds of upstream requests for one client request |
| (c) A bound in tags scanned | Close to the budget | | The cost in requests still depends on the page size |

**Choice:** (a), `maxPassPages` = 8. The `Link` names the last tag listed, never a tag the caller may not read; a page with no readable tag at all after eight
upstream pages is refused as the local class refuses it. Eight is what a page of 1,000 tags needs at the usual page size of 500 or more with a few hidden tags.

**Rationale:** the development agent would revisit the number if a registry with a small page size is a real upstream of a remote that is paged by clients.

**Applied in the spec:** [R-OCI-024](#r-oci-024--remote-repository-tags-list-and-referrers). Code: `maxPassPages` in
[remote_handlers.go](../../../internal/formats/oci/remote_handlers.go). Test: `TestAPageEndsEarlyWithALinkAfterTheAllowedUpstreamPages`
([remote_paging_cap_test.go](../../../internal/formats/oci/remote_paging_cap_test.go)).

### Q-OCI-151 · "Refused within 5 s" is proven by where the refusal happens, not by a wall clock on a shared runner

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the unit test of R-OCI-020's crafted inputs measured each refusal against 5 s. The manifest with 20,000 layers took 0.04 s
locally (0.4 s under `-race` and coverage) and 5.15 s on a loaded CI runner (F-110): the bound measured the runner, not Quader.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The test proves the structure: every crafted manifest is refused with the parser's code before any referenced blob is looked up (chosen) | The layers name a digest the repository does not hold, so a refusal after the reference check would read `MANIFEST_BLOB_UNKNOWN` | Independent of the runner; it names the property that makes the refusal quick: the work stops at the parser's bounds on a document of at most 4 MiB | No number in seconds on the unit tier |
| (b) Keep 5 s, raise it for `-race` | | A number | Still decided by the runner's load |
| (c) Move the timing to the nightly | A measured bound on a quiet runner | A number | A long leg for a property the structure already shows |

**Choice:** (a). The 20,000 layers and the 5 MiB index are refused with 413 `SIZE_INVALID`, the duplicate and the miscased key with 400
`MANIFEST_INVALID`, the deep nesting and the path digest with 400 or 413; none with `MANIFEST_BLOB_UNKNOWN`. The parser's bounds have
their own tests in the manifest package.

**Rationale:** a refusal that never reaches the store costs the parse of at most 4 MiB, which the bounds make linear. The development
agent would revisit this if the parser gains work per descriptor that is not linear.

**Applied in the spec:** [R-OCI-020](#r-oci-020--limits-for-untrusted-content) acceptance criteria. Test:
`TestR_OCI_020_CraftedManifestsAreRefusedQuicklyWithoutStoringAnything` ([handlers_manifest_test.go](../../../internal/formats/oci/handlers_manifest_test.go)).
### Q-OCI-160 · The virtual class walks the members itself and merges one document, the tags list

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the virtual engine plans a request (patterns, pin rules, claims, the members a caller may read and fill), serves an artifact from the first tier that has
it, and merges documents of the members into a cached document. A manifest by tag, a manifest and a blob by digest and the lists of OCI are not documents the
engine can merge from the members' stored bytes: a remote member of Docker Hub applies the `library/` mapping to the name (R-OCI-025), a response carries the
validators of the registry API (R-OCI-008), a tag is taken from the first member that has it (Q-OCI-18), and the caller's right to read a tag is decided per member and
per tag.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The engine only plans; the format walks the plan and calls the handlers of a direct request on a request made for each member; the tags list is the one merged document, merged by the adapter's `Merge` per request (chosen) | `Strategy` is `Merge` for `<name>/_taglist` and `FirstMatch` for every other path; `LocalDocument` is never asked | A member answers exactly as it does when addressed (mapping, validators, gates, populate rules); one place decides each tag for the caller | The union is computed per request, without the merged-metadata cache |
| (b) The engine's `Artifact` for digests and `Metadata` for the lists, with the cache | Reuses the tiers and the cache | Less code | The path is the same for every member, so a Docker Hub member would be asked for `nginx` while its cache holds `library/nginx`; the cache would hold a merge that the next caller may read differently (tag by tag) |
| (c) No `Merge` (a skipped kit check) | | | The conformance kit refuses a virtual adapter without a merge fixture, and the tags list is a union |

**Choice:** (a). The adapter is [virtual.go](../../../internal/formats/oci/virtual.go): the attribution of a tag to the member the tier resolution picks is in the merged
document (`members`, `from`) and is what the kit's fixture reads back.

**Rationale:** the development agent would revisit the cache if the union of a long tags list shows in the profile of a busy virtual repository (H-703).

**Applied in the spec:** [R-OCI-027](#r-oci-027--virtual-repository-resolution). Code: `virtualAdapter`, `members`, `walk` in
[virtual.go](../../../internal/formats/oci/virtual.go) and [virtual_read.go](../../../internal/formats/oci/virtual_read.go). Test: the merge cases of
[conformance_test.go](../../../internal/formats/oci/conformance_test.go), `TestATagsListUnionIsSortedWithoutRepeatsAndNamesTheMemberOfEachTag`.

### Q-OCI-161 · The tags list and the referrers of a virtual repository are unions, decided for the caller in every member and on the virtual repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-180](../../decisions.md#adr-180--the-oci-write-routes-serve-the-class-virtual-and-the-handler-resolves-the-deployment-target).

Context: R-OCI-027 says union. A tag the caller may read in one member and not in another, and a tag the virtual repository's own exposure hides, must not appear.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each member's tags are decided for the caller in that member (the listing form, no audit event per tag), the union is decided again on the virtual repository, then paged (chosen) | Two filters | A tag appears only if the caller may read it where it lives and through the address it used | Two checks per tag |
| (b) Decide on the virtual repository only | One filter | Cheap | A member's path grant would be bypassed through the union |
| (c) Decide per member only | One filter | Cheap | The exposure of the endpoint would not apply to the virtual address |

**Choice:** (a), for the tags list and the referrers alike. A local member contributes every readable tag (at most 100,000 per member, `MaxTaglistEntries`); a remote member
the tags list it stores, of which an upstream that cut its list continues only when a client addresses the remote (H-701). The referrers of each local member are read
after `last`, so the first page of the union is the first page of the members' union; a remote member's descriptors are filtered here (Q-OCI-123).

**Rationale:** the development agent would revisit it for a pass-through of a cut list (H-701) if a registry with a small page size is a member of a virtual repository.

**Applied in the spec:** [R-OCI-027](#r-oci-027--virtual-repository-resolution). Code: `virtualTagsList`, `localMemberTags`, `remoteMemberTags`, `virtualReferrers`. Tests:
`TestR_OCI_027_TheTagsListIsTheUnionOfTheMembersTagsPagedLikeADirectList`, `TestTheReferrersOfADigestAreTheUnionOfTheRemoteMembersWithoutRepeats`
([test/integration/ocivirtual](../../../test/integration/ocivirtual)).

### Q-OCI-162 · A miss goes on to the next member, a failure is the answer only when nothing serves

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-180](../../decisions.md#adr-180--the-oci-write-routes-serve-the-class-virtual-and-the-handler-resolves-the-deployment-target).

Context: R-REPO-019 step 7 lets a virtual repository answer 404 only if every consulted member said "not found".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not found, forbidden (a path the caller may not read, a cache the caller may not fill) and `populate_not_permitted` are misses; a failure to ask, a lost object and a timeout are remembered and are the answer when no member serves; an error after the first byte ends the request (chosen) | The engine's rule, for the format's own walk | No false 404 for an image an unreachable member has | A client behind a failing member sees the failure instead of a later member's other image only if nothing serves |
| (b) Every error is a miss | | One rule | A failing upstream reads as "no such image" |
| (c) Every error ends the request | | One rule | One broken remote member makes the virtual repository unusable for names the others serve |

**Choice:** (a). On an endpoint with exposure rules the failure is worded as the addressed repository's.

**Rationale:** the development agent would revisit it with the circuit state of the members, so that an open circuit is a miss without a request.

**Applied in the spec:** [R-OCI-027](#r-oci-027--virtual-repository-resolution). Code: `walk`, `isMemberMiss`, `isMemberFailure`. Tests:
`TestAWalkServesTheFirstMemberThatHasTheItemAndNamesIt`, `TestAMemberThatFailsDoesNotMakeTheItemUnknown`, `TestR_EP_018_AVirtualRoutesErrorNamesNoMember`.

### Q-OCI-164 · The link step reads the virtual repository by name and links an index's manifests after their blobs

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-180](../../decisions.md#adr-180--the-oci-write-routes-serve-the-class-virtual-and-the-handler-resolves-the-deployment-target).

Context: R-OCI-028 links every blob or manifest a pushed manifest names that the target lacks, from the member that holds it, before the reference check.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Ingestor.Link` with the virtual repository as the source, by name; an index's child is read from the members (the first two tiers, no upstream request), parsed, its own blobs linked, then the child linked with the payload of a push by digest (chosen) | The host resolves the source as a read of the virtual repository is resolved | A link can never reach what a pull could not (routing, claims, per-member read, finding block); the row of a linked manifest is written by the hook | One resolution per missing item |
| (b) `Link` from each member in turn | | Handles the `library/` mapping of a Docker Hub member | Decides the read on the member directly, without the virtual repository's routing and claims |
| (c) Link blobs only | | Simple | A multi-platform image pulled through the virtual repository and pushed again under another name fails for its children |

**Choice:** (a), to a depth of four (an index, its manifests, their blobs). What cannot be linked is left to the reference check, which answers `MANIFEST_BLOB_UNKNOWN`.
The source of a mount through the virtual repository (`from=<project>/<virtual>/<name>`) is resolved the same way by the host.

**Rationale:** the development agent would revisit (b) for a Docker Hub member whose cache holds `library/<name>` for a one-component name (H-702).

**Applied in the spec:** [R-OCI-028](#r-oci-028--virtual-repository-pushes-through-a-virtual-repository). Code: `linkFromMembers`, `linkManifest`, `linkItem`, `memberManifest` in
[virtual_write.go](../../../internal/formats/oci/virtual_write.go). Tests: `TestR_OCI_028_ALayerARemoteMemberCachedIsLinkedIntoTheTargetAndNotUploadedAgain`,
`TestAMountFromTheVirtualRepositoryLinksTheBlobOfAMember`, `TestALayerNobodyHoldsIsStillAMissingBlob`.

### Q-OCI-165 · A delete through a virtual repository is refused by the handler

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-028 says a delete through a virtual repository answers 405 `UNSUPPORTED`. The dispatcher carries every write of a virtual repository, a delete included, to the
deployment target when the route does not serve the class virtual; until now the delete routes (Classes local) would have deleted from the target.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The delete routes serve the class virtual and the handler answers 405 with the `Allow` header of the path (chosen) | | Matches the spec; nothing is deleted | The class list of the delete routes says virtual |
| (b) The dispatcher refuses a delete of a virtual repository for every format | | One place | npm and NuGet unpublish through a virtual repository today (R-NPM-029) |
| (c) Let the delete reach the target | | Nothing to build | Not what the spec says; a delete through an address that reads several repositories |

**Choice:** (a).

**Rationale:** the development agent would revisit it when a retention or deletion API for virtual repositories exists.

**Applied in the spec:** [R-OCI-028](#r-oci-028--virtual-repository-pushes-through-a-virtual-repository). Code: `virtualDeleteRefused`. Tests: `TestDeleteRoutesServeLocalAndVirtual`, `TestADeleteThroughAVirtualRepositoryAnswers405`.

### Q-OCI-166 · A write through a virtual repository without a deploy target is refused by the decision point before the handler

Status: **Superseded by [Q-REPO-549](../repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)** (the development agent, 2026-12-12): the decision point's refusal is itself the 405, and a registry token carries `push` for a caller past the gate. The text below is the record.

Context: R-OCI-028 and R-REPO-021 say 405 for a write to a virtual repository without a deploy target. The decision point decides a write to a virtual repository on its deployment target
(R-AUTHZ-009 rule 5) and denies when there is none (`decide.go`), before the dispatcher looks the repository up; the registry token service asks the same decision for `push`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The decision point's refusal stands: 403 `DENIED` naming the action and the repository for a Quader token, no `push` in a registry token; the handler's 405 stays as the defence behind it (chosen) | No change of the core | One rule for every format; a caller without a target learns nothing the grants do not say | The 405 of the spec is reached only when the target is unavailable (disabled or being deleted: 404) or the decision is bypassed |
| (b) Let the decision point allow a write to a virtual repository without a target and answer 405 in the handler | | Matches the spec's words | Changes the authorization rule for every format and every caller |

**Choice:** (a); R-OCI-028's criterion now says what a client sees.

**Rationale:** the development agent would revisit it if the 405 is wanted for clients: it is a change of rule 5 of R-AUTHZ-009, not of the format.

**Applied in the spec:** [R-OCI-028](#r-oci-028--virtual-repository-pushes-through-a-virtual-repository). Code: `writeRequest`. Tests:
`TestAWriteThroughAVirtualRepositoryWithoutADeployTargetAnswers405` (the handler's defence), `TestE1_3_AuthorizationCases` (the decision point's refusal),
`TestR_OCI_008_WriteErrorMapsEveryRowOfTheTable` (its `DENIED`).

### Q-OCI-200 · The Kubernetes pull row reaches the registry through a forwarder on the node and a host configuration of the node's containerd

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the row of R-OCI-035 that starts a pod from an image of a virtual repository is pulled by the kubelet's containerd, which resolves `localhost:<edge port>` on its own node, where nothing listens, and trusts the system roots only. The registry's token realm is built from the response base URL of the endpoint (R-OCI-004), `https://localhost:<edge port>/v2/_token`, so a mirror or a rewrite of the image host does not help: the realm host is the one containerd dials.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A forwarder on the control-plane node from `127.0.0.1:<edge port>` to the edge's NodePort, the dev CA and a `hosts.toml` in `/etc/containerd/certs.d/localhost:<edge port>`, and `config_path` set in `deploy/dev/kind.yaml` (chosen) | The image reference and the realm are the ones of the setup snippets | The row proves the snippet's secret and the real kubelet; nothing in the product changes | A node is changed from outside (H-750); a cluster created before has to be created again |
| (b) An image host that the node resolves (a name in the node's `/etc/hosts` and a certificate for it) | A second host name for the edge | No forwarder | The snippets and the secret would name another host than the one the other rows use; a second certificate |
| (c) A second registry endpoint on the node network | An endpoint with its own base URL | The realm would be reachable | A listener and an Ingress for one row |

**Choice:** (a). `deploy/dev/kind.yaml` sets `config_path` through `containerdConfigPatches` (the node image's default has none), and `oci_node_setup` of `deploy/dev/e2e.sh` copies a forwarder (`test/e2e/clients/fwd`, the tool of the client pods) to the control-plane node and starts it, and writes the CA and `hosts.toml`. The pod of the row is pinned to that node.

**Rationale:** the row exists to prove the pull secret of the snippet with the real kubelet, so the image reference must be the snippet's. The development agent would revisit it if the dev cluster gets a registry host that every node resolves.

**Applied in the spec:** R-OCI-035 (as built), [docs/developer/e2e.md](../../developer/e2e.md#the-oci-clients).

### Q-OCI-201 · The bound host of the Docker Engine mirror is a further endpoint of the dev profile, not a host of the default endpoint

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a host-root binding needs the host in the endpoint's host set (R-EP-006), and an endpoint with configured hosts checks every request's host (R-EP-003). The dev profile's default endpoint has none, and the e2e suites reach it by Service names and pod addresses as well.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The endpoint `ocimirror` beside `customers` in `values-dev.yaml`: its own port (8444), host `oci-mirror.quader.localhost`, `hostRoots` to `e2e/oci-engine-mirror`, anonymous requests and the cache fill admitted, two certificates (chosen) | The default endpoint stays as every suite knows it | No host check is switched on for the default endpoint | A listener, two Services-worth of objects and two certificates in every profile |
| (b) `endpoints.default.hosts` and `hostRoots` in the `scatter` values | No new objects | Smaller | The host check answers `421` to a request by IP literal or an unlisted Service name on every set that uses the profile |

**Choice:** (a). The binding is inert until the test creates the repository `e2e/oci-engine-mirror` (R-EP-006). A further endpoint does not fill remote caches by default (`cacheFill: false`), so the endpoint sets `cacheFill: true`.

**Rationale:** a profile that every set shares must not change how the other sets reach the default endpoint. The development agent would revisit it if the default endpoint gets hosts for another reason.

**Applied in the spec:** R-OCI-029 (as built).

### Q-OCI-202 · A path the bound host of a remote repository reads as an image name answers 404 with the code the remote answers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the second acceptance criterion of R-OCI-029 says `GET /v2/web/docker-hub/library/alpine/manifests/3` on the bound host answers 404 `NAME_UNKNOWN`. The repository is a remote: the name `web/docker-hub/library/alpine` is asked of the upstream as sent, and a remote answers a manifest the upstream does not have with 404 `MANIFEST_UNKNOWN` (R-OCI-022), whatever the upstream's own code was. The e2e row measured `MANIFEST_UNKNOWN`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The criterion says 404 and that the upstream is asked for the name as sent (chosen) | The row asserts what the requirement is about: the path is an image name of the bound repository, not a repository | Matches the remote adapter's one 404 for a manifest it cannot get | The code is not part of the criterion |
| (b) The remote keeps the upstream's `NAME_UNKNOWN` and answers it | The code the criterion names | Matches the criterion as it was written | The remote would keep the code of the upstream's body in the not-found marker (R-REPO-028), a change to every format's engine |

**Choice:** (a). The criterion is rewritten; the e2e row (`TestOCIEngineMirror`) asserts the 404 and the request the upstream saw for the name.

**Rationale:** the criterion's point is the reading of the path, which the upstream's counter proves. The development agent would revisit it if a client needs the code.

**Applied in the spec:** R-OCI-029 (the second acceptance criterion).

### Q-OCI-203 · The closing run does not count Docker Hub's manifest requests

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-035 asks the closing run for "at most six manifest `GET` requests in total" against Docker Hub. Docker Hub is outside the cluster; its counter is not readable, Quader's metric `quader_remote_upstream_requests_total` counts every request to an upstream by status and not by kind, and a registry's access log is not ours.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The closing run pulls one tag once through a remote and once through a mirror, anonymously and read-only, and does not assert the count (chosen) | The subset is small by construction (one tag, `tags: ["latest"]`, one platform) | Honest about what can be observed | The six requests are a design bound, not an assertion |
| (b) A forward proxy in front of Docker Hub that counts | A count | The only way to assert it | A second moving part that has to pass TLS to a public host through the egress rules |

**Choice:** (a). `TestOCIClosingPublic` pulls `library/busybox:latest` as `busybox` and as `library/busybox` (one cached copy) and mirrors it; the count is not asserted.

**Rationale:** the stub registry asserts the count exactly where it is observable (R-OCI-022, R-OCI-023, R-OCI-025). The development agent would revisit it if the closing run is bound by Docker Hub's allowance.

**Applied in the spec:** R-OCI-035 (as built).

### Q-OCI-204 · The referrers of a remote whose upstream was asked and failed are 404

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-024 answers the referrers of a remote 404 when they cannot be had without asking the upstream (offline, the circuit open, a caller who may not fill), so that the client falls
back to the tag schema. A real Docker with the containerd image store asks for the referrers of every image it pulls, also of an image a mirror holds completely, and treats an error as a
failed pull. With the upstream down (its connections cut) the e2e row measured `502 UNAVAILABLE` for the referrers while the pull of a mirrored tag needed nothing else from the upstream.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An upstream that was asked and failed (cut, timed out, 5xx) is answered like one that cannot be asked: 404 (chosen) | The pull of a mirrored image survives an upstream that is down before its circuit opens | One rule for "the referrers cannot be had"; the tag schema fallback is served from the cache | A failure of the upstream shows as "no referrers" for the metadata period of the engine's volatile query (a failure is not cached) |
| (b) Only the circuit open and offline are 404 (the text as it was) | The error shows | Simple | Docker fails the pull of a complete mirror for the first requests of an outage |

**Choice:** (a). `upstreamFailed` in [remote_handlers.go](../../../internal/formats/oci/remote_handlers.go); the same helper serves the referrers a remote member contributes to a virtual repository. The tag a client then falls back to (`sha256-<hex of the subject>`, the referrers tag schema) is answered 404 `MANIFEST_UNKNOWN` as well when the upstream cannot be asked or failed, and only that tag: any other tag keeps the failure (`referrersTag`).

**Rationale:** nothing is claimed about the subject (404, not an empty index). The development agent would revisit it if a client reads the 404 as "nothing refers to the digest" and skips a signature check.

**Applied in the spec:** R-OCI-024 (as built); `TestR_OCI_024_ReferrersOfAnUpstreamThatFailedAre404`, `TestR_OCI_024_TheReferrersTagOfAnUpstreamThatFailedIs404`, `TestOCIRemoteMirror` ([oci_remote_test.go](../../../test/e2e/oci_remote_test.go)).

### Q-OCI-225 · A push without a credential into public artifacts is answered with the challenge and is no request

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. A defect of
the download limits' first step, found on the kind cluster on 2026-11-20 (the set `oci`); the sibling of F-161.

Context: docker pushes into a repository whose artifacts are `public` without its credential first: it asks with a `HEAD` for each
blob whether it is there (404), then starts each upload with a `POST`, which is answered 401 with the challenge, and only then fetches a
token. The rule that a request certain to be answered with the challenge is no request of the address (Q-API-357,
[usage-and-limits.md](../usage-and-limits.md) R-LIM-005) read the level of the repository alone, so at public artifacts the `POST`s were
charged to the pushing machine's address: a push of four blobs spent eight of the anonymous budget, and a build farm behind one address
pushing large images meets 429 at the start of an upload, where its clients expect the challenge.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A write without a credential on the registry's paths, at a repository the grant index holds, is answered with the challenge whatever the level and is not counted; the `HEAD`s stay reads (chosen) | `ChallengedByLevels` in [ratelimit.go](../../../internal/api/v1/ratelimit.go) | No route of the registry admits a write without a credential (the anonymous caller holds no grant, R-AUTH-037); a push costs the address only its reads | The `HEAD`s of a push still count against the address |
| (b) Every unsafe request without a credential on every protocol path | One rule for every format | Simpler | npm's audit is a `POST` that reads, and is answered to an anonymous caller of a public repository |
| (c) As built | — | — | The defect above |

**Choice:** (a). **Rationale:** the rule of Q-API-357 is "a request certain to be answered with the challenge", and a registry write
without a credential is certain to be, at every level. Revisit if a route of the registry ever admits a write without a credential.

**Applied in the spec:** [usage-and-limits.md](../usage-and-limits.md) R-LIM-005. Tests: `TestR_API_016_ChallengedByLevels` in
[ratelimit_test.go](../../../internal/api/v1/ratelimit_test.go); on the cluster `TestOCILimits_F161_SignInsAndPullsFromOneAddressMeetNoAnonymousBudget`.

### Q-OCI-226 · The worker issues the scan token in process with the registry key

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. That the worker
calls the scanner with a registry token, pull only, for that one repository, valid for minutes, is the owner's (2026-11-20).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The worker signs the claims of R-OCI-037 with the `Signer` of R-OCI-005 (chosen) | No token service, no Quader token, no principal row | No secret to provision; the claims say exactly what the scanner may read; verification costs no query | A second kind of claims in the token's grammar; no revocation one by one |
| (b) A built-in service account with a technical token in a Secret of the worker; the worker asks the token service | The client path | The token service and its checks unchanged | A long-lived secret in the worker for a token that lives minutes; the account's grant would have to read every repository, and every registry token of it could |
| (c) A key of its own for scan tokens | A second derivation | A scan token cannot pass as a client's | The same key ring signs both anyway; the endpoint `scan` and the member `s` already keep the kinds apart |

**Choice:** (a). **Rationale:** the worker already holds the key ring and decides which manifest is due; the token is that decision made
portable for one call. The development agent would revisit this if the scanner ever needs to ask for a token itself, which it must not hold
a key for.

**Applied in the spec:** R-OCI-005, R-OCI-037.

### Q-OCI-227 · A scan token reaches one manifest by its digest and the blobs of its name

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Pull of the one manifest digest and of blobs under the name; nothing else (chosen) | `oci.manifest.get.digest` of the pin, `oci.blob.get` of the name | A stolen token reads one image: other manifests of the name, its tags and the catalog stay closed; a blob still needs its digest | A blob of another image of the same name is readable by a holder who knows its digest |
| (b) Pull of the name | The grant of a client's token | No new rule in the enforcement point | Every tag and manifest of the name for the token's lifetime |
| (c) The manifest and exactly the blobs it names | The enforcement point parses the pinned manifest for each blob request | The tightest | A manifest read and parsed for every layer request, or a cache of it per replica |

**Choice:** (a). **Rationale:** the manifest is what makes an image; pinning it closes every image but the one being scanned at the cost of
one comparison. The development agent would revisit this if the blobs of a name turn out to carry what the manifests do not.

**Applied in the spec:** R-OCI-037; [security/oci-registry.md](../../security/oci-registry.md).

### Q-OCI-228 · The scan subject is decided by one fixed rule: read, never fill

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The subject is
named `vuln-scanner-trivy` since [ha-and-helm.md](../ha-and-helm.md#q-ha-373--every-name-an-operator-or-an-auditor-reads-of-a-scanner-unit-carries-its-tool) Q-HA-373 (2026-11-21); the text below keeps the name of its day.

Context: every request below `/v2/` is decided by the decision point after the grant (R-OCI-005); a scan token has no principal whose grants
the decision point could read, and the scanner must read private repositories and blocked images (Q-VULN-166).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A subject kind `system` whose one name `image-scanner` the decision point allows `read` on the repository its grant names, not disabled, and nothing else (chosen) | A rule in the decision point, no data | Cannot be widened by a binding or narrowed by a mistake; `populate` refused makes a remote cache-only by the existing rule | A rule outside the policy model |
| (b) A built-in service account with an instance-wide `read` binding | The decision point unchanged | One model | A principal and a binding an administrator can change or delete; the binding reads every repository for any credential of the account |
| (c) The grant decides alone, the decision point is skipped | No decision | Shortest | A request below `/v2/` that the decision point never sees; a disabled repository would need a check of its own |

**Choice:** (a). The subject and its rule are stated once, in [authorization.md](../authorization.md) R-AUTHZ-002 and R-AUTHZ-015, with
the reason a level cannot serve: since 2026-11-20 `internal` admits technical subjects (R-AUTHZ-030), but no level opens a `private`
repository and none lifts the block of a manifest, both of which the scanner must read. **Rationale:** the system reads what it scans by a rule of the system, which no administrator's
change can widen. The development agent would revisit this if a second system subject appears, which would make a table of system subjects
worth having.

**Applied in the spec:** R-OCI-037; [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-042.

### Q-OCI-229 · A scan token lives as long as the pull may, checked against its own bound

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `vulnerabilities.images.pull_timeout`, 10 minutes by default, 1 minute to 1 hour, verified against that setting (chosen) | The token and the pull end together | A 3 GiB image over a slow object store has time; the scanner's pull deadline and the token's end are one number | A token that lives longer than a client's registry token of 5 minutes |
| (b) `oci.token_lifetime` (5 minutes) | One lifetime for both kinds | Simple | A large pull is cut by its own token, and the worker cannot renew it into a running call |
| (c) A token per blob request | The worker hands out tokens as the scanner asks | Short-lived tokens | The scanner would call the worker, which the owner's frame excludes |

**Choice:** (a). **Rationale:** the lifetime is what the pull needs and no more. The development agent would revisit this if pulls of the
largest admitted image do not fit 10 minutes on a measured installation.

**Applied in the spec:** R-OCI-037; [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-025, R-VULN-036.

### Q-OCI-230 · A scan token's request is no delivery: no block gate, no download, no probe

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The owner named
the two points to settle first: a blocked image must still be pulled by the scanner, and the scanner's pull is not charged to the download
limits.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The pull reads like the system it is (chosen) | `RefuseImage` not asked; no download count, no `lastDownloadedAt`, no counted pull of a tag, no probe; charged to `system`, limited by nothing | A blocked image stays scannable; the screens show the clients' downloads only; no background download or upstream request starts from a scan | The handlers ask one more question of the request (is this the scan subject) in four places |
| (b) The pull is a client's pull | No exception | One path | A blocked image is never analysed again; every scan counts as a download and moves the screens; a scan of a remote tag would start a background download |

**Choice:** (a). **Rationale:** what counts as a download is what a consumer received; the scanner is the installation looking at its own
content. The development agent would revisit this if a further system reader appears, which would get the same rule by its subject kind.

**Applied in the spec:** R-OCI-037; [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-037, R-VULN-042;
[usage-and-limits.md](../usage-and-limits.md) Q-LIM-66.

### Q-OCI-240 · A block of a member ends the walk

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The owner decided
on 2026-11-20 that a refusal ends resolution in every virtual repository ([malware-scanning.md](../malware-scanning.md) Q-MAL-12).

Context, verified in [virtual_read.go](../../../internal/formats/oci/virtual_read.go): `isMemberMiss` counts every `Forbidden` as a miss, so a
manifest blocked in one member was served from the next member that holds the name, or answered `404 MANIFEST_UNKNOWN`. R-VULN-015 says a
block ends resolution, and the generic engine of the other formats ends it ([virtual/artifact.go](../../../internal/virtual/artifact.go)).
The walk had no test with a blocked member; since the correction `TestR_OCI_027_ABlockOfAMemberEndsTheWalk` (unit) and
`TestR_OCI_027_AMalwareRefusalOfAMemberEndsTheWalk` (area `ocivirtual`) hold it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A `Forbidden` with a code of a block, and the malware gate's pending `503`, end the walk; other `Forbidden` answers (no read, `populate_not_permitted`) stay misses (chosen) | The codes decide | The same rule as every other format; the member that holds the item decides | The walk reads error codes, not only kinds |
| (b) Every `Forbidden` ends the walk | — | Simple | A member the caller may not read would hide the next member's image, against R-REPO-019 |
| (c) Leave it | — | — | A blocked image is served from another member |

**Choice:** (a). **Applied in the spec:** R-OCI-027; [malware-scanning.md](../malware-scanning.md) R-MAL-018. **Turned round by
[Q-OCI-245](#q-oci-245--the-walk-goes-on-only-at-a-miss-or-a-failure-it-names):** the walk now names what lets it go on, not the
refusals that end it.

### Q-OCI-245 · The walk goes on only at a miss or a failure it names

Status: **Decided by the development agent**; that a walk names its misses, in OCI and in the engine of every other format, was set by
the coordinator of the findings run of 2026-11-23; which answers it names is the development agent's, from the requirements below. The
decision is taken here because OCI's walk was where it was found; it holds for every format (the owner's rule of 2026-11-19).

Context, verified before this change: OCI's `isMemberMiss` ([virtual_read.go](../../../internal/formats/oci/virtual_read.go)) counted
every `Forbidden` as a miss unless its code was one of the seven of `isBlock`, and `isMemberFailure` counted every `Unavailable` as a
failure unless `isBlock` named it. The engine that npm, NuGet, Ansible Galaxy and generic files resolve through
([virtual/artifact.go](../../../internal/virtual/artifact.go)) named its misses (`404`, `403 populate_not_permitted`) but not `403
forbidden`, so a member that refused the read after the plan admitted it ended the walk with a visible `403`, and it counted every `502`,
`503` and `504` as a failure except the two pending codes it listed. A refusal or a pending answer written later and not added to those
lists would have let the walk go on to the next member, which then serves what the first one holds back. Nothing made it live: every
block and pending code of [codes.go](../../../internal/errs/codes.go) was listed, and the engine decides a member's read in its plan on
the coordinate its fetch is decided on. The question a walk has to answer is which answers say "this member does not have it for the
caller" (a miss) and which say "this member could not be asked" (a failure); the requirements name them.

- A miss: a `404` of any code (the member does not have the item; a `404` says that nothing exists for the caller, R-AUTHZ-016);
  `403 forbidden`, the caller may not read the item in that member (an unreadable member is skipped and never turns the answer into
  `403`, [authorization.md](../authorization.md) R-AUTHZ-009 rules 2 and 8, [repositories-and-proxy.md](../repositories-and-proxy.md)
  R-REPO-019 step 4; R-OCI-027 names "a member the caller may not read in" as a miss); `403 populate_not_permitted`, the caller may not
  fill the member's cache (R-AUTHZ-008).
- A failure: the member's upstream could not be used (`502` and `504`, every code of R-REPO-029), it is assumed offline
  (`upstream_assumed_offline`), asked for a pause (`upstream_pause`) or rate limits Quader (`upstream_rate_limited`), every fetch slot stayed busy (`fetch_queue_timeout`), the
  member is offline (OCI), its stored object is lost (`content_unavailable`, Q-REPO-205), or a dependency answers `503 unavailable`
  (R-REPO-019 step 7).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One rule names the misses and failures for every format; every other answer ends the walk (chosen) | `errs.IsMemberMiss` and `errs.IsMemberFailure` hold the lists above; OCI's walk calls them | A refusal or a pending answer written later ends the walk by itself; one list for six formats | A failure code written later ends the walk until it is named: a client gets that `503` at once instead of another member's copy |
| (b) Keep the lists of what ends the walk (`isBlock`, the pending codes of `isTransient`) | — | Nothing to change | Safe only while every author of a refusal remembers two lists |

**Choice:** (a). A miss lets the walk go on in every tier: a local member, a remote member's cache, a remote member's fetch, and the
metadata fan-out of the merge. A failure does so at every remote member: its cache
([Q-REPO-24640](../repositories-and-proxy.md#q-repo-24640--a-member-whose-check-of-a-stored-item-fails-is-passed-over-as-one-whose-fetch-fails)),
its fetch and the fan-out. A `503` that no rule names, such as a gate's pending answer or a `503` of the replica's own database,
ends the walk with that answer: a pending gate holds the item and decides (Q-OCI-240, R-MAL-018, signatures.md R-SIG-065), and the
database of the replica is no statement about the member, so the next member would meet the same `503`.

**What a pending member does** (a check still running: `503 malware_check_pending`, `503 signature_check_pending`), before and after
this change, the same in every format: the walk ends with the member's `503` and its `Retry-After`, and no later member is asked, in
every tier and in the merge of a document. Before, OCI listed the two codes in `isBlock` and the engine in `isTransient`; now neither
code is named, so both end the walk as every unnamed answer does. A pending answer of a local member's or a cached item comes from the
item's serving and was never classified; it ends the walk before and after. Debian's merged index has no member walk: its gate asks
`read` on every member (R-AUTHZ-009 rule 4).

**What a caller without access to one member gets** is unchanged in every format: the plan drops the member (R-REPO-019 step 4), and
content that only that member holds answers `404` (R-AUTHZ-009 rule 8); Debian answers `403 deb_members_unreadable`. What changed is
the case behind it: a member that the plan admits and that refuses the read when it is asked again (OCI decides a remote member's name
on both spellings, Q-OCI-129) is a miss in every format, where the engine answered its `403`.

**Rationale:** the risk was a refusal nobody added; an allow-list fails closed, and the requirements already name both lists. The
development agent would revisit it if a new failure of reaching a member gets a code of its own: it is then added to `errs.IsMemberFailure`.

**Applied in the spec:** R-OCI-027, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-019 steps 4 and 7. Code:
`IsMemberMiss` and `IsMemberFailure` in [errs/member.go](../../../internal/errs/member.go), the walks `Artifact` and `Stored` in [virtual/artifact.go](../../../internal/virtual/artifact.go), the merge
in [virtual/metadata.go](../../../internal/virtual/metadata.go); `isMemberMiss`, `isMemberFailure` in
[virtual_read.go](../../../internal/formats/oci/virtual_read.go); `isBlock` is gone. The page reads of one remote member's list
(NuGet's registration pages, Ansible Galaxy's version pages) already named their one tolerated refusal (`populate_not_permitted` for
a caller who may not fill) and are unchanged. Tests: `TestR_AUTHZ_009_OnlyANamedMissLetsTheWalkGoOn`
([virtual/named_miss_test.go](../../../internal/virtual/named_miss_test.go)), `TestR_OCI_027_OnlyANamedMissLetsTheWalkGoOn`
([virtual_named_miss_test.go](../../../internal/formats/oci/virtual_named_miss_test.go)), `TestR_OCI_027_ABlockOfAMemberEndsTheWalk`,
`TestR_AUTHZ_009_AnUnnamedRefusalOfAMembersPageEndsTheMerge` of NuGet and of Ansible Galaxy.

### Q-OCI-256 · The measurement of H-829 builds no index: the cost is the version list's statement that reads every row

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. That H-829 is
measured before anything is built, and that an expression index comes before a derived table, was set by the coordinator of the findings run
of 2026-11-23.

Context: the measurement of 2026-11-23 (H-829, [oci.md](../../developer/oci.md#the-listing-of-a-remote-with-very-many-tags-h-829-measured)):
100,000 tags of one image in a remote's cache, every page of its version list 16.6 s and of the package list 11 s; the plans of the four
statements of a page.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No index; H-829 stays open with the numbers and the order of the remedies (chosen) | The keyset statement for the version list is the first remedy, for every format | Nothing is built that the plans show would not bring a page within the budget | The listing stays slow for a remote with very many tags |
| (b) An expression index on the tag of `oci_remote_tags` | `(repo_id, (regexp_match(path, …))[1])` over the tag entries | Finds a package's tag rows without the blob index | `PackageViewVersions` still returns all 100,001 rows for every page and sorts them; the plans show the read of the rows found, not the finding, as the cost |
| (c) An index on the negated id for `OCITagSizes` and `SignatureVersionBlobs` | `ON remote_cache_entries ((-id))` | About 2 s of a page's statements | 14 s of 16.6 s remain; a second index on the fill's table for a statement that can negate its ids instead |

**Choice:** (a). **Applied in the spec:** H-829. **Revised the same day** by
[Q-OCI-267](#q-oci-267--a-remotes-tag-entries-store-their-name-and-tag-and-a-page-of-its-tags-is-a-keyset-query-on-them): the version
list got its keyset statement (option (a)'s first remedy), and the tags their stored name and tag with an index, which a keyset query
needs and which option (b)'s expression index on its own was not.

### Q-OCI-267 · A remote's tag entries store their name and tag, and a page of its tags is a keyset query on them

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. That the version
list gets a keyset query was set by the coordinator of the findings run of 2026-11-23 ([api-and-ui.md](../api-and-ui.md) Q-API-417).

Context: a remote OCI repository's tags are its cache entries `<name>/_tags/<tag>`, no version rows (R-OCI-036), listed by the view
`oci_remote_tags`, which derived the name and the tag from the path with `regexp_match`. Measured on 2026-11-23 with 100,000 tags of one
image: an index on those expressions served no ordered read, since the planner had no statistics of them and estimated 500 rows where a
name had 100,001; read through the view, the planner started from the manifest's side and sorted every tag of the name for each page; and
the lookups of a page's tags by the view's id (the negated entry id) read every tag entry of the name (`OCITagSizes` 1.3 s,
`SignatureVersionBlobs` 1.5 s).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The entry stores `tag_name` and `tag` as columns generated from its path, with the indexes `(repo_id, tag_name, fetched_at, tag)` and `(repo_id, tag_name, tag)`; the view reads them; a page of a name's tags is a keyset statement on the entries with the view's rules as checks per entry; a page's tags are read by the entry's primary key, the negated id (chosen) | Migration 00113; `PackageViewTagPage*` and the remote parts of `OCITagSizes`, `OCITagViews`, `OCIChildPlatforms` | The planner knows a name's tags, an index orders them, a page reads its tags and the checks of those; no write path changes: the database fills the columns at every insert | The view's rules are written twice, in the view and in the page's statement, which the listing tests of R-OCI-036 read both; two partial indexes on the cache entries' tags |
| (b) Expression indexes on `regexp_match` alone | No new columns | Nothing stored twice | Measured: no statistics, no ordered read, the page sorted every tag |
| (c) A derived table of the tags kept by the fill | `oci_remote_tag` rows | Plain rows | A write path of its own in the fill, which must follow every eviction and gone mark, which reach no format hook (Q-OCI-215) |

**Choice:** (a). The view's checks are held as checks per entry by `OFFSET 0` in each `EXISTS`, which the planner otherwise turns into a
join read from the manifest's side. **Applied in the spec:** H-829. Code: migration
[00113](../../../internal/meta/postgres/migrations/00113_version_list_keyset.sql), [package_view.sql](../../../internal/meta/postgres/queries/package_view.sql),
[oci_manifests.sql](../../../internal/meta/postgres/queries/oci_manifests.sql). Test: `TestR_API_010_APageOfARemotesTagsReadsNoTagPastItsLimit` in
[test/integration/ociremote](../../../test/integration/ociremote/listing_keyset_test.go), and the listing tests of R-OCI-036.

### Q-OCI-268 · An attachment tag is listed in no remote and offered by no upstream catalogue

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It carries
[signatures.md](../signatures.md) Q-SIG-32 (an attachment tag is no version) to the two places that did not apply it, found on 2026-11-25
while answering the owner's objection that signature tags stand beside the images on the tab Images.

Context: a local push gives an attachment tag (`sha256-<64 hex>`, with or without `.sig`, `.att`, `.sbom`) no version row (R-SIG-024). A
remote's tags are its cache entries, listed by the rules of R-OCI-036, which had no such check: a mirror lists every tag it stores, the
referrers tag and the `.sig` tag the signature fetch stores (R-SIG-026) among them, and a pull-through remote lists a tag whose manifest a
client fetched, which `cosign verify` does for the `.sig` tag. The upstream catalogue passed every valid tag of the distribution tags list,
of Docker Hub's API and of Quay's, so the Upstream tab, its preview's count and "download every version" treated signatures as versions.
Both were reproduced by a test that failed before the change (`TestR_SIG_026_…` after a client's GET of the `.sig` tag and in a mirror;
`TestR_SIG_024_AttachmentTagsAreNoVersionsOfTheUpstreamCatalogue` for the three sources).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The listing rules leave out a tag of the attachment grammar: the view `oci_remote_tags` and every statement that restates its rules per entry; the catalogue drops it from every source (chosen) | Migration 00122; `package_view.sql`, `upstream_catalogue.sql`; `catalogue.go` | One rule for local and remote, by the name alone as Q-SIG-32 decided; a check per entry on rows the statements read anyway | The grammar is written in SQL beside `oci.IsAttachmentTag` |
| (b) Keep a remote's attachment tags out of the cache | The fill and the fetch store no such tag document | Nothing to filter | A client's pull of a `.sig` tag would be a miss every time, and the signature fetch reads them through the cache |
| (c) Mark the entries when the signature fetch stores them | A flag on the entry | No grammar in SQL | A client's own fetch of the tag sets no flag; two ways to the same answer |

**Choice:** (a). **Applied in the spec:** R-OCI-036 and [signatures.md](../signatures.md) R-SIG-024. Code: migration
[00122](../../../internal/meta/postgres/migrations/00122_oci_attachment_tags_unlisted.sql), [package_view.sql](../../../internal/meta/postgres/queries/package_view.sql),
[upstream_catalogue.sql](../../../internal/meta/postgres/queries/upstream_catalogue.sql), [catalogue.go](../../../internal/formats/oci/catalogue.go).

### Q-OCI-269 · A tag that is no version is no version of the format, and the lists order such tags by time

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It answers the
owner's word of 2026-11-25 ("ich wünsche eine Erkennung von semantic-versioning … die Darstellung von Versionen ist default von der
neusten zur ältesten") for OCI, and revises [Q-OCI-17](#q-oci-17--the-tag-order-of-the-format) (a)'s "every other tag after all versions,
by bytes descending" for the lists, and R-OCI-031's "newest first by push time" order of a list.

Context: the tag order already knew that `4.16.6` is above `4.2.8`, but the opened image listed its tags by fetch time, and a tag that is no
version had the key class of a version (0x01 0x00), so no statement could tell it from a version by its key, and it sorted by its bytes
(`sha-…` above `main` above `latest`), an order that says nothing.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A tag that is no version is `versionkey.NotVersion`, like a string that is no tag; the lists order the not-ranked versions of every format below the ranked ones, newest first by time (chosen) | `SortKey` and `Compare` of the view adapter; `oci_tag_sort_key` (migration 00123) | One test of the class for every format ("the key starts with 0x00"), what the contract's words already say; `latest` and `sha-…` read by recency, which is all they carry | The stored keys of the old class are cleared by the migration and filled again by the background migration |
| (b) Keep the class, order such tags by bytes | Nothing to change | — | `sha-5ccfd1a` above `5.4.7`'s alias `latest` by an accident of the alphabet |
| (c) Order such tags by the image's config time | Real recency | — | One manifest read per tag (Q-OCI-17 (c)) |

**Choice:** (a). The mirror's tag selection keeps the tag order of Q-OCI-17 (it picks versions). **Rationale:** a tag that is no version
is a name of a moment (`latest`, `main`, a commit); its time is the one order it has. **Applied in the spec:** R-OCI-031,
[api-and-ui.md](../api-and-ui.md) R-API-029 and [Q-API-431](../api-and-ui.md#q-api-431--every-list-of-versions-is-newest-first-by-its-formats-order-and-a-version-the-format-does-not-rank-comes-below-by-its-time).
Code: `Compare`, `SortKey` in [view.go](../../../internal/formats/oci/view.go); migration
[00123](../../../internal/meta/postgres/migrations/00123_unranked_versions.sql). Tests: `TestR_OCI_031_ATagThatIsNoVersionIsNoVersionOfTheFormat`
(unit), kit check 11 (`TestR_ARCH_010_Conformance`), the SQL-against-Go key table of `TestR_API_010_APageOfARemotesTagsReadsNoTagPastItsLimit`.

### Q-OCI-270 · An image tag with a pre-release suffix is a pre-release on the screens, and is not the latest while a release is

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.
It applies [api-and-ui.md](../api-and-ui.md) Q-API-433 to the format.

Context: the tag order of [Q-OCI-17](#q-oci-17--the-tag-order-of-the-format) already ranks a pre-release below its release and its variants,
and the mirror's tag selection leaves such tags out unless `includePrereleases` is set, but the screens asked the exposure adapter, which
the format does not have: in the render seed `portal/worker` showed Latest `2.0.0-rc.1`, no image row carried the badge Pre-release, and
every stored flag of an image tag was false.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A tag the tag order ranks as a version whose suffix starts with `alpha`, `beta`, `rc`, `pre` or `dev` (any case) and continues with digits and dots only is a pre-release, the view adapter's `Prerelease`, the same answer as the mirror's `tagorder.Prerelease` (chosen) | `2.0.0-rc.1`, `v3.1-beta2`, `1.0-RC.2` are; `1.25-alpine`, `1.0-preview`, `latest` are not | One rule for the order, the mirror and the screens; nothing per image to configure | A pre-release spelled otherwise (`1.0-preview`, `2.0.0-next.3`) is a variant, and can be the latest |
| (b) Any suffix is a pre-release (SemVer's reading) | `1.25-alpine` would be one | Simple | A variant image (`-alpine`, `-slim`) is a release of its own; most images would have no latest release |
| (c) No pre-releases | Nothing to change | — | The finding |

**Choice:** (a). The latest tag of an image is its highest release, else its highest pre-release, else its newest tag that is no version
([api-and-ui.md](../api-and-ui.md) R-API-029); a pre-release keeps its place in the order, so `2.0.0-rc.1` still leads the opened image's
list, with the badge Pre-release on its row. A remote's tag entries carry the same answer, derived by PostgreSQL
([api-and-ui.md](../api-and-ui.md) Q-API-435). The mirror's tag selection is unchanged. **Rationale:** the tag order's markers are the
format's only notion of a pre-release, and the screens must not have another. **Applied in the spec:** R-OCI-031,
[api-and-ui.md](../api-and-ui.md) R-API-029. Code: `Prerelease` in [view.go](../../../internal/formats/oci/view.go); `oci_tag_prerelease`
and the refill of the stored rows in migration [00126](../../../internal/meta/postgres/migrations/00126_version_prerelease.sql). Tests:
`TestR_API_029_AnImageTagIsAPrereleaseByTheTagOrder` (unit), kit check 11 (`TestR_ARCH_010_Conformance`, the sample holds `2.0-rc.1` and the
variant `1.0-alpine`), the SQL-against-Go table of `TestR_API_010_APageOfARemotesTagsReadsNoTagPastItsLimit` (area `ociremote`).

### Q-OCI-271 · An image's configuration is read where the registry holds it: at a push, and by a job queued when the config is stored

Status: **Decided by the development agent** on 2026-11-25, revised on 2026-11-26 at the review of the package (W-30, G7) — selected
from the options below; it stands until the owner objects. **Revised on 2026-12-10**
([Q-ARCH-341](../architecture.md#q-arch-341--code-shaped-only-by-the-compatibility-rules-is-cleaned-up-the-cluster-minimum-version-stays)):
until the first stable release the job reads no manifest an earlier release stored without its blobs; every manifest is written with
them. Since 2026-12-25 the job also reads the config of a remote's build cache, which decides whether it is an image
([Q-OCI-5740](#q-oci-5740--a-config-takes-a-manifest-out-of-the-image-scan-by-its-bytes-not-by-its-type)).

Context: the version page is to show an image's configuration, layers and history (R-OCI-040, working paper W-30, G7), and the owner's
rule is that what is there is shown. The config is a blob; a push uploads it before the manifest, a remote's client fetches the manifest
before the config, a mirror's download and a download ahead store it without a client's fetch, and the remote engine holds a fetch's
stream to its client while a fill hook reads it, so a hook on every blob would hold every layer's stream.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The push reads the stored config before it commits; a remote's row waits unread, and a client's fetch of a blob asks one partial index whether it is an unread config and reads it after the answer went out (chosen on 2026-11-25) | Read on the client's read path | No new job | A mirror's download and a download ahead store configs no client fetched: their images show nothing; an image stored before the change shows nothing |
| (b) Read the config on every view of the version page | Nothing stored | Works for every image already stored | A blob read from the object store per platform and per view; six platforms are six reads for one page |
| (c) A fill hook on every blob of a remote | The fill reads the config | Complete for a remote | Every layer's stream to its client would wait for the whole layer (`fillHeld`) |
| (d) The push reads it before it commits; the commit of a blob, the one place every stored blob passes, queues a job for the manifests that wait for it, a manifest stored after its config queues it in its own commit, and the task `describe` queues it for a configuration a job left unread (chosen) | A job kind `oci-describe` beside npm's and Debian's | Every way a config is stored is covered, a client's read path reads nothing, and a configuration a failed job left is read from what the repository holds | A job per image a remote fills; the facts stand a moment after the commit, and the page reads again while one is read |

**Choice:** (d). A row that is recorded keeps what it holds and takes only a configuration's facts it lacks (`OCIPutManifest`'s
`ON CONFLICT … DO UPDATE`); the job writes the configuration (`OCIPutConfigFacts`), and the task `describe` queues it for a
configuration a job left unread after its attempts. **Rationale:** (a) left the images of a mirror and of a download ahead without what
the repository holds; the commit of the blob is where every one of them passes, and a job there holds no client's stream.
The job reads a few KiB of the repository's own items, never an upstream. The development agent would revisit it if the jobs of a large
mirror's pass crowd the queue `index` (then a batch per pass). **Applied in the spec:** R-OCI-040, R-OCI-042. Code:
[image_facts.go](../../../internal/formats/oci/image_facts.go) (`readStoredConfig`), `OnCommit` of
[hooks.go](../../../internal/formats/oci/hooks.go), [describe.go](../../../internal/formatdata/oci/describe.go) (`Describe`,
`QueueUndescribed`), `QueueBlobReads` and `PutManifest` of [store_manifests.go](../../../internal/formatdata/oci/store_manifests.go), the
statements `OCIConfigWaiting`, `OCIDescribeTarget`, `OCIPutConfigFacts` and `OCIUndescribedManifests` of
[oci_manifests.sql](../../../internal/meta/postgres/queries/oci_manifests.sql), migrations
[00133](../../../internal/meta/postgres/migrations/00133_oci_image_facts.sql) and
[00226](../../../internal/meta/postgres/migrations/00226_oci_blobs_unread_dropped.sql).

### Q-OCI-272 · An image's configuration is read by the strict reader of the manifests, within bounds of its own

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The token reader of the manifests (one value, UTF-8, every key once), a key matched as Docker matches it (exactly, else the one key that equals it without regard to case; two such keys make the whole unreadable), a value of a type the runtime refuses makes it unreadable, and bounds on the blob and on what is kept (chosen) | The page shows what a runtime runs, or nothing | No second reading of one document; the stored row stays small whatever the blob holds | A configuration a lenient runtime would still run is shown as unreadable when two of its keys only differ in case |
| (b) The standard decoder into Docker's structs | Lenient | Least code | The last of two equal keys wins silently, so the page could show another environment than the one the runtime takes |
| (c) Keep the configuration as it is, bounded by bytes | Store the blob's JSON | Everything is there | A row of up to the blob's size per platform; the screen would have to bound it |

**Choice:** (a), with the bounds: the blob at most 1 MiB, 16 levels and 200,000 values; a string at most 4 KiB, cut at a character and
marked; 256 environment entries, 256 labels, 512 history lines, 64 arguments of a command, 256 ports or volumes; 160 KiB of kept JSON in
the order scalars, commands, ports, labels, environment, history, and what does not fit is counted as left out; a NUL becomes U+FFFD
(jsonb holds none). Nothing of a configuration is logged. **Rationale:** the facts are displayed and decide nothing, but a page that shows
an environment the runtime does not use misleads the person who reads it to judge an image; the bounds keep a row and a page within what a
person reads. The development agent would revisit the bounds if a real image's history is cut (the measure: an image's history rarely
exceeds 100 lines). **Applied in the spec:** R-OCI-040. Code: [config.go](../../../internal/formats/oci/manifest/config.go).

### Q-OCI-273 · An image's configuration and labels go to a caller who may read its config blob

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-284](../../decisions.md#adr-284--a-view-adapter-names-what-it-read-from-a-files-content-and-only-the-versions-page-asks-for-what-a-list-cannot-carry).

Context: an environment variable or a label can hold what a builder baked into an image (a token in `ENV`), and the protocol serves the
config blob to whoever may read `<name>/_blobs/<digest>`. The version page is decided on the package's document
(Q-AUTHZ-255), so a grant whose pattern excluded the blobs' paths would read the page and could not pull the image; such a pattern is
refused at the save since Q-AUTHZ-255, and the answer keeps asking the blob's own decision (`PathReader`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The view names the members it read from a file's content and the paths of those files (`ContentMetadata`, `ContentPaths`); the service drops the members for a caller the read scope refuses one of the paths (`authz.PathReader.MayReadPath`, the protocol's decision of that read) (chosen) | The same decision as serving the blob | Nobody reads on a page what the registry would not serve them; the format names the paths, the core decides, as for the wiki (R-API-058) | One more question per page, a decision per config blob (at most the platforms of an index) |
| (b) Whoever reads the version reads the configuration | Simplest | Nothing to build | A path-narrowed grant reads a secret it could not pull |
| (c) Show the environment's names and not its values | Partial | Values never leak | `docker inspect` shows the values to whoever pulls; the owner's rule wants what is there |

**Choice:** (a). The annotations stay with the version: they are part of the manifest, which every reader of the tag reads. A list, a
search and an audit event carry nothing of a configuration: the summary and `Find` read the annotations alone.
**Rationale:** the page must not be a second, wider door to the content of a blob. The development agent would revisit it if a format
needs a content member decided per path rather than per version (then the members would carry their own path). **Applied in the spec:**
R-OCI-040, [api-and-ui.md](../api-and-ui.md) R-API-058. Code: `describeFacts` in
[view_facts.go](../../../internal/formats/oci/view_facts.go), `Service.Version` of
[internal/packages/view](../../../internal/packages/view/service.go), `MayReadPath` in
[visible.go](../../../internal/authz/visible.go); [docs/security/oci-image-facts.md](../../security/oci-image-facts.md).

### Q-OCI-274 · An image's description, licence and links come from the annotations first and the labels second

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The keys `org.opencontainers.image.*` of the tag's manifest, then of the first platform's manifest, then of that platform's labels, key by key; the links are the names every format's Links block reads (chosen) | An annotation wins over a label | The image specification's own precedence (annotations are the manifest's, labels the config's); a multi-platform image annotated per platform only (Buildx's `--annotation manifest:…`) still has a description; an image reads like a package | The other platforms' facts are not shown when they differ from the first's |
| (b) Labels only | What `docker inspect` shows | One source | Ignores the annotations that `docker buildx --annotation` and the registries' own pages use |
| (c) Also the older keys of label-schema.org (`org.label-schema.*`) | More images | Old images | A deprecated convention, superseded by the specification's keys; a second precedence to explain |

**Choice:** (a). **Rationale:** the specification defines both places and the same keys; reading them in its order keeps one answer per
image. The development agent would revisit (c) if the owner finds images of his that carry only the older keys. **Applied in the spec:**
R-OCI-039. Code: `annotationFacts`, `labelFacts` in [view_facts.go](../../../internal/formats/oci/view_facts.go).

### Q-OCI-275 · A Helm chart in an OCI repository shows its facts, its README and its values, read-only

Status: **Decided by the owner on 2026-11-25** (working paper W-30, d4 = b; his words: "überall Favorit. Genau so umsetzen wie dort im
Fav beschrieben").

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not now | Charts stay artifacts of an unknown kind | Nothing to build | A chart's Chart.yaml, README and values are always in it: the owner's rule wants documentation that is regularly present shown |
| (b) Show a chart's facts, README and values in the OCI repository, read-only, with the `helm` command in the panel; no Helm repository format (chosen) | A chart is a kind of OCI artifact with a page of its own | Content Quader holds is shown as what it is; no new format | A chart pushed to a classic Helm repository is not served; `helm repo add` has nothing to add |
| (c) A Helm repository format (`index.yaml`) | A new format | Classic Helm clients | A new format, excluded while the existing ones are finished ("quality before quantity", 2026-11-23) |

**Choice:** (b). **Applied in the spec:** R-OCI-042, R-OCI-041, R-OCI-030, [Catalog coverage](#catalog-coverage). Code:
[chart.go](../../../internal/formats/oci/manifest/chart.go), [chartarchive.go](../../../internal/formats/chartarchive/chartarchive.go),
`chartDocs` in [view_facts.go](../../../internal/formats/oci/view_facts.go), [setup.go](../../../internal/formats/oci/setup.go).

### Q-OCI-276 · A chart's version page opens on its README; an image's keeps its page

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

Context: the owner's rule puts a format's regularly present documentation first. A chart is a kind of artifact inside the format OCI,
whose package list and versions are an image's.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The version page of a chart opens on its tab README where it has one, the page of an image as before, the lists unchanged (chosen) | One switch by kind on one page | The documentation first where there is one; nothing an image's reader sees changes | A chart's README is a tab away from the repository's list |
| (b) Every OCI package leads with documentation | The format's switch | One rule per format | An image has no README: its readers would land on an empty first tab |
| (c) A chart's README in the repository's list | The list shows documentation | Fewest clicks | A list of mixed kinds; the list is no documentation page |

**Choice:** (a). **Rationale:** the switch belongs to the kind, not the format, and the page is where the kind is known. The
development agent would revisit it when the version pages of every format share one way to lead (the package that unifies them).
**Applied in the spec:** R-OCI-042. Code: the order of `announcedTabs` in `package-version.ts`, whose first tab the page opens on: the
README stands before Files, and a chart is not scanned, so nothing stands before it.

**Relation to R-UI-218** (checked on 2026-11-26, after the version page's head of Q-UI-1241): R-UI-218 switches per format
(`leadsWithDocumentation` of the content shape), and OCI stays off: an OCI package's address keeps its table of tags, an image's version
page keeps its first tab (Files, or Vulnerabilities where graded), and the head has no version switch. A chart leads with its README
inside that rule, on its version page only: the README tab is the first a chart's page has, so the page opens on it as R-UI-218's pages
do; the package's address and the lists do not lead to it. Making OCI a format that leads would send an image's reader to an empty
README; a per-kind switch of the address waits for the package that unifies the version pages (above).

### Q-OCI-277 · A Bastion's set-up of a public image repository has no login

Status: **Decided by the development agent** on 2026-11-27 (plan W-40, D13) — selected from the options below; it stands until the
owner objects.

Context: the catalogue's set-up of a public OCI repository told a Bastion's visitor under **Configure** to `docker login … --username
quader` (and `podman login`, `helm registry login`), with "Not needed to pull" beside it, and the Kubernetes fold a comment that a pull
secret needs a credential. R-BAS-104 promises no login line. The interactive login serves only a push, which a Bastion refuses
(R-BAS-095).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The configure templates render nothing for `.Bastion` without `.RequiresAuth`, and the API drops an empty snippet (chosen) | No step Configure on a public image repository's page at a Bastion | Nothing to do is not shown as a step; one rule in the format's templates and one in the renderer, for every format | A reader who wants to push learns it from the main installation's page, not the Bastion's |
| (b) Keep the login and caption it "not needed" | Today's page | No change | A visitor reads a sign-in step for a host that takes no sign-in for a pull and no push; against R-BAS-104 |
| (c) Drop configure snippets for every format at a Bastion | One switch in the core | Simple | npm's `.npmrc`, NuGet's source, APT's source list and generic's functions are needed to install at all |

**Choice:** (a). **Rationale:** a step that says "not needed" is a step a visitor still reads and copies; the format knows which of its
snippets are a login. The empty drop is general: any template whose content depends on the reader may now say nothing. **Applied in the
spec:** R-OCI-030, [bastion.md](../bastion.md) R-BAS-104 and R-BAS-129, [api-and-ui.md](../api-and-ui.md) R-API-030. Code:
[setup.go](../../../internal/formats/oci/setup.go), `renderSnippets` of [setup_snippets.go](../../../internal/api/v1/setup_snippets.go),
[setup-steps.ts](../../../web/src/app/views/setup/setup-steps.ts).

### Q-OCI-278 · The blobs of a withheld image are withheld with it

Status: **Decided by the owner on 2026-12-02** (decision queue D9, H-607; his answer: "a").
The outcome stands; since 2026-12-22 the replay moves the blobs to the trash can with the image
([Q-OCI-359](#q-oci-359--a-replayed-removal-is-refused-by-nothing-and-a-withheld-image-takes-its-layers-with-it)), and the set of names, the serve-facts kind and the area are gone.

Context: the journal replay withholds a manifest after a restore (Q-OCI-33), but the serve check let every blob through, so the layers
of a withheld image stayed downloadable by digest for anyone who may read the name. The malware gate already refuses an infected blob
by itself (R-MAL-013); what was left is content withheld for any other reason, a leaked secret in a layer the sharpest.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) For a name that carries a mark, a blob is served only while a manifest of the name that is not withheld names it; each replica keeps the names with a mark in memory, refreshed through the change log (chosen) | The withheld image is gone as a whole until reinstated or deleted | Closes the case withholding exists for; every other name pays nothing on the hottest route | A shared layer stays served, correctly; the contract's `ServeFactsKey` takes the data ports (version 18) |
| (b) The same rule for every refusal of an image: withheld, the delivery rules, the signature gate, a vulnerability block | Uniform | One rule | A decision over every referencing manifest's gates per blob read on the hottest route; reverses Q-CUR-10 for blobs |
| (c) Keep | Nothing | No work | Live after every replay that withholds |

**Choice:** (a). The delivery rules, the signature gate and the vulnerability block decide blobs as before (Q-CUR-10).

**Applied in the spec:** [R-OCI-033](#r-oci-033--oci-data-in-backups-and-restores). Security: [oci-content.md](../../security/oci-content.md#after-a-restore).

### Q-OCI-279 · An official image of Docker Hub is one package, and a rule of either spelling applies to it

Status: **Decided by the development agent under the owner's rule of 2026-12-02** (no wrong answers), closing H-752 and
[bastion.md](../bastion.md) H-1395 (decision queue #85 and #96).

Its entry in the decision log: [ADR-327](../../decisions.md#adr-327--a-package-name-may-have-two-spellings-in-a-remote-and-every-rule-matches-both).

Context: on a Docker Hub remote without a namespace prefix `nginx` and `library/nginx` are one image, cached, stored and shown as
`library/nginx` (R-OCI-025). Q-OCI-129 decided every read on both spellings and allowed it only when both held. Three answers were wrong:
a grant or a token scope of one spelling was refused for an image it names; a delivery rule or a mirror scope written as `busybox` never met
the stored `library/busybox`, so a block let the image through and an allow-list stored nothing it then served; and every read named two
packages, so a Bastion kept no package answer and asked the main installation once per artifact of every official image.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One package, `library/<n>`: the format decides a read once, on it; every rule is matched on both spellings (an include of either admits, an exclude of either refuses); a delivery rule and an ask are written under the canonical spelling; a registry token's grant names it (chosen) | One name everywhere a person or a Bastion reads one | No rule is silently missed, in either direction; one package per answer; the token service and the handlers agree | The repository model and the decision point learn the format's spellings of a name (a catalog hook) |
| (b) Keep deciding on both spellings and add the other spelling to every include | Grants of one spelling work | No new hook in the decision point | Still two packages per answer (H-1395 stays); an include of `library/*` still refuses `nginx` |
| (c) Canonicalize at writing time: store every rule's pattern with `library/` | Rules meet the stored name | Nothing to match twice | A pattern such as `busy*` has no canonical form; a rule written before keeps the old spelling |

**Choice:** (a). The format's optional `NameSpeller` (`NameSpellings(upstreamURL, name)`) derives the catalog's `Spellings`
([architecture.md](../architecture.md) R-ARCH-008). It is read by:

| Reader | What it does with the spellings |
|---|---|
| OCI's remote handlers | `Authorize` and `PathsAllowed` on `library/<n>` and its paths only (`gateRemote`, `readable`) |
| The decision point (`authz`) | A pattern of a grant, a token scope, a CI grant and an exposure rule matches when it matches either spelling; an exclude of either refuses (`resourceSet.matchesIn`, `globSet.matchEither`) |
| The routing | A pin rule of a virtual repository and a claim in effect in it, on either spelling, decide the Docker Hub member ([Q-OCI-37920](#q-oci-37920--a-claim-or-a-pin-rule-on-either-name-of-an-official-image-decides-both-for-a-docker-hub-member)) |
| The repository model | A global claim of either spelling refuses the image (`remoteRefused`); a package or version rule compiles under the canonical spelling and a section matches either (`rules.Canon.Spelling`) |
| The rules' store and the asks | A rule and an ask are written under the canonical spelling |
| The mirror | Its scope (`remote.mirror.include`) covers a name when a pattern matches either spelling |
| The registry's token service and enforcement point | A grant entry names the canonical spelling; a request is compared on it, the challenge keeps the name the client typed |

A rule row written as `busybox` before this change is read under `library/busybox` when the rule set compiles; no row is rewritten
(pre-alpha, no migration). Through a virtual repository the same holds for its Docker Hub member and for no other
([Q-OCI-29060](#q-oci-29060--a-rule-of-a-virtual-repository-is-read-in-the-names-of-the-member-it-decides)).

**Applied in the spec:** [R-OCI-025](#r-oci-025--remote-repository-docker-hub); [bastion.md](../bastion.md) R-BAS-081;
[remote-curation.md](../remote-curation.md) R-CUR-006. Code: `NameSpellings`, `gateRemote`, `readable` in
[remote_handlers.go](../../../internal/formats/oci/remote_handlers.go); `otherSpelling` and `spellingOf` in
[index.go](../../../internal/authz/index.go), `matchesIn` in [pattern.go](../../../internal/authz/pattern.go); `Spellings` in
[repository.go](../../../internal/repository/repository.go); `Canon.Spelling` in [rules.go](../../../internal/remotecuration/rules/rules.go);
`mirrorScope` in [mirror_host.go](../../../internal/formathost/mirror_host.go); `Grantor.Grant` and `Enforcer.image` in
[grantor.go](../../../internal/api/registry/grantor.go) and [enforce.go](../../../internal/api/registry/enforce.go). Tests:
`TestR_OCI_025_AnOfficialImageIsOnePackageWhicheverSpellingIsTyped`, `TestR_OCI_038_ARuleOfEitherSpellingDecidesAnOfficialImage`,
`TestR_AUTHZ_005_APatternOfEitherSpellingOfAnOfficialImageMatchesIt`, `TestR_REPO_023_AClaimOfEitherSpellingRefusesAnOfficialImage`,
`TestR_CUR_017_TheMirrorsScopeCoversBothSpellingsOfAnOfficialImage`, `TestR_OCI_006_AGrantNamesAnOfficialImageByItsCanonicalSpelling`,
`TestR_BAS_081_TheImageTheHandlersAuthorizeIsTheEnforcementPointsImage`, and through the stack
`TestR_OCI_025_APatternOfEitherSpellingDecidesAnOfficialImage` (`test/integration/ociremote`).

### Q-OCI-280 · A remote links a blob another image name holds instead of fetching it again

Status: **Decided by the development agent under the owner's rule "enterprise defaults, generous"** (decision queue #105), narrowing
[H-714](../../security/oci-remote.md#h-714--a-layer-two-remotes-share-is-fetched-once-per-remote). Docker Hub's pull limits count every blob
fetch, and images of one remote share their base layers.

Context: a blob is the item `<name>/_blobs/<digest>`, so a layer two images of a remote share was fetched once per image name. The open point
was whether that layout allows a link without a copy. It does: an item is a row that names a blob row of the content-addressed store by its
SHA-256 ([blob-store.md](../../developer/blob-store.md)), and the object exists once whatever the number of items. A link is one item row
for the existing blob, the commit a cross-repository mount already uses (`items.CommitLinked`, R-STOR-008); no object is written.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Before the fetch, link when a manifest recorded for the name names the digest and another name of the same remote holds a live item of it (chosen) | One fetch per remote and layer | The name's own manifest proves it owns the digest at the upstream, the digest proves the content; the answer is the bytes the upstream would give | One indexed read per blob miss; a name pulled before its manifest still fetches |
| (b) Link on the digest alone | Any request for a stored digest | Also a blob requested without its manifest | A caller of one name could probe which digests other names hold; a blob the upstream does not serve under the name would be served |
| (c) Store blobs once per repository, not per name | One path per digest | No link needed | Every per-name rule (the withheld blobs of Q-OCI-278, the delivery rules, the sweep) keys on the name; a breaking change of the layout for one saving |
| (d) Across repositories too | One fetch per installation | Saves the most | Other credentials, other rules, another tenant's blob; a caller of one repository would learn of another's content |

**Choice:** (a), same repository only. The remote engine asks the format before a fetch sends anything (the contract's optional
`SharedContent`, [architecture.md](../architecture.md) R-ARCH-008): OCI answers with the first live blob item of another name that holds the
digest when `ReferencedBy` names a manifest of the requested name (`OCISharedBlob`, by `items_blob`). The engine links it when the item
serves its content (`content_status` ok) with the SHA-256 the path names, in the transaction that writes the cache entry, the populate
event and `artifact.cached` (with `linkedFrom`), as a fill's does; the steps before the fetch (the delivery rules, the populate check, the
vulnerability gate) apply unchanged, and every serve check runs on the linked item. The item's `upstream_url` is the address of the
requested name's own blob, never the other name's. The answer is `Cache-Status: quader; hit; stored; detail=shared`; a mirror's pass counts
the item as present, with no bytes. Whatever fails (no such manifest, a damaged source, a failed read) leaves the request to fetch. No
setting, no migration.

**Amended on 2026-12-03 (decision #105b, under D11: a remote serves what it holds while its upstream is down):** the link is also made
when the upstream cannot be asked. A client's miss on a remote that is offline or whose circuit is open is linked and served the same way,
instead of `404 not_cached_offline` or the open circuit's `503`, after the checks a fill passes first (the negative entry, the
populate check, the vulnerability gate); the requested name's own recorded manifest must still name the digest, so another digest is
refused as before. The global offline switch links nothing, since read-only maintenance without cache filling raises it and a link writes
an item (R-OPS-024). A `HEAD` of a blob that is not cached and a mirror's pass are unchanged (`linkOrRefuse` in
[shared.go](../../../internal/proxy/shared.go); `TestR_REPO_025_AnOfflineRemoteOrOneWhoseCircuitIsOpenServesSharedContentItHolds`).

**Applied in the spec:** [R-OCI-023](#r-oci-023--remote-repository-blobs); [repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-025 step 10 and R-REPO-047. Code: `SharedSource` in [remote.go](../../../internal/formats/oci/remote.go), `SharedBlob` in
[store_removal.go](../../../internal/formatdata/oci/store_removal.go), `OCISharedBlob` in
[oci.sql](../../../internal/meta/postgres/queries/oci.sql), `linkShared` in [shared.go](../../../internal/proxy/shared.go) called first
by `fetcher.run` in [fetch.go](../../../internal/proxy/fetch.go), `adapter.SharedSource` in
[remote.go](../../../internal/formathost/remote.go). Tests: `TestR_OCI_023_ABlobIsLinkedOnlyWhenAManifestOfItsOwnNameNamesIt`,
`TestR_REPO_025_AnArtifactWhoseContentTheRepositoryHoldsUnderAnotherPathIsLinkedNotFetched`, and through the stack
`TestR_OCI_023_TwoImageNamesSharingALayerFetchItOnce` (`test/integration/ociremote`).

### Q-OCI-281 · An untagged manifest goes when its mark and its last pull are older than the window

Status: **Decided by the owner** (O1 of W-82, 2026-12-05) for the window and its default, **by the development agent** for the mechanism,
from the plan of W-82 and the owner's rules: values file rules them all (Q-AUTHZ-235), reliability first, no invented options.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A mark the sweep writes, removal when the mark and the last pull by digest are both older than the window; the roots of the unreachable set go with the hook's cascade, only when everything below them is due (chosen) | No write on the push path; a child pulled by digest keeps its index; one way of removal for persons, rules and the sweep | The push path stays as it is; a node that re-pulls by digest is never cut off while it pulls; the cascade's refusals and events apply | The mark is up to one sweep interval late |
| (b) A trigger on the tag items that writes the time a manifest lost its last tag | Exact times | — | A write in every push and delete, and it misses what an index or a referrer makes reachable |
| (c) Removal by the age of the manifest alone | Simplest | — | Removes an image a workload still pulls by digest |

**Choice:** (a). The window is a value per repository (`oci.untaggedManifestRetentionDays`, empty for the installation's), the
configuration's `oci.untagged_manifest_retention` when it declares one, else the administrator's setting kept in `system_state`
(`oci_untagged_manifest_retention`), 90 days until changed; the two values are the owner's ("konfigurierbar", a default of 90 days), no
other knob was added. A run removes at most 10,000 manifests, a constant: it bounds a run and the burst of audit events of the first day
on which many marks are due, and the rest is the next hourly run's. A name without a package row is marked and nothing of it is removed:
the removal needs the lock a push takes first, and every push of a manifest makes the row.

**Applied in the spec:** R-OCI-018, R-OCI-019; [storage.md](../storage.md) (the sweep below the cleanup rules). Code:
[untagged.go](../../../internal/formatdata/oci/untagged.go), [sweep_untagged.go](../../../internal/formatdata/oci/sweep_untagged.go),
[store_settings.go](../../../internal/formatdata/oci/store_settings.go), [oci_untagged.sql](../../../internal/meta/postgres/queries/oci_untagged.sql).

### Q-OCI-282 · A registry token is bound to the installation's incarnation

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

A registry token named an endpoint and a Quader token, never an installation: a copy restored from a backup with the same key ring
accepted the original's tokens while the named token row was live there.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Payload version 3: the MAC and the seal key are derived with `quader registry token v3`, `… seal v3` and the incarnation (chosen) | The incarnation joins the HKDF info | A copy, and the installation after a restore, refuse the other life's tokens at the key ID, without a query | Tokens in flight fail once after a restore; clients ask again on `401` |
| (b) The incarnation as a sealed claim compared at verify | One more claim | A readable reason in the code | The same input, one compare and one claim more |
| (c) A restored copy runs with a key ring of its own | Documented only | No code | Nothing enforces it |

**Choice:** (a). The signer takes the incarnation the replica read at start-up, as the keyspace and the hop mark: a restore runs with
no replica serving (R-BAK-021), so every replica after it reads the new one. A registry token is bound to one incarnation; a Quader token
is not, so a copy still accepts the original's Quader tokens themselves
([H-2883](../../security/backup-and-restore.md#h-2883--a-copy-restored-from-a-backup-accepts-the-originals-quader-tokens)).

**Applied in the spec:** [R-OCI-005](#r-oci-005--registry-tokens), R-OCI-037. Code: `NewSigner` in
[token.go](../../../internal/auth/registrytoken/token.go), its callers in [wire_identity.go](../../../internal/app/wire_identity.go),
[wire_malware_job.go](../../../internal/app/wire_malware_job.go) and [wire_vuln_scanner_call.go](../../../internal/app/wire_vuln_scanner_call.go).
Test: `TestR_OCI_005_ARegistryTokenBelongsToOneIncarnationAndPayloadVersion3`.

### Q-OCI-283 · Payload versions 1 and 2 are refused

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep verifying versions 1 and 2 until their tokens expire | Two more readers | No token in flight fails at an upgrade | A key ID in clear and every claim readable in version 1; two readers of authenticated claims; nothing issued them since 2026-11-26, and Quader is pre-alpha |
| (b) Refuse them (chosen) | Only version 3 is read, by the verifier and by a Bastion's readers | One reader; a token's keys always carry the incarnation | A token issued by the release before fails once; clients ask again on `401` |

**Choice:** (b). A version other than 3 is malformed: `401 invalid_token`, as any invalid token, and the version is named to no client.
A Bastion's readers read version 3 alone, and the Bastion's own anonymous token takes its form (interface version 25,
[bastion.md](../bastion.md) R-BAS-052, R-BAS-094).

**Applied in the spec:** [R-OCI-005](#r-oci-005--registry-tokens). Code: `Verify` in [token.go](../../../internal/auth/registrytoken/token.go),
`registryTokenClaims` in [regtoken.go](../../../internal/bastion/iface/regtoken.go), `anonymousToken` in
[registry.go](../../../internal/bastion/engine/registry.go).

### Q-OCI-284 · One token service and one enforcement point serve every format below `/v2/`

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A token service and an enforcement point of the Ollama format's own | The format answers `/v2/_token` and checks its tokens itself | The OCI code is not touched | A second token format, a second MAC key, a second place where a token's credential is re-checked (R-OCI-005); a Bastion would need to read both |
| (b) The core's token service and enforcement point serve the bound format too (chosen) | Scope names resolve in the bound repository; the routes' actions come from the bound format's routes | One token format, one key ring, one revocation path; a Bastion reads one token | The core learns a second way to resolve a scope and a second credential (the Ollama key's signature) |

**Choice:** (b). The registry token is the core's (R-OCI-003); a second issuer would duplicate the part whose mistakes cost most. What
the bound format adds is a scope resolution and a credential, both small and tested once.

**Applied in the spec:** [R-OCI-043](#r-oci-043--the-registry-roots-services-for-the-format-bound-to-a-host),
[formats/ollama.md](ollama.md) R-OLL-006, [identity-and-authentication.md](../identity-and-authentication.md) R-AUTH-050; ADR-381.

### Q-OCI-300 · A model is known by its config or its artifactType, and the empty config makes no image

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Narrowed by [Q-OCI-364](#q-oci-364--a-manifest-that-calls-itself-a-model-is-an-image-while-it-holds-what-a-runtime-runs): the name alone no
longer makes a manifest a model.

Its entry in the decision log: [ADR-391](../../decisions.md#adr-391--a-model-is-a-kind-of-oci-artifact-never-an-image).

Context: `IsImage` counts a manifest as an image when one layer's type begins with `application/vnd.docker.` or
`application/vnd.oci.image.`, so a Docker model (`application/vnd.docker.ai.gguf.v3`) and an ORAS file (`application/vnd.oci.image.layer.v1.tar`
under the empty config) are scanned as images and fail there [V]. The screens call every model "Other artifact".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A model by its config's media type or its `artifactType`, five configs and three manifest types; the empty config is no image whatever its layers (chosen) | Two fields every producer writes | Each packaging names itself in one field; a modelcar keeps its image config and stays an image; ORAS's artifacts stop failing a scan they never needed | A new packaging needs its types added |
| (b) A model by its layers' media types | Read every layer | Catches a model under an image config | Ollama's layers sit under a Docker image config, a modelcar's model under image layers: the rule would have to guess which wins |
| (c) By an annotation | `org.cncf.model.*` | — | Model Runner's v0.1 config and KitOps write none on the manifest |
| (d) As today | — | Nothing to build | Every Docker model and ORAS artifact a failed scan; models unnamed on the screens |

**Choice:** (a). The packaging is a fact of the version (`metadata.modelPackaging`), so the commands and the facts follow it without
reading the config twice.

**Rationale:** the config is what a runtime reads to decide what it holds; a manifest whose config is a model's or empty is nothing a
container runtime starts, so it is nothing the image scanner can analyse. The development agent would revisit it if a packaging appears
that writes an image config for a model and is no image either.

**Applied in the spec:** R-OCI-047; [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-059.

### Q-OCI-301 · A model's facts are read from its config, not from its weights

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: FULL.md L4 named the facts optional. Model Runner and ModelPack write architecture, parameters, quantisation and format into a
config of a few hundred bytes that the push and `oci-describe` read already for an image (R-OCI-040); a GGUF file holds the same in its
header, inside a layer of gigabytes.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read the config as a third kind of `ConfigKind`, now (chosen) | One reader, the bounds and the gate of R-OCI-040 | About two builder-days; the screens can tell a model by more than its kind | KitOps' config names no parameters or quantisation |
| (b) Read the GGUF header of the weights layer | Ranged reads of the layer | Facts where the config has none | A read of a blob of gigabytes per push; a remote's layer is often not stored |
| (c) None now | The kind and the files only | Less work | A model page says nothing a person chooses a model by |

**Choice:** (a). **Rationale:** the facts a person picks a model by are already in the config the registry reads, at no cost beyond the
reader; (b) duplicates them for KitOps alone. **Applied in the spec:** R-OCI-048.

### Q-OCI-302 · A model's file is named by the path its layer names, else by its role

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The layer's annotated path, else the Kitfile's, else a role word by the media type, numbered for a second layer of a role (chosen) | `model-q4.gguf`, "Weights (GGUF)", "Weights 2" | What a person recognises (R-UI-283); the path the client writes the file to | The path of a KitOps layer depends on the Kitfile's order [I] |
| (b) "Layer n" as an image's part | As R-UI-283 names an image's part | One rule for all | A model's layers are files with names, which the rule throws away |

**Choice:** (a). **Rationale:** a person recognises a model's file by the name its client writes it under, and the role word keeps a
nameless layer readable without a hash. **Applied in the spec:** R-OCI-049; [api-and-ui.md](../api-and-ui.md) R-UI-287.

### Q-OCI-303 · A model's commands are its packaging's clients

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The clients that read the packaging: Docker model → Model Runner; ModelPack → Model Runner and `modctl`; KitOps → `kit`; the empty config → `oras` (chosen) | `clientsOfKind` reads `modelPackaging` | Every command offered works on the artifact | Three more rules beside the chart's |
| (b) Every OCI client on every artifact | No rule | — | `docker pull` of a model fails; four clients offered where one works |

**Choice:** (a). **Rationale:** a command that fails on the artifact it is shown beside is worse than none; the packaging is already a
fact of the version (Q-OCI-300), so the rule costs a lookup. **Applied in the spec:** R-OCI-050.

### Q-OCI-304 · Model Runner is the one model client of the e2e set; the others are proven by their fixtures

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: CLAUDE.md, "Tests stay runnable": a behaviour once, at the cheapest tier; no more data than the assertion needs. The wire of the
four clients was read at their current release (R-OCI-052).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Model Runner (`dmr` v1.2.11, built from its source) in one pod of the set `oci`; `kit`, `modctl`, `oras` and Docker Hub's `ai/` by fixtures the real tools made, `kit`'s chunks replayed in process (chosen) | One client image more, about 150 MB [I] | Model Runner's realm guard and containerd's pusher are behaviour of the client that only the client shows; the other three send what the conformance suite sends | `kit`'s 100 MiB chunks are replayed, not sent by `kit` |
| (b) All four in the e2e set | Four binaries in the image | Every snippet run | Three cases that show nothing the conformance suite does not; `kit`'s chunk path needs a layer above 100 MiB |
| (c) None | Fixtures only | Cheapest | The realm guard of the most used model client unproven |

**Choice:** (a); about 45 s more in the OCI leg [I]. **Rationale:** a client earns a leg only for what its wire shows and nothing
cheaper does; of the four, only Model Runner's realm guard and pusher are such behaviour. **Applied in the spec:** R-OCI-052, R-OCI-050.

### Q-OCI-305 · A model's layer is bounded at 150 GiB on the way in and through a remote

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: Hugging Face enforces 500 GB a file and recommends less than 200 GB; `huggingface_hub` reads at most 50 GB a file over plain
HTTP, so a remote of the format `huggingface` holds 50,000,000,000 bytes (Q-HF-11). Docker Hub's `ai/gpt-oss:120b-f16` is one GGUF
layer of 65,369,017,728 bytes ([llm-models.md](../../projektplan/llm-models.md) §1). An OCI remote holds the system's 10 GiB and a push
`storage.upload.max_size`, 10 GiB, so a 20 GB GGUF layer is refused both ways today.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 150 GiB for an upload session (`storage.uploads.max_size`) and as the format's `DefaultMaxArtifactBytes` of a new remote (chosen) | One number both ways: the most 10,000 parts of 16 MiB hold (156.25 GiB), rounded down | A model that one Quader takes, another Quader's remote of it fetches; the value stands in the field; it admits the models between 128 and 150 GiB, such as Ollama's `qwen3:235b` (one GGUF of 142,154,073,664 bytes) | A remote of images now admits a 150 GiB layer: the quota and the remote's field bound it; 256 GiB of staged bytes hold one such session beside smaller ones |
| (b) 128 GiB | Twice the largest layer Docker Hub's `ai/` serves | Two such sessions in the staged bytes | Refuses a model between 128 and 150 GiB, which a public registry serves today ([formats/ollama.md](ollama.md) R-OLL-010) |
| (c) 64 GiB | — | Four sessions in the staged bytes | 5 % above the largest `ai/` layer of today: the next unquantised model is refused |
| (d) The ceiling of the parts, 156.25 GiB | — | No new number | A value an operator cannot read as a decision: a session that reaches it has no part left to spare |

**Choice:** (a). **Rationale:** the bound must sit above the largest model a public registry serves today, and at or below the parts'
ceiling so the default part size holds it; 150 GiB is that ceiling rounded down, and it admits `qwen3:235b` (132.4 GiB,
registry.ollama.ai on 2026-12-12), which 128 GiB refuses. The OCI remote's `DefaultMaxArtifactBytes` is the same number as the session
bound. It was 128 GiB when decided on 2026-12-11 and became 150 GiB on 2026-12-12, before anything was built. **Applied in the spec:**
R-OCI-051; [storage.md](../storage.md) R-STOR-117.

### Q-OCI-306 · An artifact that is no image, chart or model is offered ORAS

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

Context: Q-OCI-303 gives `oras` to an artifact with the empty config. A list row knows the version's kind (R-OCI-041), not its config:
such an artifact is of the kind `other`, and a signature, an SBOM and an attestation are kinds of their own, which `docker pull` cannot
fetch either.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `oras` for every kind that is no image, chart or model: `other`, `signature`, `sbom`, `attestation` (chosen) | `clientsOfKind` gives the four kinds `oras` | Every command offered works on the artifact; no new fact in the lists | A signature's row offers a pull nobody may need |
| (b) `oras` for `other` alone | The attachments keep Docker and Podman | — | `docker pull` of a signature fails |
| (c) No command for an attachment | The menu is empty there | — | A user who wants the SBOM's file has no command |

**Choice:** (a). **Rationale:** as Q-OCI-303: a command that fails on the artifact beside it is worse than one nobody needs, and ORAS
pulls any artifact of the registry. **Applied in the spec:** R-OCI-050.

### Q-OCI-307 · modctl signs in with a credentials document on standard input

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

Context: `modctl login` reads a password only from a terminal (`terminal.ReadPassword` of `cmd/login.go`, v0.2.3 [V]); a password piped
into it fails. Its `--authfile <file>` reads `{"auths":{"<host>":{"username":…,"password":…}}}`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `printf '{"auths":…"%s"…}' <host> "${QUADER_TOKEN}" \| modctl login --authfile /dev/stdin <host>` (chosen) | The token by reference, through the shell's `printf` into the pipe | The token is on no command line and in no file | One line longer than the others' |
| (b) `modctl login -u quader -p "${QUADER_TOKEN}" <host>` | The token as an argument | Short | The token stands in the process list while the login runs |
| (c) No `configure` for modctl | The user signs in by hand | — | The one client without a sign-in; prompts in a script |

**Choice:** (a). **Rationale:** R-OCI-030 keeps the token in no argument list, as its image pull secret does with the same `printf`, a
builtin of the shells the snippets name, so the token reaches the pipe without a process of its own. **Applied in the spec:** R-OCI-050.

### Q-OCI-310 · An index entry that is no manifest is a blob the index needs

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

Context: BuildKit's cache in the form `image-manifest=false`, or with Docker media types, is an index whose entries are layer blobs and the
cache config [V-live, BuildKit `cache/remotecache/export.go`: "an Index (or Manifest List) of blobs"]. Quader requires every index entry
at `<name>/_manifests/<digest>` [V], so the push answers `400 MANIFEST_BLOB_UNKNOWN`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An entry is what its media type says: a manifest type is a child manifest, any other a required blob (chosen) | One switch in `References`; the check, sweep, fill and plan read the kind they already know | BuildKit's both forms work; nothing is stored that nothing holds | An index of blobs has no platforms to show |
| (b) Accept such entries unchecked | Store the index, skip its blob entries | No new reference kind | A pullable index whose blobs the sweep may remove |
| (c) Refuse, and document `image-manifest=true` | Nothing to build | BuildKit's default is already that form | Older BuildKit and Docker media types fail with a misleading error |

**Choice:** (a). **Rationale:** the distribution specification lets a registry require the targets of a manifest it stores; the media type
is the one fact that says what a target is. **Applied in the spec:** R-OCI-053.

### Q-OCI-311 · A build cache is a kind of its own, no image and never the latest

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects. Revised on
2026-12-25 by [Q-OCI-5740](#q-oci-5740--a-config-takes-a-manifest-out-of-the-image-scan-by-its-bytes-not-by-its-type): the config's bytes
make it no image, not its type.

Context: a cache's image manifest has image layers, so `IsImage` holds it an image [V, `signatures_gate.go`]: it is scanned, its findings can block its pull, and its
tag `buildcache` can be the latest of an image whose tags are no versions.

| Option | For | Against |
|---|---|---|
| (a) Kind `build-cache` known by the config `application/vnd.buildkit.cacheconfig.v0`; no image; never the latest; Buildx's commands (chosen) | A person sees what it is and how to use it; no scan of a build's intermediate layers; no finding blocks a `--cache-from` | One more kind and the `ViewLatestNamer` hook |
| (b) Leave it "other" | Nothing to build | Scanned as an image; offered `oras`, which no one uses for a cache; can stand as the latest |

**Choice:** (a). **Rationale:** a cache is BuildKit's input, not a runtime's; R-VULN-033 scans what a runtime runs. **Applied in the spec:** R-OCI-053.

### Q-OCI-312 · WebAssembly follows the CNCF layout, with wkg as its client

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

Context [V-live 2026-12-12]: `wasm-to-oci` (the catalog's PKG-OCI-016) is unchanged since 2023-02-07 and built on oras-go v0.4.0; the CNCF
TAG Runtime's layout is implemented by `wkg` (v0.16.3 of 2026-11-26), cargo-component, containerd, Spin and wasmCloud.

| Option | For | Against |
|---|---|---|
| (a) Know both layouts; `wkg` the registered client; `wasm-to-oci` not offered (chosen) | What runtimes read today; an old artifact is still named | The catalog names the older tool |
| (b) Register `wasm-to-oci` too | The catalog's wording | A snippet for an unmaintained tool |
| (c) Only "other" with `oras` | Nothing to build | A module looks like any file |

**Choice:** (a). **Rationale:** the plain user needs the client the runtimes agree on; the registry side is content-agnostic already.
**Applied in the spec:** R-OCI-054.

### Q-OCI-313 · wkg's requests are recorded once, and no client of it runs in the e2e set

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

| Option | Cost | For | Against |
|---|---|---|---|
| (a) Record `wkg`'s push and pull once against a local stack; replay only a difference in integration (chosen) | Once; seconds in the area `oci` if any | "Once, at the cheapest tier"; a format adds a constant | A later `wkg` release is not run (H-3342) |
| (b) A `wkg` case in the set `oci` | A client image or binary to pin and fetch; about 15 s per run [I] | The real client | Adds a client to the leg for a wire that oras-go and containerd already show [I] |

**Choice:** (a). **Rationale:** CLAUDE.md's test rules; Q-OCI-304 settled the model clients the same way. **Applied in the spec:** R-OCI-054.

### Q-OCI-314 · An attachment tag that keeps everything it held moves with deploy

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A move that keeps every layer or entry needs `deploy`; any other `overwrite` (chosen) | A second signer needs no right to remove signatures; nothing attached is lost without `overwrite` | A comparison of two manifests on the push |
| (b) Every move of an attachment tag needs `deploy` only | Simple | A `deploy` holder could replace a signature |
| (c) Unchanged: `overwrite` | Nothing to build | Every CI signer must be granted `overwrite` on images too |

**Choice:** (a). **Rationale:** append-only is what Cosign's tag scheme does; the right that guards removal stays where it is. "Kept" is
every descriptor equal in every field, in order, as a prefix: a cosign signature lives in its layer's annotation, so a digest compared alone
would let a `deploy` holder replace it. **Applied in the spec:** R-OCI-055.

### Q-OCI-315 · Foreign by media type only, and no URL is ever fetched

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects. Revises
[Q-OCI-10](#q-oci-10--references-must-exist-except-a-subject-and-foreign-layers)'s "layers with `urls`". **Revised on 2026-12-15 by the
owner's rule** ([Q-OCI-344](#q-oci-344--an-image-with-a-foreign-layer-is-refused-and-foreign-is-the-media-type)): an image with a
foreign layer is refused, so "does not pull offline" (H-3340) became "is not stored"; what is foreign and that no URL is fetched stand.

| Option | For | Against |
|---|---|---|
| (a) Foreign by the four non-distributable media types; `urls` a hint; Quader never fetches them (chosen) | The image specification's rule; a distributable layer is always held; no request to an address a pusher chose | An image with foreign layers does not pull offline (H-3340) |
| (b) Fetch and cache foreign layers (the catalog's PKG-DOCKER-036) | Offline pulls | A request to any address a manifest names; Windows base layers' licences; non-distributable layers are deprecated |
| (c) Unchanged: `urls` make a layer foreign | Nothing to build | A pusher skips the upload of any layer by naming a URL; sizes unchecked (H-600) |

**Choice:** (a). **Rationale:** image-spec v1.1.1 `layer.md` deprecates non-distributable layers and says `urls` do not make one; fetching
an address a pusher wrote is a server-side request Quader avoids everywhere. **Applied in the spec:** R-OCI-056; H-600 narrowed, H-672 closed
(H-600 and H-3340 closed by Q-OCI-344).

### Q-OCI-316 · No tag resolution by push time

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Not offered: a virtual resolves a tag by member order, locals first (chosen) | One rule for every format's virtual (repositories-and-proxy.md); deterministic; no request to every member | The newest push in a later member does not win |
| (b) The newest push across members wins (PKG-DOCKER-040) | A tag pushed to two locals resolves to the newer | A remote's time is its fetch time, not the upstream's push; a request per member per pull; only OCI would resolve so (rules.md §5) |

**Choice:** (a). **Rationale:** the use case, one tag kept current in several places, is replication's (FULL.md block E); member order is the
platform's. **Applied in the spec:** R-OCI-027; [Catalog coverage](#catalog-coverage).

### Q-OCI-317 · Labels stay content of the configuration, not properties

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Labels shown on the version page (built), never copied into properties (chosen) | One copy of a fact; a property stays what a person set (storage.md R-STOR-020) | No search by label |
| (b) Labels written as properties at the push (PKG-DOCKER-042) | A search by label | The pusher's unchecked claim looks like a curated property; the search's `property` filter is not built (M8) |

**Choice:** (a). **Rationale:** [Q-OCI-273](#q-oci-273--an-images-configuration-and-labels-go-to-a-caller-who-may-read-its-config-blob); the
development agent would revisit it when M8's property filter is built and a search by label is asked for. **Applied in the spec:**
[Catalog coverage](#catalog-coverage).

### Q-OCI-318 · No count of kept revisions; a tag's earlier images are shown while they are held

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

Context: the owner chose no caps ([storage.md](../storage.md) Q-STOR-643, 2026-12-06). An overwritten tag's manifest stays pullable by digest
for the untagged retention (90 days by default) [V], but no screen names it, so a person cannot find the image to go back to.

| Option | For | Against |
|---|---|---|
| (a) Record each tag move; show the earlier images while the retention holds them (chosen) | What is kept becomes findable; no new setting; Q-STOR-643 stands | A table and a block |
| (b) A count of kept revisions per tag (PKG-DOCKER-029) | The catalog's setting | A second bound beside the retention and the cleanup rules, which the owner declined |
| (c) Nothing | — | Kept bytes nobody can name |

**Choice:** (a). **Rationale:** the retention already decides how long; only the way to the kept image was missing. **Applied in the spec:**
R-OCI-058.

### Q-OCI-319 · Exposure: the tags are the versions, a digest is exposed by what reaches it

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects. Supersedes
[Q-OCI-23](#q-oci-23--no-exposure-rules-and-no-bastion-for-the-format-in-this-phase)'s statement about exposure rules once R-OCI-057 is built.

| Option | For | Against |
|---|---|---|
| (a) Tags as versions with a comparator range over the tag order; a digest exposed when an exposed tag reaches it (chosen) | A pull by digest, a blob and a referrer follow the tag a rule admits; closes H-642 | A walk of the name's references, cached per revision (H-3341) |
| (b) Names only | Small | A rule cannot hand out `1.x` without `2.x` |
| (c) Tags, and digests unchecked | No walk | A digest of an unexposed tag pulls (H-642 stays) |

**Choice:** (a). **Rationale:** R-EP-018 requires that what a document does not list is not downloadable. **Applied in the spec:** R-OCI-057
(built 2026-12-13), Q-OCI-23, H-642.

### Q-OCI-320 · An OCI chart shows its images and its provenance as a Helm repository's chart does

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The blocks Images and Provenance of Q-UI-2030, read by Helm's readers moved into the shared leaf (chosen) | One chart page whichever format stores it (Q-UI-2030); the provenance `helm push` stores is checked | The readers move (Q-ARCH-1210) |
| (b) Images only | No signature work | A `.prov` stored and never read |

**Choice:** (a). **Applied in the spec:** R-OCI-060; [signatures.md](../signatures.md) Q-SIG-470.

### Q-OCI-321 · A chart's tags keep the format's tag order

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

Context: Helm writes `+` as `_` in a tag and sorts the tags itself [V-live, `pkg/registry/client.go` `Tags`]; the tag order reads `0.2.0_b.1` as
no version [V, `tagorder.Parse`].

| Option | For | Against |
|---|---|---|
| (a) One tag order for every OCI tag (chosen) | A sort key is a function of the tag alone, as the remote's keys in PostgreSQL are | A chart version with build metadata is listed by its time below the versions |
| (b) A chart's `_` read as `+` | SemVer order for such charts | A key that depends on the kind; the stored keys of remotes change |

**Choice:** (a). **Rationale:** Helm picks a version on the client, so the order changes only a screen, for a rare tag [I].
**Applied in the spec:** R-OCI-060.

### Q-OCI-322 · Helm's case runs in the set oci with the runner's helm, through a virtual repository

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

| Option | Cost | For | Against |
|---|---|---|---|
| (a) One case in the set `oci`, helm as every leg installs it [V, `e2e-leg.yml`], through `web/docker` (chosen) | About 10 s, no image | The OAuth2 sign-in, the `.prov` layer, the `_` tag and the union of tags in one run | — |
| (b) In the set `helm` | The same | Helm's leg has helm | A format's behaviour belongs to that format's set (CLAUDE.md) |
| (c) Integration only, requests replayed | About 1 s | Cheaper | The client's choice of the highest tag is the client's code |

**Choice:** (a). **Applied in the spec:** R-OCI-060.

### Q-OCI-323 · A copied tag takes its manifests, blobs, referrers and attachment tags

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The whole closure: children, blobs, referrers and attachment tags of each copied digest (chosen) | A signature gate in the target finds the signatures; PKG-OCI-012 | A larger copy (rows only, no bytes) |
| (b) The image without referrers | Smaller | A promoted image is unsigned in the target |

**Choice:** (a). **Applied in the spec:** R-OCI-059. Of the referrers Quader's own receipt stays behind
([Q-OCI-57110](#q-oci-57110--a-copy-leaves-quaders-receipt-behind-and-the-target-gets-its-own)).

### Q-OCI-326 · wkg signs in through its two variables

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

Context [V, `wkg oci push --help` of v0.16.3]: `wkg` has no login command. It takes `-u` and `-p`, reads `WKG_OCI_USERNAME` and
`WKG_OCI_PASSWORD`, and without them Docker's configuration and credential store.

| Option | For | Against |
|---|---|---|
| (a) `export WKG_OCI_USERNAME=quader` and `WKG_OCI_PASSWORD="${QUADER_TOKEN}"`; without a credential `read -rs` (chosen) | No other client needed; the token by reference, on no command line and in no file; the recording ran so | The variables live as long as the shell |
| (b) `docker login`, whose store `wkg` reads | One sign-in for Docker and `wkg` | Needs the Docker CLI on a machine that builds components |
| (c) `-u` and `-p` on the command line | Explicit | The token in the process list and the shell's history |

**Choice:** (a). **Rationale:** the plain path needs the one client; the snippets keep every token off a command line as the others do.
**Applied in the spec:** R-OCI-054.

### Q-OCI-327 · A component is told by its world and interfaces, not by os

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects.

Context [V, the recording of R-OCI-054]: `wkg` v0.16.3 writes `os` `wasip2` and a `component` member with empty lists for a core module, so
R-OCI-054's first rule ("a `component` or `os` `wasip2`") named every artifact `wkg` pushes a component.

| Option | For | Against |
|---|---|---|
| (a) A component when its config names a target world, an export or an import (chosen) | A core module is named a module; read of the config alone | A component that exports and imports nothing and names no world is named a module |
| (b) Read the layer's preamble (the version field tells a component from a module) | Exact | A read of the layer's bytes, which the facts never read |
| (c) Keep the rule | Nothing to change | Wrong for every core module `wkg` pushes |

**Choice:** (a). **Applied in the spec:** R-OCI-054.

### Q-OCI-328 · A growing move's commit replaces only the content it was decided for

Status: **Decided by the development agent on 2026-12-12** in building package OC-2 — selected from the options below; it stands until the
owner objects. An addition to the frozen format contract (`formats.Commit.MayReplace`, R-ARCH-025): `ContractVersion` stays 24.

Q-OCI-314 is decided on what the tag holds when it is read, outside the commit's transaction; `MayOverwrite` would let the commit replace
whatever another push put there meanwhile.

| Option | For | Against |
|---|---|---|
| (a) The commit names the one content it may replace (`Commit.MayReplace`, `items.CommitSpec.MayReplace`); other content is refused as without `MayOverwrite`, and the tag is decided again (chosen) | Exact: the item store compares under the row lock it already holds | A field of the frozen contract |
| (b) The hook refuses when the name's revision moved since the read | No contract change | Any concurrent push to the name refuses the move, three times at most, then 403 |
| (c) `MayOverwrite` set for the growing move | Nothing to build | A `deploy` holder who races another push replaces content it never read |

**Choice:** (a), recorded as [ADR-455](../../decisions.md#adr-455--a-commit-names-the-one-content-it-may-replace). **Applied in the spec:** R-OCI-055.

### Q-OCI-331 · A tag that is no version is matched by globs alone

Status: **Decided by the development agent on 2026-12-13** in building package OC-6 — selected from the options below; it stands until the
owner objects.

The decision point asks the catalog's versioning whether a version is a pre-release and refuses what it calls no version. The view adapter
calls `latest` no version (Q-OCI-269), so every rule would refuse `latest`, whatever its globs say.

| Option | For | Against |
|---|---|---|
| (a) The catalog's versioning calls a string its view adapter does not rank a version without pre-release when the format's `VersionCanon` takes it; it lies in no range (chosen) | `versions.include: ["latest"]` hands out `latest`; no change of the format contract; npm and NuGet are unchanged (their canon and view parse alike) | A range never admits `latest` |
| (b) The view adapter ranks every tag | One answer | The screens would order `latest` among the versions, against Q-OCI-269 |
| (c) `latest` is never exposed | Nothing to build | The most pulled tag cannot be handed out |

**Choice:** (a). **Applied in the spec:** R-OCI-057; code: `versioning` of [exposure.go](../../../internal/formats/exposure.go).

### Q-OCI-332 · The catalog names the names a rule admits

Status: **Decided by the development agent on 2026-12-13** in building package OC-6 — selected from the options below; it stands until the
owner objects.

| Option | For | Against |
|---|---|---|
| (a) The names a rule admits by `packages` (chosen) | The catalog decides each name on `<name>/_taglist` as it does on every endpoint (R-OCI-016); no read per name | A name whose every tag is outside the range is listed, with an empty tags list |
| (b) Names with an exposed tag | Lists only what pulls | A tags read and a walk per name of every catalog page (500 names), in the core's catalog, which knows no tag |

**Choice:** (a). **Applied in the spec:** R-OCI-057.

### Q-OCI-333 · A tag's earlier image is the content its commit replaced, read under the path's lock

Status: **Decided by the development agent on 2026-12-13** in building package OC-7 — selected from the options below; it stands until the
owner objects. An addition to the frozen format contract (`formats.CommitEvent.ReplacedSHA256`, R-ARCH-025): `ContractVersion` stays 24.

R-OCI-058 records the manifest a moved tag named. The storage hook learns that a commit replaced content (`CommitEvent.Replaced`), not
which.

| Option | For | Against |
|---|---|---|
| (a) The item store hands the hook the replaced content's SHA-256, read from the path's row under the lock it holds (`CommitEvent.ReplacedSHA256`) (chosen) | Exact under concurrent pushes; no read of its own; a tag item's content is the manifest's digest | A field of the frozen contract |
| (b) The handler reads the tag before the commit and passes it on | No contract change | A concurrent push between the read and the commit records the wrong digest; a removal through another road has no handler |
| (c) The hook reads the tag's former version row | No contract change | The row is rewritten by the same hook; a removal deletes it |

**Choice:** (a), recorded as [ADR-456](../../decisions.md#adr-456--a-commit-event-names-the-content-it-replaced). **Applied in the
spec:** R-OCI-058.

### Q-OCI-335 · A provenance layer not stored yet is a check that could not run

Status: **Decided by the development agent on 2026-12-13** in building package OC-9 — selected from the options below; it stands until the
owner objects.

Context: a remote's background fetch stores a chart's provenance layer after the manifest that names it (R-OCI-060), and the job may check
the candidate first [V, the integration case failed without the step that makes it due]; the fetch can fail, or the upstream lack the layer.

| Option | For | Against |
|---|---|---|
| (a) A check that could not run: the attempts and back-off of R-SIG-011, `failed` after the last, which the daily retry of failed checks takes up; a commit of the layer makes it due at once with its attempts anew, also while its check runs ([Q-SIG-494](../signatures.md#q-sig-494--a-check-in-flight-never-undoes-the-arrival-it-waited-for)) (chosen) | The badge says "Not checked yet" and the gate refuses it as not checked, never as malformed; a client's `--verify`, a later fetch or the daily retry ends it | A chart whose upstream lacks the layer spends five attempts a day, each a warning in the worker's log |
| (b) Wait without attempts, as `subject_missing` does, until the layer arrives | No retries | A layer nobody stores leaves the row pending for good, and the daily retry, which takes up `failed` only, never sees it |
| (c) `malformed`, as before | Nothing to build | A valid provenance is refused, and no retry takes it up (H-3374, closed by this decision) |

**Choice:** (a). **Applied in the spec:** R-OCI-060; [signatures.md](../signatures.md) R-SIG-011, R-SIG-026, and there, since OC-10,
the layer of a cosign, Notation or Sigstore signature manifest too, whose commit finds the signature through the manifests that name it
([Q-SIG-474](../signatures.md#q-sig-474--a-signature-layers-commit-finds-its-signature-through-the-manifests-that-name-it)), and since
OC-11 a signature manifest a referrers tag lists before it is stored; the job, not the OpenPGP check, tells an object not stored yet
([Q-SIG-496](../signatures.md#q-sig-496--an-object-recorded-before-it-is-stored-is-a-check-that-could-not-run)).

### Q-OCI-336 · A closure item the source cannot give refuses the version item by item

Status: **Decided by the development agent on 2026-12-13** in building package OC-8 — selected from the options below; it stands until the
owner objects.

Context: a remote's cache holds what clients pulled: a platform nobody pulled, or a layer of a pulled one, is not stored. R-STOR-119 answered `409` for a closure item the source does not hold, for the
whole request.

| Option | For | Against |
|---|---|---|
| (a) `ClosureItem.Refusal`: the format names the item with its refusal, the platform reports it per item and the other items of the unit as "not copied" with the first refusal's code (chosen) | The caller reads which platform or layer is missing (`oci_not_cached`) and that the rest waits for it; a request of several versions copies the others | A field of the format contract (ADR-489) |
| (b) The format answers an error for the version | Nothing to build | One code for the version, without the item; the request's other units are refused with it |
| (c) Copy what the cache holds | A partial image in the target | A pull of the missing platform fails in the target, which has no upstream to fill it |

**Choice:** (a). **Applied in the spec:** R-OCI-059; [storage.md](../storage.md) R-STOR-119; [architecture.md](../architecture.md) R-ARCH-008.

### Q-OCI-337 · A copied manifest's rows are the source's under the target name

Status: **Decided by the development agent on 2026-12-13** in building package OC-8 — selected from the options below; it stands until the
owner objects.

Context: a push writes a manifest's row and references from the manifest's bytes and, later, its configuration's facts (R-OCI-040). A copy
links the same bytes.

| Option | For | Against |
|---|---|---|
| (a) One statement copies each row and its references under the target's repository and name; a row the target holds stays (chosen) | No byte is read (the object store counts no request); the facts, the attachment and image marks and the blobs list are the same bytes' | A copied row repeats a source's decision about bytes the target did not read itself |
| (b) The target parses every copied manifest again | Each row is the target's own reading | Reads every manifest from the object store; contradicts R-STOR-119's metadata-only copy |

**Choice:** (a). The untagged mark stays the target sweep's to set; a configuration the source has not read is read by the describe task in
the target as for a push. **Applied in the spec:** R-OCI-059.

### Q-OCI-338 · The target name and tag are checked as a push checks them

Status: **Decided by the development agent on 2026-12-13** in building package OC-8 — selected from the options below; it stands until the
owner objects.

| Option | For | Against |
|---|---|---|
| (a) A target name or tag a push would refuse answers the push's code (`oci_name_invalid`, `oci_tag_invalid`); an attachment tag is neither a source nor a target version (`404`, `oci_tag_invalid`): it comes with its subject at its own name (chosen) | The target holds only what a client could have pushed; an attachment tag keeps naming its subject's digest | A signature alone is not promoted on its own |
| (b) Accept any name and tag the item paths can hold | Fewer checks | A tag no client can pull; an attachment tag renamed away from the digest it names |

**Choice:** (a). **Applied in the spec:** R-OCI-059.

### Q-OCI-339 · A restore from the trash journals the manifests it brings back

Status: **Decided by the development agent on 2026-12-14** in building package M8-P2 — selected from the options below; it stands until the
owner objects. **Built.**
Superseded on 2026-12-22 by
[Q-OCI-358](#q-oci-358--an-images-files-follow-the-platforms-journal-and-a-push-is-journaled-by-the-file-it-was-about): the item store journals the restore, and the event
`oci.manifest.restored` is gone.

Context: the deletion of a manifest is journaled when it goes to the trash (storage.md Q-STOR-760). A restore from the trash brings the
manifest back; a later restore of a backup taken before the deletion replays `oci.manifest.deleted` and withholds an image a person
restored on purpose [V, `replayManifestDeleted`].

| Option | For | Against |
|---|---|---|
| (a) The restore writes `oci.manifest.restored`, journaled, per manifest it brings back; its replay lifts the mark only while the manifest row and an item with the digest are stored, as the reinstate does (chosen) | The replay in the journal's order ends where the installation was; never admits other bytes | One more event and replay handler |
| (b) Journal nothing; the administrator reinstates after a restore | Nothing to build | An image restored from the trash is withheld after every backup restore until someone acts |
| (c) The restore deletes the deletion's journal entry | No second event | The journal is append-only and already shipped to the object store |

**Choice:** (a), as Ansible's `ansible.tombstone.cleared` did for its tombstone. The Bastion feed yields no entry for the event: a restore widens what is served, as a
publish does, and a Bastion's negative entry for the name ends after `negative_period` (bastion.md R-BAS-024). **Applied in the spec:** R-OCI-033; [storage.md](../storage.md) R-STOR-023.

### Q-OCI-340 · A manifest in the trash can holds nothing against a deletion

Status: **Decided by the development agent on 2026-12-14** after CI's conformance run of v0.287.0 — selected from the options below; it
stands until the owner objects. **Built.**

Context: since the trash can (storage.md R-STOR-022, Q-STOR-745), a client's manifest `DELETE` in a local repository moves the manifest
to the trash and keeps its rows (R-OCI-007), and the refusal of R-OCI-018 read every row: the distribution specification's content
management sequence (the manifest's `DELETE`, then its blobs' `DELETE`) answered `409 DENIED` for the blobs, and the blobs stayed
served [V, CI run 49182205359, `TestOCIConformance/local`].

| Option | For | Against |
|---|---|---|
| (a) The refusals count only live manifests; a restore of a manifest whose config, layer or child is not live, or of a tag whose manifest is not, is refused with `oci_manifest_blob_unknown` and the unit stays in the trash (chosen) | The registry answers as the specification asks; a restore never serves a manifest over a missing item; the person restores what it names first | A restore can be refused, and the order matters |
| (b) A client's `DELETE` removes for good | The protocol unchanged | A person's delete loses the trash can (Q-STOR-745 sends it there) |
| (c) Keep refusing | Nothing to build | Not conformant: a client cannot delete the blobs of an image it deleted |

**Choice:** (a). Only a manifest whose item is in the trash can and not live releases what it names; a row whose item is missing
altogether still holds, as a push in flight does. The cascades still count a trashed manifest: a child or a referrer that a trashed index names stays live, so the
index's restore finds it. A manifest whose row records a foreign layer is refused its restore (R-OCI-056, Q-OCI-346). The twin's cases in
`internal/formats/oci/trash_refs_test.go` hold the four paths; the conformance suite (R-OCI-035) the protocol. **Applied in the spec:**
R-OCI-018's table, the trash bullet of R-OCI-007.

### Q-OCI-341 · A chart's README and values are read once per digest and replica

Status: **Superseded on 2026-12-15 by [Q-OCI-348](#q-oci-348--a-charts-readme-and-values-are-read-once-and-kept-with-the-manifests-row)**
(the text is kept with the manifest's row; the cache `chart_files` and `internal/formatdata/chartfiles` are gone). It was decided by the
development agent on 2026-12-14 (package SW-4, [oci-image-facts.md](../../security/oci-image-facts.md) H-2462 closed),
[ADR-574](../../decisions.md#adr-574--a-charts-files-are-kept-in-one-replica-cache-by-the-archives-digest-which-the-oci-and-the-helm-data-ports-share);
the text below is kept as it was decided.

Context: `chartDocs` opened the content layer and walked it on every view of a chart's page; the walk inflates what it skips, up to the
256 MiB declared, so a chart whose first entry is 250 MiB of zeros cost about 76 ms of CPU per view (H-2462, measured 2026-11-30).

| Option | For | Against |
|---|---|---|
| **(a) The files read (`chartarchive.Files`) kept in the registered cache `chart_files` by the layer's SHA-256, 1,024 entries and 16 MiB per replica, shared with the format `helm`; a failed read of the blob not kept (chosen)** | A digest names one content: no invalidation, every replica answers alike; the repository's hold and the reader's decision are still asked first on every view | 16 MiB per replica; a reader who cycles through more charts than it holds still costs a walk per view (H-3677) |
| (b) The archive's bytes kept | The walk could ask for other members later | Up to the archive's size per entry for 128 KiB of use, and the walk still runs per view |
| (c) A bound on the bytes the walk skips | No memory | Still a walk per view; a chart with a large first file before its README loses its README |

**Choice:** (a). **Applied** until Q-OCI-348: `chartDocs` of `view_facts.go` through the port's `ChartFiles`, the package
`internal/formatdata/chartfiles` (removed).

### Q-OCI-342 · A rule on a remote OCI repository selects the tags it lists and removes them as the cache evicts

Status: **Decided by the development agent on 2026-12-15** (package SW-19, [storage.md](../storage.md) H-2577 closed) — selected from the
options below; it stands until the owner objects. **Built.** [storage.md](../storage.md) R-STOR-039.

Context: a remote repository keeps a tag as the metadata cache entry `<name>/_tags/<tag>` (R-OCI-036), not as a version row, so a cleanup
rule on it selected nothing, while the owner's answer to O2 of W-82 lets a rule clean a remote's cache.

| Option | For | Against |
|---|---|---|
| (a) The unit is each tag the repository lists (`oci_remote_tags`), named by the negative id of its entry as the listing names it; its removal is the entry and what no other tag entry of the name reaches, as the cache's eviction removes (chosen) | The rule selects what the screens show, by the same conditions and protections; a removal never takes what another cached tag, a pin by digest or another repository needs; the next pull fetches it again | The reachability is computed per image name at each evaluation (the name's entries, manifest rows and items) |
| (b) Every tag entry, listed or not | Cleans what a `HEAD` stored | Selects tags nobody sees: an attachment tag, a tag fetched by a `HEAD` alone |
| (c) Refuse a rule on a remote OCI repository | Nothing to build | Against O2: the operator's way to bound such a cache stays the unused-cache expiry alone |

**Choice:** (a). A removed manifest's attachment tags (R-SIG-024) go with it; a remote keeps no trash can (R-STOR-045); a mirror fetches
a removed tag again on its next pass (R-REPO-050). **Applied:** [cachedtags.go](../../../internal/cleanup/cachedtags.go), which cleans a remote
Ollama repository's tags as well ([ollama.md](ollama.md) Q-OLL-64); tests in R-STOR-039.

### Q-OCI-343 · A mark and an exception on a cached tag name its cache entry

Status: **Decided by the development agent on 2026-12-15** (package SW-19) — selected from the options below; it stands until the owner
objects. **Built.** Migration `00278_cleanup_cached_tags.sql`.

Context: a rule's mark and a person's exception (storage.md R-STOR-041) name a version row or a file item; a cached tag has neither.

| Option | For | Against |
|---|---|---|
| (a) A third column `entry_id` on `cleanup_marks` and `cleanup_exceptions`, deleted with the entry (chosen) | A revalidation that stores a moved tag's new document keeps the entry, its mark and its exception; an eviction takes them along | One more nullable column and check |
| (b) The manifest's item | No schema change | Two tags of one digest share a mark; a moved tag loses its mark and keeps the old manifest's |
| (c) No marks on cached tags | Nothing to build | A rule that schedules deletions cannot mark a remote's tags; the page shows no scheduled deletion |

**Choice:** (a). The API names the tag by the negative id of its entry wherever it names a version (the version page's `cleanup`, a
run's items, a rule's marks); keeping a marked tag (`POST /api/v1/cleanup-marks/{markId}/keep`) writes the exception on the entry.

### Q-OCI-344 · An image with a foreign layer is refused, and foreign is the media type

Status: **Decided by the owner on 2026-12-15** (package LO-120; his rule: "Unter keinen Umständen wird ein Client an einen Remote
außerhalb von Quader weitergeleitet.", and on foreign layers: "(a) Solche Images ablehnen"). **Built.** Revises
[Q-OCI-315](#q-oci-315--foreign-by-media-type-only-and-no-url-is-ever-fetched) and
[Q-OCI-10](#q-oci-10--references-must-exist-except-a-subject-and-foreign-layers).

Context: a client pulls a foreign layer from the `urls` of its descriptor, never from the registry. An image that has one sends every
pull to an address outside Quader, which the owner's rule forbids.

| Option | For | Against |
|---|---|---|
| (a) Refuse the image (chosen by the owner) | No client is sent outside Quader; nothing to fetch, nothing to check | Windows base images and the like cannot be kept |
| (b) Fetch the layer from its `urls` and serve it | The image pulls | A server-side request to an address the pusher wrote; the layer's licence forbids redistribution |
| (c) Store it and keep sending clients to `urls` (the state before) | Nothing to build | Breaks the owner's rule |

**What is foreign** is decided by the media type, not by `urls`: the image specification says a layer with `urls` is not thereby
non-distributable [V-live, image-spec v1.1.1 `layer.md`], and BuildKit's cache manifests put `urls` on ordinary layers; a rule by
`urls` would refuse those and let a foreign type without `urls` through. A layer with `urls` and another type must be pushed like any.

**Error:** the existing `MANIFEST_INVALID` of the distribution specification, its detail naming the descriptor and saying its bytes are
outside the registry; no new code (`oci_manifest_invalid` in the API). A remote's fill answers 502 with the same detail, because the
fault is the upstream's.

**Applied in the spec:** R-OCI-056 (rewritten), R-OCI-013 steps 3 and 4, PKG-DOCKER-036; H-600 and H-3340 closed.

### Q-OCI-345 · An index keeps its platforms; only the one with a foreign layer is refused

Status: **Decided by the development agent on 2026-12-15** (package LO-120) — selected from the options below; it stands until the owner
objects. **Built.**

Context: a multi-platform image (an index) often has one Windows platform with a foreign base layer beside Linux platforms without one.
The index names manifests, not layers.

```mermaid
flowchart LR
  I[index] --> L[linux/amd64]
  I --> A[linux/arm64]
  I --> W["windows/amd64<br/>foreign layer"]
  L --> S1[served]
  A --> S2[served]
  W --> R["refused<br/>400 / 502, never stored"]
```

| Option | For | Against |
|---|---|---|
| (a) Refuse the platform manifest only (chosen) | The least refusal that sends no pull outside Quader: the other platforms pull; nothing extra to check, since every child passes the parse on its own | A client asking for the refused platform gets a refusal, not "no such platform" |
| (b) Refuse the whole index | One rule | Every Linux pull of a multi-platform image fails for a platform it never asked for; a remote must read every child before it serves the index |
| (c) Serve the index without the refused child | A client sees only what it can pull | The index's digest changes; a signature or a pin by digest breaks |

**Choice:** (a). Local: the index cannot be pushed until its children are stored, so one with a refused child is refused
`MANIFEST_BLOB_UNKNOWN` naming that child. Remote: the index is filled, each child at its own pull, the refused one with 502. Mirror:
the refused child is left out of the plan, the index and the other children are planned.

### Q-OCI-346 · What is stored already is refused by the layers its row records

Status: **Decided by the development agent on 2026-12-15** (package LO-120) — selected from the options below; it stands until the owner
objects. **Built.** By the brief: not served from the day this lands, the read answering as the push would; no migration step, no
cleanup job.

| Option | For | Against |
|---|---|---|
| (a) Check the layer media types the manifest's row records, at each serve (chosen) | One indexed lookup; no migration; works for a local repository, a remote's cache and a virtual repository's members alike | Sees only what the row records (H-3740) |
| (b) Parse the stored manifest at each serve | Sees every descriptor | Reads the manifest's bytes from the object store before every answer |
| (c) Mark the rows by a migration | One read | A migration and a job the brief rules out; a restore from an older backup would bring unmarked rows back |

**Choice:** (a), query `OCIServeFacts` over `oci_manifests.blobs`. A local pull costs no statement more (the second item
lookup of the serve was folded into the first); a remote's pull and each copied or restored manifest one more.

- **Pull:** local 400, a remote's cache 502, a virtual repository answers what its member answers.
- **Copy** (R-STOR-119): the manifest is refused with `oci_manifest_invalid` naming the layer, the copy's existing refusal; its blobs
  are copied as any.
- **Restore** from the trash can: refused with `oci_manifest_invalid` naming the layer; the manifest stays removed.

### Q-OCI-347 · A Bastion passes the refusal through and keeps nothing of it

Status: **Decided by the development agent on 2026-12-15** (package LO-120) — read from the code, nothing built.

A Bastion forwards a manifest pull to the main installation; the refusal (400 or 502) carries the answer class `pass`
(`classOf`, [mark.go](../../../internal/api/bastionmark/mark.go)), and `onPass` of
[forward.go](../../../internal/bastion/engine/forward.go) keeps no answer but a 403, so the caller in the DMZ receives the refusal
unchanged and the Bastion stores none of it. A Bastion never reads `urls`. What a Bastion cached before this change is served until it
revalidates (H-3740).

### Q-OCI-348 · A chart's README and values are read once and kept with the manifest's row

Status: **Decided by the development agent on 2026-12-15** (package LO-49, [oci-image-facts.md](../../security/oci-image-facts.md)
H-3677 closed) — selected from the options below; it stands until the owner objects. **Built.** R-OCI-042,
[ADR-670](../../decisions.md#adr-670--a-charts-readme-and-values-are-kept-with-its-row-not-in-a-replica-cache), replaces
[Q-OCI-341](#q-oci-341--a-charts-readme-and-values-are-read-once-per-digest-and-replica).

Context: the cache of Q-OCI-341 read a chart's package once per digest and replica, so a reader who requested more chart pages than it
held, one after the other, still cost an inflation per view, and concurrent first views each inflated (H-3677).

| Option | For | Against |
|---|---|---|
| **(a) The text read (`chartarchive.Docs`) kept as JSON in a column `chart_files` of `oci_manifests`, beside the content layer's digest `chart_layer`; read at the push from the repository, else by the job `oci-describe` the layer's commit queues (chosen)** | Read once per manifest, by the push or a worker; a view reads one row; a copy carries the column; the job and the task `describe` exist for the configuration already | At most 128 KiB of text and its JSON per chart manifest in the database (a check bounds the column at 1 MiB) |
| (b) A table of its own by the layer's SHA-256, shared by every manifest and the format `helm` | One row per content | A table and its own removal when the last row that names it goes; the hold and the reader's decision are per repository anyway |
| (c) Keep the cache, larger | No schema | Still a walk per view past its size, per replica |

**Choice:** (a). The flow:

```mermaid
flowchart LR
  push[push of the manifest] -->|layer held| read[ReadDocs of the content layer]
  push -->|layer not held yet| wait[row with chart_layer, chart_files NULL]
  blob[commit of the layer's blob] -->|QueueBlobReads| job[job oci-describe]
  wait --> job
  task[task describe] -->|OCIUndescribedManifests| job
  job --> read
  read --> row[(oci_manifests.chart_files)]
  copy[copy, promotion] -->|OCICopyManifests| row
  view[version page, README] -->|TagFacts with facts| row
```

`OCIPutManifest` takes the text over from a manifest of the repository and name with the same `chart_layer`, as it takes a configuration's
facts over, and a row recorded already keeps what it holds. A copy carries the column (`OCICopyManifests`) and queues `oci-describe` for a
copy the source had not read (`OCIUnreadAmong`); a manifest in the trash keeps its row, so its restore keeps the text. **Applied:**
[docs.go](../../../internal/formats/chartarchive/docs.go) (`ReadDocs`, `Docs`), `readStoredChart` of
[image_facts.go](../../../internal/formats/oci/image_facts.go), `chartDocs` of
[view_facts.go](../../../internal/formats/oci/view_facts.go), `describeChart` of
[describe.go](../../../internal/formatdata/oci/describe.go), `QueueBlobReads` and `CopyManifests` of
[store_manifests.go](../../../internal/formatdata/oci/store_manifests.go), the statements `OCIChartWaiting`, `OCIPutChartFiles` and
`OCIUnreadAmong` of [oci_manifests.sql](../../../internal/meta/postgres/queries/oci_manifests.sql), migration
[00286](../../../internal/meta/postgres/migrations/00286_chart_files.sql). Tests:
`TestR_OCI_042_APushKeepsAChartsReadmeAndValuesAndThePageReadsTheRow` (unit, milliseconds, an archive of a few KiB),
`TestR_OCI_042_TheDescriptionReadsAStoredChartsContentLayer` (unit, microseconds),
`TestR_OCI_042_TheStoredDocumentSaysWhatTheArchiveDecided` (unit, milliseconds, an archive of 300 KiB of zeros),
`TestR_OCI_042_AChartsPageShowsItsFactsReadmeAndValues` (integration, area `oci`).

### Q-OCI-349 · A chart stored before its text was kept is read by the task describe, not by its page

Status: **Decided by the development agent on 2026-12-15** (package LO-49) — selected from the options below; it stands until the owner
objects. **Built.** R-OCI-042, [Q-OCI-348](#q-oci-348--a-charts-readme-and-values-are-read-once-and-kept-with-the-manifests-row).

Context: a chart manifest stored before Q-OCI-348 has no `chart_files`; neither has one whose job `oci-describe` ended after its
attempts. Migration 00286 records the content layer's digest of every stored chart manifest from its row's `blobs`.

| Option | For | Against |
|---|---|---|
| **(a) The page shows neither until the task `describe`, which a worker queues when it starts and an administrator can run, queues `oci-describe` for the row (chosen)** | The page never opens a layer, so no reader can make a replica inflate one; the task exists for configurations a job left, and finds these rows by the same statement | After an upgrade a chart's README and values are missing until the worker's first run has read them |
| (b) The page reads the layer once and writes the row | The text is there at the first view | A view writes, and the first view of every old chart is again an inflation a reader triggers, which H-3677 was about |

**Choice:** (a). Pre-alpha, there is no installation whose old rows would wait long, and a worker's start runs the task. **Applied:**
`OCIUndescribedManifests` and `OCIDescribeTarget` of [oci_manifests.sql](../../../internal/meta/postgres/queries/oci_manifests.sql);
`TestR_OCI_042_AChartsPageShowsItsFactsReadmeAndValues` (integration, area `oci`) empties a row and sees the task read it.

### Q-OCI-352 · A remote that passes artifacts through keeps a tag's manifest and passes the rest

Status: **Decided by the development agent on 2026-12-16** (package LO-10) — selected from the options below; it stands until the owner
objects. **Built:** `PassThrough` of [format.go](../../../internal/formats/oci/format.go), `PassArtifact` of the kit's delivery fixture
(check 32 asks the manifest of 2.0.0 by its digest), `SignatureFetchRemote` and `VulnImageDiscover` (Q-REPO-616, Q-REPO-617).

Context: [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595. A tag's manifest is a metadata document (R-OCI-022)
that the engine stores whatever the remote's `storeArtifacts` says, with its digest as an alias, and its commit writes the manifest's row; a
manifest by digest and a blob are artifacts and every route asks the remote engine for them. What reads a stored copy afterwards is the
background: the fetch of an image's signatures stores manifests and layers, and the image scanning reads stored layers.

| Option | For | Against |
|---|---|---|
| **(a) Declare pass-through; the tag's manifest stays a stored document, everything else passes through; the background fetch of signatures and the image scanning leave such a remote out, and the save refuses `onMissingData: block` beside it (chosen)** | A pull by tag is served as before within the tag's period; the layers, the bulk of an image, are never stored; no job fails on a copy it cannot have | The remote shows no signature a client did not fetch and no finding of its images ([H-3843](../../security/image-scanning.md#h-3843--an-image-a-remote-passes-through-is-never-scanned)) |
| (b) Pass the tag's manifest through as well | Nothing of an image is stored | Every pull asks the upstream for the tag, against Docker Hub's pull limit, and no row names the image, so its versions are not listed |
| (c) Do not declare it | Every image is stored, scanned and its signatures fetched | A remote next to another cache stores every layer again |

**Choice:** (a). **Applied:** R-OCI-022, [repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-595's table, Q-REPO-616,
Q-REPO-617.

### Q-OCI-353 · A tag named by a digest is no version of the upstream catalogue and shows as a flag of the version it belongs to

Status: **Decided by the development agent on 2026-12-19** (package LOOKUP-POLISH) — selected from the options below; it stands until the
owner objects. **Built:** `withoutDigestTags` of [catalogue_attachments.go](../../../internal/formats/oci/catalogue_attachments.go), the
platforms' digests of `hubTags` in [catalogue.go](../../../internal/formats/oci/catalogue.go), the flag words of
[upstream-words.ts](../../../web/src/app/features/repositories/upstream/upstream-words.ts).

Context: measured on 2026-12-19 through the tab Upstream of a Docker Hub remote. `bitnami/redis` answered 66 versions, 64 of them
`sha256-<64 hex>.metadata`, the first rows of the list; on Docker Hub's own API the same image also carries `.sig` and `.att` tags of the
image's digest and of a platform manifest's digest. Q-OCI-268 left out only the attachment tag of R-SIG-024 (`.sig`, `.att`, `.sbom` or
none), whose grammar also decides what a push, the tags list and the signature checks do. `nginx`, `library/redis`, Quay's
`coreos/etcd` and ghcr.io's `stefanprodan/podinfo` carry no such tag.

```mermaid
flowchart LR
  T["the upstream's tags"] --> D{"named sha256-&lt;64 hex&gt;…?"}
  D -- no --> V["a version"]
  D -- yes --> X["left out of the list and the count"]
  X --> F{"the API tells digests?<br/>(Docker Hub, Quay)"}
  F -- "yes: a tag's digest<br/>or a platform's (Docker Hub)" --> B["a flag of that version:<br/>Signature · Attestation · SBOM · Attachment"]
  F -- no --> N["nothing shown"]
```

| Option | For | Against |
|---|---|---|
| **(a) The catalogue leaves out every tag `sha256-<64 hex>` with any `.<suffix>` or none, from the list and the count; where the API tells each tag's digest and its platforms' digests, every tag of that digest gets a flag (`signature`, `attestation`, `sbom`, else `attachment`); the protocol's grammar stays (chosen)** | The list shows only what a person pulls; what is attached stays visible at the version it belongs to, without a hash (R-UI-283); a client's pull, the tags list and the stored listing are untouched | Two grammars: the catalogue's is wider than R-SIG-024's; the tags list path (more than five pages, ghcr.io, GitLab, a registry without a preset) shows no flag |
| (b) Sort such tags last behind a disclosure "Attachments" | Nothing hidden | A person still scrolls past or opens hashes they cannot read; the count still counts them |
| (c) Widen R-SIG-024's grammar to any suffix | One grammar | Changes what a push of such a tag records and what a remote lists (migration 00122, the SQL of Q-OCI-268), which this package keeps untouched |

**Choice:** (a). **Applied:** R-OCI-038, the `flags` of `UpstreamVersion` in [openapi.yaml](../../../api/openapi.yaml). Tested by
`TestR_OCI_038_ATagNamedByADigestIsAFlagOfItsTagNotAVersion` (unit, milliseconds, a cut Docker Hub answer of 2.7 KB) and the spec of the tab
(`R-CUR-007 an image's tag carries what the upstream attaches to it as words`).

### Q-OCI-354 · The attachments Docker Hub's pages tell flag their tags; the rest come from the tags list without flags

Status: **Decided by the development agent on 2026-12-19** (package OCI-PAGES) — selected from the options below; it stands until the
owner objects. **Built:** `hubTagsPage`, `tagsRead.versions` of [catalogue_tags.go](../../../internal/formats/oci/catalogue_tags.go).

Context: an image with more than 500 tags left Docker Hub's API after five pages and was listed from the tags list alone, which tells no
digest: Bitnami's and Chainguard's images, which carry the most attachments (642 and 751 tags, most of them `sha256-…`, measured on
2026-12-19), showed none of the flags of Q-OCI-353.

| Option | For | Against |
|---|---|---|
| **(a) Keep the rows of the five pages read, with their facts, and add the tags only the tags list names, without facts (chosen)** | The 500 newest tags keep their time, size, platforms and flags; the API answers newest first, so the attachments of the images a person pulls are among them; one request more for the rest (`n=10000`) | An older tag beyond the pages shows no flag, time or size |
| (b) Read Docker Hub's API whole | Every tag with its facts | nginx's 1,465 tags take 15 requests instead of 6 at every period, within a budget of 30 a person |
| (c) As before: the tags list alone above 500 tags | One source | The flags never show on the images that have them |

**Choice:** (a). **Applied:** R-OCI-038. Tested by `TestR_OCI_038_DockerHubsPagesFlagTheirTagsAndTheTagsListAddsTheRest` (unit,
milliseconds, the recorded bitnami/redis answer of 2.7 KB with four pages of one row and a tags list).

### Q-OCI-355 · An image's tags are read whole in the largest pages the upstream gives and kept per replica

Status: **Decided by the development agent on 2026-12-19** (package OCI-PAGES) — selected from the options below; it stands until the
owner objects. **Built:** `Package` of [catalogue.go](../../../internal/formats/oci/catalogue.go), `gatherTags`, `readTagsOn`,
`tagsPageOf` of [catalogue_tags.go](../../../internal/formats/oci/catalogue_tags.go), the keeper's lists of
[remote-curation.md](../remote-curation.md#q-cur-299--a-list-the-budget-stops-is-answered-in-part-and-read-on-where-it-stopped).

Context: the owner, 2026-12-18: "Jedes mal wenn ich auf irgendeinen remote gehe und ihn das erste mal ausprobieren möchte, sagt er mir,
er kann nicht finden wonach ich suche." On 2026-12-19 every lookup of ghcr.io's `sigstore/cosign/cosign` answered
`429 catalogue_budget_exhausted`, and a retry of Quay's `coreos/etcd` read every page again: each call, and each page of the tab, read
the whole tags list anew. One request each, with the anonymous token, on 2026-12-19:

| Upstream | Asked | Answered |
|---|---|---|
| ghcr.io, `sigstore/cosign/cosign` | `tags/list?n=1000` and `?n=10000` | 1,000 tags each (67 KB, 0.22 s) and a `Link` to the next page; the first page holds `v1.6.0`, 315 commit tags and 684 `sha256-…` tags: ghcr.io lists in no order |
| Quay, `coreos/etcd` | `tags/list?n=1000` | 100 tags (1.1 KB, 0.51 s) and a `Link` with `n=100` |
| Docker Hub, `library/nginx` | `tags/list?n=10000` | all 1,465 tags in one page, no `Link` |

| Option | For | Against |
|---|---|---|
| (a) Ask each upstream for the largest page it gives | Docker Hub's list in one request | ghcr.io and Quay give no more than they gave; a retry still reads everything |
| (b) Keep an image's read tags per replica, bounded, read again after the period, and resume a stopped read | The next page and a retry cost nothing; a big image is read across calls instead of never | A replica keeps up to a quarter of `cache_bytes` per image |
| (c) Cap the pages one lookup reads and say "N of more tags read" | Always an answer | Shows a part where the whole could be read |
| **(a), (b), and (c) only where a read stops (chosen)** | Each upstream read where it tells most per request (Docker Hub's tags list at `n=10000`, Quay's API whole, since its tags list gives 100 a page too); what is read is kept, a stopped read goes on where it stopped, and only a read the budget stops answers its part, marked | One more mechanism in the keeper |

**Choice:** (a), (b) and (c) where a read stops. Docker Hub's tags list is asked for 10,000 tags a page, the mirror's plan of a name
included; every other upstream for 1,000. **Applied:** R-OCI-038 and "Mirror discovery". Tested by
`TestR_OCI_038_AnImagesTagsAreReadOnceAndPagedFromWhatWasRead` and `TestR_CUR_008_AReadTheBudgetStopsAnswersWhatItReadAndReadsOn` (unit,
milliseconds, ghcr.io's recorded first page cut to eleven tags, 1 KB).

### Q-OCI-356 · A tag that is a hash is a commit tag, a detail, never a name

Status: **Decided by the development agent on 2026-12-19** (package HASH-TAGS) — selected from the options below; it stands until the
owner objects. The form `sha-<hex>` is the owner's of 2026-12-26 (below). **Built:** `commitTag` of [commit_tag.go](../../../internal/formats/oci/commit_tag.go) with the flag `commit`, the order of
`newestTagFirst` and `CommitTags` of `discover.PackageInfo` (an addition to the format contract,
[ADR-764](../../decisions.md#adr-764--the-format-contract-gains-the-count-of-an-images-commit-tags); `ContractVersion` stays);
[commit-tag.ts](../../../web/src/app/shared/commit-tag.ts) for the screens ([api-and-ui.md](../api-and-ui.md) Q-UI-2395).

Context: a pipeline that tags each build with its git commit gives tags no person reads as a version (R-UI-283). ghcr.io's
`sigstore/cosign/cosign` carries 315 such tags among its first 1,000 (measured on 2026-12-19), and the tab Upstream listed them as
version names beside `v3.1.7`; a client pushes or pulls the same tags into a local repository or a remote's cache.

| Option | For | Against |
|---|---|---|
| **(a) A tag wholly of 7 to 64 lowercase hex digits with at least one digit and one letter (chosen)** | Matches a git commit, short or whole, and a SHA-256, the shapes a pipeline writes; a hash inside a name (`v1.2-abc1234`), a number (`20261219`) and a word (`deadbeef`) stay names; the same shapes the render check `hash-primary` finds | A 7-digit short hash of digits alone (one in 27) stays a name, and reads as a number |
| (b) Only 40 or 64 hex digits | No short hash mistaken for a name | A short commit stays a version name; so does the default tag of `docker/metadata-action`'s `type=sha`, `sha-` and the short commit, as under (a) until 2026-12-26 |
| (c) Any word with a run of 7 hex digits | Also catches `sha-4f2a9c1` | A name a person chose (`main-1a2b3c4`) would vanish behind a button |

```mermaid
flowchart LR
  T["an image's tag"] --> D{"sha256-&lt;64 hex&gt;…?"}
  D -- yes --> A["an attachment (Q-OCI-353)"]
  D -- no --> S{"sha- and 7–64<br/>lowercase hex?"}
  S -- yes --> C
  S -- no --> H{"7–64 lowercase hex,<br/>a digit and a letter?"}
  H -- no --> N["a name: the version as written"]
  H -- yes --> C["a commit tag: flagged commit,<br/>listed last, a detail"]
```

**The form `sha-<hex>`: Decided by the owner on 2026-12-26: "Ja, genau sha-<hex>".** `docker/metadata-action` writes a build's commit so
(`type=sha`: the prefix `sha-` and seven digits, `sha-4f2a9c1`), and such tags stood among the versions.

| Tag | Read as |
|---|---|
| `sha-` and 7 to 64 lowercase hex digits (`sha-4f2a9c1`, `sha-1234567`) | a commit tag; digits alone too, since the prefix says that a hash follows |
| `SHA-4f2a9c1`, `sha-4F2A9C1` | a name: git and the action write lower case, as the rule for a bare hash has it |
| Another prefix or anything more (`main-1a2b3c4`, `v1.2-abc1234`, `sha-4f2a9c1-amd64`) | a name |

The tag as written stays in the pull command, the address and the card of its hash.

**Choice:** (a), and `sha-<hex>` by the owner's word. The catalogue keeps a commit tag as a version a client may pull, flags it `commit`, lists it after every other tag in
the order of Q-CUR-180 and counts it in `commitTags` of the filtered list; the screens show it as a detail (Q-UI-2395). A pull command,
an address and an API answer keep the tag (R-UI-283). **Applied:** R-OCI-038, `UpstreamPackage.commitTags` and the flag of
`UpstreamVersion` in [openapi.yaml](../../../api/openapi.yaml). Tested by `TestR_OCI_038_ATagThatIsAHashIsACommitTagListedAfterTheNamedTags`
(unit, milliseconds, the cut ghcr.io page of 1 KB), `commit-tag.spec.ts` and, for the statements of Q-OCI-357, its test: all three read
one table of tags, [commit-tags.json](../../../internal/formats/oci/testdata/commit-tags.json).

### Q-OCI-357 · A commit tag is an image's latest only where the image has no other tag

Status: **Decided by the development agent on 2026-12-19** (package LATEST-COMMIT) — selected from the options below; it stands until the
owner objects. **Built:** `OCINamedLatest` of [oci_manifests.sql](../../../internal/meta/postgres/queries/oci_manifests.sql) behind the
format's `ViewLatestNamer` ([view_latest.go](../../../internal/formats/oci/view_latest.go)); the order of `latest_vid` and `latest_version`
of `PackageViewList` ([package_view.sql](../../../internal/meta/postgres/queries/package_view.sql)).

Context: a commit tag (Q-OCI-356) is no version the tag order ranks, so the order of the versions put the newest of them first among the
tags without a version (Q-OCI-269), and an image tagged `main` and `latest` whose newer builds are named by their commit alone showed
"Commit tag" as its **Latest** (R-UI-283). The latest is chosen for the list, the search and the package's page (`latestVersion`), the
stored grade's version (Q-UI-373) and the list's filters `deprecated` and `signed` and its sort `grade`; the tab **Upstream** has no latest of
an image and already lists commit tags last.

| Option | For | Against |
|---|---|---|
| **(a) The format names the image's other tags in place of a commit tag the order chose, as it does for a build cache (R-OCI-053); the list's own latest of its filters and its sort orders commit tags last (chosen)** | No migration, no column, no index; one statement per page, which reads a package's tags only where the order chose a commit tag; every screen and the API take the latest from the same core | The list's filters read the rule a second time, in their aggregate |
| (b) A stored flag `commit` of each version row and each tag entry, a partial index without commit tags and a fourth candidate of `PackageViewLatest` | Each latest is one index walk, whatever the number of commit tags | A column and two indexes over every version of every format for a rule of one format; a migration that fills them |
| (c) A commit tag's sort key below every other tag's | Every order agrees with no new walk | The lists order unranked tags by time, not by key: the key orders nothing there, and a change of the key's encoding refills every OCI key |

The list's own latest passes over a build cache too (2026-12-28, package GAP-71a): `PackageViewList` joins the manifest's artifact type,
only for the filters `deprecated` and `signed` and the sort `grade`, and orders a cache's tag after every other. The three kept their class
of time, measured once on the integration stack with one image name per version, 110,000 tags, 10,000 of them caches (an administrator, a
page of 50):

| Question | Before | After |
|---|---|---|
| `sort=name`, `sort=updatedAt`, which read no type | 9 ms, 0.24 s | 9 ms, 0.24 s |
| `sort=grade` | 1.2 s | 1.5 s |
| `signed` | 1.3 s | 1.5 s |
| `deprecated` | 1.1 s | 1.3 s |

A partial index on the artifact type saved nothing, so there is none.

```mermaid
flowchart LR
  O["the order's choice<br/>(R-API-029)"] --> C{"a build cache<br/>or a commit tag?"}
  C -- no --> L["the latest"]
  C -- yes --> N["OCINamedLatest: releases, pre-releases,<br/>the other tags newest first"]
  N --> V{"one the caller<br/>may read?"}
  V -- yes --> L2["that tag is the latest"]
  V -- no --> L
```

**Choice:** (a). A commit tag is the latest of an image that has no other tag the caller may read, named "Commit tag" (Q-UI-2395); a build
cache's place goes to the other tags first and to its commit tags after them. **Applied:** R-OCI-031,
[api-and-ui.md](../api-and-ui.md) R-API-029 and Q-UI-2395. Tested by `TestR_OCI_031_ACommitTagIsTheLatestOnlyOfAnImageThatHasNothingElse`
(area `postgres`, about 0.2 s after the database's clone, rows of bytes).

### Q-OCI-358 · An image's files follow the platform's journal, and a push is journaled by the file it was about

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-OCI) — selected from the options below; it stands until the
owner objects. Supersedes [Q-OCI-30](#q-oci-30--the-deletion-of-a-manifest-is-journaled-so-a-restore-does-not-serve-a-deleted-image-again),
[Q-OCI-339](#q-oci-339--a-restore-from-the-trash-journals-the-manifests-it-brings-back) and the mark of Q-OCI-33.
**Built:** `StoredJournal` and no `RemovalJournal` in the descriptor ([format.go](../../../internal/formats/oci/format.go)), the format's
`ItemLinker` ([linker.go](../../../internal/formats/oci/linker.go), [architecture.md](../architecture.md) Q-ARCH-1533). R-OCI-033.

Context: the replay marked a deleted manifest in place, moved none out of the trash can, and knew neither a deleted tag nor a moved one.
Measured through `quader admin post-restore` on copies of the database: sequences of pushes, deletions, restores, copies, moves and sweeps
after which a client's view (tags list, each manifest by tag and digest, referrers, blobs) differs from the source's, replay margin 1 s and
10 min.

| Trash can, sweep of old images run after the backup | Sequences | Before: a tag, manifest or referrer differs | After | Only layers of a deleted image differ, before / after |
|---|---|---|---|---|
| on, no | 81 | 44 (45 at 10 min) | 10 | 18 / 26 |
| on, yes | 87 | 48 (49) | 10 | 19 / 26 |
| off, no | 54 | 27 (28) | 10 | 20 / 23 |
| off, yes | 60 | 27 (28) | 9 | 1 / 1 |

After the change the margin makes no difference, every one of the 9 or 10 is an image first stored after the backup, and no served manifest
names a file that is not served. One sequence serves what the source does not: a tag moved to an image the backup does not hold stays on
the backup's image. The layers are those of the images a deletion took: the source serves them until its sweep, the restored installation
does not (Q-OCI-278).

| What differed | Before | After |
|---|---|---|
| a tag deleted after the backup | served again | gone |
| a tag moved to an image of the backup, or a new tag on one | the old image, or missing | as at the source |
| in the trash can at the backup, restored after it | missing | served, with its tags, children and signatures |
| deleted and pushed again (H-644), or moved away and back | withheld until reinstated | served |
| what a sweep removed after the backup | served again | gone |
| the layers of a deleted image, until the source's sweep | 404 | 404: withheld with the image, as the owner decided (Q-OCI-278) |
| first pushed after the backup | lost | lost: the backup has no row and no file of it |

| Option | For | Against |
|---|---|---|
| (a) The platform's journal; a push is journaled by the tag, or by the manifest pushed by its digest, and the replay finds the rest from the manifest rows (chosen) | One object per push whatever the number of layers; the trash can is the one way back | The format answers which files a file names |
| (b) The platform's journal with every stored file | Nothing to ask | One object of about 360 bytes per layer too |
| (c) The mark stays, with events for tags and sweeps beside it | The platform unchanged | Two ways back; an image in the trash can at the backup stays there |
| (d) The platform's journal without stored files | No object per push | A tag that moved, and an image pushed again, are wrong after every restore |

Objects a push writes into the journal bucket, derived from the entries' form (one object per event with an entry):

| Journaled | Usual image: a tag, a manifest, a config, 8 layers | Index of 3 platforms, children pushed by digest | 10,000 usual images |
|---|---|---|---|
| (b) every file | 11 | 32 | 110,000, about 40 MB |
| manifests and tags | 2 | 5 | 20,000, about 7 MB |
| (a) the file the push was about | 1 | 4 | 10,000, about 3.6 MB |

**Choice:** (a). `oci_tombstones`, its area and cache, the command `quader admin oci reinstate` and the events `oci.manifest.restored` and
`oci.reinstate` are gone. `oci.manifest.deleted` stays as an audit event without an entry; it names the image where `artifact.deleted` names a
path. Tests: `TestR_OCI_033_ATagNamesEveryFileOfItsImage`, `TestR_OCI_033_AReplayedTagGetsItsVersionAndPublishesNothing` (unit),
`TestR_OCI_033_APostRestoreServesEveryImageAsTheSourceDid` (`ocilocal`).

### Q-OCI-359 · A replayed removal is refused by nothing, and a withheld image takes its layers with it

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-OCI) — selected from the options below; it stands until the
owner objects. **Built:** the replay's branches of [hooks_remove.go](../../../internal/formats/oci/hooks_remove.go) (`replayedRemoval`,
`withholdLayers`); `Journal` of the sweeps' removals ([sweep.go](../../../internal/formatdata/oci/sweep.go),
[sweep_untagged.go](../../../internal/formatdata/oci/sweep_untagged.go)). R-OCI-033, R-OCI-018, R-OCI-019.

Context: the removal hook refuses a layer a manifest names and a manifest an index lists, and cascades downwards. At a replay both are
wrong: the restored database can still hold the index the source no longer had, and a child the source kept (a tag was added to it after the
backup) must stay.

| Option | For | Against |
|---|---|---|
| (a) The replay's removal refuses nothing, takes what still names the file (manifests that name a blob, indexes that list a manifest, a manifest's tags) and the layers nothing live names any more; every other file it takes stands in the entry (chosen) | "The source removed it" proves that nothing there named it; the order inside an entry does not matter; the owner's Q-OCI-278 holds | The hook has a branch for the replay |
| (b) The hook as it is | No branch | An entry whose blobs sort before their manifests is refused; an index takes a child the source kept |
| (c) No hook at a replay | Shortest | Tags without a manifest, versions without a tag, a revision that did not rise |

```mermaid
flowchart TD
  E["entry of a removal:<br/>every file that went, cascades included"] --> T["trash can, one operation"]
  T --> U["with each file: what still names it"]
  T --> L["with each manifest: the layers no live manifest names"]
  P["entry of a push: the tag"] --> M["its manifest, and all it names,<br/>back from the trash can or live"]
  M -- "all there" --> K["tag linked, version, revision"]
  M -- "one is missing" --> N["nothing changes"]
```

**Choice:** (a). The sweeps of R-OCI-018 and R-OCI-019 write an entry per image name and transaction, since a restored backup would serve
again what they removed. Test: `TestR_OCI_033_AReplayedRemovalTakesWhatNamesTheFileAndTheLayersItLeavesUnnamed` (unit).

### Q-OCI-360 · The catalog names an image only while a manifest of it is live

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-OLLAMA) — selected from the options below; it stands until the
owner objects. **Built:** `OCICatalogNames` of [oci_lists.sql](../../../internal/meta/postgres/queries/oci_lists.sql). R-OCI-017.

Context: the trash can keeps the manifest rows (R-OCI-007), and the catalog named every image name with a row: a deleted image stood in
`/v2/_catalog` until its purge, with an empty tags list, and so did every image a restore's replay withheld.

Measured on the integration stack with 3,000 names, 60,000 manifests and 360,000 items, every third name in the trash can; a page of 101
names from the middle, PostgreSQL's execution time over two runs, each with a custom and a generic plan (development machine, load 50 to 70):

| Option | Time | Read of `items` | For | Against |
|---|---|---|---|---|
| (a) One lookup per name on the index `items_children` of live items (chosen) | 0.8 to 2.1 ms | 151 lookups | Stops at the page's end; a name of many manifests costs one lookup | A long run of deleted names is walked for one page |
| (b) One lookup per manifest, as the referrers' statement has it | 12.5 to 18.0 ms | 3,332 to 4,518 lookups | The same condition as the referrers | Reads every manifest of the names, on parallel workers |
| (c) As it was | 0.4 to 1.0 ms | none | Cheapest | Names what is deleted |

The manifests' names are read from their primary key in every option, no table is scanned.

**Choice:** (a). The cursor stays the name, so a page goes on behind a deleted one. An Ollama registry has no catalog, and its package lists read
live versions. Test: `TestTheCatalogPageOfARepositoryListsTheNamesWithAManifest` (integration, area `oci`).

### Q-OCI-361 · The layers of a pull are counted at a remote without the probe's download

Status: **Decided by the development agent on 2026-12-22** (package FILL-TWICE) — selected from the options below; it stands until the
owner objects. **Built:** `TestOCIRemote` of [oci_remote_test.go](../../../test/e2e/oci_remote_test.go). R-OCI-023.

Context: `docker pull` asks for the tag with a `HEAD`, a probe, so the worker downloads the image beside the client (R-REPO-065). On
2026-12-22 the client asked for a layer 0.2 ms into the worker's request to the CDN and took it over (R-REPO-078 rule 1):

```mermaid
sequenceDiagram
  participant W as Worker (probe's download)
  participant U as Upstream's CDN
  participant C as Client's replica
  W->>U: GET layer
  C-->>W: flight_takeover
  W--xU: cut, 0 bytes read
  C->>U: GET layer: stored and served
```

The test upstream counted two deliveries where the test wants one: it had answered the cut request before the cut reached it.

| Option | For | Against |
|---|---|---|
| (a) The test's remote has `downloadOnProbe` off (chosen) | The clients are the only ones who fetch: "once" stays exact, and a collapse that fails is seen | The worker's download beside a pull is not counted here |
| (b) The test allows two deliveries | No setting | Two replicas that each fetch the layer, the fault the test is for, would pass |
| (c) The upstream does not count a cut request | Counts what arrived | It cannot tell: a small body is written before the cut arrives |
| (d) A background fetch gets a short time to end before a client takes it over | A small layer is fetched once | A client's first byte of every large layer comes later by that time, and the cut fetch has transferred more by then |

**Choice:** (a). A take-over costs a layer one more request and at most the part in flight, 16 MiB, since layers are staged (R-REPO-026).
The take-over itself, the two requests and the one stored copy, is held with its order forced:
`TestR_REPO_078_AClientTakesALargeArtifactFromTheWorkersBackgroundDownload` and
`TestR_STOR_118_APreemptedBackgroundFillIsContinuedByTheClient` (integration, area `proxy`).

### Q-OCI-362 · The sweep writes the row a stored manifest lost

Status: **Decided by the development agent on 2026-12-22** (package TRASH-REST) — selected from the options below; it stands until the
owner objects. **Built** for OCI and Ollama: `Holds.Heal` of [layersweep.go](../../../internal/formatdata/layersweep/layersweep.go),
`RecordStored` of [hooks.go](../../../internal/formats/oci/hooks.go) and of Ollama's.

Context: an image whose row was lost answered 404 until somebody pushed it again. The sweep knows such a name (Q-OCI-71) and leaves it whole.

```mermaid
flowchart LR
  S["oci-sweep, ollama-sweep"] -->|"a stored manifest has no row"| L["the name stays whole"]
  L --> R["end of the run:<br/>read the bytes, checked<br/>against their digest"]
  R -->|"the parser and the checks of a push"| W["row written:<br/>the image is served again"]
  R -->|"no manifest, or a layer is gone"| H["log line with the reason:<br/>a person pushes the image"]
  W --> N["next run sweeps the name"]
```

| Option | For | Against |
|---|---|---|
| (a) The run hands each manifest without its row to the format, which reads it with the push's parser and writes the row (chosen) | One parser; the row says what the bytes say; it heals within the hour | Only a name the sweep asks about: one with a loose layer or an untagged image |
| (b) A task that compares every stored manifest with its row | Finds each | Reads every manifest item of the installation, for a fault that is fixed |
| (c) A pull that finds the file without its row writes it | Heals at the first pull | A read that writes, on every replica, asked by anybody who may read |

**Choice:** (a). It claims no name, publishes no version, changes no file and moves no tag; the row's configuration is read by `oci-describe` and
the image is scanned as every manifest without a scan is. One in the trash can is written once it is restored. Not in a dry run and not
while deletions are paused. **Applied in the spec:** R-OCI-019, [ollama.md](ollama.md) R-OLL-020.

### Q-OCI-364 · A manifest that calls itself a model is an image while it holds what a runtime runs

Status: **Decided by the development agent on 2026-12-23** (package SRF-OCI-1) — selected from the options below; it stands until the
owner objects. Narrows Q-OCI-300 and [Q-VULN-366](../vulnerability-scanning.md#q-vuln-366--a-model-and-an-artifact-of-the-empty-config-are-no-image-to-scan)
for manifests no packager writes.

Context: a model's `artifactType` alone made a manifest a model and so no image to scan. Whoever may push, or a remote's upstream, could add
that one field to a runnable image: it got no scan, read **Not an image**, and passed `onMissingData: block` (SR-037).

| Manifest | Config | Layers | It is |
|---|---|---|---|
| An image under a model's `artifactType` | an image's | any | an image |
| A model's config over an image's layers | a model's | at least one root filesystem's | an image |
| A model of Model Runner, ModelPack or KitOps | a model's | the packaging's own | a model |
| An ORAS artifact, with or without a model's `artifactType` | the blob `{}` under a type that is no image's (Q-OCI-5740) | any | no image |

| Option | For | Against |
|---|---|---|
| (a) A model's config exempts, an `artifactType` never | The config is what a runtime reads; every real packaging has a model's config | A model's config over image layers stays exempt, and whether a runtime unpacks it depends on the runtime |
| (b) (a), and no layer of a type containerd unpacks as a root filesystem (chosen) | Holds whatever a runtime does with a config it does not know; Docker's `application/vnd.docker.ai.*` layers are not of those types, so no real model changes | A model pushed with ORAS's default layer type under a model's config is an image whose scan fails |
| (c) (a), and no layer of the wider families Docker Engine takes (`application/vnd.docker.*`) | One rule for layers | Every Docker model would be scanned and fail, the reason for Q-VULN-366 |

**Choice:** (b). The kind shown follows the recorded `oci_manifests.image`, so the screens never say "Model" of what the scanner treats as an
image. **Rationale:** an exemption from a gate must rest on what the manifest holds; a word its pusher writes is no evidence. A packaging
that names itself by an `artifactType` alone is scanned until its config is listed, which is the safe side. A manifest stored before keeps
the flag of its row until it is deleted and stored again.

**Applied in the spec:** R-OCI-047; [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-059.

### Q-OCI-366 · A manifest that names one digest with two sizes is refused

Status: **Decided by the development agent on 2026-12-23** (package SRF-IMG-1) — selected from the options below; it stands until the
owner objects. Built: `parser.content` of [manifest.go](../../../internal/formats/oci/manifest/manifest.go).

Context: the check of the stored sizes (R-OCI-013 step 4) looks at each digest once, with the size its first descriptor declares. A push
that named a layer again with another size was stored, and the image scanner summed the false size.

| Option | For | Against |
|---|---|---|
| (a) The parser refuses it, for a push and for what a remote fetches (chosen) | One rule on every way in; the principle of Q-OCI-60: a document two readers could read differently is refused | An upstream's manifest of this kind cannot be fetched |
| (b) The check of the stored sizes compares every descriptor | A push is covered | A remote's fill has no such check |
| (c) The image scanner alone defends itself | The smallest change | The registry keeps a manifest that contradicts itself |

**Choice:** (a). R-OCI-013 already asks for the stored size of every target, so a push loses nothing it was promised. The same digest twice
with one size stays valid: images repeat an empty layer. The `subject` is left out, since the manifest does not hold it. The scanner sums
without wrapping in any case ([R-VULN-036](../vulnerability-scanning.md#r-vuln-036--scanning-untrusted-layers)): a remote's single false size
passes the parser. Not surveyed: whether any image builder writes such a manifest. **Applied in the spec:** R-OCI-013 step 3, Q-OCI-60.

### Q-OCI-367 · Every layer type a runtime unpacks makes an image, EROFS and encrypted layers included

Status: **Decided by the development agent on 2026-12-23** (package SRF-EROFS-1) — selected from the options below; it stands until the
owner objects. Extends [Q-OCI-364](#q-oci-364--a-manifest-that-calls-itself-a-model-is-an-image-while-it-holds-what-a-runtime-runs). Built:
`runtimeLayerType` and `rootfsLayerType` of [signatures_gate.go](../../../internal/formats/oci/signatures_gate.go).

Context: a manifest under a config Quader does not know, or a model's, is an image by its layers. The rule knew OCI's and Docker's layer
types. containerd also unpacks EROFS layers, so such an image was not scanned and passed `onMissingData: block`.

What the runtimes unpack, read in their sources, not run:

| Runtime, versions read | Layer types | Under which config |
|---|---|---|
| containerd v2.4.4, v2.4.3, v2.3.9 (`IsLayerType` of `core/images/mediatypes.go`) | `application/vnd.oci.image.layer.*`, Docker's five `application/vnd.docker.image.rootfs.*`, `application/vnd.erofs.layer.v1`, each with any `+` suffix | a pull unpacks under an image config; its client's `Unpack` never asks the config's type |
| containerd v2.2.10, v2.0.15 | the same without EROFS | the same |
| Docker Engine v29.10.2, containerd image store | containerd's (v2.4.2 is built in) | the same |
| Docker Engine v29.10.2 and v28.5.2, classic store (`checkSupportedMediaType`) | `application/vnd.oci.image` and `application/vnd.docker`, alone or with a `.` and more, except `application/vnd.docker.ai.*`; `application/octet-stream`, `application/json`, `text/html`, none | an image's or a legacy type only, which makes an image by itself |

An operator of containerd can name further types (`layer_types` of its transfer service); no default names one. Podman and CRI-O were not read for
the layer types.

| Option | For | Against |
|---|---|---|
| (a) The family `application/vnd.erofs.layer.` beside the two known ones, in both functions (chosen) | What a runtime can start is scanned; a later version or a suffix is covered | A future family needs its line |
| (b) Every layer of an unknown type makes an image | Nothing to follow | Each Helm chart, Flux artifact and unknown artifact would be scanned and fail |

**Choice:** (a). **Rationale:** the rule's purpose is that what a runtime can start is scanned; an attacker needed no model's name for this
road, only the layer type. Encrypted layers (`…+encrypted`) already lay in the two families. The scan reads neither: an EROFS or an
encrypted layer ends it with a terminal `layer_format` before a blob is pulled
([Q-VULN-400](../vulnerability-scanning.md#q-vuln-400--the-scan-reads-a-layer-as-a-runtime-does-and-checks-it-against-the-image-configuration)).
A manifest stored before keeps the flag of its row until it is deleted and stored again.

**Applied in the spec:** R-OCI-047; [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-033, R-VULN-059.

### Q-OCI-2590 · What is scanned reads as an image, and the two exempt configs stay exempt

Status: **Decided by the development agent on 2026-12-25** in building package SRF-OCIKIND-1 — selected from the options below; it stands
until the owner objects. Extends [Q-OCI-364](#q-oci-364--a-manifest-that-calls-itself-a-model-is-an-image-while-it-holds-what-a-runtime-runs)
from a model's types to every type. Built: `artifactKind` of [view_facts.go](../../../internal/formats/oci/view_facts.go). The choice for the
exempt configs is replaced the same day by [Q-OCI-5740](#q-oci-5740--a-config-takes-a-manifest-out-of-the-image-scan-by-its-bytes-not-by-its-type),
which builds option (b); that the kind follows what is scanned stands.

Context: an image under a chart's or an SBOM's `artifactType` was scanned and labelled a chart or an SBOM, and image layers under a config
Quader does not know read "other". And what a runtime makes of the two configs the scan leaves out was assumed, not run.

What is scanned follows what a manifest holds; the empty config and BuildKit's cache config took it out by the config's type
([R-VULN-059](../vulnerability-scanning.md#r-vuln-059--a-model-and-an-artifact-of-the-empty-config-are-no-image)). Run on 2026-12-25: every runtime
refused both on a host that did not already hold the layers. What a host makes of them otherwise was the gap.

| Option for the exempt configs | For | Against |
|---|---|---|
| (a) They stay exempt by their type, with a written gap (chosen) | Every real ORAS artifact and build cache passes untouched | The gap H-5086, closed since by Q-OCI-5740 |
| (b) Exempt only after reading the config's bytes | Closes the gap | A remote's config may not be stored when its manifest is recorded, so the flag would change later, and with it the scan, the grade and the block |
| (c) Scan both | One rule | Every ORAS file and build cache fails its scan, the reason for Q-VULN-366 and Q-OCI-311 |

**Choice:** (a). **Applied in the spec:** R-OCI-041, R-OCI-056 (Docker's uncompressed foreign layer);
[vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-059, Q-VULN-400.

### Q-OCI-5740 · A config takes a manifest out of the image scan by its bytes, not by its type

Status: **Decided by the development agent on 2026-12-25** in building package SRF-EXEMPTCONFIG-1 — selected from the options below; it
stands until the owner objects. Revises Q-OCI-2590 and Q-OCI-311, narrows
[Q-VULN-366](../vulnerability-scanning.md#q-vuln-366--a-model-and-an-artifact-of-the-empty-config-are-no-image-to-scan). Closes the gap H-5086.

Context: the empty config and BuildKit's cache config took a manifest out of the image scan by their media type alone. A holder of `deploy`,
or a remote's upstream, could write either type over an image's configuration: no scan, **Not an image**, and past `onMissingData: block`. Only
the image scan and its gate are meant: the malware scan exempts nothing and checks every stored blob (R-MAL-017).

**The rule: a config takes a manifest out of the image scan only in an OCI image manifest and only when its bytes name no root filesystem.**

```mermaid
flowchart TD
  M["image manifest"] --> C{"config of an image's type?"}
  C -->|yes| I["image"]
  C -->|no| O{"an OCI manifest?"}
  O -->|no| L{"a layer a runtime unpacks?"}
  O -->|yes| D{"digest of {}?"}
  D -->|yes| N["no image"]
  D -->|no| T{"BuildKit's cache config?"}
  T -->|no| L
  T -->|yes| L2{"a layer a runtime unpacks?"}
  L2 -->|no| N
  L2 -->|yes| S{"config stored?"}
  S -->|yes| R{"names a root filesystem?"}
  R -->|no| N
  R -->|yes| I
  S -->|"not yet"| W["image, waits:<br/>oci-describe reads it once"] --> R
  L -->|yes| I
  L -->|no| N
```

| Option | For | Against |
|---|---|---|
| (a) The bytes decide; a config not stored yet counts as an image until it is read (chosen) | Every real artifact, referrer and pushed cache is recorded as before | One read of at most 4 MiB per cache; a remote's cache is held until its config is stored, as an image's first pull is |
| (b) No exemption by config | One rule | Every ORAS file and build cache fails its scan, the reason for Q-VULN-366 and Q-OCI-311 |
| (c) Exempt by type, bounded by a size or a list of layer types | Nothing to read | An image passes both: ORAS's file layer and a cache's layers are image layer types |
| (d) (a), and the remote's fill fetches the config itself | Nothing waits | One upstream request more on the client's path, against Q-OCI-271; a mirror and a failed blob store still need the wait |

| Question | Choice | Why |
|---|---|---|
| Which manifest | An OCI image manifest alone (SRF-OLDARTIFACTCONFIG-1, 2027-01-01) | Under Docker's manifest type a config's type says nothing of what the manifest is; no model, cache or artifact is written under it |
| The empty config | By the digest of `{}` in the manifest, under any type but an image's; no read, no wait | It was exempt because it is nothing, and that is one blob. The writers read (oras-go v2.6.3, BuildKit v0.32.2, Docker's test tools) write exactly it |
| What names no root filesystem | One JSON object without a top-level `rootfs`, read as strictly as a manifest | It says what a runtime needs, whatever the member's value. Recognising BuildKit's own members instead would break on its next field |
| The bound | 4 MiB, a manifest's | A recorded cache of 100 steps has 37 KB, so about 11,000 steps. Above it the config is not opened and the manifest is an image |
| A config not stored yet | An image with a mark, decided once by the job | Fail closed. The flag only ever goes from image to no image, and the digest names bytes that cannot change: nothing served is refused later |
| A refused first read | It starts the download, as every image's refused until it is scanned (since 2026-12-26, [Q-REPO-8570](../repositories-and-proxy.md#q-repo-8570--a-read-refused-until-its-image-is-scanned-downloads-the-image); before, a cache's by tag alone) | No client fetches the config of a manifest it did not get: the cache would stay refused for good |
| Where the mark lives | A column of its own, `oci_manifests.cache_config_unread` | `config_facts` is read for the version page; no gate rests on a display column |
| Rows stored before | Not recomputed | Pre-alpha, as Q-OCI-364 and Q-OCI-367 |

**Choice:** (a). **Rationale:** the exemption rested on a label its pusher writes; the config's bytes are what a runtime reads. A push reads the
stored config before it commits; the job of Q-OCI-271 covers a remote, a mirror and a copy. A build whose cache import is refused goes on
without the cache (run with Buildx v0.38.1).

**Applied in the spec:** R-OCI-041, R-OCI-047, R-OCI-053; [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-033, R-VULN-059.
Code: `IsImage` of [signatures_gate.go](../../../internal/formats/oci/signatures_gate.go),
[manifest/cacheconfig.go](../../../internal/formats/oci/manifest/cacheconfig.go), `describeCacheConfig` of
[describe.go](../../../internal/formatdata/oci/describe.go), migration
[00367](../../../internal/meta/postgres/migrations/00367_oci_cache_config_unread.sql).

### Q-OCI-47280 · A page of tags links to a next page only if the caller finds a tag there

Status: **Decided by the development agent** on 2026-12-30 (SRF-OCITAGSLINK-1) — selected from the options below; it stands until the owner
objects. **Built.** R-OCI-015, R-OCI-024. Completes Q-OCI-76 and Q-OCI-150.

Context: a page that was full had a `Link`, and a validator over it, whenever the image had a further tag, also one the caller may not read.
A virtual repository's list and the referrers link only to an entry the caller finds.

| Option | For | Against |
|---|---|---|
| (a) A full page goes on until it finds one more tag the caller may read, and links only then; what it walks past counts against the budgets of today (chosen) | The answer depends on what the caller may read alone; a client follows no `Link` to an empty page | A full page before many hidden tags reads them, within the budget; a full page at the end of a cut list asks the upstream for the next page, which the client's next request then finds cached |
| (b) Leave it | One chunk less to read | The answer changes with tags the caller may not read, and a client asks for an empty page |
| (c) A `Link` on every full page | One statement a page | Every list whose length is a multiple of `n` ends with an empty page, for every caller |

**Choice:** (a).

**Rationale:** where a budget ends first the list may go on, so the `Link` stays and names the last tag listed. The store is asked
for one tag more than the page has room for, so a caller who reads every tag costs one statement a page; once the page is full it is
asked for a thousand tags at a time. A remote asks its upstream only while its list is cut: if that request fails, the full page is
answered with a `Link` and the next request tells of the failure; if the upstream cannot be asked, the list ends at the stored
window (Q-OCI-128).

**Applied:** `visibleTags` of [handlers_tags.go](../../../internal/formats/oci/handlers_tags.go), `tagSource.page` of
[remote_handlers.go](../../../internal/formats/oci/remote_handlers.go).

## What this does not cover

### H-579 · A holder of the stored-secret key ring can mint registry tokens

The registry token service (R-OCI-005, built in T-16) derives its MAC key from the stored-secret key ring of R-ARCH-021. Whoever
holds a key file of the ring can mint registry tokens at will, for any repository a principal could be granted, while the named Quader
token is live, without Quader recording a token request; each minted token verifies for at most `oci.token_lifetime` and is refused
when its issue time lies more than a minute ahead of the verifying replica's clock. The decision point still decides each request and
verification still reads the state of the named authenticating token through the token cache, so a forged token cannot exceed the
principal's own grants and must name a live Quader token by the SHA-256 of its secret (Q-OCI-50): the forger needs that hash too, from
the database (`api_token.secret_sha256`) or from a registry token issued for it, and the token's ID alone is not enough. Live once the
registry root mounts `/v2/` (the token service and the verification are built); real for an operator or attacker with read access to
the key ring Secret and to one of those hashes, who already opens every sealed upstream credential with the ring.

A scan token of an image and a blob token of the malware scan name no Quader token: their subject is a fixed system subject
([scan.go](../../../internal/auth/scan.go)). A key file of the ring alone forges one that reads any image's manifests and blobs, or any one
blob a named repository holds, whatever the repository's level and gates, for at most `vulnerabilities.images.pull_timeout` or
`malware.read_timeout`. What bounds it is the scan listener, which the chart's network policy (on by default) opens to the scanner pods
only, and for a blob token on a listener with TLS the malware scanner's client certificate.

### H-602 · The first push of a name by digest can claim the name for a caller that never pushes a tag

A push by digest creates the package row and, under the ownership rule of R-AUTHZ-018, claims an unclaimed name for the pusher (Q-OCI-63).
A holder of `deploy` on a repository whose `packageOwnership` is enforced can therefore claim names by pushing a manifest by digest and
never a tag, which leaves a package without versions that only a holder of `manage` releases. The same caller can claim a name with a
first tag, so the new path adds no standing the caller did not have; it adds a name that the package screens may list as empty (not
verified: how the package list treats a package without a live version). Live today; real where `deploy` is granted widely and names are
scarce.

### H-604 · The shadowing check is asked once per push until the name has a tag

The shadowing check of R-REPO-048 runs while the name has no live version (Q-OCI-63), through the virtual repositories that contain the
repository. A multi-platform image pushes its children by digest before its index and tag exist, so each child push of a fresh name asks
the resolver again until the first tag exists. The answer is correct each time; the cost is one resolution per push of the first
manifests of a name. Live today; real for multi-platform builds into a fresh name behind a virtual repository with remote members.

### H-645 · A list with more than 10,000 consecutive tags or names the caller may not read is refused

The tags list and the catalog read on until they have found `n` entries the caller may read, and a `Link` may name only a listed entry.
One request reads at most 10,000 entries (the referrers answer: 4,000 rows): past that the page ends at its last listed entry, or is
refused with `400 UNSUPPORTED` when it listed none. A caller whose grant hides a longer run cannot list past it. Dormant until a grant
hides that many tags of one image name or names of the catalog. An opaque, sealed cursor would close it and needs a new Host method and a
key derivation from the key ring.

### H-653 · The cascade of a retention run is not held to a subject's grants

The cascade of a hook is held to the grants of the caller for a removal a request makes (the registry routes and `/files/`) and for the
delete job that finishes a large `/files/` delete: the job carries who asked and with which credential, reads what that caller holds
when each batch begins (an active principal, its groups then, a credential nobody withdrew) and decides every path a hook cascades to in
the batch for `delete` on that, on the authorization index installed at that moment; the first refusal, and a withdrawn principal or
credential, fail the job with the 403 or the 401 a request would get ([storage.md](../storage.md) Q-STOR-190,
[authorization.md](../authorization.md) Q-AUTHZ-260). What remains is a removal that has no subject: a retention run or a purge removes
by policy, and the cascade of the OCI hook (a removed manifest takes its tags and referrers) is not decided for anyone. Live, and by
design: the untagged retention of `oci-sweep` removes manifests with their cascade, and a cleanup rule removes tags through the item
store (`RemoveIn` of [run.go](../../../internal/cleanup/run.go)), both as the system actor, which has no grant a cascade could exceed.

### H-829 · The package list of a remote reads every tag entry of an image to count it

Measured on 2026-11-23 on the integration stack with 100,000 tag entries of one image written by SQL into a remote's cache
([oci.md, the measurement](../../developer/oci.md#the-listing-of-a-remote-with-very-many-tags-h-829-measured)). Before the remedies of
[Q-OCI-267](#q-oci-267--a-remotes-tag-entries-store-their-name-and-tag-and-a-page-of-its-tags-is-a-keyset-query-on-them) and
[api-and-ui.md](../api-and-ui.md) Q-API-417 and Q-API-428 a page of the image's 50 tags took 16.6 s, the first and a middle one alike, and
a page of the repository's package list 11 s (load average 49 to 23 on 20 cores); after them a page of 50 tags takes 43 ms and a page in
the middle 40 ms, and a page of 500 tags 35 ms (load average 19): one keyset query that reads no tag entry past its
limit, which `TestR_API_010_APageOfARemotesTagsReadsNoTagPastItsLimit` holds, within R-API-010's budget. Measured again on 2026-11-24
with 100,000 tags that point at 100,000 different manifests: the package list 1.24 s, the page in the order of the tags 0.58 s; since
[api-and-ui.md](../api-and-ui.md) Q-API-429 (a tag entry stores the key of the tag order, `tag_sort_key`; the latest tag is the first
visible entry of its index; the downloads are summed for the page's images from the files that were downloaded) the package list
0.41 s and the page in the order of the tags 23 ms (load average 11 to 16). **What is left:** the package list still reads every tag
entry of an image once, with the checks of the listing rules per entry, to count its tags (`version_count`) and its first and last fetch:
under `EXPLAIN ANALYZE` the statement took 0.49 s, 0.27 s of it reading the 100,001 entries, 0.18 s sorting them for the count (an
external merge of 6.5 MB) and 0.2 ms the downloads. Live today; real for a mirror of a registry with many tags. The remedy is a count kept by the commit and the
fill ([api-and-ui.md](../api-and-ui.md#h-1683--the-version-list-of-a-package-several-repositories-hold-in-the-order-of-publication-reads-every-version-and-the-package-list-counts-every-version) H-1683); it is not built.
**Kept** (the development agent, 2026-12-03): 0.41 s for a list with 100,000 tags of one image is paid by that list alone, while a kept count
would have to follow every rule of what a caller may see (H-1683), the listing rules of a remote's tags that change with a download included.

### H-5187 · The files in a compressed layer are not listed

Component: the tab Files (R-OCI-041). Subject: a reader of an ordinary image, whose layers are gzip or zstd compressed tars, and of a model
packed with compression. Live: the page names such a layer by its place and size and offers no **Show files**. What makes it real: a person
who looks for one file of an image on the page. A compressed stream has no place a second page could start at, so every page would unpack
the layer from its beginning; the remedy is a list kept per digest by a job, as a Debian package's is
([debian.md](debian.md#r-deb-039--a-package-files-changelog-copyright-and-file-list-are-read-from-its-data-archive-under-bounds) R-DEB-039).

### H-3341 · The exposure of a digest is computed over a bounded part of a name's references

R-OCI-057 exposes a digest when an exposed tag reaches it through the name's rows. The walk is cached per name, package revision and
exposure fingerprint; each of its three reads (manifests, references, tags) stops at 100,000 rows (`MaxExposureRows`): a digest beyond the
bound is not exposed, so an image name with more rows than that serves part of its exposed tags' content at an endpoint with rules, answered
404 like what does not exist. It never exposes more. Live since OC-6; real only for a name with about 9,000 tagged multi-platform images
behind one endpoint with rules. The first request after a push pays the reads and the walk.

Measured on 2026-12-13 (an Apple M1 Ultra, the integration stack's PostgreSQL, a name of T tags, each an index of two platform images of a
config and three layers with one referrer: 4 manifests, 11 references and 1 tag per tag; a scratch test and benchmark, not kept):

| T | Rows read | The three reads (min / median of 7) | The walk | Allocated by the walk | Rendition |
|---|---|---|---|---|---|
| 1,000 | 16,000 | 20 ms / 80 ms | 4 ms | 4 MB | 0.4 MB |
| 10,000 | 160,000 | 103–151 ms / 121–207 ms | 49 ms | 38 MB | 4.2 MB |
| 30,000 | 480,000 | 323–613 ms / 954–987 ms | 180 ms | 111 MB | 12.5 MB |

The bound keeps the first request after a push at about a fifth of a second and under 40 MB, and the rendition (at most 300,000 digests,
9.6 MB) below an eighth of the default `cache.rendition_bytes` (256 MiB), the size above which the cache does not keep it; with a budget
below about 74 MiB a name at the bound is walked again on every request.

### H-3342 · wkg's requests are a recording, not a client run in CI

The WebAssembly client `wkg` is proven by a recording of its push and pull taken once (R-OCI-054, Q-OCI-313), not by the client in a CI run:
a later `wkg` release that changes its requests is not noticed until a user reports it. Live since R-OCI-054 is built (OC-3, the recording of
v0.16.3); real at the first `wkg` release that changes its upload or its sign-in.

### Q-OCI-100 · Everything below `/v2/` is one handler and one match, on the patterns `/v2` and `/v2/{rest...}`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OCI-003 said the core registers the three root routes as patterns of their own besides the format's repository prefix.
`http.ServeMux` unescapes the literal segments of a pattern, so a pattern `/v2/_catalog` also serves the escaped path
`/v2/%5Fcatalog`, which the dispatcher's match (Q-OCI-56) reads as no core route. The enforcement point decides a registry token's
grant on that match, so the same request would be served by a handler its match never named.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The patterns `/v2` and `/v2/{rest...}`, every method, on one handler; the dispatcher's handler matches the request with the function the enforcement point asks and serves the route that match names (chosen) | The router sends every path below `/v2/` to one handler | The route that is checked is the route that serves, by construction; no escaped spelling reaches a handler the match did not name; one pattern for the route table to admit | The 405 of a method a pattern does not offer is written by the handlers, not by the router |
| (b) A pattern per core route and a subtree pattern for the repositories (the wording of R-OCI-003 before this decision) | The router dispatches the core routes | Each handler is mounted where it is named | Two matchers (the router's and the dispatcher's) for the same path; the escaped spelling above |
| (c) As (b), with the core handlers checking their own path | A handler repeats the match | Smaller change | A third copy of the match |

**Choice:** (a). The version check, the catalog and the token service answer their own methods (405 with `Allow`), the format's
`Match` answers the rest.

**Rationale:** the grant of a registry token is checked on the match, so serving by the match closes the gap structurally instead of by
a test that lists escaped spellings. The development agent would revisit it if a route below `/v2/` needs the router's own method
handling (a `HEAD` rule, a host-specific pattern).

**Applied in the spec:** R-OCI-001, R-OCI-003; [architecture.md](../architecture.md) R-ARCH-005 (Q-ARCH-390). The registry root is
`registry.Register`; the handler is `dispatch.Dispatcher.RegistryHandler`.

### Q-OCI-101 · The catalog merges the pages of the readable repositories and decides each name

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Walk the readable repositories in the order of their name prefix, take each repository's names from the data port in pages after the cursor, decide every name with the listing form of the decision point, stop one name after the page (chosen) | The cursor is the last full name | A page is one index range per repository; byte order without sorting a merged set; the package-scoped grant of Q-OCI-19 is applied per name; no state between pages | A caller whose grants hide most names makes the catalog read many names for one page, up to the bound of H-645 |
| (b) Read every name of every readable repository, filter and sort in memory | One pass | Simple | Memory proportional to the installation, on a route anyone with a token may call |
| (c) A catalog table kept up to date by the writes | Constant-time pages | A new table and a second source of truth for the names | A write path to keep in step (R-OCI-007) |

**Choice:** (a). A name the caller may not read is not counted and not shown. A registry token needs `registry:catalog:*` (the
enforcement point checks it) and is not narrowed further by its other entries (H-649). A virtual repository is not expanded
(Q-OCI-19); a repository of another format, a disabled one and one being deleted are not listed. The OCI data port offers the page (`CatalogNames`); the composition root refuses to start without it.

**Rationale:** it keeps the memory per request bounded by the page and the fetch size, and the reads by the 10,000 names of
[H-645](#h-645--a-list-with-more-than-10000-consecutive-tags-or-names-the-caller-may-not-read-is-refused).

**Applied in the spec:** R-OCI-017.

### Q-OCI-102 · The pull check on a mount's source is made by the enforcement point and answers as an unreadable source

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-173](../../decisions.md#adr-173--the-registry-root-is-one-pattern-one-handler-and-one-match).

Context: R-OCI-006 says the source of a cross-repository mount needs `pull` on the source name. A registry token's grant is a ceiling
that only the enforcement point (`registry.Enforcer`) can read; the format may not import it. R-OCI-012 says a source the caller may
not read answers like a source that does not exist: 202 and a new session, so that a mount tells nothing about other repositories.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The enforcement point drops `mount` and `from` from a registry token's request of `oci.upload.start` when the grant lacks pull on the source; the handler then opens an ordinary session (chosen) | The refusal is the handler's own fallback | Same 202 as an unreadable or missing source, so no existence signal; the format needs no knowledge of grants | The enforcement point knows one route by name and the format's parser of `from` |
| (b) 401 `insufficient_scope` naming `pull` on the source | The usual refusal of the enforcement point | Uniform; the client is told what is missing | The token service never grants `pull` on a source the caller cannot read, so the retry cannot succeed and the push fails, where 202 lets the client upload the layer itself, as the distribution specification allows |
| (c) The format asks the grant through a host method | The format decides | One place per format | A format would import the grant, or the host would grow a method for one format |

**Choice:** (a). The composition root gives the enforcement point the format's parser of `from`, `ociformat.MountSource` (a bound host
reads it as an image name of the bound repository, a repository key with the cache suffix names its base repository); since
[Q-OCI-920](#q-oci-920--the-pull-check-on-a-mounts-source-is-made-for-every-route-that-takes-a-mount) one per route that takes a mount. A
`from` that names no image is left to the handler, which treats it as no mount. The enforcement point strips the two parameters, drops
the parsed form of the request and logs the stripped mount at debug level with the Quader token's ID and the source.

**Rationale:** the answer to a mount must not depend on whether the source exists or what the token holds, and a failed push would
make the client's layer upload impossible.

**Applied in the spec:** R-OCI-012 (the strip, in the bullet on registry tokens and the acceptance criterion); R-OCI-006 unchanged (it already
says the source needs `pull`).

### Q-OCI-920 · The pull check on a mount's source is made for every route that takes a mount

Status: **Decided by the development agent on 2026-12-25** (package SRL-MOUNT-1, SR-100 of the security review) — selected from the
options below; it stands until the owner objects. Code: `EnforcerOptions.MountSources`, `mountSource` of
[enforce.go](../../../internal/api/registry/enforce.go), `ollama.MountSource` of [push.go](../../../internal/formats/ollama/push.go).
Tests: `TestAMountWithoutPullOnTheSourceFallsBackToASession`, `TestTheChallengeOfAMountNamesTheSourcesPullToo`,
`TestR_OLL_008_TheSourceOfAMountIsANameOfTheRepository`, integration `TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost`.

Context: [Q-OCI-102](#q-oci-102--the-pull-check-on-a-mounts-source-is-made-by-the-enforcement-point-and-answers-as-an-unreadable-source)
checked the token's `pull` on the source for the one route `oci.upload.start`. Ollama's `POST …/uploads/?mount=&from=` runs below the same
`/v2/` ([ollama.md](ollama.md) R-OLL-008) and was not checked: a token with `push` on one model linked a blob of another model of the
repository that its owner, but not the token, may read.

| Option | For | Against |
|---|---|---|
| (a) The enforcement point holds one parser of `from` per route; a route without one takes no mount (chosen) | One rule at the one place that sees the token; the source's scope is spelled by the grammar of the matched route; start-up fails on a parser whose route is not mounted | A further format with a mount registers its parser beside its route |
| (b) As (a), and the bodyless `POST ?digest=` of Ollama asks `pull` too | No answer about a blob without `pull` | Ollama sends it with a push token and would upload again what the name holds, while the manifest's `PUT` tells the same |
| (c) The gap is documented | No code | The page on OCI's uploads promises the check |

**Choice:** (a). Read in Ollama's source and seen in a run of v0.40.22: it asks the token service for every scope the challenge names, and
the mount of a derived model's base layer answers 201. **Applied in the spec:** R-OCI-012, R-OLL-008, Q-OCI-102.

### Q-OCI-921 · A cursor of a Quay namespace that Quader did not write starts at the first page

Status: **Decided by the development agent on 2026-12-25** (package SRL-QUAYCURSOR-1, SR-105 of the security review) — selected from the
options below; it stands until the owner objects. Code: `quayNamespace` of [catalogue.go](../../../internal/formats/oci/catalogue.go).
Test: `TestR_CUR_009_AQuayCursorQuaderDidNotWriteStartsAtTheFirstPage`.

Context: the cursor of a level of the tab **Upstream** holds the position in Quay's page. It travels in the URL, and a negative position
ended the request with 500.

| Option | For | Against |
|---|---|---|
| (a) A cursor that does not read, or skips a negative number of rows, is the first page (chosen) | One rule, the one the function had for a cursor that does not read | None of weight |
| (b) 400 on `cursor`, as a list of the API answers ([api-and-ui.md](../api-and-ui.md) R-API-010) | More explicit | Two rules in one function; the position is the upstream's, not a list's of Quader |

**Choice:** (a). **Applied in the spec:** none; R-CUR-009 ([remote-curation.md](../remote-curation.md)) names no cursor's content.

### Q-OCI-13060 · A chart's dependency in OCI is the image name its address leads to on this installation

Status: **Decided by the development agent on 2026-12-27** (package GAP-68, HELM-DEPENDENCIES-IN-OCI) — selected from the options below; it
stands until the owner objects. Closes the gap H-2221. Code:
[dependencies.go](../../../internal/formatdata/oci/dependencies.go) (the names), [dependencies.go](../../../internal/formats/oci/dependencies.go)
(`RangeHolds`), `ociRegistry` of [wire_endpoints.go](../../../internal/app/wire_endpoints.go) (the installation's addresses).

Context: **Used by** ([api-and-ui.md](../api-and-ui.md) R-API-086) finds dependents by a package's name. A `Chart.yaml` names a dependency
by a registry's address and a chart name, and a chart of the same name in another registry is another chart.

```mermaid
flowchart LR
  D["name: common<br/>repository: oci://quader.example.com/web/main/charts"] --> H{"an endpoint's host?"}
  H -->|no| T["text only"]
  H -->|"yes, bound to an OCI repository<br/>(host_roots)"| B["the whole path is the image name's start"]
  H -->|yes| P["project / repository / rest"]
  B --> N["the row's name:<br/>charts/common"]
  P --> N
```

| Option | For | Against |
|---|---|---|
| (a) The address is read when the tag is written, against the addresses of every endpoint, and the row holds the image name (chosen) | One name rule at one place, as every format's; the read is unchanged | A chart stored before an endpoint got an address is not found under it |
| (b) The row holds the whole address, resolved at the read | Follows a change of the addresses | The read resolves every address of the installation's charts, and the filter `dependsOn` no longer takes a package's name |
| (c) The chart's name alone, as the format `helm` keeps it | No address needed | Lists the users of any registry's `common`; an image name has a path, which a chart's name lacks |

**Choice:** (a).

- **Name, not repository.** A package is one name across the repositories that hold it (R-API-029), so the page lists the users of the name,
  whichever repository of this installation their address names. An alias names the subchart's place and is not read. An address Helm
  refuses (`OCI://`, an empty path segment) is none.
- **The version is read as Helm reads it** (measured with Helm 4.3.3 against a registry on the loopback interface [V]):

| `version` | Tags it takes | Example |
|---|---|---|
| a version | that tag alone, `_` standing for `+` | `1.4` takes `1.4`; `1.3.0` does not take `v1.3.0` |
| a range | whole SemVer versions without `v`; a pre-release only where the range names one | `^1.0.0` takes `1.2.3_build`, not `1.4`, `v1.3.0` or `latest` |
| none, or no constraint (`latest`) | unknown | the mark **range not read** |

- **When.** With the tag, in the transaction of its push or copy; a tag moved to anything else loses its rows. A config stored after its
  manifest is settled by the job `oci-describe`, under the lock of the package's row. A restore writes none and marks none: the task
  `describe` reads those versions.
- **Who sees it.** Only a dependent whose version the caller may read is listed ([api-and-ui.md](../api-and-ui.md) Q-API-458), with its
  range. That one line of the configuration is shown without the read of the config blob (Q-OCI-273), as `deprecated` and `kubeVersion` are.
- **Not covered.** A chart a remote cached is no dependent: its tags are cache entries. The Dependencies block still shows text, no links.
- The rule of versions is Helm's own, `internal/formats/helm/version`, which the import rule of R-ARCH-008 lets this format read.

**Applied in the spec:** R-OCI-042, [api-and-ui.md](../api-and-ui.md) R-API-086 and Q-API-455.

### Q-OCI-21020 · The files of a tar layer are read from the stored layer, page by page

Status: **Decided by the development agent on 2026-12-28** (package GAP-72a) — selected from the options below; it stands until the owner
objects. Closes the gap H-3141. Code: `ListTar` of [list.go](../../../internal/malware/modelcheck/list.go) (the walk),
[layer_files_api.go](../../../internal/api/v1/layer_files_api.go) (who may ask), [layer-files.ts](../../../web/src/app/views/packages/layer-files.ts)
(the page).

Context: a model's layer can hold many gigabytes and any number of files. An uncompressed tar names each file in a header of its own, and
the place of the next header follows from the file's size, so the files are found without reading their content.

```mermaid
flowchart LR
  A["Show files"] --> B{"the version names the layer,<br/>a download would be served?"}
  B -->|no| C["404, or held with the code"]
  B -->|yes| D["read headers by ranges<br/>from the cursor's place"]
  D --> E["a page of files,<br/>the next header as the cursor"]
```

| Option | For | Against |
|---|---|---|
| (a) Each page is read from the stored layer when it is asked for (chosen) | No table, no job, nothing for a layer nobody opens; a layer stored before the feature is listed too | Uncompressed tars alone; the total is not known before the end |
| (b) A job keeps the list per digest, as Debian's contents | Compressed layers too; a filter and a total | A job and rows for every layer of every image, most never looked at |
| (c) The whole list in one answer | One request | Memory and time follow the number of files, which a publisher chooses |

**Choice:** (a). The bounds of one page, whichever is met first:

| Bound | Value |
|---|---|
| files | the `limit` of the request, at most `api.page_size_max` |
| headers | 2,000 |
| bytes read from the store | 32 MiB; the walk stops for good at 64 MiB |
| memory charged to the request (`workmem.Charge`) | 16 MiB; the largest page measured allocated 13.2 MiB, one of 200 plain files 0.1 MiB |

- A page that meets a bound before its last file is short and names the next; a client reads on (R-API-010).
- After an entry with holes the reader does not name the next header's place, so a page ends only at the header after that.
- The cursor is sealed and names its layer: another layer's is `400 invalid_cursor`.
- The listing is no download: it is not counted and not recorded.

**Applied in the spec:** R-OCI-041, R-OCI-049.

### Q-OCI-29060 · A rule of a virtual repository is read in the names of the member it decides

Status: **Decided by the development agent on 2026-12-28** — selected from the options below; it stands until the owner objects. Extends
[Q-OCI-279](#q-oci-279--an-official-image-of-docker-hub-is-one-package-and-a-rule-of-either-spelling-applies-to-it).

Context: on a remote of Docker Hub `nginx` and `library/nginx` are one image; in every other repository they are two. A virtual repository
has members of both kinds, and an exposure rule, a token's scope or the repository's own patterns name it, not the member.

| Option | For | Against |
|---|---|---|
| (a) Per member, in the member's names (chosen) | The rule means for the Docker Hub member what it means on that remote and for every other member the name as written | An exclude of one name leaves another member's image of the other name (H-5198) |
| (b) Both spellings for every member | One reading of a name | A Docker Hub member changes what `library/*` and every one-word pattern mean for all other members |
| (c) Both spellings only where every member has them | No mixed case | The usual virtual repository, a local and a Docker Hub member, gets nothing |
| (d) The name as written for every member | No new rule | An include of `nginx` never serves the official image, and an exclude of it does not cover `library/nginx` |
| (e) An include per member, an exclude in both spellings for every member | An exclude covers both names everywhere | Two readings of one rule; "all but the official images" cannot be written |

**Choice:** (a).

```mermaid
flowchart LR
  R["rule of the virtual repository"] --> V{"a member chosen?"}
  V -- "no" --> U["admits what one member that takes part could admit"]
  V -- "Docker Hub remote" --> E["nginx and library/nginx: one image"]
  V -- "any other member" --> W["the name as written"]
```

| Rule of the virtual repository | Docker Hub member, `nginx` or `library/nginx` typed | Another member's `nginx` | Another member's `library/nginx` |
|---|---|---|---|
| include `nginx` | served | served | hidden |
| include `library/nginx` | served | hidden | served |
| exclude `nginx` | refused | refused | served |
| exclude `library/nginx` | refused | served | refused |

| Place | What decides |
|---|---|
| An exposure rule, a token's scope (Q-AUTHZ-163), the member's exposure view, the compiled rows of a list | The member's names (`namesIn`, `Request.Member`) |
| The include and exclude patterns of the virtual repository and of a nested one on the way | The names of the member at the end of the chain (`AdmitsFor`); a write is read in the names of the deployment target |
| A pin rule of the virtual repository, a claim in effect in it | The member's names; the most specific match of either, a pin rule before a claim ([Q-OCI-37920](#q-oci-37920--a-claim-or-a-pin-rule-on-either-name-of-an-official-image-decides-both-for-a-docker-hub-member)) |
| The virtual repository itself, before a member is chosen; the check of an exposure rule | A name is admitted where a member that takes part could admit it (`memberNames`, `virtualState`). A disabled member takes no part. The check warns when the members differ (R-EP-016) |
| The package of a response (R-BAS-081) | The name the client typed, whatever members the repository has: a response for `nginx` and one for `library/nginx` each belong to one package |

One upstream has names with two spellings, Docker Hub without a namespace prefix. The decision before the walk uses the spellings of
the first member that has two; a second such upstream would need them of each.

**Rationale:** a rule keeps the meaning it has in the repository whose content it decides, and adding a member changes no rule for the
others. The refusal before the walk stays, since a name no member could admit is refused there.

**Applied in the spec:** [R-OCI-025](#r-oci-025--remote-repository-docker-hub), [R-OCI-027](#r-oci-027--virtual-repository-resolution),
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-005 and R-REPO-019, [endpoints.md](../endpoints.md) R-EP-013, R-EP-016 and
R-EP-018, [authorization.md](../authorization.md) R-AUTHZ-009, [bastion.md](../bastion.md) R-BAS-080 and R-BAS-081. The gap:
[H-5198](../../security/oci-virtual.md#h-5198--a-rule-of-a-virtual-repository-joins-nginx-and-librarynginx-only-for-its-docker-hub-member).
Code: [index.go](../../../internal/authz/index.go), [exposure.go](../../../internal/authz/exposure.go),
[repository.go](../../../internal/repository/repository.go), [routing.go](../../../internal/repository/routing.go),
[absence.go](../../../internal/bastionmain/absence.go). Tests: `TestR_AUTHZ_005_ARuleOfAVirtualRepositoryIsReadInTheMembersNames`,
`TestR_EP_013_AVirtualRepositoryAdmitsWhatAMemberCouldAdmit`, `TestR_EP_018_AMembersViewIsReadInItsNames`,
`TestR_REPO_005_AVirtualRepositorysPatternsDecideEachMemberInItsNames`,
`TestR_OCI_027_AnOfficialImageAndALocalImageOfTheSameNameThroughAVirtualRepository`,
`TestR_OCI_027_BothModelsAgreeOnAVirtualRepositorysMembersWithTwoSpellings`, and through the stack
`TestR_OCI_025_APatternOfEitherSpellingDecidesAnOfficialImage`.

### Q-OCI-37920 · A claim or a pin rule on either name of an official image decides both for a Docker Hub member

Status: **Decided by the development agent on 2026-12-30** (package SRF-SPELLEDCLAIM-1) — selected from the options below; it stands until
the owner objects. Amends [Q-OCI-29060](#q-oci-29060--a-rule-of-a-virtual-repository-is-read-in-the-names-of-the-member-it-decides).

Context: a pin rule and a claim were looked up once, for the name as typed, and applied to every member, while the patterns and a global
claim at the remote itself read both names of an official image.

| Option | For | Against |
|---|---|---|
| (a) The name as typed for every member | No work | A public image answers for a claimed one, and nobody is told |
| **(b) Both names, for the member in which they are one image (chosen)** | Patterns, claims and pin rules have one reading; the other members keep the name as written | Members of one request can be decided by different rules |
| (c) Both names, for every member | One lookup | Changes what `library/…` means in a repository of one's own |
| (d) A hint where a claim is written | Small | The protection depends on its reader |

**Choice:** (b). For a member that is a remote of Docker Hub:

1. A pin rule comes before a claim, whichever of the two names each covers.
2. Among pin rules, and among claims, the most specific match of either name decides.
3. "Most specific" is compared on the canonical name: an exact name before every wildcard, then the longer literal, where a match of the
   short name counts as if its literal began with `library/`. So `*` and `library/*` are equal for `nginx`, and `ngi*` comes before `library/*`.
4. On a tie the name as typed decides.

Every other member is decided by the name as typed: a claim on `nginx` claims nothing in a local repository's `library/nginx`, and an
automatic claim is the name that was pushed.

| Reader | Follows the rules |
|---|---|
| A request, a merged list, the search guard (a word is held in both names) | per member |
| The pin rules of a nested virtual repository; the lift of a remote refusal (R-REPO-023) | in the remote's names |
| The names a remote refuses, as the lists show them | the same; where two pin rules tie the name is shown, since either name may be typed |
| The shadowing check of a first publish and of a change (R-REPO-048) | the claims that decided for any member |
| **Explain a path** | the answer names the rule of the name as typed; a member another rule decides names its own (`decidedBy`) |

**Applied in the spec:** [R-OCI-027](#r-oci-027--virtual-repository-resolution), [repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-019 and R-REPO-023. Code: `ruleFor` and `pinFor` of [ruling.go](../../../internal/repository/ruling.go), `pinnedTo` of
[refused_names.go](../../../internal/repository/refused_names.go), [explain.go](../../../internal/virtual/explain.go). Tests:
`TestR_OCI_027_APinRuleAndAClaimOnEitherNameDecideTheDockerHubMember`,
`TestR_OCI_027_TheMostSpecificRuleOfEitherNameDecidesTheDockerHubMember`,
`TestR_REPO_018_ANestedPinRuleOnEitherNameDecidesTheDockerHubMember`, `TestR_REPO_018_APatternBesideAPinRuleChangesTheReasonAlone`,
`TestR_OCI_027_APrefixPinRuleBesidePatternsReadsTheLocalMemberAsTyped`, `TestR_ARCH_008_ANameThatCannotBeFoldedHasNoRuleInEitherSpelling`,
`TestR_CUR_002_AClaimOnEitherNameKeepsBothWordsFromDockerHub`,
`TestR_CUR_002_AnExcludePatternOfADockerHubRemoteKeepsBothWords`, `TestR_REPO_048_AClaimOnEitherNameCountsForTheShadowingChecks`,
`TestR_REPO_023_TheRefusedNamesAreWhatTheRemoteRefuses`.

### Q-OCI-57050 · A mount is recorded at its source and counts no download

Status: **Decided by the development agent** on 2026-12-31 (package SRF-MOUNTAUDIT-1) — selected from the options below; it stands until the
owner objects. **Built:** `SourceRef.Mount` of [host.go](../../../internal/formats/host.go), set by `handleMount` of
[handlers_mount.go](../../../internal/formats/oci/handlers_mount.go) alone, `Link` of [ingest.go](../../../internal/formathost/ingest.go),
`DeliveryMount` of [stats.go](../../../internal/items/stats.go). Tests: unit `TestR_OCI_012_AMountIsRecordedAtItsSource`,
`TestR_OCI_012_AMountsEventNamesNoTimeAndCountsNothing`, `TestR_OCI_012_ADownloadsEventNamesAKnownDelivery`,
`TestR_OCI_012_TheClientsMountAloneIsMarkedAsOne`.

Context: a mount links a blob of one repository into another without a transfer. Two logs could name it, the source's and the target's.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `artifact.downloaded` at the source with `delivery: mount`, without a count (chosen) | Who reads the source's log sees who took its content | Told from a `GET`; the download figures, by which cleanup rules may decide, do not grow with every push that shares a base layer | One value more of `delivery` |
| (b) The source's name on the target's event | One event | Nothing at the source | Can name to the target's readers a repository they cannot see |
| (c) No event | The target's log alone holds the mount | One value of `delivery` less | Who reads the source's log does not see who took its content |

**Choice:** (a). The caller may read the content from then on under the target's name. A deploy by checksum is counted
([Q-STOR-36060](../storage.md#q-stor-36060--a-deploy-by-checksum-is-a-download-of-its-source)): a person's single act. Clients mount shared
layers with every push. The contract gains a member of `SourceRef`; `ContractVersion` stays.
**Applied in the spec:** R-OCI-012, [storage.md](../storage.md) R-STOR-015,
[operations-and-observability.md](../operations-and-observability.md) R-OPS-015 and its table of events.

### Q-OCI-47190 · A manifest that embeds a blob's content is refused by its tag to who may not read the blob

Status: **Decided by the development agent on 2026-12-30** (package SRF-TAGMANIFESTREAD-1) — selected from the options below; it stands until
the owner objects.

Context: a descriptor may carry the bytes its digest names (`data` of the image specification). The manifest of a tag is a document, which
`content:metadata-read` alone reads; a config, a layer and a manifest by its digest are artifacts, which it does not.

| Option | For | Against |
|---|---|---|
| **(a) The tag's `GET` answers such a manifest as the `GET` of the embedded target, for a caller who may not read that target (chosen)** | The content has one decision, wherever it lies; everyone who may pull is served as before and nothing is parsed for them | That caller does not read the document of such an image by its tag |
| (b) The registry refuses a manifest with `data` | Nothing to decide at the read | The image specification allows it, and artifacts without a config use it |
| (c) `data` is taken out of the answer | The caller reads the rest | The bytes no longer have the digest the client verifies |

**Choice:** (a).

| Case | Answer to a caller who may not read the embedded target |
|---|---|
| `GET` of the tag, `data` other than `{}` in the config, a layer, an index entry or the subject | the refusal of the target's `GET` |
| `data` of `{}` alone (the specification's empty descriptor) | served |
| `HEAD` of the tag | served: it carries no bytes |

The question whether a caller may read the manifest by its digest comes first, in memory; only where it is refused is the body read. A
virtual repository asks it in the member that serves. An Ollama manifest has the same rule ([ollama.md](ollama.md) R-OLL-003); the
member is found there whatever the case of its letters.

A remote's referrers list is made by Quader and has no digest to keep, so its descriptors are listed without `data` for every caller; a
client fetches the manifest by its digest (R-OCI-024). A local repository's list carries none.

**Applied in the spec:** R-OCI-009, R-OCI-024, [ollama.md](ollama.md) R-OLL-003. Code: `refuseEmbedded` and `withoutContent` of
[embedded.go](../../../internal/formats/oci/embedded.go), `Manifest.Embedded` of [manifest.go](../../../internal/formats/oci/manifest/manifest.go),
`refuseEmbedded` of [handlers_manifest.go](../../../internal/formats/ollama/handlers_manifest.go). Tests:
`TestR_OCI_009_AManifestThatEmbedsABlobIsReadByWhoMayReadTheBlob`, `TestR_OCI_024_AReferrerIsListedWithoutItsContent`,
`TestR_OLL_003_AManifestThatEmbedsABlobIsReadByWhoMayReadTheBlob`.

### Q-OCI-57110 · A copy leaves Quader's receipt behind, and the target gets its own

Status: **Decided by the development agent on 2026-12-31** (package SRF-RECEIPTCOPY-1) — selected from the options below; it stands until
the owner objects.

Context: Quader's receipt of an image is a referrer (R-SIG-054) whose signed statement names the repository that received the image. It is
made again there when the malware state or the identity changes (R-SIG-053). A copy, a promotion and a move write the signing work of the
target's files at once (Q-SIG-507).

| Option | A verifier and a policy at the target | What the target names of the source |
|---|---|---|
| **(a) The receipt stays behind (chosen)** | No receipt until the target's own is made, as after a push; then one, of the target | Nothing |
| (b) It goes along, marked as Quader's | The source's at once, two later; the source's is never made again there, so an old malware state or a retired identity stays | The source, to every reader of the target |
| (c) It goes along until the target's own is made | The source's at once | The source for that time, and without end while signing is off |
| (d) The target's receipt names the copy's source | Its own receipt | The source, signed, for good |

**Choice:** (a). A receipt is a statement of one repository; in another it is true in the wrong place, and nothing mends it there.

| Case | What happens |
|---|---|
| A referrer marked as Quader's (`oci_manifests.receipt`), its bundle, an attachment tag that names it | In no closure; the empty config goes along where something copied names it |
| The receipt's own path | It is no version, so a copy takes nothing and says `not_in_a_version`, as for the receipts in a copied folder; by its digest it is no tag, `404` |
| A tag a person set on the receipt, an index that lists it | Copied content: the manifest goes along whole and carries no mark, as if it had been pushed |
| A move | The source's receipt follows its manifest through the removal hook's cascade (R-SIG-025), as in a delete: in the move's transaction, for good, recorded as `artifact.deleted` and journaled ([storage.md](../storage.md) Q-STOR-801). It holds no config or layer of the image in the source. It stays while the manifest stays for another tag |
| The entries of the signature store (`CopySignatureAttachments`), every format | A receipt (source `issued`, role `attestation`) is not attached in the target; npm's registry signature is, as it names no repository |
| A publisher's referrer, and a receipt a client pushes itself | Goes along: it is what somebody published |
| Signing off, no identity, or a copy out of a remote with `signing.attestations.fills: false` | The target has no receipt until discovery makes one |

After a move no receipt says where the image came from; the target's `package.published` names it (`copiedFrom`).

**Applied in the spec:** R-OCI-059, Q-OCI-323, [signatures.md](../signatures.md) R-SIG-004 and R-SIG-053, [storage.md](../storage.md)
R-STOR-019, Q-STOR-764 and Q-STOR-801. Code: `closureWalk.edges` of [copy.go](../../../internal/formats/oci/copy.go), `followers` of
[hooks_remove.go](../../../internal/formats/oci/hooks_remove.go), `removeRows` of [delete.go](../../../internal/items/delete.go). Tests:
`TestR_OCI_059_ACopyLeavesQuadersReceiptBehind`, `TestR_OCI_059_ASignedIndexIsPromotedWithItsSignatures`,
`TestR_STOR_119_AMoveLeavesWhatAKeptTagNamesInTheSource`, `TestR_SIG_053_AFilesAttestationWaitsForItsVerdictAndFollowsTheMalwareState`.

### Q-OCI-70660 · A digest is called "not scanned yet" only when the repository or its upstream has it

Status: **Decided by the development agent** on 2027-01-01 (SRF-VIRTUALDIGESTHELD-1) — selected from the options below; it stands until the
owner objects. **Built.** R-OCI-022, R-OCI-027. Completes
[Q-REPO-8570](../repositories-and-proxy.md#q-repo-8570--a-read-refused-until-its-image-is-scanned-downloads-the-image); Q-OCI-240 and Q-OCI-245 stand.

Context: under `onMissingData: block` the image gate refuses every manifest it has no scan of, and a digest the repository never saw is one.
"Not scanned yet, try again" is a statement about an image that exists, and in a virtual repository it ends the walk.

```mermaid
flowchart LR
  G["the gate: not scanned yet,<br/>no row of the manifest"] --> C{"in the cache?"}
  C -->|yes| J
  C -->|no| U{"fetched from the upstream"}
  U -->|"has it"| J{"the gate, again"}
  J -->|"an image"| R["403, recorded,<br/>the download starts"]
  J -->|"no image"| S["served"]
  U -->|"lacks it"| N["404, the walk goes on"]
  U -->|"cannot be asked"| F["the engine's answer:<br/>a failure or a miss of the walk"]
```

| Option | For | Against |
|---|---|---|
| (a) The upstream is asked by `HEAD` before the refusal | Nothing is stored before the refusal | A fetch into a writer of the format's own is not allowed (R-STOR-015), so a new method of the contract; asked again at every refused read; an index fails its first read |
| (b) The walk goes on past a member that has no row of the digest | No request | A member whose upstream has the image would be passed over, and a later one with a looser setting would serve what the first holds back |
| (c) The manifest is fetched and stored for nobody, then judged, as by tag (chosen) | The contract as it is; the `GET` the download would send; the next read asks no upstream; the block is recorded of a manifest the repository holds | At most 4 MiB stored before the refusal, by a caller who may fill, on its budget |

**Choice:** (c). The fetch is the caller's: the circuit, the negative entries, the right to fill and step 9a apply as to every fetch, and
nothing of it reaches the response. A refusal that rests on a scan (a finding, a scan that ended for good) is answered without it. A refusal of
a manifest the repository holds no row of carries its record with it (`errs.Unrecorded`): the read by digest drops it and asks again, and
every other caller has it recorded.

**Applied in the spec:** R-OCI-022, R-OCI-027, R-VULN-016, R-STOR-015, [image-scanning.md](../../security/image-scanning.md) H-814. Code:
`heldDigest` of [probe.go](../../../internal/formats/oci/probe.go), `refuseBlockedImage` of
[handlers_manifest.go](../../../internal/formats/oci/handlers_manifest.go), `gateImage` of
[enforce.go](../../../internal/vuln/enforce/enforce.go). Tests: `TestR_OCI_027_ADigestAMemberDoesNotHaveIsServedByTheNext`,
`TestR_OCI_022_ADigestTheUpstreamLacksIsUnknownAndNotUnscanned`, `TestR_VULN_015_ABlockIsRecordedOfAManifestTheRepositoryHolds` (unit),
`TestR_OCI_027_AMemberRefusesAsUnscannedOnlyWhatItsUpstreamHas` (area `ocivirtual`).

### Q-OCI-86080 · A list reads one platform of an index, its page at most 100, and both count all

Status: **Decided by the development agent** on 2027-01-02 (SRF-OCITAGCHILDREN-1) — selected from the options below; it stands until the
owner objects. **Built.** R-OCI-031, R-OCI-058. Q-OCI-221 stands: a size is the sum over the platforms held.

Context: an index a client pushes names up to 10,000 manifests (R-OCI-020), one a mirror plans up to 1,000. A list shows of them what one
platform says of the image, and a page shows each.

| Option | For | Against |
|---|---|---|
| (a) A list reads the first platform that is no attestation; the page reads at most 100 children, platforms before attestations, and says how many there are (chosen) | Every list reads at most two manifests a tag; an image of up to 100 children shows all of them | The platforms past the bound are not named on the page; each stays pullable and `docker buildx imagetools inspect` lists it |
| (b) The platforms in pages of their own | Every platform is reachable on the page | An endpoint and a pager for images nobody was seen to build |
| (c) A smaller bound on what an index may name | One bound | A client's push of an index the format allows is refused |

**Choice:** (a).

- The size, the number of platforms and the number held are summed by the statement over all children, never over the listed ones.
- The facts are those of the platforms the page lists, as far as the repository holds them.
- What the version page reads of the manifests (annotations, blobs, configurations, chart files) is asked for in bytes first and charged to
  the request's memory until its answer is written, and every listed child by its count; what a tag holds that moved in between is charged
  after the read. A request the replica has no room for gets the answer of
  [architecture.md](../architecture.md) R-ARCH-005, step 4. A job that renders pages charges each page to a step of its run and gives it
  back with the page (`chainRenderer.Get`, `liveBadge`).
- An earlier image of a tag (R-OCI-058) names at most 100 platforms, with the number of the others.
- The signature answers of a version (R-SIG-063) cover the platforms listed, and the page says so; the signature gate decides each pull by
  its digest and knows no such bound.

**Applied in the spec:** R-OCI-031, R-OCI-058, [signatures.md](../signatures.md) R-SIG-073. Code: `maxPlatforms` of
[view.go](../../../internal/formats/oci/view.go), `TagViews` and `TagFacts` of
[store_manifests.go](../../../internal/formatdata/oci/store_manifests.go), `OCITagViews`, `OCIChildPlatforms`, `OCITagFacts` and
`OCITagFactsBytes` of [oci_manifests.sql](../../../internal/meta/postgres/queries/oci_manifests.sql). Tests: those named in R-OCI-031.

### H-5166 · A chart's dependency on a chart of the other kind of repository is not under Used by

Stage: R-OCI-042, [helm.md](helm.md) R-HELM-022. Subject: a chart in an OCI repository that names a chart of this installation's Helm
repository (`https://…/api/helm/…`), and a chart in a Helm repository that names one at `oci://`. **Used by** stays within one format: both
charts list the dependency as text, and the chart it means does not list its user. Live for an installation that keeps charts in both kinds
of repository and lets them depend on each other; what would end it is a dependency row that names the format it leads to.

### H-2118 · A chart's README is shown while a gate would refuse its package

The README of a Helm chart is wiki content (R-AUTHZ-034), decided by the wiki's read and not by the checks of a download of the chart's
package, which the configuration and the values are held by. A chart whose package the malware gate, a vulnerability block, the delivery
rules or the signature gate refuses still shows its README to a caller who may read the wiki. Live since R-OCI-042; real for a chart
blocked by a remote's rules or by a finding, whose README text a reader of the repository sees while Helm's pull is refused. The text is
rendered and sanitized as every README is, so what it shows is the author's text, not executable content.

*Kept on 2026-12-02 by the development agent (decision #17):* delivery rules and gates decide what is delivered, not what is read about
(Q-CUR-267 of [remote-curation.md](../remote-curation.md)). Whoever decides on the package needs its README, which is sanitized text
and no artifact a client gets; the wiki's read still holds.

### H-3740 · A foreign layer the manifest's row does not record is not seen when the manifest is served

The serve-side check of R-OCI-056 ([Q-OCI-346](#q-oci-346--what-is-stored-already-is-refused-by-the-layers-its-row-records)) reads the
layers `oci_manifests.blobs` records: at most 1,000 layers and 200 KiB, and no index entry. A manifest stored before R-OCI-056 refused
foreign layers can therefore still be served when its foreign layer lies beyond that bound or is an index entry of a foreign type; a
Bastion serves a manifest it cached before the upgrade until its revalidation
([H-385](../bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period)); the
route `/files/` serves the manifest's bytes to a person, who is not sent anywhere. Real only for data stored before this change or
restored from an older backup; no manifest can enter with a foreign layer since.
