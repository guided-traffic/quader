# Generic format

Status: the local class is built (milestone M1: R-GENERIC-001 to R-GENERIC-008, R-GENERIC-016 to R-GENERIC-018, and the checksum files of R-GENERIC-019); the
remote class is built (GN-1: R-GENERIC-009, R-GENERIC-021 to R-GENERIC-023, R-GENERIC-025, the preset of R-GENERIC-026; GN-P4b: its
delivery rules by path, R-GENERIC-024; the format registers the classes `local`, `remote` and `virtual`,
[generic.go](../../../internal/formats/generic/generic.go)); the virtual class is built (GN-2: R-GENERIC-010, R-GENERIC-027 to
R-GENERIC-030, [virtual.go](../../../internal/formats/generic/virtual.go)); block B's F1 is built whole, with the screens, the setup and
the guide of each class (GN-3: R-GENERIC-031, the screens of R-GENERIC-026, R-GENERIC-029 and R-GENERIC-033) and the test suites
(R-GENERIC-032). R-GENERIC-011 is built: its first rule is R-GENERIC-004's, the copy and move of items of any format into a generic
repository is M8-P3's. R-GENERIC-012 is built (FC-41): a local repository reads modules by the Maven 2 layout its setting names.
R-GENERIC-013 is built (FC-42, SW-21): a remote's `HEAD` of a file it does not store answers the SHA-256 the upstream states, also past a
redirect to another host. Not built: the
search by pattern and property, the copy, move and delete by pattern of R-GENERIC-015. R-GENERIC-014 asks for nothing beyond the local class's `PUT` and `GET`
and has no test of its own.

This page specifies the generic format: repositories that store files of any kind at paths the
client chooses, without package metadata, an index or a client protocol beyond plain HTTP `PUT`,
`GET` and `DELETE` on `/files/`. It specifies the local class in full (MVP, milestone M1, Q-ROAD-1)
and the remote and virtual classes as P1. It is the smallest format and the first entry of the
format catalog ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-003): what it adds
to the repository model is a descriptor, a flat layout, a request classification that never yields a
metadata document, and the rule that nothing is refused on format grounds. Everything else is the
general item handling of [storage.md](../storage.md) and is referenced, not repeated.

| Topic | Owner |
|---|---|
| Repository model: classes, keys, configuration document, include and exclude patterns, layouts, create, read, update, list, delete, repository state on n replicas | [repositories-and-proxy.md](../repositories-and-proxy.md) |
| Raw deploy, folder creation, streaming download, `Range` and conditional requests, download integrity, item information, folder listing, delete, copy and move, properties, trash can, quotas | [storage.md](../storage.md) |
| Request path, content headers on stored content, format plug-in contract, path canonicalisation | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-007, R-ARCH-008, R-ARCH-011, R-ARCH-014) |
| Repository actions and the permission rules of a raw deploy (`deploy`, `overwrite`, `delete`) | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006) |
| `/files/` and the items operations as management API | [api-and-ui.md](../api-and-ui.md) (R-API-025) |
| Client setup page and guides: operations and screens | [api-and-ui.md](../api-and-ui.md) (R-API-030, R-API-053, R-UI-016, R-UI-049); this page contributes curl's snippets and guide (R-GENERIC-016) |

Covers: [features/formats/generic.md](../../features/formats/generic.md) (`PKG-GENERIC-*`), and the
generic-specific parts of [features/repositories.md](../../features/repositories.md) and
[features/artifacts.md](../../features/artifacts.md).

Conventions on this page:

- `https://quader.example.com` is the public base URL *(example)*; `web` is an example project key,
  `generic-local` an example local repository key of that project, `generic-remote` and `generic-all`
  example remote and virtual keys; `$QUADER_TOKEN` is a Quader token (INV-8). A repository named outside its
  project is written `<projectKey>/<repoKey>` (`web/generic-local`).
- The *file URL* of a path is `<public base URL>/files/<projectKey>/<repoKey>/<path>`. Paths in tables are
  relative to the repository root.
- Priorities: the local class is MVP, the remote and virtual classes are P1, three
  workflows on generic content are P2. The `Descriptor` of the format lists only the classes that
  are implemented (R-ARCH-008: `Classes` is the single source of truth).

## The local class

### R-GENERIC-001 · The generic format and its descriptor
Priority: **MVP** · Covers: PKG-GENERIC-001

- The format name is `generic`. It is registered in the format catalog (R-REPO-003) with this
  descriptor; `GET /api/v1/formats` returns it:

| Field | Value | Meaning |
|---|---|---|
| `name` | `generic` | Format ID (the shape of a project key, `^[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$` with 2 to 32 characters) |
| `classes` | `["local","remote"]`; `["local","remote","virtual"]` once R-GENERIC-010 ships | Classes the implementation accepts |
| `layout` | `generic` | The flat layout (R-GENERIC-003) |
| `protocolBasePath` | `/files/{project}/{key}/` | The format has no protocol of its own; the raw file URL is the protocol |
| `upstreamPresets` | `github`, the default; `flutter-sdk` | GitHub's release downloads, the owner's choice (R-GENERIC-026, Q-GENERIC-41, R-REPO-062), and the Flutter SDK's downloads (Q-GENERIC-11750) |
| `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds` | `3600`, `1800` | The format has no metadata documents; its metadata period is how long a remote keeps a redirect within its upstream's origin as the name of a file (R-GENERIC-021, Q-GENERIC-42) |
| `patternSubject` | `path` | Include and exclude patterns are path patterns (R-GENERIC-007) |
| `packageNames` | `false` | A remote delivers by path sections and has no catalogue ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-545); the screens read it ([api-and-ui.md](../api-and-ui.md) Q-UI-2015) |
| `priorityMembers`, `pinsAndClaims`, `caps` | `false` | No package names, so nothing for these mechanisms to act on |
| `clients` | `[{"id":"curl","displayName":"curl"}]` | The client of the setup snippets and the guide (R-GENERIC-016, Q-GENERIC-8) |

- A generic repository accepts any file at any path. It does not parse the file, compute package
  metadata, maintain an index or answer a format-specific client protocol. A client of a specific
  format (npm, NuGet, …) needs a repository of that format.
- A file in a generic repository is an *item* with digests and a media type, never a *package*:
  it creates no package or version row and does not appear in the package view
  ([storage.md](../storage.md) R-STOR-003, R-STOR-016 `package` is `null`).
- The format has no format-specific settings: the configuration document has no `generic` member,
  and one that is sent answers 400 `malformed_request` like any unknown member (R-REPO-008).
- Typical uses: installers, archives, documents, media, build outputs, and content of formats Quader
  does not support natively.

Acceptance criteria:

- `curl -s https://quader.example.com/api/v1/formats` lists `generic` with the field values above.
- `POST /api/v1/projects/web/repositories` with `{"key":"generic-local","class":"local","format":"generic"}`
  returns 201; a body with a `generic` member returns 400 `malformed_request`.
- After a deploy into `generic-local`, `GET /api/v1/projects/web/repositories/generic-local/items?path=…`
  shows `"package": null`.

### R-GENERIC-002 · Free-form paths
Priority: **MVP** · Covers: PKG-GENERIC-001

A generic repository imposes no path structure: the client chooses the full path, and folders arise
implicitly from the paths of deployed files or explicitly (R-STOR-007).

- A canonical path is what `repository.CleanPath` returns for the request path (R-ARCH-005): the
  percent-escapes are decoded exactly once, the segments are separated by `/`, and the result has
  no leading slash. A request path with an empty segment, a `.` or `..` segment, a NUL, a backslash
  any control character (U+0000 to U+001F, U+007F) or a bidirectional control (R-ARCH-005) after decoding answers 400 `invalid_path`
  before authorization runs. A trailing `/` is not part of the path: it marks a folder (R-STOR-007,
  R-STOR-017) and `CleanPath` reports it separately.
- A canonical path is at most 2,048 bytes and a segment at most 255 bytes, both counted in UTF-8, for every format
  ([Q-GENERIC-53](#q-generic-53--a-path-has-at-most-2048-bytes-and-every-key-holds-it)). A longer path answers 400
  `invalid_path` with its length ("the path is longer than 2048 bytes: it has 2311"); every path within the bound can be stored,
  whatever it is made of. The ending of a checksum file (`.sha256`, `.sha512`, `.sha1`, `.md5`) is not counted, so every file that can be
  stored has its checksum files; nothing can be stored at such a longer path itself
  ([Q-GENERIC-21220](#q-generic-21220--the-ending-of-a-checksum-file-is-not-counted-into-the-bounds-of-a-path)). The bytes must be valid UTF-8. Paths are compared byte for byte: case matters, and Unicode is not normalised, so
  `Report.pdf` and `report.pdf` are two items.
- A path names a file or a folder, never both: a deploy to a path below an existing file, or to a
  path that an existing folder occupies, answers 409 with the code `path_conflict` (the rule is
  enforced by the items store, [storage.md](../storage.md) R-STOR-007).
- Nothing in the path is interpreted: `.md5`, `.sha1` or `maven-metadata.xml` are ordinary names. A file named like a signature of
  the file beside it (`<file>.asc`, `.sig`, `.sigstore.json`, `.jws.sig`, `.cose.sig`) stays an ordinary file too, and is in addition
  read as that file's signature ([signatures.md](../signatures.md) R-SIG-032, built). Where the repository's signature
  gate is on (stage 3, R-SIG-061 to R-SIG-068, built), every other file is served only on a verified signature beside it,
  and such a signature file passes while the verifier read it as a signature of a file the repository holds.
  Digest sidecar files are the repository's checksum policy ([storage.md](../storage.md)
  R-STOR-010, P1), not a property of the format.

Acceptance criteria:

- `curl -T a.bin https://quader.example.com/files/web/generic-local/a/b/c/d.bin` creates the folders
  `a`, `a/b` and `a/b/c` implicitly (R-STOR-017 lists them).
- `curl --path-as-is https://quader.example.com/files/web/generic-local/a/%2e%2e/x` answers 400 with the
  code `invalid_path`; so do `…/a//b`, `…/a%00b` and `…/a%5Cb`.
- `Report.pdf` and `report.pdf` deployed to one repository are two items.

### R-GENERIC-003 · The flat layout and request classification
Priority: **MVP** · Covers: PKG-GENERIC-001, PKG-GENERIC-005

- The layout of the format is named `generic` and is flat: it defines no module information. The
  `layout` member of a repository reads `"generic"` and cannot be set otherwise (R-REPO-006); a
  create that names another layout answers 422 `not_one_of`. Modules read by a layout are the setting of R-GENERIC-012.
- For every `/files/` request on a generic repository the format produces the request descriptor of
  R-REPO-003 from the method and the canonical path:

| Method and path | Request kind | Package name, version |
|---|---|---|
| `GET`, `HEAD` on a path without a trailing `/` | `artifact` | none |
| `GET`, `HEAD` on a path with a trailing `/`, or on the repository root | `other` (the directory index of R-STOR-017, rendered by Quader) | none |
| `PUT`, `DELETE` and every other method that changes state | `write` | none |

- A generic repository has no metadata documents, so no path is `metadata`: the rule that an
  unclassifiable path counts as `metadata` (R-REPO-003) never applies, and no cached document
  expires. Every stored file is content that is served exactly as stored; a remote compares it with its upstream's when it is read after
  the metadata period (R-GENERIC-021).
- The descriptor carries neither a package name nor a routing name, so the patterns, claims and
  pin rules that act on names never act on a generic repository, and the request counts as
  package-less for include and exclude patterns, which a generic repository evaluates on the path
  instead (R-GENERIC-007).

Acceptance criteria:

- A unit test of the format classifies `GET a/b.bin` as `artifact`, `GET a/` and `GET` of the root
  as `other`, and `PUT a/b.bin` and `DELETE a/b.bin` as `write`, each without a package name.
- `GET /api/v1/projects/web/repositories/generic-local` returns `"layout":"generic"`; a create with
  `"layout":"maven-2"` returns 422 `not_one_of`.

### R-GENERIC-004 · Deploy any file
Priority: **MVP** · Covers: PKG-GENERIC-001, PKG-GENERIC-004

The client protocol for writing is `PUT /files/<projectKey>/<repoKey>/<path>` with the raw content as body
([storage.md](../storage.md) R-STOR-007; request path R-ARCH-014):

```bash
curl -fsS -H "Authorization: Bearer $QUADER_TOKEN" -T installer-2.4.1.msi \
  "https://quader.example.com/files/web/generic-local/tools/installer/2.4.1/installer-2.4.1.msi"   # example
```

- The generic format refuses nothing on format grounds. No content check exists, so the response
  `409` "a format rule refuses the path" and the `not_a_package` refusal of R-REPO-001 never come
  from this format. What can refuse a deploy is limited to the include and exclude patterns of the
  repository (403 `not_admitted`, R-GENERIC-007), the path rules (R-GENERIC-002), permissions, the
  digest and length checks, size limits, the storage quotas of the repository and its project (507 `quota_exceeded`,
  [storage.md](../storage.md) R-STOR-029), and a repository that is disabled (404
  `repository_disabled`) or being deleted (404 `repository_not_found`).
- Permissions are those of R-AUTHZ-006: `deploy` on the path creates a file that does not exist;
  an identical re-upload needs `deploy` only and answers `200`; replacing a file with different
  bytes needs `deploy` and `overwrite` and answers 403 without `overwrite`. The format does not
  declare versions immutable: whether a path may be rewritten is the permission model's decision
  alone.
- A `PUT` to a remote generic repository answers 405 with a reason naming the class; to a virtual
  one it follows the deployment target or answers 405 `no_deploy_target` (R-ARCH-014,
  R-GENERIC-028, P1).
- Out of this page's MVP (specified elsewhere, P1): deploy by checksum ([storage.md](../storage.md)
  R-STOR-008), properties as matrix parameters or headers (R-STOR-009), multi-request upload
  sessions (R-STOR-011), and the extraction of an uploaded archive (the catalog entry ART-005 is
  not specified yet).

Acceptance criteria:

- `curl -fsS -u ci:$QUADER_TOKEN -T widget.bin https://quader.example.com/files/web/generic-local/tools/widget.bin`
  answers `201` with the item description of R-STOR-007; repeating it answers `200`.
- With `read` and `deploy` but not `overwrite` on `generic-local`, a second `PUT` of different bytes
  to the same path answers 403 and the first content is still served.
- A file named `package.json`, `x.tgz`, an empty file and a file of 200 MB are each accepted.

### R-GENERIC-005 · Download any file
Priority: **MVP** · Covers: PKG-GENERIC-001, PKG-GENERIC-005

The client protocol for reading is `GET` and `HEAD` on `/files/<projectKey>/<repoKey>/<path>`, with the semantics
of [storage.md](../storage.md) R-STOR-012 (streaming, `Content-Length`, `ETag` as the content
address, `Repr-Digest`, a single byte range, `If-Range`, conditional requests) and R-STOR-013
(integrity verification), on the request path of R-ARCH-011.

- The response carries the content headers of R-ARCH-007 whatever the media type of the file: a
  generic repository is where `evil.svg` and `evil.html` are stored, and the core sets
  `Content-Disposition: attachment` and the sandbox policy before the handler runs.
- The media type is the one recorded at deploy time from `Content-Type`; a deploy without one, with `application/octet-stream` or
  with the type of a form's body records the type the file's name has in the table of content types
  ([R-OPS-034](../operations-and-observability.md#r-ops-034--content-types-for-raw-downloads)), and a read of a file whose stored type is
  empty or `application/octet-stream` asks the same table; any other file is served as `application/octet-stream`. The generic format
  never derives a type from the content, and the table holds no type a browser renders or runs.
- `GET` on a folder returns the directory index (R-STOR-017, P1) and, before it exists, 404; a
  folder is never served as an archive in the MVP.
- Download of a single entry from inside an archive, and of a folder as an archive, are not part of
  the MVP (the catalog entries ART-014 and ART-015 are not specified yet). The format opens no archive it
  stores, so the symbolic links an archive holds are never met (the option of
  [ansible.md](ansible.md#q-ans-91--a-symbolic-link-that-stays-inside-a-collection-is-admitted-and-never-followed)
  Q-ANS-91 is not needed); the entry download, when it is specified, decides its own rule.
- The client's parallel multi-part download relies on `Range` on every generic download path, which
  R-STOR-012 guarantees on every replica; it holds for files served from a remote repository's cache
  as well. A `Range` of a file whose fill is in flight is read while the file arrives, or waits where the file is staged
  (R-GENERIC-022).
- A repository that requires authentication challenges an anonymous request (R-REPO-004); a path
  outside the include and exclude patterns answers `404` as if it did not exist (R-GENERIC-007).

Acceptance criteria:

- `curl -r 0-99 -o part https://quader.example.com/files/web/generic-local/tools/widget.bin` answers
  `206` with 100 bytes equal to `head -c 100 widget.bin`.
- An uploaded `evil.svg` with an embedded script, opened from `/files/` in a browser, does not run
  the script; the response carries `Content-Disposition: attachment`, `nosniff`, the sandbox policy
  and `Cross-Origin-Resource-Policy: same-site` (R-ARCH-007).
- `curl -I …/files/web/generic-local/tools/widget.bin` answers `200` with `ETag: "<sha256 hex>"` and
  `Accept-Ranges: bytes`.

### R-GENERIC-006 · Items of a generic repository: information, listing and deletion
Priority: **MVP** · Covers: PKG-GENERIC-001

The items operations of R-API-025 act on a generic repository without a format hook:

- Item information (R-STOR-016) returns `package: null`, and `upstreamUrl: null` for the local class.
- Delete (R-STOR-018) removes a file, or a folder with its subtree, and needs `delete` on every
  item of the subtree. The format's `OnItemsRemoved` hook has nothing to update: a generic
  repository has no index.
- The listing of a folder (R-STOR-017, P1) is the only way to browse a generic repository without
  knowing the paths; entries the caller cannot read are omitted.

Acceptance criteria:

- `curl -X DELETE …/files/web/generic-local/tools/widget.bin` answers `204` and the next `GET` answers
  `404`.
- Deleting a folder that contains one file the caller may not delete answers 403 and removes
  nothing (R-STOR-018).

### R-GENERIC-007 · Include and exclude patterns on paths
Priority: **MVP** · Covers: PKG-GENERIC-004

A generic repository evaluates `includePatterns` and `excludePatterns` (R-REPO-005) as path
patterns against the canonical path: `?` one character except `/`, `*` within one segment, `**` any
number of segments, `\` escapes, by the matcher of R-AUTHZ-005.

- A path is admitted when it matches at least one include pattern (an empty list admits everything)
  and no exclude pattern. A folder path is admitted when any path below it could be; the folder
  marker `a/` is evaluated as the path `a`.
- A deploy to a path that is not admitted answers 403 `not_admitted` and stores nothing, for every
  caller, administrators included. A `GET`, `HEAD` or `DELETE` of such a path through `/files/`
  answers 404: stored items outside the patterns (from before a change of the patterns) stay in
  storage and remain visible to the management items API, so an administrator can remove them
  (R-REPO-005).
- Changing patterns never deletes items (R-REPO-005). Limits: at most 100 patterns per list, each at
  most 1024 characters; violations answer 422 `invalid_pattern`.

Acceptance criteria:

- `generic-local` with `includePatterns: ["releases/**"]`: `PUT …/files/web/generic-local/tmp/x.bin`
  answers 403 `not_admitted`; `PUT …/files/web/generic-local/releases/1.0/x.bin` answers 201.
- With `excludePatterns: ["**/*.pdb"]`, a deploy of `releases/1.0/x.pdb` answers 403 `not_admitted`.
- After the patterns change so that `releases/1.0/x.bin` is no longer admitted, `GET` of it answers
  404 and the management items API still returns it.

### R-GENERIC-008 · Repository settings of a generic local repository
Priority: **MVP** · Covers: PKG-GENERIC-001

Of the configuration document of R-REPO-004 a generic local repository uses:

| Member | Applies | Note |
|---|---|---|
| `key`, `class`, `format`, `description`, `adminNotes`, `disabled`, `visibility` (the artifacts level; the format has no wiki content, [authorization.md](../authorization.md) R-AUTHZ-034), `hideExistence`, `includePatterns`, `excludePatterns` | yes | as on any repository |
| `unlisted` | yes | R-GENERIC-018; absent is `false` |
| `layout` | read-only | `generic` (R-GENERIC-003) |
| `generic.moduleLayout` | yes, a detail | `none` *(default)* or `maven`: the layout the version cleanup and the latest-version lookup read modules by (R-GENERIC-012); a remote or virtual repository answers 422 with the reason `not_for_kind` |
| `generic.followChanges` | no | 422 with the reason `not_for_kind`: a detail of a remote (R-GENERIC-009) |
| `priorityMember` | no | answers 422 with the reason `not_for_kind` when `true` (no priority members for a format without package names) |
| `local.packageOwnership`, `local.ownershipDomain`, `local.autoClaim` | no | 422 with the reason `not_for_kind`: ownership and claims act on package names, and a generic item has none (R-AUTHZ-018) |
| `storage` | yes | owned by [storage.md](../storage.md) |
| `remote`, `virtual` | no | 422 with the reason `not_for_kind` on a local repository |

A repository created without these members reads back without them; no default is stored for a
member that does not apply.

Acceptance criteria:

- A create of a generic local repository with `"local":{"packageOwnership":"enforce"}` returns 422
  `validation_failed` with the reason `not_for_kind` at `/local/packageOwnership`.
- `GET /api/v1/projects/web/repositories/generic-local` of a repository created with only key, class and format
  returns no `local`, `remote` or `virtual` member.

### R-GENERIC-016 · Setup snippets and guide for curl
Priority: **MVP** · Covers: FMT-006

The client setup page and the guides (api-and-ui.md R-API-030, R-API-053, R-UI-016, R-UI-049) serve the generic
format with curl, and with wget and PowerShell since R-GENERIC-017 (Q-GENERIC-10). The format contributes its templates (`SetupTemplates()`,
[setup.go](../../../internal/formats/generic/setup.go)) and its guide (`Guide()`,
[guide/](../../../internal/formats/generic/guide/)); the API renders them like npm's.

| Snippet `id` | Tab | Content (`<registry URL>` is `<public base URL>/files/<projectKey>/<repoKey>/`) |
|---|---|---|
| `curl.configure.function` | Configure | The shell function `quader_curl` below |
| `curl.install` | Install | `quader_curl --fail --location --output <name> "<registry URL><path>"` |
| `curl.install.checksum` | Install | `printf '%s  %s\n' <sha256> <name> \| sha256sum -c -` (R-GENERIC-017) |
| `curl.publish` | Publish | `quader_curl --fail --upload-file <file> "<registry URL><path>"`, only for a caller with `deploy` |

```shell
quader_curl() {
  curl --silent --show-error --config - "$@" <<EOF
header = "Authorization: Bearer ${QUADER_TOKEN}"
EOF
}
```

- The snippets are POSIX shell. The function hands curl the credential as configuration on standard input, so the
  token is never an argument of curl and appears neither in the process list nor in a shell trace, and no file holds
  it (Q-GENERIC-9). The header is the one line that names `${QUADER_TOKEN}`: `credentials=env` names the configured
  variable there, `credentials=placeholder` the browser's token, and `credentials=none` drops the line, which leaves a
  function that sends no credential.
- Deleting has no snippet, because the tabs are Configure, Install and Publish (Q-API-160); the guide names the
  command.
- The guide is written for the local class and curl, as built: what a generic local repository is (free paths and
  their limits, the patterns, `overwrite`, served as stored); configure (the function, addresses); authenticate
  (tokens, the variable, CI, checking the sign-in); install (downloading, the `ETag` and `Repr-Digest` digests,
  `If-Modified-Since` and `If-None-Match`, resuming with `Range`, listing a folder); publish (`PUT`, the media type, an
  upload with `Repr-Digest`, `If-None-Match: *`, the size limit); maintain (replacing, deleting a file or a folder,
  the job of a large folder); the endpoint with exposure rules; and a troubleshooting table of the codes `/files/`
  answers. A section that needs a credential says nothing to an anonymous reader.

Acceptance criteria:

- `GET /api/v1/projects/web/repositories/generic-local/client-setup?client=curl&credentials=env` holds the three snippets, the
  configure snippet with `header = "Authorization: Bearer ${QUADER_TOKEN}"`; with `credentials=none` it holds no
  `Authorization` line; without `deploy` it holds no publish snippet (`TestR_GENERIC_016_TheClientSetupOfCurl`).
- The `configure`, `install` and `publish` snippets of `GET /api/v1/projects/web/repositories/generic-local/guide?client=curl`
  equal those of the client setup with `credentials=env` byte for byte
  (`TestR_GENERIC_016_TheGuideShowsTheSnippetsOfTheClientSetup`).
- The conformance kit runs check 8 over the generic format (`TestR_ARCH_010_R_GENERIC_032_Conformance`); every code of the
  troubleshooting table is a code of the problem catalog under the status Quader answers it with
  (`TestR_GENERIC_016_TheTroubleshootingCodesAreQuaders`), and the limits the guide names are the configured defaults
  (`TestR_GENERIC_016_TheGuideStatesTheLimits`).
- With the configure snippet defined in a POSIX shell and `QUADER_TOKEN` set, the install and publish snippets
  download and upload a file of `generic-local`, and the token is in no argument of curl.

### R-GENERIC-017 · A file's commands behind Download, and a content type that says what it is
Priority: **P1** · Covers: FMT-006, PKG-GENERIC-005

The owner decided on 2026-11-25 that a client's command stands behind the button of a thing with a panel, never in a box of its own,
in every format (R-UI-218, Q-UI-1240). A generic repository's file is downloaded with curl, wget or PowerShell, so its commands are
theirs, and the server writes each of them (R-API-030).

- **Three clients, one way to sign in** (Q-GENERIC-10). The format's clients are `curl`, `wget` and `powershell`
  (`Invoke-WebRequest`). Each has a configure snippet that keeps the token off every command line: curl's function `quader_curl`
  (Q-GENERIC-9), wget's function `quader_wget`, which writes the header `Authorization: Bearer ${QUADER_TOKEN}` with a here-document
  into a file of `mktemp` (mode `0600`), runs `wget --no-verbose --config="$config" "$@"` and removes the file when its subshell ends, by
  a trap on `EXIT` ([Q-GENERIC-13](#q-generic-13--wget-reads-its-configuration-from-a-file-of-its-own-that-the-function-removes)), and
  PowerShell's variable `$QuaderHeaders`, filled in the session from `$env:QUADER_TOKEN`. The line that holds the token's reference is the
  one `credentials=none` drops. Without a credential wget's function writes no file: it is `quader_wget() { wget --no-verbose --no-config
  "$@"; }`, which reads no configuration, the reader's `.wgetrc` included, as the signed-in function does not
  ([Q-GENERIC-14](#q-generic-14--an-anonymous-readers-wget-runs-without-a-configuration-file)).

  | Snippet `id` | Tab | Content |
  |---|---|---|
  | `wget.configure.function` | Configure | The function `quader_wget` |
  | `wget.install` | Install | `quader_wget --output-document <name> "<registry URL><path>"` |
  | `wget.install.checksum` | Install | `printf '%s  %s\n' <sha256> <name> \| sha256sum -c -` |
  | `wget.publish` | Publish | `quader_wget --method PUT --body-file <file> --output-document - "<registry URL><path>"` |
  | `powershell.configure.headers` | Configure | `$QuaderHeaders = @{}` and `$QuaderHeaders.Authorization = "Bearer $env:QUADER_TOKEN"` |
  | `powershell.install` | Install | `Invoke-WebRequest -Uri "<registry URL><path>" -OutFile <name> -Headers $QuaderHeaders`; for a name with `[` or `]`, a download to `quader.download` and its rename ([Q-GENERIC-19](#q-generic-19--powershell-saves-a-name-with-a-bracket-under-another-name-and-renames-it)) |
  | `powershell.install.checksum` | Install | `(Get-FileHash -Algorithm SHA256 -LiteralPath <name>).Hash -eq '<sha256>'` |
  | `powershell.publish` | Publish | `Invoke-WebRequest -Method Put -InFile <file> -Uri "<registry URL><path>" -Headers $QuaderHeaders` |

- **A file's commands with its path.** The client setup takes `path` and `sha256` (R-API-030, ADR-290). The path is held to the rules of
  `/files/` (R-GENERIC-002; `400 invalid_path`); a path that ends in `/` is a folder and `/` the root. The server puts the path into
  the address percent-encoded segment by segment with nothing but RFC 3986's unreserved characters, so a `$`, a backtick, a quote, a
  `!` or a space of a name stays inert inside the template's double quotes; the name a download is saved under is the path's last
  segment, quoted as one argument of the snippet's language (a POSIX shell's single quotes where needed, PowerShell's single quotes
  always, since a bare word there can be a number or a splatted variable), with `./` before a name that starts with `-`, which a client
  would read as an option or, alone, as standard output; the SHA-256 is hexadecimal. For a folder only the publish snippets are
  answered, uploading the reader's `<file>` into the folder. `path` is refused for a format whose items are named by packages and
  beside `package`.
- **Behind Download** (Q-UI-1330 to Q-UI-1332). The file's page keeps **Download** in the browser as its main act and joins a chevron
  to it, **Download with a client**, that opens the panel of R-UI-218: the file's **Download address** with its copy button, then a
  tab per client with **Set up client** at the row's end, the chosen client's download, and under it **Check the download**, the line
  that checks the copy against the file's SHA-256. A file's row in the files list has the verb's button **Download** in its
  actions, with the same panel, where a package's row has its verb (Q-UI-1335). The download address field and the "Download with
  curl" block of the page's Details are gone for a generic file: both are in the panel. A file the malware scan or the signature gate
  refuses has no **Download** and no panel on its page, whose commands would answer `403`, and keeps its address as a fact (Q-UI-882).
- **Upload** (Q-UI-1334). A folder's **Upload files** keeps its dialog as the main act; its chevron, **Upload with a client**, opens
  the panel of the folder's upload command in each client.
- **The content type** (Q-GENERIC-11, Q-GENERIC-12). A file deployed through `/files/` or the UI's content route without a
  `Content-Type`, with `application/octet-stream`, or with the type of a form's body (`application/x-www-form-urlencoded`, which wget
  and PowerShell send for a body they were not given a type for), records the type its name has in the table of
  [R-OPS-034](../operations-and-observability.md#r-ops-034--content-types-for-raw-downloads), longest suffix first and compared without
  case: `.md` as `text/markdown`, `.txt` as `text/plain`, `.json` as `application/json`, `.yaml` as `application/yaml`, `.tgz` as
  `application/gzip`, `.zip` as `application/zip`, and the operator's `content_types.overrides`. Any other name records none and is
  served as `application/octet-stream`. Another deployed type wins. Quader's own part of the table holds no type a browser renders as a
  document or runs (HTML, SVG, XML, JavaScript, CSS, PDF, images); it lives in one place, `builtinTypes` of
  [content_types.go](../../../internal/items/content_types.go). Whatever the type, a file is served
  as an attachment with `nosniff` and the sandboxing policy (R-ARCH-007), so the guess adds no way to get a script to run on
  Quader's origin ([file-transfer.md](../../security/file-transfer.md#content-isolation-r-arch-007)).
- The file's page names the type in a word a person knows where the product has one, with the media type beside it ("Markdown
  `text/markdown`", Q-UI-1333).

Acceptance criteria:

- For a file named with spaces, quotes, `$(…)`, a backtick, a separator, a leading dash, `-` alone, a glob, non-ASCII characters or a
  literal `%`, the download and the check of curl and wget, run by a POSIX shell, receive the address and the name each as one
  argument, and PowerShell's carry the name as one single-quoted literal; the address decodes to the path
  (`TestR_GENERIC_017_AHostileNameIsOneArgumentOfEveryClient`).
- PowerShell downloads a file whose name holds `[` or `]` to `quader.download` and, only when that succeeded, renames it with
  `Rename-Item -LiteralPath … -NewName '<name>'`; curl's and wget's commands and a name without a bracket are unchanged
  (`TestR_GENERIC_017_PowerShellRenamesADownloadWhoseNameHoldsABracket`).
- A folder's path answers the upload of every client into the folder and no download; a path the `/files/` rules refuse, a path of
  another format, and a SHA-256 of a folder answer 400 (`TestR_GENERIC_017_AFoldersUploadCommands`,
  `TestR_GENERIC_017_AFilesPathIsHeldToThePathRules`).
- The configure snippets of wget and PowerShell hold the token's reference in their client's syntax; `credentials=none` drops
  PowerShell's line and answers wget's function without a configuration file
  (`TestR_GENERIC_017_WgetAndPowerShellKeepTheTokenOffTheCommandLine`); run by a POSIX shell, that function passes `--no-config` and
  leaves nothing in `$TMPDIR` (`TestR_GENERIC_017_AnAnonymousReadersWgetRunsWithoutAConfigurationFile`).
- `README.md` deployed without a type is served as `text/markdown`, `values.YAML` with the form's type as `application/yaml`, a
  deployed `text/plain` wins over the name, and `index.html` without a type is served as `application/octet-stream`, every one as an
  attachment with the sandboxing policy (`TestE1_4_RawTransfer`, R-GENERIC-017; the list: `TestR_GENERIC_017_TheGuessIsAClosedListOfText`).

### R-GENERIC-018 · An unlisted repository: a file opens by its address and nothing lists it
Priority: **P1** · Covers: quader-only

*Built on 2026-12-01 (package U1, [ADR-323](../../decisions.md#adr-323--an-unlisted-generic-repository-lists-nothing-to-whoever-reads-it-only-by-its-level)):*
`unlistedReads` beside `leveledBy` of [decide.go](../../../internal/authz/decide.go), the listing question of `Stat` in
[download.go](../../../internal/files/download.go), the public set of the
[catalogue builder](../../../internal/bastionmain/catalogue/builder.go), the box **Unlisted** of the section Visibility.

The owner (2026-12-01): "Ich möchte über einen Generic-Endpunkt auch Dateien veröffentlichen (Bastion) die nur mit dem richtigen Link
gefunden werden können." This is the path variant
([Q-GENERIC-15](#q-generic-15--the-path-variant-is-a-setting-of-the-repository-decided-in-the-decision-point)); a link with an unguessable
value per file is [storage.md](../storage.md#r-stor-112--a-link-opens-one-stored-file-to-whoever-holds-it) R-STOR-112.

The member `unlisted: true` of a repository whose format declares `Unlistable`
([Q-GENERIC-16](#q-generic-16--may-be-unlisted-is-a-fact-of-the-format-contract)) narrows what its level reads. Whoever reads it only
by the level `public` (anyone) or `internal` (any internal subject) reads:

| Request | Answer |
|---|---|
| `GET` and `HEAD` of a file by its exact path, a range of it | as today: `200`, `206`, `304` with the file's headers |
| the repository itself: its consumer view, its row in a list of repositories | as today; the view carries `unlisted: true` |
| `GET /files/<p>/<r>/` and any folder with its slash, as JSON or HTML | `404`, the bytes of a missing path, decided before any lookup |
| a folder addressed without its slash, a path that holds no file | `404`, the bytes of a missing path, after the one lookup a file's read makes |
| `children`, `items`, `stats` of any path, the root included | `404`, decided before any lookup |
| a search, a metadata read of a path or a package, the malware verdict of a blob it holds | refused as for a repository it may not read |
| a remote's download queue, its bulks and its syncs, the search and the levels of its upstream (built on 2026-12-23, [remote-curation.md](../remote-curation.md) R-CUR-005) | `404` for the lists; a row by its ID `404`; the queue's counts beside the upstream's capabilities count no file |

- **One rule** in the decision point: on an unlisted repository a level reads an artifact and the repository itself, never a listing
  (`authz.Coordinate.Listing`), a metadata read of a path or a package, or a search. The refusal is `deny.unlisted`, a `404` whatever
  `hideExistence` says, never a challenge. Grants, project roles and capabilities read everything as on any repository. The shape of a
  level reader is partial, so a Bastion asks for every read (R-BAS-012), and the catalogue leaves the repository out
  ([Q-GENERIC-18](#q-generic-18--the-repository-stays-visible-at-the-main-installation-and-a-bastions-catalogue-leaves-it-out)).
- **The same cost.** A folder without its slash and a missing path both take the file's decision, one lookup and one question to the
  decision point in memory (`mayList`), so a missing path and a refused one cost the same statements. A level reader's such `404`
  counts toward `refusedPerHour` ([Q-GENERIC-17](#q-generic-17--a-level-readers-path-that-is-no-file-is-a-refused-request)).
- **Where it applies.** The levels `internal` and `public`; on a `private` repository it changes nothing until the level opens again,
  and the setting stays. `true` on a format that does not declare `Unlistable` answers 422 with the reason `not_for_kind` at `/unlisted`.
- **What it does not hide.** The path is the secret: a guessable path is found, and a file is withdrawn only by deleting or moving it,
  which a Bastion may still serve for up to ten minutes
  ([H-385](../bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period);
  the path as the secret is [H-2483](../../security/visibility.md#h-2483--the-path-of-an-unlisted-file-is-its-only-secret)).

Acceptance criteria:

- The decision point admits a level reader's file and refuses its listing, item description, metadata of a path and search with
  `deny.unlisted` and `404`, also where `hideExistence` is `false`; a grant lists (`TestR_GENERIC_018_ALevelReadsFilesOfAnUnlistedRepositoryAndNoListing`);
  the shape is partial (`TestR_GENERIC_018_AnUnlistedRepositoryIsPartialForALevelReader`, and the repository `generic-hidden` of
  `TestR_BAS_012_ShapeAgreesWithTheDecisionPoint`).
- Through `/files/`, every path of a walk but the file answers what it answers in a repository that holds nothing, byte for byte, GET and
  HEAD, JSON and HTML, and counts as a refused request; a member is redirected to a folder's listing
  (`TestR_GENERIC_018_AnUnlistedRepositoryAnswersALevelReaderOnlyAFile`; through the stack on two replicas,
  `TestR_AUTHZ_016_HiddenExistence`).
- The catalogue's public set leaves the repository out (`TestR_GENERIC_018_TheCatalogueLeavesAnUnlistedRepositoryOut`); only a format
  that declares `Unlistable` takes the member (`TestR_GENERIC_018_OnlyAnUnlistableFormatIsUnlisted`).
- The queue of an unlisted remote is no listing for its level, and whole for a member
  (`TestR_GENERIC_018_AnUnlistedRemotesQueueIsNoListingForItsLevel`).

### R-GENERIC-019 · Checksum files beside a file
Priority: **P1** · Covers: quader-only

The generic format declares the catalogue fact `ChecksumSidecars` ([storage.md](../storage.md) R-STOR-010): curl, wget, PowerShell
and the build tools that deploy raw files fetch and upload `<file>.sha256`, `.sha512`, `.sha1` and `.md5` beside a file, and `/files/`
answers and checks them as R-STOR-010 specifies.

- `curl -fsS …/files/web/generic-local/tools/w.bin.sha256` answers the file's SHA-256 in lowercase hex, which `sha256sum -c` reads
  with the file's name after it; `.sha512`, `.sha1` and `.md5` alike, without any checksum file ever being uploaded.
- `curl -T w.bin.sha256 …/tools/w.bin.sha256` before or after `w.bin` states the digest the client expects; a digest that differs is
  refused with `409 checksum_mismatch`, and nothing is stored.
- Through `/files/` a name ending in one of the four suffixes is a checksum file wherever no item has that path; the browser's upload
  stores it as the file it is.

Acceptance criteria:

- Kit check 26 runs over the format and passes; a skip of it is refused (`TestR_STOR_010_KitChecksumSidecars`).
- Through the stack, the four reads, an upload before and after the file, the bound and the sweep
  (`TestR_STOR_010_ChecksumFiles` in `test/integration/files`).


## The remote class

The remote and the virtual class are specified for block B's F1 and built by the packages of
[generic-plan.md](../../projektplan/plans/generic-plan.md). Each requirement below names its package. Facts marked [V] were read in the
code at `fe41e9ebc` (2026-12-12).

### R-GENERIC-009 · A generic remote repository proxies the files of any HTTP source
Priority: **P1** · Covers: PKG-GENERIC-006

Status: **Built** (GN-1): [remote.go](../../../internal/formats/generic/remote.go), [routes.go](../../../internal/formats/generic/routes.go),
the refusals of the table's last row in `syncs`, `delivery` and `mirrorInclude` of
[validate_mirror.go](../../../internal/repository/validate_mirror.go) (GN-1, GN-P4b); integration
`TestR_GENERIC_009_AFileIsFetchedOnceAndServedFromTheStore` (area `genericremote`), unit
`TestR_GENERIC_009_AMirrorAndASyncOfARemoteWithoutPackageNamesAreNotApplicable` and
`TestR_GENERIC_009_AnExaminationAndAMirrorScopeOfARemoteWithoutPackageNamesAreNotApplicable`. A setting of that row is refused where it
differs from the format's default, so a document read back is written back unchanged: `examineOnRequest` defaults to `false` for a
format without package names (`deliveryDefaults`), `true` for every other.

A generic remote repository fetches a file from an HTTP(S) folder the first time a client asks for it, stores it as an item of the
remote and serves it from then on. Its client is any HTTP client: curl, wget, PowerShell, a build tool.

```mermaid
sequenceDiagram
    participant C as curl
    participant Q as Quader (web/generic-remote)
    participant U as https://dl.example.com/releases/
    C->>Q: GET /files/web/generic-remote/v1.2/tool.tar.gz
    Note over Q: no item: R-REPO-025 (rules, negative cache, populate check, one fetch per file)
    Q->>U: GET /releases/v1.2/tool.tar.gz
    U-->>Q: 200 (a redirect is followed, R-REPO-039)
    Q-->>C: 200, the bytes as they arrive; stored as the item v1.2/tool.tar.gz
    C->>Q: GET /files/web/generic-remote/v1.2/tool.tar.gz
    Q-->>C: 200 from the item, no upstream request
```

- **The address upstream** ([Q-GENERIC-21](#q-generic-21--the-upstream-url-is-a-folder-and-no-query-goes-upstream)). `remote.url` names
  a folder. The file's canonical path (R-GENERIC-003) is appended to the URL's path segment by segment, each segment escaped again
  (`upstreamurl.Path` of [upstreamurl.go](../../../internal/upstreamurl/upstreamurl.go) [V]): `https://dl.example.com/releases` and
  `https://dl.example.com/releases/` both ask `https://dl.example.com/releases/v1.2/tool.tar.gz`. A client's query is never sent upstream,
  and `remote.url` holds none (Q-REPO-195).
- **The settings** are R-REPO-024's and one of the format's own:

  | Member of `remote` (R-REPO-024) | For a generic remote |
  |---|---|
  | `url`, `extraHosts`, `authMode`, `username`, `password`, the timeouts, `sourceNetwork`, `cacheFillAction`, `availability`, `limits`, `integrity`, `delivery.mode`, `downloadOnProbe`, `cache.unusedRetentionHours` | as R-REPO-024 says |
  | `cache.notFoundTtlSeconds` | `1800` (`DefaultNotFoundTTLSeconds`, [generic.go](../../../internal/formats/generic/generic.go) [V]) |
  | `cache.metadataTtlSeconds` | `3600`: how long a stored file is served, and a redirect within the upstream's origin kept as the name of a file, before the upstream is asked again (R-GENERIC-021); `0` asks at every read. The format declares it as its metadata period |
  | `cache.metadataRefreshTimeoutSeconds`, `cache.maxStaleSeconds` | as R-REPO-027 says, for that question |
  | `generic.followChanges` | `true`, a detail behind **Advanced settings**: a stored file follows the upstream's (R-GENERIC-021). `false` keeps every file as first fetched until someone deletes it |
  | `mode: mirror`, `mirror` | 422 with the reason `not_for_kind` at `/remote/mode`: the format declares no `mirror`, since no listing of an arbitrary HTTP server exists to mirror ([Q-GENERIC-22](#q-generic-22--no-listing-of-the-upstream-and-no-mirror)) |
  | `delivery.examineOnRequest`, `delivery.examinedRetentionDays`, `syncs`, `mirror.include` | 422 with the reason `not_for_kind` at the member's pointer for a value other than the default (`examineOnRequest` `false`, `mirror.include` `[]`, the others R-REPO-024's): they act on package names, which the format has none of ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-545) |

- **A write**: `PUT` answers `405`, as on every remote (R-GENERIC-004). A `DELETE` by a holder of `delete` removes the cached file for
  good, and the next request fetches it again (storage.md R-STOR-018).
- **A folder** of the remote lists what it has stored (R-STOR-017): its cache, never the upstream's folder. A search finds only stored
  files ([Q-GENERIC-22](#q-generic-22--no-listing-of-the-upstream-and-no-mirror)).
- `PackageDocumentPath` stays `ok = false`: the format has no package document, so the source-absence detection of chained remotes
  (R-REPO-029) does not apply.
- **Who reads a stored file** is Quader's alone: what the upstream allows decides only what the remote may fetch with the account it is
  configured with. A file once stored is read by whoever the remote's members, visibility and grants let read it (the owner, 2026-12-10,
  [CLAUDE.md](../../../CLAUDE.md) "A remote's restrictions end where the data is stored").

Acceptance criteria:

- Integration (area `genericremote`, GN-1): with the counting stub serving `releases/v1.2/tool.tar.gz` (64 bytes), a first
  `GET …/files/web/generic-remote/v1.2/tool.tar.gz` answers the bytes after one upstream request, a second answers them after none; the stub
  saw the path `/releases/v1.2/tool.tar.gz` without the client's `?x=1`; a path with an escaped segment (`a%20b/c.bin`) reaches the stub
  as `/releases/a%20b/c.bin`; `PUT` answers `405`.
- Unit (`internal/repository`): `mode: mirror`, `syncs`, `delivery.examineOnRequest: true`, `delivery.examinedRetentionDays: 7` and
  `mirror.include: ["releases/**"]` on a generic remote answer 422 with the reason `not_for_kind` at their pointers; a create with the URL alone stores
  `examineOnRequest: false`, and that section written back is accepted.

### R-GENERIC-020 · A remote and a virtual generic repository are served at `/files/` by the format's route
Priority: **P1** · Covers: PKG-GENERIC-006, PKG-GENERIC-008

Status: **Built**: the platform's hand-over (GN-P1): `Dispatcher.ServeFiles` of
[files_read.go](../../../internal/api/dispatch/files_read.go), the hand-over in `serve` of
[handler.go](../../../internal/api/rawfiles/handler.go), no prefix for a format whose protocol is `/files/`, and the fixture format
`testformat.Files` ([files.go](../../../internal/formats/formattest/testformat/files.go)); the format's route `generic.get` of the class
remote (GN-1, [routes.go](../../../internal/formats/generic/routes.go)) and of the class virtual (GN-2, `serveVirtual` of
[virtual.go](../../../internal/formats/generic/virtual.go)); unit `TestR_GENERIC_020_OneRouteOfTheClassesRemoteAndVirtual`.

The generic format's protocol is `/files/` (R-GENERIC-001). A local generic repository stays the files service's
([Q-GENERIC-7](#q-generic-7--the-generic-format-implements-the-contract-without-routes)); a remote or virtual one needs the remote engine
and the virtual resolver, which serve a format's routes. So the format declares one route for those two classes, and the raw handler
hands it the request ([Q-GENERIC-20](#q-generic-20--a-remote-or-virtual-repository-is-served-at-files-by-the-formats-route), the
platform's rule [architecture.md](../architecture.md) Q-ARCH-1172).

```mermaid
flowchart LR
  R["GET or HEAD<br/>/files/p/k/path"] --> F{"file of a remote or virtual<br/>repository of a format<br/>whose protocol is /files/?"}
  F -- yes --> D["format dispatcher:<br/>route generic.get<br/>(resolve, decide, gates)"]
  D --> E["remote engine (R-REPO-025)<br/>or virtual tiers (R-REPO-019)"]
  F -- "no: a local repository,<br/>a folder, another format" --> S["files service<br/>(as today)"]
```

- **The route.** `generic.get`: `GET` of `{path...}`, kind `Download`, action `read`, classes `remote` and `virtual`; `HEAD` reaches it as
  for every route. Its handler serves a remote's file through `Remote().Artifact` and a virtual's through the resolver's artifact tiers,
  with the headers of a stored file of R-GENERIC-005 (attachment, `nosniff`, the sandbox, `ETag`, `Repr-Digest`, `Range`, conditional
  requests). Errors are problem details, the shape of `/files/` (`catalog.ShapeProblem`).
- **What is handed over.** A `GET` or `HEAD` of a file (not a folder, not the root) of a remote or virtual repository of the format, after
  the clean path and before the files service runs. A folder, a `PUT`, a `DELETE`, the UI's content routes and every request on a local
  repository stay the files service's. `/api/generic/` answers nothing: the dispatcher mounts no prefix for a format whose protocol is
  `/files/`.
- **Another format's remote** through `/files/` stays the raw view of its cache that answers from what is stored (storage.md R-STOR-012):
  only a format whose protocol is `/files/` fills through `/files/`.
- **Another format's request.** A format hands a request to the same route through `Host.Files().ServeFile`, decided and marked as this
  `GET` at `/files/` would be: npm's external dependencies are served by a generic remote this way ([npm.md](npm.md) R-NPM-034,
  [ADR-525](../../decisions.md#adr-525--a-format-hands-a-request-to-another-repositorys-routes-at-files-for-the-caller)).
- **A Bastion** sees the request as today: the raw handler marks it `files.get` of the family `/files/` before it hands it over, so the
  class is `artifact` and the Bastion's family table is unchanged ([bastion.md](../bastion.md) R-BAS-013); the dispatcher does not mark it
  again and tells the marking its allowed decision as it does for a format's route. A write to `/files/` stays refused by the observer.

Acceptance criteria:

- Unit (`internal/api/dispatch`, GN-P1, a fixture format whose protocol is `/files/`): a `GET` of a file of its remote reaches the
  format's route; a folder of the remote and every request on its local repository do not; `GET /api/<fixture>/…` answers `404`
  (`TestR_GENERIC_020_AFilesFormatsRemoteAndVirtualReadsReachItsRoute`). The raw handler offers a read after the clean path and the
  Bastion's marking, never one of the UI's content routes (`TestR_GENERIC_020_TheRawHandlerOffersARequestAfterItsMarking`).
- Kit (`formattest.Run` over generic): the route checks run over `generic.get` for the classes remote and virtual.

### R-GENERIC-021 · Remote: a stored file follows its upstream, and a missing one is remembered
Priority: **P1** · Covers: PKG-GENERIC-006

Status: **Built** (GN-1; the following of a stored file by GAP-14): [names.go](../../../internal/formats/generic/names.go), the engine's
question of a name
([Q-ARCH-1176](../architecture.md#q-arch-1176--a-format-may-keep-a-redirect-within-the-upstreams-origin-as-a-document)), and
[revisit.go](../../../internal/formats/generic/revisit.go); unit `TestR_GENERIC_021_*` of
[names_test.go](../../../internal/formats/generic/names_test.go) and [revisit_test.go](../../../internal/formats/generic/revisit_test.go),
integration `TestR_GENERIC_021_AStoredFileIsKeptWithinThePeriodAndAMissingOneIsRemembered`,
`TestR_GENERIC_021_AStoredFileTheUpstreamReplacedIsTakenAfterThePeriod` and `TestR_GENERIC_021_ARedirectWithinTheOriginIsANameThatMoves`.

- **Every file is an artifact**: `Classify` gives `Content` for a file, so its body is streamed, staged and collapsed as every
  artifact's, and it is asked for again only as the next point says. A holder of `delete` removes a cached file at any time (`DELETE`
  through `/files/`, the items API, or **Delete** on the file's page; storage.md R-STOR-018).
- **A stored file follows the upstream's** ([Q-GENERIC-3800](#q-generic-3800--a-stored-file-follows-the-upstreams-once-per-period-when-it-is-read)),
  unless `generic.followChanges` is off:

  ```mermaid
  flowchart LR
    R["a read of a stored file"] --> D{"stored, and last asked about, longer ago than cache.metadataTtlSeconds?"}
    D -- no --> S["the stored file, no upstream request"]
    D -- yes --> H["HEAD of the path: what the upstream has there now"]
    H -- "the same file, or no answer" --> S
    H -- "another file" --> X["the stored file goes with the files stated about it; proxy.upstream_replaced"]
    X --> G["GET of the path, as for a file that is not stored"]
  ```

  - Only a read asks, on the remote's own address and through a virtual repository. The question is the metadata path's: one for all
    replicas and callers, under the fetch slots, the circuit, the offline switches, the remote's pace and the caller's budget (R-REPO-027,
    R-LIM-006). A path the delivery rules refuse, a cache view and a caller who may not fill the remote ask nothing.
  - **No outcome of the question fails the read.** On an error, a `404` or a timeout (`cache.metadataRefreshTimeoutSeconds`) the stored
    file is served, and the replica leaves the path alone for `cache.notFoundTtlSeconds`.
  - The answer is compared with the stored file; the first row both have decides:

    | The upstream's answer states | The stored file is replaced when |
    |---|---|
    | a redirect to another path of its origin | always: the path names another file now |
    | a SHA-256 (`Repr-Digest`, `X-Checksum-Sha256`) | it is another than the stored bytes' |
    | a `Content-Length` | it differs; an equal length lets the next row decide |
    | a `Last-Modified` | it differs from the one of the answer whose body was stored, to the second |
    | an `ETag`, neither side a `Last-Modified` | it differs, compared weakly (RFC 9110) |
    | nothing of these | never: the remote cannot tell ([H-3231](#h-3231--a-generic-remote-can-serve-a-file-its-upstream-has-replaced)) |

  - A replaced file goes for good, as at every removal from a remote's cache, together with its checksum files (`.sha256`, `.sha512`,
    `.sha1`, `.md5`) and signature files (`.asc`, `.sig`, `.sigstore.json`, `.jws.sig`, `.cose.sig`); where the path is itself one of
    these, the file it is about and that file's others go too. `artifact.deleted` and `proxy.upstream_replaced` commit with the removal
    ([operations-and-observability.md](../operations-and-observability.md) R-OPS-016). Verdicts belong to a digest: the new file is
    detected, scanned and judged as every fill.
  - A metadata invalidation (R-REPO-045) ends the period of a file that was asked about; a replica notices it within five minutes. A
    file stored less than a period ago is not asked about before.
- **A name that moves** ([Q-GENERIC-42](#q-generic-42--a-redirect-within-the-upstreams-origin-is-a-name-that-moves)): when the
  upstream answers a path with a redirect to another path of its own origin below the remote's URL (GitHub's
  `releases/latest/download/<file>` answers `302` to `releases/download/<tag>/<file>` [V-live, 2026-12-12]), the remote follows it,
  stores the file under the target path as any file, and keeps the redirect as the metadata entry of the requested path, fresh for
  `cache.metadataTtlSeconds` (3600) after it was read (R-REPO-027). A request within the period is served the target's stored file
  without an upstream request; after it, the remote asks the upstream for the requested path again with a `HEAD` that follows redirects
  within the origin: the same target refreshes the entry, another one is fetched and stored under its own path, and the earlier
  target stays stored as the fixed file it is. A background download of such a path does not follow it and ends with
  `upstream_moved` ([remote-curation.md](../remote-curation.md) R-CUR-034). The last same-origin hop of a chain names the file; a redirect to another origin after it
  (an asset host, an object store's signed URL) delivers the bytes and is never kept; the `HEAD` follows it once, without a credential,
  for the digest only (R-GENERIC-013). Where the upstream takes no `HEAD` (`405`, `501`), the question is a `GET` whose body is not read
  ([Q-GENERIC-41830](#q-generic-41830--an-upstream-that-takes-no-head-is-asked-with-a-get-whose-body-is-not-read)); the redirect to
  another origin is then followed once with a `HEAD`, without a credential, as after a `HEAD`
  ([Q-GENERIC-51](#q-generic-51--the-question-of-a-name-follows-the-redirect-to-another-host-for-the-digest)). The first fetch of a name
  costs three upstream exchanges (the `GET` whose answer shows the move and is not stored, the `HEAD`, the target's `GET`), one more where
  the `HEAD` is repeated as a `GET`; a path that does not move costs one. An upstream that does not answer leaves the last target in use
  within `cache.maxStaleSeconds` (R-REPO-027).

  Two refusals of the remote itself answer `502`: `upstream_moved`, where the file is redirected and the question names no other path,
  and `upstream_error`, where more than five stored names follow each other. Both refusals stand in the tab **Downloads**
  ([Q-GENERIC-41840](#q-generic-41840--the-handler-tells-the-host-of-a-download-it-refuses-itself)).
- **The negative cache** (R-REPO-028): an upstream `404` or `410` is remembered for `cache.notFoundTtlSeconds` (1800 s); a request within
  it answers `404` without an upstream request.
- **The type** ([Q-GENERIC-24](#q-generic-24--a-fetched-file-keeps-the-upstreams-type)): the item stores the `Content-Type` the upstream
  sent ([artifact.go](../../../internal/proxy/artifact.go) records it [V]); no type is guessed from the name, unlike a deploy
  (R-GENERIC-017). A type of `proxy.blocked_content_types` (`text/html`, `application/xhtml+xml` by default) is refused with `502
  upstream_content_type_blocked` unless `integrity.allowedContentTypes` lists it (R-REPO-042): an error page in place of a file is stored as
  nothing. Every file is served as R-GENERIC-005 serves one: an attachment, `nosniff`, the sandbox (R-ARCH-007).

Acceptance criteria:

- Unit: the table above row by row; the files stated about a path, one level; a young file, a cache view, the switch off and a path noted
  as not due ask nothing; a question that fails leaves the read served.
- Integration (`genericremote`): with the period at `0`, an unchanged file costs one `HEAD`, a replaced one a `HEAD` and a `GET`, and
  answers the new bytes with the event; with the period at 3600 or the switch off, the first bytes and no request. A `HEAD` answered
  `403`, `500` or `404`: ten reads are served the stored bytes and ask once. A checksum file read first takes its file and the signature
  with it. Integration (`genericvirtual`): the replaced file through a virtual repository.
- Integration (`genericremote`): within the period, after the stub changes the bytes of a stored path, a `GET` answers the first bytes
  and the stub saw one request; after a `DELETE` of the cached file, the new bytes after a second. A stub `404` followed by a second `GET` within the period:
  one upstream request. A stub `200 text/html` answers `502 upstream_content_type_blocked` and stores nothing; with `text/html` in
  `integrity.allowedContentTypes` it is stored and served with `Content-Disposition: attachment`. A `200 application/x-tar` is stored and
  served as `application/x-tar`.
- Integration (`genericremote`): the stub answers `latest/x` with `302` to `v1/x` and that with `302` to a second stub host, which sends
  bytes A: a `GET` of `latest/x` answers A, and `v1/x` is stored; a second `GET` within the period sends no upstream request. With the
  period at `0` and the stub's `latest/x` now redirecting to `v2/x` (bytes B), the next `GET` answers B, and `v1/x` still answers A from
  the store. The same with a stub that answers every `HEAD` `405`: a question after the period is one `HEAD` and one `GET`, and a file
  another host delivers is fetched again once the digest that host states is another.
- Unit (`internal/proxy`, `TestR_GENERIC_021_AnUpstreamThatTakesNoHeadIsAskedWithAGet`): a `HEAD` answered `403`, `404` or `500` is
  followed by no `GET`; after a `405` or `501` the replica starts with the `GET` until the period ends.
- Integration (`genericremote`): a chain of names beyond the bound and a file that moves while its name does not each answer `502` and
  are listed as a client's failed download. Unit (`TestR_UI_299_ADownloadTheHandlerRefusesIsToldToTheHost`): a served and a missing file
  are not told.

### R-GENERIC-022 · Remote: large files, `Range` and many clients
Priority: **P1** · Covers: PKG-GENERIC-006

Status: **Built** (GN-1; the format adds no code of its own here, only the declarations below): integration
`TestR_GENERIC_022_ManyClientsOfOneMissingFileCostOneFetch`.

Everything here is the platform's, and the generic remote inherits it unchanged:

| Need | The platform's rule | For a generic remote |
|---|---|---|
| Many clients of one missing file | One fetch per file across replicas; the other requests wait for it and stream from it (R-REPO-026, R-ARCH-033) | the same; `TestCollapse` of [collapse_test.go](../../../test/integration/proxy/collapse_test.go) shows it for the engine [V]: 100 misses over two replicas, one upstream `GET` |
| A file's size | the remote's `limits.maxArtifactBytes`, else `proxy.max_artifact_bytes` (10 GiB) (R-REPO-040) | no format default ([Q-GENERIC-25](#q-generic-25--no-format-default-for-the-artifact-limit)); a larger file needs the field raised |
| A file above one part | staged in the object store, not the spool (storage.md R-STOR-118); the replica's staged bytes and a caller's share bounded (`proxy.staged_fills.*`, Q-STOR-716 of LF-2, branch `land-lf42` at `b891c86b5`, not on `main` at `fe41e9ebc` [V]) | the same: the format has no fill hook that reads the body, so every fill above one part is staged |
| A client's `Range` | on a stored file as on a local one (R-GENERIC-005); on a file whose fill is in flight it is read while the file arrives (R-REPO-026); of a staged file from its newest bytes, and a part the fetch has passed waits ([H-2928](../repositories-and-proxy.md#h-2928--a-range-of-an-artifact-that-is-not-stored-waits-for-the-whole-artifact)) | the same |
| A slow client | the fill's leader streams to its client; the others read the file while it arrives, or the stored one (R-REPO-026, R-REPO-041) | the same |

Acceptance criteria:

- Integration (`genericremote`, about 1 s): 20 concurrent `GET` of one missing 4 KiB file against a stub that holds its answer 300 ms
  answer the same bytes, and the stub counts one request. The engine's own test (`TestCollapse`) holds the two replicas; this case holds
  the format's route to the engine and adds no size: "large" is the platform's R-STOR-117 and R-STOR-118 with a declared size, never a
  large body.

### R-GENERIC-023 · Remote: the probe, one download, and what the contract asks of a remote
Priority: **P1** · Covers: PKG-GENERIC-006

Status: **Built** (GN-1): [generic.go](../../../internal/formats/generic/generic.go), [routes.go](../../../internal/formats/generic/routes.go),
the purger of [generic.go](../../../internal/backup/fixup/generic.go); unit `TestR_REPO_065_WhatAProbeOfGenericIs`, the rows of
`internal/formats/all`, the kit (`TestR_ARCH_010_R_GENERIC_032_Conformance`); integration `TestR_GENERIC_023_AHeadOfAFileDownloadsItInTheBackground`
and `TestR_BAK_008_TheGenericPurgerEmptiesARemoteCacheAndForgetsItsNames`; the signatures under a gate (GAP-14)
`TestR_GENERIC_023_AGatedFileIsJudgedWithTheSignatureFilesItsUpstreamHasBesideIt`, which names are asked for the unit tests
`TestR_GENERIC_023_WhichFilesAGateAsksSignaturesFor` and `TestR_GENERIC_023_TheFetchAsksForEverySignatureFile`. A `HEAD` of a path the remote knows nothing of asks its name
first, so that the probe names the file a download stores.

| Contract (R-ARCH-008) | Generic |
|---|---|
| `Descriptor.Probes` (R-REPO-065) | `HEAD` of a file (`generic.get`): it names one file without fetching it ([Q-GENERIC-26](#q-generic-26--a-head-of-a-file-is-the-probe-and-one-download-is-one-file)). The background download stores the file; its queue row (R-CUR-011) has the file's path as `name` and `""` as `version`. A `GET` is no probe: it fetches |
| `RemoteAdapter.ProbeContent` | `formats.ProbeFiles`: the file itself |
| `Descriptor.DownloadUnit` (R-OPS-049) | `DownloadUnitFile`: every file a client fetches is one download |
| Upstream catalogue (R-CUR-007), version canon (R-CUR-006) | none: the format has no package names ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-545); the tab **Upstream** has no catalogue, no search and no download ahead |
| Kit check 22 (catalogue), 23 (delivery), 24 (held), 28 (version plan) | 22 and 28 skipped with the reason "no package names": 28 holds a version's plan, and the probe names one file (`remoteJudged` of [kit.go](../../../internal/formats/formattest/kit.go)); 23 runs its path variant and may not be skipped (R-GENERIC-024); 24 with `NoLists`: "no document lists versions" |
| `fixup.RegisterPurger` (R-BAK-008) | `generic-remote`: deletes the cached items of every generic remote through the storage delete path; the format has no table of its own (`TestR_BAK_008_TheFormatsRegisterTheirPurgers`) |
| `Route.ClientDigest` (R-STOR-071) | none: curl checks no digest |
| `SignatureFetcher`, `SignatureTargeter` (signatures.md R-SIG-026, R-SIG-067) | only where a signature gate judges the file ([Q-GENERIC-3801](#q-generic-3801--a-gate-asks-for-the-signature-files-beside-a-file)): the gate queues the job `signature-fetch` for the target `<path>@sha256:<hex>`, which asks for the five names of R-SIG-032 (`.asc`, `.sig`, `.sigstore.json`, `.jws.sig`, `.cose.sig`), stores what it finds as a client's fetch does and takes an answer that is no file (`404`, `401`, `403`, an error page, a move) as none ([signatures_fetch.go](../../../internal/formats/generic/signatures_fetch.go)). A signature file and a checksum file have none. A name longer than a path or a segment may be is not asked for: no repository could store it ([Q-GENERIC-42390](#q-generic-42390--a-gate-asks-for-the-signatures-of-a-file-at-any-path)). Without a gate a signature file is fetched when a client asks for it, and detected then (R-SIG-032) |
| `catalog.Facts.PassThrough` ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044) | declared: a file is answered from the engine's answer and never read back from the store, so a remote may set `cache.storeArtifacts: false`; kit check 32 holds it. A checksum file then passes through as well (R-GENERIC-025 step 2), and Quader's own digest of step 3, which needs the stored file, is not answered: `404` |

Acceptance criteria:

- Unit (`internal/formats/all`): generic's rows in `TestR_REPO_065_EveryFormatDeclaresItsProbes`,
  `TestR_REPO_065_AProbeIsAProbeThroughAVirtualRepositoryToo`, `TestR_OPS_053_EveryRemoteFormatDeclaresWhatOneDownloadIs`
  (`DownloadUnitFile`), `TestR_CUR_007_EveryRemoteFormatDeclaresItsCatalogue` and `TestR_CUR_006_EveryRemoteFormatHasItsVersionCanon`
  (the reason), `TestR_STOR_071_EveryFormatDeclaresWhetherItsClientsCheck` (none).
- Integration (`genericremote`): a `HEAD` of a missing file answers the upstream's length and queues one row of origin `probe` whose run
  stores the file; a second `HEAD` queues none.

### R-GENERIC-024 · Remote: delivery rules decide by path
Priority: **P1** · Covers: PKG-GENERIC-006

Status: **Built** (GN-P4, GN-P4b): the platform's rule for every format without package names: the path decision of
[remote-curation.md](../remote-curation.md) R-CUR-001, the `422` for what names a package, and kit check 23's path variant (`deliveryPaths`
of [checks_delivery.go](../../../internal/formats/formattest/checks_delivery.go)), which the generic format's remote passes and may not
skip (`remoteJudged` of [kit.go](../../../internal/formats/formattest/kit.go), `TestR_ARCH_010_R_GENERIC_032_Conformance`); integration
`TestR_GENERIC_024_ASectionRuleDecidesAPathOfAGenericRemote` (area `genericremote`).

A remote has no include and exclude patterns: its delivery rules say what it delivers (remote-curation.md R-CUR-002). The generic format
has no package names, so its rules are `section` rules whose pattern matches the file's path, folded by the path rule of R-AUTHZ-005 the
format's `PatternSubject: path` names ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-545).

| Rules of `generic-remote` (mode) | `v1.2/tool.tar.gz` | `v1.2/tool.tar.gz.sha256` | `nightly/tool.tar.gz` |
|---|---|---|---|
| none (`allExceptBlocked`) | delivered | delivered | delivered |
| `section nightly/** block` (`allExceptBlocked`) | delivered | delivered | refused |
| `section v*/** allow` (`onlyAllowed`) | delivered | delivered | refused |

- A refused path answers `403 not_allowed_in_repository` (R-CUR-004) without an upstream request, at the miss and at the serve point
  (R-CUR-003); the rules bind every caller.
- A `package` or `version` rule, a range, a request for an allow, an examination, a bulk or a sync answer `422 not_applicable`: each
  names a package.

Acceptance criteria:

- Kit check 23, path variant (GN-P4): with `section blocked/** block`, `blocked/x.bin` answers the refusal with `Cache-Control: no-store`
  and the in-memory upstream records no request; in mode `onlyAllowed` with `ok/** allow`, `ok/x.bin` is served and `other/x.bin` refused.
- Integration (`genericremote`): the table's second and third row against the counting stub, `v1.2/tool.tar.gz` and
  `nightly/tool.tar.gz` of 64 bytes; the refused path answers the refusal with `Cache-Control: no-store` and leaves the stub's count at 0.
- Integration (`genericremote`, R-CUR-001): a `package` rule, a request for an allow and a download ahead answer `422 not_applicable`.

### R-GENERIC-025 · Remote: checksum files are the upstream's, else Quader's
Priority: **P1** · Covers: PKG-GENERIC-006

Status: **Built** (GN-1): [checksum.go](../../../internal/formats/generic/checksum.go); unit
`TestR_GENERIC_025_QuadersDigestWhereTheUpstreamHasNoChecksumFile`, integration `TestR_GENERIC_025_AChecksumFileIsTheUpstreamsElseQuaders`.
Quader's text carries its own SHA-256 as its `ETag`, so a Bastion keeps it as it keeps a file.

A client fetches `<file>.sha256` (`.sha512`, `.sha1`, `.md5`) beside a file (R-GENERIC-019, storage.md R-STOR-010). Through a remote
([Q-GENERIC-28](#q-generic-28--a-remotes-checksum-file-is-the-upstreams-when-it-has-one)):

1. A stored item at the checksum file's own path is served as itself (R-STOR-010).
2. Else the path is fetched from the upstream as a file of its own, stored and served: the publisher's statement, in the publisher's
   form (`<hex>` or `<hex>  <name>`), which a script written for the upstream parses. A checksum file whose own name or path is too long
   to be stored (R-GENERIC-002) is not asked for and goes to step 3.
3. Else, where the upstream answered `404` and the file itself is stored, Quader answers the file's digest from its blob row, as
   R-STOR-010 answers it for a local file, of the upstream's present file (R-GENERIC-021): where the upstream replaced it, `404` until
   the new one is stored. Where the file is not stored either, or the remote's delivery rules refuse it
   ([Q-CUR-440](../remote-curation.md#q-cur-440--the-digest-of-a-stored-file-is-told-only-where-the-rules-deliver-the-file)), `404`.

Acceptance criteria:

- Integration (`genericremote`): the stub serves `t.bin` and `t.bin.sha256` with `<hex>  t.bin`: the remote answers the stub's bytes.
  The stub serves `u.bin` and no checksum file: after `u.bin` is fetched, `u.bin.sha256` answers Quader's hex, and before, `404`.

### R-GENERIC-026 · Remote: the connection test, the account and the upstreams offered
Priority: **P1** · Covers: PKG-GENERIC-006

Status: **Built**: the presets `github` (GN-1) and `flutter-sdk` (GAP-73b) with their well-known repositories
([generic.go](../../../internal/formats/generic/generic.go), `TestR_GENERIC_026_ThePresets`, `TestR_GENERIC_026_TheFlutterPreset` of the
integration area `genericremote`), with what the preset `flutter-sdk` delivers, the public-address rule's addition (GN-P6, R-GENERIC-033) and the test's file (GN-P4,
`TestR_GENERIC_026_TheUpstreamTestTriesAFileBelowTheURL` of [upstream_path_test.go](../../../test/integration/repository/upstream_path_test.go),
on a fixture format without package names), and the screens (GN-3): GitHub releases pressed in the form and **Try a file** in the test's
result (`tryFile` of [upstream-settings.ts](../../../web/src/app/features/repositories/upstream-settings.ts), `upstreamTestBody` of
[upstream-model.ts](../../../web/src/app/features/repositories/upstream-model.ts); web unit `R-GENERIC-031 Q-UI-2009` of
[repository-create.spec.ts](../../../web/src/app/features/repositories/repository-create.spec.ts)).

- **The test** (R-REPO-024's `upstream-test` and `upstream-tests`) asks the URL itself: the format declares no probe resource, and no
  `hint`, since any folder is a valid address. Many file servers answer `403` or `404` to a folder; so the test of a format without
  package names takes an optional `path`, a file below the URL that the probe asks in its place
  ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-546). Its stages are R-REPO-024's, now about a file the person
  named.
- **The account**: `authMode` `none`, `basic` or `bearer`, sent to the URL's origin and to `extraHosts` with `sendCredentials`
  (R-REPO-033, R-REPO-039). A redirect to another host (a CDN, an object store) is followed without the credential; the format restricts
  no redirect target beyond the egress rules (R-REPO-038).
- **Two well-known upstreams**, each with a well-known repository of the project `upstream` that is created switched off (R-REPO-066):

  | Preset | Address | What it serves | The test asks |
  |---|---|---|---|
  | `github`, the default | `https://github.com/` | GitHub's release downloads, by the owner's choice (Q-GENERIC-41) | the address |
  | `flutter-sdk` | `https://storage.googleapis.com/` | what the Flutter SDK downloads for itself: its engine, the Dart SDK, its tools (Q-GENERIC-11750) | `flutter_infra_release/releases/releases_linux.json`, the list of Flutter's releases: the address alone is no file |

The preset `flutter-sdk` brings what it delivers: the mode `onlyAllowed` with `section flutter_infra_release/** allow` and
  `section download.flutter.io/** allow`, the two folders the Flutter SDK reads below the address in `FLUTTER_STORAGE_BASE_URL`
  (checked with 3.38.5 and 3.50.4;
  [Q-GENERIC-31150](#q-generic-31150--the-preset-of-the-flutter-sdks-downloads-allows-the-sdks-folders-alone)). A create from the
  preset's address that names neither `remote.delivery.mode` nor `remote.delivery.allowSections` stores them, the form shows them as
  values, and the well-known repository is created with them (R-REPO-062). From then on they are ordinary rules: whoever manages the
  repository changes them, and nothing writes them again. Every other path answers `403 not_allowed_in_repository` without a request
  upstream. An allowed path that the upstream redirects to another file of its origin is decided by that file's path
  (R-GENERIC-024): where the rules refuse it, the answer is the same `403` and nothing is stored. A folder that a later SDK reads
  needs a rule of its own.

  Neither stores an extra host. A GitHub release asset's download redirects to `release-assets.githubusercontent.com`, which the remote
  follows without the credential; a private repository's assets need `authMode` `bearer` with a GitHub token, sent to `github.com` alone.
  An installation's own file servers stay its administrator's registry presets (R-REPO-076).
- **The public-address rule** is R-REPO-038's, with one addition: a generic remote reaches the private ranges only with an administrator's
  `privateAddresses` (R-GENERIC-033), because it reads any path below its URL
  ([Q-GENERIC-40](#q-generic-40--a-generic-remote-reaches-private-addresses-only-with-an-administrators-flag)).

Acceptance criteria:

- Integration (`repository`, GN-P4): `POST …/upstream-tests` with `format: generic`, a stub URL whose folder answers `404` and `path:
  "v1.2/tool.tar.gz"` passes, with the stage HTTP's `request` ending in `/v1.2/tool.tar.gz` and the stage Format's fact `file`; the same
  `path` of an npm remote's test answers `422 not_applicable`.
- Integration (`genericremote`, GAP-73b), against the area's stand-in at the preset's address: the connection test of `flutter-sdk` asks
  its probe and passes, a file of the storage is fetched once for two downloads, and the client setup has the line while anonymous callers
  read the repository. A file below each of the preset's two folders is served; any other path, and an allowed one that redirects to it,
  answers `403 not_allowed_in_repository`; a `HEAD` of the repository's own address answers as at a remote without rules. A create with
  its own mode or `allowSections` gets those alone, one at another address of the storage none, and a patch that names them answers `422`.

### R-GENERIC-033 · Remote: private addresses only with an administrator's flag
Priority: **P1** · Covers: quader-only

Status: **Built** (GN-P6, GN-3): the member and its default in `privateAddresses` of
[validate_remote.go](../../../internal/repository/validate_remote.go), the Owner's rule in `checkDelegatedRemote` of
[delegated.go](../../../internal/repository/delegated.go), the check `WithoutPrivateAddresses` and `checkPrivate` of
[policy.go](../../../internal/outbound/policy.go) on every connection of the remote's client (`build` of
[clients.go](../../../internal/proxy/upstream/clients.go)); unit tests of the three packages; the flag on the screen (GN-3, **Reach private
addresses** of [upstream-settings.ts](../../../web/src/app/features/repositories/upstream-settings.ts), web unit `R-GENERIC-033 Q-UI-2013` of
[upstream-settings.spec.ts](../../../web/src/app/features/repositories/upstream-settings.spec.ts)).

A remote of a format without package names (Q-REPO-545; today the generic format) reads any path a reader names and keeps the raw
answer, so it reaches the private ranges only when an administrator allows it for that repository
([Q-GENERIC-40](#q-generic-40--a-generic-remote-reaches-private-addresses-only-with-an-administrators-flag)).

| `remote.…` | Meaning | Default |
|---|---|---|
| `privateAddresses` | The remote may connect to an address in the private ranges | `false` |

- **The private ranges:** `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, the shared address space `100.64.0.0/10` and unique-local
  `fc00::/7`, in their IPv4-mapped and NAT64 forms too. They are checked where R-REPO-038 checks the denied ranges: on every resolved
  address in the dialer's `Control` hook, for the upstream, the extra hosts and every redirect target, so a DNS answer that changes after
  the save cannot pass. `allow_cidrs` lifts a denied range, not this rule: the flag is the repository's.
- **The refusal** is R-REPO-038's: 502 `egress_denied`, a security event, not counted toward the circuit.
- **Who sets it:** a holder of `repositories:write-config`. A project's Owner without it (R-AUTHZ-026) creates, tests and writes with
  `false` and keeps a stored `true` only while `url` and `extraHosts` stay, as Q-REPO-128 rules `outboundProxy.mode` and
  `sourceNetwork`; otherwise 422 `outbound_path_restricted` at `/remote/privateAddresses`. The unsaved test (R-REPO-024) has the rules of
  a create.
- **A remote of another format** is unchanged: its format asks only its protocol's paths and parses the answer, and the private ranges
  stay reachable as R-REPO-038 says.
- **The screen:** the flag **Reach private addresses** sits in **Upstream details** of a generic remote, beside the further hosts it
  governs ([api-and-ui.md](../api-and-ui.md) Q-UI-2013), off by default; read-only for a caller without `repositories:write-config`, with
  the sentence who may set it.

Acceptance criteria:

- Unit (`internal/outbound`): with the flag off, `10.1.2.3`, `::ffff:192.168.1.1`, `64:ff9b::a64:1` and `fd12::1` are refused and
  `93.184.216.34` is not; with the flag on, all of them pass, and `127.0.0.1` stays refused.
- Unit (`internal/repository`): a restricted caller's create with `privateAddresses: true` answers 422 `outbound_path_restricted`; its
  write that keeps a stored `true` and the url saves; the same write with another url answers 422.

**No mark of a version the upstream no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a generic remote holds files, not versions, and implements no
`VersionLister`, and no `ViewRefresher` ([Q-REPO-627](../repositories-and-proxy.md#q-repo-627--every-remote-format-names-the-pages-its-screens-show-the-upstreams-state-from)): it stores no upstream document whose renewal could change what a screen shows.

## The virtual class

### R-GENERIC-010 · A generic virtual repository resolves a path over members of any format
Priority: **P1** · Covers: PKG-GENERIC-008

Status: **Built**: the platform's part (GN-P2): members of every format, each decided by its own, and `virtual.pinning` refused
([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-543); the format's virtual class and its handler (GN-2,
[virtual.go](../../../internal/formats/generic/virtual.go)), tier (c) through the member format's route (`filesRoute` of
[formathost/virtual.go](../../../internal/formathost/virtual.go), [Q-GENERIC-46](#q-generic-46--a-remote-member-of-the-files-protocol-is-filled-by-its-formats-route));
unit `TestR_GENERIC_027_ARemoteMemberOfAFilesFormatIsFilledByItsRoute`, integration `TestR_GENERIC_010_AGenericVirtualRepositoryOverMembersOfEveryFormat`.

A generic virtual repository puts local and remote repositories of every format behind one address
([Q-GENERIC-5](#q-generic-5--a-generic-virtual-repository-accepts-members-of-every-format); the platform's rule
[repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-543). A file is the first hit of R-REPO-019's artifact tiers:

```mermaid
flowchart TB
  G["GET /files/web/generic-all/tools/x.zip"] --> M["members the caller may read,<br/>each decided by its own format"]
  M --> A["(a) local members' stored files"]
  A -- miss --> B["(b) remote members' stored files,<br/>no upstream"]
  B -- miss --> C["(c) upstreams, only of remote members<br/>whose format's protocol is /files/"]
  C -- miss --> N["404"]
```

- **Members** are local and remote repositories of the virtual repository's project and of `upstream`, of any format; a virtual member
  stays refused until R-REPO-018, and a system repository is never a member. A Debian remote without `deb.upstreamKeys` is refused only
  as the member of a Debian virtual repository, which signs what it merges (R-DEB-020, R-DEB-025); a generic virtual signs nothing.
- **No merge, no rewrite, no metadata cache**: a member's path is served as the stored file it is. `virtual.mergedMetadataTtlSeconds` acts
  on nothing; `virtual.pinning` answers 422 with the reason `not_for_kind` and no claim decides a path
  ([Q-GENERIC-33](#q-generic-33--no-pin-rule-and-no-claim-acts-in-a-generic-virtual-repository)).
- **The answer** carries `Quader-Resolved-From: <member>` (R-REPO-019); the resolution explanation (`…/resolution?path=`) lists each
  member's decision as its own format makes it.
- A `HEAD` of a file is a probe of the member that serves it (R-REPO-065, Q-REPO-367). A file tier (c) fills is fetched by the generic
  remote member's own route, so a name that moves is asked first and the probe names its target (R-GENERIC-021, R-GENERIC-023,
  [Q-GENERIC-46](#q-generic-46--a-remote-member-of-the-files-protocol-is-filled-by-its-formats-route)).

Acceptance criteria:

- Integration (area `genericvirtual`, GN-2; a `HEAD` of a moving name through `generic-all` stores its target in `generic-remote` and never
  the name): `generic-all` of `web` with the members `generic-local` (generic), `npm-local` and
  `generic-remote` (generic, counting stub): a file of `generic-local` and the tarball path of `npm-local` are served with their member in
  `Quader-Resolved-From`; a path only the stub has is fetched once through `generic-remote`; with the members reversed, a path in
  `generic-local` and in the stub is still served from `generic-local` (tier a) and the stub sees no request.

### R-GENERIC-027 · Virtual: a member of another format gives its stored files, under its own checks
Priority: **P1** · Covers: PKG-GENERIC-008

Status: **Built**: the platform's tiers (GN-P2): the route, the read, the serve check and the upstream tier per member format
(`MemberDescriptors` and `tiers` of [formathost/virtual.go](../../../internal/formathost/virtual.go), `Descriptor.Members` of
[internal/virtual](../../../internal/virtual/types.go)); the format's route through them (GN-2); integration `TestR_GENERIC_010_AGenericVirtualRepositoryOverMembersOfEveryFormat`, unit
`TestR_REPO_019_TheUpstreamTierAsksOnlyRemoteMembersOfTheFilesProtocol` and
`TestR_REPO_017_TheBridgeDecidesEachMemberOfAFilesVirtualRepositoryByItsOwnFormat`.

What a member of another format contributes is what `/files/` serves of it directly
([Q-GENERIC-29](#q-generic-29--a-member-of-another-format-gives-its-stored-files-only)):

| Member | Contributes | Does not contribute |
|---|---|---|
| local, any format | its items: an npm tarball, a `.nupkg`, a `.deb`, the files of an index a job built into it | what its format computes per request (npm's package document, an OCI tag list): no item holds it |
| remote, a format whose protocol is `/files/` (generic) | its stored files, and tier (c): its upstream | — |
| remote, another format | its stored files (tier b) | its upstream: the virtual never fills another format's remote, since only that format's protocol knows what a path means upstream |

- **Each member is decided as its own format decides a read of the path addressed to it** (the platform's rule, Q-REPO-543): the path is
  classified by the member's format (an npm tarball path names its package and version), and with that descriptor the caller's `read`
  on the member (a grant's path or name pattern), the member's patterns, global claims at a remote, its delivery rules, its
  `ServeCheck` (a withheld or tombstoned version), the malware and vulnerability gates and the signature gate apply. A file a grant or a
  rule keeps from the caller at the member stays kept through the virtual: the walk skips the member as R-REPO-019 step 4 says.
- `hideExistence` of a member (authorization.md R-AUTHZ-017) holds: a member the caller may not read is skipped silently, never named.
- **No version of a member names the virtual repository** among its repositories (R-API-029): npm's clients cannot install through a
  generic address, so a version's page and a list row's install panel offer the member's own repository (GN-4, `holders` of
  [service.go](../../../internal/packages/view/service.go)).

Acceptance criteria:

- Unit (`internal/packages/view`): a version of `npm-a`, a member of the npm virtual `npm-all` and of the generic virtual `files`, names
  `npm-a` and `npm-all` alone (`TestR_GENERIC_027_AGenericVirtualHoldsNoVersionOfItsMembers`).
- Integration (`genericvirtual`): a caller whose grant on `npm-local` reads `@acme/*` only gets `404` for the tarball path of `left-pad`
  through `generic-all`, and the explanation counts `npm-local` among the unreadable members.
- Unit (`internal/formathost`, `internal/virtual`): a member's stored item is checked by its own format's `ServeCheck` (a tombstoned
  version answers `404`); a path only an npm remote member's upstream could serve answers `404` and that upstream is not asked. The
  checks are the same for every member format, so they run once over fakes and not against a stub per format.

### R-GENERIC-028 · Virtual: a write goes to the deploy target
Priority: **P1** · Covers: PKG-GENERIC-008

Status: **Built**: the platform's write (GN-P3), for a virtual repository of every format: `writtenTo` of
[deploy.go](../../../internal/files/deploy.go), the target's format's hand-over in `writeFormat` of
[dispatch/files.go](../../../internal/api/dispatch/files.go), `Location` from `DeployResult.Repo` in
[handler.go](../../../internal/api/rawfiles/handler.go); shown with the fixture format `testformat.Files` and an npm target
(`TestR_REPO_021_AWriteThroughAFilesVirtualRepositoryIsItsTargetsPublish` of the area `npm`), and with a generic virtual repository
(GN-2, integration `TestR_GENERIC_010_AGenericVirtualRepositoryOverMembersOfEveryFormat`).

R-REPO-021 and storage.md R-STOR-007 already say it, for every format ([Q-GENERIC-30](#q-generic-30--a-write-through-the-virtual-is-the-deploy-targets-write)):

- `PUT /files/<p>/<virtual>/<path>` is executed as if addressed to `virtual.deployTarget`: the target's patterns, format, ownership and
  permissions decide (authorization.md R-AUTHZ-009 rule 5, which the decision point already applies [V]). A target of another format
  handles the file as its `/files/` deploy does (an npm target hands it to npm's publish of a file, R-NPM-036).
- The answer is the target's: `201` or `200`, and `Location` names the file in the target. `If-None-Match: *`, matrix properties and a
  checksum file's upload (R-STOR-010) act on the target.
- Without a target: `405 no_deploy_target`. A `DELETE` stays `405` (R-REPO-021).

Acceptance criteria:

- Integration (`genericvirtual`): `curl -T x.bin …/files/web/generic-all/up/x.bin` with the target `generic-local` answers `201` with
  `Location: …/files/web/generic-local/up/x.bin`, and a `GET` through `generic-all` serves it from `generic-local`; a caller with `deploy` on
  `generic-all` and not on `generic-local` gets `403`; `up/x.bin.sha256` with a wrong digest answers `409 checksum_mismatch`; without a target
  `405 no_deploy_target`.

### R-GENERIC-029 · Virtual: a folder lists its members' folders merged
Priority: **P1** · Covers: PKG-GENERIC-008

Status: **Built**: the platform's merged listing (GN-P5): `mergedChildren` of
[children_merged.go](../../../internal/files/children_merged.go), `resolvedFrom` of an entry in the JSON, the HTML index and the items
listing; a generic virtual repository to list and the redirect of a folder asked without its slash (GN-2, `Folder` of
[download.go](../../../internal/files/download.go), the `folder` hand-back of `ServeFiles` in
[files_read.go](../../../internal/api/dispatch/files_read.go)); unit `TestR_GENERIC_029_AFolderAskedWithoutItsSlash` and
`TestR_GENERIC_029_AFolderAskedWithoutItsSlashIsRedirectedAfterTheRoutesMiss`, integration `TestR_GENERIC_010_AGenericVirtualRepositoryOverMembersOfEveryFormat`; the files view's member line under each name (GN-3,
[folder-view.ts](../../../web/src/app/views/files/folder-view.ts), Q-UI-2011).

A folder of a generic virtual repository (`GET …/files/<p>/<virtual>/<folder>/`, the JSON and the HTML index, the files view) lists
the union of the same folder of each member the caller may read ([Q-GENERIC-31](#q-generic-31--a-folder-of-the-virtual-lists-its-members-folders-merged),
storage.md Q-STOR-719):

- A name stands once, from the member that would serve it: local members before remote members' stored files, each tier in member
  order; each entry carries `resolvedFrom`, except on an endpoint with exposure rules ([endpoints.md](../endpoints.md) R-EP-018). A
  folder in two members is one folder.
- Only stored files: no upstream is listed. Checksum files are not listed (R-STOR-010). A member's unlisted setting holds
  (R-GENERIC-018): a caller who reads an unlisted member only by its level lists none of its entries.
- Pages are in the byte order of the path, as R-STOR-017's listing is; the cursor is the last path, and each page asks every readable
  member for the paths after it. `recursive=true` merges the members' subtrees alike.
- **Without the slash**, `GET …/<virtual>/<folder>` is the format's route first: a member that serves a file of that name serves it.
  Where none does and a member the caller may list holds the folder, the answer is `301` to `…/<folder>/`, as a local repository's
  folder is redirected ([storage.md](../storage.md) Q-STOR-21); otherwise the route's `404` stands.

Acceptance criteria:

- Integration (`genericvirtual`): with `a/x` and `a/y` in `generic-local` and `a/y`, `a/z` cached in `generic-remote`, `GET …/generic-all/a/`
  lists `x` and `y` from `generic-local` and `z` from `generic-remote`; with a page size of 2 the second page holds `z`; a caller without
  `read` on `generic-remote` sees `x` and `y`.

### R-GENERIC-030 · Virtual: a checksum file comes from the member that serves its file
Priority: **P1** · Covers: PKG-GENERIC-008

Status: **Built** (GN-2): `virtualChecksum` of [virtual.go](../../../internal/formats/generic/virtual.go); integration
`TestR_GENERIC_010_AGenericVirtualRepositoryOverMembersOfEveryFormat`.

A checksum file through a virtual repository is answered by the member that serves the file it belongs to, never by the first member
that has a file of the checksum's name ([Q-GENERIC-32](#q-generic-32--a-checksum-file-through-the-virtual-comes-from-the-member-that-serves-its-file)):
the virtual resolves `<file>`, then that member answers `<file>.sha256` as R-GENERIC-019 (local) or R-GENERIC-025 (remote) says. A
checksum file whose file no member serves answers `404`. Where no member has the file stored, the generic remote members the caller may
fill are asked in member order, each answering as R-GENERIC-025 says, and the file itself is not fetched for it
([Q-GENERIC-47](#q-generic-47--a-checksum-file-through-the-virtual-does-not-fetch-its-file)). A remote member whose delivery rules refuse
the file is passed over, whether it stores the file or not ([Q-CUR-440](../remote-curation.md#q-cur-440--the-digest-of-a-stored-file-is-told-only-where-the-rules-deliver-the-file)).

Acceptance criteria:

- Integration (`genericvirtual`): `t.bin` in `generic-local`, `t.bin` and `t.bin.sha256` at the stub of `generic-remote` listed after it:
  `t.bin.sha256` through `generic-all` answers the digest of `generic-local`'s `t.bin`, and the stub sees no request for it; the checksum
  of a file `generic-remote` stored is its digest, from `generic-remote`; a checksum file of a file no member has answers `404`.

## Screens and setup of the remote and the virtual class

### R-GENERIC-031 · The creation flows, the details, the setup and the guide of each class
Priority: **P1** · Covers: PKG-GENERIC-006, PKG-GENERIC-008

Status: **Built** (GN-3): the remote's form ([upstream-settings.ts](../../../web/src/app/features/repositories/upstream-settings.ts)), the
member picker of every format ([member-picker.ts](../../../web/src/app/features/repositories/member-picker.ts), `ofEvery` of
[well-known-members.ts](../../../web/src/app/features/repositories/well-known-members.ts)), the delivery section and the tab Upstream of a
remote without package names ([repository-delivery.ts](../../../web/src/app/features/repositories/repository-delivery.ts),
[remote-upstream.ts](../../../web/src/app/features/repositories/upstream/remote-upstream.ts), whose capabilities answer `none` without asking
the upstream, `catalogueCaps` of [upstream_catalogue_api.go](../../../internal/api/v1/upstream_catalogue_api.go), Q-UI-2014), the member
line of the files view ([folder-view.ts](../../../web/src/app/views/files/folder-view.ts)), the guide per class
([guide.go](../../../internal/formats/generic/guide.go)); the setup per class is the platform's `publishTarget` of
[packages_api.go](../../../internal/api/v1/packages_api.go). A screen knows a format without package names by its descriptor's
`packageNames` (Q-UI-2015). The member picker's lists grow the page (GN-4, Q-UI-2020); the remote's tab Downloads holds the queue alone
(GN-4, `byPath` of [remote-downloads.ts](../../../web/src/app/features/repositories/downloads/remote-downloads.ts), Q-UI-2021).

By the owner's "simple by default, details on demand" (api-and-ui.md R-UI-067):

| Screen | Plain path | Details on demand |
|---|---|---|
| **New generic repository**, class Remote | the key, **Upstream URL** (`https://github.com/`, the format's default, in the field; GitHub releases, Flutter SDK and the installation's registry presets as one-click choices, R-UI-082), **Authentication** at None, **Test connection**; when the folder answered `403` or `404`, the result offers **Try a file** with a path field that runs the test on that file ([api-and-ui.md](../api-and-ui.md) Q-UI-2009) | **Upstream details**: further hosts, **Reach private addresses** (R-GENERIC-033, [api-and-ui.md](../api-and-ui.md) Q-UI-2013), the negative cache period (1800), the background download on a `HEAD`; **Advanced settings**: notes, access details, **Delivery** with the mode and the allowed folders, the preset's in the fields for Flutter SDK ([api-and-ui.md](../api-and-ui.md) Q-UI-114460), the artifact limit in a field for twelve digits |
| **New generic repository**, class Virtual | the key, **Members**: repositories of every format of the project and of `upstream`, each with its format's icon and name, in an order the person sets ([api-and-ui.md](../api-and-ui.md) Q-UI-2010); **Deployment target** among the local members, "none: read-only" by default | **Advanced settings**: notes, paths, access details |
| The remote's tab **Upstream** | the delivery mode and the path rules (`section` only, a path pattern), no catalogue, no search, no requests panel ([api-and-ui.md](../api-and-ui.md) Q-UI-2012) | — |
| The remote's tab **Downloads** | the queue: the files fetched in the background after a client's `HEAD` and the clients' failed fetches, under **File**, with their cause; no download ahead, bulk or sync ([api-and-ui.md](../api-and-ui.md) Q-UI-2021) | a row's whole failure, opened in place |
| The virtual's files view | the merged folder (R-GENERIC-029); each row names its member as a muted line under the name ([api-and-ui.md](../api-and-ui.md) Q-UI-2011); a file's page names its member and shows its properties read-only (Q-STOR-626) | the resolution explanation of a path |

- Titles name the thing: "New generic repository", "Generic remote repository". A digest stands in a file's details with a copy action,
  never in a column or a title (R-UI-283). A view that the server changes reads it again by itself (R-UI-213); one scrollbar per page
  (R-UI-215); every load shows the spinner (R-UI-217).
- **Setup and guide.** The snippets of R-GENERIC-016 and R-GENERIC-017 serve every class. A repository that serves the Flutter SDK's
  downloads ([Q-GENERIC-41860](#q-generic-41860--a-delivery-rule-or-a-readable-member-says-that-a-repository-serves-the-flutter-sdk)): a
  remote whose upstream is the preset `flutter-sdk` or whose delivery rules allow `flutter_infra_release/`, and a virtual repository with
  such a member that the reader may read, has one more under Configure, `FLUTTER_STORAGE_BASE_URL` with the repository's address without its last slash, in the
  shell of each client; only while anonymous callers read the repository, since the SDK sends no token. The guide names the variable
  either way and says what is missing (Q-GENERIC-11750; built in GAP-73b, `SetupFacts` of
  [setup.go](../../../internal/formats/generic/setup.go), `TestR_GENERIC_031_TheFlutterLine`). Per class:
  - remote: Install with curl, wget and PowerShell; no Publish (a remote takes no write); the guide's sections say that the first fetch
    reaches the upstream, whether a stored file follows its upstream (`generic.followChanges`), and the codes
    `403 not_allowed_in_repository`, `502 upstream_content_type_blocked`, `502 upstream_item_too_large`, `503 upstream_assumed_offline`,
    `503 upstream_pause`. The
    guide says whether a stored file follows to every reader of the repository, also to one who does not read its configuration
    (R-REPO-010): it says what that reader's own download does;
  - virtual: Install, and Publish only with a deploy target and for a caller with `deploy` on it; the guide says which member answered
    (`Quader-Resolved-From`) and that a member of another format gives its stored files only, and its troubleshooting has `405
    no_deploy_target`.
- Rendered before landing (hard rule 11): both schemes, wide and narrow, a remote with a stored folder of three files, a virtual over a
  generic local, an npm local and a generic remote.

Acceptance criteria:

- Web unit (GN-3, GN-4): the remote form sends `remote: {url}` alone when nothing else was touched; **Try a file** sends `path`; the virtual
  form's member picker lists an npm and a generic repository, and no list box of it scrolls by itself; the remote's tab Upstream offers
  `section` alone; its tab Downloads names its rows under **File** and reads no bulk and no sync.
- Go unit: the descriptor's `packageNames` is the catalog's, `false` for generic
  (`TestR_GENERIC_001_TheDescriptorSaysWhetherTheFormatHasPackageNames`).
- Go unit: the guide of a remote with `followChanges` on, off and unset (`TestR_GENERIC_031_ARemotesGuideSaysWhetherAStoredFileFollowsItsUpstream`);
  the Flutter line per kind of repository (`TestR_GENERIC_031_TheFlutterLine`); the members a setup reads
  (`TestR_GENERIC_031_ASetupReadsTheReadableMembersOfItsFormatOnly`). Integration (`genericremote`, in the preset's case): the
  guide of a virtual repository over a private remote with the rule names the SDK to who may read that remote and to nobody else, and its
  setup has the line once the remote is public.
- `GET …/client-setup?client=curl` of a remote has no publish snippet; of a virtual without a target none either
  (`TestR_GENERIC_031_TheClientSetupPerClass`).

### R-GENERIC-032 · Test suites and their cost
Priority: **P1** · Covers: quader-only

Status: **Built**: the unit and kit cases of GN-P1 to GN-P6 and GN-1, the integration sets `genericremote` and `genericvirtual`
(GN-1, GN-2), the web unit cases and the Go unit `TestR_GENERIC_031_TheClientSetupPerClass` of GN-3.

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | the route and the handover (GN-P1), the member rules (GN-P2), the path rules and kit check 23's path variant (GN-P4), the listing's merge (GN-P5), the format's declarations and its rows in the contract tables (GN-1) | requests and rows, no bodies | about 4 |
| Integration `genericremote` | R-GENERIC-009, R-GENERIC-021 to R-GENERIC-025 | files of 64 bytes to 4 KiB from the counting stub of `test/stubkit` | about 8 |
| Integration `genericvirtual` | R-GENERIC-010, R-GENERIC-027 to R-GENERIC-030 | the same | about 8 |
| e2e | none ([Q-GENERIC-34](#q-generic-34--the-remote-and-the-virtual-class-add-no-e2e-leg)) | — | 0 |

- "Large files to many clients with a single upstream request" is a behaviour: one upstream request for many concurrent requests. The
  engine's test shows it (`TestCollapse`); the generic remote shows its route reaches that engine with 20 requests of a 4 KiB file. Size
  is the platform's (R-STOR-117, R-STOR-118 with declared sizes) and no generic test repeats it.
- No e2e leg: curl on the kind cluster sends the same `GET` and `PUT` that an in-process request sends, and the e2e sets e03 and e16
  already drive curl against `/files/` [V]. What a format adds to the nightly is 0 minutes.

## Non-conformant content and other formats

### R-GENERIC-011 · Non-conformant content and cross-format copy and move
Priority: **P1** · Covers: PKG-GENERIC-002, PKG-GENERIC-011

- A generic repository never rejects content on format grounds (R-GENERIC-004). Format repositories
  decide for themselves ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-001: npm
  and NuGet refuse non-package content with 422 `not_a_package`, because unindexed content in a
  format repository is invisible to clients and only costs storage). The place for such content is
  a generic repository.
- A generic local repository is the one target that accepts a copy or move of items of any format
  ([storage.md](../storage.md) R-STOR-019); every other target keeps the same-format rule. An item
  copied into a generic repository is a plain file there: no package, no index entry. The reverse
  direction, from a generic repository into a format repository, is refused with `422 not_a_package`:
  a copy reads no byte, so the format cannot inspect the file; its own client publishes it
  ([storage.md](../storage.md#q-stor-751--a-copy-into-a-formats-repository-takes-only-that-formats-items) Q-STOR-751).
  Built (package M8-P3): `copyMode` of [files/copy.go](../../../internal/files/copy.go).
- The repository selector of the copy and move dialog offers local repositories whose format is
  `generic` or the item's own.

Acceptance criteria:

- Copying an npm tarball from `npm-local` to `generic-local` answers 200 and the copy shows
  `package: null`.
- Copying a text file from `generic-local` to `npm-local` answers 422 `not_a_package`.

### R-GENERIC-012 · Layout-based module identification
Priority: **P1** · Covers: PKG-GENERIC-003

Status: **Built** (FC-41): `ModuleLayout` of [modulelayout.go](../../../internal/formats/generic/modulelayout.go) (the contract's
`formats.ModuleLayouter`, [ADR-523](../../decisions.md#adr-523--a-format-without-package-names-reads-modules-by-a-layout-its-repositorys-setting-names)),
`moduleFiles` of [cleanup/run.go](../../../internal/cleanup/run.go), [generic_latest.go](../../../internal/api/v1/generic_latest.go).

A generic local repository can read modules and versions in its paths by a layout, for layout-based maintenance on content that
follows it: the latest-version lookup and the version cleanup. `layout` stays `generic` (R-GENERIC-003, R-REPO-006); the layout is the
detail setting `generic.moduleLayout` (Q-GENERIC-48), behind the advanced settings, never in the creation flow's plain path. It decides
nothing about storage or resolution.

| `generic.moduleLayout` | A path is a module's file when | Module, version |
|---|---|---|
| `none` (default) | never | – |
| `maven` | the Maven 2 layout reads it as a release's or a snapshot build's file, its classifier, `.asc` or checksum file (`internal/formats/maven2/layout`, as the Maven format reads it, R-MVN-003); not a `maven-metadata.xml` or a base-version name | `<groupId>:<artifactId>`; the version folder, ordered by Maven Resolver's order, its pre-releases and lines as Maven's (R-MVN-004, R-MVN-025) |

- **Version cleanup.** A rule of the repository itself may name versions: keep the newest N, the two conditions over release lines,
  pre-releases only, and patterns of modules and versions, beside paths and the dates. Such a rule reads the repository's files twice:
  the first pass gathers each module's versions (a version's creation is its earliest file's, its last download its latest file's) and
  decides the rule over them as over a package's (R-STOR-038: the module's latest version and a version a person kept stay); the second
  removes or marks every file of a selected version that the rule's paths admit. A file outside the layout and a file stored after the
  first pass are never selected by it. The versions are decided once, since a module has no package row a run could lock: a version a
  person deletes during the run still counts among the newest N, so the module may be left with fewer than N. A `maven-metadata.xml` a
  client uploaded is no version's file and keeps naming a removed version. An instance-wide rule reaches every generic repository whatever its setting and still
  takes files alone; a repository whose setting went back to `none` is noted `skipped` by its rules that name versions.
- **Latest-version lookup.** `GET /api/v1/projects/{p}/repositories/{r}/generic/latest-version?module=<groupId>:<artifactId>` answers
  the highest release, else the highest pre-release, among the module's version folders that hold a file of that module and version the
  caller may read through `/files/` (Q-GENERIC-49). A script fetches its file from `folder`. One lookup makes at most 100 listings of
  up to 1,000 entries, the pages of the version folders and of the folders it tries together; when they are spent it answers
  `404 not_found` with a sentence that says so
  ([Q-GENERIC-52](#q-generic-52--a-latest-version-lookup-makes-at-most-100-listings)).

```mermaid
flowchart LR
  F["files of the repository"] -->|"first pass: Module(path)"| V["versions per module:<br/>key, pre-release, dates"]
  V -->|"the rule, as over a package"| S["selected versions"]
  F -->|"second pass: file of a selected version<br/>and the rule's paths"| A["removed or marked"]
```

Acceptance criteria:

- The layout reads `org/acme/app/2.1.0/app-2.1.0-sources.jar.sha256` as `org.acme:app` at `2.1.0`, a snapshot build's file as its
  snapshot version's, and no module in `org/acme/app/maven-metadata.xml` or `tools/linux/kubectl`; `none`, an absent member and a
  repository of another class identify none (`TestR_GENERIC_012_TheMavenLayoutNamesModulesAndVersions`,
  `TestR_GENERIC_012_TheLookupTriesReleasesBeforePreReleasesHighestFirst`).
- A rule decides over a module's versions as over a package's and selects every file of a selected version, none outside the layout
  (`TestR_GENERIC_012_AModuleLayoutGivesFilesTheVersionsOfTheirModules`); keep the newest N is refused on a repository with `none` and in
  an instance-wide rule (`TestR_STOR_037_ARuleIsValidatedInItsScope`).
- 5,000 version folders without a file of the module, and 150 pages of version folders, each end at 100 listings with the `404` that says
  so; a file in the second newest folder is found with three (`TestR_GENERIC_012_ALookupMakesAtMostAHundredListings`, unit).
- Through the stack, in a repository with `maven`: the lookup answers `1.10` above `1.9` and a snapshot to a reader, `404` for an
  unknown module, `422` for a string that names none and `422 not_applicable` on a repository with `none`; a deleting rule
  `keepNewest: 2` leaves the newest two versions of `org.acme:app`, the one version of `org.acme:lib`, a `maven-metadata.xml` and a file
  outside the layout; a remote with the setting is refused with a 422 and the reason `not_for_kind` (TestR_STOR_040's subtest R-GENERIC-012 in
  `test/integration/cleanup`).

## Workflows on generic content

### R-GENERIC-013 · SHA-256 lookup for uncached items
Priority: **P2** · Covers: PKG-GENERIC-007

Status: **Built** (FC-42; SW-21 past a redirect to another host): `upstreamDigest` and `statedDigest` of
[remote.go](../../../internal/formats/generic/remote.go), the name's document of [names.go](../../../internal/formats/generic/names.go),
`pastOrigin` of [fetch.go](../../../internal/proxy/fetch.go) and `FollowPastOrigin` of
[follow.go](../../../internal/outbound/follow.go); unit `TestR_GENERIC_013_TheNameKeepsTheDigestTheUpstreamStated`,
`TestR_GENERIC_013_TheDigestPastARedirectToAnotherOrigin`, `TestR_GENERIC_013_ANameQuestionFollowsTheRedirectToAnotherOriginForTheDigest`,
integration `TestR_GENERIC_023_AHeadOfAFileDownloadsItInTheBackground/R-GENERIC-013…`.

A client asks a generic remote repository for an item's SHA-256 before the item is cached. A companion file (`<file>.sha256` at the
upstream) is answered by R-GENERIC-025: the remote fetches it as a file. A digest the upstream states only in a header of the file is
answered by a `HEAD` ([Q-GENERIC-50](#q-generic-50--a-stated-digest-is-read-by-the-question-of-the-name-and-answered-by-a-head-alone)):

```mermaid
sequenceDiagram
    participant C as Client
    participant Q as Generic remote
    participant U as Upstream
    participant A as Other host
    C->>Q: HEAD x (not stored)
    Q->>U: HEAD x, the question of x's name (egress rules, credentials)
    alt the upstream answers
        U-->>Q: 200, Repr-Digest or X-Checksum-Sha256
    else it redirects to another host
        U-->>Q: 302 to the other host
        Q->>A: HEAD, the redirect's rules, no credential
        A-->>Q: 200, Repr-Digest or X-Checksum-Sha256
    end
    Note over Q: name x → x, sha-256=:…: kept for cache.metadataTtlSeconds
    Q-->>C: 200, Repr-Digest: sha-256=:…:
    C->>Q: GET x
    Q->>U: GET x
    Note over Q: stored with the digest Quader computes; the stated one is not read
    Q-->>C: 200, the file
```

| Upstream's answer to the `HEAD` | Quader's `HEAD` answers |
|---|---|
| `Repr-Digest` with a member `sha-256` (RFC 9530) | `Repr-Digest: sha-256=:<base64>:`, the form Quader answers for a stored file ([storage.md](../storage.md) R-STOR-012) |
| else `X-Checksum-Sha256: <64 hex>` | the same value as `Repr-Digest` |
| a `Content-Encoding` other than `identity`, only another algorithm, a value that is no SHA-256, none | no `Repr-Digest` |
| a redirect to another host the `GET` would refuse (R-REPO-039: the hop limit, `https` to `http`, the egress rules), or that host's answer fails or is no 2xx | no `Repr-Digest` |
| the file is stored | Quader's own digest of the stored bytes, whatever the upstream states |

- **One upstream exchange, no body.** The digest is read from the answer to the question of the file's name (R-GENERIC-021), the `HEAD`
  every `HEAD` of a path the remote knows nothing of already sends, through the remote's client: its egress rules, trust store,
  credentials and limits, as for a `GET`. Where the upstream redirects to another host, the `HEAD` follows that redirect as the `GET`
  would, with no credential, custom header or client certificate, and reads that host's answer
  ([Q-GENERIC-51](#q-generic-51--the-question-of-a-name-follows-the-redirect-to-another-host-for-the-digest)). The name's document keeps
  the digest, so a `HEAD` within `cache.metadataTtlSeconds` answers it again without asking the upstream for it.
- **A host that states none.** Only the two headers of the table are read. A host that states another digest (GitHub's asset host answered
  a release file with an MD5 alone on 2026-12-15) or refuses the `HEAD` of an address signed for a `GET` gives none, so Quader answers no
  `Repr-Digest` until a `GET` stored the file; accepted by the owner on 2026-12-15 ("(a) So lassen").
- **A claim, not a check.** The digest is the upstream's statement. The `GET` that stores the file computes its own digest and never
  reads the stated one, so a wrong statement neither refuses nor marks the file; after the fill a `HEAD` answers Quader's digest.
- **The probe is unchanged** (R-GENERIC-023): the `HEAD` starts the background download where the remote's switch allows it.

Acceptance criteria:

- Unit: the name keeps the digest of `Repr-Digest`, else of `X-Checksum-Sha256`, and none for a coded answer, another algorithm, a short
  value or a non-2xx answer; a stored name with a broken digest is refused. An answer followed past a redirect to another host names the
  last path within the origin and keeps that host's digest. The follow sends that host no credential, and a hop the egress rules deny or
  past the hop limit, counted over the whole chain, is refused.
- Integration (`genericremote`, a remote with `downloadOnProbe` off, five files of 4 bytes): a `HEAD` of each answers the stated digest
  (or none) and fetches no file, a file redirected to another host included; a second one of a file answers it from the stored name; a
  file whose upstream states the digest of other bytes is served by a `GET`, and a `HEAD` then answers Quader's digest.

### R-GENERIC-014 · HTTP build cache on a generic repository
Priority: **P2** · Covers: PKG-GENERIC-009

A generic local repository serves as the HTTP remote cache of a build tool that speaks a plain
`PUT`/`GET` cache protocol (for example `ac/<sha256>` and `cas/<sha256>` below the repository URL).
The repository needs no special settings. Access to such a repository is grant-controlled like any
other: anyone who can write to the cache can poison the outputs of later builds, so `deploy` and
`overwrite` are given only to the build service accounts that need them. Whether rewriting an
existing path needs `overwrite` is the permission model's decision (R-GENERIC-004); a deployment
that writes many small content-addressed files grants `overwrite` to its build account
deliberately or leaves it out, in which case an identical re-upload still succeeds with `200`.

### R-GENERIC-015 · Bulk file operations on generic content
Priority: **P2** · Covers: PKG-GENERIC-010

Scripted and command-line clients combine server capabilities: search by path pattern and
property, copy and move with flattening, delete by pattern with a dry run, property changes on many
items, and upload with removal of items not part of the upload. The server supplies the search,
copy, move, delete and property operations ([storage.md](../storage.md), search); this page adds no
generic-specific endpoint. A search that matches nothing returns an empty result, not an error.

## Cleanup rules

A generic repository has no versions: a cleanup rule ([storage.md](../storage.md) R-STOR-038, [ADR-331](../../decisions.md#adr-331--the-format-contract-gains-the-version-line-and-the-protections-of-the-cleanup-rules)) selects each file as its own unit by age, downloads and path patterns,
and refuses "keep the newest N" and the two conditions over a version line (`formats.NoVersionLine`). A local repository whose
`generic.moduleLayout` names a layout gives its own rules the versions of its modules (R-GENERIC-012).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-GENERIC-1 · The format is `generic`, flat paths, and the descriptor lists only implemented classes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The catalog says that the system's format sets list generic for every class, while M1 builds the
local class only (Q-ROAD-1).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The descriptor lists the implemented classes | `classes` is `["local"]` in M1 and grows with the P1 classes | One source of truth (R-ARCH-008); a create of an unimplemented class fails with a precise code; the UI offers nothing that does not work | A second change when the P1 classes land |
| (b) The descriptor lists all three classes and the create refuses the others | The catalog's matrix is visible from the first day | Matches the catalog | A second list of what works; the create form offers choices that fail |

**Choice:** (a).

**Rationale:** R-ARCH-008 forbids a second list of classes per format. The development agent would
revisit this if the format selector in the UI needed to show unimplemented classes greyed out.

**Applied in the spec:** R-GENERIC-001.

### Q-GENERIC-2 · Path limits of the generic format

Status: **Superseded by [Q-GENERIC-53](#q-generic-53--a-path-has-at-most-2048-bytes-and-every-key-holds-it)** on 2026-12-24: 4,096
bytes were never storable for a path that does not compress. The segment's 255 bytes and valid UTF-8 stand.

R-ARCH-005 fixes which segments `CleanPath` refuses, and leaves the maximum length open for
`/files/`. R-ARCH-010 fixes 4 KiB for format routes.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 4096 bytes per path, 255 bytes per segment, valid UTF-8 | The kit's 4 KiB; the file-system segment limit | Matches the route limit of the kit; segments stay usable when a repository is later exported to a file system; one rule for every format | Rejects the rare path above 255 bytes per segment |
| (b) No segment limit, 4096 bytes in total | Only the total is bounded | Fewer refusals | A segment of 4000 bytes cannot be extracted on a file system |
| (c) Accept any bytes | Do not validate UTF-8 | Handles any client | Paths are shown in the UI, in JSON and in listings; invalid UTF-8 breaks them |

**Choice:** (a).

**Rationale:** The limits are generous for installers and build outputs and protect the listing and
JSON representations. The development agent would revisit this if a real client needs longer
segments.

**Applied in the spec:** R-GENERIC-002; the limits are enforced by `repository.CleanPath`.

### Q-GENERIC-3 · A path is a file or a folder, not both

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse with 409 `path_conflict` | A deploy to `a/b` is refused when `a` is a file, and to `a` when `a/b` exists | Listings, the directory index and downloads stay unambiguous | A client that wants both has to choose names |
| (b) Allow both | A file `a` and a folder `a/` coexist | Object-store semantics | A folder `GET` and a file `GET` need different URLs (`a` and `a/`), which the browser and some proxies strip |

**Choice:** (a).

**Rationale:** The items table keys a live path once (`items_live_path`), so (b) cannot be stored.
The development agent would revisit this if object-store style prefixes became a requirement.

**Applied in the spec:** R-GENERIC-002.

### Q-GENERIC-4 · Paths outside the include and exclude patterns answer 404 on read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 404 on `GET`, `HEAD`, `DELETE` of a path outside the patterns; 403 `not_admitted` on a deploy | Stored items outside the patterns are invisible to `/files/` | The patterns are routing rules; a repository behaves as if the item did not exist, as R-REPO-005 requires for downloads | An item stored before a pattern change cannot be fetched through `/files/` |
| (b) Serve reads, refuse only writes | Patterns only gate writes | Old content stays reachable | A remote repository would also have to fetch what it does not admit; patterns stop being routing rules |

**Choice:** (a).

**Rationale:** R-REPO-005 applies patterns to the resolution of downloads and shows administrators
the items outside them through the management API. The development agent would revisit this if
operators ask for read-only legacy paths.

**Applied in the spec:** R-GENERIC-007.

### Q-GENERIC-5 · A generic virtual repository accepts members of every format

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Any format | Local and remote members of every format | The catalog's behaviour: one URL over mixed content | A format-specific route does not exist on the virtual repository, only `/files/` |
| (b) Generic members only | Same-format rule | Uniform rule | Loses the catalog's mixed-content case |

**Choice:** (a).

**Rationale:** the virtual generic repository serves files only, so no format merging is involved.
The development agent would revisit this if mixed members made the effective member list
hard to explain in the UI. On 2026-12-12 the rule became the platform's, for every format whose protocol is `/files/`, with each member
decided by its own format ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-543, Q-GENERIC-29).

**Applied in the spec:** R-GENERIC-010, R-GENERIC-027.

### Q-GENERIC-6 · A replacement answers 201, and a folder without its slash is redirected

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-GENERIC-004 says 201 for a new file and 200 for a repeat; it names the status of a replacement with different bytes only through "needs overwrite".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 200 for every existing path | A replacement is "not created" | One rule for "the path existed" | The client cannot tell a no-op from a replacement without comparing digests |
| (b) 201 when the bytes are new for the path, 200 when nothing changed (chosen) | R-STOR-007 reserves 200 for an identical re-upload | The status tells whether the path now holds new content | A replacement and a first upload look alike; the item description has `modified` and the event `overwritten` |

**Choice:** (b). `GET` of a folder without the trailing slash is `301` to the URL with it (Q-STOR-21).

**Rationale:** R-STOR-007: "`200` for an identical re-upload". The development agent would revisit this if a client needs to tell a replacement from a creation by status.

**Applied in the spec:** R-GENERIC-004 reads unchanged.

### Q-GENERIC-7 · The generic format implements the contract without routes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-ARCH-005 reads as one dispatcher registration per format ID. The protocol of generic is `/files/{repoKey}/{path...}`, which the generic layer
serves for every repository of every format (R-STOR-007, R-EP-014). A prefix `/api/generic/` would have no operation behind it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No prefix for a format without routes (chosen) | `Routes()` is empty, the dispatcher registers the prefix of a format only when it has routes; generic still implements `Classify`, `Exposure` and the descriptor | No route-table entry and no surface for nothing; `/files/` stays one code path for every format | R-ARCH-005's row says "per format ID whose `Routes()` is not empty" |
| (b) A prefix per format | `/api/generic/` answers 404 for everything | The table is uniform | A route family entry and a catch-all handler with no content |
| (c) Serve `/files/` as the generic format's routes | The raw view becomes generic's Download, Upload and Delete routes | One protocol per format | `/files/` is the raw view of every repository, npm's included; it would become format-specific |

**Choice:** (a). The conformance test of generic skips the route checks with the reason "no routes: /files/ is the protocol".

**Rationale:** the raw view and the format protocols are different things that share the item store; keeping `/files/` out of the dispatcher keeps the
dispatcher's checks (key shape, class, route match) from running over a path grammar that has no routes. The development agent would revisit this when
R-GENERIC-009 gives the generic format a remote class with its own routes.

**Revised on 2026-12-12** by [Q-GENERIC-20](#q-generic-20--a-remote-or-virtual-repository-is-served-at-files-by-the-formats-route): the
format declares one route, `generic.get`, for its remote and virtual classes, which the raw handler hands a file's `GET` and `HEAD` of such a
repository; a local repository keeps none, `/files/` stays the raw view of every other repository, and no `/api/generic/` prefix exists.
The conformance test runs the route checks over that route.

**Applied in the spec:** R-ARCH-005 table, R-GENERIC-001, R-GENERIC-020.

### Q-GENERIC-8 · curl is the one client of the generic format

Status: **Superseded by [Q-GENERIC-10](#q-generic-10--curl-wget-and-powershell-are-the-clients-of-a-file-each-keeping-the-token-off-the-command-line)**
on 2026-11-26: the owner's rule of 2026-11-25 puts a file's commands behind its button, and a person downloads a file with wget or
PowerShell as often as with curl. The decision as it stood follows.

Context: R-UI-019 and Q-UI-83 require every format with clients to ship its setup snippets and its guide, and the
guides list a format only once it names clients. The protocol of generic is plain HTTP on `/files/`, which every HTTP
client speaks. A client of the format descriptor (`formats.Client`) is an ID, a display name and tested majors: it
cannot say that a client only downloads, and the setup page shows a Publish tab for every client.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) curl only (chosen) | One client with configure, install and publish snippets and the guide of the local class | curl is installed on most CI images and developer machines; it uploads, downloads, resumes and sends conditional requests; one set of facts to keep true | A wget user translates the commands |
| (b) curl, and wget for downloads only | A second client with configure and install snippets | wget is the only HTTP client on some minimal images | The Publish tab would tell a wget user who may deploy that the repository is read-only or the permission is missing, which is false, because a client cannot declare that it does not upload; the guide's upload and delete sections would exclude it by client, and every fact of the guide would be checked again for a client that adds no protocol; GNU wget can send `PUT`, so "downloads only" would be a choice, not a property |
| (c) No client | generic stays out of the setup page and the guides | Nothing to keep true | Contradicts R-UI-019 and Q-UI-83 |

**Choice:** (a). The guides area and the setup page list generic as soon as the catalog names curl; both offer the
formats in the catalog's order, by name, so generic is preselected when the query chooses no format.

**Rationale:** the client model fits a client that does everything the protocol allows, and curl does. The
development agent would revisit this when a client with another credential mechanism is asked for, such as PowerShell
on Windows, which no POSIX snippet serves, or when the client model learns which tabs a client has.

**Applied in the spec:** R-GENERIC-001 (`clients`), R-GENERIC-016; api-and-ui.md R-API-030, R-UI-016 (the generic
format and curl among the steps, the first format preselected) and R-UI-049 (the first format preselected; the
acceptance criterion of `09-guides.spec.ts`).

### Q-GENERIC-9 · curl receives the token as configuration on standard input

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the owner asked for the token in the environment variable `QUADER_TOKEN` and a header form without `.netrc`.
A template never holds a token: it spells the reference `${QUADER_TOKEN}`, which the API rewrites by the credential
mode (R-API-030), and `credentials=none` drops the line that holds it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `--header "Authorization: Bearer ${QUADER_TOKEN}"` on every command | The common form | Shortest; every command stands alone | The shell expands the token into an argument of curl: other users of the machine read it in the process list, a shell trace (`set -x`) prints it into a CI log, and an audit of executed commands records it |
| (b) A shell function that hands curl the header as configuration on standard input (`--config -` with a here-document) (chosen) | `quader_curl` in the Configure tab; the other snippets and the guide call it | The token is never an argument; no file holds it; it uses only long-standing options of curl (`--config -`, `header`); the commands stay short; the one line with the reference is the header, so every credential mode of the API applies | The function lives in the shell that defined it; `quader_curl` cannot upload from standard input |
| (c) `.netrc` (`--netrc-file`) | curl reads a login and password from a file | curl reads it itself | A file holding the token in plain text, which the owner ruled out; a template cannot write the token, so the file would need a step of its own |
| (d) curl's variables (`--variable %QUADER_TOKEN` with `--expand-header`) | curl reads the variable itself | No shell involved | Needs curl 8.3 or later, which long-term-support distributions do not all ship; the reference is not `${QUADER_TOKEN}`, so neither the credential modes nor the configured variable name (`ui.client_setup.token_env_var`) would apply |

**Choice:** (b). Basic authentication with `--user` is not offered for the same reason as (a).

**Rationale:** a token in an argument reaches places a CI job does not control, and (b) avoids that at the cost of
one function. With `credentials=placeholder` the browser writes the token into the function; the guide tells the
reader to keep such a snippet in a file only they can read rather than type it into a shell, whose history keeps it.
The development agent would revisit this when the curl of the supported distributions all have variables, which
would make the function unnecessary.

**Applied in the spec:** R-GENERIC-016.


### Q-GENERIC-10 · curl, wget and PowerShell are the clients of a file, each keeping the token off the command line

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.
It supersedes Q-GENERIC-8.

Context: R-GENERIC-017 puts a file's commands behind **Download**, a tab per client. The client model still cannot say that a client
only downloads (Q-GENERIC-8, option b), so every client must also upload. GNU wget sends `PUT` with `--method` and `--body-file`, and
`Invoke-WebRequest` with `-Method Put -InFile`, so both do. The owner ruled out a token in a file (`.netrc`) for curl (Q-GENERIC-9).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) curl, wget and PowerShell, each with a configure snippet that keeps the token off every command line: curl's and wget's shell function hand the client the header as configuration on standard input, PowerShell keeps it in a variable of the session (chosen) | Three tabs, one pattern | A minimal image with wget alone and a Windows machine get a command that works; the token is in no process list and no shell trace for any of them; `credentials=none` drops the one line in each | The function or the variable must be defined in the session that runs the command; wget needs `--config` and, since Q-GENERIC-13, a file of its own for the call |
| (b) wget and PowerShell with the header as an argument (`--header`, `-Headers @{…}` inline) | One line per command | Nothing to define first | wget's argument is in the process list; inconsistent with Q-GENERIC-9 |
| (c) wget with a `.netrc` entry | wget reads it itself | Standard | A file with the token in plain text, which the owner ruled out |
| (d) curl only, as before | No change | One set of facts | The owner's rule asks for a file's commands; a Windows user and a wget-only image have none |

**Choice:** (a).

**Rationale:** one way to sign in for the three clients, the way the setup page already teaches for curl. The development agent would
revisit this when the client model learns which tabs a client has, or when a client is asked for that reads no configuration from
standard input.

**Applied in the spec:** R-GENERIC-016, R-GENERIC-017; api-and-ui.md R-API-030 (`path`, `sha256`), R-UI-010.

### Q-GENERIC-11 · A file deployed without a type gets one from its name, from a closed list of text, at the deploy

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: curl's `--upload-file` sends no type, and a browser knows none for a `.md` file; such a `README.md` read as
`application/octet-stream` on its page (W-30, B.3). The type decides what a browser does with the file when it is opened from Quader's
origin.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) At the deploy, from a closed list of text types by the extension; a deployed type wins (chosen) | Stored with the item like a deployed type | The type is decided once, the same in every answer (the item's description, the download, a signed link); no type a browser renders or runs is ever guessed | A file uploaded before the list existed keeps its type |
| (b) At every read, from the same list | Nothing stored | Covers files stored before | Every reader of an item's type would have to apply it (the download, the description, the signed links of the object store); one stored value is simpler |
| (c) A full extension table (Go's `mime.TypeByExtension`) | Every known extension | More files typed | It holds `text/html`, `image/svg+xml` and JavaScript: a guess would type a file as active content its uploader never declared |
| (d) Sniff the content | `http.DetectContentType` | Works without a name | It answers `text/html` for HTML-looking bytes; R-GENERIC-005 forbids deriving a type from the content |

**Choice:** (a).

**Rationale:** what a person reads on the file's page is what the server serves, and the list cannot produce a type that runs. The
development agent would revisit this when the owner names a text type that is regularly uploaded and missing.

**Applied in the spec:** R-GENERIC-005, R-GENERIC-017; [file-transfer.md](../../security/file-transfer.md).

Since [R-OPS-034](../operations-and-observability.md#r-ops-034--content-types-for-raw-downloads): the list is that page's table, which
adds the archive and package types and the operator's overrides, and a read also asks it for a file whose stored type is empty or
`application/octet-stream` (Q-OPS-487), so a file stored before the table knew its name is covered too.

### Q-GENERIC-12 · The type of a form's body is no file's type

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: GNU wget sends `Content-Type: application/x-www-form-urlencoded` with `--body-file` unless told otherwise, and PowerShell's
`Invoke-WebRequest` may send it for a body without `-ContentType`. Stored, every file uploaded with the snippets of R-GENERIC-017 would
be served as a form.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A deploy that carries the form's type records none, and the guess of Q-GENERIC-11 applies (chosen) | The server ignores the one type that is never a file's | The snippets stay short; the stored type is the file's | A client that means to store a form's body as such cannot |
| (b) The snippets send `Content-Type: application/octet-stream` | The client says it | No rule on the server | The guess of Q-GENERIC-11 never applies to wget's and PowerShell's uploads, and the commands grow |
| (c) Store what is sent | As before | Nothing to decide | A `.md` uploaded with wget reads as a form |

**Choice:** (a).

**Rationale:** a file in a repository is never an HTML form's body. The development agent would revisit this when a client stores
form bodies on purpose.

**Applied in the spec:** R-GENERIC-017; `mediaType` of [handler.go](../../../internal/api/rawfiles/handler.go).

### Q-GENERIC-13 · wget reads its configuration from a file of its own that the function removes

Status: **Decided by the development agent** on 2026-11-27 — selected from the options below; it stands until the owner objects.
It amends Q-GENERIC-10 for wget.

Context: the function of Q-GENERIC-10 handed wget its configuration as `--config=/dev/stdin` with a here-document. Run once against a
local echo server on 2026-11-27, it failed everywhere but in zsh on Linux: GNU wget 1.21.2, 1.21.4 and 1.25.0 on Linux and 1.25.0 on
macOS answered "Exiting due to error in /dev/stdin" (exit `2`, nothing downloaded) under bash and dash, whose here-document is a pipe;
wget 1.25.0 on macOS under zsh and sh printed "File /dev/stdin changed since the last check. Security check failed." and downloaded
without its configuration, so no token was sent. Only zsh on Linux, whose here-document is a file, sent the header. wget has no other
way to take a header than an argument (`--header`, `-e`) or a configuration file (`--config`, `WGETRC`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The function writes the header with a here-document into a file of `mktemp` (mode `0600`), passes `--config="$config"` and removes the file by a trap on `EXIT` of its subshell (chosen) | `quader_wget() ( … )` | Works with every shell and every wget measured (wget 1.21.2 to 1.25.0, sh, bash, dash, zsh, macOS and Linux); the token is no argument and in no shell trace (the here-document is not traced); the file goes when wget ends, also on an error and on Ctrl-C (measured in bash, zsh, dash and sh on macOS) | A file holds the token while wget runs, readable by its owner and root; a `kill -9` of the shell leaves it in `$TMPDIR` |
| (b) The header as an argument (`--header`) | One line | Nothing to define | The process list and a shell trace show the token, as Q-GENERIC-9 ruled out for curl |
| (c) `/dev/fd/3` or a process substitution in place of `/dev/stdin` | Another descriptor | No file | The same check of wget 1.25 and the same pipe of bash and dash; a process substitution is no POSIX shell's |
| (d) A configuration file the reader keeps (`~/.wgetrc` with the header, `WGETRC`) | wget reads it itself | No function | A file with the token in plain text that stays, which the owner ruled out for curl's `.netrc` (Q-GENERIC-9) |

**Choice:** (a). The configuration replaces the reader's own `.wgetrc` for these calls (a CA certificate a reader keeps there is not
read; `--ca-certificate` passes one to `quader_wget`). The anonymous variant first kept the function's shape with an empty
configuration, as curl's does; [Q-GENERIC-14](#q-generic-14--an-anonymous-readers-wget-runs-without-a-configuration-file) replaced it
by a function that writes no file. The same run found the check of curl and wget failing on macOS:
its `sha256sum` printed its usage for `-c` without a file, so the check names standard input, `sha256sum -c -`, which GNU coreutils,
BusyBox and macOS read alike (measured on Debian 13, Alpine 3.22 and macOS 27).

**Rationale:** the only form that works with the clients as they are and keeps the token off every argument; the file lives as long as
the call and only its owner can read it. The development agent would revisit this when wget reads a header from the environment or
from standard input again.

**Applied in the spec:** R-GENERIC-017; the guide of wget's Configure step; [client-setup.md](../../manual/formats/client-setup.md).

### Q-GENERIC-14 · An anonymous reader's wget runs without a configuration file

Status: **Decided by the development agent** on 2026-11-27 — selected from the options below; it stands until the owner objects.
It amends Q-GENERIC-13 for `credentials=none`.

Context: for `credentials=none` the API drops the line that holds the token's reference, so the function of Q-GENERIC-13 created a file
with `mktemp`, wrote nothing into it, handed it to wget and removed it: a temporary file for every anonymous download, and a function a
reader cannot read as "this sends nothing". The templates saw no credential mode, so the function could not take another shape. Run once
on 2026-11-27 against a local echo server, with a `~/.wgetrc` that adds a header, under sh, bash, dash and zsh: GNU wget 1.21.2
(Ubuntu 22.04), 1.21.4 (Ubuntu 24.04) and 1.25.0 (Debian 13) on Linux and 1.25.0 on macOS 27 download with `--no-config` (exit `0`,
the `.wgetrc` header not sent), and every one of them refuses `--config=/dev/null` with "Exiting due to error in /dev/null" (exit `2`,
nothing downloaded); without either option the `.wgetrc` header is sent.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The templates see the credential mode, `SetupData.Anonymous`, set for `credentials=none` alone; wget's template writes `quader_wget() { wget --no-verbose --no-config "$@"; }` then (chosen) | One template with two shapes | No file and no `mktemp` without a credential; the reader's `.wgetrc` is skipped as with the signed-in function, so a command behaves alike in both modes; works with every wget and shell measured; the mode is one field the guide's sections already read (`GuideData.Anonymous` moved into `SetupData`) | A template that branches must run in both modes, which the format kit's check 8 now does |
| (b) The same, with `--config=/dev/null` | wget's configuration file named empty | No new option | Refused by every wget measured |
| (c) A template per credential mode, chosen by the API | Two templates with one snippet `id` | No branch in a template | The template's `ID` stops naming one template, and the kit's and the API's rule of unique IDs would need an exception |
| (d) Plain `wget --no-verbose "$@"` | The reader's `.wgetrc` is read | The reader's own settings apply | The same command behaves differently signed in and anonymously |

**Choice:** (a).

**Rationale:** the smallest form that sends nothing and writes nothing, measured to run with the clients as they are; the credential
mode is a fact of the request the templates may read, and no template sees a credential by it. The development agent would revisit this
when a second format needs a shape of its own without a credential.

**Applied in the spec:** R-GENERIC-017; R-API-030 ([api-and-ui.md](../api-and-ui.md)); the guide of wget's Configure step;
[client-setup.md](../../manual/formats/client-setup.md).

### Q-GENERIC-15 · The path variant is a setting of the repository, decided in the decision point

Status: **Decided by the owner** on 2026-12-01 ("Beide bauen, U zuerst."), the form by the development agent.

The owner: "Ich möchte über einen Generic-Endpunkt auch Dateien veröffentlichen (Bastion) die nur mit dem richtigen Link gefunden werden
können. Also private Dateien die nicht gelistet werden, wahlweise über den Dateinamen und pfad oder alternativ, über eine UUID oder eine
andere Form nicht erratbarer eigentschaften." He was shown the two variants and chose both, this one first.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A setting of the repository (chosen) | `unlisted`: a level reader reads files by path and no listing | One rule in the decision point; nothing new on the wire or at a Bastion; no state per file | The publisher's path is the secret |
| (a′) Unlisted path patterns beside include and exclude | `unlistedPaths: ["shared/**"]` | Mixes listed and unlisted content | Another list for an expert, easy to get wrong in a public repository |
| (a″) A mark per file | An item property | Finest grain | Every listing filters per row, and the parent folder still names the file |

**Choice:** (a).

**Rationale:** the plain path (CLAUDE.md "simple by default"): one box, one rule, every route, the search, the shape and the catalogue
follow from it. A publisher who needs listed and unlisted files uses two repositories.

**Applied in the spec:** R-GENERIC-018; [authorization.md](../authorization.md) R-AUTHZ-035.

### Q-GENERIC-16 · "May be unlisted" is a fact of the format contract

Status: **Decided by the development agent** on 2026-12-01 — selected from the options below; it stands until the owner objects.

A package format's clients read its listings: npm's packument, NuGet's flat container, OCI's tags, Debian's `Packages`, Galaxy's
collection index. Hiding them breaks the client, and package names are public in lockfiles anyway.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A declared fact, `catalog.Facts.Unlistable` (chosen) | A format says its clients read no listing; generic declares it | A later format whose protocol needs no listing takes it by one line; the API shows it (`unlistable`) | A fact more in the frozen contract (an addition, ADR-323) |
| (b) Derived from the contract: no package names and no routes | The format's protocol is `/files/` | No new fact | A format with routes of its own that need no listing could never take it |
| (c) The format's name | `format == "generic"` | Shortest | The owner's rule: no decision by a format's name |

**Choice:** (a).

**Rationale:** what decides is whether the clients read a listing, and only the format knows; a declaration says so where the next
format's author reads it. The development agent would revisit this if a format needed some of its listings and not others.

**Applied in the spec:** R-GENERIC-018; [architecture.md](../architecture.md) R-ARCH-008 (the facts of the catalog).

### Q-GENERIC-17 · A level reader's path that is no file is a refused request

Status: **Decided by the development agent** on 2026-12-01 — selected from the options below; it stands until the owner objects.
It amends [Q-LIM-7](../usage-and-limits.md#q-lim-7--a-refused-request-is-a-refusal-not-a-missing-package) for unlisted repositories.

In an unlisted repository the path is the secret, so a walk of paths is a guess. A missing file of a readable repository is no refused
request (Q-LIM-7), so `refusedPerHour` and its block (R-LIM-025) would not hold a guesser.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A level reader's `404` of a path that is no file counts as refused (chosen) | The answer asks the decision point whether the caller may list there; if not, the request is refused | The brake of R-LIM-025 holds a guesser, at the main installation and through a Bastion, which forwards every such read (partial shape) to the main installation that charges the real client's address | A level reader who mistypes a path collects a refusal |
| (b) Count nothing, as Q-LIM-7 | Misses stay misses | No change | A guesser is held only by the per-address figures |
| (c) Count every miss of every reader | Simple | — | Members' and CI's misses would block them (Q-LIM-7's reason) |

**Choice:** (a).

**Rationale:** the miss of a caller who may not list is the answer to a guess, the same as a refused listing; members and grant holders
are unaffected. The development agent would revisit this if a client of unlisted files probes paths as part of its protocol.

**Applied in the spec:** R-GENERIC-018; [usage-and-limits.md](../usage-and-limits.md) R-LIM-008.

### Q-GENERIC-18 · The repository stays visible at the main installation, and a Bastion's catalogue leaves it out

Status: **Decided by the development agent** on 2026-12-01 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Its name and description stay readable by the level; the catalogue leaves it out (chosen) | The repository is in a level reader's list and its page says why it lists nothing; no Bastion page or sitemap entry names it | The files view explains itself; a crawler is not led to it | The repository's existence is known to its level readers |
| (b) A level reads the files alone | The repository answers `404` to them | Nothing about it shows | The UI cannot say why a list is empty; the setup page and the addresses go too |
| (c) The catalogue shows the repository without files | A page per repository | Uniform | A public page that tells every crawler where to guess |

**Choice:** (a).

**Rationale:** at the main installation a level reader is a colleague or a visitor who was given an address and should learn what the
place is; a Bastion's catalogue exists to lead crawlers to files (Q-BAS-498), so it names nothing it cannot lead to. The catalogue asks
the decision point (the anonymous listing of the root) and keeps no rule of its own.

**Applied in the spec:** R-GENERIC-018; [bastion.md](../bastion.md) R-BAS-101.

### Q-GENERIC-19 · PowerShell saves a name with a bracket under another name and renames it

Status: **Decided by the development agent under the owner's rule of 2026-12-02** on 2026-12-03 — selected from the options below; it
stands until the owner objects. Context: `-OutFile` of `Invoke-WebRequest` is a wildcard pattern in Windows PowerShell 5.1 (and 6 to
7.0): a name with `[` or `]` is refused when it matches no file and overwrites the one file it matches; an escaped name (`` ` ``) is
accepted, but the file is created with the backticks (PowerShell issue 9475). PowerShell 7.1 and later read `-OutFile` literally
(PowerShell pull request 11701, the cmdlet's documentation for 7.5: "The name is treated as a literal path"). `Invoke-WebRequest` has no
`-LiteralPath`. `*` and `?` cannot stand in a Windows file name, and on another system only PowerShell 7 runs.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) For a name with `[` or `]`: download to `quader.download`, then `Remove-Item -LiteralPath` and `Rename-Item -LiteralPath … -NewName`, only if the download succeeded; any other name keeps the one line (chosen) | `WildcardNameTemplate` of the format contract, picked by the API from the saved name | Right in 5.1 and in 7: `-LiteralPath` and `-NewName` are read literally in both; the plain path stays one line | Two lines for such a name; a file `quader.download` in the folder is overwritten |
| (b) Escape `[` and `]` with a backtick in `-OutFile` | One line | — | 5.1 saves the file under the escaped name (issue 9475), 7.1 and later under the escaped name as well |
| (c) Branch on `$PSVersionTable` | 7 gets the plain line | One line | 5.1 has no right one-line form to branch to |

**Choice:** (a). The check (`Get-FileHash -LiteralPath`) is unchanged; the upload's `-InFile <file>` stays the reader's own path, which
Quader never fills. No other snippet of any format passes a name Quader fills to `-OutFile`, `-Path` or `-LiteralPath`.
**Not verified:** no Windows PowerShell 5.1 and no PowerShell 7 ran the commands; the behaviour of both is read from PowerShell's source
(6.0.0's `ResolveFilePath`, `MoveItem` and `RenameItem`), its issues and its documentation. **Applied in the spec:** R-GENERIC-017
(H-2192 closed); [decisions.md](../../decisions.md#adr-150--the-format-contract-gains-the-optional-vulnerability-adapter) ADR-150 (the contract's amendment: an addition, `ContractVersion` stays 18).

### Q-GENERIC-20 · A remote or virtual repository is served at `/files/` by the format's route

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

Context: `/files/` never contacts an upstream and finds no member's file through a virtual repository: `files.Stat` reads the addressed
repository's own items [V]. The remote engine (R-REPO-025) and the virtual resolver (R-REPO-019) serve a format's routes through the
dispatcher. A generic client knows one address, `/files/<p>/<k>/<path>`.

| Option | For | Against |
|---|---|---|
| (a) The format declares `generic.get` for remote and virtual; the raw handler hands a file's `GET` and `HEAD` of such a repository to the dispatcher (chosen) | One address; the engine, the tiers, the gates, the probes, `Quader-Resolved-From` and the explanation are the ones every format uses; `/files/` stays the raw view of every other repository; the precedent is the hand-over of a `PUT` to npm (`formatDeploy`, R-NPM-036) | A second entry into the dispatcher beside its prefix (Q-ARCH-1172) |
| (b) Routes under `/api/generic/<p>/<k>/` | The dispatcher's ordinary mount | Two addresses for one repository; a generic client's snippets name `/files/` for local and `/api/generic/` for the others |
| (c) The files service fills and resolves by itself | No dispatcher | A second remote path and a second virtual walk beside formathost's, each with its own gates and probes: the behaviour diverges |

**Choice:** (a). It revises [Q-GENERIC-7](#q-generic-7--the-generic-format-implements-the-contract-without-routes) for the remote and the
virtual class; a local repository keeps no route. **Applied in the spec:** R-GENERIC-020; [architecture.md](../architecture.md)
R-ARCH-005, Q-ARCH-1172; [storage.md](../storage.md) R-STOR-012; [ADR-410](../../decisions.md#adr-410--a-format-whose-protocol-is-files-serves-its-remote-and-virtual-class-through-routes-the-raw-handler-hands-over).

### Q-GENERIC-21 · The upstream URL is a folder, and no query goes upstream

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The path joined below the URL, no query ever (chosen) | One stored item per path, as the cache keys it; `upstreamurl.Path` does it for every format [V] | An upstream that needs a query (a signed URL) is not reachable; it is no file source |
| (b) `propagateQueryParameters`: the client's query sent upstream | Signed download links | The item is keyed by path: the first caller's query fills the path for every later caller, a cache poisoning by any reader who may fill |
| (c) The query part of the key | Correct caching | Unbounded keys per path; a generic client sends no query |

**Choice:** (a); the member `propagateQueryParameters` does not exist. **Applied in the spec:** R-GENERIC-009.

### Q-GENERIC-22 · No listing of the upstream, and no mirror

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A remote lists what it stored; no mirror (chosen) | True for every upstream | A person browses only what was fetched |
| (b) `listRemoteContent`: parse the upstream's directory page | Browse before fetch | No protocol: an HTML index of nginx, Apache or an object store each looks different, many servers answer none |

**Choice:** (a); the member `listRemoteContent` does not exist, and the format declares no `mirror`. **Applied in the spec:** R-GENERIC-009.

### Q-GENERIC-23 · Every fetched file is immutable

Status: **Superseded by [Q-GENERIC-3800](#q-generic-3800--a-stored-file-follows-the-upstreams-once-per-period-when-it-is-read)** on
2026-12-26: a stored file follows its upstream; `generic.followChanges` off keeps the first copy. It was decided on 2026-12-12.

| Option | For | Against |
|---|---|---|
| (a) Every file an artifact, never revalidated (chosen) | The engine's artifact path: streamed, staged above one part, one fetch per file; release files do not change | A changing path (`latest/…`) stays as first fetched |
| (b) Revalidate after a period with a conditional `GET` | Follows a changing path | The engine's revalidated path is the metadata path, which holds a document in memory: unfit for a file of gigabytes |
| (c) A pattern setting of paths that change | Both | A setting nobody but an expert sets, and a second engine path for it |

**Choice:** (a), until Q-GENERIC-3800.

### Q-GENERIC-24 · A fetched file keeps the upstream's type

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The upstream's type, the platform's blocked list (chosen) | What the publisher said; an error page refused (R-REPO-042); served as an attachment with the sandbox whatever the type | A server that labels everything `application/octet-stream` gives that |
| (b) The deploy's guess by name (R-GENERIC-017) | Same type as a local file of the name | Overrides the publisher; the guess exists for clients that send no type |

**Choice:** (a). **Applied in the spec:** R-GENERIC-021.

### Q-GENERIC-25 · No format default for the artifact limit

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The system's `proxy.max_artifact_bytes`, 10 GiB (chosen) | Tools, archives and installers fit; a remote for images of disks raises its field | A larger file answers `502 upstream_item_too_large` until the field is raised |
| (b) A format default of 150 GiB, as Hugging Face and Ollama | Any file | A generic remote reads any path of any host: a high default lets one request fill 150 GiB |

**Choice:** (a). **Applied in the spec:** R-GENERIC-022.

### Q-GENERIC-26 · A `HEAD` of a file is the probe, and one download is one file

Status: **Decided by the development agent** on 2026-12-12 — by the owner's rule of R-REPO-065 ("a request that names exactly one version or
file without fetching its content starts the background download … in every format").

The probe of a file is its `HEAD`; its content is the file (`formats.ProbeFiles`); one download is one file (`DownloadUnitFile`). The
queue row of a probe (R-CUR-011) names the file by its path in `name`, with `version` `""`, as an OCI blob is named. **Applied in the
spec:** R-GENERIC-023; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-065's table;
[operations-and-observability.md](../operations-and-observability.md) R-OPS-049's table.

### Q-GENERIC-27 · No well-known upstream in F1

Status: **Superseded** by the owner's [Q-GENERIC-41](#q-generic-41--githubs-release-downloads-are-the-generic-formats-well-known-upstream)
on 2026-12-12: the format has the preset `github`.

| Option | For | Against |
|---|---|---|
| (a) None (chosen for F1) | No file host is the format's as npmjs is npm's; an installation's own file servers are its registry presets (R-REPO-076) | A team types `https://github.com/` itself |
| (b) GitHub (`https://github.com/`, release downloads) | The most common source of tool binaries | A well-known repository in every installation (R-REPO-066); `releases/latest/download/…` changes behind one path and stays as first fetched (H-3231) |

**Choice:** (a). **Applied in the spec:** R-GENERIC-001, R-GENERIC-026.

### Q-GENERIC-28 · A remote's checksum file is the upstream's when it has one

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The upstream's file first, else Quader's digest of the stored file (chosen) | The publisher's statement in its own form, which a script written for the upstream parses; works where the upstream has none | Two sources by case |
| (b) Always Quader's digest (Q-STOR-640) | One source | `<hex>` only: a script that reads `<hex>  <name>` fails; a checksum request before the file would fetch the whole file |
| (c) Always the upstream's | The publisher's | `404` for every upstream without checksum files |

**Choice:** (a). **Applied in the spec:** R-GENERIC-025.

### Q-GENERIC-29 · A member of another format gives its stored files only

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Stored files; the upstream only of a remote whose protocol is `/files/` (chosen) | What `/files/` serves of the member directly; a path of an npm remote means nothing to its upstream as a file path | An npm file not yet cached is not found through the generic virtual |
| (b) Fill another format's remote by its format's route | More hits | The generic path is no route of that format; a virtual of that format is the client's address for it |

**Choice:** (a). **Applied in the spec:** R-GENERIC-010, R-GENERIC-027; Q-REPO-543.

### Q-GENERIC-30 · A write through the virtual is the deploy target's write

Status: **Decided by the development agent** on 2026-12-12 — R-REPO-021 and R-STOR-007 decide it. Built (package GN-P3, `writtenTo` of
[deploy.go](../../../internal/files/deploy.go)).

The target may be a local repository of any format among the members, and the write is its `/files/` write in full. **Applied in the spec:**
R-GENERIC-028; Q-REPO-544.

### Q-GENERIC-31 · A folder of the virtual lists its members' folders merged

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

Context: storage.md R-STOR-017 says "virtual repositories list the merged view defined in repositories-and-proxy.md", which defines none;
`Children` lists the addressed repository's own items [V], so a virtual repository's folder is empty today.

| Option | For | Against |
|---|---|---|
| (a) The union of the members' folders, each name from the member that serves it (chosen) | The repository's screen reads "It lists what they resolve to"; one look shows what the address serves | One query per member and page |
| (b) Empty, with links to the members | Nothing to build | A person cannot see what the address serves |

**Choice:** (a), for a virtual repository of a format whose protocol is `/files/`. **Applied in the spec:** R-GENERIC-029; Q-STOR-719.

### Q-GENERIC-32 · A checksum file through the virtual comes from the member that serves its file

Status: **Decided by the development agent** on 2026-12-12: resolving `<file>.sha256` by itself could take it from a remote member while a
local member serves `<file>`, a digest of another file. **Applied in the spec:** R-GENERIC-030.

### Q-GENERIC-33 · No pin rule and no claim acts in a generic virtual repository

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `virtual.pinning` `422 not_applicable`; no claim decides a path (chosen) | A pin rule and a claim name packages (R-REPO-023); a generic request names none; a rule accepted and not enforced misleads (R-REPO-024's principle) | A team cannot route `tools/**` to one member; member order does it |
| (b) Pin rules on paths | Routing by path | A second meaning of a pin rule, for one format |

**Choice:** (a). A member's global claims still hold at that member (Q-REPO-543). **Applied in the spec:** R-GENERIC-010.

### Q-GENERIC-34 · The remote and the virtual class add no e2e leg

Status: **Decided by the development agent** on 2026-12-12, by the owner's rule "Tests stay runnable" (2026-11-20).

FULL.md's F1 asked for e2e tests of large files to many clients with one upstream request, and of an upload through a virtual repository.
Both are behaviours the integration tier shows in process (R-GENERIC-032); curl on the kind cluster sends the same requests, and the sets
e03 and e16 drive curl against `/files/` already. **Applied in the spec:** R-GENERIC-032.

### Q-GENERIC-35 · A remote fetches no signature beside a file by itself

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects. Since
2026-12-26 it holds for a file no signature gate judges; a gate asks
([Q-GENERIC-3801](#q-generic-3801--a-gate-asks-for-the-signature-files-beside-a-file)).

| Option | For | Against |
|---|---|---|
| (a) None in the background (chosen) | A sibling is a file a client fetches; most file servers publish none | A file's badge says "no signature" until a client fetched its sibling |
| (b) A request for each of the five sibling names after each fill | The badge without a client's act | Five upstream requests per file at an arbitrary host, nearly all `404` |

**Choice:** (a). **Applied in the spec:** R-GENERIC-023; [signatures.md](../signatures.md) R-SIG-026's table.

### Q-GENERIC-40 · A generic remote reaches private addresses only with an administrator's flag

Status: **Decided by the owner on 2026-12-12**: "Option b". Built by GN-P6 (R-GENERIC-033).

Context: every remote reaches the private ranges (R-REPO-038), and a project's Owner who points one at an internal service reads its
answers ([H-6](../repositories-and-proxy.md#h-6--remote-repositories-reach-private-networks)). Another format's remote asks only its
protocol's paths and parses what comes back; a generic remote asks any path a reader names and keeps the raw answer (H-3230).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As every remote | H-3230 stands, mitigated by `deny_cidrs` and the cluster's egress policy | Nothing to build | Every project's Owner reads every unauthenticated `GET` of the pod network |
| (b) Private addresses only with a flag a holder of `repositories:write-config` sets, checked at connect time (chosen) | `remote.privateAddresses`, R-GENERIC-033 | A public file host stays the Owner's plain path; an internal file server is one administrator's act | A per-repository egress rule; about 1.5 builder-days (GN-P6) |
| (c) Only a holder of `repositories:write-config` creates a generic remote | One rule | Simplest | A project's Owner cannot create a remote of a public file host |

**Choice:** (b). **Applied in the spec:** R-GENERIC-033, R-GENERIC-026, H-3230; [repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-038.

### Q-GENERIC-41 · GitHub's release downloads are the generic format's well-known upstream

Status: **Decided by the owner on 2026-12-12**: "Option b".

Context: CLAUDE.md wants a format's well-known public upstreams offered as one-click choices; no file host is the generic format's as
npmjs is npm's, and GitHub's release downloads are the most common source of tool binaries.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No preset | An administrator adds `https://github.com/` as an installation's preset (R-REPO-076) | Nothing in every installation | Each installation does it once |
| (b) The preset `github` (chosen) | `https://github.com/`, the format's default; a well-known repository `upstream/github`, switched off (R-REPO-066) | One click for the most common source of tool binaries | `releases/latest/download/<file>` moves behind one path, and the remote keeps the first answer (H-3231); about 1 builder-day in GN-1 |

**Choice:** (b), superseding Q-GENERIC-27. **Applied in the spec:** R-GENERIC-001's descriptor, R-GENERIC-026, R-GENERIC-031's creation
flow, H-3231; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-062's row.

### Q-GENERIC-42 · A redirect within the upstream's origin is a name that moves

Status: **Decided by the owner on 2026-12-12**: "Option b".

Context: with the preset `github` (Q-GENERIC-41) the most used path is `releases/latest/download/<file>`, which moves with every release;
under Q-GENERIC-23 alone the remote would keep the first answer (H-3231). GitHub answers that path with `302` to
`releases/download/<tag>/<file>` on its own origin [V-live, 2026-12-12]: the moving name is a redirect to a fixed one.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As Q-GENERIC-23 | The first answer stays; a new version only after a `DELETE` of the cached file | Nothing to build | The preset's most used path serves an old file unnoticed |
| (b) A same-origin redirect is a name that moves (chosen) | The file is stored under the target path, immutable; the redirect is kept for `cache.metadataTtlSeconds` (3600), then asked again | `latest` serves the newest release within an hour; every fixed version is cached once; any upstream that redirects a moving name is covered | About 1 builder-day in GN-1; a path the upstream overwrites in place is Q-GENERIC-3800's |
| (c) A path reached through a redirect is never stored | Always current | No cache for the most common download; nothing while the upstream is unreachable |

**Choice:** (b). **Applied in the spec:** R-GENERIC-021, R-GENERIC-009's members, Q-GENERIC-23, H-3231.

### Q-GENERIC-46 · A remote member of the `/files/` protocol is filled by its format's route

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects. Built
(GN-2, `filesRoute` of [formathost/virtual.go](../../../internal/formathost/virtual.go)).

Context: tier (c) of R-REPO-019 fetched a member's file through the remote engine (`Remote().Artifact`) with the path as it stands. A
generic remote's moving name (Q-GENERIC-42) is no file there: the engine answered `502` for `latest/x` through the virtual, and a `HEAD`
handed the background download the name, which it could not fetch.

| Option | For | Against |
|---|---|---|
| (a) The member format's own route serves the read, with a request made for the member (chosen) | The member answers through the virtual exactly as at its own address: its names, its checksum files, its probe; no format's rule is repeated in the platform | Only for a format whose protocol is `/files/`: another format's path is no route of it (Q-GENERIC-29) |
| (b) The virtual handler of the generic format resolves names before the tiers | Nothing changes in the platform | The generic format would walk the tiers a second time; a probe would still name the moving path |

```mermaid
flowchart LR
  T["tier (c): remote member<br/>may fill"] --> Q{"member format's protocol<br/>is /files/ and its route<br/>matches the path?"}
  Q -- yes --> R["the member format's route,<br/>request made for the member"]
  Q -- no --> E["Remote().Artifact<br/>(as before)"]
```

**Choice:** (a). The decision rests on a fact of the catalogue (`Facts.ServedAtFiles`), so the platform names no format. **Applied in the
spec:** R-GENERIC-010, R-GENERIC-023.

### Q-GENERIC-47 · A checksum file through the virtual does not fetch its file

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects. Built
(GN-2, `virtualChecksum` of [virtual.go](../../../internal/formats/generic/virtual.go)).

Context: Q-GENERIC-32 has the member that serves `<file>` answer `<file>.sha256`. When no member has `<file>` stored, finding the member
that would serve it means tier (c), a download of the file.

| Option | For | Against |
|---|---|---|
| (a) Ask the generic remote members the caller may fill in member order for the checksum file itself; a miss passes on (chosen) | No download of a file for its digest; the publisher's checksum file is what a script expects (R-GENERIC-025) | Where the first remote has the file and its upstream no checksum file, a later remote's checksum file answers, which may be of other bytes: a client that checks its download then fails, never passes falsely |
| (b) Fetch the file through tier (c), then answer its member's checksum | The member is the one that serves it, whatever upstream has a checksum file | A checksum request downloads a whole file, possibly gigabytes |

**Choice:** (a). **Applied in the spec:** R-GENERIC-030.

### Q-GENERIC-48 · A module layout is a detail setting of the generic format, and `layout` stays `generic`

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects. Built
(FC-41).

Context: R-GENERIC-012 asked for a repository that "names a second layout"; R-REPO-006 makes `layout` read-only and equal to the
format's, so a generic repository cannot name `maven` there [V].

| Option | For | Against |
|---|---|---|
| (a) A setting `generic.moduleLayout` (`none`, `maven`) in the format's member, behind the advanced settings (chosen) | R-REPO-006 holds for every format; the format's settings schema gives the form, the validation and the class rule (`x-quader-classes`) without new code; a later layout is a value | A second word for "layout" on one format |
| (b) A writable `layout` for the generic format alone | One word | Breaks R-REPO-006's rule for one format; `layout` would mean storage for every other format and only maintenance here |

**Choice:** (a), local repositories only: a remote's cache and a virtual repository hold no module of their own a lookup or a rule
should rank. **Applied in the spec:** R-GENERIC-003, R-GENERIC-008, R-GENERIC-012.

### Q-GENERIC-49 · The latest-version lookup is a format operation that reads the module's folders as `/files/` lists them

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects. Built
(FC-41).

Context: a script that fetches "the newest build" of a module from a generic repository needs its version before the path. A generic
repository keeps no rows of modules or versions [V].

| Option | For | Against |
|---|---|---|
| (a) `GET …/generic/latest-version?module=` lists the module's version folders through the files service, tries them highest first and answers the first with a file of the module the caller may read (chosen) | No new table; the caller's reads and the repository's patterns decide exactly as at `/files/`; usually two listings of one level | A module with many empty or unreadable version folders costs a listing each, since 2026-12-24 at most 100 in all (Q-GENERIC-52) |
| (b) Module and version rows written at every deploy | One query | A write path, a migration and a reindex for a setting that can change after the files are stored |
| (c) A token in the `/files/` path that resolves to the latest version | A script needs one request | A path that is no file breaks R-GENERIC-002's free-form paths and the checksum files beside it |

**Choice:** (a). The latest is R-API-029's rule: the highest release, else the highest pre-release. **Applied in the spec:**
R-GENERIC-012.

### Q-GENERIC-50 · A stated digest is read by the question of the name and answered by a `HEAD` alone

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects. Built
(FC-42).

Context: the remote engine's `HEAD` of an artifact it does not store forwards `Content-Type`, `Content-Length`, `ETag`, `Last-Modified`
and `Accept-Ranges` of the upstream's answer and nothing else ([artifact.go](../../../internal/proxy/artifact.go) `head`) [V]; the generic
format already asks the upstream with a `HEAD` for the name of every path it knows nothing of (Q-GENERIC-42) [V].

| Option | For | Against |
|---|---|---|
| (a) The format reads the digest from the answer to the name's question and keeps it in the name's document (chosen) | No upstream request more; the format's own code; a second `HEAD` within the name's period answers without asking | A digest stated only past a redirect to another origin is not read (H-3600, closed by Q-GENERIC-51) |
| (b) The engine forwards the digest headers of every format's `HEAD` | One place | Every format's `HEAD` changes, and the two header names reach clients of formats whose upstreams never send them |
| (c) A contract hook that lets a format name headers of the engine's `HEAD` | Exact | One more optional interface for one format |
| (d) Trust the digest: check the fill against it | A wrong statement is caught | A stated digest is no publisher's signature; a mismatch would refuse a file the client may still want, for a header the upstream may compute differently |

**Choice:** (a), answered as `Repr-Digest`, the one form Quader answers for a stored file, and never checked against the fill.
**Applied in the spec:** R-GENERIC-013.

### Q-GENERIC-51 · The question of a name follows the redirect to another host for the digest

Status: **Decided by the development agent** on 2026-12-15 (the sweep plan, H-3600) — selected from the options below; it stands until
the owner objects. Built (SW-21).

Context: the question of a name stops at the redirect that leaves the upstream's origin
([Q-ARCH-1176](../architecture.md#q-arch-1176--a-format-may-keep-a-redirect-within-the-upstreams-origin-as-a-document)), so where a release
host redirects its files to an object store, the digest that store states was never read (H-3600). The `GET` of the same file follows
that redirect already (R-REPO-039) [V].

| Option | For | Against |
|---|---|---|
| (a) The engine follows the redirect once more, as the `GET` would, with no credential, and hands the format that answer (chosen) | The format reads the digest as before; the hop limit, `https` to `http` and the egress rules are the client's own; a refused or failed hop leaves the redirect the answer | One more request to the other host per question of a name, a `GET`'s question of a name that moves included |
| (b) The handler's `HEAD` reads the digest from the engine's `HEAD` of the file, which follows every redirect | No request more | The engine forwards no digest header for any format (Q-GENERIC-50 (b), (c)) |
| (c) Keep the gap | Nothing changes | A client that checks before it downloads gets no digest from such an upstream |

**Choice:** (a). The follow carries no credential, custom header or client certificate, also where `forwardAuthOnRedirect` would send
them: it reads a statement Quader never trusts (Q-GENERIC-50 (d)), and a signed address needs none. It is a hop of the question's
exchange, not a fetch: it neither fails the question nor moves the circuit. **Applied in the spec:** R-GENERIC-013, R-GENERIC-021,
[architecture.md](../architecture.md) R-ARCH-008 (`RedirectNamer`).

### Q-GENERIC-52 · A latest-version lookup makes at most 100 listings

Status: **Decided by the development agent** on 2026-12-24 (package SRL-SLOWREADS-1) — selected from the options below; it stands until
the owner objects. Built: `lister` of [generic_latest.go](../../../internal/api/v1/generic_latest.go). Test:
`TestR_GENERIC_012_ALookupMakesAtMostAHundredListings`.

Context: the lookup of Q-GENERIC-49 read every page of a module's version folders and then listed each folder until one held a file of the
module. A deployer could prepare thousands of folders without one, and every lookup of any reader then listed until
`api.handler_timeout` [V].

| Option | For | Against |
|---|---|---|
| (a) One budget of 100 listings, pages of 1,000 entries, for the whole lookup: the pages of the version folders and of the folders it tries (chosen) | One counter bounds the request, the paging of the names included; no table, no setting; a module of thousands of versions with the file in the newest needs a dozen | A module whose newest folders hold no file of it answers `404` although an older version exists; the answer says why |
| (b) Only the 100 newest folders are tried | The same for the folders tried | Paging the names still grows with their number |
| (c) A row per module's latest version, kept at every deploy | One query | Declined in Q-GENERIC-49 (b); a row cannot follow the caller's reads |
| (d) Document the cost | No code | The bound is a few lines |

**Choice:** (a). The spent budget is `404 not_found` with its own sentence, no new code. A listing that meets entries the caller may not
read reads up to 100,000 rows for its page, as every listing does. **Applied in the spec:** R-GENERIC-012, Q-GENERIC-49.

### Q-GENERIC-53 · A path has at most 2,048 bytes, and every key holds it

Status: **Decided by the development agent** on 2026-12-24 (SRF-LONGPATH-1) — selected from the options below; it stands until the
owner objects. Built: `repository.MaxPathBytes` of [path.go](../../../internal/repository/path.go), migration
[00364_path_bound](../../../internal/meta/postgres/migrations/00364_path_bound.sql).

Context: an index row of PostgreSQL holds 2,704 bytes. `items_children` held a folder's path twice, so an upload at a path of 1,341
bytes that does not compress (random names, Chinese text) answered `500`, while the documented bound was 4,096. Every other key with a
path in it gives up between 2,676 and 2,685 bytes. Measured on PostgreSQL 18.7 with 72 paths per key.

| Option | For | Against |
|---|---|---|
| (a) 2,048 bytes; the children indexes hold the name in place of the path (chosen) | Every path within the bound fits every key, with about 630 bytes left for what stands beside it; three statements change; the children index is smaller (101 MB against 123 MB at 1,011,300 rows) | A path of 2,049 to 4,096 bytes that compresses was stored and is refused now |
| (b) 4,096 bytes, every path table keyed by a SHA-256 with a second index over a prefix | No path is refused that was allowed | About 175 statements name the hash or the prefix, and one that is forgotten scans the table; the table grows by a third |
| (c) 1,340 bytes, the schema as it was | No migration | An index that stores the folder twice sets the bound; Hugging Face's own path rule no longer fits |
| (d) The children indexes repaired, 4,096 in the rule, a refusal where an index gives up | Nothing documented changes | Whether a path is taken depends on how well it compresses, which no client can check before |
| (e) 2,560 bytes | 512 bytes more | About 120 bytes left beside a path in a key, of which one key uses 45 |
| (f) Folders as rows of their own, an item keyed by its folder's ID and its name | No index bounds a path | Rewrites nearly every statement on the largest table; a subtree becomes a recursive read |

**Choice:** (a). The question was which bound to make true, not whether to lower one that worked. The longest real path of about 7.3
million measured (Debian packages, Go modules, source trees, an npm tree, models) has 304 bytes. The bound holds for every format, since
all store their files in `items`, and for every request path below a repository (R-ARCH-005). **Applied in the spec:** R-GENERIC-002,
[storage.md](../storage.md) R-STOR-003 and R-STOR-017, [architecture.md](../architecture.md) R-ARCH-005 and R-ARCH-010,
[api-and-ui.md](../api-and-ui.md) R-API-004.

### Q-GENERIC-3800 · A stored file follows the upstream's, once per period, when it is read

Status: **Decided by the development agent** on 2026-12-26 — selected from the options below; it stands until the owner objects.

Context: under Q-GENERIC-23 a file the upstream overwrites in place (a nightly build, a `stable.txt`, a release file uploaded again) was
served as first fetched until someone deleted the cached copy, and nobody was told. A path of a generic repository is no version: a
holder of `overwrite` replaces a local one, and no client keeps a lock file over `/files/`. The owner chose the upstream's present state
twice (Q-GENERIC-42; [hex.md](hex.md) Q-HEX-74).

| Which files are asked about again | For | Against |
|---|---|---|
| (a) Every stored file, once per period, when it is read; one switch turns it off (chosen) | Works without a setting; a path nobody reads costs nothing, a read one at most one small request per period for all replicas and callers | A file the upstream replaces reaches the readers within the period, as it would without Quader |
| (b) Patterns an administrator writes | No request for what is not named | The default stays stale until someone finds an expert's setting |
| (c) A default list of patterns | No act for the paths it guesses | A guess over arbitrary servers |
| (d) The upstream's `Cache-Control` | The publisher's word | R-REPO-027 ignores it on purpose; most file servers send none |

| How it is asked and taken | For | Against |
|---|---|---|
| (a) The question of the path's name, and the removal in its fill, as Hex does (chosen) | The metadata path's period, collapse, offline rules, budget and invalidation; the engine stays as it is; compared is the answer whose body was stored | Between the removal and the new fetch the path is a miss, and a fetch that fails leaves it one; a validator that changes without the content costs a transfer |
| (b) A conditional `GET` of the artifact in the engine | One request; the old file stays until the new one is stored | An artifact's entry that takes another digest, for every format |
| (c) A `HEAD` before every first fetch | A baseline from the same request | Twice the upstream requests of every first fetch |

| Where "due" is decided | For | Against |
|---|---|---|
| (a) A bounded memory per replica (chosen) | A read that is not due costs no statement; a question that keeps failing is asked once per `cache.notFoundTtlSeconds` | A replica notices an invalidation when its note ends, after five minutes at the latest |
| (b) Facts read with the item, as npm's | The database's truth at every read | A migration of the item lookup, and nothing bounds a failing question |
| (c) One more statement at every read | Simplest | R-ARCH-027's database budget |

**Choice:** (a) in each. The checksum and signature files beside a replaced file go with it: what was stated about the old file is not
served beside the new one. **Applied in the spec:** R-GENERIC-009's members, R-GENERIC-021, R-GENERIC-025, Q-GENERIC-23, H-3231;
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-041 and R-REPO-045; [architecture.md](../architecture.md) R-ARCH-008
(ADR-920).

### Q-GENERIC-3801 · A gate asks for the signature files beside a file

Status: **Decided by the development agent** on 2026-12-26 — selected from the options below; it stands until the owner objects.

Context: a signature gate judges a remote's file by the signature files the remote holds beside it, and the remote held one only once a
client had asked for it. So the first request for a signed file was refused as unsigned.

| Option | For | Against |
|---|---|---|
| (a) The gate asks for the fetch where nothing passes the file and its upstream was not asked (chosen) | Covers the remote's own gate, the gate of a virtual repository over it, a gate switched on later and a file the upstream replaced; no request where no gate judges | The first judged download waits for five small requests |
| (b) At the fill, where the remote's own gate is on | The answer exists before the first read | Misses a virtual repository's gate and every file stored before; needs a data port and a hook of the format |
| (c) At every fill | The badge is right without a client | Five requests per stored file at an arbitrary host, nearly all `404` (Q-GENERIC-35) |

**Choice:** (a). The gate asks again when it would refuse the file and the last fetch is older than `signatures.remote.refresh_after`
(24 h), or failed an hour ago: a signature the upstream adds, or that the cleanup of unused files removed, is found again without a client.
An object store answers `403` for a name it does not have, so a refusal of a signature's name counts as none. **Applied in the spec:**
R-GENERIC-023, Q-GENERIC-35, H-3233; [signatures.md](../signatures.md) R-SIG-026 and R-SIG-067; [architecture.md](../architecture.md)
R-ARCH-008 (ADR-921).

### Q-GENERIC-11750 · The Flutter SDK's downloads are a preset of the generic remote, whose own setup has the line

Status: **Decided by the development agent** on 2026-12-28 — selected from the options below; it stands until the owner objects.

Context: `flutter` downloads its engine, the Dart SDK and its tools from the address in `FLUTTER_STORAGE_BASE_URL`, by default
`https://storage.googleapis.com`. They are plain files, no pub packages, so a developer who reaches Quader alone had `PUB_HOSTED_URL` and
no source for them.

| What serves them | For | Against |
|---|---|---|
| (a) A generic remote with the preset `flutter-sdk` at `https://storage.googleapis.com/` (chosen) | The remote as it is: files stored once, followed and served by path; one click, one well-known repository | The address is the whole of Google's object storage, so the preset brings delivery rules (Q-GENERIC-31150) |
| (b) The same at the folder `flutter_infra_release/` | The remote reaches Flutter's files alone | The SDK appends that folder's name itself, and reads a second one beside it: no line would fit |
| (c) Routes of the pub format | One repository for packages and SDK | A second protocol in a format that has nothing to do with it |

| Where the line stands | For | Against |
|---|---|---|
| (a) In the client setup of the generic remote whose upstream is the preset's, in the shell of each client (chosen) | It names the repository's real address and stands only where it works | A Flutter developer opens the pub repository first: its guide says where the line is |
| (b) In the pub repository's setup for `flutter` | The page that developer opens | A pub repository knows no address of a generic one; the line of `upstream/flutter-sdk` fails while that is switched off, as conda's did ([conda.md](conda.md) Q-CONDA-73) |
| (c) A client `flutter` of the generic format | A tab of its own | Offered at every generic repository, whose files have nothing to do with Flutter |

It also stands for a remote with a delivery rule for `flutter_infra_release/`, and for a virtual repository with a member of either kind
that the reader may read ([Q-GENERIC-41860](#q-generic-41860--a-delivery-rule-or-a-readable-member-says-that-a-repository-serves-the-flutter-sdk)).

**Choice:** (a) in both. A repository that asks for a token gets no line: the SDK sends none. **Applied in the spec:** R-GENERIC-001,
R-GENERIC-026, R-GENERIC-031, H-5186; [pub.md](pub.md) R-PUB-025; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-062's
row.

### Q-GENERIC-21220 · The ending of a checksum file is not counted into the bounds of a path

Status: **Decided by the development agent** on 2026-12-30 (package SRF-CHECKSUMNAME-1) — selected from the options below; it stands until
the owner objects. **Built:** `CleanPath` of [path.go](../../../internal/repository/path.go), `Parse` of
[layout.go](../../../internal/formats/maven2/layout/layout.go), `checksumFile` of
[checksum.go](../../../internal/formats/generic/checksum.go). Tests: `TestR_GENERIC_002_AChecksumFilesEndingIsNotCounted`,
`TestR_MVN_003_AFileAtTheLongestNameHasItsChecksumFiles`, `TestR_GENERIC_025_TheChecksumFileOfTheLongestNameIsQuaders`.

Context: a file whose name has the full 255 bytes was stored, and each of its checksum files answered `400 invalid_path`: the path of a
request was measured with the ending. Maven asks for the checksum of every file it downloads and sends one with every file it deploys.

| Option | For | Against |
|---|---|---|
| (a) A request's path is measured without the ending; the path of a stored file with it (chosen) | Every stored file has its checksum files; nothing gets a longer name than before | Two measures of one path |
| (b) A file's name may have 248 bytes at most | One measure | Refuses files that are stored today |
| (c) 262 bytes for every segment | One measure | The longest file has no checksum files again |

**Choice:** (a). Nothing is stored at a path that is clean only without the ending: the item store measures every path it writes in
full, so no name needs more room in a table than before, and an upload of such a file is refused before its body is read. A remote
asks its upstream for no checksum file it could not store: Quader's own digest of the stored file answers. **Applied in the spec:**
R-GENERIC-002, R-GENERIC-025; [maven.md](maven.md) R-MVN-003.

### Q-GENERIC-31150 · The preset of the Flutter SDK's downloads allows the SDK's folders alone

Status: **Decided by the development agent** on 2026-12-29 (package SRF-FLUTTERRULES-1) — selected from the options below; it stands until the
owner objects.

Context: the preset's address is the root of a storage that holds the public files of many others (Q-GENERIC-11750), and the SDK reads two
folders below it.

| Option | For | Against |
|---|---|---|
| (a) The preset brings the mode **Only what is allowed** and a rule per folder, as values in the form and at the well-known repository (chosen) | A choice named for Flutter delivers Flutter, and nobody has to know the folders | A folder a later SDK adds is refused until someone adds a rule |
| (b) The preset stays an address | Nothing can be missing | More than the name says, in the network the choice is made for |
| (c) A paragraph in the guide | Cheap | Protects who reads it |

| Question | Rule | Why |
|---|---|---|
| When the values apply | The create's `remote.url` equals the preset's address, compared as it is stored, not its host alone | The host holds every bucket: a remote of `https://storage.googleapis.com/my-bucket/` gets none of Flutter's folders |
| A create that names the mode or `allowSections` | The preset adds neither | A request that says something about the delivery is taken at its word; `onlyAllowed` alone is a remote that delivers nothing yet |
| A later change of the URL to the preset's | Adds nothing | The rules are the administrator's after the create, and a save of the connection does not change what is delivered |
| The well-known repository | Its creation writes mode and rules once | They are an administrator's (R-REPO-069) |
| A segment before the folder, which only a build of the engine uses | Refused until a rule allows it | Its name is not fixed, and a rule for any name would let in every bucket that holds a folder of that name |
| The preset `github` | Brings no rules | Its releases stand below no fixed folder (Q-GENERIC-41) |

**Choice:** (a). **Applied in the spec:** R-GENERIC-026, H-5186; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-062,
R-REPO-024, R-REPO-069; [remote-curation.md](../remote-curation.md) R-CUR-005, R-CUR-006; [api-and-ui.md](../api-and-ui.md) R-UI-021,
Q-UI-114460.

### Q-GENERIC-42390 · A gate asks for the signatures of a file at any path

Status: **Decided by the development agent** on 2026-12-31 (package SRF-SIGFETCHLONGPATH-1) — selected from the options below; it stands
until the owner objects.

Context: the target of the job `signature-fetch` holds the path of the file and its digest (Q-GENERIC-3801), and a path has up to 2,048
bytes (Q-GENERIC-53).

| Option | For | Against |
|---|---|---|
| (a) A target has at most 2,120 bytes: a path, `@sha256:` and 64 hex digits (chosen) | Every file a repository holds is judged by the signatures its upstream has; the indexes hold a target of that length | A path and a digest are the most a target can name |
| (b) The target names the file by the digest of its path | Short keys | The job needs the path from another table, and the row no longer says what is fetched |
| (c) A shorter bound, and a file beyond it is refused | No migration | A signed file is refused for the length of its name |

**Choice:** (a). What the queue still leaves out, a target above its bound that no format makes, is logged at `WARN` with the repository's
number, the format and the length, not with the target. A signature's name that no repository could store (longer than a path, or with a
segment longer than a segment may be) is not asked for; where that leaves no name, the run ends as one that found nothing. **Applied in the
spec:** R-GENERIC-023, H-3233; [signatures.md](../signatures.md) R-SIG-067.

### Q-GENERIC-41830 · An upstream that takes no `HEAD` is asked with a `GET` whose body is not read

Status: **Decided by the development agent** on 2026-12-31 (package SRF-GENERICHEADREDIRECT-1) — selected from the options below; it stands
until the owner objects. **Built:** `fetcher.ask` of [question.go](../../../internal/proxy/question.go).

Context: the question of a name is a `HEAD` (Q-GENERIC-42), and an upstream may take none.

| Option | For | Against |
|---|---|---|
| (a) A `405` or `501` to the `HEAD` repeats the question once as a `GET` of the same fetch, whose body is closed unread (chosen) | The name comes from the same place; the egress rules, the credential, the pace and the caller's budget are those of every exchange | One request more, and an answer the upstream starts to send in vain |
| (b) The name is read from the answer of the file's first `GET` | No request more | An artifact's fetch would store a document: a second way to write a name |
| (c) Any other status is repeated as well | More upstreams | A `403` or `404` says something of the file |

```mermaid
flowchart LR
  H["HEAD x"] -- "2xx, 3xx" --> N["the name"]
  H -- "405, 501" --> G["GET x, the body closed unread"]
  G -- "2xx, 3xx" --> N
  G -- "2xx, 3xx" --> M["the replica starts with the GET<br/>for cache.metadataTtlSeconds"]
```

**Choice:** (a). The replica remembers it per repository and address of its upstream, in memory, so a change of the URL asks with a `HEAD`
again; a path that answers neither method says nothing of the others. A `GET`'s redirect to another origin is then followed once with a
`HEAD`, without a credential, as after a `HEAD` (Q-GENERIC-51). A stored file is compared with its upstream by the same question
(Q-GENERIC-3800), and a client's `HEAD` of a file that is not stored is repeated the same way, for every format
([Q-REPO-233810](../repositories-and-proxy.md#q-repo-233810--a-head-of-a-file-is-answered-where-the-upstream-takes-none)). **Applied in the spec:** R-GENERIC-021, [architecture.md](../architecture.md) R-ARCH-008 (`RedirectNamer`).

### Q-GENERIC-41840 · The handler tells the host of a download it refuses itself

Status: **Decided by the development agent** on 2026-12-31 (package SRF-GENERIC502ROW-1) — selected from the options below; it stands until
the owner objects. **Built:** `serveFile` of [routes.go](../../../internal/formats/generic/routes.go), `Engine.DownloadRefused` of
[failure.go](../../../internal/proxy/failure.go).

Context: the engine lists a client's fetch that failed (R-CUR-011). The two refusals of a name that moves (R-GENERIC-021) are the handler's:
each exchange before them succeeded.

| Option | For | Against |
|---|---|---|
| (a) A method of the remote's port, `RemoteFetcher.DownloadRefused`, records the refusal through the recorder of a failed fetch (chosen) | One recorder, with its exceptions and its one write per file, replica and minute; any format can call it | The contract grows by one method |
| (b) The engine follows names itself | No method | The engine learns what a path's name is, for one format (Q-ARCH-1176) |
| (c) The last exchange is marked failed | No method | The upstream answered it well, and the row would say otherwise |

**Choice:** (a). `serveFile` calls it at one place, with the path the client asked for. An addition, so `ContractVersion` stays 43
(R-ARCH-025). **Applied in the spec:** R-GENERIC-021; [api-and-ui.md](../api-and-ui.md) R-UI-299; [architecture.md](../architecture.md)
R-ARCH-008.

### Q-GENERIC-41860 · A delivery rule or a readable member says that a repository serves the Flutter SDK

Status: **Decided by the development agent** on 2026-12-31 (package SRF-GENERICGUIDEKEEP-1) — selected from the options below; it stands
until the owner objects. **Built:** `servesFlutter` of [setup.go](../../../internal/formats/generic/setup.go), `setupMembers` of
[setup_facts.go](../../../internal/api/v1/setup_facts.go).

Context: a remote of another server with the SDK's files and a virtual repository over one serve the same downloads as a remote of the preset
(Q-GENERIC-11750).

| What says so | For | Against |
|---|---|---|
| (a) A delivery rule that allows a section of `flutter_infra_release/`; for a virtual repository a member of either kind that the reader may read (chosen) | Whoever manages the remote says it, before the first download, and no request is sent | A remote without rules shows no line |
| (b) A list of known addresses | No rule needed | Has to be kept, and names hosts |
| (c) A stored file below that folder | Nothing to set | The line is needed before the first download |

**Choice:** (a). `formats.SetupRepo` has the allowed sections and the readable members of the repository's format (`Allowed`, `Members`), both
from the replica's snapshot; an addition, so `ContractVersion` stays 42 (R-ARCH-025). A setup says nothing of a member the reader may not
read (R-AUTHZ-009). The line stands only where the addressed repository asks for no token: a virtual repository while it and every member are public
(R-AUTHZ-009 rule 6).
**Applied in the spec:** R-GENERIC-031.

## What this does not cover

### H-131 · Generic content is served as stored, to whoever can read it

Component: raw file serving of generic repositories (R-GENERIC-005). Subject: the confidentiality
and the integrity of stored content. Live with the MVP. A generic repository neither scans nor
validates what it stores; content headers (R-ARCH-007) keep a browser from running uploaded
content as part of Quader's origin, but a downloaded installer or archive is exactly as trustworthy
as its uploader. Grant `deploy` and `overwrite` only to the accounts that publish, and use the
digests of the item information to verify downloads out of band. What makes it real: a write grant
on a repository that other builds consume.

### H-2193 · The PowerShell snippets are proven by their quoting, wget's by one run

Component: the snippets of wget and PowerShell (R-GENERIC-017). The unit tests run curl's and wget's lines through a POSIX shell with
the clients replaced by functions that print their arguments (and wget's configuration file, its mode and that it is gone afterwards,
Q-GENERIC-13), and check PowerShell's quoting as text. GNU wget was run once on 2026-11-27, a measurement and no test: wget 1.25.0 on
macOS against a local Quader (an upload with a token, a download and its check with a token and anonymously, curl's the same), and
wget 1.21.2, 1.21.4 and 1.25.0 on Linux under sh, bash, dash and zsh against an echo server; that run found Q-GENERIC-13's failure. No
test runs PowerShell (`Invoke-WebRequest -InFile`, the form type of a `PUT`), and wget's run is not repeated. No e2e leg is added for
them (CLAUDE.md, "a format adds a constant").

### H-3231 · A generic remote can serve a file its upstream has replaced

Component: the generic remote's cache (R-GENERIC-021, Q-GENERIC-3800). Subject: a client of a path whose content the upstream changes in
place. A stored file is compared with the upstream's once per `cache.metadataTtlSeconds`, so it can be one period old. Beyond that:

| Case | What is served |
|---|---|
| The upstream states no digest, length, date or tag that differs or that the stored file has too | the first copy, until someone deletes it |
| A file that lists others (`SHA256SUMS`) and the files it lists | each is asked about by its own period, so for up to one period they can disagree |
| A signature made again for unchanged bytes | the old signature, until its own validators change |
| `generic.followChanges` is off | the first copy, until someone deletes it |
| The upstream does not answer | the stored file, as long as that lasts |

### H-3232 · A generic virtual repository serves a member's file that the member's own virtual repository would keep away

Component: the generic virtual's tiers (R-GENERIC-027, Q-GENERIC-33; `routeAnyFormat` of
[routing.go](../../../internal/repository/routing.go)). Subject: a file cached by a remote of another format under a
package name that a `members` claim or a pin rule of that format's virtual repository routes to another member (R-REPO-023), for
instance a public `@acme/util` an npm remote cached before `@acme/*` was claimed. Live since GN-2. A claim and a pin rule are
the configuration of a virtual repository of their format, so they do not act in a generic one; a `global` claim acts at the remote itself
and holds. What makes it real: a generic virtual repository over a remote of a format with claims, and a client that fetches the
package's file by its path from the generic address.

### H-3233 · A generic remote's file shows no signature until a client fetched the file beside it

Component: the signatures of the generic format (R-GENERIC-023, Q-GENERIC-35, [signatures.md](../signatures.md) R-SIG-032). Subject:
the badge of a fetched file that no signature gate judges. Live since GN-1. Quader detects a signature file when it stores it, and stores
it only when a client asks for it or a gate does (Q-GENERIC-3801); until then the file counts as unsigned. What makes it real: a generic
remote without a gate, whose badge someone reads as the publisher's word.

### H-5186 · A remote at the Flutter SDK's address without the preset's rules can fetch any public file of Google's object storage

Component: the preset `flutter-sdk` (R-GENERIC-026, Q-GENERIC-31150). Subject: whoever reads the repository. Live for a remote whose mode is
**Everything except what is blocked**, and one whose URL was changed to the storage's address after its creation: a later write brings no
rule. The SDK's paths start with the name of a storage bucket, so the upstream is the storage's root, and a path that names another public
bucket is then fetched, stored and served too. What makes it real: such a remote in a network where Quader is the only way out and that way
is meant for Flutter alone. What would end it: the mode **Only what is allowed** with a rule for each folder, which a remote created from
the preset has.
