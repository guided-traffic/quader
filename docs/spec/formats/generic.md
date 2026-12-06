# Generic format

Status: the local class is built (milestone M1: R-GENERIC-001 to R-GENERIC-008, R-GENERIC-016 to R-GENERIC-018, and the checksum files of R-GENERIC-019; the format registers the class
`local` alone, [generic.go](../../../internal/formats/generic/generic.go)). Not built: the remote class (R-GENERIC-009) and the virtual
class (R-GENERIC-010); of R-GENERIC-011, the copy and move of items (the management API has no item copy or move operation), while its
first rule, that a generic repository refuses nothing on format grounds, is R-GENERIC-004's and built; R-GENERIC-012, which waits for a
second layout and until then has only the value `generic`; R-GENERIC-013, which needs the remote class; and the search by pattern and
property, the copy, move and delete by pattern of R-GENERIC-015. R-GENERIC-014 asks for nothing beyond the local class's `PUT` and `GET`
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
  are implemented (R-ARCH-008: `Classes` is the single source of truth), so a create of a remote or
  virtual generic repository answers 422 `unsupported_class` until the P1 requirements ship.

## The local class

### R-GENERIC-001 · The generic format and its descriptor
Priority: **MVP** · Covers: PKG-GENERIC-001

- The format name is `generic`. It is registered in the format catalog (R-REPO-003) with this
  descriptor; `GET /api/v1/formats` returns it:

| Field | Value | Meaning |
|---|---|---|
| `name` | `generic` | Format ID (the shape of a project key, `^[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$` with 2 to 32 characters) |
| `classes` | `["local"]`; `["local","remote","virtual"]` once R-GENERIC-009 and R-GENERIC-010 ship | Classes the implementation accepts |
| `layout` | `generic` | The flat layout (R-GENERIC-003) |
| `protocolBasePath` | `/files/{project}/{key}/` | The format has no protocol of its own; the raw file URL is the protocol |
| `upstreamPresets` | `[]` | A generic remote repository names its upstream explicitly (R-GENERIC-009, R-REPO-062) |
| `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds` | `null`, `1800` | The format has no metadata documents, so no metadata period; only the not-found period (used by the P1 remote class) has a default |
| `patternSubject` | `path` | Include and exclude patterns are path patterns (R-GENERIC-007) |
| `priorityMembers`, `pinsAndClaims`, `caps` | `false` | No package names, so nothing for these mechanisms to act on |
| `clients` | `[{"id":"curl","displayName":"curl"}]` | The client of the setup snippets and the guide (R-GENERIC-016, Q-GENERIC-8) |

- A generic repository accepts any file at any path. It does not parse the file, compute package
  metadata, maintain an index or answer a format-specific client protocol. A client of a specific
  format (npm, NuGet, …) needs a repository of that format.
- A file in a generic repository is an *item* with digests and a media type, never a *package*:
  it creates no package or version row and does not appear in the package view
  ([storage.md](../storage.md) R-STOR-003, R-STOR-016 `package` is `null`).
- The format has no format-specific settings: the configuration document has no `generic` member,
  and one that is sent answers 400 `invalid_document` like any unknown member (R-REPO-008).
- Typical uses: installers, archives, documents, media, build outputs, and content of formats Quader
  does not support natively.

Acceptance criteria:

- `curl -s https://quader.example.com/api/v1/formats` lists `generic` with the field values above.
- `POST /api/v1/projects/web/repositories` with `{"key":"generic-local","class":"local","format":"generic"}`
  returns 201; a body with a `generic` member returns 400 `invalid_document`; the same create with
  `"class":"remote"` returns 422 `unsupported_class` until R-GENERIC-009 ships.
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
- Further limits of the generic format: a canonical path is at most 4096 bytes and a segment at most
  255 bytes, both counted in UTF-8; longer values answer 400 `invalid_path`. The bytes must be
  valid UTF-8. Paths are compared byte for byte: case matters, and Unicode is not normalised, so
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
  create that names another layout answers 422 `unsupported_layout`.
- For every `/files/` request on a generic repository the format produces the request descriptor of
  R-REPO-003 from the method and the canonical path:

| Method and path | Request kind | Package name, version |
|---|---|---|
| `GET`, `HEAD` on a path without a trailing `/` | `artifact` | none |
| `GET`, `HEAD` on a path with a trailing `/`, or on the repository root | `other` (the directory index of R-STOR-017, rendered by Quader) | none |
| `PUT`, `DELETE` and every other method that changes state | `write` | none |

- A generic repository has no metadata documents, so no path is `metadata`: the rule that an
  unclassifiable path counts as `metadata` (R-REPO-003) never applies, and no cached document
  expires. Every stored file is immutable content that is served exactly as stored.
- The descriptor carries neither a package name nor a routing name, so the patterns, claims and
  pin rules that act on names never act on a generic repository, and the request counts as
  package-less for include and exclude patterns, which a generic repository evaluates on the path
  instead (R-GENERIC-007).

Acceptance criteria:

- A unit test of the format classifies `GET a/b.bin` as `artifact`, `GET a/` and `GET` of the root
  as `other`, and `PUT a/b.bin` and `DELETE a/b.bin` as `write`, each without a package name.
- `GET /api/v1/projects/web/repositories/generic-local` returns `"layout":"generic"`; a create with
  `"layout":"maven-2"` returns 422 `unsupported_layout`.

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
  one it follows the default deployment target or answers 405 `no_deploy_target` (R-ARCH-014,
  R-GENERIC-010, P1).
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
- The media type is the one recorded at deploy time from `Content-Type`; a deploy without one, or with the type of a form's body,
  records the type the file's name says for a closed list of text types (R-GENERIC-017), and any other file is served as
  `application/octet-stream`. The generic format never derives a type from the content, and never guesses a type a browser renders
  or runs.
- `GET` on a folder returns the directory index (R-STOR-017, P1) and, before it exists, 404; a
  folder is never served as an archive in the MVP.
- Download of a single entry from inside an archive, and of a folder as an archive, are not part of
  the MVP (the catalog entries ART-014 and ART-015 are not specified yet). The format opens no archive it
  stores, so the symbolic links an archive holds are never met (the option of
  [ansible.md](ansible.md#q-ans-91--a-symbolic-link-that-stays-inside-a-collection-is-admitted-and-never-followed)
  Q-ANS-91 is not needed); the entry download, when it is specified, decides its own rule.
- The client's parallel multi-part download relies on `Range` on every generic download path, which
  R-STOR-012 guarantees on every replica; it holds for files served from a remote repository's cache
  as well (R-GENERIC-009).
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
| `priorityMember` | no | answers 422 `not_applicable` when `true` (no priority members for a format without package names) |
| `local.packageOwnership`, `local.ownershipDomain`, `local.autoClaim` | no | 422 `not_applicable`: ownership and claims act on package names, and a generic item has none (R-AUTHZ-018) |
| `storage` | yes | owned by [storage.md](../storage.md) |
| `remote`, `virtual` | no | 422 `not_applicable` on a local repository |

A repository created without these members reads back without them; no default is stored for a
member that does not apply.

Acceptance criteria:

- A create of a generic local repository with `"local":{"packageOwnership":"enforce"}` returns 422
  `not_applicable` at `/local/packageOwnership`.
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
- The conformance kit runs check 8 over the generic format (`TestR_ARCH_010_Conformance`); every code of the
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
  `Content-Type`, or with the type of a form's body (`application/x-www-form-urlencoded`, which wget and PowerShell send for a body
  they were not given a type for), records the type its name says, compared without case: `.md` and `.markdown` as `text/markdown`,
  `.txt` and `.log` as `text/plain`, `.json` as `application/json`, `.yaml` and `.yml` as `application/yaml`, `.toml` as
  `application/toml`, `.csv` as `text/csv`. Any other name records none and is served as `application/octet-stream`. A deployed type
  wins. The list is closed and holds no type a browser renders as a document or runs (HTML, SVG, XML, JavaScript, CSS, PDF, images);
  it lives in one place, `guessMediaType` of [guess.go](../../../internal/api/rawfiles/guess.go). Whatever the type, a file is served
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

- **One rule** in the decision point: on an unlisted repository a level reads an artifact and the repository itself, never a listing
  (`authz.Coordinate.Listing`), a metadata read of a path or a package, or a search. The refusal is `deny.unlisted`, a `404` whatever
  `hideExistence` says, never a challenge. Grants, project roles and capabilities read everything as on any repository. The shape of a
  level reader is partial, so a Bastion asks for every read (R-BAS-012), and the catalogue leaves the repository out
  ([Q-GENERIC-18](#q-generic-18--the-repository-stays-visible-at-the-main-installation-and-a-bastions-catalogue-leaves-it-out)).
- **The same cost.** A folder without its slash and a missing path both take the file's decision, one lookup and one question to the
  decision point in memory (`mayList`), so a missing path and a refused one cost the same statements. A level reader's such `404`
  counts toward `refusedPerHour` ([Q-GENERIC-17](#q-generic-17--a-level-readers-path-that-is-no-file-is-a-refused-request)).
- **Where it applies.** The levels `internal` and `public`; on a `private` repository it changes nothing until the level opens again,
  and the setting stays. `true` on a format that does not declare `Unlistable` answers `422 not_applicable` at `/unlisted`.
- **What it does not hide.** The path is the secret: a guessable path is found, and a file is withdrawn only by deleting or moving it,
  which a Bastion may still serve for up to ten minutes
  ([visibility.md H-2483, H-2484](../../security/visibility.md#what-this-does-not-cover)).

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


## Non-conformant content and other formats

### R-GENERIC-009 · Remote generic repository for any HTTP source
Priority: **P1** · Covers: PKG-GENERIC-006

A generic remote repository proxies and caches files from any HTTP(S) location, such as a vendor
download site or a mirror. A request for `/files/<projectKey>/<repoKey>/<path>` is forwarded to
`<upstream URL>/<path>` on a cache miss; the response is stored as an item and served. All common
remote settings and rules of [repositories-and-proxy.md](../repositories-and-proxy.md) apply
(R-REPO-024 to R-REPO-047); the generic format adds:

| Member (`remote.…`) | Meaning | Default (proposed) |
|---|---|---|
| `listRemoteContent` | Let the items API browse the upstream's content, including items not cached yet | `false` |
| `propagateQueryParameters` | Pass the query parameters of the client request on to the upstream | `false` |

- Every file is `artifact` content: a cached file is never refreshed, and there are no metadata
  periods (`metadataTtlSeconds` does not apply and answers 422 `not_applicable`). The negative
  cache (R-REPO-028) applies.
- Search and query-based operations see only items already cached. A client that needs an uncached
  file requests it by URL first.
- The source-absence detection of chained remotes (R-REPO-029 "gone packages") does not apply:
  the format has no package document (`PackageDocumentPath` reports `ok = false`).
- `Range` works on cached files exactly as on local ones (R-GENERIC-005); a fill streams to its own
  client under the rules of R-REPO-041.
- A `HEAD` of a file names that file without fetching it: when the remote class is built it is the format's probe, which starts the
  background download of the file ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-065). Until then the format has no
  class remote and declares no probe; the contract's table pins that (`TestR_REPO_065_EveryFormatDeclaresItsProbes`).

Acceptance criteria:

- With a stub upstream serving `/tools/x.zip`, a first `GET …/files/web/generic-remote/tools/x.zip`
  causes one upstream request and the second causes none.
- `PUT` to `generic-remote` answers 405.

### R-GENERIC-010 · Generic virtual repository
Priority: **P1** · Covers: PKG-GENERIC-008

A generic virtual repository puts several member repositories behind one URL
([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-017 to R-REPO-021).

- Unlike every other format, its members may be of any format: the same-format rule of
  R-REPO-017 does not apply to a generic virtual repository, and the member validation
  (`invalid_member`) accepts local and remote repositories of every format. This is the one
  exception to the format check of virtual membership; the project rule stays: members are repositories of the
  virtual repository's own project, named by bare key (R-REPO-017).
- It keeps no metadata of its own. A request is resolved by walking the effective member list in
  order and serving the first hit (R-REPO-019); no format-specific merging, URL rewriting or
  metadata cache (R-REPO-020) is applied, because the paths of foreign members are served as the
  stored files they are.
- Deploys go to the default deployment target (R-REPO-021): a local repository that is a member.
  Without one, a `PUT` answers 405 `no_deploy_target`.

Acceptance criteria:

- A virtual `generic-all` of project `web` with members `generic-local` and the npm repository `npm-local` of the same project serves
  `…/files/web/generic-all/<path>` for a file in either member, `generic-local` first.
- `PUT …/files/web/generic-all/x.bin` without a default deployment target answers 405
  `no_deploy_target`.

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
  direction, from a generic repository into a format repository, is checked against that format:
  the format's deploy rules decide, and a path that is not a package of that format is refused with
  `not_a_package`.
- The repository selector of the copy and move dialog offers local repositories whose format is
  `generic` or the item's own.

Acceptance criteria:

- Copying an npm tarball from `npm-local` to `generic-local` answers 200 and the copy shows
  `package: null`.
- Copying a text file from `generic-local` to `npm-local` answers 422 `not_a_package`.

### R-GENERIC-012 · Layout-based module identification
Priority: **P1** · Covers: PKG-GENERIC-003

A generic local repository can reference a named layout besides the flat one, for layout-based
maintenance (latest-version lookup, version cleanup) on content that follows it. The layout
decides nothing about storage or resolution; version-oriented functions work only on content that
happens to follow the referenced layout. The layouts and their `layout` setting arrive with the
families that bring them (a Maven 2 layout with the Maven family, R-REPO-006); until then the only
value is `generic` (R-GENERIC-003).

Acceptance criteria:

- With a second layout available, a repository that names it identifies modules and versions in
  its paths; a repository that keeps `generic` identifies none and version-oriented functions
  return nothing for it.

## Workflows on generic content

### R-GENERIC-013 · SHA-256 lookup for uncached items
Priority: **P2** · Covers: PKG-GENERIC-007

A generic remote repository with `remote.upstreamSha256` set retrieves the SHA-256 of an item from
the upstream when the item is not cached and a client asks for its checksum, and serves it. When the
file is downloaded and cached, the repository computes and stores its own digest and serves that
from then on. How the upstream checksum is located (a companion `.sha256` file or a response
header) is part of the setting and is specified when the requirement is scheduled.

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
and refuses "keep the newest N" and the two conditions over a version line (`formats.NoVersionLine`).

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

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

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
hard to explain in the UI.

**Applied in the spec:** R-GENERIC-010.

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

**Applied in the spec:** R-ARCH-005 table, R-GENERIC-001.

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
