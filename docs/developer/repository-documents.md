# Repository documents

The members of the repository document that are particular to a format or a feature, as `POST /api/v1/projects/{projectKey}/repositories`,
`PUT` and `PATCH` take them (JSON, shown as YAML). The members every format shares are in [api/openapi.yaml](../../api/openapi.yaml)
and the generated [Management API](../manual/reference/api.md#repositories) reference. OCI and Debian are shown below; the members of
every other format with settings are its `<Format>Settings` schema there (the formats with **Settings of its own** in
[format-capabilities.md](format-capabilities.md#repositories-and-clients)). A whole number in a format's member is stored as a plain
integer, however it was sent (`7.0` and `7e0` as `7`,
[Q-REPO-735](../spec/repositories-and-proxy.md#q-repo-735--a-whole-number-of-a-formats-settings-is-stored-as-a-plain-integer)).

## What asks for a recent sign-in

`widens` of [widening.go](../../internal/repository/widening.go) compares the stored document with the new one, and `updateTx` asks the
caller's `RaiseGate` when it reports a widening, behind every other rule and before the first write ([Q-AUTHZ-1300](../spec/authorization.md#q-authz-1300--a-repository-write-that-widens-asks-for-a-recent-sign-in-inside-the-write)):
another `remote.url`, a further extra host, a weaker `signatures`, `malware` or `vulnerabilities`, a further Bastion. `createBastions` asks for
a create that names a Bastion, `resolveLevels` for a raised level. A member whose change widens a repository gets its line there.

## Vulnerability scanning

Members of the repository document of `POST /api/v1/projects/{projectKey}/repositories`, `PUT` and `PATCH /api/v1/projects/{projectKey}/repositories/{repoKey}` (JSON, shown as YAML), not keys of
`quader.yaml`. Sources: [internal/vuln/settings.go](../../internal/vuln/settings.go), the schemas
[npm/settings.schema.json](../../internal/formats/npm/settings.schema.json) and
[nuget/settings.schema.json](../../internal/formats/nuget/settings.schema.json). A member that sets some fields takes the defaults of the
others.

```yaml
vulnerabilities:                        # local and remote npm and NuGet repositories; a virtual repository or another format answers 422, reason not_for_kind
  enabled: true                         # default; false: neither evaluated nor blocked; the open findings resolve, and return with their statuses when it is on again
  matchPublicAdvisories: auto           # default: auto | always | never (R-VULN-010)
  blockMalicious: true                  # default: refuse the versions an open malicious finding names
  onMissingData: allow                  # default: allow | block; block refuses a version of an ecosystem whose data was never imported completely
npm:
  audit:                                # every class (R-NPM-038, R-VULN-017)
    local: true                         # example; left out (the default): local while vulnerabilities.enabled is true, the OSV source is not off and mode is not set
    mode: forward                       # example: forward | disabled, used while local is not true; left out: forward on remote and virtual, disabled on local repositories
    providerURL: null                   # default: the remote's upstream URL; mode forward only; https, no user info, query or fragment
    timeout: 30s                        # default; 1s to 300s; mode forward only
    maxBodySize: 1MiB                   # default; 1KiB to 10MiB as sent, ten times that decompressed; larger bodies answer 413
nuget:
  vulnerabilityInfo: local              # example: local | upstream (remote and virtual, R-NUGET-023) | off; left out (the default): local while vulnerabilities.enabled is true and the OSV source is not off, else upstream on a remote or virtual repository and off on a local one
```

| `matchPublicAdvisories` | remote repository | local repository |
|---|---|---|
| `auto` | matched when the upstream host is in `vulnerabilities.matching.public_upstreams` | matched unless a namespace claim in effect in the repository covers the name (an internal name, R-VULN-010) |
| `always` | matched | matched, claimed names included |
| `never` | not covered | internal |

A change of `enabled`, `matchPublicAdvisories` or the upstream URL enqueues a `vuln-rescan` of the repository in the same
transaction; `blockMalicious` and `onMissingData` act from the repository snapshot without a job.

## OCI: the document, the token service and the registry API

An OCI repository is created like any other (`POST /api/v1/projects/{projectKey}/repositories`, `format: oci`). What is particular
to the format, as a document (JSON, shown as YAML). Sources: the descriptor in [format.go](../../internal/formats/oci/format.go), the
schema [oci/settings.schema.json](../../internal/formats/oci/settings.schema.json), the remote rules in
[validate_remote.go](../../internal/repository/validate_remote.go) and [validate_mirror.go](../../internal/repository/validate_mirror.go).

```yaml
key: docker-hub                         # example; the key is a component of every image reference
class: remote                           # example: local | remote | virtual
format: oci
local:
  packageOwnership: enforce             # default for OCI: the first push of an image name records its owners
remote:
  url: https://registry-1.docker.io/    # default; a path is a namespace prefix: https://ghcr.io/acme serves app from ghcr.io/acme/app
  authMode: none                        # default: none | basic | bearer; bearer sends the password as a static token and runs no handshake
  username: ""                          # default; basic only
  password: {value: "<access token>"}   # example; write-only, a read shows {"set": true}
  extraHosts: [{pattern: auth.docker.io, sendCredentials: true}]   # default for the Docker Hub URL only: its token realm; another registry gets []
  cache:
    metadataTtlSeconds: 300             # default for OCI: a tag is revalidated with a HEAD after this period
    notFoundTtlSeconds: 300             # default for OCI
  mode: pullThrough                     # default: pullThrough | mirror
  mirror:
    discovery: auto                     # default: auto | listing (the registry's catalog) | names (the include patterns without a wildcard); OCI has no change feed
    maxBytes: null                      # default; a mirror of https://registry-1.docker.io/ needs this or include patterns with a literal prefix
oci:
  mirror:                               # remote repositories only (422, reason not_for_kind, for another class); read in mode mirror
    tags: ["latest"]                    # default; 1 to 64 patterns with * and ?, each ^[a-zA-Z0-9_.*?-]{1,128}$; a tag without a wildcard is always kept
    excludeTags: []                     # default; at most 64 patterns
    platforms: []                       # default: every platform; at most 32 of os/arch or os/arch/variant; linux/arm64 includes linux/arm64/v8
virtual:
  members: [docker-local, docker-hub]   # example; local and remote OCI repositories of the same project, in order
  deployTarget: docker-local            # example; the local member that receives pushes, uploads and mounts; null: no push (403 DENIED)
```

An Owner of the project without `repositories:write-config` cannot change `oci.mirror` (`422 admin_only`), as for
`remote.mirror`. The other members of `remote` and of `virtual` are those of every format ([manual](../manual/administer/repositories.md#settings-that-are-set-through-the-api)).

The token service and the registry API, as a client reaches them:

| Request | Answer |
|---|---|
| `GET /v2/_token?service=<host>&scope=repository:<projectKey>/<repoKey>/<name>:pull,push` with `Authorization: Basic <any user>:<quader token>` | `200 {"token": "qdr_rgt_…", "access_token": "qdr_rgt_…", "expires_in": 300, "issued_at": "<RFC 3339>"}` (`expires_in` is `oci.token_lifetime`, less when the Quader token expires sooner); the grant holds the actions of each scope the caller may hold, and nothing for the others. Without a credential: an anonymous token where anonymous access is on, else `401` |
| `POST /v2/_token` with `grant_type=password&username=<any>&password=<quader token>&service=…&scope=…` (containerd) | the same |
| a malformed request (a wrong `service`, a bad form) | `400` with one body for both kinds of client: the distribution list `{"errors": [{"code": "UNSUPPORTED", …}]}` and OAuth 2.0's `error` and `error_description` |
| a repository route with a registry token that lacks the action | `401` `UNAUTHORIZED` with `error="insufficient_scope"`, so the client asks for a new token |
| a repository route with a token that holds the action, but no permission | `403` `DENIED`; a repository the caller may not see answers `404` `NAME_UNKNOWN`, the same as one that does not exist |

The errors of the registry routes are the distribution specification's list, `{"errors": [{"code": "MANIFEST_UNKNOWN", "message": …, "detail": null}]}`
([errors.go](../../internal/formats/oci/errors.go)); the message carries what a person needs, and the `oci_*` codes of [the registry](../../internal/errs/codes.go)
map onto these codes. The table of codes and statuses is R-OCI-008 of [formats/oci.md](../spec/formats/oci.md).

## Debian (APT): the document, the signing keys, the coordinates and the index

A Debian repository is created like any other (`POST /api/v1/projects/{projectKey}/repositories`, `format: deb`); the classes are
`local`, `remote` and `virtual`. What is particular to the format, as a document (JSON, shown as YAML).
Sources: the descriptor in [format.go](../../internal/formats/deb/format.go), the schema
[deb/settings.schema.json](../../internal/formats/deb/settings.schema.json), the rules in [validate_deb.go](../../internal/repository/validate_deb.go)
and [validate_deb_mirror.go](../../internal/repository/validate_deb_mirror.go).

```yaml
# a local repository
key: deb-local                          # example
class: local
format: deb
local:
  packageOwnership: enforce             # default for Debian: the first upload of a package name records its owners
deb:                                    # a change of any member rebuilds every suite at once
  architectures: [amd64, arm64]         # default; 1 to 32 of ^[a-z0-9][a-z0-9-]{0,31}$, not all; the architectures of stored files are added
  compression: []                       # default; [xz] adds Packages.xz beside the Packages.gz that is always built
  origin: quader                         # default; the Origin of every Release, 1 to 64 printable ASCII characters without ':'
  label: deb-local                      # default: the repository key; the Label of every Release, same rule
---
# a remote repository
key: debian                             # example
class: remote
format: deb
remote:
  url: https://deb.debian.org/debian/   # default; the root of the archive (the directory holding dists/ and pool/); example: http://archive.ubuntu.com/ubuntu/
  cache:
    metadataTtlSeconds: 600             # default for Debian: a release file is revalidated after this period
    notFoundTtlSeconds: 300             # default for Debian
  integrity:
    checksumPolicy: verify-if-available # example; require refuses a package file no parsed index lists (502 upstream_digest_missing)
  mode: pullThrough                     # default: pullThrough | mirror
  mirror:
    maxBytes: null                      # default; a mirror of https://deb.debian.org/debian/ needs this or include patterns with a literal prefix (422 mirror_unbounded)
deb:
  upstreamKeys: null                    # default: the releases are stored unverified; an ASCII-armored block of 1 to 32 public certificates, at most 256 KiB
  upstreamKeyList: []                   # read-only: each key of upstreamKeys with fingerprint, userId, created and, for one that ends, expiresAt, derived on save
  acceptExpiredKeys: false              # default; true: a key that has expired since verifies what it signed while valid (an archive); needs upstreamKeys (422, reason needs_other)
  acceptExpiredReleases: false          # default; true: a release past its Valid-Until is taken, its signature still checked (an archive); needs upstreamKeys (422, reason needs_other)
  mirror:                               # present in both modes, read in mode mirror
    suites: []                          # default; 1 to 32, required in mode mirror (422 required); example: [trixie, trixie-updates]
    components: [main]                  # default; 1 to 32
    architectures: [amd64]              # default; 1 to 16, not all (always kept)
    translations: [en]                  # default; at most 16 languages of i18n/Translation-<language>
    sources: false                      # default; true keeps the Sources indexes and the source package files
---
# a virtual repository
key: apt                                # example
class: virtual
format: deb
virtual:
  members: [deb-local, debian]          # example; local and remote Debian repositories of the same project, in merge order; a remote member needs deb.upstreamKeys (422, reason needs_other)
  deployTarget: deb-local               # example; the local member that receives uploads and deletions; null: none (403)
deb:
  suites: []                            # default; the suites the remote members are merged into, served besides those of the local members, at most 32; example: [trixie]
  components: [main]                    # default; the components merged, 1 to 32
  architectures: [amd64, arm64]         # default; as for a local repository, plus binary-all
  compression: []                       # default; [xz] adds Packages.xz
  origin: quader                         # default
  label: apt                            # default: the repository key
```

- `deb.upstreamKeys` is checked on save: a block that does not parse (only `PGP PUBLIC KEY BLOCK` armor), holds secret key material, a
  non-signing key, an RSA key above 8192 bits or a signing key of RSA or DSA below 2048 bits, or no key that is valid now answers `422 invalid_value` at `/deb/upstreamKeys`.
  `deb.acceptExpiredKeys` takes a file whose keys have expired and carries the warning `deb_expired_keys_accepted`; `deb.acceptExpiredReleases`
  takes a release past its `Valid-Until` and carries `deb_expired_releases_accepted`; switching it off stops serving the stored releases past
  their date. `rpm.upstreamKeys` and
  `rpm.acceptExpiredKeys` follow the same rules, `rpm.upstreamKeyList` lists the keys as `deb.upstreamKeyList` does. A
  remote without keys carries the warning `deb_upstream_unverified` and cannot be a mirror (`422 deb_upstream_keys_required`). An
  update that removes fingerprints is journaled as the part `upstreamKeysRemoved` of `repository.narrowed`.
- A virtual repository gets its own signing key at its creation and its first build at once; later builds follow a member's publication (at most
  every `deb.virtual_index_interval`), a change of the repository or its members, and the refresh task. A build that cannot merge a member
  (`member_unverified`, `member_expired`, `member_rollback`, `member_unavailable`, `member_invalid`, `member_withheld`) publishes nothing and keeps the last generation.
- An Owner of the project without `repositories:write-config` cannot change `deb.mirror` (`422 admin_only`), as for
  `remote.mirror`. The other members of `local` and `remote` are those of every format
  ([manual](../manual/administer/repositories.md#settings-that-are-set-through-the-api)).

The management operations of the format, below `/api/v1/projects/{projectKey}/repositories/{repoKey}`
([deb_coordinates.go](../../internal/api/v1/deb_coordinates.go), [index_state.go](../../internal/api/v1/index_state.go),
[reindex.go](../../internal/api/v1/reindex.go)); the signing keys are the shared `signing-keys` operations of every format that declares keys
([signing_keys.go](../../internal/api/v1/signing_keys.go), [repokeys.md](repokeys.md)). A remote repository answers the key
operations and the reindex with `422 not_applicable`; a virtual repository has keys, an index state and a reindex (which
merges the members again: `OwnIndexer`, Q-REPO-681); a package moves between suites in the local member that holds it:

| Request | Permission | Answer |
|---|---|---|
| `GET signing-keys` | `read` | `200 {"kind": "openpgp", "rotation": "co-sign", "keys": [{"kind", "fingerprint", "keyName" (null), "algorithm" (1 or 22), "bits", "keyCreatedAt", "boundSince", "state" (primary, next, withheld, retired), "origin" (generated, imported), "publicKey", "createdAt", "createdBy", "promotedAt", "promotedBy", "withheldAt", "retiredAt", "retiredBy"}]}`, newest first; never a private key |
| `POST signing-keys` with `{"generate": true}`, or `{"privateKey": "<armored secret key>", "passphrase": "…"}` (at most 64 KiB and 1 KiB; the passphrase is used once) | `manage` | `201` with the next key; from the next build every suite is signed by the primary and the next key. `409 signing_key_state` while a next key exists, `422 signing_key_unsupported` for a key the rules refuse, `409 signing_key_known` for a fingerprint Quader holds in any state |
| `POST signing-keys/promote` | `manage` | `200` with the list after the promotion; the old primary is retired and its private key erased; journaled `repository.signing_key.promoted`. `409 signing_key_state` without a next key |
| `DELETE signing-keys/{fingerprint}` | `manage` | `204`: the next key is retired, or the retirement of a withheld key is confirmed; the private key is erased; journaled `repository.signing_key.retired`. The primary answers `409 signing_key_state` |
| `POST signing-keys/{fingerprint}/reinstate` | `manage` | `200`: a withheld key returns to `primary` when there is none, else to `next` when there is none, else `409 signing_key_state`; `repository.signing_key.reinstated` |
| `PUT deb/coordinates` with `{"path": "pool/…", "coordinates": [{"distribution", "component"}]}` | an added coordinate `deploy`, a removed one `delete`, both with ownership | `200` with the body of an upload; `422 validation_failed` for an empty list (`invalid_value`) or a crossed bound (`out_of_range`: 64 suites per repository, 32 components per suite, 32 coordinates per file); `409 conflict` when the coordinates changed while the request was decided; a change is journaled (`deb.coordinates.changed`) |
| `GET index[?waitFor=<suite>:<changeSeq>[,…]]` (the shared state of every format that builds its index, [index-builds.md](index-builds.md)) | `read` | `200 {"units": [{"unit", "changeSeq", "publishedSeq", "generation", "publishedAt", "state" (pending, current, failed), "reason" (failed only: no_signing_key, key_too_young, interrupted, spool_busy, spool_too_small, build_error), "signedBy", "deb": {"components", "release", "memberReleases"}}]}`; with `waitFor` (at most 64 suites) after every named suite published its number or `deb.index_wait_max` passed, at most nine tenths of `api.handler_timeout`, and at once for a number above the suite's `changeSeq` and for a `failed` suite no build of which runs or is due; the wait holds no transaction. A virtual repository answers its state with the member reasons (`member_unverified: <key>` …, without the key to a caller who does not read its configuration) and refuses `waitFor` (`422 validation_failed`), as a remote does, which answers `{"units": [], "upstream": [{"unit", "publishedAt", "storedAt", "release"}]}`: the suites it holds |
| `POST reindex` (optional `Idempotency-Key`) | `manage` | `202` with the job: every suite rebuilt from the rows, suites without files dropped, rows of items that no longer exist removed; a waiting automatic build becomes this full build; `409 reindex_running` naming a reindex that waits or runs |

The format's own route answers a client, below `/api/deb/{projectKey}/{repoKey}/`: `PUT upload/<file>.deb?distribution=<suite>[&component=<component>]`
(both repeatable or comma-separated, at most 16 each; `component` defaults to `main`) answers `201` or `200` with
`{"path", "package", "version", "architecture", "sha256", "coordinates", "index": [{"distribution", "changeSeq", "publishedSeq"}]}`,
and the problem details of R-ARCH-023 with the `deb_*` codes of [error codes](../manual/reference/error-codes.md) otherwise. `Cache-Control` is
`private, max-age=0, must-revalidate` on `InRelease`, `Release`, `Release.gpg`, the plain index paths and `signing-key.asc`, and
`private, max-age=31536000, immutable` on by-hash and package files; the table of codes and headers is R-DEB-005 of
[formats/debian.md](../spec/formats/debian.md#r-deb-005--errors-and-response-headers).

## Malware scanning

```yaml
malware:                                # repository document member, every class of every format
  onlyChecked: false                    # default; true: only checked artifacts are served from this repository and through every virtual repository that lists it; an Owner switches it on, switching it off needs repositories:write-config or vulnerabilities:triage
```
