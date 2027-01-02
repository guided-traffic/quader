# Conan repositories

Status: specified on 2026-12-19 for the third of the formats of the owner's order of that day (Hugging Face datasets, Dart and Flutter's
pub, Conan). Built so far: the class local, complete with its deletes, the trash can, copy and move, the class remote, which serves
another Conan remote's and is copied from, and the class virtual, which merges them; the recipe's facts, the screens, the client setup
and its guide.
Every requirement names the package of [conan-plan.md](../../projektplan/plans/conan-plan.md) that builds it (`CONAN-<n>`); the plan's table
says what each shared mechanism already offers, and one package changed the platform's contract (Q-ARCH-1403).
Facts marked [V] were read in the code at `f5ad9cc8e` (2026-12-19).

This page specifies how Quader serves C and C++ packages to Conan 2: the format `conan` with the classes `local`, `remote` and `virtual`;
Conan's server API v2, in which a reference (`zlib/1.3.1`) has recipe revisions and each recipe revision has binaries (package IDs) with
package revisions; the login by which the client trades a Quader token for the token it sends; how a revision is uploaded file by file and
becomes complete with its manifest; how a remote reads ConanCenter; how a virtual repository answers "latest" and merges revisions so that
a lockfile's pinned revision is found; the screens, the setup and the tests. Mechanisms shared by all formats are owned by other pages and
only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-019 to R-REPO-023) |
| Remote request path, flights, periods, the negative cache, failures, integrity, presets, probes, the shadowing check, mirrors, a version the upstream no longer offers | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-041, R-REPO-048, R-REPO-051, R-REPO-052, R-REPO-062, R-REPO-065, R-REPO-066, R-REPO-079) |
| Ingestion, items, copy and move, the trash can, quotas, signed download links | [storage.md](../storage.md) (R-STOR-003, R-STOR-007, R-STOR-019, R-STOR-022, R-STOR-023, R-STOR-029, R-STOR-071) |
| Credentials, the 401 challenge, the client authentication matrix | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002, R-AUTH-033, R-AUTH-035) |
| Actions, name patterns, the cache fill, virtual repositories, hidden existence | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009) |
| Deprecation, the dependencies of a version, client setup, guides, suggestions, the connection test | [api-and-ui.md](../api-and-ui.md) (R-API-030, R-API-062, R-API-085, R-API-086, R-UI-049, R-UI-288) |
| Format contract, kit, untrusted input, the route table, rendering from rows | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-012, R-ARCH-028) |
| Endpoint exposure | [endpoints.md](../endpoints.md) (R-EP-012, R-EP-018) |
| Advisories and runtimes | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-003, R-VULN-009, R-VULN-038) |
| The malware gate, signatures and receipt attestations, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-022, R-SIG-044), [bastion.md](../bastion.md) (R-BAS-095) |
| The upstream catalogue | [remote-curation.md](../remote-curation.md) (R-CUR-007) |

Covers: [features/formats/conan.md](../../features/formats/conan.md) (`PKG-CONAN-*`); `PKG-CONAN-004`, `PKG-CONAN-009` and `PKG-CONAN-013`
are deferred ([Deferred](#deferred)).

External references, normative wherever this page does not say otherwise: Conan 2's documentation of
[remotes](https://docs.conan.io/2/reference/commands/remote.html),
[uploading packages](https://docs.conan.io/2/tutorial/conan_repositories/uploading_packages.html),
[revisions](https://docs.conan.io/2/tutorial/versioning/revisions.html),
[lockfiles](https://docs.conan.io/2/tutorial/versioning/lockfiles.html) and
[version ranges](https://docs.conan.io/2/tutorial/versioning/version_ranges.html), and the client's and the reference server's source,
whose routes are the protocol (`conan/internal/rest/rest_routes.py` of [conan-io/conan](https://github.com/conan-io/conan)).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<remote>` | The repository URL, `https://quader.example.com/api/conan/<p>/<r>` *(example)*: what `conan remote add` takes; every route is below it |
| `<p>/<r>` | The project key and the repository key; `conan-local`, `conan-remote`, `conan-all` are example keys of the three classes |
| `<ref>` | A recipe reference as four path segments, `<name>/<version>/<user>/<channel>`, `_` for a missing user and channel: `zlib/1.3.1/_/_`, `hello/1.0.0/acme/stable` |
| `<name>`, `<version>`, `<user>`, `<channel>` | The parts of a reference as Conan writes it, `name/version@user/channel`: `zlib`, `1.3.1`, `acme`, `stable` |
| `<rrev>` | A recipe revision: 32 hexadecimal digits (`cac0f6daea041b0ccf42934163defb20`), or 40 when the recipe was exported in scm mode |
| `<pkgid>` | A package ID: 40 hexadecimal digits, the SHA-1 of the binary's `conaninfo.txt` (`2f813e311fb9c41521c47949c9a19c12f085829b`) |
| `<prev>` | A package revision: 32 hexadecimal digits (`33cfeaccf313173285cfc3fd1d9b0ac4`) |

"A binary" is what Conan calls a package: one `<pkgid>` of a recipe revision with its package revisions. "A version" in Quader's sense
is a reference without its revision (R-CONAN-003).

Tags: [V] read in this repository's code at `f5ad9cc8e`; [V-doc] read on 2026-12-19 in the source of Conan 2.35.0 (the tag `2.35.0` of
conan-io/conan, commit `008987c1a5e4`, 2026-11-30: `conan/internal/rest/{rest_routes,client_routes,rest_client,rest_client_v2,file_uploader,auth_manager,remote_credentials,conan_requester,caching_file_downloader,pkg_sign}.py`,
`conan/internal/model/{manifest,version,version_range,info,conan_file}.py`, `conan/internal/graph/{proxy,graph_binaries,range_resolver}.py`,
`conan/internal/api/{uploader,export}.py`, `conan/internal/api/remotes/localdb.py`, `conan/internal/api/audit/providers.py`,
`conan/api/model/refs.py`, `conan/api/subapi/{remotes,audit}.py`, `conan/internal/paths.py`, `conan/internal/util/dates.py`, and of the
reference server `conans/server/service/v2/{service_v2,search}.py`, `conans/server/rest/controller/v2/{ping,users}.py`); [V-live] one
request to the upstream or the page named, on 2026-12-19; [V-run] Conan 2.35.0 under Python 3.14.11 (pip in `python:3.14-slim`), run on 2026-12-19
against the reference server conan_server 2.35.0 behind a proxy that logged every request, and against a stand-in that answered as this
page specifies; [I] inferred, proven by the test the requirement names. The rows of package CONAN-2 carry its tags of 2026-12-20: [V-live]
one request to ConanCenter; [V-run] Conan 2.35.0 under Python 3.14 (`conan create` and the client's own upload step without a server,
`internal/formats/conan/archive/testdata/README.md`).

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| The first request to a remote is `GET <remote>/v1/ping`; the client reads only `revisions` and `checksum_deploy` of the header `X-Conan-Server-Capabilities` and refuses a remote without `revisions`; a `200` without the header is "not a valid Conan remote"; a `401` or `403` without it is an authentication error, after which the client logs in | [V-doc] `rest_client.py`; [V-run] | R-CONAN-007, R-CONAN-009 |
| The routes: `v1/ping`; `v2/users/authenticate`, `v2/users/check_credentials`; `v2/conans/search?q=<pattern>`; below `v2/conans/<ref>/`: `latest`, `revisions`, `search`, `revisions/<rrev>` (`DELETE`), `revisions/<rrev>/files[/<path>]`, `revisions/<rrev>/search`, `revisions/<rrev>/packages` (`DELETE`), `revisions/<rrev>/packages/<pkgid>/latest`, `…/packages/<pkgid>/revisions[/<prev>]`, `…/revisions/<prev>/files[/<path>]`; no route asks for one revision by itself: a pinned revision is found in the `revisions` list | [V-doc] `rest_routes.py`, `client_routes.py`, `rest_client_v2.py` | R-CONAN-002, R-CONAN-021 |
| A JSON answer must carry `Content-Type: application/json`, optionally with `; charset=utf-8`; any other type is "Response from remote is not json" | [V-doc] `rest_client_v2.py` | R-CONAN-006 |
| `GET v2/users/authenticate` with Basic credentials answers the token as plain text, which the client stores with the user name in `$CONAN_HOME/.conan.db` (SQLite, unencrypted) and sends as `Authorization: Bearer <token>` from then on; a `401` is "Wrong user or password"; another failure or an HTML body is "Invalid server response, check remote URL and try again"; there is no refresh: a later `401` makes the client log in again | [V-doc] `rest_client_v2.authenticate`, `localdb.py`, `auth_manager.py`; [V-run] | R-CONAN-008 |
| The credentials of a login come, in this order, from an `auth_remote` plugin, `credentials.json`, the environment (`CONAN_LOGIN_USERNAME_<REMOTE>` and `CONAN_PASSWORD_<REMOTE>`, the remote's name in upper case with `-` written `_`, else `CONAN_LOGIN_USERNAME` and `CONAN_PASSWORD`) or an interactive prompt; with `core:non_interactive=True` the client stops with "Conan interactive mode disabled"; three tries | [V-doc] `remote_credentials.py`, `auth_manager.py`, `remotes.py`; [V-run] | R-CONAN-008, R-CONAN-025 |
| `check_credentials` answers the user's name; a `401` makes the client log in; `conan remote auth` warns that a remote "accepted anonymous access" when it answers `200` to a caller without a token; `conan remote auth --force` without a stored token sends `Bearer unset` to a remote whose `ping` needs no login; a remote marked `--force-auth` without one logs in at once and sends no placeholder | [V-doc] `rest_client_v2.check_credentials`, `remotes.py`; the forced cases [V] by a run of Conan 2.35.0 (2026-12-24) | R-CONAN-008, R-CONAN-009 |
| An upload asks the remote's `revisions` of the recipe and of each binary first (`404`: absent, upload it; present: "already in server, skipping"), then `check_credentials`, then `PUT`s the revision's files sorted by name, the manifest after the archives and `conanfile.py`, the `metadata/…` files after the manifest; each `PUT` carries `X-Checksum-Sha1`; a dedup `PUT` with `X-Checksum-Deploy: true` and no body is sent only to a remote that announces `checksum_deploy` | [V-doc] `uploader.py`, `rest_client_v2._upload_files`, `file_uploader.py`; [V-run] | R-CONAN-011, Q-CONAN-4 |
| An upload's `400` is shown as "Error uploading file: <file>, '<body>'" and not retried; `401` and `403` are authentication and permission errors; any other failure (`409`, `413`, `5xx`) is retried `core.upload:retry` times (default 1) after `core.upload:retry_wait` seconds (default 5) and shown as "<status> Client Error: <reason> for url: …" without its body; a failed file does not stop the upload of the next | [V-doc] `file_uploader.py`; [V-run] with `400`, `409` and `413` | R-CONAN-010, Q-CONAN-7 |
| An error body `{"errors": [{"status", "message"}]}` is shown as "<status>: <message>", a text body as it is, an HTML body as the status's reason | [V-doc] `rest_client_v2.py`, `rest_client.py` | R-CONAN-010 |
| A `429` with `Retry-After` is waited for before anything is printed: a login refused during a failed-authentication timeout had not come back after four minutes ([bastion.md](../bastion.md) Q-BAS-603). How often the client retries a wait of 30 s, and what it prints then, is not measured | [V] by a run of Conan 2.35.0 (2026-12-24) | R-CONAN-010, Q-CONAN-20230 |
| `conan install` reads the recipe's `latest`, its `files`, `conanmanifest.txt` and `conanfile.py` (`conan_sources.tgz` only to build from sources), then the binary's `latest`, its `files`, `conanmanifest.txt`, `conaninfo.txt` and `conan_package.tgz`; no download is checked against a digest the server stated | [V-run]; [V-doc] `rest_client_v2.py`, `caching_file_downloader.py` | R-CONAN-006, R-CONAN-023 |
| A lockfile (`conan.lock`, version 0.5) pins each recipe as `name/version#<rrev>%<seconds>.<microseconds>` from the server's `time`; binaries are not pinned; an install from it reads the recipe's `revisions` list in place of `latest` | [V-run] | R-CONAN-024 |
| Without `--update` the first remote, in the client's order, that has a reference serves it; with `--update` the newest revision by time over all remotes; a pinned revision comes from the first remote whose `revisions` list holds it; each binary is looked up in the remotes in order, also in another remote than the recipe's | [V-doc] `proxy.py`, `graph_binaries.py` | R-CONAN-021 |
| A version range is resolved from `v2/conans/search?q=<name>/*` (or `<name>/*@<user>/<channel>`) of the first remote whose answer has a match | [V-doc] `range_resolver.py` | R-CONAN-004, R-CONAN-019 |
| A search pattern is Python's `fnmatch.translate` of the query, matched whole against each prefix of a reference that ends after one of its tokens (`name`, `name/`, `name/version`, `name/version@`, `name/version@user`, `name/version@user/`, `name/version@user/channel`), case-insensitively unless `ignorecase=False` is sent; no query answers every reference; results `name/version` and `name/version@_/_` are both read as a reference without user and channel | [V-doc] `RecipeReference.partial_match`, the reference server's `search.py` and `v2/search.py` controller, `rest_client_v2.search` | R-CONAN-006, Q-CONAN-18 |
| Name, version, user and channel each match `^[a-z0-9_][a-z0-9_+.-]{1,100}$`; a reference is at most 200 characters; a user may stand without a channel (`pkg/0.1@user`), a channel not without a user; `_` is refused as a user or channel a person writes; upper case only under a temporary setting that warns it "will break in later 2.X" | [V-doc] `RecipeReference.loads`, `validate_ref`, `test_recipe_reference.py`, `test_user_channel_underscore.py` | R-CONAN-003 |
| A recipe revision in hash mode (the default) is the MD5 of the manifest's `path: md5` lines, sorted, joined by a newline and ended by one, without the time line; in scm mode it is the commit of the recipe's repository; a package revision is always that hash of the binary's manifest; a package ID is the SHA-1 of `conaninfo.txt` | [V-doc] `manifest.py`, `info.py`, `export.py`; [V-run]; [V-live] (ConanCenter's `zlib/1.3.1` manifest gives its revision; the `content` of each of its twelve binaries has the binary's package ID as its SHA-1) | R-CONAN-005, R-CONAN-012 |
| A manifest is the time in seconds on its first line, then one `path: md5` line per file of the export or package folder, split at its last `: `, the archives and the manifest itself left out, the exported sources as `export_source/<path>`, a link as the MD5 of its target's path as written; a link to a folder and an empty folder are left out, though the archive holds them, and nothing beneath a link to a folder is gathered | [V-doc] `FileTreeManifest`, `gather_files`; [V-live]; [V-run] | R-CONAN-012, Q-CONAN-40 |
| An archive is a PAX tar of Python's `tarfile`: gzip with the time 0, xz with the check CRC64 and one LZMA2 filter, Zstandard (Python 3.14); its members are the files, the links and the folders gathered, `recursive=False`, sorted by name; a file a second name of which was added before is written as a hard link; the client extracts every member as it is (its extraction filter trusts all) | [V-doc] `compress_files` of `uploader.py`, `tar_extract` of `util/files.py`, Python's `tarfile.gettarinfo`; [V-run] | R-CONAN-012, Q-CONAN-12, Q-ARCH-10800 |
| ConanCenter's `boost/1.86.0` binary `06b142b9…` for Linux: a manifest of 15,858 lines and 1,311,716 bytes, `conan_package.tgz` of 22,371,316 bytes | [V-live] | Q-CONAN-39 |
| The archives are `conan_export.t<c>`, `conan_sources.t<c>` and `conan_package.t<c>` with `<c>` one of `gz` (the default), `xz` and `zst` (`core.upload:compression_format`; `zst` needs Python 3.14) | [V-doc] `paths.py`, `uploader.py` | R-CONAN-011, Q-CONAN-12 |
| A `metadata/…` file is uploaded and changed without a new revision; `metadata/sign/*` and `metadata/.conan/*` are downloaded with every revision, others with `--metadata` | [V-doc] `rest_client_v2.py`, `remote_manager.py`; [V-run] | R-CONAN-013 |
| A `time` is read by `datetime.fromisoformat` (Python 3.11 and later) or `dateutil`: `Z`, `+00:00` and `+0000` alike | [V-doc] `dates.py`; [V-run] with `Z` | R-CONAN-006, Q-CONAN-19 |
| `conan remove "<ref>#<rrev>"` sends `DELETE …/revisions/<rrev>`, `conan remove "<ref>:*"` one `DELETE` per binary's revision, `conan remove "hello/*"` reads the search and the revisions and deletes each revision | [V-run] | R-CONAN-015 |
| The default remote is `conancenter` at `https://center2.conan.io`; `conan remote add` refuses `https://conan.io/center`, the web page, naming the API's address | [V-doc] `remotes.py` | R-CONAN-020 |
| A binary's `latest` request carries `Conan-PkgID-Settings` and `Conan-PkgID-Options`, statistics only | [V-doc] `rest_client_v2.py` | R-CONAN-006 |
| `conan audit` asks a provider of its own (`conan audit provider add <name> --url=<url> --type=conan-center-proxy`, which posts each reference to `<url>api/v1/query` with the provider's token), never a remote | [V-doc] `audit.py`, `providers.py` | R-CONAN-027, H-4346 |
| The package signing plugin (experimental) keeps `metadata/sign/pkgsign-manifest.json` (the SHA-256 of each file of the revision) and `metadata/sign/pkgsign-signatures.json` (`{"signatures": [{"method", "provider", "sign_artifacts"}]}`) and checks the files against the first and the signatures through the plugin | [V-doc] `pkg_sign.py` | R-CONAN-029 |
| ConanCenter's `v1/ping`: `200`, `X-Conan-Server-Capabilities: complex_search,checksum_deploy,revisions,matrix_params`, `Cache-Control: private` | [V-live] | R-CONAN-020 |
| ConanCenter's `zlib/1.3.1/_/_/latest`: `{"revision": "cac0f6daea041b0ccf42934163defb20", "time": "2025-12-09T12:51:39.337+0000"}`, `application/json`, `Cache-Control: public,max-age=300`; the revision's `files` (`conan_export.tgz`, `conan_sources.tgz`, `conanmanifest.txt`, `conanfile.py`), `max-age=3600`; `conanmanifest.txt` of 189 bytes as `text/plain` with `X-Checksum-Md5`, `X-Checksum-Sha1`, `X-Checksum-Sha256` and an `ETag` of its SHA-1; `conanfile.py` of 4,160 bytes; an unknown reference `404` with `{"errors": [{"status": 404, "message": "Not Found"}]}` | [V-live] | R-CONAN-017, R-CONAN-018 |
| ConanCenter's `v2/conans/search?q=zlib/*`: seven results written `zlib/<version>@_/_`, `Cache-Control: private`; `q=*boost*` 35 results | [V-live] | R-CONAN-019 |
| ConanCenter's binary search of `zlib/1.3.1#cac0f6da…`: twelve binaries in 5,842 bytes, each `{"settings", "options", "content", "requires"}`, `content` the binary's `conaninfo.txt`; a binary's `latest` `{"revision": "33cfeacc…", "time": "2025-12-09T12:52:22.394+0000"}`; its files `conaninfo.txt`, `conan_package.tgz` (73,381 bytes, `application/octet-stream`, `max-age=3600`) and `conanmanifest.txt` | [V-live] | R-CONAN-017, R-CONAN-026 |
| OSV's `ecosystems.txt` (49 ecosystems) names none of Conan, `ConanCenter/all.zip` answers `404`; the OSV schema defines the ecosystem `ConanCenter` ("the `name` field is a Conan package name") | [V-live] | R-CONAN-027, Q-CONAN-32 |
| endoflife.date has no product `conan` (`404`) | [V-live] | Q-CONAN-33 |

## The format

### R-CONAN-001 · The Conan format and its descriptor
Priority: **P2** · Covers: PKG-CONAN-001

Status: **Partly built** (CONAN-3: the format with the class local, [format.go](../../../internal/formats/conan/format.go), [bastion.go](../../../internal/formats/conan/bastion.go),
[signatures.go](../../../internal/formats/conan/signatures.go), [view.go](../../../internal/formats/conan/view.go), kit `TestR_CONAN_001_Conformance`; CONAN-6: the
class remote, `remoteFacts` of [remote.go](../../../internal/formats/conan/remote.go), with the preset, the probe path, the periods of 300 s,
documents of at most 16 MiB and `ChecksumRequireUnsupported`; CONAN-8: the class virtual, `virtualFacts` of
[virtual.go](../../../internal/formats/conan/virtual.go)).

- **The format** `conan` (Q-CONAN-1): repositories of the classes `local`, `remote` and `virtual`, served at `/api/conan/<p>/<r>/`, for
  Conan 2 (Q-CONAN-2). Every class is a Conan remote a client may add (Q-CONAN-3).
- **The descriptor** declares: the display name **Conan**; no OSV ecosystem (R-CONAN-027); the probe path `v1/ping` and the preset
  `conancenter` (R-CONAN-020); no digest announced before a fetch and `ChecksumRequireUnsupported` (R-CONAN-018); no `RawDeployer` and no
  `ScreenPublisher` (Q-CONAN-14); the deprecation read from the recipe (R-CONAN-027); no signature scheme Quader verifies (R-CONAN-029); no
  runtime (Q-CONAN-33); the Bastion's error shape `text` (R-CONAN-010) and the replay header `X-Conan-Server-Capabilities`, without which
  the client refuses the ping a Bastion answers from its copy; a fetch of the version is a download of `conanfile.py` of any of its recipe
  revisions, the lead file's name (`FetchLeadName`, Q-CONAN-42); the copy of a version, a revision or a binary (R-CONAN-015).
- **The package and its versions**: a package is a Conan name; a version is a reference without its revision, `<version>`,
  `<version>@<user>` or `<version>@<user>/<channel>` (R-CONAN-003); a version holds recipe revisions and each recipe revision binaries
  (R-CONAN-005).

Acceptance criteria:

- Kit `TestR_CONAN_001_Conformance`: the descriptor, the three classes, every route of R-CONAN-002 answered in each class.

### R-CONAN-002 · The remote URL and the routes below it
Priority: **P2** · Covers: PKG-CONAN-002

Status: **Partly built** (CONAN-3: every route declared and matched, [routes.go](../../../internal/formats/conan/routes.go),
[paths.go](../../../internal/formats/conan/paths.go); CONAN-4: the JSON answers and the downloads; CONAN-5: the deletes, so every route
answers in a local repository; kit and integration `TestR_CONAN_002_To_R_CONAN_016_ARepositoryOfConanRecipes`; CONAN-6: every read on a
remote, whose uploads and deletes the platform refuses; CONAN-8: every route on a virtual, a write at its deploy target; integration
`conanvirtual`).

| Route below `<remote>/` | Method | Kind | Answer |
|---|---|---|---|
| `v1/ping` | `GET` | Computed | `200`, empty, with the capabilities (R-CONAN-007) |
| `v2/users/authenticate` | `GET` | Volatile, identity | The token, `text/plain` (R-CONAN-008) |
| `v2/users/check_credentials` | `GET` | Volatile | The caller's name, `text/plain` (R-CONAN-008) |
| `v2/conans/search?q=<pattern>[&ignorecase=False]` | `GET` | Volatile | `{"results": [<reference>, …]}` (R-CONAN-006, R-CONAN-019) |
| `v2/conans/<ref>/latest` | `GET` | Metadata | The newest recipe revision (R-CONAN-006) |
| `v2/conans/<ref>/revisions` | `GET` | Metadata | Every recipe revision, newest first |
| `v2/conans/<ref>/search` | `GET` | Metadata | The binaries of the newest recipe revision |
| `v2/conans/<ref>/revisions/<rrev>` | `DELETE` | Delete | Removes the recipe revision and its binaries (R-CONAN-015) |
| `v2/conans/<ref>/revisions/<rrev>/files` | `GET` | Metadata | `{"files": {"<path>": {}, …}}` |
| `v2/conans/<ref>/revisions/<rrev>/files/<path>` | `GET`, `HEAD`; `PUT` | Download; Upload | A recipe file (R-CONAN-005); its upload (R-CONAN-011) |
| `v2/conans/<ref>/revisions/<rrev>/search` | `GET` | Metadata | The binaries of the recipe revision |
| `v2/conans/<ref>/revisions/<rrev>/packages` | `DELETE` | Delete | Removes every binary of the recipe revision |
| `v2/conans/<ref>/revisions/<rrev>/packages/<pkgid>/latest` | `GET` | Metadata | The newest package revision |
| `v2/conans/<ref>/revisions/<rrev>/packages/<pkgid>/revisions` | `GET` | Metadata | Every package revision, newest first |
| `v2/conans/<ref>/revisions/<rrev>/packages/<pkgid>/revisions/<prev>` | `DELETE` | Delete | Removes the package revision |
| `v2/conans/<ref>/revisions/<rrev>/packages/<pkgid>/revisions/<prev>/files` | `GET` | Metadata | The binary's files |
| `v2/conans/<ref>/revisions/<rrev>/packages/<pkgid>/revisions/<prev>/files/<path>` | `GET`, `HEAD`; `PUT` | Download; Upload | A binary's file; its upload |

- **Matrix parameters** (`;key=value` in a segment, which ConanCenter announces as `matrix_params` [V-live]) are not read: Conan 2 sends
  none [V-doc].
- **Every other path** below `<remote>/` answers `404` in R-CONAN-010's form; Conan 1's `v1/conans/…` routes are not served
  (Q-CONAN-2).
- A revision or a package ID of another form than R-CONAN-005's is no route (`404`); an invalid reference is `400` (R-CONAN-003).
- The raw path `/files/<p>/<r>/…` serves the files of complete revisions; a `PUT` there answers the platform's `409 conflict`, which names
  the repository's Conan path (Q-CONAN-14). A `DELETE` there needs `delete`, as in every repository, and takes the whole revision of the
  file (R-CONAN-015).
- The reindex of R-REPO-016 answers `405` for the format: every answer is rendered from rows (Q-CONAN-17, PKG-CONAN-010's recalculation).

Acceptance criteria:

- Integration (`conanlocal`): each route answers its kind; `v2/conans/zlib/1.3.1/_/_/revisions/<rrev>/files/conanfile.py` and
  `…/packages/<pkgid>/revisions/<prev>/files/conan_package.tgz` reach the download handler, `v1/conans/zlib/1.3.1/_/_` answers `404`, a
  raw `PUT` answers `409`, the reindex `405`.

### R-CONAN-003 · References, versions, user and channel
Priority: **P2** · Covers: PKG-CONAN-002

Status: **Built** (CONAN-1: the rule, its two forms, the version text and the search's pattern,
[refs.go](../../../internal/formats/conan/refs/refs.go), [pattern.go](../../../internal/formats/conan/refs/pattern.go),
`400 conan_invalid_reference`, unit `TestR_CONAN_003_*`; CONAN-3: the refusal on every route, unit
`TestR_CONAN_010_ErrorsAreOneLineOfText`; CONAN-4: the search's answer, unit `TestR_CONAN_006_TheRecipeSearch`).

- **A reference** is valid when name, version and, where given, user and channel each match `^[a-z0-9_][a-z0-9_+.-]{1,100}$` and the whole
  is at most 200 characters, Conan's rule [V-doc]. A user may stand without a channel (`pkg/0.1@user`), a channel not without a user, as
  Conan writes them [V-doc]. Anything else answers `400 conan_invalid_reference` before any read or write (R-CONAN-010). Upper case is
  refused too: Conan 2 takes it only under a temporary setting that warns it will break [V-doc].
- **Two forms and Quader's version** of one reference:

  | Form | No user and channel | A user | User and channel |
  |---|---|---|---|
  | Text: what Conan writes and Quader answers (Q-CONAN-18) | `zlib/1.3.1` | `zlib/1.3.1@acme` | `zlib/1.3.1@acme/stable` |
  | Path: a route's four segments, `_` for none | `zlib/1.3.1/_/_` | `zlib/1.3.1/acme/_` | `zlib/1.3.1/acme/stable` |
  | Quader's version of the package `zlib` (Q-CONAN-8) | `1.3.1` | `1.3.1@acme` | `1.3.1@acme/stable` |

  An empty path segment, and `_` as a user or channel of the text form, are refused, as Conan refuses `_` [V-doc]; a remote's search
  result `name/version@_/_` is read as the client reads it (R-CONAN-019). The versions of a package sort by Conan's version order
  (R-CONAN-004), then by user and channel, as Conan sorts references. Name patterns (claims, permissions, delivery rules, exposure) match
  the name; a pattern never names a user or a channel.
- **The recipe search's pattern** (Q-CONAN-18) is the reference server's [V-doc]: Python's `fnmatch` (`*`, `?`, `[seq]`, `[!seq]`, no
  escape) matched whole against each prefix of the reference that ends after one of its tokens, `zlib`, `zlib/`, `zlib/1.3.1`,
  `zlib/1.3.1@`, `zlib/1.3.1@acme`, `zlib/1.3.1@acme/` and `zlib/1.3.1@acme/stable`; letters match either case unless the client sends
  `ignorecase=False`; no pattern matches every reference. A set costs the same per reference whatever its length (Q-CONAN-83).

Acceptance criteria:

- Unit (`conan/refs`): Conan's valid and invalid examples of `loads` and `validate_ref`, a 201-character reference, a user without a
  channel, a channel without a user, the version text of every form and its parse back, the order of version texts; the search's
  pattern over every prefix, each case checked against Python's `fnmatch` and `re`; every form of a set over all of ASCII, and a set of
  50,000 characters.

### R-CONAN-004 · Versions, version ranges and their order
Priority: **P2** · Covers: PKG-CONAN-007

Status: **Built** (CONAN-1: [version.go](../../../internal/formats/conan/version/version.go),
[range.go](../../../internal/formats/conan/version/range.go), `400 conan_invalid_version_range`, unit `TestR_CONAN_004_*`; the users
below read it in their own packages).

A leaf `internal/formats/conan/version` follows Conan 2.35.0's `Version` and `VersionRange` (Q-CONAN-29):

- **Order**: every text is a version; the part after the last `+` is build metadata, after the first `-` of the rest a pre-release; each
  part's items split by `.` compare numerically when both are Python integers, else as text (a number against a text as its digits);
  trailing zeros do not change equality (`1.2` equals `1.2.0`, `1.0-pre1.0` equals `1.0.0-pre1`); a pre-release comes before the release
  of its items, a version without build metadata before one with it.
- **The stored order** (the sort key of R-API-029) is Conan's wherever Conan's is transitive. Conan's is not where a number meets a text
  that starts with a digit (`1.1.10 < 1.1.1w`, `1.1.1w < 1.1.2`, `1.1.2 < 1.1.10`); there the key places the text by its leading number,
  as a person reads it: `1.1.1 < 1.1.1w < 1.1.2 < 1.1.10`, `9a < 10a`.
- **Ranges** as Conan writes them in `requires`: `[>1 <2]`, `[~1.2]`, `[^1.2]`, `[1.2.*]`, `[*]`, `[>=1.0 <2 || >=3]`, `[=1.2]`, the
  option `include_prerelease`; a bound `>=` or `<` written by Conan to exclude pre-releases. What Conan refuses, or fails on (`[1*]`),
  answers `400 conan_invalid_version_range`.
- **Used by**: the screens' order of versions, cleanup rules, `VersionLiner` (R-CONAN-027), the exposure's `range` (R-CONAN-028) and
  `DependencyRanges` (R-CONAN-027). A client resolves its ranges itself from the search (R-CONAN-019); Quader resolves none for it.

Acceptance criteria:

- Unit (`conan/version`): the tables of Conan's `test/unittests/model/version/` (`test_version_comparison.py`, `test_version_parse.py`,
  `test_version_range.py`) ported as Go table tests.

### R-CONAN-005 · Recipe revisions, binaries and package revisions
Priority: **P2** · Covers: PKG-CONAN-008

Status: **Partly built** (CONAN-3: the paths, [paths.go](../../../internal/formats/conan/paths.go), and the rows,
[00323_conan.sql](../../../internal/meta/postgres/migrations/00323_conan.sql), [store.go](../../../internal/formatdata/conan/store.go); unit
`TestR_CONAN_005_Paths`, integration `conanlocal`; CONAN-4: their lists and the download of a file,
[download.go](../../../internal/formats/conan/download.go), unit `TestR_CONAN_005_AFileOfARevisionIsKept`; CONAN-6: a remote's, whose
time is the upstream's, `commitFill` of [fill.go](../../../internal/formats/conan/fill.go)).

- **A recipe revision** of a version holds `conanfile.py`, `conanmanifest.txt`, the optional `conan_export.t<c>` and `conan_sources.t<c>`
  and any `metadata/…` files. **A binary** of a recipe revision is a `<pkgid>`; **a package revision** of a binary holds `conaninfo.txt`,
  `conanmanifest.txt`, `conan_package.t<c>` and any `metadata/…` files.
- **Their time** is the moment Quader accepted the revision's manifest (local), the database's clock under the package's lock, so the times
  of a package's revisions follow the order of their commits on every replica (Q-CONAN-45), or the upstream's `time` (remote), kept for
  ever (Q-CONAN-19). "Latest" is the revision with the newest time; of two with one time the one whose text is later.
- **A revision is held** when it is complete and its manifest is a live file of the repository: one whose files lie in the trash, or were
  removed, is in no answer. A binary is held with its recipe revision only.
- **Rows** (Q-CONAN-9, Q-CONAN-44): `conan_revisions` holds a row per recipe revision and per package revision with its time, its
  completion (R-CONAN-014) and, for a package revision, its `conaninfo.txt`; a binary is the package revisions of one `<pkgid>`.
  `conan_files` holds a row per file: the item, its revision and its path in it.

  ```mermaid
  erDiagram
    package_versions ||--o{ items : "every file of a complete revision"
    conan_revisions ||--o{ conan_files : "its files"
    conan_files ||--|| items : "one item each"
    conan_revisions {
      text name
      text version "1.3.1 or 1.3.1@acme/stable"
      text rrev
      text package_id "empty for a recipe revision"
      text prev "empty for a recipe revision"
      text state "pending, complete"
      timestamptz revised_at
      bytea conaninfo
    }
  ```

- **Stored files** lie at `<name>/<version>/<user>/<channel>/<rrev>/export/<file>` and
  `<name>/<version>/<user>/<channel>/<rrev>/package/<pkgid>/<prev>/<file>`, `_` for a missing user and channel (Q-CONAN-16); the paths
  carry the revisions, so a stored path never changes its bytes except for a `metadata/…` file (R-CONAN-013). A download answers
  `Cache-Control: private, max-age=31536000, immutable`, a `metadata/…` file the revalidation of every stored file.

Acceptance criteria:

- Integration (`conanlocal`): two recipe revisions of one version and two package revisions of one binary are listed newest first, each
  path below its revision.

### R-CONAN-006 · The JSON answers
Priority: **P2** · Covers: PKG-CONAN-002, PKG-CONAN-007

Status: **Built** for the class local (CONAN-4: [answers.go](../../../internal/formats/conan/answers.go),
[search.go](../../../internal/formats/conan/search.go), the filter of what a caller may read and an endpoint exposes
[filter.go](../../../internal/formats/conan/filter.go); unit `TestR_CONAN_006_*`, integration `conanlocal`) and the class remote (CONAN-6:
R-CONAN-017, R-CONAN-019) and the class virtual (CONAN-8: R-CONAN-021).

Every JSON answer carries `Content-Type: application/json` exactly [V-doc] and is rendered from rows (R-ARCH-012) in a local, from the
stored upstream answer in a remote (R-CONAN-017), merged in a virtual (R-CONAN-021):

| Route | Body |
|---|---|
| `latest` (recipe or binary) | `{"revision": "<rrev or prev>", "time": "2026-12-19T11:37:35.661196Z"}` |
| `revisions` (recipe or binary) | `{"revisions": [{"revision", "time"}, …]}`, newest first |
| `files` | `{"files": {"conanfile.py": {}, "conanmanifest.txt": {}, …}}`, every file of the complete revision |
| `v2/conans/search` | `{"results": ["zlib/1.3.1", "hello/1.0.0@acme/stable", …]}` |
| `search` of a recipe revision, and of a version (its newest revision) | `{"<pkgid>": {"content": "<conaninfo.txt>"}, …}` |

- **Times** in UTC with microseconds and `Z` (Q-CONAN-19).
- **The recipe search** matches the pattern rule of R-CONAN-003 [V-doc], over the versions the caller may read (R-AUTHZ-009), by name and
  then in Conan's order of versions (Q-CONAN-47); at most 10,000 references, a pattern that matches more answers
  `400 conan_search_too_large` "The pattern matches more than 10000 references; name more of the reference." (Q-CONAN-18).
- **The binary search** answers a body of at most 16 MiB, beyond it `400 conan_search_too_large` (Q-CONAN-46): the same bound a remote reads
  of a search (R-CONAN-017). A remote reads at most 100,000 binaries of one search; a local does not count them. A recipe revision without a binary answers `{}`.
- **`list_only`** of the binary search is accepted and changes nothing: `content` is the whole answer.
- **A missing reference, revision or binary** answers `404` (R-CONAN-010); an incomplete revision is missing (R-CONAN-014).
- **Conditional requests**: `ETag` of the body and `304`; `Cache-Control: private, no-cache` on every JSON answer, so a client or a proxy
  between asks again.
- `Conan-PkgID-Settings` and `Conan-PkgID-Options` are not read.

Acceptance criteria:

- Unit (`conan`): every body above rendered from rows; the 10,001st match; the bound of the binary search, which a remote reads
  up to (`TestR_CONAN_017_ARemoteReadsTheBinarySearchALocalAnswers`).
- Integration (`conanlocal`): the bodies after an upload, `Content-Type`, `304`, `404` for an absent revision and binary.

### R-CONAN-007 · `v1/ping` and the capabilities
Priority: **P2** · Covers: PKG-CONAN-002

Status: **Built** for the class local (CONAN-3: `handlePing` of [login.go](../../../internal/formats/conan/login.go); kit, integration
`conanlocal`) and the classes remote and virtual (CONAN-6, CONAN-8: Quader answers it, no member and no upstream is asked).

- `GET <remote>/v1/ping` answers `200` with an empty body and `X-Conan-Server-Capabilities: revisions`, in every class (Q-CONAN-4).
  `checksum_deploy`, `complex_search` and `matrix_params` are not announced. Its `ETag` is the capabilities', so a Bastion revalidates its
  copy with `304`.
- It is a read of the repository: a caller who may not read it gets the platform's answer (`401` with the challenge for an anonymous
  caller, R-CONAN-009), which the client takes as a request to log in [V-doc].

Acceptance criteria:

- Integration (`conanlocal`): the header on a public and a private repository with a token; `401` without one on the private.

### R-CONAN-008 · Login: `authenticate` and `check_credentials`
Priority: **P2** · Covers: PKG-CONAN-003, PKG-CONAN-005

Status: **Built** (CONAN-3: [login.go](../../../internal/formats/conan/login.go); unit `TestR_CONAN_008_Login`, integration
`conanlocal`).

- **Every route** reads the credentials of R-AUTH-001: `Authorization: Bearer <token>` and Basic with any user and the token as password.
- **`v2/users/authenticate`** is an identity route (`Route.Identity`, [route.go](../../../internal/formats/route.go) [V]) that answers
  `200 text/plain` with **the token sent as the password** of the request's Basic credentials (Q-CONAN-5). The authentication stage
  decides that token before the route runs, as on every route, and the dispatcher whether the token may see the repository; no right on it
  is asked for (Q-CONAN-3180):

  | Sent | Answer |
  |---|---|
  | Basic with a token the endpoint accepts: a personal, a service account's or a CI identity's | `200`, the same token. None is minted; the user name is not read |
  | Basic with anything else, or with any token while `auth.clients.basic.enabled` is off | `401` of the stage |
  | A token as Bearer, an empty password, no credentials | `401` with the challenge |

  A `401` to a valid Bearer token says nothing about the token: a Bastion goes on serving it ([bastion.md](../bastion.md) Q-BAS-604).
  A token that may not see the repository gets the `404` of a missing one, and the `401` is the same for every name
  ([Q-ARCH-14990](../architecture.md#q-arch-14990--a-login-route-decides-the-repository-for-the-credential-the-login-presents)).
- **`v2/users/check_credentials`** answers `200 text/plain` with the caller's name (`alice`; `sa:<name>` for a service account, `ci:<name>`
  for a CI identity, as R-AUTH-033 writes them); an anonymous caller `401` with the challenge, so `conan remote auth` always logs in and never reports "accepted anonymous access".
- A revoked or expired token is refused by the stage with `401` on every route; the client then logs in again from its environment or
  prompt, or stops non-interactively (R-CONAN-023).
- R-AUTH-033's table has the row of Conan.

Acceptance criteria:

- Integration (`conanlocal`), with `auth.clients.npm_legacy_login` off: `authenticate` with a PAT or a CI identity's token as Basic
  password answers that token; with a wrong password `401` before the route; without credentials `401`; `check_credentials` names the
  PAT's owner and the CI identity and answers `401` anonymously.

### R-CONAN-009 · Anonymous callers and the challenge
Priority: **P2** · Covers: PKG-CONAN-005

Status: **Built** for every class (CONAN-3: `WriteError` of [errors.go](../../../internal/formats/conan/errors.go); integration
`conanlocal`, `conanremote`, `conanvirtual`).

- **Visibility decides** (Q-CONAN-6): a public repository answers reads to an anonymous caller; anything an anonymous caller may not read
  answers `401` with `WWW-Authenticate: Basic realm="quader"` (R-AUTH-002), never `404`, so the client logs in. There is no setting
  "force authentication": a private or internal repository already challenges, and a client that wants to send its token to a public
  one sets `conan remote add --force-auth` or `conan remote auth --force` [V-doc].
- An upload or a delete without credentials is challenged the same way.

Acceptance criteria:

- Integration (`conanlocal`): a private repository's ping without a token `401` with the challenge; a public one's `200`; an anonymous
  upload to the public one `401`.

### R-CONAN-010 · Errors in Conan's form
Priority: **P2** · Covers: PKG-CONAN-002

Status: **Built** (CONAN-3: [errors.go](../../../internal/formats/conan/errors.go); unit `TestR_CONAN_010_ErrorsAreOneLineOfText`,
`TestR_CONAN_010_AWaitIsToldUpToThirtySeconds`,
`TestR_CONAN_011_TheRefusalOfAFile`, `TestR_CONAN_012_ARevisionIsCheckedWhenItsManifestArrives`, integration `conanlocal`).

- **Every error** Quader writes on a Conan route is one line `<code>: <sentence>` as `text/plain; charset=utf-8` (Q-CONAN-7, Q-CONAN-43),
  which the client prints as it is [V-doc]; the Bastion's shape `text`. The status says what happened: `400` a request or an upload Quader refuses, `401`
  the challenge, `403` a permission, `404` absent, `405` a method the class does not offer, `413` too large, `429` and `503` with
  `Retry-After`.
- **`Retry-After` is at most 30 s** (Q-CONAN-20230), at the main installation and in a Bastion's own refusals alike
  ([bastion.md](../bastion.md) R-BAS-091). A shorter wait is told as it is. The sentence names the whole wait.
- **Every refusal of an upload's file answers `400`** with the sentence, because the client shows a `400`'s body and does not repeat it,
  and shows no other status's body [V-doc, V-run] (Q-CONAN-7). A full storage quota answers `400` as well, with its sentence (Q-CONAN-64,
  R-STOR-029). The platform's other refusals keep their status: `401`, `403` (a permission, the shadowing check's
  `shadows_remote_package`), `409`, `413`, `429` and `503`.

Acceptance criteria:

- Unit (`conan`): the sentences of every refusal of R-CONAN-011 to R-CONAN-013.
- Integration (`conanlocal`): an upload's refusal answers `400 text/plain` with its sentence; an absent reference `404 text/plain`.

## The local class

### R-CONAN-011 · Uploading a revision
Priority: **P2** · Covers: PKG-CONAN-006

Status: **Built** (CONAN-3: [upload.go](../../../internal/formats/conan/upload.go), [hooks.go](../../../internal/formats/conan/hooks.go); unit
`TestR_CONAN_011_*`, integration `conanlocal`); through a virtual (CONAN-8: R-CONAN-022, integration `conanvirtual`).

`conan upload "<pattern>" -r <name> -c` sends each file of a revision with `PUT` [V-run]:

```mermaid
sequenceDiagram
  participant C as conan upload
  participant Q as Quader
  participant D as database
  C->>Q: GET …/revisions
  Q-->>C: 404, or the revisions it skips
  C->>Q: PUT conan_sources.tgz, conanfile.py
  Q->>D: a pending revision and its files
  Q-->>C: 201 each
  C->>Q: PUT conanmanifest.txt
  Q->>Q: read the pending files, check them (R-CONAN-012)
  alt every check passes
    Q->>D: one transaction: lock the package and the revision,<br/>the files still the checked ones, version, lead file, time
    Q-->>C: 201
  else
    Q-->>C: 400 with the sentence; the revision stays pending
  end
```


- **Permission**: `deploy` on the repository; through a virtual repository its deploy target's (R-CONAN-022).
- **A file before the manifest** is stored as a pending file of its revision (R-CONAN-014): a recipe revision accepts `conanfile.py`,
  `conan_export.t<c>`, `conan_sources.t<c>` and `metadata/<path>`; a package revision `conaninfo.txt`, `conan_package.t<c>` and
  `metadata/<path>`; `conanmanifest.txt` completes it (R-CONAN-012). Any other name answers `400` "Conan does not upload the file <name>
  to a recipe revision." (or "… to a package revision.").
- **`X-Checksum-Sha1`** is compared with the body's SHA-1; a difference answers `400` "The file arrived damaged: its SHA-1 is not the
  one the client sent." A request without it is accepted.
- **What no body could make good** is refused before the body is read: the file's name, a binary's missing recipe revision, the name's owner
  (R-AUTHZ-018) and the shadowing check at a name's first file.
- **A binary needs its recipe revision** complete in the same repository: else `400` "The recipe revision of this binary is not in the
  repository; upload the recipe first." (Q-CONAN-15).
- **The first upload of a name** runs the shadowing check (R-REPO-048) at its first file and again at its manifest, whose commit records what
  it found, and the auto claim (R-REPO-023) when the revision completes. Until then the name has no package.
- **The answer** is `201` with an empty body [V-run]. Size: the platform's upload limit, every file streamed to its item.
- **Only the client uploads** (Q-CONAN-14): no raw deploy and no upload on the screen, so every revision passes R-CONAN-012.

Acceptance criteria:

- Integration (`conanlocal`): a recipe and a binary uploaded in Conan's order are complete and listed; an unknown file name `400`; a wrong
  `X-Checksum-Sha1` `400`; a binary before its recipe `400`; `deploy` missing `403`.

### R-CONAN-012 · What is checked when a revision completes
Priority: **P2** · Covers: PKG-CONAN-006, PKG-CONAN-008

Status: **Built** (CONAN-2: the reads and the checks, [manifest.go](../../../internal/formats/conan/manifest/manifest.go),
[conaninfo.go](../../../internal/formats/conan/conaninfo/conaninfo.go), [archive.go](../../../internal/formats/conan/archive/archive.go),
`XzCompressed` and `PassBounds` of the untrusted tar reader, `400 conan_invalid_manifest`, `conan_invalid_conaninfo`,
`conan_invalid_archive` and `conan_revision_mismatch`, unit `TestR_CONAN_012_*`; CONAN-3: the completion of
an upload, [complete.go](../../../internal/formats/conan/complete.go), [hooks.go](../../../internal/formats/conan/hooks.go), unit and integration
`TestR_CONAN_012_*`, `conanlocal`).

When `conanmanifest.txt` arrives, Quader reads it (at most 16 MiB and 100,000 lines, Q-CONAN-39: the time on its first line, then
`path: md5` lines split at their last `: `, each path once, neither the manifest nor an archive among them) and checks, in one pass over
the pending files, before the revision is listed (Q-CONAN-11). The lines are counted before the manifest is taken apart (R-ARCH-028).

| Check | Recipe revision | Package revision | Refusal (`400`) |
|---|---|---|---|
| The revision is the manifest's hash | a 32-digit `<rrev>` equals the MD5 of the sorted `path: md5` lines; a 40-digit `<rrev>` is taken as written (scm mode, H-4340) | a 32-digit `<prev>` equals it: a package revision is never a commit | "The recipe revision <rrev> is not the hash of its manifest, <md5>." |
| The files the manifest names | `conanfile.py` is pending and its MD5 is the manifest's | `conaninfo.txt` is pending, its MD5 is the manifest's and its SHA-1 is `<pkgid>` | "The manifest names conanfile.py with another MD5."; "conaninfo.txt is not the binary <pkgid>: its SHA-1 is <sha1>." |
| One archive of each kind | at most one `conan_export.t<c>` and one `conan_sources.t<c>`, no `conan_package.t<c>` | exactly one `conan_package.t<c>` and no other | "The revision holds two archives of one kind: conan_export.tgz and conan_export.txz." |
| The archives' members | every file and every link of `conan_export.t<c>` is a manifest line with its MD5 (a link: the MD5 of its target as written), every member of `conan_sources.t<c>` one under `export_source/`; a folder, and a link that resolves to a folder of the archive, are no line (Q-CONAN-40); nothing lies beneath a link; every manifest line is a pending file or a member, held once | the same for `conan_package.t<c>` | "The archive conan_package.tgz holds <path>, which the manifest does not name with that MD5."; "The manifest names <path>, which no file of the revision holds." |

- **Archives are untrusted input** (R-ARCH-028): read in a stream by the untrusted tar reader with gzip, xz (its checks, index and footer
  verified, [architecture.md](../architecture.md) Q-ARCH-1386) or Zstandard (Q-CONAN-12), never extracted; each member's MD5 is taken as
  it passes and nothing of it kept. A link stays inside the archive, also through its other links
  ([Q-ARCH-56650](../architecture.md#q-arch-56650--a-link-is-followed-through-the-other-links-of-its-archive-and-refused-when-its-way-leaves-it)), a member beneath an earlier link is refused by the reader
  (Q-ARCH-1597), one before it by the check of the links. A hard link to an earlier file is that file under a second name, with its MD5
  ([Q-ARCH-10800](../architecture.md#q-arch-10800--a-hard-link-to-an-earlier-file-reads-as-that-file-for-a-format-that-asks)); any
  other is refused, as are a link out of the package (H-4354) and an entry with two extension headers of a kind (Q-ARCH-1600). A path
  holds no `\`, NUL, empty, `.` or
  `..` segment. The pass's bounds are 100,000 members, 2 GiB inflated, 100:1 over the archive as it is read, beyond 64 MiB, and the deadline of 30 s
  (Q-CONAN-39, Q-ARCH-1401, Q-ARCH-219290, H-4355); resolving its links ends at the same deadline and at 1 GiB of work per archive (Q-CONAN-80).
- **The codes**, all `400`: `conan_invalid_manifest` ("The manifest is not one Conan writes: …"), `conan_invalid_conaninfo`
  ("conaninfo.txt is not one Conan reads: …": past 1 MiB, not UTF-8, a line before the first section, a section twice),
  `conan_invalid_archive` ("The archive conan_package.tgz is not one Quader reads: …": damaged, past a bound, a link or path refused) and
  `conan_revision_mismatch` (each row of the table).
- **The commit holds what was checked**: the transaction locks the package and the revision and compares its files with the ones the checks
  read; a file another request replaced meanwhile sends the completion back to the checks, at most three times, then `503` with
  `Retry-After`. A revision another upload completed meanwhile answers `201`.
- **A refusal** leaves the revision pending, so the client's next upload of it replaces the files (R-CONAN-014).
- **On success** the revision's rows are written in one transaction with the manifest's item: its time, files and, for a binary, the facts
  of `conaninfo.txt`; from then on it is listed (R-CONAN-006).

Acceptance criteria:

- Unit (`conan/manifest`, `conan/conaninfo`, `conan/archive`): ConanCenter's `zlib/1.3.1` manifest gives
  `cac0f6daea041b0ccf42934163defb20`; the `conaninfo.txt` of Conan 2.35.0 and of a ConanCenter binary give their package IDs; the archive
  check over the archives of a few hundred bytes Conan 2.35.0 wrote in the three compressions, with links and an empty folder, a file
  under three names, a member
  the manifest misses, a line nothing holds, damaged streams, a ratio bomb and an archive of declared size past the bound; links through a
  chain of 40 resolved, refused past the bound of their work, and left at the end of the context.
- Integration (`conanlocal`): each refusal of the table, and the same revision uploaded again correctly completes; a package whose archive
  holds a hard link completes and is served as it was sent.

### R-CONAN-013 · A revision once; its metadata files may change
Priority: **P2** · Covers: PKG-CONAN-008

Status: **Built** (CONAN-3, whose upload decides it: the same bytes, other bytes, the `metadata/` files, `again` of
[upload.go](../../../internal/formats/conan/upload.go), unit `TestR_CONAN_013_ACompleteRevisionNeverChanges`, integration `conanlocal`;
CONAN-4: the listing in `files`; CONAN-5: a deleted revision uploaded again, unit `TestR_CONAN_013_AnUploadAfterTheRemoval`, integration
`conanlocal`).

- **A complete revision never changes** (Q-CONAN-13): a `PUT` of one of its files with the same bytes answers `201` and stores nothing; with
  other bytes `400` "The revision <rrev> is complete; new content is a new revision." New content of a reference is a new revision, which
  Conan makes itself.
- **A `metadata/…` file** of a complete revision is added with `deploy` and replaced with `deploy` and `overwrite` (R-AUTHZ-006), without a
  new revision, as Conan uploads it [V-doc, V-run]; the revision's `files` lists it at once; its path is at most 1,024 bytes and holds no
  `..` segment. It is a change of the package: the ownership of R-AUTHZ-018 is asked before the body and in the commit. It is no publish,
  so it is no first version of a name (R-REPO-048) and claims no package without an owner.
- **A deleted revision** may be uploaded again: its identity is its content (R-CONAN-012), so the same `<rrev>` names the same files. It is
  checked like any upload and takes the time of its new completion (Q-CONAN-53).

Acceptance criteria:

- Integration (`conanlocal`): the same bytes again `201`, other bytes `400`; `metadata/logs/build.log` added, replaced only with
  `overwrite`, listed in `files`; a revision deleted and uploaded again.
- Unit: a metadata file of a copied revision asks no shadowing check and no claim (`TestR_CONAN_013_AMetadataFileIsNoPublish`).

### R-CONAN-014 · Unfinished revisions
Priority: **P2** · Covers: PKG-CONAN-006

Status: **Built** (CONAN-3: the pending state, its completion by a repeated upload, and `ServeCheck` of
[hooks.go](../../../internal/formats/conan/hooks.go), which serves no pending file on any path; unit
`TestR_CONAN_014_APendingFileIsNotServed`, integration `conanlocal`; CONAN-4: no JSON answer names one, unit
`TestR_CONAN_006_WhatIsNotHeldIs404`; CONAN-10: the version page, the member `pending` of [view.go](../../../internal/formats/conan/view.go),
unit `TestR_CONAN_026_AVersionNamesItsUnfinishedUploads`, integration `conanlocal`; the task `conan-sweep`,
[sweep.go](../../../internal/formatdata/conan/sweep.go), unit `TestR_CONAN_014_ARepeatedFileIsAnArrival`, integration `conanlocal`).

- **A revision without an accepted manifest** is unfinished (Q-CONAN-10): it is in no JSON answer, its files are not downloadable, and a
  client that uploads it again replaces each pending file with `deploy` alone (an interrupted upload's retry).
- **The version page** shows it below the revisions under **Unfinished uploads**, a recipe revision's or a binary's, with its files' count,
  the time of its last file and **Open its folder**, the folder among the repository's files whose **Delete** removes it (Q-CONAN-73,
  R-CONAN-026). Its files count in the repository's quota.
- **It is removed by itself** (Q-CONAN-10490): the task `conan-sweep` moves its files to the trash can, one deletion per revision, seven
  days after its last file arrived. A file sent again counts as an arrival, the same bytes too. A complete revision and a remote's files are
  never touched.

  ```mermaid
  flowchart LR
    T["conan-sweep, daily at 03:35 UTC"] --> F{"manifest accepted?"}
    F -- yes --> K["kept"]
    F -- no --> A{"a file arrived within 7 days?"}
    A -- yes --> K
    A -- no --> C["trash can, cause <code>unfinished</code>"]
  ```

  A run removes at most 10,000 files and waits while deletions are paused (R-HA-025). `POST /api/v1/system/tasks/conan-sweep/run` with
  `{"dryRun": true}` counts only; the result holds `unfinished`, `uploadsRemoved`, `filesRemoved` and `bounded`.
  `quader_conan_sweep_uploads_removed_total` counts what the runs removed; `maintenance.tasks.conan-sweep` sets the schedule.

Acceptance criteria:

- Integration (`conanlocal`): an upload stopped before its manifest is listed nowhere, its file `404`; the same upload completes later. The
  sweep under a clock past the period: the upload in the trash can as one deletion; kept within the period, while deletions are paused and
  when a file arrives while the run works; a complete revision kept; the upload sent again completes.

### R-CONAN-015 · Removing, restoring, copying and moving
Priority: **P2** · Covers: PKG-CONAN-002

Status: **Built** (CONAN-5: [delete.go](../../../internal/formats/conan/delete.go), [restore.go](../../../internal/formats/conan/restore.go),
[copy.go](../../../internal/formats/conan/copy.go); kit, unit `TestR_CONAN_015_*`, integration `conanlocal` and, for a copy out of a
remote, `conanremote`; CONAN-12: **Delete** of a recipe revision and of a binary on the tab **Revisions**,
[conan-delete-act.ts](../../../web/src/app/features/packages/conan-delete-act.ts) at the place `CONAN_DELETE_ACT` of
[acts.ts](../../../web/src/app/views/acts.ts), web unit `conan-delete-act.spec.ts`, render `package-version-conan-delete`).

- **The deletes** are what `conan remove` sends, these routes only [V-run]. Permission `delete`; each answers `200` with an empty body, an
  absent revision `404`:

  | Route | Removes |
  |---|---|
  | `DELETE …/revisions/<rrev>` | the recipe revision with its binaries |
  | `DELETE …/revisions/<rrev>/packages` | every binary of the recipe revision; `200` when it has none |
  | `DELETE …/packages/<pkgid>/revisions/<prev>` | the package revision, and the binary with its last one |

  The last recipe revision takes the version along. Without the newest recipe revision the next older one is
  `latest` and gives the version its lead file.
- **A revision goes whole, whatever named it** (Q-CONAN-54): a file of a complete revision removed by its path, by a cleanup rule or by a
  move takes the revision's other files, a recipe revision's also its binaries. A `metadata/` file and a file of an unfinished upload go
  alone.
- **The trash can** (R-STOR-022, R-STOR-023) holds one entry per request, so `conan remove` of a version leaves one for each of its recipe
  revisions, and **Delete folder** on the version's folder one for the version. A restore brings a revision back under its old time (Q-CONAN-53), also
  beside revisions uploaded since. The screens name an entry's files by their names, the recipe and the time of their own revision
  (`revisedAt`), never by a hash ([R-UI-283](../api-and-ui.md#r-ui-283--a-hash-is-a-detail)). It is refused, and the files stay in the trash can, where it would leave half a revision:

  | Restored | Refused when |
  |---|---|
  | a binary | its recipe revision is not in the repository (`conan_recipe_missing`): restore that first |
  | a revision | the same revision was uploaded again (`exists`; with **Restore and replace** the uploaded one goes to the trash can, with its binaries), or an unfinished upload of it holds another file |
  | a `metadata/` file, a file of an unfinished upload | its revision is not in the repository, or is complete without the file |

- **Copy and move** (R-STOR-019) into another local Conan repository take the revisions at and below the path that was named (Q-CONAN-55):
  a version with everything, a recipe revision with its binaries, one binary, one package revision.
  - The target checks no file again, for the revision's identity is its content. It decides like an upload: the shadowing check, the owner of
    the name, the claim, and a binary needs its recipe revision there.
  - A revision the target holds stays as it is; the copied ones take the target's time, in the source's order (Q-CONAN-56).
  - A move never deletes a file it did not copy: moving a recipe revision without its binaries is refused.
  - A binary copied where its recipe revision is missing is refused (`409 conan_recipe_missing`).
  - **Out of a remote** (Q-CONAN-57) the copy takes the revisions and binaries the remote holds. What no client fetched of them is
    fetched through the remote first, by the upstream's own list of each revision's files (Q-CONAN-10500):

    | File | Fetched | Where it cannot be had |
    |---|---|---|
    | the recipe, `conaninfo.txt`, an archive as `.tgz`, `.txz` or `.tzst` | where the remote holds none | the version is refused (`409 conan_not_cached`) and nothing of it is copied; for a failed fetch the message says why, whose failure it was and whether copying again can help (Q-STOR-21860) |
    | a file below `metadata/` | always, again once its period is over; at most 100 of a revision | the version is copied without it, with the note `conan_metadata_missing` |

    The folder of a revision the remote holds whole is copied alone, also while the upstream cannot be reached. An archive past the bounds
    of the check is refused (`422 upload_would_be_refused`, Q-STOR-2210).
- **The screens.** The version's page offers **Copy to…**; its folder under **Files** offers **Copy to…**, **Move to…** and **Delete
  folder** for the version, a revision and a binary, and the question says what else goes with a file. The trash can names an entry by the
  version and the part that went, "hello 1.0.0" with "Recipe revision" or "Binary" ([trash-model.ts](../../../web/src/app/features/repositories/trash/trash-model.ts)),
  never by a hash (R-UI-283). On the version's tab **Revisions** a holder of `delete` has **Delete** at the end of a recipe revision's row
  and of a binary's (Q-CONAN-76): the question names the revision by its time and the binary by its configuration, says what goes with it
  and where it goes; the part's folder goes as **Delete folder** takes it, one entry in the trash can. It is offered where one local
  repository holds the version (H-4695).

Acceptance criteria:

- Integration (`conanlocal`): the three deletes and their answers; a restore; a copy of a revision with two binaries into another local,
  listed there.
- Integration (`conanremote`): a copy out of the remote fetches the sources, the binary's archive and the build log no client fetched, under
  the names the upstream lists; a recipe whose sources the upstream dropped
  is refused and leaves nothing.

### R-CONAN-016 · The repository's storage and its quota
Priority: **P2** · Covers: PKG-CONAN-008, PKG-CONAN-010

Status: **Built** (CONAN-3: integration `conanlocal`).

- Every file is an item of the repository at its path of R-CONAN-005, stored once by its content (R-STOR-003); quotas count every file,
  pending ones too.
- No marker files: the revision's time is a row (Q-CONAN-9), not a file beside it as the catalogue describes.
- No reindex (Q-CONAN-17): the rows are written with the items in one transaction and every answer is rendered from them, so there is
  nothing to calculate again.

Acceptance criteria:

- Integration (`conanlocal`): the paths of an uploaded recipe and binary below the repository, `_` for a missing user and channel.

## The remote class

### R-CONAN-017 · Remote: what is read from the upstream
Priority: **P2** · Covers: PKG-CONAN-011

Status: **Built** (CONAN-6: the adapter [remote.go](../../../internal/formats/conan/remote.go), the documents and their rendering
[documents.go](../../../internal/formats/conan/documents.go); unit `TestR_CONAN_017_*`, the kit with the class remote, integration
`conanremote` against [test/conanstub](../../../test/conanstub/stub.go); Conan 2.35.0 over ConanCenter on 2026-12-20 [V-run], [conan.md](../../developer/conan.md#the-client-against-conancenter)).

- **The upstream** is a Conan 2 remote's URL (ConanCenter's `https://center2.conan.io/`); every route of R-CONAN-002 maps to the same path
  below it.
- **Documents** (Q-CONAN-20): every JSON answer (`latest`, `revisions`, `files`, the binary searches, a binary's `latest`, `revisions` and
  `files`) is stored per path as the upstream's document, parsed within bounds (at most 4 MiB and 100,000 entries; a binary search
  16 MiB, Q-CONAN-46), read again after the remote's metadata period (R-REPO-027) and rendered anew for each answer in R-CONAN-006's form: times in UTC with `Z`, references without
  `@_/_`, a binary search entry reduced to its `content`. An entry without `content` is rendered from `settings`, `options` and `requires`
  as `conaninfo.txt` sections.
- **An answer that is none of its path's** (no JSON, no list, a `latest` without a revision or a time, past a bound, which the refusal
  names) is `502`, and the document stored before stays. A revision, a package ID, a file or a reference of another form than Conan 2's is
  left out: no client could ask for it here.
- **Absences**: a `404` (ConanCenter's `{"errors": …}` [V-live]) is the negative cache's (R-REPO-028); `401` and `403` of the upstream are
  the remote's credential's failure (R-REPO-029), answered `502`.
- **Held revisions** (R-REPO-079, Q-REPO-494): a revision the remote stores and the upstream no longer lists stays in `revisions`, its
  binaries in the binary search, and its files are served (H-4392); `latest` is the upstream's. Such a revision carries R-REPO-079's mark
  on its own (Q-CONAN-79), learned from what a fill stores and from the upstream's `404`, never asked for:

  | The upstream's answer | Marks | Clears |
  |---|---|---|
  | `revisions` of a version or a binary, stored | each held revision of it the list leaves out | each one it names |
  | `latest` of a version or a binary, stored | nothing | the one it names |
  | `404` of `latest` or `revisions` | every held revision of the version or the binary | |
  | `404` of a revision's `files` | that revision | |
  | a file of the revision, fetched | that revision, where the stored `revisions` leaves it out and the stored `latest` names another | that revision otherwise |

  The version is marked while its upstream lists none of its revisions: the `404` of its `latest` or `revisions`, or a `revisions` that
  lists none (Q-CONAN-78).
- **A document the upstream deleted** (Q-CONAN-51) is answered from what the remote holds, so `latest` names the newest revision a client
  can still fetch; the copy stored before answers only where the remote holds nothing.
- **The search** of the remote is R-CONAN-019's.

Acceptance criteria:

- Integration (`conanremote`, the stub): two reads of one `latest` within the period ask the stub once; a `404` remembered; a `+0000`
  time rendered with `Z`; a held revision listed after the stub dropped it; the stub's `401` answers `502`; of two held revisions the one
  the stub dropped carries `upstreamGone` in the answer of `GET /api/v1/packages/{id}/versions/{version}` and the version none, and
  listed again it loses it.
- Unit `TestR_CONAN_017_ARevisionTheUpstreamNoLongerListsCarriesTheFactUntilItIsListedAgain` and
  `TestR_CONAN_017_AFetchedFilesRevisionIsMarkedWhereTheStoredListLeavesItOut`: each row of the table above.

### R-CONAN-018 · Remote: files stored once and checked
Priority: **P2** · Covers: PKG-CONAN-011

Status: **Built** (CONAN-6: `BeforeArtifact`, `InspectFill` and `commitFill` of [fill.go](../../../internal/formats/conan/fill.go),
`AcceptResponse` of [remote.go](../../../internal/formats/conan/remote.go); SRF-PASSTHROUGH-2: the manifest of a file that is passed
through, [passed_manifest.go](../../../internal/formats/conan/passed_manifest.go); unit `TestR_CONAN_018_*`, integration `conanremote`).

- **A recipe or binary file** below a revision is an artifact (Q-CONAN-21): fetched on the first request, stored at its path, served from
  then on without asking the upstream; its bytes never change (the path carries the revision).
- **The manifest first** (Q-CONAN-48): before a file of a revision the remote does not know is fetched, the upstream's `latest`, else its
  `revisions`, must name the revision with its time, else `404`; then `conanmanifest.txt` is stored, which every other file is held to. The
  revision is complete, and its version listed, with its manifest and its `conanfile.py` or `conaninfo.txt`.
- **The check**: when a revision's files are stored the same checks as an upload's (R-CONAN-012) bind them: the manifest against the
  revision, `conanfile.py` and `conaninfo.txt` against the manifest, each archive's members against the manifest when the archive is
  fetched; a mismatch stores nothing and answers `502` "The upstream's file does not match its revision." An answer that states
  `X-Checksum-Sha256` (ConanCenter's do [V-live]) is also checked against it as it passes (`AcceptResponse`).
- **An archive past the bounds of the check** (Q-CONAN-39, Q-CONAN-80) is stored unchecked with the property `conan.unchecked` (Q-CONAN-49, H-4391); one
  that does not read, or that differs from its manifest, is refused as above. The version's page marks it: a note under its head and the
  mark **Not checked** on its binary (Q-CONAN-66).
- **No digest before a fetch**: the upstream's lists name no digest, so the format announces none (`BeforeArtifact`) and declares
  `ChecksumRequireUnsupported` (R-REPO-041); the revision check above is the format's own.
- **`metadata/…` files** of a remote are documents with the metadata period, at most 16 MiB each, as they may change upstream without a
  new revision.
- **The malware gate** (R-MAL-013) holds a stored file as every other; a held file answers `403` (R-MAL-016).
- **A remote with `cache.storeArtifacts: false`** ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044) checks a file the
  same way and passes it on without storing it. The revision's manifest is then fetched for each file, checked against the revision, held
  in memory for that request and not stored; one above its bound refuses the file. A manifest stored before is used. An archive past the
  bounds of the check is passed on, and nothing keeps its mark. A replica holds at most 256 such manifests at once, charges each to its
  work memory before it reads it, and answers the next request `503` with `Retry-After` ([Q-CONAN-49100](#q-conan-49100--the-manifest-of-a-file-that-is-passed-through-lives-with-its-request)).

Acceptance criteria:

- Integration (`conanremote`): an install's files fetched once; a stub that serves a `conanfile.py` other than its manifest's `502` and
  nothing stored; a `X-Checksum-Sha256` that differs `502`; a changed `metadata/` file read again after its period.

### R-CONAN-019 · Remote: the recipe search passed through
Priority: **P2** · Covers: PKG-CONAN-011

Status: **Built** (CONAN-6: [query.go](../../../internal/formats/conan/query.go); unit `TestR_CONAN_019_TheSearchOfARemote`, integration
`conanremote`).

- `v2/conans/search?q=…` of a remote is passed through to the upstream (Volatile, `UpstreamQuery`,
  [remote.go](../../../internal/formats/remote.go) [V]) with `q` and `ignorecase` as sent, and its answer rendered in R-CONAN-006's form,
  filtered by the pattern, by what the caller may read (R-AUTHZ-009) and by the remote's delivery rules; each answer is cached for 60
  seconds per query (Q-CONAN-22). The references the remote holds are added, so one the upstream dropped is still found.
- At most 100,000 results; past it the answer is refused with the bound's name (`upstream_list_entries`,
  [remote-curation.md](../remote-curation.md) R-CUR-034).
- An upstream that cannot answer leaves the references the remote stores: their search over the rows, marked partial
  (R-REPO-029); its failure is the answer where none matches.
- A pattern that spells a name the rules or a claim keep from the upstream is not sent, on the remote and through a virtual repository:
  the held references answer, marked partial ([remote-curation.md](../remote-curation.md) R-CUR-002, Q-CUR-1350). A pattern of one name
  (`boost`, `boost/*`, `boost/1.86.0`) is kept here only where that name itself is protected
  ([Q-CONAN-1190](#q-conan-1190--a-search-for-one-name-is-withheld-for-that-name-alone)).
- Version ranges therefore resolve against the upstream's versions, the stored ones while the upstream is away.

Acceptance criteria:

- Integration (`conanremote`): `q=zlib/*` through the remote lists the stub's versions; the stub stopped lists the stored versions.
- Unit (`internal/formats/conan`): under a block of `acme-*` the patterns `acme-*`, `*acme-secret*` and `acme-secret/*` ask nothing, on
  the remote and through a virtual; under a block or a claim of `boost-*` the searches `boost/*`, `boost/1.86.0` and `boost` are still
  asked, and `boost*`, `boost-*` and `boost-secret/1.0` are not.

### R-CONAN-020 · Remote: the preset, the connection test, the probe, the catalogue, the shadowing check, the mirror
Priority: **P2** · Covers: PKG-CONAN-011

Status: **Built** (CONAN-6: the preset, [presets.go](../../../internal/formats/conan/presets.go), and with it the repository
`upstream/conancenter`; the probe, unit `TestR_REPO_065_WhatAProbeOfConanIs`; the lookup by exact name and `VersionProbe`. CONAN-7: the
hint and the stage's fact, [probe_hint.go](../../../internal/formats/conan/probe_hint.go); the search and the lookup's reader,
[catalogue.go](../../../internal/formats/conan/catalogue.go) and [catalogue_read.go](../../../internal/formats/conan/catalogue_read.go); the
shadowing check, [shadow.go](../../../internal/formats/conan/shadow.go); the mirror and the probe's content,
[mirror.go](../../../internal/formats/conan/mirror.go) and `ProbeContent` of [remote.go](../../../internal/formats/conan/remote.go). Units
`TestR_CONAN_020_TheHintNamesAWebPageAndARemoteWithoutRevisions`, `TestR_CONAN_020_TheSearchNamesEachPackageOnceTheExactNameFirst`,
`TestR_CONAN_020_AConanLookupReadsACopiedReferenceCommandOrPage`, `TestR_CONAN_020_TheShadowingCheckReadsTheSearchOfTheName`; kit
`TestR_CONAN_001_Conformance` checks 22 and 28; integration `conanremote`).

- **The preset** (R-REPO-062, Q-CONAN-23), a switched-off repository of the project `upstream` from the release that brings the format
  (R-REPO-066):

| `id` | Display name | `url` | `extraHosts` | Default |
|---|---|---|---|---|
| `conancenter` | ConanCenter | `https://center2.conan.io/` | none: every file is served by the same host [V-live] | yes |

  It carries no terms: ConanCenter publishes none for its remote, and its documentation on using it in production advises keeping its
  packages on one's own server, which a remote does [V-live]. The client's own default remote is the same address [V-doc].
- **The connection test** (R-UI-288) ends with the format's probe, `GET <url>v1/ping`: it passes when the answer is `200` with
  `revisions` among the capabilities, which the stage Format names as its fact `capabilities` (ConanCenter: `complex_search,
  checksum_deploy, revisions, matrix_params` [V-live 2026-12-20]). The format's hint (`ProbeHinter`, reading the answer's header,
  [architecture.md](../architecture.md) Q-ARCH-1406):

| Code | When | The words (English) |
|---|---|---|
| `conan_web_page` | a success or `404` that is a web page, or the address `https://conan.io/center` | The address answered with a web page, not as a Conan remote. ConanCenter's remote is https://center2.conan.io/. |
| `conan_no_capabilities` | a `200` without `X-Conan-Server-Capabilities` | The address answered, but not as a Conan remote: its ping names no capabilities. |
| `conan_no_revisions` | capabilities without `revisions` | The remote does not support revisions, a requirement of Conan 2. It may be a server for Conan 1. |

- **The probe** (R-REPO-065, Q-CONAN-52): `HEAD` of a recipe revision's `conanfile.py`; it names the revision's `conanmanifest.txt` and
  `conanfile.py`, and its download is every recipe file the revision's `files` answer names, the manifest first and `conan_sources.tgz`
  among them (Q-CONAN-61).
- **The catalogue** (R-CUR-007, Q-CONAN-25): `Lookup` by exact name through `v2/conans/search?q=<name>/*` (the name's versions, newest
  first by Conan's order), its text read as a name, a reference, a command of the client or a recipe's page on conan.io (Q-CONAN-60), a
  name outside R-CONAN-003 refused `422 validation_failed` before any request; `Search` through `q=*<term>*`, one request, each name once
  with its newest version, the name the text spells first, then by name, the first 100 names with their total (Q-CONAN-59); a text with a
  character no name has finds nothing and asks nothing; an answer is read up to 100,000 references, charged to the memory guard
  (Q-CONAN-34970); a remote whose search answers `404`, `405`, `410` or `501` offers none for the
  cache period (R-CUR-008). `VersionProbe` reads the version's `latest` and names the revision's `conanmanifest.txt` and `conanfile.py`.
- **The shadowing check** (R-REPO-048, Q-CONAN-62) asks the upstream's search for `<name>/*` and reads the answer: served when it holds a
  reference of the name, not served when it holds none or answers `404` or `410` (ConanCenter answers `200` with no result for a name it
  does not have [V-live 2026-12-20]), undetermined for anything else, a list of more than 100,000 references with none of the name among
  those read included.
- **The mirror** (R-REPO-051, Q-CONAN-61): `names` only, the names the include patterns name literally; a pass's plan is, for each version
  the version bounds and the delivery rules keep (R-REPO-052), newest first by Conan's order, the newest recipe revision with every recipe
  file its `files` answer names; a version outside the bounds costs no request. Binaries are fetched by clients, not by the mirror
  (H-4350).

Acceptance criteria:

- Unit (`conan`): the hint for a web page, a `200` without the header, capabilities without `revisions`, ConanCenter's header (none);
  the search's names and its order; the references it reads and their charge (`TestR_CONAN_020_ASearchReadsReferencesUpToItsBound`); the lookup's texts; the shadowing probe's verdicts: a list
  past the bound that names the package among those read is served, one that does not is undetermined
  (`TestR_CONAN_020_AShadowingCheckPastTheBoundIsServedOrUndetermined`).
- Kit: the probe and the catalogue's cases, the search of a part of a name among them; a mirror pass and a download ahead store the same.
  Integration (`conanremote`): a mirror pass with `include: ["tiny"]` stores every recipe file and asks for no other name; a first upload
  of a name the remote serves `403 shadows_remote_package`, one it does not serve taken.

## The virtual class

### R-CONAN-021 · Virtual: `latest` from the first member, revisions merged, files from the member that holds them
Priority: **P2** · Covers: PKG-CONAN-012

Status: **Built** (CONAN-8: [virtual.go](../../../internal/formats/conan/virtual.go),
[virtual_read.go](../../../internal/formats/conan/virtual_read.go); unit `TestR_CONAN_021_TheMergesOfAVirtualRepository`,
`TestR_CONAN_021_TheAnswersOfAVirtualRepository`, the kit's merge, integration
`TestR_CONAN_021_To_R_CONAN_024_AVirtualRepositoryServesConan`; Conan 2.35.0 installed, listed, searched and removed through a virtual
over a local and a remote on 2026-12-20 [V-run]). Every JSON answer is the engine's merge, `latest` too (Q-CONAN-67); a file below
`metadata/` is the first member's that has one (Q-CONAN-68).

```mermaid
flowchart LR
  c["conan install, list, search"] --> v["virtual"]
  v -- "claims first" --> l["local member<br/>held revisions"]
  v --> r["remote member<br/>upstream's answer + held"]
  l --> m["merge<br/>union per revision and binary,<br/>else the first member's"]
  r --> m
  u["conan upload, remove"] --> v2["virtual"] --> t["deploy target<br/>else 405"]
```

After claims (R-REPO-023), in the members' resolution order (tier, position, R-REPO-019), per reference (Q-CONAN-26, Q-CONAN-27):

| Answer | From |
|---|---|
| `latest` of a recipe | the first member that holds the reference (strategy `FirstMatch`), as the client's own first remote wins without `--update` [V-doc] |
| `revisions` of a recipe | the union over the members, each revision once, from the first member that holds it, newest first: a revision a lockfile pins in any member is found |
| a recipe revision's `files` and files | the first member whose `revisions` hold it |
| the binary search of a recipe revision | the union by `<pkgid>`, each binary's entry from the first member that holds it (a local's own builds beside a remote's for the same revision) |
| a binary's `latest`, `revisions`, `files` and files | the first member that holds the binary under that revision |
| the binary search of a version (no revision) | that of the virtual's `latest` |
| `v2/conans/search` | the union of the members' answers, each reference once, sorted; a recipe is left out of a member by its exact name (Q-CONAN-1190) |

- **Claims decide first**: a name a local member holds is claimed, so no remote member is asked for it; a public recipe of the same name
  adds no revision and no binary (dependency confusion). The binaries a remote holds for a revision a claimed local also holds are not
  served: a team that uploads a missing configuration of a public recipe uploads every binary it needs, or a holder of `manage` removes the
  name's claim (R-REPO-023).
- A member that cannot answer is left out and the merge goes on, marked partial (R-REPO-020); a caller who may not fill a remote member
  sees its stored revisions only (R-AUTHZ-008); a name the caller may not read in a member is left out (R-AUTHZ-009). A remote member
  whose upstream deleted the reference gives what it holds, its stored answer only where it holds nothing (R-REPO-079, Q-CONAN-51).
- The virtual's metadata cache (R-REPO-020) keeps a merged answer for its period; a local member's upload drops the name's merged answers.

Acceptance criteria:

- Unit: the merges over fakes: a revision from the first member over parts in any order, the union of binaries, a member that cannot
  answer, a restricted member.
- Integration (`conanvirtual`, a local and a remote on the stub): `latest` of a name in the local from the local; of a name the stub
  holds from the stub; a revision pinned in the stub found in `revisions`; a claimed name never asked of the stub.

### R-CONAN-022 · Virtual: uploads go to the deploy target
Priority: **P2** · Covers: PKG-CONAN-012

Status: **Built** (CONAN-8: `writeTarget` of [virtual.go](../../../internal/formats/conan/virtual.go), the route's classes in
[routes.go](../../../internal/formats/conan/routes.go); unit `TestR_CONAN_022_AWriteWithoutADeployTargetIs405`, integration
`TestR_CONAN_021_To_R_CONAN_024_AVirtualRepositoryServesConan`; `conan upload` and `conan remove` through a virtual on 2026-12-20 [V-run]).

- A `PUT` below `<virtual>/v2/conans/…` goes to the virtual's deploy target as an upload to that local repository, with its checks and the
  shadowing check (R-REPO-048); a `DELETE` likewise; without a target both answer `405` (R-REPO-021).
- The client asks the virtual whether a revision exists before it uploads [V-doc]: a revision another member already lists is skipped by
  the client as "already in server" and is not copied to the target (Q-CONAN-28); a binary of such a revision is then refused by
  R-CONAN-011's rule with its sentence. Who wants it in the target copies it there in Quader (R-CONAN-015) or uploads to the target's
  own URL; the first version of a name a remote serves needs `manage` either way (R-REPO-048).

Acceptance criteria:

- Integration (`conanvirtual`): an upload through the virtual lands in its target and is listed by the virtual; without a target `405`.

## Clients and screens

### R-CONAN-023 · The `conan` client
Priority: **P2** · Covers: PKG-CONAN-007

Status: **Built** (CONAN-11: each difference proven on the kind cluster by the e2e set `conan`,
[conan_test.go](../../../test/e2e/conan_test.go) `TestR_CONAN_023_ConanClients` and `TestR_CONAN_023_ConanCases`, with Conan 2.35.0).

| Client | Reads | Writes | Its own difference |
|---|---|---|---|
| `conan` 2.x (tested: 2.35.0, the pin of the client image) | the ping, the login routes, the recipe search, every JSON answer and file of a reference it resolves | uploads and removes | the login that trades the token for itself and keeps it in `.conan.db`; `401` makes it log in from the environment, where a refused token ends it, or from a prompt, or stop non-interactively; `--update`; lockfiles that read `revisions`; files uploaded in name order with the manifest last |
| `curl` | files | — | Basic or Bearer by hand |

- Conan 2.0 and later read every route this page serves [I: the routes and the capability `revisions` are those of 2.0's server API v2];
  the plain path names Conan 2.35.
- Quader ships no wrapper around Conan (PKG-CONAN-014): `conan` is the plain path, and `conan remote add` is the one command a companion
  client would run (Q-CONAN-35).

Acceptance criteria: R-CONAN-030's e2e set.

### R-CONAN-024 · Lockfiles and revisions through Quader
Priority: **P2** · Covers: PKG-CONAN-007, PKG-CONAN-008

Status: **Built** for the class local (CONAN-4: the pinned revision is in `revisions` with its time and its files are served; unit
`TestR_CONAN_006_TheJSONAnswers`, integration `conanlocal`) and the class remote (CONAN-6: unit
`TestR_CONAN_017_AHeldRevisionStaysListed`, integration `conanremote`); Conan 2.35.0 installed from a lockfile through both on 2026-12-20
[V-run]; and the class virtual (CONAN-8: the union of R-CONAN-021, unit `TestR_CONAN_021_TheAnswersOfAVirtualRepository`, integration
`conanvirtual`); and the e2e case (CONAN-11: R-CONAN-030's case 1, `TestR_CONAN_023_ConanCases`).

- **A lockfile made through Quader** pins `<rrev>%<time>` with the time of R-CONAN-005; the time of a revision never changes, in no class
  (Q-CONAN-19), so a lockfile made today reads the same pin tomorrow.
- **An install from a lockfile** finds the pinned revision in the `revisions` answer: a local's, a remote's (upstream's list and held
  revisions), a virtual's union (R-CONAN-021). A pinned revision that was deleted is absent, and the client says so.
- **Binaries are not pinned** by Conan [V-run]: an install from a lockfile takes the binary's `latest` under the pinned revision.

Acceptance criteria:

- Integration (`conanvirtual`): a revision older than the virtual's `latest` is in `revisions` and its files are served.
- e2e (`conan`): R-CONAN-030's case 1.

### R-CONAN-025 · Setup snippets and guide
Priority: **P2** · Covers: PKG-CONAN-003, PKG-CONAN-014

Status: **Built** (CONAN-10: [setup.go](../../../internal/formats/conan/setup.go) and its guide [guide.go](../../../internal/formats/conan/guide.go)
with the sections under [guide/](../../../internal/formats/conan/guide/), the client in
[clients.ts](../../../web/src/app/features/setup/clients.ts); unit `TestR_CONAN_025_TheSnippetsOfEveryClassAndAPublicRepository`,
`TestR_CONAN_025_TheGuideGivesACIJobItsLines`, kit check 8; renders `setup-conan-virtual`, `setup-conan-local`).

The client setup (R-API-030) gives each class its snippets (Q-CONAN-35); the token is typed at Conan's own hidden prompt or read from the
environment, never written into a command, a URL or a file the snippet writes:

| Class | Configure | Credential | Install | Upload |
|---|---|---|---|---|
| Virtual or remote | `conan remote add quader <remote> --index 0` and `conan remote disable conancenter` | `conan remote login quader <user>`, the token at Conan's password prompt; with the credential in a variable `CONAN_LOGIN_USERNAME_QUADER` and `CONAN_PASSWORD_QUADER` from it, then `conan remote auth quader` | `conan install --requires=<name>/<version> -r quader`, or the form **With a lockfile**: `conan lock create` and `conan install --lockfile=conan.lock` | `conan upload "<name>/<version>" -r quader -c` (a virtual) |
| Local | `conan remote add quader-local <remote>` | the same with `QUADER_LOCAL` | the same (Q-CONAN-71) | `conan upload "<name>/<version>" -r quader-local -c` |

- **The remote's name** in the commands is the key with every character but letters, digits, `-` and `_` written `-` *(example: `quader`
  stands for it above; the key `conan.all` is the remote `conan-all` and the variables' `CONAN_ALL`)*; the environment variables write it in upper case with `-` as `_`, as Conan reads them [V-doc].
- **A public repository** gets the configure and install lines without the credential lines; an upload still logs in.
- **Left out of the plain path**, each with its reason in the guide: `conan remote login -p <token>` (the token in the shell's history and
  the process list), `credentials.json` (the token in a file the snippet would write), `conan remote add --insecure` (no TLS check), a
  second remote ConanCenter beside the virtual repository over it (Conan would take a name from whichever answers first).
- **CI**: the guide's GitLab CI and GitHub Actions lines set the two variables from the CI's secret, `core:non_interactive=True` so a
  missing credential fails at once; a job with a CI identity's token sets the password from it in its script. They lock with
  `conan lock create` before `conan install --lockfile`.
- **The guide** (R-UI-049) explains the plain path once: one remote over the virtual repository, ConanCenter disabled, the organization's
  recipes and binaries uploaded by CI, lockfiles for reproducible builds, and that the token lands in Conan's `.conan.db` (H-4347).

Acceptance criteria:

- Unit (`conan`, `TestR_CONAN_025_…`): every snippet for the three classes and a public repository; no snippet holds the token in a URL,
  an argument or a written file; the remote's name and the variables of the key `conan.all`.
- Web unit and the renders `setup-conan-*` (R-CONAN-026).

### R-CONAN-026 · The screens of a Conan repository
Priority: **P2** · Covers: PKG-CONAN-001

Status: **Built** (CONAN-9: the view data and, on the version's tab **Details**, **Package details** with the recipe's facts, the links,
**Dependencies** by kind, **Used by** and the mark of an unchecked archive; CONAN-10: the tab **Revisions** (Q-CONAN-72) with the members
`revisions`, `pending` and `upstream` of [view.go](../../../internal/formats/conan/view.go),
[conan-facts.ts](../../../web/src/app/views/packages/conan-facts.ts) and the version page's template; unit
`TestR_CONAN_026_AVersionNamesItsUnfinishedUploads`, web unit `conan-facts.spec.ts`, integration `conanlocal`; renders `conan-*`;
CONAN-12: **Delete** of a revision and a binary (R-CONAN-015) and the column **Signature** (R-CONAN-029) on the tab **Revisions**; CONAN-13:
R-REPO-079's mark on a remote's revision and binary there, `upstreamGone` of [view.go](../../../internal/formats/conan/view.go), web unit
`conan-delete-act.spec.ts`, render `package-version-conan-gone`).

By the owner's "simple by default" ([R-UI-067](../api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)):

- **New Conan repository** offers local, remote and virtual. Local: the key. Remote: the key, **Upstream URL** with
  `https://center2.conan.io/` in the field and **ConanCenter** as the one-click choice, **Authentication** at None and **Test connection**
  beside the URL with its stages (R-UI-288) and the hint of R-CONAN-020. Virtual: the key, **Members** and **Deployment target**. Periods,
  mirror, delivery rules and notes stay in the details.
- **No upload on the screen**: a Conan revision is uploaded by the client (Q-CONAN-14); the page shows the upload's snippet.
- **A version's page** (`zlib/1.3.1`, `hello/1.0.0@acme/stable`) shows **Package** (description, license, homepage, the recipe's URL, topics,
  package type, the Conan version the recipe needs, read from `conanfile.py`, R-CONAN-027), and the tab **Revisions** (Q-CONAN-72): the
  recipe revisions newest first, at most 20, each named by its time ("Uploaded 19.12.2026 11:37:00 (Sat.)", a remote's "Published …"),
  the newest marked **Latest**, with its binaries' count and **Show**; of the revision shown its recipe files by their names
  (`conanfile.py`, `conanmanifest.txt`, `conan_export.tgz`, `conan_sources.tgz`, a `metadata/` file by its path in the revision), each its
  download, and **Binaries**, one row each named by its configuration (Q-CONAN-31): operating system, architecture, compiler and its
  version, build type and the options that differ from the recipe's defaults (`Linux · x86_64 · gcc 13 · Release · shared`), so two
  binaries that differ in another setting alone (`compiler.cppstd`, `compiler.libcxx`, `compiler.runtime`) read alike and their details,
  which list every setting and option, tell them apart; the defaults are the newest recipe revision's for an older one's binaries too, and
  an option whose default the recipe does not write as a literal is always named; with its time and size and its files' downloads under its
  name; for a holder of `delete` **Delete** at the end of each revision's and binary's row (R-CONAN-015, Q-CONAN-76), and the column
  **Signature** while a revision is signed (R-CONAN-029, Q-CONAN-77); a remote's revision, or a binary's newest package revision, that its
  upstream no longer lists carries the version's mark **No longer upstream** (R-REPO-079, Q-CONAN-79); a revision a cleanup rule has
  scheduled carries the badge **Deletion scheduled** with **Keep** (R-STOR-041); **Unfinished uploads** (R-CONAN-014) below;
  **Dependencies** as the recipe declares them (`requires`, `tool_requires`, `test_requires`, each with its range), linked to their pages
  where the repository holds them; **Install** with `conan install --requires=<name>/<version> -r <name>`. A recipe deprecated by its own
  `deprecated` attribute carries the deprecation mark with its replacement (R-API-085).
- **Hashes are details** (R-UI-283): the recipe revision, the package ID, the package revision and the manifest's sums stand in the
  revision's and the binary's details with a copy action, never as a column, a title or a link's text. A revision in scm mode shows its
  commit there as well.
- **Metadata files** and the signing plugin's files are listed among the revision's recipe files by their path in the revision.
- Package lists, the search and the suggestions find packages by name and by description (R-API-062).
- Every view reads again by itself (R-UI-213), every load shows the spinner (R-UI-217), the page has one scrollbar (R-UI-215): a revision
  with many binaries grows the page.

Acceptance criteria:

- Renders `conan-*` (both schemes, 390, 1,024 and 1,440 px): a version with three revisions, twelve binaries of ConanCenter's shape and
  six dependencies; a deprecated recipe; a version with user and channel; an unfinished upload; the three creation flows; the connection
  test's hint; the tab **Revisions** as a holder of `delete` with a signed revision and the question of a revision's **Delete**; a remote's
  tab **Revisions** with one revision and one binary its upstream no longer lists; the tab **Revisions** with revisions a cleanup rule has
  scheduled.

## Scanning, exposure, signatures and the Bastion

### R-CONAN-027 · Recipe facts, dependencies, cleanup, quotas, malware; no advisories and no runtime
Priority: **P2** · Covers: quader-only

Status: **Built** (CONAN-2: the recipe reader, [recipe.go](../../../internal/formats/conan/recipe/recipe.go),
[tokens.go](../../../internal/formats/conan/recipe/tokens.go), [literal.go](../../../internal/formats/conan/recipe/literal.go), unit
`TestR_CONAN_027_*`, fuzz target `FuzzR_CONAN_027_Read` (Q-CONAN-82); CONAN-9: the facts kept per recipe revision, the view data, the search, the deprecation, the dependencies,
[view.go](../../../internal/formats/conan/view.go), [dependencies.go](../../../internal/formats/conan/dependencies.go),
[cleanup.go](../../../internal/formats/conan/cleanup.go), [facts.go](../../../internal/formatdata/conan/facts.go), unit
`TestR_CONAN_027_*` of the format and of `formatdata/conan`, the kit's ranges and lines, integration
`TestR_CONAN_027_To_R_CONAN_028_TheFactsOfARecipeAndAnEndpoint`).

- **Recipe facts** (Q-CONAN-30) are read from `conanfile.py` as written, never run: a bounded reader of Python's tokens (at most 1 MiB of
  UTF-8, 200 brackets open, 65,536 tokens a statement, strings of every Python form with f-strings as Python 3.12 reads them, comments,
  brackets, continuation lines) takes the module's `required_conan_version` and, in the class Conan takes (the first top-level class whose
  bases name `ConanFile` and whose name does not start with `_`), the class attributes `name`, `version`, `license`, `description` (with
  implicit concatenation), `homepage`, `url`, `author`, `topics`, `package_type`, `settings`, `options`, `default_options` and
  `deprecated`, each only when its value is a literal (strings, numbers, `True`, `False`, `None`, tuples, lists, dicts and sets of them; an
  f-string without a field is its text). The last assignment at the class's level wins; a value computed by code, and an attribute
  assigned under a condition or changed in place at the class's level, is left out, and the page shows
  no such field; the client's own resolution is unaffected. A recipe the reader cannot read has no facts
  and is never refused for it (Q-CONAN-41). The facts are kept as JSON in the recipe revision's row when it completes, from the
  `conanfile.py` the check read; a copy takes the source's (Q-CONAN-63). A version's facts, its search by description and topic, its
  deprecation and its dependencies are those of its newest recipe revision the repository holds: none where the reader cannot read that one,
  also when an older one had them.
- **Dependencies** (R-API-086): the literal entries of `requires`, `tool_requires`, `test_requires` and `build_requires` attributes and the
  calls `self.requires("…")`, `self.tool_requires("…")`, `self.test_requires("…")` and `self.build_requires("…")` whose first argument is a
  literal string, Conan's traits after it as keywords (`self.requires("fmt/10.2.1", transitive_headers=True)`), anywhere in the file, each
  with its kind and its range, each kind and reference once, shown "as declared in the recipe", conditions not evaluated; a requirement
  built from a variable is missing. `DependencyRanges` answers `RangeHolds` for a candidate the range admits and `RangeOutside` for one it
  does not (R-CONAN-004): a range in brackets by its conditions and its own `include_prerelease`, a version by its text, a requirement and a
  candidate of one user and channel. A row keeps the version or the range with `@user/channel` and without the revision. The rows are
  written when the newest recipe revision of a version may change: its completion, a remote's fill, a removal, a restore and a copy.
- **What an installation runs** ([api-and-ui.md](../api-and-ui.md) R-UI-221): a version is a recipe, which runs at its installation, also where a
  binary is installed. The page of every version says so.
- **Deprecation**: `deprecated = True` or a replacement's name marks the version deprecated (R-API-085), read-only: the recipe says it.
- **Cleanup rules** read R-CONAN-004's order; `VersionLiner` gives major, minor and patch, the first three items of the main part that are
  numbers (`1.2` is `1.2.0`; `1.2.x` is major 1, minor 2), and a version with user and channel is a line of its own per user and channel
  (`acme/stable`), since Conan resolves a requirement only among one user and channel (Q-CONAN-65). A version whose first item is no number
  has no line. A rule removes a version with every revision, or with `keepNewestRevisions` each version's recipe revisions but its newest
  N by their time, each with its binaries ([storage.md](../storage.md) R-STOR-038, Q-CONAN-10510). Quotas count every file.
- **The names of the folders** ([api-and-ui.md](../api-and-ui.md) R-UI-283, Q-UI-143390): the layout names the folder of a recipe revision,
  of a package and of its revision by a hash (R-CONAN-005), so the answers that list files carry what tells each from the folders beside it.
  A package's folder has the package's settings and options as its `label`, "Linux · x86_64 · gcc 13 · Release", with a number behind
  them where two packages of one recipe revision have the same; a package of neither has none. A revision's folder has the revision's time
  as `revisedAt`, a package's folder the time of its newest revision. Built: `FileNames` of
  [file_names.go](../../../internal/formats/conan/file_names.go), `FolderTimes` of
  [folder_times.go](../../../internal/items/folder_times.go), unit `TestR_CONAN_027_APackagesFolderIsNamedByItsConfiguration` and
  `TestR_UI_283_TheFoldersNamedByARevisionsHash`, integration
  `TestR_CONAN_027_TheFolderOfARevisionAndOfAPackageCarryWhatNamesThem`.
- **Malware**: every stored file is scanned and gated as every stored file (R-MAL-013); the scanner unpacks the gzip, xz and Zstandard streams
  of the archives ([malware-scanning.md](../malware-scanning.md) R-MAL-007 [V]). A held file answers `403` with R-CONAN-010's body (R-MAL-016's row).
- **No advisories** (Q-CONAN-32): OSV holds no Conan data [V-live], so the format declares no ecosystem; a Conan repository is not covered
  (`ecosystem_not_imported`); `conan audit` asks its own provider, which Quader does not serve (H-4345, H-4346). R-VULN-003's sentence of
  ecosystems OSV lacks names Conan (made with this page).
- **No runtime** (Q-CONAN-33): `required_conan_version` names the client, not a runtime with an end of life.

Acceptance criteria:

- Unit (`conan/recipe`): ConanCenter's `zlib` `conanfile.py` (4,160 bytes, MIT) gives its facts; a computed attribute left out; a
  `self.requires` with a variable left out; triple-quoted, raw and f-strings; the bounds, with 65,000 strings side by side joined in
  linear time (13 ms, 2.3 s before). Unit (`conan`): the kit's ranges and lines,
  `DependencyRanges` over `[>=1.2 <2]`, `[~1.2]`, `[^1.2 || >=3]`; the view data of a recipe with two binaries; the newest revision; a
  remote's fill; the configuration's name. Unit (`formatdata/conan`): the rows of the dependencies.
- Integration (`conanlocal`): the version's facts, the search by description, topic and deprecation, the dependents of a required
  version, and the downloads of every recipe revision's `conanfile.py`; a cleanup rule that keeps the newest revision of a version
  schedules the older one, shown on its binary's files, and the execution deletes it with its binary into the trash can.

### R-CONAN-028 · Endpoint exposure
Priority: **P2** · Covers: quader-only

Status: **Built** (CONAN-9: [exposure.go](../../../internal/formats/conan/exposure.go), the kit's checks 29 and 35, integration
`TestR_CONAN_027_To_R_CONAN_028_TheFactsOfARecipeAndAnEndpoint`).

The format implements `Exposure()` (R-EP-018), so its repositories can be served on an endpoint with `exposure: rules` (Q-CONAN-36):

| Dimension (R-EP-012) | For Conan |
|---|---|
| `packages` | globs over the name |
| `versions` | globs over the version as Quader names it (`1.3.1`, `1.3.1@acme/stable`), and `range`: a Conan range of R-CONAN-004 without brackets, at most 256 bytes (`>=1.2 <2`) |
| `prereleases` | a version with a pre-release part |
| `distTags` | none: Conan has no tags |

- Filtered: every JSON answer (a hidden version is absent from the search and its routes answer `404`) and every file below it, on a
  local, a remote and a virtual alike: `readable` of [filter.go](../../../internal/formats/conan/filter.go) applies the endpoint's view to
  the local's search, to the remote's search passed through and to each member's search of a virtual, and a remote's file is decided by
  the view before it is fetched. The kit's check 35 holds the virtual's search to it (`exposedVirtual` of
  [virtual_test.go](../../../internal/formats/conan/virtual_test.go)).
- A `range` takes the version part alone: `>=1.2 <2` admits `1.3.0@acme/stable`; globs over the version tell users and channels apart.

Acceptance criteria:

- Integration (`conanlocal`): an endpoint whose rule admits `>=1.1` lists `1.1.0` and not `1.0.0` in the search and answers `404` for
  `1.0.0`'s `latest`.

### R-CONAN-029 · Signatures and the Bastion
Priority: **P2** · Covers: quader-only

Status: **Built** for a local repository (CONAN-3: the Bastion's facts, [bastion.go](../../../internal/formats/conan/bastion.go); CONAN-5: the
receipt attestation and the plugin's mark, [signatures.go](../../../internal/formats/conan/signatures.go),
[pkgsign](../../../internal/formats/conan/pkgsign/pkgsign.go), [conanplugin](../../../internal/signatures/scheme/conanplugin/conanplugin.go); kit,
unit `TestR_CONAN_029_*`, integration `conanlocal`; CONAN-12: the mark on the tab **Revisions**,
[conan-signature-mark.ts](../../../web/src/app/views/packages/conan-signature-mark.ts), web unit `conan-delete-act.spec.ts`, render
`package-version-conan-delete`).

- **Signatures** (R-SIG-022, Q-CONAN-34): the format declares no scheme Quader verifies. The files a package signing plugin writes into a
  revision's `metadata/sign/` are kept and served as metadata files (R-CONAN-013); where `pkgsign-signatures.json` is present the revision
  is shown with **Scheme not supported** and the plugin's `method` and `provider` as R-SIG-002 says of a scheme Quader does not read
  (H-4349), in the column **Signature** of its row on the tab **Revisions**, a binary's row for a package revision (Q-CONAN-77): the kind "package signing plugin" of the role `publisher`, on the revision's `conanmanifest.txt`. The file is the uploader's, so
  it is read within bounds: 256 KiB, the first 16 signatures, names of at most 64 printable characters; one that is not the plugin's JSON is
  shown as malformed. The signature gate judges no Conan file (R-SIG-063).
- **The receipt attestation** (R-SIG-044): every file of a revision but its `metadata/` files, under the package's name and version.
- **The Bastion** (bastion.md) serves a Conan repository by its rules alone: files below a revision are Downloads, immutable, with
  `Content-Length` and a strong `ETag` of their SHA-256; the JSON answers are documents with their `ETag` and `304`; `metadata/` files are
  documents; `v1/ping` is Computed; the login routes and the recipe search are `Volatile`, passed through; an upload or a delete is refused
  `403 read_only` in the shape `text` without the body being read. The Bastion's limits, its block and its failed-authentication timeout
  tell a wait of at most 30 s (R-CONAN-010).

Acceptance criteria:

- Kit: the signature declaration and the Bastion facts. Integration (`conanlocal`): a revision with the plugin's two files is marked.

## Tests

### R-CONAN-030 · Test suites and their cost
Priority: **P2** · Covers: quader-only

Status: **Partly built** (each package lands its own cases; CONAN-1 to CONAN-5: the leaves, the kit, the renderers and the cases of
[conanlocal](../../../test/integration/conanlocal/local_test.go) for uploads, reads, removals, restores and copies; CONAN-6: the kit with
the class remote and [conanremote](../../../test/integration/conanremote/remote_test.go), a copy out of the remote among its cases; CONAN-7: the catalogue's units and the cases of
R-CONAN-020 in [conanremote](../../../test/integration/conanremote/catalogue_test.go); CONAN-8: the kit's merge and
[conanvirtual](../../../test/integration/conanvirtual/virtual_test.go); CONAN-11: the e2e set `conan`,
[conan_test.go](../../../test/e2e/conan_test.go), its client image `test/e2e/conanclients` and the stub in the cluster
`deploy/dev/conanstub.yaml`).

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | references, versions and ranges (Conan's tables), the manifest and its hash, `conaninfo.txt`, the archive check, the recipe reader, the renderers, the search's pattern rule, the merges, the hint, the snippets, the range; the kit's checks | strings, manifests and tars of a few hundred bytes built in the test; ConanCenter's `zlib` recipe and manifest (4,349 bytes), a revision Conan 2.35.0 wrote in three compressions (4,228 bytes) and a recipe of every form the reader reads (2,204 bytes) as fixtures | about 5 |
| Integration `conanlocal` | R-CONAN-002 to R-CONAN-016, R-CONAN-027 (the facts, the search, the dependents, the downloads), R-CONAN-028, R-CONAN-029 | recipes of one header and binaries of one file, under 1 KB each, built in the test | about 7 |
| Integration `conanremote` | R-CONAN-017 to R-CONAN-020 | the counting stub `test/conanstub` with two recipes of one file and one binary each | about 4 |
| Integration `conanvirtual` | R-CONAN-021, R-CONAN-022, R-CONAN-024 | the same, a local member and three uploads | 4.9 [V] |
| e2e `e2e (conan)` | two cases, one per thing the client does differently (R-CONAN-023) | the client image (Python and Conan 2.35.0); two header-only recipes; the stub as upstream | the step 79 s on a developer machine under a load of 13 to 27, its tests 17 s [V-run 2026-12-21]; the leg about 8 runner-minutes [I] |

- **The e2e cases** (Q-CONAN-37), in the client pod with `CONAN_HOME` in the test's directory, the stack's CA as the client's
  `core.net.http:cacert_path`, a profile written by the test (no compiler: the recipes are header-only), and one remote `quader` over the
  virtual repository (a local as deploy target and a remote of the stub) with `conancenter` disabled: (1) the token in
  `CONAN_LOGIN_USERNAME_QUADER` and `CONAN_PASSWORD_QUADER`; `conan create` of `acme-hello/1.0.0`, whose `requires` names the stub's
  `tiny/[>=1.0 <2]`; `conan upload` through the virtual; `conan lock create`; the cache removed; `conan install --lockfile` brings both
  recipes and binaries; a second revision of `acme-hello` uploaded; `conan install --update` takes it while the lockfile's install keeps
  the first; (2) the same install with a revoked token stops on Quader's `401`: from the token kept in `.conan.db` with "Conan
  interactive mode disabled" (`core:non_interactive=True`), from the environment with `Wrong password for user "e2e-conan"` and
  "Authentication error in remote 'quader'" [V-run 2026-12-21] (Q-CONAN-75). The stub runs in the cluster (`conanstub`) and serves
  `tiny/1.0.0` as `conan create` writes it, its revisions those of Conan 2.35.0 [V-run]; no request leaves the cluster.
- The set is `conan`; it runs on a push only when Conan's own files change (the word rule of `.github/scripts/e2e-legs.sh`, which matches
  no tracked file below `internal/` and `cmd/` today [V]), and in the nightly as `format-conan`. Its client image is built from the
  official Python image the PyPI set pins (`E2E_PYPICLIENTS_IMAGE` of [versions.env](../../../tools/versions.env) [V]) with Conan of the pin
  `E2E_CONANCLIENTS_CONAN_VERSION` and its dependencies at the versions of a constraints file, as the PyPI client image is built, with the
  forwarder of every client image (`test/e2e/conanclients`, the set `conan` of `.github/scripts/client-images.sh`).
- **Not a test**: the client's behaviour against a `409` or `413` (its retry, the hidden body) and the login's prompt were logged on
  2026-12-19 [V-run] and are proven in the integration tier with the requests as Conan sends them.

## Changes to other pages

Made in this change: the preset's row in R-REPO-062's table and the sentence on its probe
([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row ([signatures.md](../signatures.md)); Conan in R-VULN-003's
sentence of ecosystems OSV lacks ([vulnerability-scanning.md](../vulnerability-scanning.md)); the page's rows in
[spec/README.md](../README.md). Made by CONAN-3: R-ARCH-003's tree, R-API-079's row, R-AUTH-033's row and R-AUTHZ-034's row. Made by
CONAN-4: R-STOR-071's row. Made by CONAN-5: R-MAL-016's row, R-SIG-044's and R-SIG-063's rows, R-STOR-019's list and the copy's path in
R-ARCH-008's contract. Made by CONAN-6: R-REPO-079's row, R-REPO-065's probe row, R-REPO-066's preset repository, R-OPS-049's row, the
guide `conan` and the lookup's row of R-CUR-029 ([remote-curation.md](../remote-curation.md)). Made by CONAN-7: R-OPS-049's mirror, the lookup's rows of R-CUR-029 and the hint `conanSearch` in
Q-CUR-166's table ([remote-curation.md](../remote-curation.md)); the header of a probe's answer in R-ARCH-008's contract block
([architecture.md](../architecture.md) Q-ARCH-1406). Made by CONAN-9: the formats R-EP-018 names
([endpoints.md](../endpoints.md)); R-API-079's row and the fetch rule `FetchLeadName` of R-ARCH-008's contract
([architecture.md](../architecture.md) Q-ARCH-1407); the trash can's `revisedAt` ([api-and-ui.md](../api-and-ui.md) Q-UI-2432); the
quota's answer of R-STOR-029 ([storage.md](../storage.md)). R-VULN-038 needs no change: the format declares no runtime, the row `conan: nil`
of `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed`.

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-CONAN-004 | P2 | Conan 1 as a legacy client (Q-CONAN-2): no reason found to serve it; Conan 1's revisionless routes and its login are not served, and a Conan 1 client with revisions enabled is not tested. |
| PKG-CONAN-009 | P2 | The migration of revisionless packages (Q-CONAN-2): Quader never stored any, and an import of another server's content is no part of this page. |
| PKG-CONAN-013 | Later | Scanning C and C++ builds and the vendor attribute of a recipe: OSV holds no Conan data (Q-CONAN-32), and builds are not Quader's ([vulnerability-scanning.md](../vulnerability-scanning.md)). |

## Security notes

- **The token the client keeps is the user's own.** `authenticate` hands back the token it was sent (R-CONAN-008), and Conan stores it in
  `$CONAN_HOME/.conan.db` without encryption [V-doc]; revoking the token ends every client's access at once. The setup keeps it out of
  commands, URLs and written files (R-CONAN-025), and the guide says where Conan keeps it (H-4347).
- **A revision is what its identity says.** Quader checks a revision's manifest against its hash, `conanfile.py` and `conaninfo.txt`
  against the manifest and every archive member against it, at an upload and at a remote's fill (R-CONAN-012, R-CONAN-018), so a
  lockfile's pin names the bytes Quader serves. Conan's identity rests on MD5: the check finds damage and a mismatched upload, not a
  collision someone crafted; who can upload can upload any new revision anyway (`deploy`). One exception carries a mark, which the
  version's page shows: a remote's archive past the bounds of the check (H-4391, Q-CONAN-66).
- **An upstream's answers are untrusted input**: read within 4 MiB (a binary search 16 MiB) and 100,000 entries, every name, reference and revision held to
  Conan 2's form, rendered anew and never passed on; an error names the reference asked for, never the upstream's address.
- **A revision never changes** once complete (R-CONAN-013); only its `metadata/` files do, with `overwrite`.
- **Dependency confusion.** A virtual repository answers a name a local holds from the local alone (R-CONAN-021, R-REPO-023), and the first
  upload of a name a remote serves is a `manage` holder's decision (R-REPO-048). The setup disables ConanCenter beside the virtual
  repository, so the client asks Quader alone (R-CONAN-025).
- **Anonymous callers are challenged** for what they may not read (`401`, never `404`), so a private repository's names stay hidden and
  the client is asked to log in (R-CONAN-009).
- **Archives and recipes are untrusted input**: archives read in a stream within bounds, never extracted (R-CONAN-012); `conanfile.py` is
  tokenized, never run (R-CONAN-027).
- **No reference leaves Quader for advisories**: Quader serves no `conan audit` provider and forwards nothing (H-4346).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-CONAN-1 · A format of its own at `/api/conan/`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: files of shared packages named after a format start its e2e leg by the word rule of `e2e-legs.sh`
([e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) [V]); the word `conan` matches no tracked file below `internal/` and `cmd/` today [V].

| Option | For | Against |
|---|---|---|
| (a) ID `conan`, directories `internal/formats/conan` and `internal/formatdata/conan`; a shared package's file for the format carries the word `conan` (chosen) | The client's name, which the catalogue and every C and C++ developer use; the word rule works as it is | — |
| (b) ID `cpp` or `conancenter` | The language; the public registry | A format is named by its client; ConanCenter is one upstream |

**Choice:** (a). **Applied in the spec:** R-CONAN-001, R-CONAN-030.

### Q-CONAN-2 · Conan 2 only; no Conan 1 and no revisionless layout

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the brief puts Conan 1 out of scope unless the research shows a reason. Conan 2 refuses a remote without `revisions` [V-doc]; its
default remote is ConanCenter's `center2.conan.io` [V-doc]; Quader never stored a revisionless package.

| Option | For | Against |
|---|---|---|
| (a) Conan 2 with server API v2 only; PKG-CONAN-004 and PKG-CONAN-009 deferred (chosen) | One protocol, the one Conan 2 and ConanCenter's remote speak | A team still on Conan 1 cannot use Quader |
| (b) Conan 1 with revisions enabled too | The catalogue's legacy client | Conan 1's own login and routes to build and test for a client its upstream left; nothing in the research asked for it |

**Choice:** (a). **Applied in the spec:** R-CONAN-001, R-CONAN-002, Deferred.

### Q-CONAN-3 · Every class is a Conan remote a client may add

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the catalogue says clients reach a remote repository only through a virtual one (PKG-CONAN-001, PKG-CONAN-011); every other
format of Quader serves its remote repositories directly ([formats.md](../../developer/formats.md) [V]).

| Option | For | Against |
|---|---|---|
| (a) Every class serves the routes of R-CONAN-002 (chosen) | One rule for every format; a remote of ConanCenter works alone | — |
| (b) A remote only as a member | The catalogue's rule | A rule of one format with nothing gained; the screens and the setup would differ from every other format |

**Choice:** (a). **Applied in the spec:** R-CONAN-001, R-CONAN-025.

### Q-CONAN-4 · The ping announces `revisions` alone

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: Conan 2 reads only `revisions` and `checksum_deploy` [V-doc]. With `checksum_deploy` the client first sends each file's SHA-1
with no body and expects `201` when the server knows a file of that SHA-1 [V-doc]. Quader addresses content by SHA-256 (R-STOR-003).

| Option | For | Against |
|---|---|---|
| (a) `revisions` only (chosen) | Every file is sent and checked; no SHA-1 index of the store | A file already stored is sent again on a new revision (H-4352) |
| (b) `revisions,checksum_deploy` with a SHA-1 index of the repository's files | Fewer bytes on a re-upload of the same archive | A second content address, and a file taken from another revision's bytes by its SHA-1 alone |

**Choice:** (a). **Applied in the spec:** R-CONAN-007.

### Q-CONAN-5 · `authenticate` hands back the token it was sent

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the client trades Basic credentials for a token it stores and sends as Bearer, and has no refresh [V-doc]; npm's legacy login
answers the same token (R-AUTH-035, `Logins().Legacy` [V]); a password is never a Basic password (R-AUTH-001).

| Option | For | Against |
|---|---|---|
| (a) The same token, as npm's legacy login (chosen) | No new credential; revoking the token ends the client's access; the platform's mechanism as it is | The user's token lands in `.conan.db` (H-4347) |
| (b) A token minted per login | Only a derived token in `.conan.db` | A new kind of credential in the contract; without a refresh its expiry makes CI log in again with the token it still needs |
| (c) A user's password accepted | The catalogue's "login" | R-AUTH-001 forbids it |

**Choice:** (a). **Applied in the spec:** R-CONAN-008.

*Note of 2026-12-26:* "as npm's legacy login" is about the answer. The route no longer calls npm's login, whose setting and kinds of token
are npm's ([Q-CONAN-3180](#q-conan-3180--every-token-the-endpoint-accepts-logs-conan-in-without-a-setting)).

### Q-CONAN-6 · No setting "force authentication": visibility decides

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the catalogue's setting exists because a client that is not challenged never sends credentials (PKG-CONAN-005); Quader answers
`401` with the challenge to an anonymous caller for anything it may not read (R-AUTH-002), and Conan offers `--force-auth` per remote
[V-doc].

| Option | For | Against |
|---|---|---|
| (a) No setting; the challenge for what an anonymous caller may not read (chosen) | The plain path: access is members and visibility (CLAUDE.md); one rule for every format | — |
| (b) A setting per repository | The catalogue | A second switch for what visibility already says |

**Choice:** (a). **Applied in the spec:** R-CONAN-009.

### Q-CONAN-7 · Errors as one plain-text sentence; an upload's refusal is a `400`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the client prints a text body as it is and `{"errors": …}` as "status: message"; on an upload it shows a `400`'s body and
nothing of another status's, which it retries [V-doc, V-run].

| Option | For | Against |
|---|---|---|
| (a) `text/plain`, one sentence; upload refusals `400`, the platform's statuses kept (chosen) | The user reads why at once; no retry of what cannot pass; the Bastion's shape `text` exists ([bastion.go](../../../internal/formats/catalog/bastion.go) [V]) | — |
| (b) ConanCenter's `{"errors": …}` | The upstream's form | "400: <sentence>" with no gain |
| (c) `409` for a complete revision's other bytes | HTTP's meaning | The client retries it and hides the sentence [V-run] |

**Choice:** (a). **Applied in the spec:** R-CONAN-010, R-CONAN-011, R-CONAN-013.

### Q-CONAN-8 · The package is the name; user and channel belong to the version

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: a reference with user and channel is another package for Conan; ConanCenter writes none [V-live]; Quader's model is a package with
versions and its name patterns match a name (R-AUTHZ-005).

| Option | For | Against |
|---|---|---|
| (a) Package `zlib`, versions `1.3.1` and `1.3.1@acme/stable` (chosen) | One page per name as a person looks for it; claims and permissions on the name cover every user and channel, so a public `zlib` cannot slip in as `zlib/…@other/x` | A permission per user or channel needs its own repository |
| (b) Package `zlib@acme/stable` | Conan's identity exactly | Claims and patterns on `zlib` would not cover the other forms; one name on several pages |

**Choice:** (a). **Applied in the spec:** R-CONAN-003, R-CONAN-028.

### Q-CONAN-9 · Revisions and binaries are rows of the format

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the catalogue describes a marker file of the upload time per revision (PKG-CONAN-008); Quader renders metadata from rows
(R-ARCH-012) and formats keep side tables (`internal/formatdata`, [formats.md](../../developer/formats.md) [V]).

| Option | For | Against |
|---|---|---|
| (a) Tables of recipe revisions, binaries and package revisions with time, files and facts, written with the items (chosen) | Every answer from one query; the time is data, not a file | A migration and its queries |
| (b) Marker files and lists read from the store | No table | A list of the store for every `latest`; a time a file can lose |

**Choice:** (a). **Applied in the spec:** R-CONAN-005, R-CONAN-016.

### Q-CONAN-10 · A revision is complete with its manifest

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the client uploads the manifest after `conanfile.py` and the archives and before `metadata/` files [V-doc, V-run]; the reference
server moves "latest" when the manifest arrives [V-doc].

| Option | For | Against |
|---|---|---|
| (a) Listed once the manifest is accepted; files before are pending (chosen) | A client never sees a revision without its files; the manifest is the moment its identity can be checked | Unfinished uploads stay until a sweep takes them (Q-CONAN-10490) |
| (b) Listed with its first file | Nothing pending | A concurrent install reads a revision half there |

**Choice:** (a). **Applied in the spec:** R-CONAN-011, R-CONAN-014.

### Q-CONAN-11 · Completion checks the revision's identity down to the archives' members

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the revision is the hash of the manifest, which names every file inside the archives with its MD5 [V-doc]; the package ID is the
SHA-1 of `conaninfo.txt` [V-doc, V-run]; Quader's untrusted tar reader reads gzip and Zstandard streams within bounds
([tar.go](../../../internal/formats/untrusted/tar.go), [tar_codec.go](../../../internal/formats/untrusted/tar_codec.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) The revision, the named files and every archive member (chosen) | A lockfile's pin names the bytes served; a damaged or mixed upload is refused with its reason | One read of each archive at the upload, the pass the scanner makes anyway |
| (b) The revision and the named files only | No archive read | An archive is trusted as sent; `conan cache check-integrity` would find what Quader served |
| (c) Nothing | Fast | Revisions that are not what they say |

**Choice:** (a). **Applied in the spec:** R-CONAN-012, R-CONAN-018.

### Q-CONAN-12 · gzip, xz and Zstandard archives alike

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: `core.upload:compression_format` writes `gz` by default, `xz` or `zst` when set [V-doc]; the untrusted tar reader has options for
Zstandard and bzip2 and none for xz, while an xz reader exists in the same package ([xz.go](../../../internal/formats/untrusted/xz.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) All three, an xz option added to the untrusted tar reader (chosen) | Every archive a client can upload is checked | One option in a shared package (CONAN-2) |
| (b) gzip only | Nothing added | A client set to `zst` cannot upload |

**Choice:** (a). **Applied in the spec:** R-CONAN-011, R-CONAN-012.

### Q-CONAN-13 · A revision once; the same bytes again answer `201`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: new content is a new revision by Conan's design; the client skips what the server lists [V-run]; `metadata/` files change without
a new revision [V-doc].

| Option | For | Against |
|---|---|---|
| (a) A complete revision's files never change, the same bytes `201`, a `metadata/` file replaced with `overwrite` (chosen) | Lockfiles stay true; a retried upload succeeds; metadata as Conan uses it | — |
| (b) Overwrite with `overwrite` everywhere | A repair in place | A revision whose bytes are not its identity |

**Choice:** (a). **Applied in the spec:** R-CONAN-013.

### Q-CONAN-14 · Only the client uploads

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: a revision is several files completed by its manifest (R-CONAN-011); the catalogue forbids the generic deploy into a Conan
repository (PKG-CONAN-006).

| Option | For | Against |
|---|---|---|
| (a) No `RawDeployer`, no `ScreenPublisher`; the raw path read-only (chosen) | Every revision passes R-CONAN-012 | No upload without the client |
| (b) An upload of an exported folder's files on the screen | A button | Several files and their order by hand, for what one command does |

**Choice:** (a). **Applied in the spec:** R-CONAN-001, R-CONAN-002, R-CONAN-011, R-CONAN-026.

### Q-CONAN-15 · A binary needs its recipe revision in the same repository

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the reference server refuses a binary of a revision it does not hold [V-doc]; a binary's page names its recipe.

| Option | For | Against |
|---|---|---|
| (a) Refused with `400` and its sentence (chosen) | Every binary listed has its recipe | Uploading a binary for a remote's recipe needs the recipe in the local |
| (b) Accepted, the recipe looked up in other repositories | A binary for ConanCenter's recipe | A local whose content depends on another repository |

**Choice:** (a). **Applied in the spec:** R-CONAN-011, R-CONAN-022.

### Q-CONAN-16 · The storage layout

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the catalogue leaves the layout to the implementation; a remote member's cached artifacts must lie below one prefix per package
for the virtual's source rule (`ArtifactPrefix`, [virtual.go](../../../internal/formats/virtual.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) `<name>/<version>/<user>/<channel>/<rrev>/export/…` and `…/<rrev>/package/<pkgid>/<prev>/…` (chosen) | The name first: `ArtifactPrefix` is `<name>/`; the API's path read as it stands | — |
| (b) User first, as the catalogue's example | — | No prefix per name |

**Choice:** (a). **Applied in the spec:** R-CONAN-005, R-CONAN-016.

### Q-CONAN-17 · No reindex

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: R-REPO-016 reindexes a local whose rows can be rebuilt from its items; a Conan local's rows are written with its items in one
transaction and its answers rendered from them (R-CONAN-012).

| Option | For | Against |
|---|---|---|
| (a) `405`, as every local rendered from rows (chosen) | Nothing to recalculate | — |
| (b) A reindex that reads every manifest again | The catalogue's recalculation | A job for a state that cannot drift |

**Choice:** (a). **Applied in the spec:** R-CONAN-002, R-CONAN-016.

### Q-CONAN-18 · The search: Conan's pattern rule, `name/version`, at most 10,000 references

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the reference server answers every match, written `name/version`; ConanCenter writes `name/version@_/_` [V-live]; the client reads
both [V-doc] and resolves a range from `<name>/*` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) Conan's rule, `name/version`, at most 10,000, more answers `400` with a sentence (chosen) | A range sees every version of a name; a bound on a pattern such as `*` | A pattern over more than 10,000 references must name more |
| (b) The first 10,000 only | No refusal | A range resolved over part of the versions |

**Choice:** (a). **Applied in the spec:** R-CONAN-003, R-CONAN-006.

### Q-CONAN-19 · Times in UTC with microseconds; a revision's time never changes

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: lockfiles carry the server's time [V-run]; the client reads `Z`, `+00:00` and `+0000` [V-doc]; ConanCenter writes milliseconds
and `+0000` [V-live].

| Option | For | Against |
|---|---|---|
| (a) `YYYY-MM-DDTHH:MM:SS.ffffffZ`; a local's from the accepted manifest, a remote's the upstream's, kept (chosen) | One form in every class and merge; a pin's time stays | — |
| (b) A remote's fill time | Quader's own clock | A lockfile made against ConanCenter and one made through Quader would differ; the order of revisions would follow the fills |

**Choice:** (a). **Applied in the spec:** R-CONAN-005, R-CONAN-006, R-CONAN-024.

### Q-CONAN-20 · A remote's JSON answers are documents, parsed and rendered anew

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: ConanCenter's answers carry `max-age` of 300 and 3,600 seconds [V-live]; its binary search adds `settings`, `options` and
`requires` beside `content` [V-live].

| Option | For | Against |
|---|---|---|
| (a) Stored per path, rendered in R-CONAN-006's form (chosen) | One form for the merge and every client; held revisions appended; the platform's periods | A parser per answer, within bounds |
| (b) Passed as stored | Nothing to render | Two forms to merge; no held revision |

**Choice:** (a). **Applied in the spec:** R-CONAN-017.

### Q-CONAN-21 · A remote's files are artifacts checked as an upload; `metadata/` files are documents

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: every file below a revision is fixed by the revision but its `metadata/` files [V-doc]; ConanCenter states SHA-256 per answer
[V-live].

| Option | For | Against |
|---|---|---|
| (a) Recipe and binary files stored once and checked by R-CONAN-012; `metadata/` files with a period (chosen) | The upstream's bytes are bound to the revision a client pins | — |
| (b) Every file a document | Simple | A file fetched again after a period that cannot change |

**Choice:** (a). **Applied in the spec:** R-CONAN-018.

### Q-CONAN-22 · A remote's recipe search is passed through and cached a minute

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: ConanCenter's search answers `Cache-Control: private` [V-live]; a range resolves from it [V-doc]; a pass-through query is the
contract's `UpstreamQuery` [V].

| Option | For | Against |
|---|---|---|
| (a) Passed through, its answer cached 60 seconds per query, the stored references while the upstream is away (chosen) | Ranges see new versions within a minute; a build that resolves a hundred ranges asks once each | Patterns are many; each its own answer |
| (b) A search over the stored references only | No request | A range never sees a version no client fetched |

**Choice:** (a). **Applied in the spec:** R-CONAN-019.

### Q-CONAN-23 · The ConanCenter preset, without terms and extra hosts

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: Conan's default remote is `https://center2.conan.io` [V-doc]; its files come from the same host [V-live]; no terms of the remote
were found, and ConanCenter's documentation advises hosting its packages on one's own server for production [V-live]; the recipes of
conan-center-index are MIT.

| Option | For | Against |
|---|---|---|
| (a) `conancenter`, `https://center2.conan.io/`, the default, no terms (chosen) | The client's own default; nothing restricts a remote | — |
| (b) No preset | — | The one public Conan remote typed by hand |

**Choice:** (a). **Applied in the spec:** R-CONAN-020.

### Q-CONAN-24 · The connection test probes `v1/ping` and names what it found

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: a connection test shows its stages and ends with the protocol's own (R-UI-288); `conan.io/center` is a web page the client itself
refuses [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `v1/ping` with the three hints of R-CONAN-020 (chosen) | The request the client makes first; the hints name the three ways it fails | — |
| (b) A reference's `latest` | Proves a read | Needs a reference the upstream holds |

**Choice:** (a). **Applied in the spec:** R-CONAN-020.

### Q-CONAN-25 · The catalogue reads the recipe search

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: a Conan remote has no list of names but its search [V-doc]; ConanCenter answers `*boost*` with 35 references [V-live].

| Option | For | Against |
|---|---|---|
| (a) `Lookup` by `<name>/*`, `Search` by `*<term>*`, the first 100 (chosen) | The routes every Conan remote serves | No description in a search hit |
| (b) No catalogue for Conan | — | The curation's screens empty for the format |

**Choice:** (a). **Applied in the spec:** R-CONAN-020.

### Q-CONAN-26 · Virtual: `latest` from the first member that holds the reference

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the catalogue leaves the decision open (PKG-CONAN-012); the client takes a reference from its first remote without `--update` and
the newest over all remotes with it [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The first member in resolution order (chosen) | As the client's own order; a local's revision wins over a public one; one member decides, so `--update` through one remote is stable | A newer revision in a later member is reached by its pin or by `revisions` only |
| (b) The newest by time over the members | The client's `--update` over several remotes | A public revision newer than the organization's own would win |

**Choice:** (a). **Applied in the spec:** R-CONAN-021.

### Q-CONAN-27 · Virtual: revisions and binaries merged, each from the first member that holds it

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: a lockfile pins a revision, which the client looks for in `revisions` [V-run]; a binary may come from another remote than its
recipe [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The union of revisions and of binaries per revision, each entry from its first member (chosen) | A pin in any member is found; a local's own builds of a public revision beside the public ones | — |
| (b) Only the `latest` member's revisions | One member per reference | A lockfile's pin of another member's revision fails |

**Choice:** (a). **Applied in the spec:** R-CONAN-021, R-CONAN-024.

### Q-CONAN-28 · Uploads through a virtual go to its deploy target

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the client asks for a revision before it uploads it [V-doc]; R-REPO-021 sends a virtual's writes to its deploy target.

| Option | For | Against |
|---|---|---|
| (a) Writes to the deploy target, reads merged (chosen) | One remote for install and upload, the plain path | A revision another member lists is skipped by the client |
| (b) The virtual's existence checks answered from the target alone | Every upload lands | A read answered differently by who asks why; Quader cannot tell an upload's check from an install's read |

**Choice:** (a). **Applied in the spec:** R-CONAN-022.

### Q-CONAN-29 · Versions and ranges in a leaf after Conan 2.35.0

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: Conan's version model and ranges are in `version.py` and `version_range.py`, with tables in its unit tests [V-doc]; no reader of
Quader parses them [V].

| Option | For | Against |
|---|---|---|
| (a) `internal/formats/conan/version`, Conan's tables as tests (chosen) | Quader orders and matches as the client does | A leaf to keep in step with Conan |
| (b) Semantic versioning | Exists | Conan's versions are not semantic versions (`1.3`, `cci.20230101`) |

**Choice:** (a). **Applied in the spec:** R-CONAN-004.

### Q-CONAN-30 · Recipe facts read from `conanfile.py` as written, never run

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: a recipe is Python; ConanCenter's `zlib` writes its facts as literal class attributes and its requirements in methods [V-live];
`deprecated` is a class attribute of `ConanFile` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) A bounded token reader that takes literals and single-literal calls (chosen) | Facts without running anything; ConanCenter's recipes are written this way | A computed value is not shown |
| (b) Run the recipe in a sandbox | Every fact | Running untrusted code in Quader |
| (c) No facts | Nothing to read | An empty package page |

**Choice:** (a). **Applied in the spec:** R-CONAN-027.

### Q-CONAN-31 · A binary is named by its configuration

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: a package ID is a SHA-1 (R-UI-283: a hash is a detail); `conaninfo.txt` names the settings and options of the binary [V-live].

| Option | For | Against |
|---|---|---|
| (a) Operating system, architecture, compiler and version, build type, the options that differ from the defaults (chosen) | What a person picks a binary by | Two binaries that differ only by a requirement's revision read alike; their details tell them apart |
| (b) The package ID | Unique | A hash as a name |

**Choice:** (a). **Applied in the spec:** R-CONAN-026.

### Q-CONAN-32 · No advisories and no `conan audit` provider

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: OSV lists no Conan ecosystem and serves no `ConanCenter/all.zip`, though its schema defines `ConanCenter` [V-live]; Conan's
`conan audit` asks a provider of its own with a provider token, ConanCenter's by default [V-doc]; Conda has no advisories for the same
reason ([conda.md](conda.md) Q-CONDA-19).

| Option | For | Against |
|---|---|---|
| (a) No ecosystem, no provider; the gap named (chosen) | Nothing promised that has no data | No advisory for a C or C++ library (H-4345) |
| (b) Serve a `conan-center-proxy` provider from Quader's data | `conan audit` through Quader | There is no data to answer from |
| (c) Forward to ConanCenter's provider | Its data | Every reference of a tree sent out with a token of the user's |

**Choice:** (a); OSV's data for `ConanCenter`, once it exists, is read like every ecosystem. **Applied in the spec:** R-CONAN-027.

### Q-CONAN-33 · No runtime

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: R-VULN-038 lets a format declare the runtime its versions need; a recipe names the Conan client it needs
(`required_conan_version`) and builds for compilers its binaries name; endoflife.date has no product `conan` [V-live].

| Option | For | Against |
|---|---|---|
| (a) None, with this reason (chosen) | No end of life to report | — |
| (b) The compilers of the binaries | A fact | A binary's compiler is no runtime a version needs |

**Choice:** (a). **Applied in the spec:** R-CONAN-001, R-CONAN-027.

### Q-CONAN-34 · The signing plugin's files are kept and shown as a scheme Quader does not read

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: Conan's package signing is a plugin, experimental, whose methods the plugin defines [V-doc]; R-SIG-002 shows a scheme Quader does
not read as **Scheme not supported** with its name [V].

| Option | For | Against |
|---|---|---|
| (a) Kept and served as metadata, marked with the plugin's method (chosen) | The client checks them as it would elsewhere; the screen says what is there | Quader verifies none (H-4349) |
| (b) Verify the methods the example plugins use | A verdict | A plugin's own format, experimental, for each method |

**Choice:** (a). **Applied in the spec:** R-CONAN-029.

### Q-CONAN-35 · The setup: one remote first, ConanCenter disabled, the token by prompt or environment

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: with two remotes the client takes a reference from the first that has it [V-doc]; it reads credentials from the environment and
prompts without them [V-doc]; Quader writes no companion client (PKG-CONAN-014).

| Option | For | Against |
|---|---|---|
| (a) `conan remote add quader <remote> --index 0`, `conan remote disable conancenter`, `conan remote login` with the prompt, the two variables in CI (chosen) | Every request goes to Quader; no token in a command or file | — |
| (b) `conan remote login -p <token>` | One line | The token in the history and the process list |
| (c) A companion command | One command | A client to build and ship for what `conan remote add` does |

**Choice:** (a). **Applied in the spec:** R-CONAN-023, R-CONAN-025.

### Q-CONAN-36 · Exposure by name, version and Conan range

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: R-EP-012's dimensions; Conan has no tags.

| Option | For | Against |
|---|---|---|
| (a) Names, versions with user and channel, ranges of R-CONAN-004, pre-releases; no tags (chosen) | The dimensions a Conan user writes | — |
| (b) No exposure | — | A Conan repository not offered on an endpoint with rules |

**Choice:** (a). **Applied in the spec:** R-CONAN-028.

### Q-CONAN-37 · The e2e set: two cases, the client in the PyPI set's Python image

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: Conan 2.35.0 installs with pip into the official Python image [V-run]; the PyPI client image pins an official
Python image by digest ([versions.env](../../../tools/versions.env) [V]); the owner's rule "a format adds a constant".

| Option | For | Against |
|---|---|---|
| (a) Two cases with header-only recipes, an image built from the PyPI set's Python pin with Conan pinned (chosen) | One Python base for both sets; no compiler in the image; data of a few hundred bytes | Conan under the PyPI pin's Python, not the 3.14 of the run, is proven by the set itself |
| (b) A Conan build image with compilers | `conan create` of a compiled library | Gigabytes for what header-only recipes show |

**Choice:** (a). **Applied in the spec:** R-CONAN-030.

### Q-CONAN-38 · The integration tiers use a counting stub of a Conan remote

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the stubs of other formats sit on `test/stubkit` and count requests ([composer.md](composer.md) R-COMPOSER-029 [V]); no test asks a
public registry.

| Option | For | Against |
|---|---|---|
| (a) `test/conanstub`: ConanCenter's answers for two tiny recipes, a binary each, a `404` in its form, held and changed states by control (chosen) | Every remote case in process, in seconds | A stub to keep in step with ConanCenter's form [V-live] |
| (b) The reference server in a container | The real server | Python in the integration tier; its answers differ from ConanCenter's |

**Choice:** (a). **Applied in the spec:** R-CONAN-030.

### Q-CONAN-39 · The reads of a revision have bounds of their own, well past ConanCenter's boost

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-2 — selected from the options below; it stands until
the owner objects. Built: `MaxBytes` and `MaxLines` of [manifest.go](../../../internal/formats/conan/manifest/manifest.go), `MaxBytes` of
[conaninfo.go](../../../internal/formats/conan/conaninfo/conaninfo.go), `MaxMembers` and `MaxInflated` of
[archive.go](../../../internal/formats/conan/archive/archive.go) through `PassBounds` of the untrusted tar reader.

Context: R-CONAN-012 bounded the manifest at 1 MiB; ConanCenter's `boost/1.86.0` binary for Linux has a manifest of 15,858 lines and
1,311,716 bytes, so its archive holds at least as many members [V-live]. R-ARCH-028 bounds a tar at 10,000 entries and 64 MiB read into memory, and lets a
streaming pass that keeps nothing set finite bounds of its own on its spec page. The archive check is such a pass: it digests each member
as it passes.

| Option | For | Against |
|---|---|---|
| (a) The manifest at 16 MiB and 100,000 lines; the archive pass at 100,000 members and 2 GiB inflated (R-ARCH-028's bound of a pass that keeps nothing), 100:1 over the stream (Q-ARCH-1401) and 30 s; `conaninfo.txt` at 1 MiB (chosen) | boost's manifest fits six times over in lines and twelve in bytes; memory is the manifest's paths, a few megabytes at the bound | A package past them is refused (H-4355) |
| (b) R-ARCH-028's defaults | No bounds of the format's own | boost and every package of more than 10,000 files refused |
| (c) No bounds | Every package Conan writes | One upload holds a replica's CPU and memory as long as it likes |

**Choice:** (a). The links of the archive have a bound of their own (Q-CONAN-80). **Applied in the spec:** R-CONAN-012.

### Q-CONAN-40 · A link the manifest leaves out must point at a folder of the archive

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-2 — selected from the options below; it stands until
the owner objects. Built: `linked` and `Revision.Archive` of [archive.go](../../../internal/formats/conan/archive/archive.go).

Context: Conan's manifest names every file and every link to a file (the MD5 of its target as written) and leaves out a link to a folder
and an empty folder, which its archive holds all the same; it gathers nothing beneath a link to a folder [V-doc] `gather_files`; [V-run]
the link `inc` → `include` of the fixture. The client extracts every member as it is [V-doc].

| Option | For | Against |
|---|---|---|
| (a) An unlisted link passes only when it resolves, through the archive's links, to a folder the archive holds; a member beneath a link is refused (chosen) | Every link and folder Conan writes inside its folder passes; a member is never written through a link, so no path of the archive has two readings | Links resolved over the archive, at most 40 in a chain |
| (b) Every link listed | Simple | Every package with a link to a folder refused |
| (c) Links not checked | No resolution | A link to anything passes unchecked, and a member beneath a link writes through it on extraction |

**Choice:** (a). **Applied in the spec:** R-CONAN-012.

### Q-CONAN-41 · A recipe the reader cannot read has no facts and is not refused

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-2 — selected from the options below; it stands until
the owner objects. Built: `Read` of [recipe.go](../../../internal/formats/conan/recipe/recipe.go) answers `ErrTooLarge` or `ErrSyntax`, never
a refusal.

Context: the recipe's identity is its manifest's (R-CONAN-012); the facts are what the screens show (R-CONAN-027). The reader is stricter
than Python where it bounds (1 MiB, 200 brackets, 65,536 tokens a statement) and reads UTF-8 alone, whatever a coding declaration says.

| Option | For | Against |
|---|---|---|
| (a) No facts, the upload accepted (chosen) | A gap of the reader never stops a client's upload | The page shows no facts for such a recipe |
| (b) The upload refused | Every stored recipe has facts | A recipe Conan exported is refused for Quader's reader |
| (c) The facts read up to the failure | Some facts | A fact read past an unclosed string can be text of another statement |

**Choice:** (a). **Applied in the spec:** R-CONAN-027.

### Q-CONAN-42 · A version's lead file is the recipe of its newest revision; its downloads are every revision's recipe

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-3, revisited in building package CONAN-9 the same
day — selected from the options below; it stands until the owner objects. Built: `joinVersion` of
[hooks.go](../../../internal/formats/conan/hooks.go), `FetchLeadName` of [format.go](../../../internal/formats/conan/format.go).

Context: a version has one lead file, whose fetches are the version's downloads (R-API-079) and whose item its page opens; a Conan version
holds several recipe revisions and binaries.

| Option | For | Against |
|---|---|---|
| (a) `conanfile.py` of the newest recipe revision; a completed one moves it (chosen) | Every install reads it first, and it is what "latest" answers | An install pinned to an older revision is not counted |
| (b) `conanfile.py` of the first recipe revision | Never moves | Once a second revision is there, nobody reads it |
| (c) Any file of the version | Every fetch counts | One install of a binary counts six files |
| (d) The lead as (a); the downloads are those of `conanfile.py` of every recipe revision, a fetch rule of the contract (CONAN-9, chosen) | A new revision keeps the version's number, an install a lockfile pins counts, one install counts once | A rule of the contract for one format ([architecture.md](../architecture.md) Q-ARCH-1407) |

**Choice:** (a) for the lead file, (d) for the downloads; (d) closed the gap H-4386 of (a), whose number said "Never" after each upload of a
new revision. **Applied in the spec:** R-CONAN-001; [api-and-ui.md](../api-and-ui.md) R-API-079.

### Q-CONAN-43 · An error's body starts with its code

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-3 — selected from the options below; it stands until
the owner objects. Built: `WriteError` of [errors.go](../../../internal/formats/conan/errors.go).

Context: Q-CONAN-7 chose one sentence of text. A Bastion reads the code of an error in the shape `text` from the start of its line, and the
format contract holds every format of the shape to it (R-BAS-095).

| Option | For | Against |
|---|---|---|
| (a) `<code>: <sentence>`, as NuGet, RPM and RubyGems answer (chosen) | One shape; the code stands in a build's log, where the manual's table explains it | The client prints a code before the sentence |
| (b) The sentence alone, its code in a header | The bare sentence | A shape of its own in the Bastion; the header is in no log |

**Choice:** (a). **Applied in the spec:** R-CONAN-010.

### Q-CONAN-44 · One table of revisions, and a binary is no row

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-3 — selected from the options below; it stands until
the owner objects. Built: [00323_conan.sql](../../../internal/meta/postgres/migrations/00323_conan.sql).

Context: Q-CONAN-9 named three tables. Recipe and package revisions have the same life (pending, complete, the time, files); a binary has no
fact but its `conaninfo.txt`, whose SHA-1 is its ID, so the text is the same in every one of its revisions.

| Option | For | Against |
|---|---|---|
| (a) `conan_revisions` for both kinds, `conan_files` by item (chosen) | One lock, one completion, one set of statements | `conaninfo.txt` stored once per package revision, at most 1 MiB |
| (b) Three tables | A row per binary | A binary's row to create and remove with its revisions; every statement twice |

**Choice:** (a). **Applied in the spec:** R-CONAN-005.

### Q-CONAN-45 · A revision's time is the database's, read under the package's lock

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-3 — selected from the options below; it stands until
the owner objects. Built: `commitRevision` of [hooks.go](../../../internal/formats/conan/hooks.go), which takes the time `BumpRevision`
answers.

Context: "latest" is the revision with the newest time (R-CONAN-005); two replicas complete two revisions of one name at once.

| Option | For | Against |
|---|---|---|
| (a) The database's clock, read once the package's row is locked (chosen) | The revision committed second has the later time, whichever replica took it | — |
| (b) The replica's clock | No change | Two replicas' clocks decide "latest" |

**Choice:** (a). It closes the gap this page named H-4353. **Applied in the spec:** R-CONAN-005.

### Q-CONAN-46 · A binary search answers at most 16 MiB

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-4 — selected from the options below; it stands until
the owner objects. Built: `maxSearchBytes` and `renderSearch` of [answers.go](../../../internal/formats/conan/answers.go), `document.maxBytes`
of [documents.go](../../../internal/formats/conan/documents.go).

Context: the answer holds the `conaninfo.txt` of every binary of a recipe revision, each up to 1 MiB (R-CONAN-012), and nothing bounds how
many binaries a holder of `deploy` uploads. Conan's protocol has no pages.

| Option | For | Against |
|---|---|---|
| (a) At most 16 MiB of the answer's body, beyond it `400 conan_search_too_large` (chosen) | A request's memory is bounded; a text has about 1 KB, so the bound lies at about 15,000 binaries of one recipe revision; a remote of another Quader reads a search of any length a local answers | Such a recipe revision cannot be searched; an install reads a binary by its package ID and goes on |
| (b) No bound | Every search is answered | One uploader decides the memory of every reader's request |
| (c) The first 16 MiB | An answer | Conan takes the rest for absent and builds or uploads it again |

The bound is the one a remote fetches a Conan document within, so no search that is answered is longer than a
remote reads.

**Choice:** (a). **Applied in the spec:** R-CONAN-006, R-CONAN-017.

### Q-CONAN-47 · The recipe search is sorted by name and Conan's order of versions

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-4 — selected from the options below; it stands until
the owner objects. Built: `renderReferences` of [search.go](../../../internal/formats/conan/search.go).

Context: R-CONAN-006 said "sorted". The client resolves a range over the list by itself, whatever its order; a person reads the list in
`conan search`.

| Option | For | Against |
|---|---|---|
| (a) By name, then in Conan's version order (chosen) | `1.9.0` before `1.10.0`, as the screens list versions | A key per reference: 10,000 at most |
| (b) By the reference's text | No key | `1.10.0` before `1.9.0` |

**Choice:** (a). **Applied in the spec:** R-CONAN-006.

### Q-CONAN-48 · A remote fetches a revision's manifest first, and only of a revision its upstream lists

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-6 — selected from the options below; it stands until
the owner objects. Built: `BeforeArtifact`, `listedUpstream` and `fetchManifest` of [fill.go](../../../internal/formats/conan/fill.go).

Context: a client fetches a revision's files in parallel and in no order [V-doc]. Each is checked against the manifest, and the revision
is listed with the upstream's time, which only `latest` and `revisions` name; the client has asked for one of them just before.

| Option | For | Against |
|---|---|---|
| (a) `latest`, else `revisions`, must name the revision; then the manifest; then the file (chosen) | Every stored file is checked as it arrives, and every stored revision has its time; `latest` is a cache hit in an install | Up to three more requests for the first file of a revision |
| (b) Files stored as they come, checked once the manifest is there | No order | A file is served before its check, or held back until another request |
| (c) The manifest first, the time Quader's clock | One request less | A lockfile written through Quader pins another time than the upstream's, and `latest` of held revisions follows the order of fetches |

**Choice:** (a). **Applied in the spec:** R-CONAN-018.

### Q-CONAN-49 · A remote's archive past the bounds of the check is stored with a mark

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-6 — selected from the options below; it stands until
the owner objects. Built: `InspectFill` and `pastBounds` of [fill.go](../../../internal/formats/conan/fill.go), the property
`conan.unchecked`.

Context: an upload past the bounds of Q-CONAN-39 is refused (H-4355), and its author can change it. A remote's package is one the upstream
serves and every client installs; nobody here can change it. RubyGems stores such a package as it came
([rubygems.md](rubygems.md) Q-GEMS-42), and so did pub until [pub.md](pub.md) Q-PUB-62.

| Option | For | Against |
|---|---|---|
| (a) Refused, `502` | Every stored file is checked | A package the upstream serves cannot be installed through Quader |
| (b) Past the bounds: stored with `conan.unchecked`; unreadable or different: refused (chosen) | The large package installs, and the mark says what was not checked | One file whose members nobody compared; a stated `X-Checksum-Sha256` still holds it |
| (c) Everything that fails the check stored with the mark | Nothing the upstream serves fails | A damaged or exchanged file is served |

**Choice:** (b). **Applied in the spec:** R-CONAN-018, H-4391.

### Q-CONAN-51 · Of a document its upstream deleted, a remote answers what it holds

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-6 — selected from the options below; it stands until
the owner objects. Built: `handleDocument` of [documents.go](../../../internal/formats/conan/documents.go).

Context: the engine keeps the copy of a document whose upstream answers `404` and says so (R-REPO-079). A copy of `latest` may name a
revision no client ever fetched, whose files are gone with it.

| Option | For | Against |
|---|---|---|
| (a) The held revisions, files and binaries; the copy only where the remote holds nothing (chosen) | An install without a lockfile takes a revision whose files are here | `latest` may step back to an older revision |
| (b) The copy, with the held ones added | `latest` stays | It names a revision whose files answer `404`, and the install fails |
| (c) `404` | The upstream's word | A held package cannot be installed without a lockfile |

**Choice:** (a). **Applied in the spec:** R-CONAN-017.

### Q-CONAN-52 · The probe of a Conan remote is a HEAD of `conanfile.py`

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-6 — selected from the options below; it stands until
the owner objects. Built: `Probes` of `remoteFacts` in [remote.go](../../../internal/formats/conan/remote.go).

Context: this page named a `GET` of `conanfile.py` as the probe. A probe is a question about a version that does not fetch it
(R-REPO-065); a `GET` of the file fetches what the probe would name. Conan 2.35.0 sends a `HEAD` to a server of source backups alone, never to a remote [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `HEAD` of a recipe revision's `conanfile.py` (chosen) | A tool that asks whether a recipe is there has it downloaded ahead, as in every other format | The client itself never probes |
| (b) `GET` of `conanfile.py` | — | Nothing is left to download ahead but `conan_export.tgz`, which the client asks for beside it |
| (c) `latest` | The first request of every install | A range or a graph asks it of versions nobody installs; each would be downloaded |

**Choice:** (a). **Applied in the spec:** R-CONAN-020; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-065.

### Q-CONAN-53 · A restored revision keeps its time, an uploaded one takes a new one

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-5 — selected from the options below; it stands until
the owner objects. Built: `TakeRevision` and `Revision` of [formatdata/conan](../../../internal/formatdata/conan/store.go), `bringBack` of
[restore.go](../../../internal/formats/conan/restore.go).

Context: a revision's row stays while its files lie in the trash can. The same revision may come back from there or be uploaded again, and
before this package an upload reopened the row, so a manifest restored beside the unfinished upload left a revision no request could
complete (the gap this page named H-4384).

| Option | For | Against |
|---|---|---|
| (a) The row stays complete; the repository holds the revision while its manifest is a live item (chosen) | A restore needs no check and gives back the old time, so `latest` and a lockfile's time are what they were; an upload is a new completion with its own time | "Complete" and "held" are two words to keep apart |
| (b) The removal resets the row | One state | The restore reads and checks every archive again, or trusts files without their row |
| (c) A restore takes a new time | One rule for every arrival | Restoring an old revision makes it `latest` for every client |

**Choice:** (a). A restore beside another file of an unfinished upload is refused and names that file. **Applied in the spec:** R-CONAN-013,
R-CONAN-015.

### Q-CONAN-54 · A revision is removed whole, whatever named one of its files

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-5 — selected from the options below; it stands until
the owner objects. Built: `follow` and `mayMove` of [delete.go](../../../internal/formats/conan/delete.go).

Context: the platform deletes a single file at its path, by a cleanup rule and at the end of a move. A revision without `conanfile.py` or
its archive was listed, could not be installed, and refused the upload that would have repaired it (the gap this page named H-4385).

| Option | For | Against |
|---|---|---|
| (a) The removal takes the revision's other files in the same transaction, a recipe revision's binaries too (chosen) | What is listed is whole; one entry in the trash can brings all of it back; one rule for every way a file goes | Deleting one file deletes more than its name says, as `conanmanifest.txt` alone would for a client |
| (b) The single file's removal is refused | Nothing unexpected goes | A cleanup rule or a folder's delete that takes a part fails; every caller needs the rule |
| (c) The revision becomes unfinished | The other files stay | They count in the quota and nothing serves them |

**Choice:** (a). A `metadata/` file belongs to no revision's identity and goes alone, and so does a file of an unfinished upload. A move
whose removal would reach a file it did not copy is refused. **Applied in the spec:** R-CONAN-002, R-CONAN-015.

### Q-CONAN-55 · A copy takes the revisions at the path it names

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-5 — selected from the options below; it stands until
the owner objects. Built: `VersionClosure` of [copy.go](../../../internal/formats/conan/copy.go), with the path and the target of
[Q-ARCH-1403](../architecture.md#q-arch-1403--a-formats-closure-knows-the-path-a-copy-names-and-the-repository-it-goes-to).

Context: a team promotes one tested revision from its build repository to its release repository. A version holds every revision CI ever
uploaded, and the target may hold some already, at times packed another time into other archive bytes.

| Option | For | Against |
|---|---|---|
| (a) Every revision with a file at or below the path, the path inside a revision standing for the revision; one the target holds in other bytes left out (chosen) | One recipe revision with its binaries is one path; nothing half arrives; the target's revision never changes (R-CONAN-013) | A move leaves in the source what the target holds in other bytes |
| (b) Always the whole version | The simplest | Promoting one revision promotes every other |
| (c) A revision the target holds in other bytes refuses the copy | Nothing left out unseen | Two builds of one recipe on two machines, whose content is the same, block every promotion of the version |

**Choice:** (a). A revision the target holds with the same bytes counts as unchanged, and a `metadata/` file it lacks is added.
**Applied in the spec:** R-CONAN-015.

### Q-CONAN-56 · A copied revision takes the target's time, in the source's order

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-5 — selected from the options below; it stands until
the owner objects. Built: `OnItemsCopied` of [copy.go](../../../internal/formats/conan/copy.go).

Context: `latest` is the revision with the newest time (R-CONAN-005), and a client without a lockfile installs it.

| Option | For | Against |
|---|---|---|
| (a) The time of the copy, the revisions of one copy a microsecond apart in the source's order (chosen) | What was promoted last is what clients get, as after an upload; the source's newest stays the newest of one copy | The time says when it arrived, not when it was built |
| (b) The source's time | The build's time | A promoted older revision never becomes `latest` where a newer one was promoted before; a rollback by promotion has no effect |

**Choice:** (a). Conan finds a revision a lockfile pins by its hash, whatever the time. **Applied in the spec:** R-CONAN-015.

### Q-CONAN-57 · A copy out of a remote fetches what the revisions it holds lack, or refuses

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-5 — selected from the options below; it stands until
the owner objects. Built: `CopyFetches`, `CopyFetchFailed` and `whole` of [copy.go](../../../internal/formats/conan/copy.go), `Missing` of
[archive.go](../../../internal/formats/conan/archive/archive.go), `CopyFetch` of [formathost/copy.go](../../../internal/formathost/copy.go), which says why a fetch failed
([Q-STOR-21860](../storage.md#q-stor-21860--why-a-copys-fetch-failed-is-classified-once-in-the-format-host-and-its-details-end-at-the-trace-id)).

Context: a team takes a package of ConanCenter into its own repository, as it does with every other format. A remote stores of a revision
what clients asked for: an install asks for no `conan_sources.tgz` (H-4392), and only the binaries of its own settings. An upload of a
revision without a file its manifest names is refused (R-CONAN-012).

| Option | For | Against |
|---|---|---|
| (a) The revisions the remote holds; a file they lack fetched through the remote first, as for Helm ([Q-STOR-808](../storage.md#q-stor-808--a-copy-out-of-a-remote-fetches-what-its-format-names-through-the-remote-as-the-callers-read-before-the-transaction)); a revision that still lacks one refuses the version (chosen) | The target holds whole revisions, as after an upload, and outlives the upstream | One revision the upstream dropped half refuses the copy of its version; its other revisions are copied by their folders |
| (b) A revision that lacks a file is left out | The rest arrives | Nothing tells which revision is missing; a binary without its recipe |
| (c) Copied as the remote holds it | Always works | A revision in the target that no upload would leave, whose build from source fails |
| (d) Every binary the upstream lists | The whole version | Binaries nobody asked for: `zlib/1.3.1` has twelve, and one of `boost/1.86.0` is 22 MB |

**Choice:** (a). An archive the remote stored past the bounds of the check (Q-CONAN-49) refuses the copy, as an upload of it is refused.
**Applied in the spec:** R-CONAN-015, H-4392. Which files are asked for: Q-CONAN-10500.

### Q-CONAN-59 · The search lists names, the exact name first

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-7 — selected from the options below; it stands until
the owner objects. Built: `Search` of [catalogue.go](../../../internal/formats/conan/catalogue.go).

Context: the recipe search answers references, one per version, in one answer without pages: `*a*` is 4,121 references of 833 names in
100 KB, 0.25 s; `*ssl*` 111 references of six names; the name `zlib` comes after `zlib-ng` [V-live 2026-12-20]. A hit of the tab Upstream
is a package (R-CUR-007).

| Option | For | Against |
|---|---|---|
| (a) One hit per name with its newest version by Conan's order, the name the text spells first, then by name; the first 100 names, the total known (chosen) | A package once, as every other format; the name typed is the first hit | The answer is read whole for one page |
| (b) One hit per reference, in the upstream's order | The answer as it came | `openssl` 80 times; the name typed is not first |
| (c) The name `<text>/*` alone | One small answer | No search: the part of a name finds nothing |

**Choice:** (a). The text is lower case and of the characters a name has; another character finds nothing and asks nothing, as `*` or `?`
would ask another question. A later page of the list asks the search again. The total is known, so the screen counts the hits. **Applied in the spec:** R-CONAN-020; [remote-curation.md](../remote-curation.md)
Q-CUR-166's table.

### Q-CONAN-60 · The lookup reads a reference, the client's commands and a recipe's page

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-7 — selected from the options below; it stands until
the owner objects. Built: `ReadLookup` of [catalogue_read.go](../../../internal/formats/conan/catalogue_read.go).

Context: what a person copies is a reference from a conanfile or a lockfile (`zlib/1.3.1`, `zlib/[>=1.2 <2]`, `zlib/1.3.1#<rrev>`), the
command ConanCenter's page offers (`conan install --requires=zlib/1.3.1`) or the page's address
(`https://conan.io/center/recipes/zlib?version=1.3.1`) [V-live 2026-12-20]. The lookup names a package and the version it pins
(R-CUR-029, Q-CUR-286).

| Option | For | Against |
|---|---|---|
| (a) The name before `/`, in lower case; the version after it with `@user/channel`, without `#revision` and `:package_id`; a range or a pattern no version; `--requires` and `--tool-requires` of any command, the first argument of `download`, `list`, `search`, `inspect`; the page's name and its `version` (chosen) | Every form a person copies opens the package; a pinned version filters the first page | A path argument (`conan install .`) is refused as no name |
| (b) The name alone | Nothing to read | A copied reference is refused |

**Choice:** (a). **Applied in the spec:** R-CONAN-020; [remote-curation.md](../remote-curation.md) R-CUR-029's tables.

### Q-CONAN-61 · A mirror and a download ahead take every recipe file of the newest revision

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-7 — selected from the options below; it stands until
the owner objects. Built: `MirrorPlan` and `recipeFiles` of [mirror.go](../../../internal/formats/conan/mirror.go), `ProbeContent` of
[remote.go](../../../internal/formats/conan/remote.go).

Context: a recipe revision is `conanmanifest.txt`, `conanfile.py`, `conan_export.tgz` and `conan_sources.tgz`, the last fetched by a client
only to build from source; once the upstream drops the revision, what the remote did not fetch is lost (H-4392). ConanCenter's `zlib/1.4`
is four files of 4,856 bytes, its sources 1,231 [V-live 2026-12-20]. Kit check 28 holds a mirror pass and a download ahead of a version to
the same files.

| Option | For | Against |
|---|---|---|
| (a) Both read the revision's `files` answer and take every recipe file in it, the manifest first (chosen) | A mirrored or downloaded version builds from source after the upstream dropped it | One request more for a probe's download |
| (b) The manifest and `conanfile.py`, which make the revision complete | No extra request | The sources are lost with the revision |
| (c) The mirror every file, the download ahead two | — | Check 28 refuses it; the two would store different versions |

**Choice:** (a). The newest recipe revision of a version alone: an older one a lockfile pins stays the client's to fetch (H-4392). A
version the bounds leave out is not read. **Applied in the spec:** R-CONAN-020; [operations-and-observability.md](../operations-and-observability.md)
R-OPS-049's row.

### Q-CONAN-62 · The shadowing check reads the search of the name

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-7 — selected from the options below; it stands until
the owner objects. Built: [shadow.go](../../../internal/formats/conan/shadow.go), `UpstreamRequest` of
[remote.go](../../../internal/formats/conan/remote.go).

Context: the document that stands for a Conan package is its recipe search, `v2/conans/search/<name>`, which names no upstream path
(`Format.PackageDocumentPath`), so the check found every name not served. ConanCenter answers `q=<name>/*` with `200` and
`{"results":[]}` for a name it does not have [V-live 2026-12-20]: the status decides nothing (R-REPO-048, ADR-731).

| Option | For | Against |
|---|---|---|
| (a) The document asked as `q=<name>/*` and read by the format: served for a reference of the name, not served for none, `404` or `410` (chosen) | The question the client asks; every doubt refuses the upload with `503` | The answer of a name with many versions is read whole, at most 4 MiB |
| (b) `latest` of a version | A `404` decides | Needs a version, and the name has many |
| (c) No check for Conan | — | A local's name shadows a public recipe in a virtual (dependency confusion) |

**Choice:** (a). A remote whose search answers `404` is read as not serving the name (H-4400). **Applied in the spec:** R-CONAN-020.

### Q-CONAN-67 · Every JSON answer of a virtual is the engine's merge, `latest` too

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-8 — selected from the options below; it stands until
the owner objects. Built: `Strategy`, `Merge` and `remotePart` of [virtual.go](../../../internal/formats/conan/virtual.go).

Context: R-CONAN-021 named `FirstMatch` for `latest`, a revision's `files` and a binary's documents. The engine's `FirstMatch` hands the
first member's document as it is stored; a remote member's is the upstream's answer, without the revisions the remote holds and the upstream
dropped, and uncut for a caller who may not fill the remote (R-AUTHZ-008).

| Option | For | Against |
|---|---|---|
| (a) Every JSON answer merged; `latest`, `files` and a binary's documents taken from the first part that has one (chosen) | One path for every answer: a remote member's part is read, joined with what it holds and cut for a restricted caller, as on the remote itself; the merge is cached and dropped by a local member's upload | Each such answer asks every member, where `FirstMatch` stops at the first |
| (b) `FirstMatch` for those answers | Fewer member reads | The upstream's bytes reach the client unread; a restricted caller is offered a revision the remote cannot serve to them |

**Choice:** (a). The client sees what R-CONAN-021's table says: the first member that holds the reference answers. **Applied in the spec:**
R-CONAN-021.

### Q-CONAN-68 · A file below `metadata/` through a virtual is the first member's that has one

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-8 — selected from the options below; it stands until
the owner objects. Built: `virtualFile` of [virtual_read.go](../../../internal/formats/conan/virtual_read.go).

Context: a file below `metadata/` (a build log, a signing plugin's signature) is a document of its revision, not an item: it may change
with `overwrite` (R-CONAN-013), and the engine serves documents by `FirstMatch` or `Merge`, not by the tiers of an artifact.

| Option | For | Against |
|---|---|---|
| (a) `FirstMatch` over the members (chosen) | The engine's own strategy; a revision is the hash of its manifest, so two members' revisions of one ID have the same files | A member that holds the revision without the file lets a later member's file answer |
| (b) Only from the member whose `revisions` hold the revision | The file and its revision from one member | A second read of the revisions per file, and a remote member that lists the revision but stored no file answers `404` |

**Choice:** (a). A name a local member holds is claimed, so no remote member answers a file of it (R-REPO-023). **Applied in the spec:**
R-CONAN-021.

### Q-CONAN-63 · A recipe revision keeps its recipe's facts in its row

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-9 — selected from the options below; it stands until
the owner objects. Built: the column `recipe` of [00325_conan_recipe.sql](../../../internal/meta/postgres/migrations/00325_conan_recipe.sql),
`recipeFacts` of [view.go](../../../internal/formats/conan/view.go), `namedRead` of [fill.go](../../../internal/formats/conan/fill.go).

Context: a version's page, the search and the dependents read the recipe's facts (R-CONAN-027) of many versions at once. A version holds
several recipe revisions, each with its own `conanfile.py`; a remote's file cannot be read back inside the transaction that stores it.

| Option | For | Against |
|---|---|---|
| (a) The facts as JSON in the recipe revision's row, read from the checked `conanfile.py` when the revision completes; a remote's through `Inspection.Payload`, as `conaninfo.txt` reaches it; a copy takes the source's (chosen) | Read once; one statement answers a page; the newest revision's facts are a join, never a copy that can fall behind | A column of 2 MiB at most per recipe revision |
| (b) The facts as attributes of the version (`formats.PackageWriter`) | The core's search reads them as every format's | The newest revision changes with a removal, a restore and an upload: every one would write them again |
| (c) Read `conanfile.py` from the object store at each view | No column | A read per version of a list |

**Choice:** (a). A recipe the reader cannot read keeps no facts (Q-CONAN-41). **Applied in the spec:** R-CONAN-027.

### Q-CONAN-64 · A full storage quota answers `400` with its sentence

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-9 — selected from the options below; it stands until
the owner objects. Built: `WriteError` of [errors.go](../../../internal/formats/conan/errors.go), unit
`TestR_STOR_029_EveryFormatAnswersAQuotaRefusalInItsOwnShape`.

Context: R-STOR-029 refuses an upload past a quota with `507`. Conan's upload of a file prints a `400`'s body and stops; any other status
it prints as its status line without the body, and it repeats the upload (Q-CONAN-7 [V-doc, V-run]). With `507` the user reads "507 Server
Error: Insufficient Storage" and never learns which limit is reached or who can raise it.

| Option | For | Against |
|---|---|---|
| (a) `400` with the line `quota_exceeded: <sentence>` (chosen) | The user reads the limit and who raises it; no repeated upload | The status says "your request" for a limit of the repository |
| (b) `507` as every format | One status for every client | The client hides the reason and repeats a refusal that cannot pass |
| (c) `403` as pub (Q-PUB-47) | Not repeated | A `403` says that a permission is missing, which a full quota is not |

**Choice:** (a). **Applied in the spec:** R-CONAN-010; [storage.md](../storage.md) R-STOR-029.

### Q-CONAN-65 · The version line is the first three numbers, one line per user and channel

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-9 — selected from the options below; it stands until
the owner objects. Built: `VersionLine` of [cleanup.go](../../../internal/formats/conan/cleanup.go), the kit's `Lines`.

Context: the cleanup's conditions "not in the current major" and "older patch of an older minor" read major, minor and patch (R-STOR-038).
A Conan version is any text; ConanCenter's are mostly `1.3.1`, also `2024.01` and `1.2.x`. A version with user and channel
(`1.3.1@acme/stable`) is a reference Conan resolves only among its own user and channel.

| Option | For | Against |
|---|---|---|
| (a) The first three items that are numbers; the user and channel as the line (chosen) | The order Conan compares; a team's channel is not cut by another's newer version | A version whose first item is a word (`cci.20240101`) has no line, so the two conditions never select it |
| (b) One line for every version, the user and channel ignored | One line | `1.0@acme/testing` would make `0.9@acme/stable` an older major |
| (c) No `VersionLiner` | Nothing to explain | The two conditions are not available for Conan |

**Choice:** (a). The spec's earlier "the line `<major>.<minor>`" named the grouping, not a line. **Applied in the spec:** R-CONAN-027.

### Q-CONAN-66 · The version's page marks an archive stored unchecked

Status: **Decided by the development agent** on 2026-12-20 in building package CONAN-9 — selected from the options below; it stands until
the owner objects. Built: the member `unchecked` of the view data, [conan-unchecked-mark.ts](../../../web/src/app/views/packages/conan-unchecked-mark.ts).

Context: an archive past the bounds of the check is stored with `conan.unchecked` (Q-CONAN-49, H-4391). A property shows on the file's
page; a person who decides whether to use the version looks at the version's page.

| Option | For | Against |
|---|---|---|
| (a) A note under the version's head with the mark **Not checked**, and the mark on the binary it belongs to (chosen) | Seen where a person decides, and the binary named | A note for a case no known package reaches |
| (b) The property on the file's page alone | Nothing new | Nobody opens the archive's page before an install |
| (c) Refuse such an archive | Nothing unchecked is served | The large packages of ConanCenter would not install (Q-CONAN-49) |

**Choice:** (a). **Applied in the spec:** R-CONAN-018, R-CONAN-026, H-4391.

### Q-CONAN-75 · The e2e case of a revoked token proves both ways Conan logs in again

Status: **Decided by the development agent** on 2026-12-21 in building package CONAN-11 — selected from the options below; it stands until
the owner objects. Built: case 2 of `TestR_CONAN_023_ConanCases` in [conan_test.go](../../../test/e2e/conan_test.go).

Context: R-CONAN-030's case (2) expected "Conan interactive mode disabled" from an install with a revoked token. Conan 2.35.0 prints it only
when it logs in again without credentials in the environment; with the revoked token in `CONAN_PASSWORD_QUADER` it logs in with it, is
refused, and stops with `Wrong password for user "e2e-conan"` and "Authentication error in remote 'quader'" [V-run 2026-12-21]. Both exit 1.

| Option | For | Against |
|---|---|---|
| (a) One install with the token kept in `.conan.db` and none in the environment, one with the revoked token in the environment (chosen) | Both ways a CI and a developer meet a revoked token; one more `conan install` of a cached reference, under a second | Two outputs to keep in step with Conan |
| (b) Only the install without the environment | The case as R-CONAN-030 first worded it | The way a CI logs in, from its environment, stays unproven |

**Choice:** (a). **Applied in the spec:** R-CONAN-023, R-CONAN-030.

### Q-CONAN-71 · Every class has the install snippet, and a lockfile is its second form

Status: **Decided by the development agent** on 2026-12-21 in building package CONAN-10 — selected from the options below; it stands until
the owner objects. Built: the templates `conan.install` and `conan.lockfile.install` of [setup.go](../../../internal/formats/conan/setup.go),
the form **With a lockfile** of [clients.ts](../../../web/src/app/features/setup/clients.ts).

Context: the spec's table gave a local repository no install line. A team that keeps its own recipes in a local repository installs them
from there as well, and a version's page shows **Install** in every repository that holds it. The CI's lines lock before they install
(R-CONAN-025).

| Option | For | Against |
|---|---|---|
| (a) `conan install --requires=<package>/<version> -r <remote>` for every class, and `conan lock create` with `conan install --lockfile` as a second form of the same step (chosen) | The page's **Install** and the setup's install are one line in every class; a lockfile is one choice away | A form more in the install step |
| (b) The table as written: no install for a local repository, one install line | Fewer lines | A local's page would show no install, though a client installs from it |

**Choice:** (a). **Applied in the spec:** R-CONAN-025.

### Q-CONAN-72 · A version's files are its revisions: the tab Revisions

Status: **Decided by the development agent** on 2026-12-21 in building package CONAN-10 — selected from the options below; it stands until
the owner objects. Built: the members `revisions`, `pending` and `upstream` of [view.go](../../../internal/formats/conan/view.go),
`conanRevisions` and `conanRevisionFiles` of [conan-facts.ts](../../../web/src/app/views/packages/conan-facts.ts), the version page's
template. Tests: `TestR_CONAN_026_AVersionNamesItsUnfinishedUploads`, `conan-facts.spec.ts`, the render `package-version-conan`.

Context: the tab **Files** listed a Conan version's files by their stored paths, `acme-net/2.4.1/_/_/<recipe revision>/package/<package
ID>/<package revision>/conan_package.tgz`: a hash named every file (R-UI-283). The binaries of the newest revision stood on **Details**.

| Option | For | Against |
|---|---|---|
| (a) The tab **Revisions** in place of **Files**: the revisions by their time, the newest marked **Latest**; of the one shown its recipe files by name and its binaries by configuration, each binary's files under its name (chosen) | Nothing is named by a hash; a person picks a revision by its time and a binary by its configuration, and downloads from the same row | The view data reads every revision's binaries, bounded at 20 revisions and 500 binaries |
| (b) **Files** as it was with the file's name as link text and the path in its details | One table for every format | Three files named `conanmanifest.txt` side by side, told apart only by a hash |
| (c) Binaries on **Details** as before, **Files** by name | Little to change | Two places for one revision's parts, and the older revisions' binaries nowhere |

**Choice:** (a). The binaries left **Details**. **Applied in the spec:** R-CONAN-026, R-CONAN-027.

### Q-CONAN-73 · An unfinished upload links its folder, where it is deleted

Status: **Decided by the development agent** on 2026-12-21 in building package CONAN-10 — selected from the options below; it stands until
the owner objects. Built: **Unfinished uploads** on the tab **Revisions**, `conanPendingPath` of
[conan-facts.ts](../../../web/src/app/views/packages/conan-facts.ts).

Context: R-CONAN-014 gave an unfinished upload a **Delete** on the version page. Its files are deleted alone among the repository's files
already (R-CONAN-015), with the folder's **Delete**, its permission check and the trash can.

| Option | For | Against |
|---|---|---|
| (a) The upload's line names its files' count and its last file's time and links its folder, whose **Delete** removes it (chosen) | One delete, the one that exists; the version page gains no act for a rare case | One click more |
| (b) A **Delete** on the line | One click | A second delete act with its own permission and confirmation for what the folder's does |

**Choice:** (a). **Applied in the spec:** R-CONAN-014.

### Q-CONAN-76 · Delete on the tab Revisions takes a recipe revision or a binary whole, through the files' delete

Status: **Decided by the development agent** on 2026-12-22 in building package CONAN-12 — selected from the options below; it stands until
the owner objects. Built: [conan-delete-act.ts](../../../web/src/app/features/packages/conan-delete-act.ts), the place `CONAN_DELETE_ACT`
of [acts.ts](../../../web/src/app/views/acts.ts), `conanPartPath` of [conan-facts.ts](../../../web/src/app/views/packages/conan-facts.ts).

Context: R-CONAN-015 names a **Delete** of a revision and a binary on the version's page. A binary's row stands for every package revision of
its package ID and shows its newest; the API removes a package revision (`DELETE …/packages/<pkgid>/revisions/<prev>`) and a folder of the
repository's files (Q-CONAN-54). Other formats delete on the files' page: **Delete** at the end of the row, a question that names the thing
and where it goes, offered to a holder of `delete`.

| Option | For | Against |
|---|---|---|
| (a) The row's part whole: a recipe revision with its binaries, a binary with its package revisions; the folder through the files' delete; the act only for a holder of `delete` in the one local repository that holds the version (chosen) | What the row shows goes; one entry in the trash can, named as **Delete folder**'s is; the permission, the trash can and the cascade are the files' delete's | Older package revisions of a binary go unseen; the question counts them |
| (b) A binary's newest package revision alone, through Conan's route | The API's smallest unit | The row stays, with an older time, and looks as if nothing went |
| (c) Disabled with its reason for a reader without `delete` | The act is seen | A plain reader's table carries a column that never acts for them |

**Choice:** (a). The question names a recipe revision by its time and a binary by its configuration, never by a hash (R-UI-283). Deleting the
version's only recipe revision takes the version, and the page goes to the package. **Applied in the spec:** R-CONAN-015, R-CONAN-026,
H-4695.

### Q-CONAN-77 · A revision's signature is its manifest's, in a column Signature of the tab Revisions

Status: **Decided by the development agent** on 2026-12-22 in building package CONAN-12 — selected from the options below; it stands until
the owner objects. Built: [conan-signature-mark.ts](../../../web/src/app/views/packages/conan-signature-mark.ts), `conanRecipeManifest`,
`conanBinaryManifest` and `conanSigned` of [conan-facts.ts](../../../web/src/app/views/packages/conan-facts.ts).

Context: a plugin signs a revision's `conanmanifest.txt` (Q-CONAN-34). Its state is `unsupported`, which carries no badge (R-SIG-009), so the
files' column **Signature** never showed it; the binaries' column read the archive's state, which no signature covers. The method and the
provider stand in the version's signatures (R-SIG-034).

| Option | For | Against |
|---|---|---|
| (a) A column **Signature** in the recipe revisions' table and the binaries' while one of them carries a signature: the manifest's badge, or the muted word of a state without one, as a file's fact says it, with the method and provider under it (chosen) | Seen where a person picks the revision; the words and look of every format's file | One read of the version's signatures while a revision reads **Scheme not supported** |
| (b) A note under the version's head | No column | Does not say which revision is signed |
| (c) The tab **Signatures** alone | Nothing new | Nobody looks there before an install, and it names the revision by a path |

**Choice:** (a). **Applied in the spec:** R-CONAN-026, R-CONAN-029.

### Q-CONAN-78 · A version is no longer upstream while its upstream lists none of its revisions

Status: **Decided by the development agent** on 2026-12-22 in building package CONAN-13 — selected from the options below; it stands until
the owner objects. Built: `ListedVersions` of [remote.go](../../../internal/formats/conan/remote.go). Tests:
`TestR_CONAN_017_ARevisionTheUpstreamNoLongerListsCarriesTheFactUntilItIsListedAgain` (unit), integration `conanremote`.

Context: with each revision marked on its own (Q-CONAN-79), the version's mark of R-REPO-079 could follow from its revisions' marks. Its
sentence says that the upstream no longer offers the version; `conan install` without a lockfile takes the upstream's `latest`, which may
be a revision the remote does not hold.

| Option | For | Against |
|---|---|---|
| (a) Any held revision gone | Seen at once | Says "no longer upstream" of a version the upstream still installs |
| (b) The newest held revision gone | Matches what an install without a lockfile took before | The same, when the upstream lists an older or a newer revision |
| (c) No revision listed: the `404` of `latest` or `revisions`, or a `revisions` that lists none (chosen) | True of the version, as R-REPO-079 and Q-REPO-622 mean it; a dropped revision is seen on its own row | A version whose held revisions are all gone while the upstream lists a newer one shows its marks on the tab **Revisions** alone |

**Choice:** (c). **Applied in the spec:** R-CONAN-017, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-079.

### Q-CONAN-79 · A remote's revision its upstream no longer lists carries the fact on its row

Status: **Decided by the development agent** on 2026-12-22 in building package CONAN-13 — selected from the options below; it stands until
the owner objects. Built: `conan_revisions.upstream_gone_at`
([00340_conan_revision_upstream_gone.sql](../../../internal/meta/postgres/migrations/00340_conan_revision_upstream_gone.sql)),
[upstream_revisions.go](../../../internal/formats/conan/upstream_revisions.go), `UpstreamRevisions` of the data port, `upstreamGone` of
[view.go](../../../internal/formats/conan/view.go). Tests: `TestR_CONAN_017_ARevisionTheUpstreamNoLongerListsCarriesTheFactUntilItIsListedAgain`
(unit), integration `conanremote`, web unit `conan-delete-act.spec.ts`.

Context: an upstream may drop one recipe revision and keep the version. The fact was kept per version (Q-REPO-620), so the tab
**Revisions** could not say which revision went. A remote's `revisions` and `latest` of a version
and of a binary are stored documents; their fill runs the format's `OnFill`.

| Option | For | Against |
|---|---|---|
| (a) A column `upstream_gone_at` of `conan_revisions`, set and cleared from the stored lists, the `404`s and a fetched file (chosen) | One row per revision already, recipe and package alike; read by the statements that list the revisions | A column only a remote fills |
| (b) Rows of `version_upstream_gone` keyed by `<version>#<rrev>` | The table of R-REPO-079 | A version key that is not a version: every reader of the table would have to tell them apart |
| (c) Read from the stored `revisions` at each view | Nothing stored | The view would read and parse the upstream's documents; a `404` leaves no list to read |

**Choice:** (a). A binary carries its newest package revision's mark. A binary search that leaves a binary out marks nothing (H-4696).
The view answers it as `upstreamGone {at}`, in the form of the version's (R-REPO-079). **Applied in the spec:** R-CONAN-017, R-CONAN-026,
[api-and-ui.md](../api-and-ui.md) Q-UI-2577.

### Q-CONAN-80 · Resolving the links of an archive draws on one budget of work

Status: **Decided by the development agent** on 2026-12-23 (package SRF-CONANLINK-1) — selected from the options below; it stands until
the owner objects. Built: `MaxLinkWork`, `linked` and `resolver` of [archive.go](../../../internal/formats/conan/archive/archive.go), the
count of link targets in `admit` of [tar.go](../../../internal/formats/untrusted/tar.go). Tests:
`TestR_CONAN_012_TheLinksOfAnArchiveAreResolvedWithinABound`, `TestR_ARCH_028_TheTargetsOfLinksAreCountedTogether` (unit).

Context: each link is resolved through up to 40 others (Q-CONAN-40), and each round looks up every leading folder of the path. A link to
the head of a chain of 40 paths of 4 KB took 8 ms, so an archive of 100,000 such links, a few megabytes compressed, held a core for some
13 minutes [derived], past the pass's deadline, which the resolving did not read. The targets, up to 4 KiB each as written, counted
against no bound.

| Option | For | Against |
|---|---|---|
| (a) A budget of 1 GiB per archive: the bytes of each path looked up and joined, 64 more per step; the targets of an archive's links at most 16 MiB together; the context read once per link (chosen) | A fixed ceiling; the refusal depends on the archive, not on the host's load | One more constant |
| (b) The context alone | One line | Up to 30 s of a core per upload; the same archive passes on one replica and is refused on another |
| (c) The resolved end of each link kept | Fast for chains | A long path under many different links stays quadratic |
| (d) A tree of path components | Linear | Millions of nodes and over 1 GB at the worst [derived]; much more code |
| (e) A bound on the number of links | Simple | Refuses a sysroot or toolchain package of thousands of links and still admits the expensive shape with few |

**Choice:** (a). Past the budget the archive is past the bounds of the check: `400 conan_invalid_archive` for an upload, stored with
`conan.unchecked` by a remote (Q-CONAN-49). Measured once on a developer machine:

| Archive | Work | Time of its links |
|---|---|---|
| 99,900 links to the head of a chain of 40 paths of 4 KB | refused at 1 GiB | 0.06 s |
| 95,000 links to one name of 4 KB beside 4,000 names of that length | within it | 0.6 s, the slowest of the shapes tried |
| 99,000 links of 104-byte paths, in chains of three as shared libraries have them | 180 MiB | 0.16 s |

The count of the targets holds in the shared tar reader, so for every format whose archives may hold links. A target counts by the longer of
its spelling and the path it resolves to, since a caller may keep either. **Applied in the spec:** R-CONAN-012, R-CONAN-018, H-4355;
[architecture.md](../architecture.md) R-ARCH-028.

### Q-CONAN-82 · A line of a recipe without a token is no line

Status: **Decided by the development agent** on 2026-12-24 (package SRL-CONANPARSE-1) — selected from the options below; it stands until
the owner objects. Built: `lexer.end` of [tokens.go](../../../internal/formats/conan/recipe/tokens.go). Tests:
`TestR_CONAN_027_AnEmptyContinuationLineIsABlankLine`, `FuzzR_CONAN_027_Read` (unit).

Context: white space and a backslash before an empty line are a blank line to Python. In the recipe's class the reader took them for a
statement without tokens and panicked: the upload answered `500`, and a remote fetched the file again for every request.

| Option | For | Against |
|---|---|---|
| (a) The lexer hands on only a line with a token; a fuzz target asserts that no input panics (chosen) | Closed at the root for every reader of a line; the fuzz target looks for the next gap | Another, unknown panic of the reader is still a `500` |
| (b) (a), and a panic of the reader contained as "no facts" | A reader's bug costs the facts and not the upload (Q-CONAN-41) | The revision stays without facts for good, and the bug shows as a log line alone |

**Choice:** (a). The facts of the 4,139 `conanfile.py` of conan-center-index are the same before and after [V]. **Applied in the spec:**
R-CONAN-027.

### Q-CONAN-83 · A set of the search's pattern is a table of ASCII

Status: **Decided by the development agent** on 2026-12-24 (package SRL-CONANPARSE-1) — selected from the options below; it stands until
the owner objects. Built: `ascii`, `bracket` and `class` of [pattern.go](../../../internal/formats/conan/refs/pattern.go). Tests:
`TestR_CONAN_003_ASetMatchesTheCharactersItIsWrittenWith`, `TestR_CONAN_003_ALongSetIsTheSetOfItsDistinctCharacters` (unit).

Context: a pattern matches nothing past 200 characters, a set counting as one, however long. Each character of a reference was compared
with every character of the set, for every reference of the repository; only the request line bounds the set.

| Option | For | Against |
|---|---|---|
| (a) A set compiled once into 128 bits, case fold and negation included (chosen) | No new bound and no refusal; Conan's rule stays exact; the cost per reference does not depend on the query | Holds for ASCII alone, which every reference is (R-CONAN-003) |
| (b) A bound on the pattern's length | One line | One more number to document; a wrong answer for a long valid set, and hundreds of comparisons a character within the bound |

**Choice:** (a). The pattern is compiled in one pass: a text of many `[` without a `]` was read to its end for each. A set whose dropped
range leaves `!-` at its start (`[b-a!-z]`, which Python reads as neither `-` nor `z`) answered `500` and is read as Python reads it.
Measured once on a developer machine, a query of 60,000 characters:

| Query | Before | After |
|---|---|---|
| `*` and one set, against one reference of 200 characters | 14 ms | 4 µs |
| `[` alone, compiled | 0.9 s | 9 ms |

217,793 random sets answer all of ASCII as Python 3.14's `fnmatch` does, but for one letter: Python's `re` also takes `İ` and
`ı` (U+0130, U+0131) for a case of `i`, which Unicode's simple case folding does not. **Applied in the spec:** R-CONAN-003.

### Q-CONAN-1190 · A search for one name is withheld for that name alone

Status: **Decided by the development agent on 2026-12-25** (package SRF-CONANVIRTSTEM-1) — selected from the options below; it stands until
the owner objects.

Context: the search guard also holds the stem of a protected prefix, `boost` of `boost-*`, since a typed word may be the start of a
protected name. A virtual repository judged a pattern of one name and each hit by it too: a claim of `boost-*` kept the version range
`boost/*` from the upstream and the recipe `boost` out of the answer, although nothing protects `boost`.

| Option | For | Against |
|---|---|---|
| **(a) One name is judged by its own resolution, a pattern over several by the guard with its stems (chosen)** | The rule of Q-CUR-1350 for a query about one package, now through a virtual repository too | Two questions in one search |
| (b) No stems for Conan | One question | `boost*` would tell the upstream the start of a protected name |
| (c) As it was | Nothing to build | A dependency on `boost` with a version range fails through the virtual repository and works on the remote |

**Choice:** (a), one name is judged exactly.

| Under a claim or a block of `boost-*` | Sent to the upstream |
|---|---|
| `boost`, `boost/*`, `boost/1.86.0` | yes: Conan matches the name `boost` alone |
| `boost-secret`, `boost-secret/*` | no |
| `boost*`, `boost-*`, `*boost-secret*` | no |

**Applied in the spec:** R-CONAN-019, R-CONAN-021. Code: `Names` of [pattern.go](../../../internal/formats/conan/refs/pattern.go), `virtualSearch` and `searchMember` of
[virtual_read.go](../../../internal/formats/conan/virtual_read.go), `KeepsPackage` and `KeepsName` of
[searchguard.go](../../../internal/formats/searchguard/searchguard.go). Tested by `TestR_CONAN_019_APatternOfAProtectedNameStaysHere` and
`TestR_CONAN_021_AHitIsJudgedByItsExactName` (unit).

### Q-CONAN-3180 · Every token the endpoint accepts logs Conan in, without a setting

Status: **Decided by the development agent on 2026-12-26** (package SRF-CONANLOGIN-1) — selected from the options below; it stands until
the owner objects.

Context: `authenticate` called npm's legacy login (R-AUTH-035), which brought two refusals along: `auth.clients.npm_legacy_login: false`
refused every Conan login, with a sentence about `.npmrc`, and the token of a CI identity was refused always, though every other route of
the format takes it. The route is the client's only way to credentials (Q-CONAN-5).

| Option | For | Against |
|---|---|---|
| (a) Every token, and a setting of Conan's own | The two clients are apart; a switch for the operator | Off makes every Conan repository that is not public unusable; a key nobody asked for |
| (b) Every token, and one setting for both clients | One key | Renames npm's key for no gain to npm; an operator who means npm alone still switches Conan off |
| **(c) Every token the authentication stage accepted, no setting (chosen)** | One place decides a token, by the endpoint's rules, as on every other route; `auth.clients.basic.enabled` already switches a token as a password | Conan's login cannot be switched off alone |

**Choice:** (c): the route hands back the token the stage accepted. The legacy login of npm carries its token in the request's body, past
the stage, so it has a check and a switch of its own. Conan's token arrives in the `Authorization` header, and the stage has decided it
when the route runs: the route adds no way in. A token sent as Bearer stays a `401` (option (b) of Q-BAS-604, not chosen).

**Applied in the spec:** R-CONAN-008, a note at Q-CONAN-5; [identity-and-authentication.md](../identity-and-authentication.md) R-AUTH-033,
R-AUTH-035; [bastion.md](../bastion.md) Q-BAS-604. Code: `handleAuthenticate` of
[login.go](../../../internal/formats/conan/login.go). Tested by `TestR_CONAN_008_Login` (unit) and `conanlocal` (integration).

### Q-CONAN-10490 · An unfinished upload goes to the trash can seven days after its last file

Status: **Decided by the development agent** on 2026-12-27 in building package GAP-58 — selected from the options below; it stands until
the owner objects. Built: [sweep.go](../../../internal/formatdata/conan/sweep.go), `arrived` of
[upload.go](../../../internal/formats/conan/upload.go).

Context: an upload stopped before its manifest is served to nobody (R-CONAN-014), and its files counted in the quota until a person deleted
them.

| Option | For | Against |
|---|---|---|
| (a) A daily task, a fixed period of seven days since the last file, the files to the trash can (chosen) | Nothing to configure; what was taken by mistake is restored; a CI job's retry comes long before | A person who wants the space at once deletes the folder |
| (b) The period as a setting | An installation with other habits | A setting nobody needs to find: the trash can already keeps the files for its own period |
| (c) Removed for good | The space is free at once | No way back for an upload somebody meant to finish |
| (d) A condition of the cleanup rules | One place for removals | Every repository needs a rule for what no repository wants to keep |

**Choice:** (a). The trash can names the cause, **Unfinished upload, removed automatically**: nobody deleted it, and no rule did. The sweep locks the package,
the files and the revision as every removal does and decides again, so an upload that goes on keeps its files. **Applied in the spec:**
R-CONAN-014; [storage.md](../storage.md) Q-STOR-748; [operations-and-observability.md](../operations-and-observability.md) R-OPS-019.

### Q-CONAN-10500 · A copy out of a remote asks the upstream which files a revision has

Status: **Decided by the development agent** on 2026-12-27 in building package GAP-58 — selected from the options below; it stands until
the owner objects. Built: `CopyFetches`, `VersionClosure` and `sayMissingMetadata` of [copy.go](../../../internal/formats/conan/copy.go).

Context: an archive may be `.tgz`, `.txz` or `.tzst`, and a revision may have files below `metadata/`, a signing plugin's among them, which
no manifest names. A copy that guesses the names misses both.

| Option | For | Against |
|---|---|---|
| (a) Read the revision's `files` through the remote, then fetch what it lists; without a list, what the manifest says is missing under Conan's default name (chosen) | One request says which archive exists and which `metadata/` files; a revision held whole needs no upstream | One request per revision whose answer is past its period |
| (b) Try each of the three names | No list needed | Up to six requests answered `404` for a recipe, and `metadata/` stays behind |

| Of a `metadata/` file | Rule | Why |
|---|---|---|
| Its fetch fails | the version is copied, with a note | the recipe and the binaries are whole without it, and a log must not block a promotion |
| How many | 100 of a revision and copy, those the remote lacks first | each is a request to the upstream; the same copy again brings the next |
| The target has it with other bytes | as out of a local repository: `exists`, unless **Overwrite** is on | one rule for both sources |

**Choice:** (a). **Applied in the spec:** R-CONAN-015; [storage.md](../storage.md) Q-STOR-36070.

### Q-CONAN-10510 · A rule that keeps the newest revisions has the recipe revision as its unit

Status: **Decided by the development agent** on 2026-12-27 in building package GAP-58 — selected from the options below; it stands until
the owner objects. Built: [revisions.go](../../../internal/cleanup/revisions.go), `CleanupRevision*` of
[cleanup.sql](../../../internal/meta/postgres/queries/cleanup.sql), migration 00384.

Context: a CI that exports a recipe with each commit adds a revision to one version each time, and a rule removed whole versions only.

| Option | For | Against |
|---|---|---|
| (a) A condition of the cleanup rules that makes the revision the rule's unit (chosen) | Preview, scheduled deletion, **Keep**, the report and the schedule work as for versions | The rule cannot rank versions too: that is a second rule |
| (b) A setting of the repository, applied by a sweep | One number | No preview, no **Keep**, and a second place that deletes |
| (c) The condition trims revisions while the rule's unit stays the version | One rule for both | A count, a mark and an exception would mean a version here and a part of one there |

| Point | Rule | Why |
|---|---|---|
| Who reads the revisions | the cleanup engine, from Conan's tables, as it reads a remote's cached tags (Q-OCI-342) | one format has them; the format contract stays as it is |
| Package revisions | none of their own: a recipe revision goes with its binaries | the binaries of the newest recipe revision are what clients install |
| The version's latest protection | not needed: the newest N of each version are never matched | N is at least 1 |
| Where the editor offers it | **Advanced settings**, for Conan alone | an expert's setting of one format |

**Choice:** (a). **Applied in the spec:** R-CONAN-027; [storage.md](../storage.md) R-STOR-038, R-STOR-039, R-STOR-041, R-STOR-042.

### Q-CONAN-20230 · A Conan client is told to wait at most 30 seconds

Status: **Decided by the development agent on 2026-12-31** (package SRF-CONANWAIT-1) — selected from the options below; it stands until
the owner objects.

Context: R-CONAN-010, [bastion.md](../bastion.md) R-BAS-091. The client sleeps the `Retry-After` of a `429` before it reports anything, and
a refusal can last a quarter of an hour (a failed-authentication timeout) or a day (a block). It prints the refusal's sentence, which names
the whole wait, once it gives up [V-doc]; of an upload's file it prints the status alone.

| Option | For | Against |
|---|---|---|
| (a) At most 30 s, declared by the format as NuGet and Ansible Galaxy do (chosen) | One mechanism, held by kit check 19 at the main installation and at a Bastion; a short limit during an upload still passes on the retry; the sentence keeps the whole wait | The client still waits its retries before it prints the sentence |
| (b) Another status, without a wait | The sentence at once | It would say something else than what happened, `401` would ask for credentials again, and a short wait would not be retried |
| (c) No `Retry-After` at all for a wait above the cap | Short waits honoured, long refusals reported at once | A second meaning of the cap for one format, and an interface change |
| (d) A smaller cap, such as 5 s | A shorter silence | A wait between 5 and 30 s fails where it would have passed, and nothing measured names the number |

**Choice:** (a). How long the client takes to give up at 30 s is not measured; it depends on its own number of retries. **Applied in the
spec:** R-CONAN-010, R-CONAN-029; [bastion.md](../bastion.md) R-BAS-029, R-BAS-058, R-BAS-091.

### Q-CONAN-34970 · The catalogue reads a recipe search up to 100,000 references

Status: **Decided by the development agent on 2027-01-01** (package SRF-CONANBOTHSIDES-1) — selected from the options below; it stands until
the owner objects. Built: `readResults` of [query.go](../../../internal/formats/conan/query.go) over `ReadListing` of
[listing.go](../../../internal/formats/untrusted/listing.go), `nameVersions` of [catalogue.go](../../../internal/formats/conan/catalogue.go).

Context: a Conan remote answers a pattern with every reference it matches; the request names no number of them, and the answer names
references, not packages, in an order of the remote's own. The tab Upstream shows the first 100 names of Q-CONAN-59, so it reads the
whole answer before it knows them.

| Option | For | Against |
|---|---|---|
| (a) Up to 100,000 references, the bound of every list of a Conan remote, each charged before it is read; a search past it ranks those and says that there are more; the versions of one name past it are refused (chosen) | The name the text spells comes first; the memory guard knows what a search costs; a part of a package's versions never passes for all of them | The names of a search past the bound are those of the references read |
| (b) As many references as the tab shows names | The least to read | The name the text spells may stand behind them, and a name's newest version as well |
| (c) A search past the bound refused | One rule for both questions | Nothing is shown where 100 names are wanted |

**Choice:** (a). The client's own search of a remote (R-CONAN-019) and the shadowing check read the answer by the same function; past the
bound the client is answered `502`, which names it, and the check is undetermined unless a reference read is of the name. **Applied in the spec:** R-CONAN-020.

### Q-CONAN-49100 · The manifest of a file that is passed through lives with its request

Status: **Decided by the development agent on 2027-01-02** (package SRF-PASSTHROUGH-2) — selected from the options below; it stands until
the owner objects. R-CONAN-018. Built: `withManifests`, `fetchPassed` and `pendingManifests` of
[passed_manifest.go](../../../internal/formats/conan/passed_manifest.go), `manifestOf` of
[fill.go](../../../internal/formats/conan/fill.go). Tests: `TestR_CONAN_018_APassedFileIsHeldToItsManifest`,
`TestR_CONAN_018_AManifestIsChargedBeforeItIsFetched`, `TestR_CONAN_018_TheManifestsPendingOnAReplicaAreBounded`,
`TestR_CONAN_018_EachMemberPassesAFileByItsOwnSetting`, `TestR_CONAN_018_AMemberWithoutTheFileLeavesNoManifestBehind`, kit check 32 in
`TestR_CONAN_001_Conformance` (unit).

Context: every file of a revision is held to the revision's manifest. A remote with `cache.storeArtifacts: false`
([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044) stores no manifest to read.

| Option | For | Against |
|---|---|---|
| (a) The request fetches the manifest, holds it for its one file and lets it go (chosen) | The check is the same as of a stored file; nothing outlives the request | One small upstream request more for each file |
| (b) A map of manifests on the replica | One request for the files of a revision | A cache of bodies of up to 16 MiB in the mode that keeps none |
| (c) The manifest is stored as a document | One request for each period | An artifact kept by a remote that says it keeps none |
| (d) The format refuses the mode | Nothing to build | The protocol does not ask for it |

**Choice:** (a).

```mermaid
flowchart LR
  G[request for a file] --> P{manifest stored?}
  P -- yes --> F[file fetched]
  P -- no --> B{"fewer than 256 held, fewer than 64 by this remote?"}
  B -- no --> X["503, Retry-After"]
  B -- yes --> W{room in the work memory?}
  W -- no --> X
  W -- yes --> M[manifest fetched, held to the revision] --> F
  F --> C{the file matches the manifest?}
  C -- yes --> D[delivered, nothing stored]
  C -- no --> E[502]
```

| What holds | How |
|---|---|
| No file goes out unchecked | Without a manifest of the request and without a stored one the check answers `503` |
| One request reads its own manifest alone | It is kept under the remote's ID and the manifest's path, in the request's context; through a virtual repository each member has its own, and a member that lacks the file lets its manifest go before the next one is asked |
| One manifest is bounded | 16 MiB, as a stored one; a longer one ends the request before the file is asked for |
| Together they are bounded | 256 at once on a replica, counted from before the fetch to the end of the check. The work memory is charged for a manifest before its bytes are read, and for its parse; a replica without room refuses the request and asks the upstream for nothing |
| One remote leaves room for the others | A remote holds at most a quarter of the places and of the work memory's share |

**Applied in the spec:** R-CONAN-018, H-4391, [repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-595.

## What this does not cover

### H-4340 · A recipe revision in scm mode is taken as written

Component: the completion check (R-CONAN-012). Subject: a recipe exported with `revision_mode = "scm"`, whose 40-digit revision is the
commit of its repository [V-doc]. **Live** for such recipes: Quader cannot check the commit, so two uploads with one revision and different
files are told apart only by the second being refused as other bytes (R-CONAN-013); the manifest and the archives are still checked
against each other. On a remote that stores no artifacts each file of such a revision is checked against the manifest fetched with it;
nothing holds the files of one revision to one manifest.

### H-4345 · No advisories for Conan packages

Component: advisories (R-CONAN-027, Q-CONAN-32). Subject: every C and C++ library in a Conan repository. **Live**: OSV holds no Conan
data on 2026-12-19 [V-live], so no version is reported vulnerable and no download is held for an advisory. What makes it end: OSV
publishing the ecosystem `ConanCenter`.

### H-4346 · `conan audit` is not served

Component: advisories (R-CONAN-027). Subject: a user who runs `conan audit scan` or `conan audit list`. **Live**: the command asks its own
provider, ConanCenter's by default with a token of its own registration [V-doc]; Quader neither serves a provider nor passes the references
on.

### H-4347 · The client keeps the user's token in plain text

Component: the login (R-CONAN-008, Q-CONAN-5). Subject: `$CONAN_HOME/.conan.db` of every machine that logged in. **Live**: Conan stores the
token without encryption [V-doc]; whoever reads the file holds the token until it is revoked or expires. A CI that logs in from its
environment in a fresh home leaves it in the job's home only.

### H-4349 · Quader verifies no Conan signature

Component: signatures (R-CONAN-029, Q-CONAN-34). Subject: revisions signed by a package signing plugin. **Live**: the screen marks the
scheme as not supported and names the plugin's method and provider as its file says them; only the client's plugin checks them, and a file
somebody wrote by hand is shown the same.

### H-4350 · A mirror fetches recipes, not binaries

Component: the mirror (R-CONAN-020). Subject: a remote mirrored ahead of an outage. **Live**: binaries are fetched when a client installs
them; a configuration no client installed before the outage is not served while ConanCenter is away.

### H-4352 · A file already stored is sent again

Component: the ping (R-CONAN-007, Q-CONAN-4). Subject: an upload of a new revision whose archive's bytes Quader already holds. **Live**:
without `checksum_deploy` the client sends every file in full; Quader stores it once by its content.

### H-4354 · Links out of a package are refused

Component: the archive check (R-CONAN-012, Q-CONAN-40). Subject: a package whose folder holds a symbolic link with an absolute target or
one that leaves the folder (a link to a system library). **Live** for such packages: the upload answers `400` "The archive
conan_package.tgz is not one Quader reads: …", while Conan writes and extracts them.

### H-4355 · A package past the bounds of the archive check is refused

Component: the archive check (R-CONAN-012, Q-CONAN-39, Q-CONAN-80). Subject: an archive of more than 100,000 members or 2 GiB inflated, one
that compresses past 100:1 as a whole beyond 64 MiB, one not read within 30 s, or one whose links take more than 1 GiB of work to resolve or have more
than 16 MiB of targets. **Live** for such packages: the upload answers `400` with the bound crossed.
ConanCenter's `boost/1.86.0` for Linux is far from each, measured once on 2026-12-20 (the package of 22,371,316 bytes, 15,856 members,
206,090,240 bytes inflated, its 1.3 MB manifest checked against it; a developer machine under a load of 44; the other two compressions
packed from the same tar):

| Compression | Bytes | The check |
|---|---|---|
| gzip (`.tgz`) | 22.4 MB | 1.6 to 1.8 s |
| xz (`.txz`) | 13.2 MB | 3.3 to 3.9 s |
| Zstandard (`.tzst`) | 19.8 MB | 0.9 to 1.0 s |

By these rates (derived, not measured) an xz archive reaches 30 s at about 1.6 GB inflated, so the time is crossed before the 2 GiB for xz
alone.

### H-4391 · A remote's archive past the bounds of the check is not compared with its manifest

Component: the remote's fill (R-CONAN-018, Q-CONAN-49). Subject: an archive of an upstream past the bounds of H-4355. **Live** for such
packages on every remote: it is stored and served with the property `conan.unchecked`, which the version's page marks (Q-CONAN-66); a
remote that stores no artifacts passes it on, and no page marks it. Its manifest, `conanfile.py` and `conaninfo.txt` are checked, and the whole archive where the upstream states `X-Checksum-Sha256`, as
ConanCenter does. No package of ConanCenter is known to be past a bound; its `boost/1.86.0` is far from each.

### H-4392 · A revision the upstream dropped keeps only the files Quader fetched

Component: the held revisions (R-CONAN-017). Subject: a recipe revision neither mirrored nor downloaded ahead, whose `conan_sources.tgz`
no client fetched, as only a build from source does, or a binary whose recipe's `conan_export.tgz` was not; and an older recipe revision of
a mirrored version, which a mirror does not take (Q-CONAN-61). **Live** once an upstream deletes the revision: its `files` answer names what
the remote holds, so a build from source through Quader misses the exported sources and fails in the recipe. The newest revision of each
version a mirror keeps, and of each version downloaded ahead, has every recipe file. A repository that must outlive its upstream mirrors
its names, builds each pinned recipe once through Quader, or copies the version into a local repository: the copy fetches the missing
files while the upstream has them, and is refused where it has them no longer (Q-CONAN-57).

### H-4400 · A remote whose search answers `404` shadows nothing

Component: the shadowing check (R-CONAN-020, Q-CONAN-62). Subject: a remote whose server answers the recipe search with `404` or `410`.
**Dormant** for ConanCenter, which serves the search [V-live 2026-12-20]; not verified for other servers. Such a remote is read as serving no name, so a local's first
upload of a name it serves is taken and the local's recipe shadows the remote's in a virtual repository. The remote's search is off on its
tab Upstream as well, which shows it.

### H-4695 · A version two local repositories hold offers no Delete on its page

Component: the version's page (R-CONAN-015, Q-CONAN-76). Subject: a version copied into a second local repository. **Live**: the tab
**Revisions** offers **Delete** only where one available local repository holds the version, since its rows do not say whose they are;
the folder's **Delete** among each repository's files removes a revision there.

### H-4696 · A dropped revision is marked only when its version's list is read

Component: the marks of single revisions (R-CONAN-017, Q-CONAN-79). Subject: a remote's older revision, or a binary's package revision,
that its upstream deleted. **Live**: an install without a lockfile reads `latest`, which names one revision and marks none, and a binary
search that leaves a binary out marks nothing, nor does a mirror pass, which reads `latest`; the mark comes with the next read of the
version's or the binary's `revisions` after its period (`conan list "<ref>#*"`, a lockfile's revision the remote does not hold), or with
the `404` of the revision's `files`, which an install of that revision reads. The version's page renews no Conan document (Conan names no
page of R-REPO-027's renewal). Until then the tab **Revisions** shows the revision unmarked; it is served either way.
