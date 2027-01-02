# Ansible Galaxy repositories

Status: built (block B, unit F0 of [FULL.md](../../projektplan/FULL.md)), R-ANS-047 (the upstream catalogue and the delivery rules of a
remote, [remote-curation.md](../remote-curation.md)) among it: the format skeleton, the local class (publish, import tasks, the
three read operations, tombstones, the reindex, the package screens), the remote class with the mirror and roles by translation, the
virtual class, the client surface, the import of an existing Galaxy (R-ANS-027) and the hub token exchange (R-ANS-019, never run against
the service, [H-842](#h-842--the-hub-token-exchange-is-specified-from-documentation-and-never-run-against-the-service)). It is the first
registry after the beta because it replaces a Galaxy system the owner runs today.
The documentation of a collection version (the Documentation and Contents tabs, R-ANS-033 to R-ANS-046) is built: the
generator, the rows, the route `docs-blob/` for the three classes, the three operations, the fetch job, the counting stub, the screens and
the end-to-end rows.

This page specifies how Quader serves Ansible content to `ansible-galaxy`: the format `ansible` for local, remote and virtual
repositories; the subset of the Galaxy API that `ansible-galaxy collection install`, `collection publish`, `role install` and a
`requirements.yml` call; how a local repository takes collection archives and validates them; how a remote repository proxies the
public Galaxy (and a second Galaxy-compatible hub) and what a mirror of it keeps; how roles are served and what is left out; how a
virtual repository merges its members and takes publishes; how Quader tokens reach the Galaxy clients; what Quader can say about the
digest, the signatures and the vulnerabilities of a collection; how the content of an existing Galaxy instance is imported; the
client setup instructions; and the test suites. Mechanisms shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, virtual resolution, remote request path, URL rewriting, mirror engine, the reindex operation | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-016 to R-REPO-029, R-REPO-041, R-REPO-043, R-REPO-048, R-REPO-050 to R-REPO-059) |
| Items, blobs, the upload pipeline, the trash can, garbage collection | [storage.md](../storage.md) (R-STOR-003 to R-STOR-005, R-STOR-012, R-STOR-022) |
| Credential sources, challenges, tokens, anonymous access | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002, R-AUTH-033) |
| Actions, patterns, ownership, claims, the virtual gate | [authorization.md](../authorization.md) (R-AUTHZ-005 to R-AUTHZ-009, R-AUTHZ-016, R-AUTHZ-018) |
| Format contract, untrusted input, read budget, jobs | [architecture.md](../architecture.md) (R-ARCH-008 to R-ARCH-012, R-ARCH-016, R-ARCH-027, R-ARCH-028) |
| Export classes, revision columns, revocation journal | [backup-and-restore.md](../backup-and-restore.md) (R-BAK-004, R-BAK-008, R-BAK-024) |
| The copy of packages from an existing registry | [import.md](../import.md) (R-IMP-001 to R-IMP-009) |
| Vulnerability scanning | [vulnerability-scanning.md](../vulnerability-scanning.md) |

Covers: [formats/ansible.md](../../features/formats/ansible.md) (`PKG-ANSIBLE-*`); the section [Catalog coverage](#catalog-coverage) lists
every entry with what is built, what stays and what is not offered.

External references, normative wherever this page does not say otherwise: the Galaxy API as the public Galaxy and the
[galaxy_ng v3 API documentation](https://docs.ansible.com/projects/galaxy-ng/en/latest/community/api_v3.html) describe it, and the
behaviour of `ansible-galaxy` in ansible-core (section "Client and library behaviour this page relies on"); [semantic versioning
2.0.0](https://semver.org/spec/v2.0.0.html); [netrc](https://www.gnu.org/software/inetutils/manual/html_node/The-_002enetrc-file.html).
The Galaxy protocol is a third-party standard; Quader implements the subset below and no more.

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<base>` | Quader's public base URL of the endpoint the request arrived on; `https://quader.example.com` in examples (# example) |
| `<repo URL>` | `<base>/api/ansible/<projectKey>/<repoKey>/` with its trailing slash; this is the Galaxy server URL a client is configured with, and route paths below are relative to it |
| `<ns>`, `<name>` | the namespace and the name of a collection (`community`, `general`); the collection is `<ns>.<name>` |
| `$QUADER_TOKEN` | a Quader token (`qdr_pat_…`, `qdr_sat_…` or `qdr_cit_…`, INV-8) |

Project and repository keys used in examples (# example): the project `web` with `ansible-local` (local), `galaxy` (remote of
`https://galaxy.ansible.com/api/`, mode `pullThrough`), `galaxy-mirror` (remote of the same upstream, mode `mirror`) and `ansible`
(virtual over `ansible-local` and `galaxy`, deploy target `ansible-local`). A client is configured with the server URL
`https://quader.example.com/api/ansible/web/ansible/`.

Priorities: every requirement below is **P1**, as the catalog page rates its entries and as the owner set the unit F0.

## Client and library behaviour this page relies on

<details>
<summary>Verified on 2026-11-10 against the public Galaxy and the source of ansible-core, and what is not verified yet</summary>

Versions checked: the **public Galaxy** (`https://galaxy.ansible.com/api/`, answering on 2026-11-10); **ansible-core 2.21.6**
(the newest on PyPI that day; its `ansible/galaxy/api.py`, `token.py`, `role.py`, `collection/concrete_artifact_manager.py`,
`cli/galaxy.py` and `module_utils/urls.py` were read from the wheel); **ansible-core 2.17.14** (the oldest the catalog names; the same
files were compared with 2.21.6 and the differences listed below); **ansible-core 2.15.8** (installed on the development host; a
collection and a role were installed from the public Galaxy with `-vvvv` and the requests read from the log). The e2e set (R-ANS-032)
runs 2.17.14 and 2.21.6 against Quader.

| Fact | How it was verified | Where this page uses it |
|---|---|---|
| The client first requests the configured server URL and expects a JSON object with `available_versions` (2.21.6); when that fails, or a `GalaxyError` is raised, it requests `<url>/api/` once and uses that URL as the API root; 2.17.14 without `available_versions` assumes `v1` and `v2`, 2.21.6 treats it as an error | `g_connect` in `api.py` of 2.21.6 and 2.17.14 | The repository URL answers the discovery document itself (R-ANS-003, Q-ANS-3) |
| The public Galaxy answers `GET /api/` with `{"available_versions":{"v3":"v3/","v1":"v1/"}}` | `curl` | The shape of the discovery document |
| Every later URL is `<api root>` + the value of `available_versions[v3]` + `collections/<ns>/<name>/versions/?limit=100`, then `.../versions/<version>/`, with a trailing slash; 2.21.6 follows `links.next` of the version list after `urljoin(api root, link)` and wants a `/` at the start of a link without a scheme, 2.15.8 and 2.17.14 put the link where the path stands in the list's address, so a whole address ends up behind the origin twice | `get_collection_versions`, `get_collection_version_metadata` in 2.21.6; the request log of 2.15.8 (`/api/v3/collections/geerlingguy/mac/versions/?limit=100`, then `.../versions/5.0.0/`, then the download) | R-ANS-004 |
| The fields of a version document that the client reads: `namespace.name`, `collection.name`, `version`, `download_url` (must be absolute or start with `/`), `artifact.sha256`, `metadata.dependencies`, `href`, `signatures` (list of objects with `signature`), `requires_ansible`; of the version list: `data[].version`, `data[].requires_ansible` and `links.next`; of the collection document: `updated_at`, `created_at` (cache invalidation) | `get_collection_version_metadata`, `get_collection_versions`, `get_collection_metadata` in 2.21.6 | The documents Quader renders (R-ANS-004) |
| The public Galaxy serves `GET /api/v3/collections/<ns>/<name>/...` as a **302** to `/api/v3/plugin/ansible/content/published/collections/index/<ns>/<name>/...`; its version list has `meta.count`, `links.{first,previous,next,last}` and `data[]` ordered newest first, every one of these links is an absolute path without an origin; `limit` at most 100 on the collection index (the version list's cap was not probed); a missing collection answers 404 `{"errors":[{"status":"404","code":"not_found","title":"Not found."}]}` | `curl -D -` | The remote adapter follows redirects of the upstream; the error shape (R-ANS-007) |
| The version document of the public Galaxy is large (community.general 10.0.0: 848,148 bytes, because `metadata.contents` lists every plugin) and its `download_url` is `https://galaxy.ansible.com/api/v3/plugin/ansible/content/published/collections/artifacts/<ns>-<name>-<version>.tar.gz`, which answers 302 to a signed `https://galaxy.ansible.com/api/pulp/content/published/<file>?expires=…&validate_token=…` on the same host | `curl` | Bound of a stored document and the trimmed rendering (R-ANS-017, Q-ANS-10) |
| The documentation of a version is **not** in the version document. The public Galaxy and the owner's galaxy_ng serve it at the version's `href` plus `docs-blob/` (`…/collections/index/<ns>/<name>/versions/<version>/docs-blob/`) as `{"docs_blob":{"contents":[…],"collection_readme":{"name","html"},"documentation_files":[{"name","html"}]}}`. The version document carries `metadata.contents` (`name`, `description`, `content_type` per entry) and, outside `metadata`, `manifest`, `files`, `git_url` and `git_commit_sha`; it has no `docs_blob` member (checked on both servers). An item of `docs_blob.contents` is `{content_name, content_type, doc_strings, readme_file, readme_html}`; `doc_strings` is `{doc, return, examples, metadata}` in the form ansible-doc prints it, except that `doc.options` and `return` are lists of named objects (`name` plus the fields) with `suboptions` and `contains` nested the same way; `readme_*` are set for roles. Sizes of the `docs-blob/` answer on 2026-11-11: community.general 10.0.0 3,472,149 bytes (833 entries: 591 module, 77 module_utils, 42 doc_fragments, 34 lookup, 26 callback, 21 filter, 13 inventory, 10 become, 10 connection, 4 cache, 3 test, 2 action; 709 with `doc_strings`, a median entry 3.6 KB, the largest 59 KB), community.general 14.0.1 3.3 MB, fortinet.fortios 2.6.0 6.5 MB, amazon.aws 12.1.0 2.0 MB, cisco.ios 11.6.0 1.2 MB, ansible.netcommon 8.7.1 155 KB. The owner's `hans_fischer.common` 1.5.0: 4,122 bytes, 32 entries (8 module, 8 filter, 16 module_utils), **every `doc_strings` null**, `collection_readme.html` set, `documentation_files` empty | `curl` (GET, 2026-11-11); `galaxy_importer/schema.py` (`DocsBlob`, `DocsBlobContentItem`) and `loaders/doc_string.py` (`_transform_doc_strings`) of galaxy-importer, master | R-ANS-033 to R-ANS-036, Q-ANS-56 |
| The importer produces the document at import, not from the archive as such: it unpacks the collection into a collections tree and runs the program `ansible-doc --json` of its own environment once per plugin type (`become`, `cache`, `callback`, `cliconf`, `connection`, `filter`, `httpapi`, `inventory`, `lookup`, `shell`, `module`, `strategy`, `test`, `vars`); without that program it logs a warning and leaves `doc_strings` empty (the state of the owner's collection). A content item exists for every file of `plugins/<type>/`, for `module_utils` and `doc_fragments` too, which have no `doc_strings`. The README is `README.md`, the documentation files are the `.md` files directly in `docs/`, each at most 512 KiB, rendered by Python-Markdown (`extra`) and sanitized by nh3 against a small allowlist; **reStructuredText is not rendered** (`DOCFILE_EXTENSIONS = [".md"]`). A content name must match `^(?!.*__)[a-z_][0-9a-z_]*$`. A role has a `readme_html` from the `README.md` of the role | `galaxy_importer/loaders/doc_string.py`, `loaders/content.py`, `utils/markup.py`, `constants.py` of galaxy-importer, master | Q-ANS-57, Q-ANS-58, Q-ANS-64 |
| `ansible-doc` reads the `DOCUMENTATION`, `EXAMPLES` and `RETURN` strings from the source and imports no module, lookup, callback, inventory or filter plugin for it; it does import the file of a documentation fragment, whose code therefore runs (run on 2027-01-02 with ansible-core 2.21.6, each file writing a mark when imported). Fragments (`extends_documentation_fragment`) are merged by ansible-doc, from the same collection, from `ansible.builtin` and from other collections; how they merge was read in `add_fragments` and `merge_fragment` of `ansible/utils/plugin_docs.py` of ansible-core 2.15.8 on 2026-11-26 and run against a fixture (R-ANS-051) | reading the importer; ansible-core 2.15.8's `plugin_docs.py` | Q-ANS-58, Q-ANS-96, Q-ANS-9940 |
| Publishing is `POST <api root>v3/artifacts/collections/` with `multipart/form-data` of two parts, `sha256` (the hex digest of the archive) and `file`; the answer is JSON with `task` (resolved with `urljoin(api root, task)`); the client then polls that URL with GET, reading `state`, `finished_at`, `messages[].level/message` and, when `state` is `failed`, `error.code` and `error.description`; a 404 while polling is retried | `publish_collection`, `wait_import_task` in 2.21.6 | R-ANS-008, R-ANS-009 |
| The galaxy_ng documentation shows the part order `file`, then `sha256`; the client sends `sha256` first | the documentation page of the v3 API; `prepare_multipart` call in 2.21.6 | A publish handler accepts both orders (R-ANS-008) |
| The client sends a configured `token=` or `--token` as `Authorization: Token <token>` (class `GalaxyToken`), a configured `username` and `password` as Basic, and a `token` with `auth_url` as a Bearer token it obtains from that URL with a refresh-token grant; the download of the archive carries the same header with `unredirected_headers=['Authorization']`; a role archive is downloaded with `open_url` **without** that header, which falls back to `~/.netrc` (a preemptive Basic header for the host) | `token.py`, `cli/galaxy.py` lines 650 to 690, `_download_file`, `role.py` `fetch`, `urls.py` `_configure_auth` in 2.21.6 | R-ANS-006, R-ANS-015 |
| A token can come from the environment: the variable is `ANSIBLE_GALAXY_SERVER_<SERVER>_<KEY>` with the server name and key upper-cased (`ANSIBLE_GALAXY_SERVER_QUADER_TOKEN`); `ansible.cfg` itself has no variable expansion for the token | `load_galaxy_server_defs` in `config/manager.py` of 2.21.6 | The setup snippets (R-ANS-025) |
| `role install <owner>.<role>` requests `GET <api root>v1/roles/?owner__username=<owner>&name=<role>` (owner is everything before the last dot), then `v1/roles/<id>/versions/?page_size=50`, follows `next_link` relative to the host root, and downloads `download_url` of the chosen version; `RoleDistributionServer` takes the first server whose `available_versions` has `v1` | `lookup_role_by_name`, `fetch_role_related`, `role.py` in 2.21.6; the request log of 2.15.8 | R-ANS-014, R-ANS-020 |
| A chosen version without a `download_url` (none in the list, or `role install <o>.<n>,master`; an empty list chooses `github_branch`, else `master`) is downloaded from the entry's `source`, else from `https://github.com/<github_user>/<github_repo>/archive/<version>.tar.gz` of the role, else from the role's name as a URL, which fails: the install reports "was NOT installed successfully" | `GalaxyRole.install` and `fetch` in `role.py` of 2.15.8, 2.17, 2.20 and `devel` (read 2026-12-15), `execute_install` in `cli/galaxy.py` | R-ANS-020, Q-ANS-165 |
| On the public Galaxy a role's `download_url` is a GitHub archive (`https://github.com/<user>/<repo>/archive/<tag>.tar.gz`), not a file Galaxy stores; GitHub answers 302 to `codeload.github.com`; two fetches of one tag a few seconds apart had the same SHA-256 | `curl` on `/api/v1/roles/16/versions/` and on the archive | Roles carry no digest (R-ANS-014, H-840) |
| The signatures of a version are `signatures[]` of its document; the client verifies them locally against `--keyring` with `gpg` over the `MANIFEST.json` of the archive; without a keyring it skips verification | `collection/__init__.py` `verify_file_signatures`, `gpg.py` in 2.21.6 | R-ANS-013, Q-ANS-14 |
| The collection name grammar of the client is `[a-zA-Z0-9_]` for namespace and name; Quader's stricter rule is its own decision | `validate_collection_name` in 2.21.6 | Q-ANS-5 |
| Galaxy errors on v3 URLs are read as `errors[].detail`, `.title`, `.code`; on v1 URLs as `default` | `GalaxyError` in 2.21.6 | R-ANS-007 |
| OSV lists no Ansible ecosystem (the list of 2026-11-10 has Go, Maven, npm, NuGet, PyPI, … and no Ansible; `Ansible/all.zip` answers 404) | `curl` on `ecosystems.txt` | Q-ANS-15, H-841 |
| ansible-core 2.17.14 and 2.21.6 differ in `api.py` in the `v2` fallback, in how a retry error is read and in how `links.next` is joined (Q-ANS-15610); `token.py` and the role code are the same for the calls above | `diff` of the two wheels | The supported matrix (R-ANS-001) |

Not verified, and to be proven by the package that builds the mechanism:

- the import task document beyond what the client reads (galaxy_ng's own serializer was not read; the fields `id`, `state`,
  `created_at`, `started_at`, `finished_at`, `error`, `messages` come from the client and from the catalog);
- the Red Hat Automation Hub: its API root URL, whether a client's `url` for it answers `available_versions` directly, and the token
  exchange of an offline token (R-ANS-019, H-842); no Red Hat account was available;
- the grammar Galaxy applies to namespaces and names when publishing, and its maximum upload size;
- the size of a full mirror of the public Galaxy: 4,685 collections were listed on 2026-11-10 (`meta.count` of the collection index); the
  versions and bytes were not counted (H-846);
- the releases of ansible-core between 2.17.14 and 2.21.6 against Quader (H-864), `ansible-galaxy collection download` and `verify`, and
  `--ignore-certs`;
- whether the core accepts a package-less metadata document and a package name with a slash for the role documents (R-ANS-020).

</details>

## Requirements

### R-ANS-001 · The format `ansible`, its classes and the repository address
Priority: **P1** · Covers: PKG-ANSIBLE-001

Quader MUST offer the format `ansible` for all three repository classes of INV-5 ([Q-ANS-1](#q-ans-1--one-format-ansible-at-apiansible-on-the-page-formatsansiblemd-with-the-prefix-r-ans)).

Format registration (R-REPO-003):

| Fact | Value |
|---|---|
| ID, display name, layout | `ansible`, `Ansible Galaxy`, `ansible` |
| Classes | `local`, `remote`, `virtual` |
| Protocol base path | `/api/ansible/{project}/{key}/` |
| Upstream presets ([R-REPO-062](../repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format)) | Ansible Galaxy (`galaxy`, `https://galaxy.ansible.com/api/`, an API root, R-ANS-016, the default), with the extra hosts `github.com` and `codeload.github.com`, without credentials (role archives, R-ANS-020); probe path empty (the URL itself answers the discovery document) |
| Cache periods of a remote | metadata 600 s, not-found 300 s (the periods of the other formats for a mutable index) |
| Pattern subject | `name`: the collection `<ns>.<name>` |
| Package names | yes: the normalized `<ns>.<name>` (R-ANS-002); the documents of roles have a package name of their own (R-ANS-020) |
| Priority members, pin rules, namespace claims | yes (R-ANS-022); checksum files beside a file no |
| `packageOwnership` default of a local repository | `enforce` |
| Package document | `collections/<ns>/<name>/collection.json`: a remote answers the shadowing check by asking for it (R-REPO-048) |
| `ChecksumAlwaysVerified` | `true` (R-ANS-018: the archive digest is part of the protocol); the policies `ignore` and `pass-through` are refused with a 422 and the reason `not_for_kind` |
| `PassThrough` | `true` ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595): a collection's archive is answered from the remote engine's answer and never read back from the store, so a remote may pass it through; kit check 32 |
| Data port | `internal/formatdata/ansible` (R-ANS-011) |
| Settings | the member `ansible` of the repository document (R-ANS-019 for a remote of a hub); no setting for local and virtual repositories |
| Clients | `ansible-galaxy` of ansible-core 2.17 and later, of the Ansible community package 10 and later (the catalog's matrix); the e2e images pin ansible-core 2.17.14 and 2.21.6 (R-ANS-032) |

- A local repository hosts an organisation's own **collections**. A remote repository proxies collections of a Galaxy-compatible
  server, and roles of the public Galaxy by translation (R-ANS-020). A virtual repository merges local and remote members behind one
  server URL (R-ANS-022).
- **The federated form** of the catalog is not built; no federation exists, and no signing key is offered for the format (Q-ANS-14).
- Creating a repository needs the system administrator or a project administrator role (R-REPO-001); UI location: administration,
  repositories, create repository, class and format (UI-031).

**Address.** A client names the repository URL as its Galaxy server (`url=` in `ansible.cfg`, `-s`/`--server`); the repository URL
itself answers the discovery document (R-ANS-003). The stored items are readable by path at `/files/<project>/<repo>/` as for any
format (R-STOR, R-EP-014); `/files/` deploys nothing into the repository (R-STOR-007, [Q-ANS-34](#q-ans-34--a-collection-is-published-through-the-galaxy-route-only-a-raw-body-is-the-scripted-form)).

Acceptance criteria:

- `GET /api/v1/formats` lists `ansible` with the three classes and the settings schema of R-ANS-019.
- `ansible-galaxy collection install community.general -s https://quader.example.com/api/ansible/web/ansible/` resolves against a
  virtual repository with a local and a remote member.

### R-ANS-002 · Names, versions and canonical paths
Priority: **P1** · Covers: PKG-ANSIBLE-002, PKG-ANSIBLE-006

Collection identity ([Q-ANS-5](#q-ans-5--collection-names-are-lower-case-versions-are-semantic-versions-the-archive-has-one-canonical-path)):

- **Namespace and name**: each `[a-z0-9_]+`, 1 to 64 characters, not starting with `_`, and with at least one letter. `Names.Normalize`
  folds upper case to lower case for a *request* (a remote may serve what the client's own grammar `[a-zA-Z0-9_]` accepts) and
  refuses anything else. A name pattern is folded the same way, so `Acme.*` in a policy, a token scope, a claim, a pin or a
  repository's include and exclude patterns covers `acme.tools`
  ([Q-ANS-250](#q-ans-250--a-name-pattern-is-folded-as-the-name-it-is-compared-with)). The package name is `<ns>.<name>` (no dot occurs inside a part, so it parses back uniquely). A *publish* of a
  name with upper case, or a part that breaks the rule above, is refused 422 `invalid_name` (Galaxy's own rule was not verified; the
  rule is Quader's).
- **Version**: a semantic version 2.0.0 string (`1.2.3`, `1.0.0-rc.1`, `2.0.0+build.5`); `ansible-galaxy` requires it. Stored as
  written; precedence is by semver rules with build metadata ignored; two versions that differ only in build metadata are the same
  version for immutability (R-ANS-008). A version that is not semver is refused 422 `invalid_version`. The list order of a version
  list is precedence **descending** (newest first, as the public Galaxy lists).
- **Canonical paths** (the item paths, R-ARCH-005), all lower case:

| Path | What | Class |
|---|---|---|
| `collections/<ns>/<name>/<ns>-<name>-<version>.tar.gz` | the collection archive; media type `application/gzip` | local item; remote item (cached artifact) |
| `collections/<ns>/<name>/collection.json` | the collection document | remote (stored upstream document); local: computed, no item |
| `collections/<ns>/<name>/versions.json` | one page of the version list; the variant is `offset=<n>`, n a multiple of 100 | remote (stored); local: computed |
| `collections/<ns>/<name>/<version>.json` | the document of one version | remote (stored); local: computed |
| `api-root.json` | the upstream's discovery document | remote (stored, R-ANS-016) |
| `roles/…` | role documents and role archives of a remote (R-ANS-020) | remote only |

- `Classify` maps `….tar.gz` below `collections/` to an artifact of package `<ns>.<name>` and the version (the file name minus the
  prefix `<ns>-<name>-` and the suffix; a name or a version that does not parse is `PathOther`) and `….json` to metadata of the package.
  A client cannot write a computed path: an upload route that accepts a `.json` path is refused by the kit (R-ARCH-010).
- A version is decided as its collection, on the collection document's path; a path pattern below a collection's folder that is not
  its document (`collections/acme/tools/*.tar.gz`, `…/docs/**`) is refused at the save ([authorization.md](../authorization.md)
  Q-AUTHZ-255).
- **Why the path carries the namespace and name**: a flat file name `ns-name-1.0.0.tar.gz` (what the client downloads) would put every
  collection in one directory; the directory form keeps listings and path patterns per collection.

Acceptance criteria:

- `Normalize("Community.General")` is `community.general`; `Normalize("a.b.c")`, `Normalize("_a.b")` and `Normalize("1.2")` are refused.
- A publish of `Acme-Tools-1.0.0.tar.gz` whose manifest says `Acme.Tools` is refused 422 `invalid_name`; a manifest version `1.0` is
  refused 422 `invalid_version`.
- `Classify("collections/acme/tools/acme-tools-1.0.0-rc.1.tar.gz")` is package `acme.tools`, version `1.0.0-rc.1`.

### R-ANS-003 · The API root and the discovery document
Priority: **P1** · Covers: PKG-ANSIBLE-002

`GET <repo URL>` (and `<repo URL>` without the trailing slash, which the dispatcher routes the same, R-ARCH-005) answers the document
`ansible-galaxy` reads first ([Q-ANS-3](#q-ans-3--the-protocol-routes-are-below-the-repository-url-itself-the-root-answers-the-discovery-document)):

```json
{
  "available_versions": { "v3": "v3/", "v1": "v1/" },
  "current_version": "v3",
  "description": "Quader Ansible Galaxy API"
}
```

- `v1` is listed **only** by a remote and a virtual repository. A local repository lists `v3` alone, so that
  `ansible-galaxy role install` with `server_list = local, virtual` skips it and takes the first server that lists `v1`
  (`RoleDistributionServer`, verified); a role install against a local repository alone fails with the client's own message that the
  v1 API is not available, and the guide says why (R-ANS-014, R-ANS-025).
- The document needs `read` on the repository like every other route, so a repository whose artifacts are not `public` answers 401 here and
  the client reports the authentication failure at its first request, not a missing API. A caller whose grants name collections or roles
  alone reads a remote's and a virtual's too: it names no package, so such a caller's read is decided on the repository
  ([Q-ANS-168](#q-ans-168--a-caller-whose-grants-name-roles-or-collections-reads-a-remotes-api-root-role-lookup-and-role-search)).
- A client that falls back to `<repo URL>api/` (when the first request fails for another reason) meets 404 on that path; the fallback
  therefore does not hide a first-request failure.
- The paths are relative to the root and carry the trailing slash the client builds (`v3/collections/<ns>/<name>/`). A request
  without the trailing slash is served the same; the response never redirects (a redirect would drop the `Authorization` header of
  some clients).

Acceptance criteria:

- `curl -u x:$QUADER_TOKEN <repo URL>` returns the document; on a local repository without `v1`, on a remote with both.
- `ansible-galaxy collection install` against a private repository without a token fails with a 401 naming the server.

### R-ANS-004 · Collection documents, version lists and version documents
Priority: **P1** · Covers: PKG-ANSIBLE-002

Three read operations, relative to the repository URL, in every class (trailing slash optional); `limit` and `offset` behave as in
the public Galaxy:

| Operation | Path | Output |
|---|---|---|
| Get collection | `v3/collections/<ns>/<name>/` | `href`, `namespace`, `name`, `deprecated` (R-ANS-060), `versions_url`, `highest_version{href,version}`, `created_at`, `updated_at` |
| List collection versions | `v3/collections/<ns>/<name>/versions/?limit=&offset=` | `meta.count`, `links{first,previous,next,last}`, `data[]{version,href,created_at,updated_at,requires_ansible,marks}` newest first |
| Get collection version | `v3/collections/<ns>/<name>/versions/<version>/` | the version document below |

- **The version document** carries what the client reads (section "Client and library behaviour"): `version`, `href`, `created_at`,
  `updated_at`, `requires_ansible`, `marks: []`, `artifact{filename,sha256,size}`, `collection{id,name,href}`, `download_url`,
  `name`, `namespace{name}`, `signatures` and `metadata{authors,dependencies,description,documentation,homepage,issues,license,
  license_file,readme,repository,tags}`. Quader omits `metadata.contents` and the members `manifest`, `files`, `git_url` and `git_commit_sha`
  that the public Galaxy writes beside `metadata`: no client in the matrix reads them, and they make a document of the public Galaxy
  848 KB ([Q-ANS-10](#q-ans-10--the-version-document-leaves-out-the-plugin-listing)). The documentation of the version is a document of its own
  at `docs-blob/` below the version (R-ANS-035), not a member of this one.
  `collection.id` is a stable UUID derived from the repository and the name (the local class), or the upstream's (remote).
- **Addresses.** `download_url` and every `href` are absolute URLs on `<base>` (the response base URL of the endpoint, R-EP-003). The
  four `links` of a list are the same addresses without the origin, `/api/ansible/<projectKey>/<repoKey>/…` after the path `<base>` may
  have, as the public Galaxy writes them: the one form every ansible-core follows
  ([Q-ANS-15610](#q-ans-15610--a-page-link-names-no-origin)). All of them point to this repository's own routes, never to an upstream or a
  member, whatever the class. The next link of a list carries the same `limit` and the next `offset`; the last one has `next: null`.
- **Limits.** `limit` defaults to 100 and is clamped to 1..100; an `offset` beyond the count returns an empty `data`. A request for an
  unknown collection or version answers 404 in the Galaxy shape (R-ANS-007).
- **The archive's checks.** The version document answers what the download of its archive would answer: where the malware gate, the
  vulnerability block or the signature gate refuses the stored archive or holds it, the document answers that refusal or pending answer in
  the Galaxy shape, the text in `detail` ([signatures.md](../signatures.md) R-SIG-064,
  [Q-SIG-241](../signatures.md#q-sig-241--what-a-client-is-shown-where-it-prints-no-body-of-the-artifacts-refusal)). `ansible-galaxy` reads
  this document before the archive and prints its error's text, `(HTTP Code: 403, Message: <detail> Code: <code>)`, while of the archive's
  download it prints only `HTTP Error 403: Forbidden`. Every class asks it: the local repository of its stored archive, the remote of the
  archive its cache holds, the virtual repository of the archive its resolution would serve first from what its members store; an archive
  not stored yet is judged at its download alone.
- **Local class.** The documents are computed from the rows of R-ANS-011 on every request, with no rendition cache ([Q-ANS-35](#q-ans-35--a-document-is-computed-per-request-and-its-validator-is-a-digest-of-its-bytes));
  `created_at` is the publish time on the database clock and `updated_at` the newest version's; `deprecated` is true while the collection is deprecated (R-ANS-060).
- **Remote class** and **virtual class**: R-ANS-017 and R-ANS-022.
- `ETag`: a computed or rewritten document carries a weak `ETag`, a digest of its bytes (they hold the serving address and every row it
  shows), and answers `If-None-Match` with 304; the client ignores it, other tools do not (Q-ANS-35).

Acceptance criteria:

- After two publishes (`1.0.0`, `1.1.0`), the list is `1.1.0`, `1.0.0` with `meta.count` 2; `limit=1` returns one entry with a `next`
  link that, followed, returns the other with `next: null`.
- The version document's `download_url` starts with `<base>/api/ansible/web/ansible-local/v3/artifacts/collections/` whatever `Host`
  header the request carried (the base URL rule of R-EP-003).
- A collection document of a local collection has `highest_version.version` equal to the highest release by semver, not the newest by
  publish time; a pre-release only where the collection has no release: with `1.10.0` and `2.0.0-rc.1` published it is `1.10.0`
  ([Q-ANS-158](#q-ans-158--a-collections-highest_version-is-its-highest-release-a-pre-release-only-without-one)).

### R-ANS-005 · Collection download
Priority: **P1** · Covers: PKG-ANSIBLE-005

`GET v3/artifacts/collections/<ns>-<name>-<version>.tar.gz` serves the archive in every class (route kind `Download`, action `read`).

- The route reads the file name as `Classify` does (R-ANS-002); a name that does not parse is 404. The response carries the content
  headers of R-ARCH-007 (`ETag`, `Repr-Digest` with the SHA-256, `Accept-Ranges`, `Content-Disposition: attachment`), supports `Range`
  and `HEAD`, and never redirects.
- A **remote** repository serves a cached archive or fetches it by the rules of R-ANS-018; a **virtual** repository walks its members
  (R-ANS-022); a **local** repository serves the stored item.
- The archive's SHA-256 is the digest in the version document (`artifact.sha256`). The client compares it with what it received
  and fails with `Mismatch artifact hash with downloaded file` otherwise (verified in `_download_file`).
- The same bytes are readable at `/files/<project>/<repo>/collections/<ns>/<name>/<file>` (R-STOR, R-EP-014); both routes decide the
  same path with the same grants, and the serve check of R-ANS-029 applies to both.

Acceptance criteria:

- `ansible-galaxy collection install <ns>.<name>:<version>` from a local, a remote and a virtual repository installs an archive whose
  SHA-256 equals the published one.
- A request with `Range: bytes=0-99` returns 206 and the first 100 bytes.

### R-ANS-006 · Credentials as the clients send them
Priority: **P1** · Covers: PKG-ANSIBLE-012, PKG-ANSIBLE-013

Authentication is [identity-and-authentication.md](../identity-and-authentication.md) R-AUTH-001, R-AUTH-002, R-AUTH-033 and R-AUTH-037.
The Galaxy clients send a Quader token in these forms; the stage accepts all four on the routes of this format
([Q-ANS-4](#q-ans-4--the-authorization-scheme-token-is-accepted-on-the-routes-that-declare-it)):

| How the client is configured | What goes on the wire | What Quader does |
|---|---|---|
| `token=` in `ansible.cfg`, `ANSIBLE_GALAXY_SERVER_<NAME>_TOKEN`, `--token` | `Authorization: Token <token>` | The scheme `Token` is read as the token on a route whose declaration says so (`Route.AuthScheme`, ADR-693); the checks are those of `Bearer` (syntax, lookup, type, binding, scope), the method label is `galaxy_token` |
| `username=` and `password=` | `Authorization: Basic base64(user:password)` | The password is the token; the user name is ignored; needs `auth.basic` (R-AUTH-033) |
| `~/.netrc` (role archive download; also every API call that carries no header) | preemptive `Authorization: Basic` for the host | As Basic; one `machine` line serves every repository on the host |
| `auth_url` with `token=` | Bearer token obtained from `auth_url` by the client | Not a way to reach Quader (its tokens are not obtained from an SSO); a `Bearer <quader token>` from `curl` or another tool is accepted |

- **The scheme `Token` is accepted nowhere else.** On a route without the declaration the header is "not a Quader token" and rejected
  without a lookup, as today. The declaration is a field of the route (as `APIKey` is for NuGet), so the stage and the dispatcher agree
  by the dispatcher's own match; the session cookie is not accepted on these routes either when the header is present.
- A credential that is present and invalid is a rejection and never falls through to anonymous (R-AUTH-001). A 401 carries
  `WWW-Authenticate: Basic realm="quader"` (the path is below `/api/`), so a client that retries on a challenge sends Basic.
- Anonymous access follows the endpoint's rule (R-AUTH-037) and the repository's `public` artifacts level
  ([authorization.md](../authorization.md) R-AUTHZ-033); an
  anonymously readable repository serves every `GET` route without a token and needs a token for `POST v3/artifacts/collections/`.
- A token bound to another endpoint, of a type the endpoint does not accept, or scoped to a path or a package that the request is not
  in, is refused as for every format (R-EP-010, R-AUTHZ-005).
- **The token never appears in a URL or a setup snippet** (R-API-030): the snippets use the environment variable (R-ANS-025).

Acceptance criteria:

- `Authorization: Token $QUADER_TOKEN` on `GET <repo URL>v3/collections/…` returns 200; on `GET /api/npm/…` it returns 401.
- `ansible-galaxy collection publish` with `token=` in `ansible.cfg` succeeds against a repository with `deploy` for the token's
  principal; the audit event names that principal and `galaxy_token`.
- `ansible-galaxy role install` through a remote repository authenticated only by `~/.netrc` succeeds.

### R-ANS-007 · Permissions per operation and errors in the Galaxy shape
Priority: **P1** · Covers: PKG-ANSIBLE-002, PKG-ANSIBLE-003

Actions ([authorization.md](../authorization.md) R-AUTHZ-007 gains the Ansible table):

| Operation | Action | Also decided |
|---|---|---|
| Discovery, collection, version list, version, download, import task read | `read` | the package and the version path (R-AUTHZ-005); on a virtual repository the member reads (R-AUTHZ-009) |
| `POST v3/artifacts/collections/` | `deploy` | the package `<ns>.<name>` and the archive path (R-AUTHZ-005), ownership of the name (R-AUTHZ-018), the shadowing check of a first publish (R-REPO-048) |
| `PATCH v3/collections/<ns>/<name>/` (R-ANS-060) | `deploy` | the collection document's path and the ownership of the name, as R-API-085's deprecation |
| `GET v3/collections/<ns>/<name>/tasks/<id>/` (R-ANS-060) | `read` | the collection document's path, a local repository |
| Role lookup, role versions, role archive | `read` | the repository; the versions and the archive the role's package `role/<id>`; each role of a lookup as a search hit, by that package (R-ANS-020, Q-ANS-36) |
| Publish of the archive as a raw body (`curl --data-binary`) | `deploy` | as the publish |
| Removal of a version (management API and package screens) | `delete` | R-ANS-012 |

**Errors.** `WriteError` renders in the shape the client reads, chosen by the route (R-ARCH-023, [Q-ANS-29](#q-ans-29--the-galaxy-error-shape-renders-the-registry-code-without-its-prefix)):

- below `v3/` and at the root: `{"errors":[{"status":"404","code":"not_found","title":"Not found.","detail":"…"}]}` with
  `Content-Type: application/json`; `code` is Quader's registry code without the format's prefix (`ansible_version_exists` is `version_exists`), and the generic
  codes under the names a Galaxy uses (`not_authenticated`, `permission_denied`, `not_found`,
  `invalid_name`, `invalid_version`, `version_exists`, `version_tombstoned`, `sha256_mismatch`, `invalid_archive`,
  `payload_too_large`, `no_deploy_target`, `upstream_unavailable`); `detail` is a sentence a person can act on;
- below `v1/`: `{"default": "<sentence>"}` (the client reads `default`).

The client prints `detail` first, then `title` (verified in `GalaxyError`), so `detail` always carries the reason.

Status codes: 401 and 403 and 404 by R-AUTHZ-016; 405 with `Allow` for a wrong method (a publish to a remote repository, with the
reason in `detail`); 409 for `version_exists` and `version_tombstoned`; 413 for a body over the limit (`payload_too_large`); 507 `quota_exceeded` for a
publish to a repository or project at its storage quota, in the Galaxy error body with the sentence that names the limit
([storage.md](../storage.md) R-STOR-029; ansible-galaxy retries no `507` and prints it); 422 for
a name, a version or an archive the format refuses; **503** for an upstream failure of a remote (`upstream_unavailable` and the other
codes of an upstream, with the upstream's status in `detail` when it is safe to show). The 502 and 504 this page names elsewhere are the
kinds of those errors; a Galaxy route answers every one of them `503` with its code and detail, never `502` or `504`: ansible-galaxy
retries a `502` as it retries a `429`, into the empty entry of its own response cache (below), and a `504` answers the same so that one
status stands for every gateway failure (measured with 2.17.14 on 2026-11-26 in [bastion.md](../bastion.md) R-BAS-095's table: a `502` exit 250, a `503` exit 1 with the detail and
the code). A rate limit (the download limits of usage-and-limits.md, a Bastion's own limits)
answers **503** with its code (`rate_limited`, `download_limit_reached`, …), its detail and `Retry-After`, never 429: ansible-galaxy retries
a 429 of a document it caches and then reads the empty entry its first attempt left in its own response cache, which ends 2.17 with exit
250 and 2.21 with "Missing expected 'results' in ansible-galaxy cache"; a 503 it prints and exits 1 ([bastion.md](../bastion.md)
[Q-BAS-451](../bastion.md#q-bas-451--ansible-galaxy-answers-a-rate-limit-503-because-ansible-galaxy-does-not-survive-the-retry-of-a-429),
measured with 2.17.14 on 2026-11-26). The format declares the status as `catalog.Facts.Bastion.RateLimitedStatus`, so a Bastion's own
refusals answer the same; the Bastion's own `502 bad_gateway` and `504 gateway_timeout` answer `503` in the `galaxy` shape (R-BAS-095).

`Retry-After` on a Galaxy endpoint is at most 30 s (`maxRetryAfter` of [errors.go](../../../internal/formats/ansible/errors.go)), whatever
the wait is: the client counts a wait against its own timeout. The detail keeps the whole wait. The format declares the cap as
`catalog.Facts.Bastion.RetryAfterMax`, so a Bastion's own refusals on its paths tell the same ([bastion.md](../bastion.md) R-BAS-091).

Acceptance criteria:

- A publish with a token that has only `read` answers 403 with `errors[0].code` `permission_denied`, and `ansible-galaxy` prints that
  detail.
- `GET <repo URL>v3/collections/nope/nope/` answers 404 and the client's `collection install` reports that the collection was not found.

### R-ANS-008 · Publish a collection archive
Priority: **P1** · Covers: PKG-ANSIBLE-003, PKG-ANSIBLE-004

`POST v3/artifacts/collections/` with `multipart/form-data`, parts `file` (the archive) and `sha256` (the hex digest of the archive);
the same route takes the archive as the raw body of the request (any content type but `multipart/form-data`, the digest optionally in the
query parameter `sha256`) for a scripted publish with `curl --data-binary`, with every check below and the same task
([Q-ANS-34](#q-ans-34--a-collection-is-published-through-the-galaxy-route-only-a-raw-body-is-the-scripted-form)); `/files/` takes no upload.

1. **Framing.** The handler reads the parts in either order (the client sends `sha256` first, the documentation shows `file` first),
   streams the `file` part into the spool without buffering it (R-ARCH-014) and bounds the preamble as the NuGet push does. A missing
   part is 400 `invalid_request`, and so is a `sha256` (part or query parameter) that is not 64 hexadecimal digits, refused as soon as it
   is read and before the raw body is read, so no answer repeats a client's text. The part `sha256` is compared with the digest of the spooled bytes **before the archive is
   inspected**: a mismatch is 400 `sha256_mismatch` and nothing is stored. Without the part the upload is accepted (a plain `PUT`
   has none). ansible-core sends the `file` part base64-encoded with `Content-Transfer-Encoding: base64`, in lines of 76 characters
   ([Q-ANS-53](#q-ans-53--a-file-part-with-content-transfer-encoding-base64-is-decoded-while-it-is-spooled)), so the handler decodes such a part while it spools it; the digest, the size limits and the stored archive are those of the decoded
   bytes. A part without the header is the raw archive (curl, the documentation). The multipart body as a whole ends at twice
   `ansible.max_archive_bytes` and 1 MiB (413, before a byte for a longer declared length), `sha256` comes once (400), and the parts
   Quader does not know hold 1 MiB together (413) ([Q-ANS-251](#q-ans-251--the-multipart-body-of-a-publish-ends-at-twice-the-archive-limit-and-1-mib)).
2. **Inspection** (R-ANS-010) reads identity and metadata from the archive. An archive that cannot be a collection archive is
   recorded as a **failed import task** (R-ANS-009), not as an HTTP error, so that the client prints Galaxy's own failure text.
3. **Authorization** of the identity the archive declares (`deploy` on `<ns>.<name>` and the archive path), ownership of the name
   (`local.autoClaim`, R-REPO-023, R-AUTHZ-018) and the shadowing check of a first version (R-REPO-048) run after inspection and
   before the commit, with no transaction open; they are rechecked in the commit transaction under the package row's lock.
   Quader has no namespace object, which the public Galaxy requires before a publish: the first publisher of `<ns>.<name>` claims the
   name, and a claim with owners on a pattern such as `acme.*` reserves a namespace for them (R-AUTHZ-018 rule 1).
4. **Immutability** ([Q-ANS-9](#q-ans-9--a-published-version-is-immutable-a-deleted-one-leaves-a-tombstone)): the archive at the path of a version that exists is
   refused 409 `version_exists` unless the bytes are identical (same SHA-256), when the publish succeeds again with a task of its own that
   points to the same version (idempotent retry, R-ANS-009), changing nothing else. Two versions that differ only in build metadata are one
   number. A version whose number is tombstoned (R-ANS-012) is refused 409 `version_tombstoned`, before the stored version is looked at.
5. **Commit.** One transaction writes the blob, the item, the package and version rows, the `ansible_collection_versions` row, the
   import task row and the audit event `package.published` with the principal of the token (the transaction of R-ARCH-014). The
   response is `202` with `{"task": "<repo URL>v3/imports/collections/<task id>/"}`, the task being already `completed`.
6. **Where it goes.** A local repository takes it; a virtual repository forwards to its deploy target (R-ANS-024); a remote repository
   answers 405 `method_not_allowed` with a detail that says remotes are read-only. The screens' upload is this route, reached through the
   management API (R-ANS-061).

Limits: the archive size is bounded by the repository and the system upload limit (R-STOR-004) and by `ansible.max_archive_bytes`
(R-ANS-031); a larger body is 413 before it is read when the length is declared.

Acceptance criteria:

- `ansible-galaxy collection publish <file> -s <repo URL> --token=$QUADER_TOKEN` prints the import messages, ends successfully and
  `ansible-galaxy collection install` of the same version from the same server installs it.
- A second publish of the same file answers 202 and installs identical bytes; a publish of another archive with the same version
  answers 409 `version_exists` with `detail` naming the version.
- A publish whose `sha256` part is wrong answers 400 `sha256_mismatch` and `package_versions` has no row.
- `curl --data-binary @file.tar.gz '<repo URL>v3/artifacts/collections/' -H 'Content-Type: application/octet-stream'` stores the same
  version and answers the task; a PUT of the archive to `/files/…` is refused with 409 and stores nothing.

### R-ANS-009 · Import tasks
Priority: **P1** · Covers: PKG-ANSIBLE-003

`GET v3/imports/collections/<task id>/` answers the task of a publish ([Q-ANS-8](#q-ans-8--a-publish-is-processed-in-the-request-the-import-task-is-a-stored-record)). The publish is processed in the request, so a task is
**final when it is created**; the client's polling finds `finished_at` on its first poll and stops.

```json
{
  "id": "6f1c…",
  "state": "completed",
  "namespace": "acme", "name": "tools", "version": "1.0.0",
  "created_at": "…", "started_at": "…", "updated_at": "…", "finished_at": "…",
  "error": null,
  "messages": [{"level": "INFO", "message": "Collection acme.tools 1.0.0 stored (sha256 d3499c…)", "time": "…"}]
}
```

- `state` is `completed` or `failed`. A failed task has `error{code,description}` (the codes of R-ANS-007 plus `invalid_archive`
  with the reason of the inspection) and the messages of the checks that failed; the client prints them and exits non-zero.
- A task is created for every publish that got as far as inspection, including an idempotent retry (a new task pointing to the same
  version) and an archive that failed inspection (state `failed`, nothing stored). A publish refused before that (401, 403, 409,
  413, a wrong `sha256`) is an HTTP error and has no task.
- A task is readable with `read` on the repository whose URL the publish answered. Through a virtual repository the task is looked up in
  its deploy target at the time of the read, without asking for `read` on the target; a task whose target has changed since is 404
  (R-ANS-024). The id is a random UUID and only the publish answers it. A task shows the collection, the version, its state and the
  messages of the import; the management API's answer (R-ANS-061) also names the publisher by its principal ID to an internal caller; `createdBy` is `null` to any
  other ([Q-SIG-2252](../signatures.md#q-sig-2252--createdby-of-an-ansible-import-task-is-null-for-an-outside-caller)).
- The list of a repository's tasks (`GET …/ansible/imports`) needs `read` on it; a virtual repository lists its deployment target's tasks
  only to a caller who may also read the target, asked without an audit event, and an empty list to any other: the list names every
  upload of the target, failed ones and their uploaders included, which the random id keeps out of reach for the single task.
- Tasks are kept for `ansible.import_task_keep` (default 30 days) and then deleted by a periodic task; the version stays.
- `404` for an unknown id; the client retries a 404 while polling (verified), so an id lost to the retention ends in the client's
  timeout, which is the reason the retention is far longer than any client's wait.

Acceptance criteria:

- A publish of a file that is not a gzip tarball: `ansible-galaxy collection publish` prints `Galaxy import process failed:` with the
  description and exits 1; the repository holds no version; `GET` of the task shows `state: failed`.
- Reading the task of a publish through the virtual repository returns the same document with state `completed`.

### R-ANS-010 · Reading a collection archive
Priority: **P1** · Covers: PKG-ANSIBLE-006

`Inspect` reads the uploaded archive as untrusted content (R-ARCH-028) and decides identity and the stored metadata. The kit's helper
for gzip-compressed tar archives (`formattest.InspectTarGz`) is the crafted-input harness (R-ANS-031).

- **Structure.** A gzip-compressed tar with `MANIFEST.json` and `FILES.json` at its root (a leading `./` is accepted). Regular files,
  directories and symbolic links whose target stays inside the archive are admitted; any other entry (a hard link, a device) is refused,
  and so is a symbolic link whose target is absolute or, resolved against the link's own directory, leaves the archive, one whose
  resolution passes through another link, and an entry below a link, each with a sentence that names the entry (Q-ANS-91). A link is
  never followed: every read of the archive (`MANIFEST.json`, `FILES.json`, `meta/runtime.yml`, the README, the sources and files the
  documentation reads) reads regular entries only, and a path reached only through a link is absent. `FILES.json` lists a link as
  `ansible-galaxy collection build` writes it, a file with the digest of its target, and that digest is compared with the target's. A
  link counts against the entries' bound like any entry; the stored archive is served byte for byte. Names with `..`, an absolute name or a name
  that leaves the archive are refused; the number of entries, the total expanded size and the compression ratio of the archive are
  bounded by `untrusted.Limits` (R-ANS-031): one file may compress far better than the whole
  ([Q-ANS-176](#q-ans-176--the-compression-ratio-of-a-collection-or-role-archive-is-the-archives-not-a-members)). The archive is never extracted to disk. A second
  spelling of `MANIFEST.json`, `FILES.json` or `meta/runtime.yml` (`Manifest.json`) refuses it (Q-ARCH-1586), and so does an entry with two
  extension headers of a kind (Q-ARCH-1600).
- **The two documents are read by exact member names**, as `ansible-galaxy` reads them; a member used twice is refused (Q-ARCH-1587), and so
  is anything in `collection_info`, which the repository's own answers pass on, that two parsers read differently (Q-ARCH-1593).
- **`MANIFEST.json`** (at most 1 MiB): `collection_info{namespace,name,version,authors,readme,tags,description,license,license_file,
  dependencies,repository,documentation,homepage,issues}`, `file_manifest_file{name,ftype,chksum_type,chksum_sha256,format}` and
  `format`. The identity `<namespace>.<name>` and the version are validated by R-ANS-002 and **must equal** the file name of the
  upload (`<ns>-<name>-<version>.tar.gz`) when the upload names one: a mismatch is `invalid_archive`
  (`identity_mismatch`). `dependencies` is a map of `<ns>.<name>` to a version requirement string; a key that is not a valid
  collection name, or more than 256 entries, is refused. `file_manifest_file.chksum_sha256` must equal the SHA-256 of the `FILES.json`
  in the archive.
- **`FILES.json`** (at most 16 MiB): `files[]` entries with `name`, `ftype` (`file` or `dir`), `chksum_type` and `chksum_sha256`,
  and `format`. The SHA-256 of every `file` entry listed must equal the digest of the archive member of that name, and an archive
  member that FILES.json does not list (other than the two documents) is refused: the archive is internally consistent, so the
  client's `collection verify` has something to verify against.
- **`meta/runtime.yml`** (optional): its `requires_ansible` string becomes the version's `requires_ansible`, stored as text and not
  interpreted (at most 256 characters, no control character). The file is digested like every member and decoded into a node tree that is
  walked, never into Go values (Q-ANS-30). One that is larger than 1 MiB or holds more than 40,000 indicators of YAML or 20,000 nodes, has an
  anchor, an alias, a tag or a merge key, is not a mapping or whose `requires_ansible` is not a plain string leaves the field empty, with a
  warning in the task; it never refuses the archive ([Q-ANS-177](#q-ans-177--a-large-metaruntimeyml-never-refuses-an-archive)).
- **What is stored** in the version row (R-ANS-011): the manifest's `collection_info` without `readme` text beyond 64 KiB, the
  dependencies, `requires_ansible`, the SHA-256, size and file count. The package screens read the README (`readme` names its path)
  from the row `README.md` the generation stored (R-ANS-033); without a usable row (no generated rows, a README the generator did not
  take) they stream the archive up to that member, which a gzip stream needs (R-ANS-026, [H-853](#h-853--a-version-without-a-stored-readme-row-is-read-by-streaming-the-archive)). Both give the first
  64 KiB, an invalid character replaced.
- `Inspection.Package` is `<ns>.<name>`, `Inspection.Version` the version, `Properties` below the prefix `ansible.` (R-ANS-011).

Acceptance criteria:

- An archive with a symlink member whose target is absolute or leaves the archive, a hard link, a member `../x`, a `FILES.json` whose
  digest differs from `file_manifest_file`, or an unlisted member: publish ends in a failed task, each with its own message; the repository
  holds nothing.
- An archive with a second spelling of one of the three documents, and a `MANIFEST.json` or `FILES.json` with a member twice, are refused
  (`TestR_ANS_031_CraftedArchivesAreRefusedEachForItsReason`); a member `Name` beside `name` is not read
  (`TestR_ANS_010_TheDocumentsAreReadByExactNames`; both unit).
- An archive with a file that compresses by more than 100:1 beside ordinary content is accepted; one that compresses so as a whole,
  beyond 64 MiB, is refused, be it one large member or many small ones (`TestR_ANS_031_BoundsAreRefusedAsBounds`). A `meta/runtime.yml` past one of its bounds
  leaves the archive accepted, and its digest still counts (`TestR_ANS_010_ARuntimeFileNeverRefusesAnArchiveForItsSize`; both unit).
- An archive with a symbolic link beside its target, listed in `FILES.json` with the target's digest (as `ansible.posix` 2.2.2 holds ten),
  is accepted through a publish and through a remote, and its archive is served unchanged.
- An archive built by `ansible-galaxy collection build` of the ansible-core 2.17.14 and 2.21.6 images is accepted.
- The identity inside the archive and the file name differing (`acme-tools-1.0.0.tar.gz` holding `acme.other`) is a failed task.

### R-ANS-011 · Storage model of the local class
Priority: **P1** · Covers: PKG-ANSIBLE-006

The archives are items of the repository (R-STOR-003); the generic package and version rows (R-ARCH-009) carry `<ns>.<name>`, the
version and the publish time. The format's data port (`internal/formatdata/ansible`) owns four tables, created by migrations that are
named by purpose and numbered at build time ([Q-ANS-24](#q-ans-24--the-format-has-four-tables-and-a-configuration-section)):

```sql
-- the metadata of each stored version of a local repository
CREATE TABLE ansible_collection_versions (
  repo_id            bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name               text   NOT NULL,            -- <ns>.<name>
  version            text   NOT NULL,            -- as written
  sort_key           bytea  NOT NULL,            -- semver precedence, memcmp order (build metadata excluded)
  item_id            bigint NOT NULL REFERENCES items (id) ON DELETE CASCADE,
  sha256             bytea  NOT NULL,
  size               bigint NOT NULL,
  requires_ansible   text   NOT NULL DEFAULT '',
  dependencies       jsonb  NOT NULL DEFAULT '{}',
  collection_info    jsonb  NOT NULL,            -- trimmed (R-ANS-010)
  published_by       text   NOT NULL,            -- principal id
  published_at       timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (repo_id, name, version)
);
CREATE TABLE ansible_tombstones (               -- R-ANS-012
  repo_id bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name text NOT NULL, version text NOT NULL, sha256 bytea NOT NULL,
  deleted_at timestamptz NOT NULL DEFAULT now(), deleted_by text NOT NULL,
  PRIMARY KEY (repo_id, name, version)
);
CREATE TABLE ansible_import_tasks (             -- R-ANS-009
  id uuid PRIMARY KEY, repo_id bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name text NOT NULL, version text NOT NULL, state text NOT NULL CHECK (state IN ('completed','failed')),
  error_code text, error_description text, messages jsonb NOT NULL DEFAULT '[]',
  created_by text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE ansible_upstream_versions (        -- R-ANS-018, a remote's announced digests
  repo_id bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name text NOT NULL, version text NOT NULL,
  sha256 bytea NOT NULL, size bigint NOT NULL, requires_ansible text NOT NULL DEFAULT '',
  recorded_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (repo_id, name, version)
);
```

The first table holds local rows only (the digests a remote's version documents announce are the fourth table, so that a restore without
remote caches can drop it, R-BAK-008). Properties (`ansible.namespace`, `ansible.name`, `ansible.requires_ansible`,
`ansible.dependency_count`) are read-only and namespaced (FMT-008). `OnCommit` writes the row in the commit transaction and raises the
package's `rev_seq`; `OnItemsRemoved` deletes it and, for a removal that is a deletion by a person, writes the tombstone (R-ANS-012).
The columns above are the contract; the builder may add indexes and revision columns the export classes need (R-BAK-004).

### R-ANS-012 · Deleting versions, tombstones and recalculation
Priority: **P1** · Covers: PKG-ANSIBLE-006

- **Delete.** A version is removed through the management API and the package screens (R-STOR-018, `delete`), not through the Galaxy
  API (`ansible-galaxy` has no delete command; the galaxy_ng `DELETE` routes are not offered, Q-ANS-2). The removal takes the
  archive item (to the trash, R-STOR-022), the version row, and leaves a **tombstone** `(name, version, sha256)`.
- **A tombstoned version number cannot be published again** (409 `version_tombstoned`): clients and caches that saw the version must not
  meet other bytes under it ([Q-ANS-9](#q-ans-9--a-published-version-is-immutable-a-deleted-one-leaves-a-tombstone)). `DELETE …/ansible/tombstones/{name}/{version}` of the management API (action `manage`) clears one
  and writes an audit event; where an archive of the number is stored live, restored from the trash below the tombstone of a later
  deletion of other bytes, it queues the narrowed reindex, which lists it. Restoring the archive from the trash drops the tombstone of
  its bytes with the same event `ansible.tombstone.cleared`, journaled
  ([Q-ANS-172](#q-ans-172--the-archives-of-a-deletion-follow-the-platforms-journal-and-ansibles-events-mirror-the-numbers)), and queues `ansible-reindex` narrowed to what is missing (`{"missing": true}`), also when an administrator cleared the tombstone before; the job writes the version's
  row and documentation from the restored archive and reads no other
  ([Q-STOR-756](../storage.md#q-stor-756--a-restore-whose-rows-the-removal-deleted-queues-the-formats-reindex), [Q-ANS-159](#q-ans-159--a-restore-and-a-copy-queue-the-reindex-narrowed-to-what-is-missing)).
  Once the restore committed, its request writes them itself for its first versions, so the version is served when the restore answers
  ([Q-ANS-166](#q-ans-166--a-restore-and-a-copy-reindex-their-first-versions-in-the-request-after-the-commit)). Every other one
  (past four versions, past 32 MiB of archives together, or cut short by the budget of five seconds or a failure) is live and in no
  document until the queued reindex has run, five seconds later at the earliest and later behind a busy `index` queue. `OnItemsRestored` of
  [hooks.go](../../../internal/formats/ansible/hooks.go), unit `TestR_ANS_012_TheRestoreOfATrashedArchiveDropsItsTombstoneAndQueuesTheReindex`,
  integration `TestR_ANS_012_TheRestoreOfATrashedArchiveBringsItsVersionBack` (`ansiblelocal`, 1.3 to 2.4 s, two archives of a kilobyte)
  and `TestR_ANS_012_ARestoredVersionIsInTheDocumentsWhenTheRestoreAnswers` (`ansiblelocal`, 1.7 to 2.9 s, one archive of a kilobyte).
- **Recalculate** (the reindex of R-REPO-016): on a local repository `POST …/reindex` enqueues the job `ansible-reindex`, which reads
  every stored archive with ranged reads (the two documents only), rewrites the `ansible_collection_versions` rows from them, creates
  the rows of archives that have none (an import by copy, a restore), raises `rev_seq` of the packages it changed, checkpoints per
  package name and never changes stored bytes. A narrowed job of a restore or a copy that waits is upgraded to this whole one
  (Q-ANS-159). A remote or virtual repository answers `422 not_applicable` (R-REPO-016). The settings of a local one offer it to a holder
  of `manage` as **Rebuild all indexes** in the section **Indexes** ([api-and-ui.md](../api-and-ui.md) R-UI-291, Q-UI-2407).
- **Copy and move** ([storage.md](../storage.md) R-STOR-019, R-STOR-119). Built: `OnItemsCopied` of
  [copy.go](../../../internal/formats/ansible/copy.go). A version is its archive, at the same path in every class, so the platform's
  closure is the format's. The target stores it as its publish would, from the source's rows: the version row with `package.published`
  naming the source (`copiedFrom`), the posted signatures, a remote source's upstream signatures as posted ones
  ([Q-ANS-160](#q-ans-160--a-copy-from-a-remote-holds-its-upstreams-signatures-as-posted-ones)), and the documentation with the changelog when the source generated them; a
  remote's documentation, which its upstream wrote, is generated by the target from the archive instead, by the copy's request after the
  commit for its first versions and by the queued reindex for the rest
  ([Q-ANS-157](#q-ans-157--a-copy-takes-the-generated-documentation-along-and-the-target-generates-what-the-source-did-not), [Q-ANS-166](#q-ans-166--a-restore-and-a-copy-reindex-their-first-versions-in-the-request-after-the-commit)). Such a version past the request's
  bound is served and installs at once; its pages show no documentation until the reindex has run. No import
  task is recorded. A move removes the source's version as a deletion does, tombstone and journaled event included.

  | Target holds | Outcome |
  |---|---|
  | the version with the same archive | `unchanged` |
  | the version with other bytes | `ansible_version_exists`, also with `overwrite` |
  | a tombstone of the number, whatever its bytes | `ansible_version_tombstoned` ([Q-ANS-156](#q-ans-156--a-targets-tombstone-holds-against-a-copy-as-against-a-publish)) |
  | nothing of the name, or only copies of fetched versions | the first own version; auto-claimed for the caller; a version a remote fetched claims nothing (R-REPO-023) |

Acceptance criteria:

- After the deletion of `1.0.0` the version list no longer shows it, a publish of `1.0.0` is 409 `version_tombstoned`, and after the
  tombstone is cleared a publish of other bytes succeeds.
- After corrupting `requires_ansible` of a row in the database, a reindex restores it from the archive.

### R-ANS-013 · Digests and signatures
Priority: **P1** · Covers: PKG-ANSIBLE-005

([Q-ANS-14](#q-ans-14--signatures-pass-through-quader-signs-nothing-and-verifies-nothing) and [Q-ANS-13](#q-ans-13--the-announced-sha-256-is-always-verified-the-first-recorded-digest-stays).)

- **The digest of a collection is the SHA-256 of the archive.** A local repository computes it while spooling (R-STOR-002) and states
  it in `artifact.sha256` and `Repr-Digest`; a remote repository compares the digest its version document announces with the bytes it
  fetched (R-ANS-018) and serves the version document's value; the client compares again after the download. This is the only
  integrity path the protocol has, and the existing one (R-REPO-041, `ChecksumAlwaysVerified`).
- **Signatures.** The protocol carries them as `signatures[]` in the version document, each a detached OpenPGP signature of the
  archive's `MANIFEST.json`, verified by the client against its own keyring. A **local** version has `signatures: []`: Quader holds no
  signing key for the format. A **remote** version document is served with the upstream's `signatures` unchanged, so a client that
  sets `--keyring` verifies the upstream's signature itself against keys it trusts, and a client without a keyring skips the check,
  exactly as against the upstream ([H-839](#h-839--a-remotes-signatures-are-verified-and-shown-and-refuse-nothing)). A **virtual** version
  document carries the signatures of the member whose document it serves. **Superseded in part by [signatures.md](../signatures.md)
  R-SIG-031:** a local version takes detached signatures through the management API (`POST
  /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/collections/{collection}/versions/{version}/signatures`, built), served in
  `signatures[]` with the key's fingerprint; Quader's verification and display of a remote's signatures is stage 1's package 2. A
  repository's signature gate (stage 3, R-SIG-061 to R-SIG-068, built) serves a collection archive only on a publisher's
  signature an accepted anchor knows; an entry of a signing service is a registry's and does not pass alone, and a role archive, which
  carries no signature, is refused.
- **Vulnerabilities.** The vulnerability pipeline (vulnerability-scanning.md) matches stored versions to OSV advisories by ecosystem
  and name. OSV has no Ansible ecosystem (verified 2026-11-10), so the format has no `VulnerabilityAdapter` and no `ImageScanned`
  interface, the evaluation state of its repositories is `not_covered`, and no download is blocked by it
  ([Q-ANS-15](#q-ans-15--no-vulnerability-adapter-the-state-is-not_covered), [H-841](#h-841--collections-are-not-evaluated-for-vulnerabilities)). What the pipeline does say about a collection is only that it was not
  evaluated; it does not read the Python or system packages a collection's roles install, nor the collection's own plugin code.

Acceptance criteria:

- A remote version document's `signatures` equal the stub's bytes; a local one has an empty list.
- The package screen of a collection shows the evaluation state `not_covered` and the dashboard counts the repository as not covered.

### R-ANS-014 · What is served for roles, and what is not
Priority: **P1** · Covers: PKG-ANSIBLE-007

Roles are an older packaging than collections. A role is not an archive that Galaxy stores: the public Galaxy lists a role, its
versions (git tags) and for each a `download_url` that is a GitHub archive (verified). A role also has no manifest with a name,
version and digest that a registry could validate. Hence ([Q-ANS-6](#q-ans-6--roles-are-served-by-translation-from-a-remote-only-collections-are-the-stored-artifact)):

| Role source in a client | Through Quader |
|---|---|
| `ansible-galaxy role install <owner>.<role>` (Galaxy role) | **Served by a remote repository** of a Galaxy (and by a virtual repository over one), by translation of the role API and pull-through of the archive (R-ANS-020) |
| `requirements.yml` `roles:` entry with `name: <owner>.<role>` or `src: <owner>.<role>` | As above |
| `src: https://…/x.git` or `git+https://…` with or without `scm: git`; `src: <url>.tar.gz` | **Not served and not seen by Quader**: the client clones or downloads on its own; Quader has no Git format ([H-844](#h-844--git-and-url-roles-bypass-quader)) |
| `ansible-galaxy role search <words>` (`--tag`, `--platform`, `--author`) | **Served by a remote repository** of a Galaxy by passing the search through, and by a virtual repository through its first remote member that answers it (R-ANS-056) |
| `ansible-galaxy role info <owner>.<role>` | **Served** by the lookup of R-ANS-020, which names the role's description, repository and download count |
| Publish of a role (`ansible-galaxy role import`, `role init` plus upload) | **Not offered**: a local repository has no `v1` API and no role route; the guide, the manual and the page of a role tell the author to put the role into a collection (`roles/` directory of a collection), as Ansible itself recommends since 2.10 ([Q-ANS-110](#q-ans-110--roles-are-readable-through-a-remote-and-published-inside-a-collection)) |
| A role in the content of the existing Galaxy instance | **Not imported**: reported as `notKept` (R-ANS-027) |

- A **collection** that contains roles (`roles/` in the archive) installs as a collection; its roles are used by their collection name.
- A **role read through a remote** reads like a role on the screens: by its owner and name, with its description, tags, repository, the
  upstream's download count, its versions and its README (R-ANS-056).
- The local class answers `GET v1/…` with 404 in the `v1` shape and `{"default":"This repository does not serve roles; …"}`.

### R-ANS-015 · Credentials for role archives
Priority: **P1** · Covers: PKG-ANSIBLE-013

The client downloads a role archive without the token header and uses `~/.netrc` (verified, R-ANS-006). Therefore:

- The setup snippet for a repository that is not anonymously readable writes the `~/.netrc` line
  `machine <host> login <user> password <token>` with the key word `password` (the only secret key word netrc defines), where the
  token is the environment variable (R-ANS-025). The user name is any fixed word; Quader ignores it.
- The role archive route accepts Basic with a Quader token as the password (and `Token` and `Bearer`, as every route of the format),
  and answers 401 with `WWW-Authenticate: Basic realm="quader"` without a credential, so a client that waits for a challenge also
  works.
- An identity token as netrc password (TOK-005) is a Quader token like any other; no second kind exists.
- One `machine` line serves every repository on the host, which is exactly the scope of the token; a token scoped to one repository
  is not usable for a role in another, and that is the intended narrowing.
- **The line wins over the token.** ansible-core uses a `machine` line of the host for every request to it and sends Basic in place of its
  `Token`, so an old or wrong line makes every request a 401 although the token is right. Quader cannot see it, because the request arrives
  with the wrong credential; the guide says so.

Acceptance criteria:

- `ansible-galaxy role install` through a private remote repository with a `~/.netrc` line and no `token=` in `ansible.cfg` installs
  the role; without the netrc line the API calls succeed (they carry the token) and the archive download fails with the client's
  401 message.

### R-ANS-016 · Remote repository: upstream and discovery
Priority: **P1** · Covers: PKG-ANSIBLE-009

A remote repository proxies a Galaxy-compatible server (RMT-001, R-REPO-024 to R-REPO-029). `remote.url` is the **API root** of the
upstream: a URL that answers `GET` with `available_versions` ([Q-ANS-11](#q-ans-11--the-upstream-url-is-an-api-root-and-the-adapter-reads-it-as-a-discovery-document)); `https://galaxy.ansible.com/api/` is the default. The upstream test
(R-REPO-024) requests it, and the format reads the answer: a `2xx`, `400` or `404` without an API root (a JSON object with
`available_versions`) is reported with the hint `ansible_api_root_expected`, which names the address and says that the API root of a
Galaxy server usually ends in `/api/` ([ADR-329](../../decisions.md#adr-329--the-upstream-test-asks-the-format-what-the-probes-answer-says-of-the-address)); the hint fails the test's stage Format. The client's own fallback to `/api/` is not
repeated here, so a stored URL is exact.

- The adapter implements `Discoverer` (R-NUGET-014's seam): the discovery document is the stored metadata document `api-root.json`
  of the repository, revalidated like any other (600 s), parsed outside every transaction into the path prefixes of `v3` and `v1`.
  A prefix that is absolute, contains `..` or a scheme is refused (502 `upstream_unavailable`).
- Every upstream request is built from `remote.url` + the prefix + the Galaxy path (`collections/<ns>/<name>/versions/?limit=100&offset=<n>`).
  The upstream's redirects (the public Galaxy answers 302 to `/api/v3/plugin/ansible/content/published/…`, verified) are followed by
  the engine under its redirect rules (at most five hops, never from `https` to `http`, R-REPO-039); a redirect to another host needs
  that host in `remote.extraHosts` (R-REPO-043).
- Whether the upstream has `v1` decides whether the remote lists `v1` itself (R-ANS-003); a Galaxy-compatible hub without it serves
  collections only.
- **The cache periods** are the defaults of R-ANS-001; an archive is immutable and never expires (R-REPO-025).
- **Offline.** A remote that may not contact its upstream (R-REPO-030) serves the stored documents and archives and answers 404 or
  503 as the engine decides for the rest.

Acceptance criteria:

- The upstream test of `https://galaxy.ansible.com/` (no `/api/`, a page with `200`) fails its stage Format with the hint, and with
  `https://galaxy.ansible.com/api/` it passes (`TestR_ANS_016_TheUpstreamTestHintsAtTheAPIRoot`).
- With the counting stub (R-ANS-032) as upstream, `ansible-galaxy collection install` through the remote makes the stub count one
  request per document and one per archive, however many clients ask.

### R-ANS-017 · Remote repository: documents, paging and rewriting
Priority: **P1** · Covers: PKG-ANSIBLE-008, PKG-ANSIBLE-009

- **What is stored**: the upstream's documents as received, bounded (`MaxDocumentBytes` 16 MiB, R-ARCH-028: the largest version document
  seen is 0.85 MB): the collection document, the version-list pages and the version documents, each at its canonical path (R-ANS-002);
  `Rewrite` renders them for one response and the stored bytes never change (R-REPO-043).
- **Pages.** The upstream's list is stored in pages of 100 (`limit=100&offset=<n>`), one stored document per page with the variant
  `offset=<n>` ([Q-ANS-12](#q-ans-12--a-remote-stores-the-version-list-in-pages-of-100-and-cuts-the-clients-page-when-it-serves)). When a client asks `limit=L&offset=O` the handler reads the stored pages that cover the range (fetching
  the missing ones through the engine, one flight each), cuts the range, computes `meta.count` from the first page and renders the
  links at this repository's address. The default client request (`limit=100`) is one stored page per 100 versions; an upstream that answers fewer entries than it was asked for is
  read at its own page size ([Q-ANS-39](#q-ans-39--a-remote-reads-the-version-list-at-the-upstreams-page-size-starting-with-the-first-page)). Reading is
  bounded per request (512 pages, 51,200 versions); a longer list is 502 `upstream_unavailable` with that reason.
- **Rewriting.** In the served documents `download_url` is the repository's `v3/artifacts/collections/<file>`, every `href` and link
  the repository's address, `metadata.contents` and the members `manifest`, `files`, `git_url`, `git_commit_sha` are dropped (Q-ANS-10); the documentation is fetched
  separately (R-ANS-035); all
  other fields pass unchanged, `signatures` included. The URL a rewritten `download_url` maps back to is recorded as the URL
  map row of the archive path when the version document is parsed (R-REPO-043): the upstream's own `download_url`, on the upstream's
  origin or an `extraHosts` host by the rule the fetch applies ([Q-ANS-164](#q-ans-164--an-archive-address-is-checked-by-the-rule-the-fetch-applies)); any
  other address refuses the document whole (502). A version document of collection A cannot map the path of collection B.
- **Parse on fill.** `PrepareFill` validates a version document (the identity in the URL equals the document's `namespace.name`,
  `collection.name` and `version`, the `artifact.sha256` is 64 hex characters, `download_url` is an `https` or `http` URL) before
  anything is stored; a document that fails is 502 and keeps the previous entry. `OnFill` records `ansible_upstream_versions` (R-ANS-018).
- **Removal.** What the cache holds stays served when the upstream removes a version or the whole collection
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-029, Q-REPO-494): a cached archive stays downloadable by path, and the
  stored documents of a deleted collection are served as stored. A version whose archive the remote cached (the row its manifest wrote,
  Q-ANS-76) stays in the version list and counts for the collection's `highest_version` (the higher release wins, Q-ANS-158), also after the upstream dropped it: the list is
  the stored pages plus the held versions they lack, newest first, read with every request in one statement whose digest is part of the
  validator, and a virtual repository merges a remote member's part with them. `ansible-galaxy collection install` of an exact version
  keeps working.
- **No browsing of uncached content** (PKG-ANSIBLE-008). The artifact browser lists what the cache holds, never the upstream's
  catalogue; the Galaxy index (`v3/collections/` without a name) is not served by a remote, so a client cannot list the upstream
  through Quader. The mirror (R-ANS-021) and the upstream catalogue of the management API, which shows a person the upstream on the
  repository's tab **Upstream** (R-ANS-047, [remote-curation.md](../remote-curation.md) R-CUR-007), read the index; neither serves it to
  a client.
- **Errors.** An upstream 404 for a collection or version is a negative entry (300 s) and 404 to the client; an upstream 401 or 403 is
  `upstream_unavailable` with the status in `detail` (a hub credential problem, R-ANS-019); a 429 follows the engine's rules.

Acceptance criteria:

- A collection with 250 versions in the stub: `ansible-galaxy collection install ns.name` makes the stub serve three list pages once,
  the client sees all 250 versions through the `next` links, and a second install makes no stub request.
- The served version document has no `metadata.contents` and `download_url` on the remote's address; the stored one is byte-identical to
  the stub's.

**The mark of a version the Galaxy no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a stored page of a collection's version list that holds the whole list
names every version, so a held version it leaves out is marked and one it names again loses the mark; another page and a version's
document name only their own. The Galaxy's 404 or 410 for a collection's document marks every held version, for a version's document that
version. A role's version list names none: it names only the versions whose archives the host rule admits (R-ANS-020). A person's
screen of a collection renews its document (the deprecation, R-ANS-060), the first page of its version list and, on a version's screen,
that version's document, each stored past its period, in the background ([Q-REPO-627](../repositories-and-proxy.md#q-repo-627--every-remote-format-names-the-pages-its-screens-show-the-upstreams-state-from)); a role's screen renews nothing, since none of its
pages states a deprecation or names a version as offered.

### R-ANS-018 · Remote repository: collection archives, digests and immutability
Priority: **P1** · Covers: PKG-ANSIBLE-009

([Q-ANS-13](#q-ans-13--the-announced-sha-256-is-always-verified-the-first-recorded-digest-stays).)

- **Fetch.** A request for an archive path is mapped to the recorded upstream URL (R-ANS-017) and fetched through the engine: one
  flight across replicas (R-REPO-025), the withheld tail until the digest is verified (R-REPO-041), the item stored under the
  canonical path. A request for an archive whose version document is not stored first revalidates the version document through the
  engine (`BeforeArtifact` through `h.Remote()`, as npm's R-NPM-025), because the announced digest decides the artifact; a version the
  upstream does not have is 404.
- **Digest.** `BeforeArtifact` returns the SHA-256 of `ansible_upstream_versions` for the path (`FactsGate` reads it with the item
  lookup); the engine verifies the bytes against it whatever `integrity.checksumPolicy` says; the policies `ignore` and `pass-through`
  are refused when the repository is created or updated. A mismatch is 502 `upstream_integrity_mismatch`, nothing is stored, the
  security event of R-REPO-041 is written.
- **The first digest recorded for a version stays while its archive is cached.** If a refreshed version document announces a different
  SHA-256 for a version already recorded whose archive is cached, the recorded row and the cached archive are kept,
  `proxy.upstream_digest_changed` is written, and the served version document keeps announcing the recorded digest and size, so the client's own
  digest comparison passes; an operator resolves by deleting the cached item, after which the next fill records the digest the upstream announces
  now ([Q-ANS-38](#q-ans-38--the-first-digest-of-a-version-stays-only-while-its-archive-is-cached)).
- **Inspect on fill.** `FillInspector` reads the fetched archive's `MANIFEST.json` (R-ANS-010, bounded) and refuses an archive whose
  declared identity or version differs from the path (502 `upstream_unavailable`, `identity_mismatch`); nothing of it reaches a client
  before that, and nothing is stored. The `requires_ansible` of the manifest is not compared with the document's ([Q-ANS-37](#q-ans-37--a-fetched-archive-is-held-to-the-identity-of-its-path-requires_ansible-is-not-compared)).
- **Cache.** The archive is an item of the remote repository, counted in its usage; its commit writes the generic package rows and the row
  of its manifest ([Q-ANS-76](#q-ans-76--a-remote-repositorys-cache-is-listed-by-the-generic-rows-and-described-by-a-row-of-the-manifest-that-the-commit-of-a-fill-writes))
  and queues `ansible-remote-describe` of the collection (R-ANS-060).
- **What goes with the archive.** Whatever removes a cached archive (the cache cleanup, a mirror's retention, a person) removes, in its own
  transaction, the version from every list, and each row beside it that nothing stored stands for any more; the removal of a document does the
  same from its side, so whichever goes last takes the row ([Q-ANS-14850](#q-ans-14850--what-a-remote-keeps-beside-an-archive-goes-with-the-last-of-what-it-was-read-from)).

| What Quader keeps | Read from | Stays while the remote holds |
|---|---|---|
| The listed version of a collection or a role; a collection version's manifest, changelog, fragments and signatures; what a role's archive says of it | the archive | the archive |
| The documentation of a version | its `docs-blob/` document | that document or the archive |
| The announced digest and the documentation's fetch row | the version document | that document or the archive |
| The upstream's deprecation of a collection | the collection document | that document or an archive of the collection |
| The facts of a role | `roles/lookup.json`, `roles/<id>/role.json` | a lookup of its owner and name that lists it, its own document, or an archive of the role |
| The README of a role | `roles/<id>/content.json` | that document or an archive of the role |

- **An archive that comes back** has all of it again: what a document that is still stored says is read from that document, though no fill runs,
  and the rest is fetched.

Acceptance criteria:

- Archives removed after or before their documents leave no version in the list and no row the table does not name, and a second install
  brings every row back (`TestR_ANS_018_WhatARemoteKeepsOfAVersionGoesWithWhatItWasReadFrom`, integration `ansibleremote`).
- The stub serves an archive that differs from its document's `sha256`: `ansible-galaxy collection install` fails, no item exists,
  `quader_remote_integrity_failures_total` increments.
- The stub changes the `sha256` of a cached version: the cached archive keeps being served and a `proxy.upstream_digest_changed` event exists.

### R-ANS-019 · Remote repository: a hub behind single sign-on
Priority: **P1** · Covers: PKG-ANSIBLE-010

A remote repository can proxy the Red Hat Ansible Automation Hub, whose collections need a short-lived access token that the client
obtains from a single-sign-on realm with a long-lived **offline token** (a refresh token). The mechanism is specified here and built last
([Q-ANS-17](#q-ans-17--the-hub-token-exchange-is-a-separate-optional-interface-built-after-the-core-class), [H-842](#h-842--the-hub-token-exchange-is-specified-from-documentation-and-never-run-against-the-service)):

| Setting | Value for the Hub | Default |
|---|---|---|
| `remote.url` | `https://console.redhat.com/api/automation-hub/` (an API root, R-ANS-016; **not verified** that this answers `available_versions`: without a token it answers `401` "Missing Authentication", 2026-11-24) | none |
| `remote.auth` | the offline token as the stored secret of the repository's credential (R-REPO-033), mode `bearer` | none |
| `ansible.authUrl` | the token endpoint, `https://sso.redhat.com/auth/realms/redhat-external/protocol/openid-connect/token` (# example; it answers the grant, H-842) | none (empty: the credential is sent as it is) |
| `ansible.clientId` | the client identifier of the grant, `cloud-services` (# example; a client the realm knows, H-842) | `cloud-services` |

- With `ansible.authUrl` set, the adapter exchanges the stored credential at that URL with `grant_type=refresh_token`,
  `client_id=<clientId>` and `refresh_token=<offline token>` (form-encoded, `application/x-www-form-urlencoded`), reads `access_token` and
  `expires_in` from the JSON answer, keeps the access token in the replica's cache until 30 seconds before it expires, and sends
  `Authorization: Bearer <access token>` to the upstream; on a 401 of the upstream it exchanges once more and retries the request once.
  The token request goes only to the host of `authUrl` (egress rules, R-REPO-038, the host rule of R-REPO-033: the credential goes to
  the realm and the token to the upstream origin and nowhere else). It follows no redirect: a `307` or `308` would send the refresh token
  in the body again to the host it names, so a redirect is a failed exchange. Neither token is logged, audited or returned by any API.
- The existing contract hands an authenticating adapter the challenge, not the credential (`Authenticator.TokenRequest`), and the
  form needs the offline token in its body. This requirement therefore needs an **additive optional interface** of the remote adapter
  that receives the credential in effect for one exchange only: `formats.CredentialExchanger`, recorded in architecture.md R-ARCH-008 and
  in ADR-191 ([Q-ANS-51](#q-ans-51--the-hub-exchange-is-the-optional-interface-credentialexchanger-and-the-engine-sends-the-exchanged-token-and-never-the-credential)). The engine sends the realm request, caches the token and sends the upstream request with the token in place of the
  credential, so the offline token never goes to the upstream, and nothing is sent to the upstream when the exchange fails.
- A failed exchange (a 400 `invalid_grant` of the realm, a 401 `invalid_client` or a 403) is 502 `upstream_auth_failed`, the answer every
  credential the upstream refuses has (R-REPO-033), with a detail that names the realm, never an empty list; an unreachable realm is the engine's `upstream_unreachable`. The security event
  of the failed request names the realm's host and no token.
- `ansible.authUrl` must be an `https` URL (`http` only for a loopback address, the test stub's), without user information, query or fragment;
  the repository needs `remote.authMode: bearer` (the stored secret is the refresh token) and the endpoint's host is the upstream's or an
  `extraHosts` entry with `sendCredentials`, because the refresh token is in the body of the request, where the hop policy cannot withhold it.
  The service checks all four when the document is saved (`validate_ansible.go`) and the engine again at every exchange. An update
  that sets, changes or removes `ansible.authUrl` gives the stored token again, whoever writes
  ([Q-REPO-504](../repositories-and-proxy.md#q-repo-504--a-change-of-ansibleauthurl-is-a-change-of-where-the-credential-goes)).
- The `x-quader-classes` of both settings is `remote`.

Acceptance criteria (with the stub's realm; the service itself is not reachable from the tests):

- The stub's upstream accepts only `Bearer` access tokens its realm issued; a remote with a refresh token installs a collection, and
  after the stub expires the access token, the next request exchanges again and succeeds.
- A wrong refresh token: the install fails with the 502 `upstream_auth_failed` and the stub's upstream saw no request at all (nothing is
  sent without a token, and the credential is not sent in its place).
- A realm host that may not receive the credential: the request fails and the realm saw none.
- A realm that answers `307` to another host: the exchange fails and that host is asked nothing
  (`TestR_REPO_033_ARealmRequestWithTheCredentialInItsBodyFollowsNoRedirect`, unit).

### R-ANS-020 · Remote repository: roles by translation
Priority: **P1** · Covers: PKG-ANSIBLE-007

([Q-ANS-6](#q-ans-6--roles-are-served-by-translation-from-a-remote-only-collections-are-the-stored-artifact) and [Q-ANS-7](#q-ans-7--role-archives-are-pulled-from-the-hosts-of-the-roles-versions-and-cached-without-a-digest).) A remote whose upstream lists `v1`
serves the three role operations of the client, in the `v1` shape:

| Operation | Path | Stored as |
|---|---|---|
| Find a role | `v1/roles/?owner__username=<o>&name=<n>` | `roles/lookup.json`, variant `owner=<o>&name=<n>` (only these two parameters pass; others are dropped); not cached beyond the metadata period |
| Versions of a role | `v1/roles/<id>/versions/?page_size=50` and its `next_link` pages | `roles/<id>/versions.json`, variant `page=<n>` |
| Role archive | `v1/roles/archives/<id>/<ref>.tar.gz` | item `roles/<id>/<ref>.tar.gz` |

- A role's id is the upstream's number, or, where the upstream is another Quader's virtual repository, that repository's text, `<member tag>-<number>`
  ([Q-ANS-41580](#q-ans-41580--a-roles-id-is-the-upstreams-number-or-the-text-of-another-quaders-virtual-repository)): a number of at most 12 digits, the first not 0, after at most three tags of 16
  lower-case hex digits, so that a role has one name to the patterns and rules. It is served in the form it came. In mode `onlyAllowed` a role of another Quader is allowed by a pattern
  that covers every role (`role/*`); it serves no `v1/roles/<id>/` to read a name from. `<ref>` is the version name (`[A-Za-z0-9._+-]{1,128}`); the owner and role
  parameters follow the grammar `[A-Za-z0-9._-]{1,64}`; anything else is 400 in the `v1` shape.
- **Translation.** `download_url` of each served version entry is rewritten to the role archive route of this repository, and the links
  of a page to this repository's address: `next` and `previous` whole, `next_link` and `previous_link` without the origin, behind which
  `ansible-galaxy` puts them ([Q-ANS-15610](#q-ans-15610--a-page-link-names-no-origin)). A version entry whose `download_url` is not an `https` URL on the
  upstream's origin or on a host of `remote.extraHosts` (the defaults are the GitHub hosts) is **dropped from the served list** and counted in
  `quader_ansible_role_versions_dropped_total`. A served entry carries no `source`, and a role of a lookup no `github_user` or
  `github_repo`, the two addresses the client falls back to for a version the list lacks
  ([Q-ANS-165](#q-ans-165--a-role-answer-names-no-github-repository)): a client downloads a role from this repository or not at all. A role
  document's other fields pass unchanged (`github_branch`, `summary_fields`, …). Every document of the upstream above 500,000 JSON values
  (the documentation document: 2,000,000) is refused before it is built; Galaxy's largest page, 1,000 roles, holds 40,391 (R-ANS-031).
- **A protected name is not looked up** ([Q-ANS-1360](#q-ans-1360--a-role-lookup-of-a-protected-name-is-not-sent)). A lookup whose `<owner>.<name>` a rule blocks or a claim or a pin rule keeps from the remote is
  answered with no role and not sent; so is every lookup in mode `onlyAllowed` while no rule can allow a role. The name is read in lower
  case with `_` for `-`, as a rule or a claim could name it.
- **In mode `onlyAllowed` an allowed role is looked up, and no other** ([Q-ANS-30180](#q-ans-30180--a-remote-that-allows-roles-by-number-looks-up-those-roles-alone)). Where the rules allow roles by their ids (`role/16`), a lookup is
  sent only for the owner and name of one of them; any other is answered with no role and not sent. Quader reads the name by the id, from
  `v1/roles/<id>/`, and keeps it for the metadata period (`roles/<id>/role.json`, variant `doc`; no route serves it). A pattern that can match
  a role (`role/*`, `**`) allows any role, so the lookup is sent.
- **Archive.** The first request for a role archive path fetches the upstream URL that the versions document recorded for exactly that
  path (the URL map of R-REPO-043, same rule: the path is built from the document's own role id and version name, a document cannot
  map another role's path), through the engine, with the redirect from `github.com` to `codeload.github.com` followed under the host
  rule. The archive is stored under the path and served from it ever after; it is bounded by `ansible.role_archive_max_bytes` (default
  256 MiB). The upstream announces **no digest** for it, so nothing is verified except that it is a gzip-compressed tar archive within
  the limits of R-ANS-031, its compression ratio held as a collection's (Q-ANS-176), and that the identity of nothing is claimed ([H-840](#h-840--a-role-archive-has-no-announced-digest-and-the-source-is-not-byte-stable)); under `integrity.checksumPolicy: require` the archive is
  refused with 502 `upstream_digest_missing`, as the policy says. The PAX global header with the commit, with which GitHub's archives start,
  is passed over; any other is refused with 502 `upstream_failed` ([Q-ANS-179](#q-ans-179--a-role-archive-may-start-with-the-global-header-of-git-archive)).
  The same pass reads what the archive says of the role (R-ANS-056); a fact it cannot read refuses no archive.
- **Names** ([Q-ANS-36](#q-ans-36--a-role-is-a-package-of-the-cores-name-machinery-named-role-and-its-id)). A role document has no `<ns>.<name>` package. The version pages and the archives of a role are classified as
  metadata and artifacts of the package `role/<id>`, which no collection can have, and the format's name rule takes that name: the URL map of
  the archive, the include and exclude patterns of the repository, the delivery rules, the grants and the shadowing check treat a role
  like any package. The lookup document and a role search have no package; each role of their answer is kept only where the delivery rules
  and the caller's read of its package admit it, and the count names the roles kept; the content document of a role is metadata of its
  package. The API root, the lookup and the search are classified `NameFiltered`: a caller whose grants name roles or collections alone
  reads them, its read decided on the repository and their upstream documents fetched with the populate check anywhere, and its page
  counts only the roles it lists, with no link past it (Q-ANS-168). The screens show the package by its display name `<owner>.<name>` and say which name the rules see (R-ANS-056).
- **What a remote keeps of a role** (R-ANS-056). The fill of a lookup records the facts of its roles (owner, name, description, tags,
  repository, download count, commit), the fill of a role archive records the package `role/<id>` and the version, as a cached
  collection's are (Q-ANS-76), with the facts the archive itself names, and the README is the stored content document `roles/<id>/content.json` of `v1/roles/<id>/content/`,
  fetched by the job of R-ANS-042. None of it changes a document a client is served.
- **Not mirrored.** The mirror (R-ANS-021) never reads the role index.
- A remote whose upstream has no `v1` answers 404 in the `v1` shape for these routes.

Acceptance criteria:

- `ansible-galaxy role install geerlingguy.pip` through a remote with the stub as upstream installs the role from the archive the stub's
  GitHub stand-in serves, the stub counts one request per document and archive for any number of clients, and the stored archive is
  returned for a second install without an upstream request.
- A versions document with a `download_url` on an unlisted host: that version is not in the served list.
- Unit (milliseconds) and `ansibleremote` (under 1 s, an archive of a few hundred bytes): a role whose upstream id is `<member tag>-<number>`
  keeps it, its versions and archive are asked at the upstream under it, and a grant for `role/<number>` does not read it; `ansiblevirtual`
  (0.5 s): the same remote as a member.
- Unit (milliseconds, the recorded lookup of 1.6 KB) and `ansibleremote` (one assertion on the install case): a lookup names no
  `github_user` or `github_repo` and a version entry no `source`, while the role's page still links its GitHub repository.

### R-ANS-021 · Remote repository: mirror mode
Priority: **P1** · Covers: PKG-ANSIBLE-009

The owner required a full mirror for Docker and APT as an option; the same is offered here ([Q-ANS-16](#q-ans-16--a-mirror-of-the-collection-index-is-offered-it-keeps-what-the-patterns-select)). A remote in mode `mirror`
(R-REPO-050 to R-REPO-059) keeps the collections its scope (`remote.mirror.include`) and its delivery rules select
([remote-curation.md](../remote-curation.md) R-CUR-017), so that they stay installable without the upstream.

- **The adapter implements `MirrorLister`.** Methods: `listing` (what `auto` takes): the collection index of the upstream
  (`v3/collections/?limit=100&offset=<n>`, verified to list `namespace`, `name`, `versions_url`, `highest_version` and to page by
  `offset`; the public Galaxy offers no change feed and the filter `namespace`), a full pass every time, with the cursor
  `{"offset": n}`; `names`: the patterns of `remote.mirror.include` without a wildcard read as `<ns>.<name>`; `feed` is not offered. As for every method,
  the names the repository holds are added to a full pass.
- **A pattern is the unit of choice.** The patterns of `remote.mirror.include` select by `<ns>.<name>` (`community.*`, `acme.tools`); a mirror with no pattern
  that bounds a name set (R-REPO-051's bounding rule; a literal prefix) is refused as the engine refuses it for npm; `*` is therefore
  possible only by an operator's explicit choice of the unbounded form that the engine allows, and a full mirror of the public Galaxy
  is then a configuration, not a default ([H-846](#h-846--the-size-of-a-full-mirror-of-the-public-galaxy-is-not-measured)).
- **The plan of a name.** Per name: the stored version-list pages and version documents (through `discover.Upstream.Document`), then
  per version the archive with its announced size; `maxVersionsPerPackage` and `includePrereleases` apply (semver pre-release
  rule); each archive passes the digest check of R-ANS-018. Newest versions first.
- **Politeness.** The public Galaxy's rate limits were not probed; the engine's throttling and window halving on a 429 or a
  `Retry-After` (R-REPO-054) apply, and the default concurrency of the mirror is the engine's.
- **Roles and the hub's index** are not read.
- **Documentation.** With `ansible.fetchDocumentation` on, the pass also queues the documentation fetch (R-ANS-040, R-ANS-042) for each version it keeps, after the archive; the
  fetch is the job's, with the engine's throttling. Its size is not measured ([H-890](#h-890--the-size-of-the-documentation-of-a-full-mirror-and-of-many-local-versions-is-not-measured)).

Acceptance criteria:

- A mirror of the stub with the pattern `acme.*` stores every version of every `acme` collection, none of `other`, after one pass; the
  install through the remote then makes no stub request.
- The stub rate-limits the index: the pass slows and completes (the engine's behaviour, shown for this adapter).

### R-ANS-022 · Virtual repository: members and merging
Priority: **P1** · Covers: PKG-ANSIBLE-011

A virtual repository serves local and remote Ansible repositories behind one server URL; it is the recommended client target
([Q-ANS-18](#q-ans-18--the-virtual-merge-unions-the-versions-and-lets-the-first-tier-win-per-version)). Members, resolution order, patterns, pin rules and namespace claims are the core's (R-REPO-018 to R-REPO-023).

- **Strategies.** Collection documents and version lists are **merged**; version documents and archives use the **first match** of the
  tiers (local, cached remote, remote). An artifact is served from the member that the version document came from, because both
  walk the same plan.
- **Version list.** The union of the members' versions; for a version in several members the entry of the lowest (tier, position)
  wins, and a local member's version never loses to a remote's. If the SHA-256 of the same version differs between members, the
  entry stays the winner's and a metric `quader_ansible_virtual_digest_conflicts_total` counts it once per merge that is built
  (the client reads the winner's document and archive, so it is consistent). The digest of a remote version is the one its version
  document announces, so the merge reads the document of every version that a local and a remote member both hold, and of no other
  ([Q-ANS-45](#q-ans-45--the-digest-conflict-is-looked-for-in-the-versions-a-local-and-a-remote-member-share)). The number says that a
  conflict exists, not how often it is met: a merge served from the merged-metadata cache is not counted again, each replica counts the
  merges it builds, and a remote member the caller may not fill counts with its cached versions alone. Order: semver descending; `meta.count` is the
  merged count; pagination is cut after the merge, so a client's `limit` and `offset` are consistent across members.
- **Collection document.** `highest_version` is the highest release of the merged list, a pre-release only where the list holds no release
  ([Q-ANS-158](#q-ans-158--a-collections-highest_version-is-its-highest-release-a-pre-release-only-without-one)); `created_at` is the earliest, `updated_at` the latest of
  the members'.
- **Version document.** The first member that holds the version; the document is rendered neutrally (R-ANS-004: absolute addresses
  of the virtual repository, `signatures` of the serving member). A remote member's cached versions are listed first for a caller who
  may not fill its cache (R-AUTHZ-008).
- **Dependency confusion.** Claims and pin rules (R-REPO-023) keep a name away from the members that must not serve it, before any
  merge; the shadowing check of a first publish (R-REPO-048) asks the remote members for `collections/<ns>/<name>/collection.json`
  (`PackageDocumentPath`). The dependencies of a collection (`metadata.dependencies`) are resolved by the client through the same server,
  so each dependency passes the same rules.
- **Fan-out cost.** A merged document is built through the core's merged-metadata cache (R-REPO-020), keyed by the members' revisions;
  a remote member's pages are read through the member (`Request.Member`), as NuGet does (Q-NUGET-82), and one budget bounds the reading
  of a merge.
- **Roles.** `v1/roles/` lookups and `v1/roles/<id>/versions/` are answered by the first remote member whose answer is not empty
  ([Q-ANS-19](#q-ans-19--role-ids-in-a-virtual-repository-name-their-member)); the role `id` of the served document is rewritten to `<member tag>-<upstream id>`, the member's tag (`formats.MemberTag`, 16 hex
  digits), so the id names no member key and survives a rename (the first tag is the member's, whatever the upstream's id is), and the versions and archive routes decode it to the member and its id; an id that names a member not in the
  repository, or a member without `v1`, is 404. Local members take no part. A member that a claim or a pin rule keeps the name from is not
  asked for it, by a lookup or by a search (Q-ANS-1360). The include and exclude patterns, claims and pin rules in effect read a role by its
  package `role/<id>` too (Q-ANS-36): one they keep from the member is in no lookup and no search, and its versions and archive are 404.
  Different roles that two members hold under one owner and name are not merged: the first answers, the second is never offered. The ids of
  the versions inside a role document (`summary_fields.versions[].id`) stay the upstream's; the client uses none of them as a route.
- A virtual repository lists `v1` in its discovery document when any remote member's upstream has it.

Acceptance criteria:

- A virtual repository over `ansible-local` (acme.tools 1.0.0) and a remote (acme.tools 0.9.0, other.pkg 2.0.0) lists acme.tools
  `1.0.0`, `0.9.0`; `ansible-galaxy collection install other.pkg` installs from the remote; the local `acme.tools:1.0.0` archive is the
  local one.
- Both members hold `acme.tools 1.0.0` with different bytes: the client installs the local ones and the conflict counter is 1.
- With a claim of `acme.*` for the local member, the remote's `acme.other` is not offered.

### R-ANS-023 · Virtual repository: reads, the gate and member paths
Priority: **P1** · Covers: PKG-ANSIBLE-011

- A caller needs `read` on the virtual repository and, per member, on the member (R-AUTHZ-009): a member the caller may not read is
  skipped, not an error; a version list never reveals which member a version came from, and no document names a member.
- The **member paths** (`/api/ansible/<project>/<member>/…`) of the members stay reachable by their own grants; a cached-view request
  (a read that may not fill, R-AUTHZ-008) is served from stored documents and items only.
- A remote member that cannot be asked (offline, circuit open) leaves the merge **partial**: the versions of the members that answered
  are served, never cached, with `Cache-Status: quader; detail=partial` (R-REPO-020, [Q-ANS-44](#q-ans-44--a-merge-that-could-not-ask-a-member-serves-the-partial-list));
  a member whose list, a page of it or whose collection document cannot be read is such a member, and the merge keeps listing the
  versions it holds ([Q-REPO-500](../repositories-and-proxy.md#q-repo-500--a-remote-member-a-merge-cannot-read-is-left-out-not-the-whole-merge)).
- The archive route walks the plan of R-REPO-019 step 6 and serves the first hit with the headers of R-ANS-005.
- **Every version of a readable collection.** No grant hides a version of a collection the caller may read
  ([authorization.md](../authorization.md) Q-AUTHZ-255), so the merged documents are the same for every caller and ask no per-version
  question.

Acceptance criteria:

- A caller who can read only the local member sees the local versions through the virtual repository and no error for the remote one.
- With the stub down and the remote's version list not cached, the merged list of a collection the local member holds too is 200 with the
  local versions and `Cache-Status: quader; detail=partial` (a collection only the remote could hold is the engine's 503
  `upstream_unavailable`), and after the stub is back it is complete.

### R-ANS-024 · Publishing through a virtual repository
Priority: **P1** · Covers: PKG-ANSIBLE-003

`POST v3/artifacts/collections/` to a virtual repository forwards to its **deploy target** (R-REPO-021): the target must be a local
repository of the format, else 405 `no_deploy_target` in the Galaxy shape (a target that is not a local repository of the format). The target's checks (R-ANS-008) apply to the caller's
principal, with the virtual repository's patterns and claims in front of the shadowing check (R-REPO-048: a first publish of a name
that a remote member of the virtual repository serves is refused 403 `shadows_remote_package` unless the caller holds `manage`).

- The answer's `task` is the address of `v3/imports/collections/<id>/` **on the virtual repository** (the address the client was given),
  which looks the task up in the deploy target (R-ANS-009).
- The handler of the virtual class resolves the target, makes a request for it and runs the handler of the local class on that
  request; the 202 answer's task address is then rewritten to the virtual repository
  ([Q-ANS-46](#q-ans-46--a-publish-through-a-virtual-repository-runs-the-local-handler-on-the-target-and-rewrites-the-task-address)).
- The upload through `/files/` of a virtual repository is routed to the deploy target the same way (an upload needs no code of the format,
  as in R-DEB-028).

Acceptance criteria:

- `ansible-galaxy collection publish -s <virtual URL>` stores the version in the local target, the command's polling succeeds through
  the virtual address, and a subsequent `collection install` through the virtual repository installs it.
- A virtual repository without a deploy target answers 405 `no_deploy_target` in the Galaxy shape to a caller with `read` on it, as every
  format does ([Q-REPO-549](../repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)).

### R-ANS-025 · Client setup instructions and the guide
Priority: **P1** · Covers: PKG-ANSIBLE-012

The setup templates (R-API-030) and the guide (R-UI-049) of the format ([Q-ANS-22](#q-ans-22--the-setup-writes-the-token-as-an-environment-variable-not-into-ansiblecfg)). The format declares one client, `ansible-galaxy`
(`Descriptor.Clients`, versions `2.17` and `2.21`), listed in the UI's table of clients per format (`FORMAT_CLIENTS`, `web/src/app/features/setup/clients.ts`).

| Template id ([Q-ANS-48](#q-ans-48--the-setup-snippets-ids-by-the-cores-convention-a-hostname-template-function-and-powershell-and-cmd-forms-of-the-token-variable)) | Section | File or language | Content |
|---|---|---|---|
| `ansible-galaxy.ansible-cfg.configure` | configure | `ansible.cfg`, ini | `[galaxy]` `server_list = quader` and `[galaxy_server.quader]` `url=<repo URL>`; the token line is **not** written (below) |
| `ansible-galaxy.token-env.configure`, `ansible-galaxy.token-env-powershell.configure`, `ansible-galaxy.token-env-cmd.configure` | configure | shell, PowerShell, cmd | `export ANSIBLE_GALAXY_SERVER_QUADER_TOKEN="${QUADER_TOKEN}"` and the forms of the other two shells; for a repository that is not anonymously readable, else a comment that none is needed |
| `ansible-galaxy.netrc.configure` | configure | shell | `touch ~/.netrc && chmod 600 ~/.netrc` and a `printf` that appends `machine <host name> login quader password ${QUADER_TOKEN}` (the host name alone, by the template function `hostname`); a command and not a file, because netrc expands no variable (needed for roles, R-ANS-015; Q-ANS-54); for a repository that is not anonymously readable |
| `ansible-galaxy.collection.install` | install | shell | `ansible-galaxy collection install <package>` with the version spec `:<version>`; the package placeholder is the collection |
| `ansible-galaxy.requirements.install` | install | yaml, `requirements.yml` | `collections:` with the package, `source: quader` naming the server and the version as a key of the entry; the `roles:` example is a comment (remote and virtual repositories only) |
| `ansible-galaxy.role.install` | install, for a role's package `role/<id>` (`Packages: "role/"`) | shell | `ansible-galaxy role install <owner>.<name>` with the version spec `,<version>`: the package written by its display name (R-ANS-056, Q-ANS-114) |
| `ansible-galaxy.role-requirements.install` | install, for a role's package | yaml, `requirements.yml` | `roles:` with the role by its display name and the version as a key of the entry |
| `ansible-galaxy.collection.publish` | publish | shell | `ANSIBLE_GALAXY_SERVER_QUADER_TOKEN="${QUADER_TOKEN}" ansible-galaxy collection publish <archive> --server quader`: the server of the `ansible.cfg` snippet, the token in its variable and never in `--token`, which the process list shows ([api-and-ui.md](../api-and-ui.md#q-ui-1336--a-command-keeps-its-credential-off-the-command-line-where-the-client-can-and-says-so-where-it-cannot)), shown only to a caller who holds `deploy` on the publish target |

- **Why the token is an environment variable, not a line in `ansible.cfg`.** The setup never receives a credential (R-API-030) and
  `ansible.cfg` has no variable expansion for `token` (verified), so a literal reference there would be sent as the token. The client
  reads `ANSIBLE_GALAXY_SERVER_<NAME>_TOKEN`; the server name in the template is `quader`, so the variable name is fixed. A user who
  prefers the file writes `token=` themselves; the guide says that and warns it ends up on disk.
- A snippet for a **virtual** repository with a deploy target names the virtual repository in `url` and in the publish command.
- A snippet for a **local** repository adds the note that roles are not served (R-ANS-003) and a `server_list` with the virtual repository
  first when both exist.
- The guide covers every class and client with the required topics (kit check 8): what a local, a remote and a virtual repository is;
  configure; authenticate (token, netrc); install; `requirements.yml` for collections and roles, with the Git and URL role limits
  (R-ANS-014); publish; maintain (tombstones, import tasks); troubleshooting (401 at the first request, `Mismatch artifact hash`, a
  role that is not found on a local server, `v1` not available).

Acceptance criteria:

- The kit's setup check renders every template for a local, a remote and a virtual repository, with `RequiresAuth` true and false,
  and none contains a token.
- Executing the configure snippets in the e2e client image and then `ansible-galaxy collection install` succeeds.

### R-ANS-026 · Package screens and the deploy dialog
Priority: **P1** · Covers: PKG-ANSIBLE-004

- A `ViewAdapter` gives the package screens (R-API-029): the versions of a collection ordered by semver, a version with a pre-release
  part marked a pre-release and the latest version the highest one without while one is visible
  ([Q-ANS-92](#q-ans-92--a-collection-version-with-a-pre-release-part-is-a-pre-release-on-the-screens)), the metadata block
  (`requires_ansible`, dependencies, authors, license, tags, repository and issue links), the README of a version read from the archive
  by streaming up to it (the entry named by `collection_info.readme`, text limit 64 KiB, never executed or rendered as HTML by Quader), the
  size of a version, and (local) the publisher and time. The metadata members `describe` (`view.go`) emits are `sha256`, `requiresAnsible`
  (string), `dependencies` (object, collection to version range), `authors` (list) and the links `homepage`, `repositoryUrl`,
  `documentationUrl` and `bugsUrl` (the names the other formats use); the licenses and the tags travel in the generic `licenses` and
  `keywords` fields of the version. A member that is empty is left out and not shown.
- The **Documentation and Contents tabs** of the package page, the operations behind them and the setting `ansible.fetchDocumentation` (remote only, in the
  format's settings schema) are R-ANS-033 to R-ANS-037 and R-ANS-039 to R-ANS-043, and [Q-UI-240](../api-and-ui.md#q-ui-240--an-ansible-package-has-a-documentation-tab-and-a-contents-tab-the-readme-tab-is-its-first-page) to Q-UI-244; for the format the README tab is replaced by the Documentation tab.
- **A collection leads with its documentation** (the owner, 2026-11-25: "Wenn man auf eine Collection klickt, sollte man meiner
  Meinung nach direkt in der Doku der neusten Version landen. Das wäre das normale Verhalten in Ansible Galaxy";
  [R-UI-218](../api-and-ui.md#r-ui-218--a-package-leads-with-the-documentation-its-format-carries)): a collection's name, wherever it is
  a link, opens the page of its newest version (the highest that is no pre-release) on the tab **Documentation**; the head switches
  between its versions and the table of every version is `…/<namespace>.<name>/-/versions`. A version without documentation (a role
  archive, a collection whose archive carries none) opens on the tab it has. The install command is behind the head's **Install**
  (one client, `ansible-galaxy`, its name the panel's label, [Q-UI-1241](../api-and-ui.md#q-ui-1241--a-versions-page-has-its-command-behind-the-verbs-button-in-its-head-the-box-is-gone)).
  A collection is not checked for vulnerabilities, and the screens say why (Q-ANS-15,
  [Q-UI-1244](../api-and-ui.md#q-ui-1244--not-checked-for-vulnerabilities-says-the-reason-of-the-format)).
- The **deploy dialog** of the raw files (R-UI-012) is not offered for the format: `/files/` deploys nothing into a repository with a protocol of
  its own (R-STOR-007). A collection is published on the screen with the format's own dialog **Upload collection**, which runs the client's
  publish (R-ANS-061), beside `ansible-galaxy collection publish` and the raw-body publish of R-ANS-008 (Q-ANS-34).
- The UI shows the import tasks of a local repository on its edit form (a lazy tab, newest first, state and messages) through the
  management operation `listAnsibleImportTasks` (a virtual repository shows the tasks of its deploy target); and, on a local repository,
  a second lazy tab with the tombstones and the action to clear one (`manage`, after a confirmation). A remote repository has neither
  tab. The settings of the format (`authUrl`, `clientId`, remote only) come from the format's settings schema, like every format's.

### R-ANS-027 · Import of the content of an existing Galaxy
Priority: **P1** · Covers: quader-only

The copy of an existing Galaxy's collections into a local repository is one more `Format` of the importer ([import.md](../import.md)
R-IMP-009; the [`Format` interface](../../../internal/importer/types.go): `ID`, `ValidName`, `Preflight`, `Search`, `Plan`, `Held`, `Publish`, `Finish`)
([Q-ANS-21](#q-ans-21--the-galaxy-import-is-one-more-format-of-the-importer-collections-only)). `quader admin import ansible --from <source API root> --to <repo URL> [flags]`; the flags, the state file, the report and the exit
codes are those of R-IMP-001 to R-IMP-008, and nothing in the runner, the report or the state file changes.

| Seam | For Ansible |
|---|---|
| `ID` | `ansible` |
| `ValidName` | `<ns>.<name>` by R-ANS-002 (the source's names are folded to lower case; a name the target refuses is `invalid_name`) |
| `Preflight` | `GET <to>`: the discovery document is a Quader one (`description` starts with `quader`) and `v3` is listed; a `GET v3/collections/` of the target is not needed |
| `Search` | the index of the source: `GET v3/collections/?limit=100&offset=…` (or the source's own listing, below), all pages, filtered by the text on `<ns>.<name>`; without `--search` and `--package` the command is refused as R-IMP-003 says, with the hint that `--search ''` lists everything |
| `Plan` | the version list of the source (`v3/collections/<ns>/<name>/versions/` pages) and, per version, the version document: `download_url` (host-checked against `--from` and `--source-extra-host`, R-IMP-002), `artifact.sha256`, `created_at`; the versions in the order of the source's publication times, semver where times tie |
| `Held` | the target's version list (`v3/collections/<ns>/<name>/versions/`) and, per version, the version document's `artifact.sha256` |
| `Publish` | the archive, verified against the source's `artifact.sha256` before a byte is sent (R-IMP-004), is sent by `POST v3/artifacts/collections/` with `Authorization: Bearer <token>` and both parts; the target's `202` task is polled until `finished_at`; a failed task is a `failed target_refused` with the task's `error.code` |
| `Finish` | nothing to set (no dist-tags, no listing state); returns the notes |

- **Digests.** A source version without `artifact.sha256` is `no_digest`; there is no switch around it.
- **Kept**: the archives (hence their manifest and README), the order of publication. **Not kept** (reported under `notKept`): publication
  and update times (Quader sets its own, Q-IMP-5), download counts, deprecation flags, the source's namespace metadata and owners,
  signatures of the source (Quader stores none for a local version), **and every role** of the source (roles cannot be published to a
  local repository, R-ANS-014; the report names the role count when the source's v1 API answers).
- **The source's API.** The importer speaks the Galaxy v3 documents of R-ANS-004 (the public Galaxy's own shape, also the galaxy_ng
  shape) at the API root it is given; for a source whose `v3` collection routes are served below a prefix (`content/<repo>/`), the
  operator passes that prefix as part of `--from`. The importer does not guess. A Galaxy server, galaxy_ng 4.12, was read with `--dry-run` on 2026-11-11: the API root as `--from`, `--source-auth token`
  (galaxy_ng takes Basic and its own `Token` scheme and answers Bearer as "credentials were not provided"), the 302 of `v3/collections/`
  to the distribution `published` followed with the credential on the same origin; 3 collections, 7 versions would import, no conflict,
  nothing left out.
- The format is [`internal/importer/ansible.go`](../../../internal/importer/ansible.go); the importer's tool page is
  [developer/import.md](../../developer/import.md) and the operator's page [manual/administer/import.md](../../manual/administer/import.md).
- The importer's tests use the counting stub of R-ANS-032 as the source and a local repository of the integration stack as the target.
  The unit tests of the format run against a small Galaxy and Quader target of their own in the test file.
- **The roles of the source** are counted once per run, through `GET v1/roles/?page_size=1` (the `count` of the answer), and named under
  `notKept` of the first collection that is planned ([Q-ANS-43](#q-ans-43--the-roles-of-the-source-are-reported-once-per-run-with-the-first-collection)); a source without `v1` reports nothing. A collection the source marks `deprecated` is named under `notKept` too.

Acceptance criteria:

- `quader admin import ansible --package acme.tools` against the stub copies every version, `ansible-galaxy collection install` from the
  target installs bytes with the source's SHA-256, a second run reports every version `skipped`.
- A source archive whose bytes differ from its announced `sha256` is `failed digest_mismatch` and the target holds nothing of it.

### R-ANS-028 · Ansible on n replicas, without Valkey and during a drain
Priority: **P1** · Covers: quader-only

- Every route works on any replica: the documents are computed from PostgreSQL rows or stored in the cache entries, the merged documents
  are cached per replica and invalidated through the change areas (R-ARCH-018), nothing is kept in a replica's memory that another cannot
  rebuild. With Valkey stopped a publish, a read, a remote fill and a virtual merge still work (coordination falls back to the database,
  R-HA-009).
- The import task of a publish is read on any replica (a row, not a replica's memory).
- A publish interrupted by a drain is a client-visible failure of one request (the archive is spooled on the replica); the client
  retries, and the idempotent retry of R-ANS-008 makes that safe. A remote fill is one flight across replicas.
- A mirror pass is a job on the `worker` role and resumes elsewhere from its cursor (R-REPO-055).

Acceptance criteria:

- Publishes through three replicas in turn and reads through each of them list the same versions; the e2e set runs in the `scatter`
  profile.
- With Valkey stopped, publish, install through the remote and install through the virtual repository still succeed.

### R-ANS-029 · Ansible data in backups and restores
Priority: **P1** · Covers: quader-only

- `ansible_collection_versions`, `ansible_tombstones` and `ansible_import_tasks` are exported with the repository (R-BAK-004); a restore
  checks that every version row has its item and the other way round (R-BAK-022's check), and an archive without a row gets one from the
  reindex. `ansible_upstream_versions` goes with the cache of a remote and is dropped by a restore without remote caches (R-BAK-008): the
  next version document refills it, and an archive without a row revalidates its document first (R-ANS-018).
- `ansible_version_docs`, `ansible_doc_entries` and `ansible_doc_files` (R-ANS-033) are derived and **not exported**: a restore enqueues the reindex, which rebuilds
  the generated rows from the archives and the remote's rows from the stored documents; a restore without remote caches drops the stored `docs/` documents of a remote and the
  rows with them, and the next version document queues the fetch again.
- **Deletions, restores and publishes are journaled**, so a restored installation shows each version as the source did (R-BAK-024,
  [Q-ANS-172](#q-ans-172--the-archives-of-a-deletion-follow-the-platforms-journal-and-ansibles-events-mirror-the-numbers)). Two journals share the work, in the transaction of each change:

  | At the source | The platform's entry: the archive | Ansible's entry: the number |
  |---|---|---|
  | a deletion, a move out of the repository | `artifact.deleted`, `artifact.moved`: into the trash can again, with its rows | `ansible.version.deleted`: the tombstone again |
  | a restore from the trash can | `artifact.restored`: back from the trash can, with its rows | `ansible.tombstone.cleared`: the tombstone goes |
  | an administrator's clearing | — | `ansible.tombstone.cleared`: the tombstone goes |
  | a publish, a copy or a move into the repository | `artifact.deployed`, `.copied`, `.moved`, the part `stored`: back from the trash can, where a deletion replayed before it or the backup left the same bytes | — |

  Both of Ansible's entries are `{repository, name, version, sha256, actorId}` with the digest the tombstone holds. A deletion's replay
  keeps the first tombstone of a number. A clearing's (`clearingOf` of
  [journal_replay.go](../../../internal/formatdata/ansible/journal_replay.go)):

  | The restored database holds | Replay |
  |---|---|
  | no tombstone of the number | `already in effect` |
  | a tombstone of other bytes: a later deletion's | nothing (`subject unknown`) |
  | the tombstone, and no archive of the number live | the tombstone goes (`applied`) |
  | the tombstone, and an archive of other bytes live | the tombstone goes, the narrowed reindex lists the archive (`applied`) |
  | the tombstone, and its own archive live: the deletion's entry is missing or was refused | the tombstone stays (`skipped`), so no deleted byte is served |

  An archive published only after the backup is lost with it; its number is free, or taken where it was deleted.

Acceptance criteria:

- A restore from a backup that predates a deletion keeps the tombstone (the version number is 409 on publish) after the replay.
- A version published again or restored from the trash after its deletion is listed, its document and its download answer, after
  `quader admin post-restore` and the narrowed reindex, also where an administrator cleared its tombstone and where the backup was taken
  while it lay in the trash. Built: integration `TestR_ANS_029_APostRestoreShowsEveryVersionAsTheSourceDid` (`ansiblelocal`, 11.7 s, ten
  archives of a kilobyte); unit `TestR_ANS_029_TheReplayOfAClearingFreesTheNumberTheSourceFreed`,
  `TestR_HA_054_AStoredFileIsJournaledForAFormatThatAsksForIt`, `TestR_HA_054_AnEntryBringsBackWhatItsDeletionHolds`.

### R-ANS-030 · Audit events and metrics
Priority: **P1** · Covers: quader-only

Audit events (operations-and-observability.md R-OPS-*): `package.published` and `artifact.deployed` as for every format (actor: the
token's principal; the method label `galaxy_token` where it applies); `ansible.import_task.failed` (the refused archive and its code, a
security-relevant event for repeated failures of one principal); `ansible.version.deleted` and `ansible.tombstone.cleared` (R-ANS-012);
`ansible.signature.added` and `ansible.signature.removed` (a detached signature posted for or removed from a local version, with the key's
fingerprint and never the signature; [signatures.md](../signatures.md) R-SIG-031, Q-SIG-107);
`ansible.hub.exchange_failed` (no token in the event); the generic proxy events for a remote (`proxy.upstream_digest_changed`, the
integrity failure).

Metrics (`quader_ansible_*`): `quader_ansible_publish_total{outcome}` (`completed`, `failed`, `exists`, `tombstoned`),
`quader_ansible_role_versions_dropped_total{repo}`, `quader_ansible_virtual_digest_conflicts_total{repo}`,
`quader_ansible_document_bytes{kind}` (histogram of stored document sizes), `quader_ansible_hub_exchanges_total{outcome}`; the series of a
deleted repository are forgotten as for other formats (the metrics-forget test of NuGet is the pattern).

### R-ANS-031 · Limits for untrusted content
Priority: **P1** · Covers: quader-only

The archive a client uploads, an upstream's archive that a fill inspects and the documents an upstream sends are untrusted
(R-ARCH-028); the format tightens `untrusted.DefaultLimits` and states its own:

| Bound | Default | Where |
|---|---|---|
| Archive size (`ansible.max_archive_bytes`) | 1 GiB | publish |
| Archive entries / total expanded bytes (streamed through a digest) | 10,000 / 2 GiB, the core's defaults: a format may lower a bound and not raise it (Q-ANS-30, [H-851](#h-851--a-collection-archive-beyond-the-cores-reader-bounds-is-refused)) | `Inspect`, `InspectFill` |
| Compression ratio of the archive | 100:1 over what was read so far, beyond the first 64 MiB ([Q-ANS-176](#q-ans-176--the-compression-ratio-of-a-collection-or-role-archive-is-the-archives-not-a-members)) | `Inspect`, `InspectFill`, the signature check |
| `MANIFEST.json` / `FILES.json` | 1 MiB / 16 MiB | `Inspect`, `InspectFill` |
| `meta/runtime.yml` read for its `requires_ansible`: bytes / YAML indicators / nodes | 1 MiB / 40,000 / 20,000; past one the field is empty, with a warning ([Q-ANS-177](#q-ans-177--a-large-metaruntimeyml-never-refuses-an-archive)) | `Inspect`, `InspectFill` |
| Dependencies in a manifest | 256 | `Inspect` |
| README text read for a screen | 64 KiB | the view |
| Stored upstream document (`MaxDocumentBytes`) | 16 MiB | remote fill |
| JSON values of any document of the upstream | 500,000 ([Q-ARCH-1583](../architecture.md#q-arch-1583--a-pypi-page-is-read-up-to-100000-files-a-terraform-list-up-to-20000-versions)) | remote answer, catalogue, mirror |
| JSON values of the documentation document, in all | 2,000,000: an item of its `contents` is kept as text and read alone (R-ANS-035); its lists are held to the 500,000 | remote answer, catalogue |
| Pages / versions read for one list | 512 / 51,200 | remote list |
| Role archive (`ansible.role_archive_max_bytes`) | 256 MiB, no entry a client would write through a link of it (Q-ARCH-1597) and none with two extension headers of a kind (Q-ARCH-1600) | role fetch |
| Discovery document | 64 KiB | `ParseDiscovery` |
| Documentation: a `DOCUMENTATION`/`EXAMPLES`/`RETURN` literal / a Python source read for it | 512 KiB / 2 MiB | `Inspect` (R-ANS-034) |
| Documentation: YAML nodes / nesting / anchors, aliases, tags, merge keys | 20,000 / 24 / refused | `Inspect` (R-ANS-034) |
| Documentation: YAML indicators of a text before its tree is built | twice its node bound: 40,000, of a changelog.yaml 200,000 ([Q-ANS-174](#q-ans-174--a-documentation-text-far-denser-in-yaml-than-its-node-bound-is-refused-before-its-tree-is-built)) | `Inspect` (R-ANS-034), `InspectFill` (R-ANS-053) |
| Documentation: the fragments merged into one entry / into the entries of a version, as JSON | 1 MiB / 16 MiB | `Inspect` (R-ANS-051) |
| Documentation: the fragments kept of a collection for the entries of others | 1,000 and 4 MiB, 1 MiB each | publish, remote fill (R-ANS-063) |
| Documentation: other collections looked up / their versions tried for the reader / fragments read / their bytes, for one read | 16 / 16 each / 64 / 4 MiB | the entry operation, `docs-blob/` (R-ANS-063) |
| Documentation: fragments of other collections merged into one entry / into one answer, as JSON | 1 MiB / 16 MiB | the entry operation, `docs-blob/` (R-ANS-063) |
| Documentation: one stored entry / entries per version / stored bytes per version / name of an entry or a file | 1 MiB / 5,000 / 16 MiB / 256 bytes | publish, remote fill (R-ANS-033, R-ANS-035) |
| Documentation: a README or Markdown file / files below `docs/` | 512 KiB / 64 | publish (R-ANS-034) |
| Documentation: the stored `docs-blob/` document of a remote | 16 MiB (`MaxDocumentBytes`) | remote fill (R-ANS-035) |
| Documentation: search terms / characters per term / entries answered | 8 / 64 / 5,000 | the operations (R-ANS-036) |
| Documentation: Python source scanned per archive / input of one markup conversion | 256 MiB / 64 KiB | `Inspect` (R-ANS-034), the operations (R-ANS-039) |
| Documentation: what the generator keeps of an archive (sidecar YAML, Markdown, role READMEs and argument specs, changelogs, the literals of the sources) | 40 MiB, and never more than the archive reader leaves of the 64 MiB one read may hold (R-ARCH-028, `collection.TapBytes`: 64 MiB less `MANIFEST.json`, `FILES.json` and `meta/runtime.yml` at their bounds) | `Inspect` (R-ANS-034) |
| Documentation: the changelog members / the fragments a remote's fill keeps while it reads | 16 MiB and 64 KiB (four members at 4 MiB, `changelogs/config.yaml`) / 8 MiB | `InspectFill` (R-ANS-053, R-ANS-063) |

Text is measured as it is stored, with U+FFFD in place of what the database refuses ([Q-ANS-220](#q-ans-220--what-the-database-refuses-in-ansible-text-is-replaced-before-the-text-is-measured)).

A bound crossed is 422 `invalid_archive` (a failed task for a publish; the exception is the documentation, whose bounds drop the part and warn, R-ANS-034) or 413 `payload_too_large` for sizes declared before reading.
An upstream's archive past a bound is a 502 `upstream_item_too_large` that names Quader's refusal ([Q-ANS-178](#q-ans-178--a-bound-an-upstreams-archive-crosses-is-named-as-quaders)),
one refused for what it holds a 502 `upstream_failed`. The crafted-input corpus of the kit (R-ARCH-010) includes: a tar bomb, a path traversal member, a link member,
a duplicate member name, a `MANIFEST.json` with a name that differs from the file name, a `FILES.json` that lies, an oversized YAML,
and a version document whose `download_url` points to another collection's path.

### R-ANS-032 · Test suites
Priority: **P1** · Covers: quader-only

The testing rule of the phase run asks for integration over HTTP against PostgreSQL, Valkey with Sentinel and S3, the conformance kit, a
counting stub of the public Galaxy, and e2e with the real client on several replicas ([Q-ANS-23](#q-ans-23--the-test-strategy-a-counting-stub-integration-areas-per-class-and-an-e2e-set-ansible-with-two-client-images)).

- **The kit.** `formattest.Run(t, ansible.New(), fixture)` with the fixture of the format: the routes and their examples (kit check 1), the
  crafted inputs through `formattest.InspectTarGz` (R-ANS-031), the remote fixture (a version document and a role document
  and the `Rewrite` of each), the merge fixture (two members' lists and the first-match rule), the view fixture, the setup check (check 8),
  and the guide coverage. A test whose name carries `R_ANS_nnn` proves that requirement's criterion and only that.
- **The counting stub `test/ansiblestub`** (a program and a package, in the style of `test/npmstub`, `test/debstub`, `test/ocistub`): it
  serves the Galaxy documents of R-ANS-003/004 and the index and the v1 role routes from a corpus generated in code (collections built
  with a tar writer, so no fixture file is binary), counts every request by path, offers a control API (`/_control/…`) to reset
  and read the counts, to switch modes (`gzip`, `redirect` as the public Galaxy, `ratelimit`, `slow`, `reject_token`, `digest_changed`,
  `wrong_digest`), to require a bearer realm (the hub exchange), and a GitHub stand-in for role archives on a second host name. Its
  corpus includes a collection with 250 versions (paging), a role with a `download_url` on an unlisted host, and a signed version
  (opaque signature strings).
- **Integration** (`test/integration/…`, run on the shared stack through the slot wrapper, one area per class as for the other
  formats), each holding what only the stack shows; the publish and read rules, the documents' rewriting, the merge and the role ids are
  the unit tests' and the kit's: `ansiblelocal` (task list and sweep, tombstones, `Token`/Basic/Bearer, the action map, ownership,
  reindex), `ansibleremote` (discovery, paging, digest verification, the changed digest, FillInspector, roles, a mirror pass, the hub
  exchange with the stub's realm), `ansiblevirtual` (the shadowing check, the partial merge, the screen's upload through the target), and
  `importer` gains `ansible_test.go`. The stack's Sentinel areas stay with the integration builder.
- **e2e** with the real `ansible-galaxy`, in a set of its own: **`ansible`** (`deploy/dev/e2e.sh`'s naming; CI job `e2e (ansible)`).
  Client pods of two images pin ansible-core **2.17.14** and **2.21.6** (their Python versions as each requires, checked at build); the
  tests: `collection publish` to a local repository on one replica and `install` through each of three replicas; `install` and
  `requirements.yml` (collections and a role) through the remote (counts at the stub: one upstream request per document however many clients
  and replicas), through a mirror (no stub request after the pass), and through the virtual repository (local and remote versions in
  one list, publish through the target); `role install` by token-less `~/.netrc` on a private remote; a wrong token and a repository
  without a token fail with the client's own messages; `server_list` of two servers; a digest the stub changed fails the client; the
  `scatter` profile; the closing run adds Valkey stopped.
- The documentation (R-ANS-033 to R-ANS-046) adds `docs-blob/` to the stub, the integration cases per class (R-ANS-038) and an e2e row per class with a real collection (R-ANS-046).
- The assertions of the e2e tests name R-ANS IDs; a leg that is red is a finding, not a blocker of the release (CLAUDE.md, CI until the
  first stable release).

### R-ANS-033 · The documentation of a collection version: what Quader keeps, per class
Priority: **P1** · Covers: quader-only

The owner's galaxy_ng shows a collection's documentation (README, modules, plugins, roles, each with its page; Q-ANS-56 records why Quader
shows it too). In Quader it is the **wiki part** of the repository (R-ANS-037). "The documentation of a version" is: the README, the Markdown
files of the collection's `docs/` directory, and one **entry** per content item of the collection: a module, a plugin of any type, a role.
An entry has a type, a name, a short description and, where the source documents it, the documentation of the plugin in the Galaxy form
(`doc`, `return`, `examples`, R-ANS-035). The documentation is **derived data**: nothing in it is a source of truth for the archive, and it
can be rebuilt (below). The changelog of a version (R-ANS-053) is read from the archive in both the local and the remote class and kept
in a table of its own, `ansible_changelogs`; the documentation fragments, which the entries of other collections take over (R-ANS-063), are read
with it and kept in `ansible_doc_fragments`, and so are the argument specs of a remote's roles (R-ANS-052), in `ansible_role_specs`.

| Class | Where the documentation comes from | What is kept | When |
|---|---|---|---|
| **Local** | **Generated by Quader** from the archive at publish (R-ANS-034) | Rows of the three tables below, `source = 'generated'` | In the commit transaction of the publish; rebuilt by the `ansible-reindex` job |
| **Remote**, pull-through | The upstream's `docs-blob/` document, taken as it is (R-ANS-035, R-ANS-042) | The document as a stored remote document (R-REPO-043, bounded) **and** the rows derived from it, `source = 'upstream'` | After the version document is filled, by a job (R-ANS-042), or by a client's request for the route; only when the setting `ansible.fetchDocumentation` is on (default `true`) |
| **Remote**, mirror | As pull-through, for every version the pass keeps | As pull-through | The pass queues the same job after the archive (R-ANS-040) |
| **Virtual** | The member that serves the version document (first match, R-ANS-022) | Nothing of its own | A read resolves the winner and reads its rows (R-ANS-041) |

- **The tables** (data port `internal/formatdata/ansible`; migrations **00071** `ansible_doc_tables` (the first three tables) and **00072**
  `ansible_doc_fetches` (the fourth); each file starts with `-- quader:phase expand`
  and comments its tables as 00070 does; `name` and `version` are `text COLLATE "C"` with the length checks of 00070; every column below is the
  contract, the indexes beyond the primary keys are the builder's):

```sql
-- one row per version that has documentation
CREATE TABLE ansible_version_docs (
  repo_id      bigint  NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name         text    NOT NULL,                  -- <ns>.<name>
  version      text    NOT NULL,
  source       text    NOT NULL CHECK (source IN ('generated', 'upstream')),
  generator    integer NOT NULL,                  -- the version of the code that derived the rows; a reindex rebuilds older ones
  entry_count  integer NOT NULL,
  total_bytes  bigint  NOT NULL,                  -- of the stored entries and files, against the bound of R-ANS-031
  truncated    boolean NOT NULL DEFAULT false,    -- a bound cut entries or files off
  warnings     jsonb   NOT NULL DEFAULT '[]',     -- [{path, code, message}], at most 100
  built_at     timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (repo_id, name, version)
);
-- one row per content item
CREATE TABLE ansible_doc_entries (
  repo_id bigint NOT NULL, name text NOT NULL, version text NOT NULL,                    -- the key of the row above
  content_type text NOT NULL, content_name text NOT NULL,                                 -- the Galaxy's content_type and content_name
  short_description text NOT NULL DEFAULT '',
  has_docs    boolean NOT NULL,                   -- doc_strings present
  doc         jsonb,                              -- doc_strings in the Galaxy form of R-ANS-035; null when has_docs is false
  readme_md   text,  readme_html text,            -- roles: the generated source, or the upstream's HTML as received
  search_text text NOT NULL DEFAULT '',           -- built by Go, at most 4 KiB: the name with '_' and '.' as spaces, option and return names, the plain text of the descriptions
  search      tsvector GENERATED ALWAYS AS (to_tsvector('simple', search_text)) STORED,
  PRIMARY KEY (repo_id, name, version, content_type, content_name),
  FOREIGN KEY (repo_id, name, version) REFERENCES ansible_version_docs ON DELETE CASCADE
);
-- the README and the Markdown files of docs/
CREATE TABLE ansible_doc_files (
  repo_id bigint NOT NULL, name text NOT NULL, version text NOT NULL,
  file_name text NOT NULL,                                       -- 'README.md' or the file name below docs/
  format text NOT NULL CHECK (format IN ('markdown', 'html')),   -- generated: the source; upstream: HTML as received
  body   text NOT NULL,
  PRIMARY KEY (repo_id, name, version, file_name),
  FOREIGN KEY (repo_id, name, version) REFERENCES ansible_version_docs ON DELETE CASCADE
);
-- remote only: what the last attempt to fetch the documentation of a version came to (the states pending and unavailable)
CREATE TABLE ansible_doc_fetches (
  repo_id bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE, name text NOT NULL, version text NOT NULL,
  state      text NOT NULL CHECK (state IN ('queued', 'unavailable', 'none')),
  reason     text NOT NULL DEFAULT '' CHECK (reason IN ('', 'upstream_error', 'too_large', 'invalid_document')),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (repo_id, name, version)
);
```

- **Why the search text is a column of its own.** The plain text of the descriptions is extracted in Go (once, bounded), so the generated
  `tsvector` is a function of one text column and the same on every replica. An identifier such as `check_host_reachable` is one token for the
  `simple` configuration, which is why the search text repeats the name with its separators as spaces and the search also matches the name as a
  substring (R-ANS-036).
- **Deleting the version** deletes its rows (`OnItemsRemoved`; the cascade of the repository), a remote's once its stored document is gone too
  (R-ANS-043). These tables, `ansible_changelogs`, `ansible_doc_fragments` and `ansible_role_specs` are **not exported** by a backup
  (R-BAK-004): a restore enqueues the reindex, which rebuilds the generated rows from the archives and the remote's rows from the stored
  documents; a restore without remote caches (R-BAK-008) drops the remote's rows with the documents (R-ANS-029, R-ANS-044).
- **States** the screens and the operations report: `available` (an `ansible_version_docs` row exists), `pending` (a `queued` fetch row and no
  documentation row), `unavailable` (a fetch row with that state; `reason` is `upstream_error`, `too_large` or `invalid_document`), `none` (neither: the
  upstream says 404, `fetchDocumentation` is off, a mirror has not reached the version, or a local version has not been reindexed since the feature exists).
  A `queued` row older than one hour is treated as `none` (the job is lost; the next version document queues it again).
- **A version without documentation is not an error.** The package page shows the tab only when the state is not `none` or the version has a
  README (R-UI-060); the protocol route answers 404 in the Galaxy shape.
- **No migration of old versions.** A local version published before this feature has state `none` until the reindex has read it. The
  reindex job is the way (Q-ANS-26), nothing more is built for it (CLAUDE.md, pre-alpha).

Acceptance criteria:

- After the publish of a collection with 2 modules and 1 filter plugin, `ansible_version_docs` has one row with `source = 'generated'` and
  `entry_count` 3 (plus the entries of `module_utils` and `doc_fragments` files, which have `has_docs` false), in the commit transaction: a publish that
  fails after the generation leaves no row.
- A version deleted through the management API leaves no row in any of the four tables.
- A remote with `fetchDocumentation: false` makes no request for `docs-blob/` against the stub (its counters show it).

### R-ANS-034 · Generating the documentation of a local publish
Priority: **P1** · Covers: quader-only

`Inspect` (R-ANS-010) reads the archive once as a stream (Q-ANS-30) and additionally collects the documentation inputs. The generator is a
leaf package of the format (`internal/formats/ansible/docgen`, no I/O, no database); the archive reader hands it members, it hands back entries
and files. **It executes nothing**: no `ansible-doc`, no Python, no import of a plugin, no template; every input is text that is scanned and
decoded under bounds ([Q-ANS-58](#q-ans-58--the-generator-scans-the-python-source-for-its-documentation-strings-and-decodes-them-as-yaml-nodes-it-runs-no-ansible-doc)).

- **Which members.** The content items are found from the file list: a `.py` file below `plugins/<dir>/` (also in sub-directories), for `<dir>` in
  `modules`, `module_utils`, `doc_fragments`, `action`, `become`, `cache`, `callback`, `cliconf`, `connection`, `filter`, `httpapi`, `inventory`,
  `lookup`, `netconf`, `shell`, `strategy`, `terminal`, `test`, `vars`; the content type is the directory (`modules` becomes `module`); the
  content name is the path below the directory with dots for slashes and without `.py` (`storage/s3.py` is `storage.s3`); a file named
  `__init__.py` is no item, nor is one whose name starts with `_` (private and deprecated modules); a name that does not match
  `^(?!.*__)[a-z_][0-9a-z_]*$` per part, or has more than 256 bytes, makes the entry a warning and no item. Roles: a directory `roles/<role>/` is a role item with the role
  name; its `README.md` (at most 512 KiB) is its `readme_md`, and its argument specs below `meta/` are its entry points (R-ANS-052).
  `playbooks/` and `meta/` are no items. The changelog is read as R-ANS-053 says. The README is the member named by
  `collection_info.readme` or, if empty, `README.md` at the root; the files are the `.md` files directly in `docs/` (at most 64, each at most
  512 KiB; the importer's bound); a file that is not UTF-8 is a warning and no file.
- **How the reader hands members over (one pass).** `collection.ReadArchive` takes an optional tap (`collection.WithTap(Tap)`; `Tap.Wants(path)
  bool` and `Tap.Take(path, io.Reader)`); for a member the tap wants, the reader streams it through a writer that hashes it (as for every member) **and**
  keeps its first N bytes (N is the generator's bound for that member, 2 MiB for a source, 512 KiB for Markdown) and discards the rest, so a
  member over its bound costs time and no memory and never refuses the archive. The tap keeps only what the generator needs of a member (the
  literals, the Markdown) and drops the source at once. The name of the README is known only when MANIFEST.json has been read, which may come
  after the member in the tar: the generator keeps every Markdown candidate (`README.md` at the root and `docs/*.md`) and `Build(readmeName)` picks.
  A tap that fails does not fail the archive: its error is a warning.
- **Which strings.** For a `.py` item whose type is not `module_utils` or `doc_fragments`, up to 2 MiB of source is scanned for module-level
  assignments `DOCUMENTATION`, `EXAMPLES` and `RETURN` whose value is one string literal (single, double or triple quotes; prefixes `r`, `u`, `R`, `U`; a
  parenthesized literal; implicit concatenation of adjacent literals). A sidecar `plugins/<dir>/<name>.yml` (or `.yaml`) next to the module or
  plugin holds the same three keys as YAML and wins over the source. Anything else is **not read**, and the item stays in the list with
  `has_docs` false. Whether that warns is decided by what the scanner can see
  ([Q-ANS-150](#q-ans-150--a-documentation-string-built-in-python-warns-a-plugin-without-one-does-not)):

  | The source | Warning |
  |---|---|
  | A module-level `DOCUMENTATION`, `EXAMPLES` or `RETURN` whose last `=` assigns no string literal (an f-string, bytes, a dict, a name, a call, an operator) | `docs_not_read`, naming the string and its line |
  | A literal over 512 KiB, or one that does not close | `docs_literal_too_large`, `docs_literal_unterminated` |
  | None of the three assigned by a statement at the start of a line (none at all, one only indented in a class, a function or a block, one bound by an import) | none: the plugin has no documentation |

  A `doc_fragments` source is
  scanned for the literal attributes of its class `ModuleDocFragment`, which are merged into the entries that name them (R-ANS-051);
  `doc_fragments` and `module_utils` are listed and have no `doc` of their own.
- **Decoding.** The text of `DOCUMENTATION` and `RETURN` is YAML decoded into a node tree and walked, never into Go values, with the walker and the
  refusals of `meta/runtime.yml` (Q-ANS-30): an anchor, an alias, a tag or a merge key, more than 20,000 nodes or a nesting deeper than 24 makes
  the entry `has_docs` false with the warning `docs_yaml_refused`. A text with more than 40,000 YAML indicators is refused the same way
  before its tree is built (Q-ANS-174). `EXAMPLES` stays a text. The result is shaped like the Galaxy's
  `doc_strings` (below): `doc.options` and `return` become lists of named objects, with `suboptions` and `contains` nested; keys not in the list of
  R-ANS-035 are dropped; scalar values keep their type (a default `1000` stays a number, `true` a boolean, a string a string).
- **Short description.** `doc.short_description` as text, at most 300 characters, control characters removed; an entry without one has an empty
  string.
- **Bounds.** Those of R-ANS-031 (a literal 512 KiB, a source file 2 MiB, 256 MiB of source scanned per archive, 40 MiB kept of an archive, 1 MiB per stored entry, 5,000 entries and 16 MiB
  per version, 512 KiB per README and file). Past the 256 MiB the remaining sources are listed with `has_docs` false and one warning `docs_budget_exhausted`, so a crafted archive cannot spend the request's deadline on scanning.
  What a member will hold is reserved before it is read, from the size its header declares: a member that does not fit the 40 MiB is not read and
  warns `docs_budget_exhausted` (a source is then listed with `has_docs` false), so what a publish holds does not grow with its archive. A bound crossed never fails the publish: the entry (or file) is kept with `has_docs` false (or dropped), the warning names
  the member and the code, `truncated` is set when entries were dropped, and the import task of the publish carries the warnings as messages of level
  `WARNING` (R-ANS-009; at most 100 warnings, the rest counted in one last message). The documentation is a convenience; a collection that
  `ansible-galaxy collection build` accepted is never refused for its documentation.
- **Memory.** The texts the generator keeps, the trees it builds and, until it is stored, the documentation it returns are charged to the request's work memory (Q-ANS-175,
  [Q-ARCH-1080](../architecture.md#q-arch-1080--the-work-memory-of-a-request-is-charged-to-the-guard-before-the-work-starts)). A replica without
  room answers `503 server_busy` and stores nothing, no failed import task included; documentation is never left out for want of memory. The
  fill of a remote and the read of an entry that takes over fragments (R-ANS-063) answer alike.
- **Determinism.** The same archive gives the same rows, entry by entry (the order of the entries is by type, then name); the `generator` column is the
  integer the package constant `docgen.Version` holds, bumped by a change of the generator's output. The reindex rebuilds a row whose `generator`
  is below the constant (R-ANS-012's job reads the archive anyway).
- **Where it runs.** In the publish request, in the same pass as the rest of `Inspect` (Q-ANS-57), under the 30-second deadline of the core ([H-843](#h-843--a-publish-inspects-the-archive-inside-the-request)):
  the inputs are kept in memory while the stream is read (at most the bounds above: 16 MiB of entries, 32 MiB of files and sources in flight), and the rows
  are written by `OnCommit` in the commit transaction (R-ANS-011), after the version row. If the deadline is crossed while generating, the publish
  fails as it does for any slow inspection; there is no partial documentation.
- **Untrusted by construction.** The text of an entry is written by whoever published the collection. It is stored as text and structure, never as
  HTML, never evaluated, and it reaches a browser only through the converter and the sanitizer of R-ANS-039. Names are not concatenated into a
  path of the blob store; they are values of a column.

Acceptance criteria:

- Crafted sources through `formattest.InspectTarGz` and the generator's unit tests: a module with a `DOCUMENTATION` in a triple-quoted raw string
  with options and suboptions; one with a sidecar `.yml`; one whose `DOCUMENTATION` is assembled by `"".join(...)` (no docs, no warning); an
  unterminated literal (warning); a 600 KiB literal (warning); YAML with an anchor, with `<<` and with 30,000 nodes (each `docs_yaml_refused`); a
  `DOCUMENTATION` inside a function (not read); an `__init__.py` and `_private.py` (no items; a private file of `plugins/doc_fragments/` is read and not listed, R-ANS-051); a name with a double underscore (warning); an
  `EXAMPLES` with a `</script>` (kept as text); 6,000 plugin files (5,000 entries and `truncated`); the same archive twice (identical rows).
- The README of `hans_fischer.common`-like collection (`README.md` with one heading) is `ansible_doc_files` row `README.md`, `markdown`.
- A publish whose documentation hits a bound is accepted, and the import task shows the warning.
- No test, no code path of the generator imports `os/exec`: `go list -deps` of the package contains no `os/exec` (a test).

### R-ANS-035 · The documentation as a protocol document, per class
Priority: **P1** · Covers: quader-only

One new route in the route table of the format: `ansible.version.docs`, `GET v3/collections/{ns}/{name}/versions/{version}/docs-blob/`, kind
Metadata, action `read`, classes all, gated by the wiki check of R-AUTHZ-034 (R-ANS-037). It is the document a Galaxy-compatible tool and another
Quader (as the upstream of a remote) read; no client of the matrix does. The version document keeps leaving `metadata.contents` out
([Q-ANS-62](#q-ans-62--the-documentation-is-served-at-docs-blob-and-the-version-document-keeps-leaving-the-plugin-listing-out)); a tool that wants the list reads this document.

- **Shape** (the Galaxy's, as observed on both servers, Client and library behaviour above):

```json
{"docs_blob": {
  "collection_readme": {"name": "README.md", "html": "<h1>hans_fischer.common</h1>…"},
  "documentation_files": [{"name": "install.md", "html": "…"}],
  "contents": [
    {"content_name": "check_host_reachable", "content_type": "module",
     "doc_strings": {"doc": {"module": "check_host_reachable", "short_description": "…", "description": ["…"],
                              "options": [{"name": "host", "type": "str", "required": true, "description": ["…"],
                                           "suboptions": [{"name": "…"}]}],
                              "author": ["…"], "version_added": "1.2.0", "notes": ["…"], "requirements": ["…"], "seealso": [{"…": "…"}],
                              "attributes": {"…": {}}, "deprecated": {"…": "…"}},
                     "return": [{"name": "…", "returned": "always", "type": "str", "description": ["…"], "sample": "…", "contains": [{"name": "…"}]}],
                     "examples": "- name: …\n  …\n", "metadata": null},
     "readme_file": null, "readme_html": null}]}}
```

  `doc` keeps these keys: `module` (the plugin's name), `plugin_type`, `short_description`, `description`, `version_added`,
  `version_added_collection`, `author`, `notes`, `requirements`, `options` (each: `name`, `type`, `elements`, `required`, `default`, `choices`,
  `aliases`, `description`, `version_added`, `version_added_collection`, the configuration keys `ini`, `env`, `vars`, `keyword` and `cli` of
  R-ANS-049, `suboptions`), `seealso`, `attributes`, `deprecated`, `extends_documentation_fragment`, `positional` (R-ANS-050); `return` is a list
  (each: `name`, `type`, `elements`, `returned`, `description`, `sample`, `version_added`, `version_added_collection`, `contains`). A key of `doc`
  not in this list is dropped when the rows are written; the generator keeps only the listed members of an option and a return value, while an
  upstream's options and return values are stored as received and the operations of R-ANS-036 read only the listed members. The prose values
  (`description`, `notes`, `requirements`, `short_description`, `seealso[].description`, `options[].description`) are the Ansible markup of
  R-ANS-039 as text, never HTML, **except** in the `html` and `readme_html` members, which are HTML.
- **Local**: rendered from the rows; `collection_readme.html` and `documentation_files[].html` are the HTML the Host's Markdown renderer makes of the
  Markdown rows, and `readme_html` of a role likewise (R-ANS-039; the format imports no renderer). The order of `contents` is by type, then name. A version without a row is 404 `not_found`.
- **Validator, every class.** The weak `ETag` is a digest of what decides the document: the rows it is made of (README, files, entries in the
  document's order), for a remote the stored document's digest in their place ([Q-ANS-163](#q-ans-163--a-remotes-docs-blob-validator-is-its-stored-documents-digest)),
  the version of the document's shape and the Host's markup policy (`Markup.Policy`: the renderer's version and its image origins). It is
  computed before anything is rendered, and for a remote before the document is read, so `If-None-Match` with it is answered 304 without
  either, and a changed policy is a changed validator. A full answer renders each text once per replica (the renderer's cache of R-UI-008).
- **Bounds of a full answer, every class.** A replica builds four at a time; a request that finds no place within 2 seconds is answered 503
  `server_busy` with `Retry-After: 1`. What a build holds, four times its source, and then the answer until it is written, are charged to the
  memory guard ([Q-ARCH-1080](../architecture.md#q-arch-1080--the-work-memory-of-a-request-is-charged-to-the-guard-before-the-work-starts)). A
  remote's 304 takes neither; a local one a place while its rows are read
  ([Q-ANS-5392](#q-ans-5392--a-replica-builds-four-docs-blob-answers-at-a-time-and-charges-them-to-the-memory-guard)).
- **Remote**: the route is an ordinary **metadata document of the remote** (R-ARCH-013): the engine fetches it from the upstream, stores it as
  received at the canonical path `collections/<ns>/<name>/docs/<version>.json` (`Classify` maps it to metadata of the package, never to an artifact),
  revalidates it like every other document and serves it through `Rewrite`. The format adds three things to the engine's path:
  - `UpstreamRequest` maps the path to the upstream URL: the version document's `href` (read from the stored version document, never from the
    request; it reaches the engine as the URL-map row the fill of the version document records, [Q-ANS-73](#q-ans-73--the-address-of-the-documentation-is-the-url-map-row-of-the-version-documents-fill-and-a-recorded-none-keeps-the-route-from-asking-again)) plus `docs-blob/`; the URL must be on the upstream's origin or an `extraHosts` entry and its path must end in `/versions/<version>/docs-blob/` (the
    host check of the `download_url`, R-ANS-018); a version document without a usable `href` has no documentation (404, state `none`).
  - `PrepareFill` validates the shape before anything is stored, outside every transaction (as for the version document, R-ANS-017): JSON of the shape
    above, `contents` an array of at most 5,000 items with `content_name` matching `^(?!.*__)[a-z_][0-9a-z_.]*$` in at most 256 bytes and a `content_type` among the types of
    R-ANS-034 and `role`, no item above 1 MiB of `doc_strings` kept (a larger one is kept as a name and short description with `has_docs` false and the
    set `truncated`), a type and name listed again read as the same entry, the first that holds documentation
    ([Q-ANS-15620](#q-ans-15620--a-plugin-an-upstream-lists-twice-is-one-entry)), the document at most
    `MaxDocumentBytes` (16 MiB, the descriptor's bound; the largest seen is 6.5 MB). An error is 502 `upstream_unavailable` and keeps the previous entry; the fetch row becomes `unavailable` (`too_large` or `invalid_document`).
  - `OnFill` writes the rows (`source = 'upstream'`, `generator` 0) in the fill transaction, under the entry's row lock, with `PutDocs`; an upstream 404 (a
    negative entry of 300 s) writes the fetch row `none`; a 5xx or a network error writes `unavailable` with `upstream_error`.
  The upstream's `html` and `readme_html` members are **untrusted HTML**: the route serves the parsed document with every one of them run through the
  Host's sanitizer (R-ANS-039), under the validator above; the rest of the document passes unchanged. The engine's rules apply as they are: the credential and its host rule,
  the egress check, the rate limit, the circuit and the one-flight rule. Who triggers the fetch: a client's request for this route (another
  Quader, a Galaxy-compatible tool) and the job of R-ANS-042; **a UI read never queries the upstream** (R-API-029), it reads rows.
- **Virtual**: the first member of the plan that holds the version serves this document too, through its own class, and no later one stands in
  for it (R-ANS-041).
- **Setting.** `ansible.fetchDocumentation` (boolean, remote only, default `true`; the format's settings schema, R-ANS-026) switches the **job**
  and the fetch by the route off: with `false` the route answers 404 for a remote and the rows are not written; a client that wants the document
  from an upstream goes to that upstream.
- **Not served**: the `docs-blob/` of a collection (without a version), a listing of versions' documentation, any write.

Acceptance criteria:

- Against the stub with a `docs_blob` (R-ANS-038, R-ANS-046): `GET …/versions/1.0.0/docs-blob/` on the remote answers the stub's contents; the stub counts one
  request for it however many clients and replicas read; the stored document is byte-identical to the stub's.
- The same on a local repository for a published collection returns `contents` with the generated entries, and the same document for the
  virtual repository over it.
- An upstream whose `readme_html` holds `<script>` is served without it; the stored document still holds it.
- A `href` on another origin is not fetched (the stub counts none) and the state is `none`.
- A document with an item without `content_name` is 502 and the previous document stays; the fetch row says `invalid_document`.
- A remote whose upstream answers 404 for `docs-blob/` has state `none` and its screen shows no documentation, not an error.

### R-ANS-036 · The documentation operations of the screens, their rendering and the search
Priority: **P1** · Covers: quader-only

Three management operations under the package, read by the UI (api-and-ui.md, [Q-UI-240](../api-and-ui.md#q-ui-240--an-ansible-package-has-a-documentation-tab-and-a-contents-tab-the-readme-tab-is-its-first-page), R-API-029's family; each is declared wiki content in the OpenAPI document, Q-API-260, R-ANS-037). They
are bound to the generic package and version (the ids of R-API-029), because the screen already holds them; a `repository` query parameter
(`<projectKey>/<repoKey>`) selects the repository, and without it the first repository that may be read and holds the version with a state other than `none` is
used (local before remote, the order of the repositories list); a virtual repository in `repository` is resolved to its winner member by the
plan of R-ANS-022, whatever that member's documentation (R-ANS-041). The answer names the repository it was read from, on an endpoint with exposure
rules the one asked for ([endpoints.md](../endpoints.md) R-EP-018).

| Operation | Method and path | Answer |
|---|---|---|
| `getPackageVersionDocs` | `GET /api/v1/packages/{packageId}/versions/{version}/docs?repository=&q=` | The tree: state, source, the groups with their entries, the files (below) |
| `getPackageVersionDocEntry` | `GET /api/v1/packages/{packageId}/versions/{version}/docs/entries/{type}/{name}?repository=` | One page: the documentation of one module, plugin or role |
| `getPackageVersionDocFile` | `GET /api/v1/packages/{packageId}/versions/{version}/docs/files/{file}?repository=` | The README or a Markdown file as sanitized HTML |

- **The tree** (`getPackageVersionDocs`):

```json
{"state": "available", "source": "generated", "repository": "acme/galaxy-local", "builtAt": "2026-11-11T09:41:02Z", "truncated": false,
 "files": [{"name": "README.md", "title": "hans_fischer.common"}, {"name": "install.md", "title": "install"}],
 "groups": [
   {"category": "module", "label": "Modules", "count": 8, "types": [
     {"type": "module", "count": 8, "entries": [
       {"type": "module", "name": "check_host_reachable", "shortDescription": "Checks whether a host answers", "hasDocs": true}]}]},
   {"category": "plugin", "label": "Plugins", "count": 24, "types": [
     {"type": "filter", "count": 8, "entries": [{"type": "filter", "name": "is_cidr", "shortDescription": "", "hasDocs": false}]},
     {"type": "module_utils", "count": 16, "entries": []}]},
   {"category": "role", "label": "Roles", "count": 0, "types": []}],
 "warnings": [{"path": "plugins/modules/x.py", "code": "docs_literal_unterminated", "message": "…"}]}
```

  `state` is one of `available`, `pending`, `unavailable`, `none` (R-ANS-033); for the last three only `state`, `reason` where it applies and
  `repository` are present. `files[0]` is the README when there is one (`title` is the first heading of the Markdown as text, at most 120
  characters, the file name otherwise). `category` is `module` for type `module`, `role` for `role`, `plugin` for every other type;
  groups are always in the order modules, plugins, roles; types and entries are in alphabetical order. `count` is the number of entries of
  the group **before** `q` filtered them, so the counts of the tree do not change while one searches (the owner's screen: "Modules 8",
  "Plugins 24"); `matchCount` (only with `q`) is the number of entries left. `warnings` only for a caller who holds `deploy` on the
  repository (they describe the publisher's sources). The answer is at most 5,000 entries and about 1 MB.
- **Search** (`q`): the text is split on white space into at most 8 terms of at most 64 characters; control characters are removed; a text
  of fewer than 2 characters is `422 invalid_query`. An entry matches when **every** term matches its name (a substring in any case: the
  term folded, [ha-and-helm.md](../ha-and-helm.md) Q-HA-511) or its `search` vector: every word of the term (a run of its folded letters and
  digits, never put into a query text) begins a word of the short description, the description, an option's or a return value's name, so
  `listen_port` finds the option of that name ([Q-ANS-55510](#q-ans-55510--a-term-of-the-search-inside-a-version-is-matched-by-each-of-its-words)). Matching entries keep the order above; a `files` item matches by its
  title. `q` is evaluated in SQL over the rows of one version (at most 5,000), no index is needed beyond the primary key and the
  vector's own. The search is **inside the documentation of one version**; Quader has no search across collections here. *At a Bastion*
  ([bastion.md](../bastion.md) R-BAS-124, R-BAS-125): the catalogue's tree carries each entry's
  lexemes as `searchWords`, and the browser narrows the tree by this rule (`narrowDocTree`); a fixture written against PostgreSQL holds
  the two equal.
- **The entry** (`getPackageVersionDocEntry`): `{type, name, fullName, shortDescription, hasDocs, source, builtAt, versionAdded,
  versionAddedCollection, positional[], deprecated, description[], notes[], requirements[], author[], options[], returnValues[], examples,
  seealso[], attributes[], extendsFragments[], mergedFragments[], readmeHtml}` where `description`, `notes`, `requirements` and the `description` of an option or return value are **arrays of sanitized HTML
  strings**, one per paragraph, whose links to the version's own documentation are those of R-ANS-048; names, types, `returned`, `version_added`, authors, choices, defaults and samples are text and typed JSON
  values (the UI shows them as text, a default of `1000` as `1000`); `options` and `returnValues` are the named lists of R-ANS-035 with
  `suboptions` and `contains` nested to a depth of 12 (deeper is dropped with the warning kept in the tree's `warnings`), an option with its
  `configuration` and `versionAddedCollection` and a return value with its `versionAddedCollection` (R-ANS-049); `examples` is the text
  (the UI highlights it as YAML, R-ANS-050; Quader never runs it); `seealso` entries carry `module`, `entry` (R-ANS-048), `description` and `link` (a link is kept only
  for `http` and `https`); `extendsFragments` is the list of fragment names that were **not** merged (R-ANS-051, R-ANS-063), `mergedFragments` the fragments of
  other collections that were, each `{name, collection, version, repository}` (R-ANS-063); `readmeHtml` is set
  for roles, and `entryPoints` for a role with argument specs, a remote's from the cached archive, or `optionsRefused` where they could not be read (R-ANS-052). The tree carries `changelog` and the file operation answers the
  name `changelog` (R-ANS-053), without `repository` the changelog of the documentation's repository or else of the first other the caller
  may read that keeps one, local before remote; `changelog.repository` names it
  ([Q-UI-51480](../api-and-ui.md#q-ui-51480--a-versions-changelog-is-the-one-of-the-first-readable-repository-that-keeps-one-and-says-whose-it-is)). `fullName` is
  `<ns>.<name>.<content name>`. An entry that does not exist is `404 not_found`; one with `hasDocs` false answers 200 with the header
  fields and no sections.
- **The file** (`getPackageVersionDocFile`): `{name, contentType, html, truncated, externalImagesBlocked}`, as the README answer of R-API-029 (the
  README operation stays as it is; the Documentation tab of an Ansible version uses this one for its first page). The `file` is `README.md` or a name from the tree; any
  other is 404. Markdown rows are rendered by the renderer and sanitizer of R-UI-008 on every request with a strong `ETag` over the source,
  the renderer version and the image policy hash (the README rule of R-API-029); HTML rows (upstream) are sanitized by the same policy.
- **Rendering of prose and Markdown** is R-ANS-039: the three operations convert the Ansible markup of the prose with `docgen.RenderMarkup` and sanitize
  the result with the README renderer's policy (R-UI-008) in `internal/api/v1`, so the answer holds sanitized HTML and no field is HTML that was not.
  **reStructuredText is not rendered** (the importer of the Galaxy does not either, Client and library behaviour): a `README.rst` is no README, a
  `.rst` file below `docs/` is no file.
- **Version details.** The generic version details of R-API-029 get, for the format `ansible`, the member `metadata.docs`
  (`{"state": "available", "source": "generated", "entries": 32, "changelog": true}`) so that the page chooses its tabs without a probing request.
  `changelog` says, in every state, whether a repository whose wiki the caller may read keeps a changelog of the version (R-ANS-053), so a
  version whose documentation is `none` still shows it. It is wiki content and is **absent** for a caller who may not read the wiki
  (R-ANS-037). `hasReadme` stays what R-API-029 says.
- **Limits and cost.** The three operations are `read` bucket calls (R-API-016). A page of the documentation is one primary-key read; the tree is one
  query over at most 5,000 rows; the request path never reads the archive or the stored document of a remote.

Acceptance criteria:

- The tree of a published collection with 8 modules, 8 filters and 16 `module_utils` files has groups Modules 8 and Plugins 24, and `q=host` returns the
  entries whose name, short description or option names contain a prefix of `host` while the counts stay 8 and 24 and `matchCount` is the number left.
- An entry whose description holds `C(<img src=x onerror=1>)` renders the text escaped inside `code`; one whose `L(x,javascript:alert(1))` renders the
  text `x` and no `a`.
- An entry of a remote whose upstream `doc_strings` is null is `hasDocs` false and 200.
- `q=a` is `422 invalid_query`.
- `TestR_ANS_036_AVirtualRepositorysDocumentationComesFromTheMembersItsRouteTakes` (unit): a member a claim keeps away from the name is
  not read; without the virtual engine the read is 503.
- `TestR_ANS_036_TheDocumentationOfANamedRepositoryIsItsFirstHoldersAlone` (unit): a named virtual repository answers its first readable
  holder, state `none` included; without `repository` the first repository with documentation answers.
- A caller who may not read the repository gets 404 with the answer of an id that does not exist (R-API-029).
- A caller who may read the repository and not its wiki gets what R-ANS-037 says for each of the three operations (the wiki check of R-AUTHZ-034 answered no).

### R-ANS-037 · The documentation is wiki content: which routes, documents and fields the wiki check gates
Priority: **P1** · Covers: quader-only

A repository has a **wiki part** whose visibility is set apart from its artifacts. [R-AUTHZ-034](../authorization.md) is the one
requirement that defines the wiki part, **the wiki check** that format code calls, and what a caller gets who may read a repository's artifacts and
not its wiki. This page does not define the check. It lists **exactly which surfaces of the Ansible format are wiki content**, states that each
is gated by the wiki check of R-AUTHZ-034, and what the Galaxy client and the UI see when the check says no.

| Surface | Wiki content | When the wiki check says no |
|---|---|---|
| The route `ansible.version.docs`, `GET v3/collections/{ns}/{name}/versions/{version}/docs-blob/` (R-ANS-035), all classes | **yes**: it serves only wiki content | The answer R-AUTHZ-034 decides for a route that serves only wiki content; the format passes the check's refusal on **unchanged** and rewrites nothing |
| The operations `getPackageVersionDocs`, `getPackageVersionDocEntry`, `getPackageVersionDocFile` (R-ANS-036) | **yes**: they serve only wiki content | As R-AUTHZ-034 decides for an operation of the management API that serves only wiki content |
| The member `metadata.docs` of the version details (R-ANS-036) | **yes**: it announces documentation | The member is **absent**; the details of the version are otherwise as before |
| The generic `readme` operation and the member `hasReadme` of the version details, for the format `ansible` | **yes**: the README is the first page of the documentation. What a README is per format is R-AUTHZ-034's; for `ansible` the README and the Documentation tab are one thing | As R-AUTHZ-034 decides for the generic README: `hasReadme` is false, the operation answers as for a version without a README |
| The stored rows and documents of R-ANS-033 and R-ANS-035 | **yes** (the data the above read); no other code path reads them | Not reachable except through the surfaces above |
| `metadata.contents` and `metadata.docs_blob` of a version document, were they served | **yes**: both are wiki fields. **Today Quader serves neither** (Q-ANS-10, Q-ANS-62), so no field is to be removed; a future change that serves one gates it | The **fields are absent** from the document |
| The version document (`description`, `homepage`, `documentation`, `issues` and `repository` links, `metadata.readme`, which is a **file name**, not the README text), the version list, the collection document, the archive, the import tasks | **no**: artifact and management content | They follow the artifact check as before |
| The `warnings` of the tree | **no**: shown only to a caller who holds `deploy`, as the import task is | `deploy` |

- **One call site.** Every handler of the table asks the wiki check through one function of the format package, `wikiReadable(ctx, rq or caller,
  repository)` in the new file `wikigate.go`, and nowhere else: it is the only file that names the check's Go name ("the wiki check of
  R-AUTHZ-034"). The format imports no authorization package (R-ARCH-008); the check reaches it as a Host method or a field of the request, and
  `wikigate.go` is the adapter. A test proves that **every** surface in the table calls `wikiReadable`, from a registry of the surfaces
  that the handlers register themselves into, so a surface added later cannot skip the gate: `TestR_ANS_037_EverySurfaceAsksTheWikiGate`.
- **Declared in the OpenAPI document.** The three operations are marked as wiki content in `api/openapi.yaml` (Q-API-260), and the route carries the
  wiki part in its descriptor; where the platform enforces the check before the handler (the dispatcher, the OpenAPI-driven authorization), the
  marker is
  what it reads, and the call in the handler stays as the second layer.
- **Virtual and remote.** The check is asked for the repository the documentation is **read from**: the remote itself for a remote repository; for a
  virtual repository, for the member the first-match plan picks among the members the caller may read (R-ANS-022). The virtual repository's own
  wiki level decides nothing (R-AUTHZ-035 rule 5). A member the caller may not read the wiki of is skipped like a member the caller may not
  read, and the member is never named. The documentation never mixes members (Q-ANS-61).
- **What the UI sees** (Q-UI-244): `metadata.docs` absent, so the Documentation and Contents tabs are not shown and not requested; a 404 or the
  refusal of an operation removes the tab without a message.
- **What a Galaxy client sees:** `ansible-galaxy` reads none of these surfaces; installs, listings and `requirements.yml` are unchanged whatever the
  wiki level is. A tool that reads `docs-blob/` gets the answer of the first row of the table.
- **Not decided here:** the levels, the settings, the defaults, the inheritance, the role of an external user, the audit of a wiki read, the caches a change
  must reach. R-AUTHZ-034 decides them and a change of its answers needs no change on this page.

Acceptance criteria:

- `TestR_ANS_037_EverySurfaceAsksTheWikiGate` fails when a handler of the table does not call `wikiReadable`.
- With a fake check that denies, each surface of the table answers as the table says (the route and the operations as the fake's refusal says, the member
  absent) **and** the version document, the version list and the archive of the same version are still served.
- With the fake denying for one of two members of a virtual repository, the documentation of the other member is served and the denied one is not named.
- The `wiki` row of R-ANS-046 (a user who reads the artifacts and not the wiki) runs against the platform's real check.

### R-ANS-038 · Tests of the documentation: unit and integration
Priority: **P1** · Covers: quader-only

- **Unit.** `docgen` (R-ANS-034): the crafted sources of its acceptance criteria and a corpus of module sources written for the tests in the shape of real
  ones (options with suboptions, choices, defaults of several types, return values with `contains`, a sidecar, the markup macros), the markup converter with a table of macros and
  hostile inputs (unbalanced macros, 10,000 nested macros, a macro in a macro, `\)` escapes) and a fuzz target for both; the tree and
  entry builders over rows; `Rewrite` of the stored document with a `<script>`; `ParseUpstreamDocs` over excerpts of the two real documents (below); the wiki gate registry (R-ANS-037). A test whose name carries
  `R_ANS_03n` proves that requirement's criterion and only that.
- **Real documents as test data.** The testdata of `galaxydoc` are cut-down excerpts of `docs-blob/` documents of the public Galaxy (a small collection
  such as `ansible.netcommon` 8.7.1, 155 KB, with its README HTML, and ten entries of `community.general` 10.0.0) and a document in the shape of the owner's
  `hans_fischer.common` 1.5.0 (32 entries, every `doc_strings` null). They hold no token and no address of a private server.
- **The stub** (`test/ansiblestub`) serves `docs-blob/` for the versions of its corpus: a collection with 8 modules (one with suboptions and a
  return value, one with `doc_strings` null), 8 filters, 16 `module_utils`, a role with a `readme_html`, a README with a script tag, and a
  collection of 600 entries for the bounds (about 4 MB, built by the corpus generator, no fixture file is binary); the control API adds the
  modes `docs_404`, `docs_500` and `docs_huge` (17 MiB) and the counters `docs-blob` per path.
- **Integration** (through the slot wrapper, one area per class): `ansiblelocal` publishes a collection built with the tar writer (modules with
  documentation, a sidecar, a role, README and `docs/`) and reads the tree, an entry, a file, the search and `docs-blob/`, the deletion of the version, the
  reindex after the rows were deleted by the test, the warnings in the import task, the wiki gate with a denying fake; `ansibleremote` fills the version document, waits for
  the job and reads the same operations from the stub's document, `fetchDocumentation: false`, the 404, 500 and huge modes, the origin check of `href`, the sanitizing of
  the stub's script tag, one stub request however many reads, and a mirror pass that queues the fetch (R-ANS-040); `ansiblevirtual` reads the winner's documentation and the first-match rule for a version in two members (R-ANS-041). The
  Sentinel areas stay with the integration builder.
- **e2e** is R-ANS-046.

Acceptance criteria: the tests above exist and pass; the coverage generator lists R-ANS-033 to R-ANS-046 as implemented only through test names that carry
the IDs (`docs/coverage/implemented.txt` is not touched by this specification).

### R-ANS-039 · Rendering and sanitizing: Markdown, HTML and the Ansible markup
Priority: **P1** · Covers: quader-only

Three kinds of text reach a browser or a client from the documentation, and each leaves Quader sanitized by the policy of the README renderer
(R-UI-008, `internal/packages/readme`: goldmark, bluemonday, the link and image rules, the `ui.readme.external_image_origins` list):

| Text | Arrives as | Rendered by | Sanitized by |
|---|---|---|---|
| A README, a file of `docs/`, a role README of a **generated** version | Markdown rows | The Host's Markdown renderer (goldmark) | The same renderer's allowlist |
| `collection_readme.html`, `documentation_files[].html`, `readme_html` of an **upstream** | HTML rows, untrusted | Not rendered | The Host's HTML sanitizer on every serving (R-ANS-035 `Rewrite`; the file operation of R-ANS-036) |
| The prose of a plugin (`description`, `notes`, option and return descriptions, `short_description`, `seealso`) | Ansible markup in the JSON | `docgen.RenderMarkup`: escape all text, then the macros | The same allowlist, in `internal/api/v1`, before the answer leaves |

- **Where it runs.** A format package may import neither the renderer nor bluemonday (R-ARCH-008, `internal/archtest`). The contract therefore
  gains a narrow Host capability, `formats.Markup` returned by `Host.Markup()`: `Markdown(src string) (html string, truncated bool)` and
  `SanitizeHTML(html string) string`, implemented by the composition root over `internal/packages/readme` (which gains `Renderer.SanitizeHTML`, the
  existing allowlist applied to HTML and nothing else), by a deterministic in-memory implementation in the conformance kit's Host, and by a Host
  that has no renderer returning errors, never the input (`NoMarkup`, as `NoVulnerabilityData`). The Ansible format stores the Host's `Markup` in its replica
  (`bind.go`, `Format.Bind`). The three management operations run in `internal/api/v1`, which holds the renderer already (`ps.Readme`) and imports `docgen`
  for `RenderMarkup`; the pure converter is in the leaf `internal/formats/ansible/docgen` so that both can call it.
- **The Ansible markup.** The converter **escapes all text first**, then recognizes `I(x)` as emphasis, `B(x)` as strong, `C(x)`, `V(x)`, `E(x)`
  and `R(text,ref)` as `code` (`R()` is shown as its text and made no link), `M(x)`, `P(x)`, `O(x)` and `RV(x)` as `code` inside a link to the
  entry, the option or the return value when the version's tree holds it and as `code` alone otherwise (R-ANS-048), `U(url)` and `L(text,url)` as a
  link when the URL is `http` or `https` and as the text otherwise, `HORIZONTALLINE` as a rule, and the backslash escapes of the markup. A macro that
  does not close, or nests deeper than 4, is text; the input of one conversion is at most 64 KiB (more is cut and the answer is marked truncated). The
  output then runs through the sanitizer so that the converter cannot be the weak point; links that leave Quader get `rel="nofollow noopener
  noreferrer"`, and a relative link is kept only when it is one of the page-relative addresses the converter builds
  ([Q-ANS-94](#q-ans-94--a-link-to-the-documentation-is-a-page-relative-address-the-server-builds-from-names-it-found)).
- **Cost.** The converter runs at every read of an entry and, as `PlainText`, for the search text of a publish, so it is linear in its input:
  one pass pairs the parentheses that are not escaped, one pass converts. 64 KiB of any shape converts in a few milliseconds (macros that
  never close took 1 s when each scanned to the end). The sanitized result is kept in the renderer's cache `readme_renderings` under the
  digest of the converted text and the name of the page-link rule with `MarkupVersion` (`SanitizeHTMLLinked`), so a repeated read pays the
  conversion alone; the sanitizing is the larger part, up to about 50 ms for 64 KiB of links.
- **reStructuredText is not rendered**, and neither does the Galaxy's importer (Client and library behaviour): a `README.rst` is no README, a `.rst`
  file below `docs/` is no file, and the page says so in a muted line when `collection_info.readme` names one (the warning `readme_not_markdown`).
- **No HTML is stored for a generated entry.** A generated row holds Markdown and structured text; HTML exists only in an answer. An upstream's HTML is stored
  as received (so the stored document is byte-identical to the upstream's, R-ANS-035) and sanitized on the way out. What the policy removes is
  missing from what is shown and from what `docs-blob/` serves, and only the stored document keeps it: an image of an origin not on
  `ui.readme.external_image_origins`, which becomes a link, `style`, and a `class` other than `language-*`.
- **The UI** binds the HTML the operations return with `[innerHTML]` and everything else as text (R-UI-008's component rules, Q-UI-242).

Acceptance criteria:

- The table of macros has one case per macro, the hostile inputs of R-ANS-038 produce text that contains no tag the allowlist does not name, and the fuzz target
  has no finding in the runs of the gate: for any input, with and without the links of a tree, the output of `RenderMarkup` followed by the sanitizer contains no
  `script`, no `on*` attribute, no URL scheme other than `http`, `https` and `mailto`, and no relative address other than those of R-ANS-048.
- A stored upstream `readme_html` with `<script>`, `<img onerror>` and `<a href="javascript:">` is served at `docs-blob/` and by the file operation without them.
- A kit Host without a renderer makes the Markdown rows of a local `docs-blob/` fail with 500 `internal`, not serve unrendered text.

### R-ANS-040 · A mirror keeps the documentation of the versions it keeps
Priority: **P1** · Covers: quader-only

A remote in mode `mirror` (R-ANS-021) with `ansible.fetchDocumentation` on queues, after the archive of each version it keeps, the documentation fetch job
of R-ANS-042 for that version; the pass does not wait for it and a job that fails does not fail the pass. The job's fetches go through the pass's
background window (`MirrorHost.Background`, the engine's throttling and window halving on a 429 or `Retry-After`, R-REPO-054), so a mirror of many
collections spaces its documentation requests with its archive requests. A version the pass drops (the retention rule of the mirror) loses its rows
once its stored document is gone too (R-ANS-043). The size of a full mirror's documentation is not measured ([H-890](#h-890--the-size-of-the-documentation-of-a-full-mirror-and-of-many-local-versions-is-not-measured)).

Acceptance criteria:

- A mirror pass over the stub with three versions queues three `ansible-docs-fill` jobs and, once they ran, the three versions have `available` documentation;
  with `fetchDocumentation: false` the stub's `docs-blob` counter is 0.
- A stub in mode `docs_500` leaves the pass completed and the versions `unavailable` with `upstream_error`; the jobs retry with the engine's backoff.

### R-ANS-041 · A virtual repository shows the winner's documentation
Priority: **P1** · Covers: quader-only

The virtual class serves `docs-blob/`, and its package screens read documentation, from the member the version document and the archive come from
(R-ANS-022, first match), through that member's class: a local member renders its rows, a remote member serves its stored document through `Rewrite`.

| A member, by tier and position | The walk of `docs-blob/` |
|---|---|
| has documentation of the version | serves it |
| holds the version and has no documentation | ends it: 404, for a later member may hold other bytes under the number |
| does not hold the version | goes on |
| is a remote whose delivery rules refuse the version (R-CUR-003) | goes on: it serves neither the version document nor the archive |
| has a wiki the caller may not read (R-ANS-037) | goes on, as past a member the caller may not read |
| is a remote whose cache the caller may not fill (R-AUTHZ-008) | the same rules over what it has stored; its upstream is not asked |

A local member holds the version when it has its row, a remote member when it answers the version document: from its stored copy while that is
fresh, else with one request to its upstream. The last member is not asked for it
([Q-ANS-5391](#q-ans-5391--the-first-member-that-holds-the-version-ends-the-walk-for-its-documentation)). The operations of R-ANS-036 take the
virtual repository in `repository`, resolve the winner by the same plan and name the **winner** in the answer only when the caller may read that
member (otherwise the virtual repository's key is named).

Acceptance criteria:

- A virtual repository over a local and a remote member serves, for a version only the remote has, the remote's documentation, and for one the local has,
  the local's, with the same document the member serves directly.
- For a version in both members the first-match member's documentation is served and no entry of the other appears; without documentation in the
  first-match member the answer is 404 (`TestR_ANS_041_TheDocumentationComesFromTheMemberTheVersionComesFrom`, unit, a case per row of the table).
- A caller who may not read the first member's repository gets the second member's documentation, and the answer does not name the first.

### R-ANS-042 · The job that fetches a remote's documentation
Priority: **P1** · Covers: quader-only

- **Kind and keys.** `ansible-docs-fill` (queue `index`, dedup `Coalesce` on the key `ansible-docs:<repoId>:<name>:<version>`, at most 5 attempts, the engine's
  backoff, a timeout of 5 minutes per attempt), registered in `internal/formatdata/ansible/jobs.go` beside `ansible-reindex`. Its handler is built by the
  composition root (`Handlers.DocsFill`) over `MirrorHost.Background(ctx, repoID)`, the form the jobs of a data port use (as the Debian format's), and calls
  `Upstream.Document(ctx, DocsDocumentPath(ns, name, version), "")`, which is the engine's metadata fetch: the fill runs `PrepareFill` and `OnFill`
  of R-ANS-035, so there is one code path for the route and the job. The credential, the egress rules and the throttle are the engine's.
- **Who queues it.** `OnFill` of a **version document** of a remote with `fetchDocumentation` on (through the data port, in the fill transaction: a
  `queued` fetch row and the job, `EnqueueDocsFill(ctx, tx, ...)`, as `Reindex` enqueues in a transaction), when the version has no `available` rows
  or the version document's digest changed, or when its fetch failed with `upstream_error` more than an hour ago; the mirror pass (R-ANS-040). Nothing else: not a UI read, not a request for the route (that one fetches
  inline).
- **A role's README** (R-ANS-056, Q-ANS-111). The same job, named by the role's package `role/<id>` and no version (the key
  `ansible-docs:<repoId>:role/<id>:`), fetches the role's content document `roles/<id>/content.json`, whose fill records the README in
  `ansible_roles`. It is queued (`EnqueueRoleReadme`) by the fill of a role archive and by a lookup's fill, for a role whose package exists and that
  has no README for its commit; a 404 records `absent`, a failure `unavailable` with the reasons above, and a role whose facts went ends the job.
- **Outcome.** `available` rows (the fill wrote them); an upstream 404 or a `href` that fails the origin check: the fetch row `none` and the job
  succeeds; `upstream_error`: the job fails and retries, and after its five attempts the row stays `unavailable` for an hour, the life of a
  `queued` or `none` row, before the next fill of the version document queues it again; `too_large`, `invalid_document`: the fetch row says so
  and the job ends permanently (a retry would repeat it). A job for a version that was deleted ends at once.
- **Metrics and audit** are R-ANS-045.

Acceptance criteria:

- Eleven concurrent version-document fills of one version queue one job (`Coalesce`), and the stub counts one `docs-blob` request in total.
- A version document refilled with a changed digest queues a new job; one refilled unchanged does not.
- With the stub in mode `docs_huge` the fetch row is `unavailable` with `too_large`, the job is not retried, and no row of the other tables exists.
- `ansibleremote` (integration, about one second): `TestR_ANS_042_AFetchThatFailedUpstreamIsQueuedAgainAfterAnHour`, an `upstream_error` two
  hours old is queued by the version document's fill and filled, one ten minutes old stays.

### R-ANS-043 · Storage and bounds of the documentation
Priority: **P1** · Covers: quader-only

- **Where it lives.** In the rows of R-ANS-033 (PostgreSQL) and, for a remote, as one stored remote document per version (the object store, as every
  document, bounded by `MaxDocumentBytes`). No blob of the documentation is written for a local version: the archive stays the one source.
- **Bounds** are those of R-ANS-031 (the documentation rows of its table), applied by the generator for a local publish and by `PrepareFill` for a remote:
  512 KiB per literal and per Markdown file, 2 MiB per source read, 1 MiB per entry, 5,000 entries, 16 MiB of rows per version, 64 files; the answer of a tree is
  at most 5,000 entries. A bound crossed drops that part, sets `truncated` and warns; it never fails a publish or a fill.
- **Eviction.** A remote's stored `docs/` document is a cache entry and is evicted like any (R-REPO-032). The rows of a version stay while its
  archive or its stored document is there, because the rows are what the screens read, and go in the transaction that removes the last of the
  two: an eviction, the mirror's retention or a person's deletion
  ([Q-ANS-5390](#q-ans-5390--a-removed-archive-takes-the-documentation-no-stored-document-stands-for)). A restore without remote caches drops
  both (R-ANS-029).
- **Per repository.** There is no total bound per repository, only per version ([H-890](#h-890--the-size-of-the-documentation-of-a-full-mirror-and-of-many-local-versions-is-not-measured)); the measured largest set of
  rows is 3.5 MB of JSON for 833 entries (community.general) and 6.5 MB for fortinet.fortios.

Acceptance criteria:

- A collection of 6,000 plugin files publishes and has 5,000 entries and `truncated`; the tree answer is under 1.5 MB.
- The stored document of a remote is evicted and the screens still show the documentation; the route fetches it again.
- An archive removed after its stored documents leaves no row of the version; removed before them it leaves the rows
  (`TestR_ANS_043_ARemovedArchiveTakesTheDocumentationOnlyOnceTheDocumentIsGone`, integration `ansibleremote`), which then go with the
  documents (`TestR_STOR_045_TheCleanupsStatementsTakeTheRowsOfWhatTheRemoteDoesNotHold`).

### R-ANS-044 · Reindex, restore and the generator version
Priority: **P1** · Covers: quader-only

The `ansible-reindex` job (R-ANS-012) gains a documentation step: for every stored archive after the checkpoint it regenerates the rows of a version that has
none, whose `generator` is below `docgen.Version`, or whose changelog row (R-ANS-053) is missing or older (the archive is read anyway). An archive that
yields no documentation records an empty set of its generator, at the publish and in the step, which reads as none and is not read again
([Q-ANS-167](#q-ans-167--an-archive-without-documentation-records-an-empty-set-that-reads-as-none)). For a remote
repository the job reads the changelog, the fragments (R-ANS-063) and the roles' argument specs (R-ANS-052) of every cached archive whose changelog row
is missing or older, from the archive in the store and without asking the upstream;
a second step reads the facts of every cached role archive (R-ANS-056) whose row is missing or older;
its other documentation is fetched by the job `ansible-docs-fill` (R-ANS-042). `RebuildRemoteDocs` of the port, which would re-derive a remote's rows from the
stored `docs-blob/` documents, is not called by the job (read on 2026-11-26). The enqueue of a restore (R-BAK-008) covers it, and the task
`describe` ([operations-and-observability.md](../operations-and-observability.md) R-OPS-019) has an Ansible Galaxy entry that queues the
job for every local and remote repository that holds a version whose changelog row, or a role version whose row of facts, is missing or older, or whose generated rows are older, than
`docgen.Version` ([Q-ANS-99](#q-ans-99--the-task-describe-queues-the-reindex-of-what-an-older-generator-made)): a worker that starts queues
that task while such a repository exists, so an upgrade that raises the generator rebuilds what was published or cached before it without an
operator's act, under the task's bounds. A step never changes stored bytes of an archive, writes rows in one
transaction per version, and leaves a version whose archive is unreadable with its old rows and a warning in the job log.

Acceptance criteria:

- Rows deleted by the test are rebuilt by the reindex of a local repository, equal to the first generation.
- A bumped `Version` rebuilds every row once; a second reindex rebuilds none.

### R-ANS-045 · Metrics and audit of the documentation
Priority: **P1** · Covers: quader-only

Metric families (R-ANS-030's rules, no label with a repository or collection name): `quader_ansible_docs_generated_total{outcome}` (`completed`, `truncated`, `refused`),
`quader_ansible_docs_fill_total{outcome}` (`available`, `none`, `upstream_error`, `too_large`, `invalid_document`; the request path's and the job
`ansible-docs-fill`'s) and `quader_ansible_docs_read_total{operation,outcome}` for the route and the three operations (`operation`: `docs_blob`,
`docs_tree`, `docs_entry`, `docs_file`; `outcome`: `ok`, `not_found`, `denied`). The families are registered once per process
(`DocsMetricsOf`), whatever roles it runs. No audit event: generation and fill are derived data, and a read is not audited unless R-AUTHZ-034 decides
that a wiki read is. The import task of a publish carries the warnings (R-ANS-034).

Acceptance criteria: each series moves in the integration test of its path and no label value is a name of the user's data;
`TestR_ANS_045_TheDocumentationFamiliesAreRegisteredOncePerRegistry` (unit): one registration for every user, the outcomes.

### R-ANS-046 · End-to-end rows per class
Priority: **P1** · Covers: quader-only

Real clients found three defects in F0 that integration missed, so the set `ansible` (kind, `make e2e`) gets a row per class, each with the real client for the
protocol and a browser journey for the screen. The source tree of the collection is written into the client pod by the test itself (`docsCollection` and
`docsModule` in `test/e2e/ansible_docs_test.go`, no directory of test data): a README, one `docs/` file and one module, `ping_host`, with full `DOCUMENTATION`
(an option with a suboption), `EXAMPLES` and `RETURN`; the collection is built with `ansible-galaxy collection build` in the client pod. A role with a README is in
the remote row, from the stub's collection (`webserver`).

| Row | What the real client does | What the browser journey checks |
|---|---|---|
| **local** | `ansible-galaxy collection publish` to a local repository; `ansible-galaxy collection install` of it; `GET docs-blob/` with the client's own token | On the package page: the Documentation tab with the tree (Documentation 2: the README and the `docs/` file; Modules 1: `ping_host`), the README first, a module page with its parameter table and example, the search narrowing the tree and keeping the counts, the Contents tab, the Import log tab with the publish |
| **remote** | `ansible-galaxy collection install` through a remote repository over the stub (the real client; the stub serves `docs-blob/`); `GET docs-blob/` of the remote | After the job ran: the same tabs from the upstream's document; the stub's README with a script tag shows without it |
| **virtual** | `ansible-galaxy collection install` through a virtual repository over the two; `GET docs-blob/` of the virtual repository | The same tabs on the virtual repository's package page, from the winner |
| **wiki** | A user who may read the artifacts and not the wiki installs the collection with the real client | The package page has no Documentation or Contents tab; `docs-blob/` answers as R-AUTHZ-034 decides |

The journeys run from the Go test like `TestE1_11Journeys`, the assertions name the R-ANS and R-UI IDs, and each row asserts the first tab's content, not only its
presence. A leg that is red is a finding, not a blocker of the release (CLAUDE.md, CI until the first stable release).

Acceptance criteria: the rows local, remote and virtual exist in `test/e2e/ansible_docs_test.go` and are registered in the set `ansible`, as is
the `wiki` row of `test/e2e/ansible_wiki_test.go`, and no row is skipped.

## Mirror discovery

What an Ansible remote in mode `mirror` discovers and stores (repositories-and-proxy.md R-REPO-050 to R-REPO-052; tests name R-REPO-051).
The engine, the bounds and the throttling are the core's; this is what the format contributes through its `MirrorLister`:

- **What the upstream offers.** A paged index of all collections (`namespace`, `name`, `highest_version`, `versions_url`) with
  `limit` at most 100 and `offset` (verified on the public Galaxy, 4,685 collections), a filter `namespace` and `deprecated`; per
  collection a paged version list; per version the document with `artifact.sha256`, `artifact.size` and `download_url`.
- **Methods** (`discover.Method`): `feed` not offered (no change feed was found); `listing` (what `auto` takes) walks the index by offset
  and returns the names the scope admits, in the index's order, in pages of the engine's limit with the cursor `{"offset": n}`; `names`
  takes literal patterns of `remote.mirror.include` as `<ns>.<name>`.
- **The plan of a name** ([Q-ANS-52](#q-ans-52--the-mirror-lists-by-offset-and-plans-from-the-version-lists-and-the-version-bounds-cut-before-documents-are-read)): the version documents of the collection through `Upstream.Document`, newest first by semver, each an item
  (`collections/<ns>/<name>/<ns>-<name>-<version>.tar.gz`) with the announced `artifact.size` and the pre-release flag; the digest
  reaches the engine through the gate of R-ANS-018 from the recorded row.
- **Moving content.** Every pass revalidates the index and the lists; new versions are planned; the archives of versions the upstream
  dropped stay (the mirror deletes nothing, R-REPO-051).
- A name filter on `deprecated: true` collections is not offered; a deprecated collection is mirrored like another.

## Test plan

| Requirements | Unit | Integration (`test/integration/…`) | e2e set |
|---|---|---|---|
| R-ANS-001 to R-ANS-005 (format, names, root, documents, download) | grammars, semver order, route table, `Classify`, renderers, the read operations over the twin; kit checks 7 and 20 | — | `ansible` |
| R-ANS-006, R-ANS-007 (credentials, permissions, errors) | the stage's scheme rule, error renderers | `ansiblelocal`: `Token`, Basic, Bearer, anonymous, the action map `TestR_AUTHZ_007_AnsibleActionMap` | `ansible` (token in `ansible.cfg`, netrc, a wrong token) |
| R-ANS-008 to R-ANS-013 (publish, tasks, inspection, storage, delete, digests) | multipart reader, manifest parser, crafted archives, both part orders, the raw body, immutability over the twin; `/files/` refused for every format | `ansiblelocal`: the task list and its failed-task event, the sweep, tombstones, reindex | `ansible` (publish with the real client) |
| R-ANS-014, R-ANS-015, R-ANS-020 (roles) | role document rewrite, host rule | `ansibleremote`: translation, archive pull, dropped versions | `ansible` (role install with netrc) |
| R-ANS-016 to R-ANS-019 (remote, hub) | discovery parse, paging cut, `Rewrite`, `PrepareFill` | `ansibleremote`: counts, digest, changed digest, FillInspector, the stub's realm | `ansible` (remote, one request per document) |
| R-ANS-021 (mirror) | plan over fixtures | `ansibleremote` and `mirror`: a pass, a bound, a rate limit | `ansible` (mirror pass) |
| R-ANS-022 to R-ANS-024 (virtual) | merge over fixtures, the handlers over a resolver (list, conflict, documents, role ids, publish and task through the target); kit check 5 | `ansiblevirtual`: the shadowing check, the partial merge, the screen's upload and a signature through the target | `ansible` (virtual) |
| R-ANS-025, R-ANS-026 (setup, screens) | templates render, kit check 8 | view API | `ansible` (rendered snippets), browser journey of the package screen |
| R-ANS-027 (import) | plan and held over the stub | `importer`: `ansible_test.go` | — |
| R-ANS-033 to R-ANS-046 (documentation) | `docgen` over crafted sources, the markup converter and its fuzz target, the tree and entry builders, `Rewrite` of the stored document, the wiki gate registry | `ansiblelocal`, `ansibleremote`, `ansiblevirtual`: generation, job, rows, tree, entry, file, search, `docs-blob/`, the denying gate | `ansible`: a built collection published, the Documentation tab on local, remote and virtual |
| R-ANS-028 to R-ANS-032 | crafted inputs (kit); the decision of a clearing's replay | Valkey stopped, journal replay of deletions and clearings, metric series | `ansible` in `scatter`; the closing run |

## Catalog coverage

Every entry of the catalog page, with what is built, what stays and what is not offered.

| Entry | Decision | Where |
|---|---|---|
| PKG-ANSIBLE-001 Three classes | Built; the federated form and its signing-key selector are not (no federation, no signing) | R-ANS-001, Q-ANS-14 |
| PKG-ANSIBLE-002 Galaxy v3 API per repository | Built: the three read operations, the discovery document, the version-list paging, the absolute addresses | R-ANS-003, R-ANS-004, R-ANS-007 |
| PKG-ANSIBLE-003 Publish with `ansible-galaxy` | Built: multipart publish, the stored import task, publish through a virtual repository | R-ANS-008, R-ANS-009, R-ANS-024 |
| PKG-ANSIBLE-004 Deploy through the UI or plain HTTP | Built as the raw-body publish and the screens' **Upload collection**, which runs the client's publish; `/files/` and the raw files' deploy dialog take nothing into a repository with a protocol of its own (R-STOR-007) | R-ANS-008, R-ANS-061, Q-ANS-34, Q-ANS-140 |
| PKG-ANSIBLE-005 Install collections | Built in all three classes | R-ANS-005, R-ANS-013 |
| PKG-ANSIBLE-006 Metadata calculation and recalculation | Built: metadata is read at publish, the reindex rebuilds it | R-ANS-010, R-ANS-012 |
| PKG-ANSIBLE-007 Legacy roles through remote repositories | Built by translation for the public Galaxy's roles; Git and URL roles, role publish and role import are not offered | R-ANS-014, R-ANS-020, Q-ANS-6 |
| PKG-ANSIBLE-008 No browsing of uncached content | Built | R-ANS-017 |
| PKG-ANSIBLE-009 Remote repositories for Galaxy | Built, with `pullThrough` and `mirror` | R-ANS-016 to R-ANS-018, R-ANS-021 |
| PKG-ANSIBLE-010 Proxy the Red Hat Automation Hub | Built last; the service was never reached | R-ANS-019, H-842 |
| PKG-ANSIBLE-011 Virtual repositories | Built | R-ANS-022, R-ANS-023 |
| PKG-ANSIBLE-012 `ansible.cfg` configuration | Built as setup snippets; the token is an environment variable, not an `ansible.cfg` line | R-ANS-025, R-ANS-006 |
| PKG-ANSIBLE-013 Credentials for role installation | Built as the netrc snippet and Basic on the role routes | R-ANS-015 |

## Changes to other pages

Each change is made by the work package that builds its mechanism, in the same change as its code,
because several blocks are held equal to the code by tests.

| Page | Change | Decision |
|---|---|---|
| [README.md](../README.md) | The row of this page and the protocol line for `/api/ansible/…` | Q-ANS-1 |
| [architecture.md](../architecture.md) | R-ARCH-008: `Route.TokenScheme`; R-ARCH-008/009: the additive remote interface of the hub exchange (decided by its package); the leaf packages of the format in the layer table | Q-ANS-4, Q-ANS-17, ADR-191 |
| [identity-and-authentication.md](../identity-and-authentication.md) | R-AUTH-001/R-AUTH-033: the scheme `Token` on a declaring route, the method label `galaxy_token` | Q-ANS-4 |
| [authorization.md](../authorization.md) | R-AUTHZ-007: the Ansible action table of R-ANS-007 and `TestR_AUTHZ_007_AnsibleActionMap` | R-ANS-007 |
| [repositories-and-proxy.md](../repositories-and-proxy.md) | R-REPO-003: the format's facts; R-REPO-016: the reindex of the format; R-REPO-024: the upstream test of an API root; R-REPO-050/052: Ansible can mirror, the default upstream | Q-ANS-11, Q-ANS-16 |
| [backup-and-restore.md](../backup-and-restore.md) | R-BAK-004: the tables; R-BAK-008: `ansible_upstream_versions`; R-BAK-024: `ansible.version.deleted` and `ansible.tombstone.cleared` | R-ANS-029 |
| [ha-and-helm.md](../ha-and-helm.md) | R-HA-054: the journal flags; the CI leg `e2e (ansible)` | R-ANS-029, R-ANS-032 |
| [api-and-ui.md](../api-and-ui.md) | The operations `listAnsibleImportTasks` and `clearAnsibleTombstone`; the `ansible-galaxy` setup templates and guide; the import tasks tab | R-ANS-025, R-ANS-026 |
| [operations-and-observability.md](../operations-and-observability.md) | The events and metrics of R-ANS-030; the job kinds `ansible-reindex`, `ansible-mirror` (the engine's) and the task `ansible-import-task-sweep` | R-ANS-030 |
| [endpoints.md](../endpoints.md) | R-EP-018: the format has no exposure adapter | Q-ANS-25 |
| [import.md](../import.md) | The Scope paragraph: Galaxy is imported (R-ANS-027), the format table | Q-ANS-21 |
| [vulnerability-scanning.md](../vulnerability-scanning.md) | The format's repositories are `not_covered` (no OSV ecosystem) | Q-ANS-15 |
| [api-and-ui.md](../api-and-ui.md) | R-API-029: a pointer to the three documentation operations of R-ANS-036 and the `metadata.docs` member; R-UI-007: the tabs of an Ansible version; R-UI-060 to R-UI-064; Q-UI-240 to Q-UI-247; Q-API-260 to Q-API-262 | R-ANS-036, Q-ANS-63 |
| [backup-and-restore.md](../backup-and-restore.md) | R-BAK-004: the documentation's tables are derived and not exported | R-ANS-029, R-ANS-044, Q-ANS-59 |
| [authorization.md](../authorization.md) | R-AUTHZ-034: the list of Ansible surfaces that are wiki content (R-ANS-037) is the format's input to the wiki check | R-ANS-037 |
| [architecture.md](../architecture.md) | R-ARCH-008: the Host method `Markup` (R-ANS-039) is added to the contract's list of Host capabilities | Q-ANS-66 |
| [operations-and-observability.md](../operations-and-observability.md) | The job kind `ansible-docs-fill` and the three series of R-ANS-045 | R-ANS-042, R-ANS-045 |
| [repositories-and-proxy.md](../repositories-and-proxy.md) | R-REPO-043: a remote document that fills derived rows (`docs/<version>.json`) | R-ANS-035 |
| [decisions.md](../../decisions.md) | ADR-191 and the table rows of Q-ANS-1 to Q-ANS-28; ADR-196 and ADR-197 (written with this specification) | Q-ANS-66, Q-ANS-69 |

## Curation of a remote

### R-ANS-047 · The upstream catalogue and the delivery rules of an Ansible Galaxy remote
Priority: **P1** · Covers: quader-only

What an Ansible Galaxy remote answers to the catalogue and the rules of [remote-curation.md](../remote-curation.md) (R-CUR-003,
R-CUR-007), from the protocol research of 2026-11-23:

| Capability | Ansible Galaxy |
|---|---|
| Search | `upstream`: `GET <api root>v3/plugin/ansible/search/collection-versions/?keywords=&is_highest=true&limit=50&offset=` (pulp_ansible and Galaxy NG; the public Galaxy ranks the namespace, the name, the tags and the description); an upstream that answers it with `404` has `search: none` for the cache period. The UI search `_ui/v1/search/` answered `500` and is not used. The hint under the search field ([Q-CUR-166](../remote-curation.md#q-cur-166--the-hint-under-the-upstream-search-is-a-code-the-screen-says-in-its-language)) is `galaxy`, and `galaxyNoSearch` while the search is off |
| Levels | `namespace` → collections: the namespaces `v3/namespaces/?limit=&offset=` (the public Galaxy counts 38,639, empty ones included) and a namespace's collections from the collection index with the filter `namespace` (the mirror's listing, R-ANS-021). A namespace whose first page lists nothing is unknown when `HEAD v3/namespaces/{name}/` answers 404; a name with a character outside `[a-z0-9_]` is not asked for, and the name with an underscore for a hyphen, the rest dropped, is suggested when the Galaxy has it (`netbox-community` → `netbox_community`, [Q-CUR-165](../remote-curation.md#q-cur-165--a-level-the-upstream-does-not-have-says-so-with-the-formats-naming-rule-and-one-suggestion-built-from-it)) |
| Lookup and versions | the collection document and its version list (`created_at`, `requires_ansible`, `marks`), read as R-ANS-017 reads them, without storing; the collection's `deprecated` and `download_count`; the tags (`metadata.tags`) and the signed state (a non-empty `signatures`) of its highest version, from that version's document, one request more. A name no collection holds is asked of the role API as `ansible-galaxy role install` asks it, and the role is answered as `role/<id>` ([Q-CUR-293](../remote-curation.md#q-cur-293--a-galaxy-role-is-found-by-its-name)) with the display name `<owner>.<name>`
  ([Q-ANS-169](#q-ans-169--the-tab-upstream-names-a-role-by-its-owner-and-name-and-the-rules-keep-its-id)), a lookup of `role/<id>` reading the role document `v1/roles/<id>/` for it; the lookup reads `ansible-galaxy` commands and the Galaxy's pages (R-CUR-029) |
| What a hit tells | a hit of the search carries the collection's tags and the Galaxy's `is_signed` of its highest version; a collection of a namespace's listing carries the Galaxy's `download_count`. The keyword search answers no download count (recorded answer of 2026-11-24, verified again 2026-11-26), so a hit of the search shows none ([Q-ANS-129](#q-ans-129--the-upstreams-tags-downloads-and-signed-state-are-optional-members-of-every-formats-catalogue)) |
| Sizes | `perVersion`: a version list carries no size; the version document does (`artifact.size`), one request per version, read when a version's row is opened |
| Documentation ([R-CUR-028](../remote-curation.md#r-cur-028--an-opened-package-of-the-tab-upstream-shows-its-documentation-and-the-facts-of-its-newest-version-read-through-and-not-stored)) | the facts of the highest version from its version document, which the lookup reads already (`metadata.license` or `license_file`, `homepage`, `repository`, `issues`, `documentation`, `dependencies`), the collection's `deprecated` as a deprecation of it; the README of that version from its `docs-blob/` (`collection_readme.html`, the HTML the Galaxy rendered, sanitized as R-ANS-039 sanitizes it), read through as the fill reads the document (the address the remote derives from the API root, R-ANS-035): one request, bounded by the docs-blob's 16 MiB. A role's README is its content document's `readme_html` (`v1/roles/<id>/content/`, R-ANS-056), one request |
| Version canon | the SemVer text as given |
| One version's download | the collection archive the version document names (R-ANS-017); a role's archive by its id |

- **Documents:** the version list served from the stored pages lists the delivered versions, `meta.count` counts them and the links are
  computed over them; the collection document's `highest_version` is the highest delivered release, a pre-release only where none is delivered (Q-ANS-158); the version document and the
  archive of a refused version answer the refusal of R-CUR-004; a collection without a delivered version answers it at its document, with the reason `outsideRange` where none of
  its versions lies in the range of its allow ([remote-curation.md](../remote-curation.md) R-CUR-026).
- **The rules** see a collection by `<ns>.<name>` and a role by the name the format gives it, as the patterns did (H-856 stands).
- **What `ansible-galaxy` shows:** the refusal's text from the error's `detail`; a version range resolves within the delivered versions.
- **The upstream's facts, named as the upstream's**: a hit and an opened collection show the tags as text,
  "Signed at the upstream" where the Galaxy says its highest version is signed (the Galaxy's word, a neutral badge, not Quader's
  verification of R-SIG-035), and "N downloads at the upstream", the Galaxy's count, named apart from Quader's own downloads of a stored
  version so that one number never stands for the other. `discover.Hit` and `discover.PackageInfo` carry them as `discover.Popularity`
  (`Keywords`, `Downloads`, `Signed`), optional for every format: a format whose upstream tells none leaves them empty, npm and NuGet fill
  them in another package ([ADR-287](../../decisions.md#adr-287--the-format-contract-gains-the-ranked-package-search-the-namespaces-of-a-formats-names-and-what-an-upstream-tells-beside-a-package)).
- No rate limit of the public Galaxy was found; Red Hat's hosted hub needs its own sign-in (not verified, H-842).

Acceptance criteria:

- Unit (kit checks 22 and 23, milliseconds): the keyword search, the namespace level and the package call against canned answers; a
  refused version is absent from the version list and `meta.count`.
- Unit (`TestR_ANS_047_TheCatalogueTellsTagsDownloadsAndSignedState`, milliseconds): a hit of the recorded search carries its tags and
  `is_signed`, a namespace's collection its `download_count`, an opened collection its count and its highest version's tags and signed state.
- Web unit: "Signed at the upstream" is a neutral badge, the count is "… downloads at the upstream", the tags are text.
- End-to-end (the leg `ansible`, about 10 s): with one version of a stub collection allowed, `ansible-galaxy collection install ns.name`
  installs it, and `ns.name:==<refused>` prints the refusal.

## The documentation as the documentation site shows it

The measure of R-ANS-048 to R-ANS-050 is the documentation site's page of a module or a plugin (docs.ansible.com, built by antsibull-docs),
not the Galaxy's own documentation tab, which shows less (no attributes, no see-also, no anchors, no plugin configuration). Pages compared on
2026-11-25: `ansible.posix.mount` (module), `ansible.posix.profile_tasks` (callback with configuration), `community.general.dig` (lookup).

### R-ANS-048 · Links and anchors in the documentation
Priority: **P1** · Covers: quader-only

- **Anchors.** Every option and every return value of an entry's page has an anchor, `parameter-<path>` or `return-<path>`, where the path joins
  the names from the top with `/` (`parameter-retry/backoff/seconds`, `return-dev/name`), as the documentation site spells them; an alias of an
  option has an anchor of its own (`parameter-name` beside `parameter-path`). The anchor is the **fragment of the page's own address**
  (`…?doc=module/mount#parameter-src`, whatever the path of the version's page is): the page opens on the entry, scrolls to the row, marks it and unfolds a folded row above
  it. A small button on each row copies the link (the page's address with the row's anchor).
- **Links in the prose.** `M(ns.coll.name)` and `P(ns.coll.name#type)` link to the entry when the name is in this collection and the version's tree
  holds it. A name of **another collection the reader may read here** (the package view's scope of the caller holds a version of it) links to
  the entry on that collection's page, `/projects/<project>/packages/ansible/<ns>.<coll>?doc=<type>/<name>`, in the project of the
  documentation's own repository when a holder is there and else in the first holder's (local, remote, virtual, each by name); that
  collection's tree is not read, so an entry its newest version does not hold opens its first page. A name of **`ansible.builtin`** links to
  the public documentation's page of the entry, `https://docs.ansible.com/projects/ansible/latest/collections/ansible/builtin/<name>_<type>.html`
  (read on 2026-12-05), with the host shown beside the link and the mark of another site, as an advisory's references show theirs (the
  owner's decision #122 of 2026-12-04). Anything else (a collection the reader may not read, a role of `ansible.builtin`, a name outside the
  grammar or longer than the 256 bytes of an entry's name, a name the tree does not hold) is code. The references of one entry look up at most 16 other collections; a reference to a further
  one is code. A Bastion's catalogue (bastion.md R-BAS-124) looks up none: the main installation's projects are no address there, so a
  reference to another collection is code on a Bastion and `ansible.builtin` still links. `O(path)` and
  `RV(path)` link to the anchor in the same entry when the entry has that option or return value (an alias counts); `O(ns.coll.name#type:path)`
  and `RV(…)` link to the anchor in the entry they name when the tree holds that entry. Whether that entry has the option is not read, which
  would cost a read of another entry per reference: a wrong path opens the entry at its top. `O(path=value)` shows `path=value` and links to `path`;
  `O(ignore:x)` is code; `O(ns.coll.role#role:entry:path)` links to `?doc=role/<role>#parameter-<entry>--<path>` when the tree holds the
  role, and `O(path)` in the prose of a role's entry point to that entry point's option (R-ANS-052). `E(x)` is code.
- **See also.** A see-also entry whose `module` (or `plugin` with `plugin_type`) names an entry of the tree carries `entry`
  (`<type>/<name>`) and links to it; one that names an entry of another collection the reader may read here, or of `ansible.builtin`, carries
  `href`, the address of the prose's link to it, and links there (the public documentation with its host beside the link).
- **In place.** A link opens the entry or the anchor in the page, without a reload, and keeps the open tab and the search; it has an address that
  opens the same in a new tab. A link to another collection's page opens that page in the app, without a reload, on its own tabs.
- **Who builds the address.** The server, from the names it found in the version's own tree, in the entry and in the package view of the
  caller, never from the text of the markup
  ([Q-ANS-94](#q-ans-94--a-link-to-the-documentation-is-a-page-relative-address-the-server-builds-from-names-it-found)): a name of the markup
  becomes part of an address only after it matched the grammar of a collection, a type and an entry. The tree is read for an entry only when its
  source names another entry (one query over the version's rows, R-ANS-036's cost); each other collection its references name costs one scope
  and one package read of the package view, once per request.

Acceptance criteria:

- `TestR_ANS_048_TheMacrosLinkOnlyToWhatTheTreeHolds` (unit): each macro with and without a target, a hostile `M(javascript:alert(1))` and an
  option name with quotes stay code; `PageLink` accepts exactly the addresses the converter makes.
- `TestR_ANS_048_AnEntryLinksToTheTreeAndToItsOwnOptions` (unit): the operation's prose holds the links, a see-also module carries its entry,
  the tree is read once and not at all for an entry without a reference.
- `TestR_ANS_048_AReferenceToAnotherCollectionLinksToItsPageOrToThePublicDocumentation` (unit, the converter and the operation): each macro of
  another collection with and without the lookup, `ansible.builtin` with its anchors, its role, hostile names and a lookup that names no project
  stay code, a see-also entry carries `href`, a Bastion's catalogue looks nothing up; the fuzz target with a lookup that admits every
  collection. The integration test of R-ANS-036 publishes a second collection and reads the links of a callback's prose.
- The web unit tests: the anchors of the rows and the aliases, the target unfolded and marked, a prose link opened in place with its fragment,
  the README keeping no `?doc=` link; a link to another collection's page opened in the app, the host of the public documentation beside its
  link once, the see-also entries of both kinds.

### R-ANS-049 · Plugin configuration and the collection behind a version number
Priority: **P1** · Covers: quader-only

- **Configuration.** The keys `ini` (`section`, `key`), `env` (`name`), `vars` (`name`), `keyword` (`name`) and `cli` (`name`, `option`,
  `switch`) of an option are kept, from the generator and from an upstream, and are shown under the option's description as
  **Configuration**: "INI entry `[section] key`", "Environment variable `NAME`", "Variable `name`", "Keyword `name`", "Command line
  `--option`", in that order. A callback, connection, inventory or lookup plugin shows how it is configured, as the documentation site does.
- **The collection of a version.** `version_added_collection` of the entry, of an option and of a return value is kept and shown as
  "added in <collection> <version>". The generator is the reader ansible-doc is for a local publish: an entry or an option of a generated
  version that names a `version_added` and no collection counts in the collection being published
  ([Q-ANS-93](#q-ans-93--an-anchor-is-parameter--or-return--and-the-path-of-names-and-a-generated-version_added-counts-in-its-own-collection)). An
  upstream's entry that names none keeps the plain number.
- A change of what the generator makes raises `docgen.Version`: the reindex rebuilds the rows of a generated version (R-ANS-044). An upstream's rows are stored as received and need no
  rebuild.

Acceptance criteria:

- `TestR_ANS_049_TheGeneratorKeepsTheConfigurationOfAnOption` (unit): the five keys with their scalar members, `version_added_collection`,
  `positional`; another key of an option is dropped.
- `TestR_ANS_049_AnOptionCarriesItsConfigurationAndTheCollectionOfItsVersion` (unit): the operation's `configuration`, the collection of a
  generated and of an upstream entry.
- `ansiblelocal` and `ansibleremote` (integration): a callback plugin's option answers its `configuration` with `ini` and `env`.

### R-ANS-050 · The page's contents, highlighted examples, and the sections of filter, test and lookup plugins
Priority: **P1** · Covers: quader-only

- **Contents.** A list of the sections the page shows (Synopsis, the parameter tables, Notes, Requirements, Attributes, See also, Examples,
  Return values, Authors) heads an entry's page when it has more than one; each is a link to the section (a fragment, `#doc-<section>`).
- **Highlighted YAML.** The examples and a sample of several lines are highlighted as YAML by a tokenizer of the web application
  (`web/src/app/shared/yaml-highlight.ts`): keys, strings, numbers, booleans and null, comments, the punctuation of lists and flow collections, the
  text of a block scalar, and Jinja expressions wherever they stand. The tokens are drawn as text; the colours are the code tokens of a snippet's
  window, each at 4.5:1 or more on its paper in both schemes. No new dependency
  ([Q-ANS-95](#q-ans-95--examples-are-highlighted-by-a-tokenizer-of-the-web-application-not-a-library)).
- **Sections of filter, test and lookup plugins.** A lookup's `_terms` is the section **Terms**, a filter's or a test's `_input` the section
  **Input**, the options named in `positional` (a list, or one string with commas) **Positional parameters**, and the other options of the three
  types **Keyword parameters**, as the documentation site groups them. Every other type keeps one **Parameters** table.

Acceptance criteria:

- The web unit tests: the tokenizer joins its tokens to the line and gives each kind; the sections of a lookup and a filter; the contents list
  names the sections the page shows; the examples' text is the source.
- The renders `ansible-doc-module`, `ansible-doc-anchor`, `ansible-doc-lookup` and `ansible-doc-callback` (light and dark, 1,440, 1,024 and
  390 px, the first three also in German).

### R-ANS-051 · Fragments of the same collection are merged
Priority: **P1** · Covers: quader-only

The generator (R-ANS-034) reads the documentation fragments of the collection being published and merges them into the entries that name
them in `extends_documentation_fragment`, as ansible-doc does (`add_fragments` and `merge_fragment` of `ansible/utils/plugin_docs.py`,
ansible-core 2.15.8, read; [Q-ANS-96](#q-ans-96--a-fragment-of-the-collection-is-merged-as-ansible-doc-merges-it-from-the-literal-of-its-class)).

- **Which fragment.** `ns.coll.name` names the attribute `DOCUMENTATION` of `class ModuleDocFragment` in `plugins/doc_fragments/name.py` of
  the archive; when no such file exists, the part after the last dot names an attribute of the file before it, upper-cased
  (`ns.coll.files.validate` is `VALIDATE` of `files.py`). The attribute is read as the literal it is, by the scanner of R-ANS-034 applied
  to the statements of the class body; an attribute built by an expression is not read. Its YAML is decoded under the same refusals.
  A private file (`_name.py`, named `ns.coll._name`) is read like any other and is no item of the version.
- **How it merges.** An option of both keeps the entry's place and the entry's members, with the members of the fragment's option it
  lacks; an option of the fragment alone is appended, in the fragment's order; attributes merge the same way; notes and see-also are
  appended; requirements become the sorted union. Several fragments merge in the order named, each once however often and in whichever
  spelling the entry names it. The search finds a merged option.
- **Bounds.** The merge stops before the fragment with which those of the entry pass 1 MiB of JSON, or those of all entries of the version
  16 MiB, the bounds of what is stored (R-ANS-031); that fragment and those after it stay listed, and one warning `docs_fragment_not_read`
  names the bound. A merge takes time in proportion to the fragments merged
  ([Q-ANS-173](#q-ans-173--a-fragment-is-merged-once-per-entry-and-a-merge-past-the-bounds-of-the-entry-or-the-version-is-not-made)).
- **What stays listed.** A fragment of `ansible.builtin` (by its full or its short name), of another collection, or one of the collection
  that cannot be read stays in `extends_documentation_fragment` of the stored entry. A read merges those of other collections (R-ANS-063);
  the rest is the list `extendsFragments` of R-ANS-036. A fragment
  of the collection that cannot be read is a warning `docs_fragment_not_read` (a missing attribute, a value that is no literal, a fragment
  with neither `options` nor `attributes`, which ansible-doc refuses too) or `docs_yaml_refused`. A fragment is no entry with
  documentation of its own; it is listed as before.
- An entry of a **remote** is the upstream's, which ansible-doc merged already.

Acceptance criteria:

- `TestR_ANS_051_AFragmentOfTheCollectionIsMergedAsAnsibleDocMergesIt` (unit): a module of the fixture `docgen/testdata/acme_tools` that
  extends two fragments of its collection (one by an attribute) and `ansible.builtin.files` has the options, notes, requirements, see-also
  and attributes that `ansible-doc --json` of ansible-core 2.15.8 made of the same files (`ansible-doc-module.json`), without the options of
  `ansible.builtin.files`, which stays listed.
- `TestR_ANS_051_AFragmentThatCannotBeReadStaysListed`, `TestR_ANS_051_APrivateFragmentIsMergedAndListedNowhere`,
  `TestR_ANS_051_OneFragmentServesManyEntries`,
  `TestR_ANS_051_AFragmentNamedAgainIsMergedOnce`, `TestR_ANS_051_FragmentsPastTheBoundOfAnEntryOrAVersionStayListed` and
  `TestR_ANS_051_ManyFragmentsOfOneEntryMergeInLinearTime` (unit).
- `ansiblelocal` (integration): the operation answers the merged option and `extendsFragments` `[ansible.builtin.files]`.
- Measured once, 2026-11-26, not a test: the generator over the 108 collections of the community package 8.7.0 merged every literal
  fragment its modules name; 96 references stayed unmerged because their attribute is computed (`amazon.aws.boto3`, `amazon.aws.tags.modules`)
  and 19 because ansible-doc cannot resolve the name either (`netapp_eseries.santricity.santricity.netapp.eseries`).

### R-ANS-052 · A role's argument specs
Priority: **P1** · Covers: quader-only

The generator reads a role's argument specs, as ansible-doc does for `-t role`
([Q-ANS-97](#q-ans-97--a-roles-entry-points-are-groups-of-its-page-with-the-tables-of-a-plugins-options)).

- **Where.** The first of `roles/<role>/meta/argument_specs.yml`, `.yaml`, `.json`, `meta/main.yml`, `.yaml`, `.json` that exists (the
  order of ansible-core's `RoleMixin`), under the key `argument_specs`; at most 512 KiB, YAML under the refusals of R-ANS-034.
- **What.** Each entry point, in the order of the file, with its `short_description`, `description`, `author`, `version_added`
  (`version_added_collection`), `notes`, `requirements`, `seealso`, `attributes` and `options`, whose nested options (written `options` in
  argument specs) become `suboptions`, so the tables of a plugin's options draw them. The role's entry is `hasDocs` true; its short
  description is `main`'s, or the first entry point's; the search finds an entry point's option. A role's README stays.
- **The entry operation** answers `entryPoints` beside `readmeHtml` (R-ANS-036). The anchor of an entry point's option is
  `parameter-<entry point>--<path>`, as the documentation site spells it; `O(x)` in an entry point's prose links to its own option, and
  `O(ns.coll.role#role:entry:path)` to that anchor on the role's page when the tree holds the role (R-ANS-048's grammar, `docgen.PageLink`).
- **The protocol document** (R-ANS-035) carries a generated role's entry points in `doc_strings.doc.entry_points`; a Galaxy's
  `doc_strings` of a role is `{}` (community.sops 2.2.1, read 2026-11-26), and a remote serves that document as it is.
- **A collection read through a remote** shows the entry points of its roles too; they are read from the cached archive, since the
  upstream's documentation has none. A role that documentation does not list gets none
  ([Q-ANS-40730](#q-ans-40730--the-argument-specs-of-a-remotes-roles-are-rows-of-their-own-joined-when-the-documentation-is-read)).
- **A role of its own**, read through a remote, has its entry points from its archive: the same files below the role's directory, read and
  shown the same way (R-ANS-056).
- **Anchors.** The specs are read under R-ANS-034's refusals with one exception: an anchor and a plain alias (an option shared between
  entry points, as `sensu.sensu_go`'s roles do) are expanded, each copy counted against the 20,000 nodes, the depth of 24 and 1 MiB of
  text, the bound of an entry, and the copies of all roles of one archive against one bound of the pass, 200,000 nodes and 10 MiB of text, so an
  alias bomb is refused and the work of a pass stays in proportion to the bytes it keeps. A tag and a merge key stay refused.
- **Specs that could not be read.** The role keeps its README and has no entry points, with a warning for who publishes; so does one whose
  first file did not fit the bytes the generator keeps, since a later file is not the one Ansible reads. The entry says it to every reader,
  in the local and the remote class and for a role of its own: `optionsRefused` is the warning's code, and the page has the sentence in the
  place of the options ([Q-ANS-55520](#q-ans-55520--a-role-whose-argument-specs-could-not-be-read-says-so-to-every-reader)). An unread
  `meta/main` counts as argument specs only where its text names them.

Acceptance criteria:

- `TestR_ANS_052_ARolesArgumentSpecsAreItsEntryPoints` (unit): the fixture's role has the entry points, descriptions and nested options
  `ansible-doc --json -t role` made (`ansible-doc-role.json`); `TestR_ANS_052_WhereARoleKeepsItsArgumentSpecs` (unit): the order of the
  files, `meta/main.yml`, refused YAML; `TestR_ANS_052_ArgumentSpecsThatShareAnOptionByAnAliasAreRead` (unit): an aliased option in two
  entry points, an alias bomb and a tag refused.
- `TestR_ANS_052_AnEntryPointsProseLinksItsOwnOptions` (unit) and `TestR_ANS_052_ARolesEntryPointsAreTablesWithAnchorsOfTheirOwn` (unit,
  the operation).
- `TestR_ANS_052_ARemotesArchiveGivesItsRolesArgumentSpecs` and `TestR_ANS_052_ARemotesRoleHasItsReadmeAndItsEntryPoints` (unit): what is read
  of a remote's archive, and the entry beside the upstream's README.
- `TestR_ANS_052_TheAliasCopiesOfAnArchivesRolesShareOneBound` and `TestR_ANS_052_ARoleWhoseFirstSpecsFileWasNotReadHasNoEntryPoints` (unit).
- `optionsRefused` of a role whose specs are no YAML: `TestR_ANS_026_ACollectionInstalledThroughARemoteIsListedAndItsDocumentationIsShown`
  (integration `ansibleremote`), `TestR_ANS_051_R_ANS_052_R_ANS_053_TheFragmentsTheEntryPointsAndTheChangelogAreServed` and, for a copy,
  `TestR_ANS_012_ACopiedVersionIsServedByTheTargetWithItsSignatureAndDocumentation` (integration `ansiblelocal`).
- `ansiblelocal` (integration): a role's two entry points and the link to an entry point's option. `ansibleremote` (integration): the tree, the
  entry and the searches of a remote's collection, whichever of the archive and the documentation came first, and nothing left after the
  version went.
- The renders `ansible-doc-role`, `ansible-doc-role-anchor` and `ansible-doc-role-remote`.

### R-ANS-053 · The changelog of a version
Priority: **P1** · Covers: quader-only

A collection's changelog is documentation that comes with the format (the owner's rule of 2026-11-25), shown as a file **Changelog** of
the tree's group Documentation ([Q-ANS-98](#q-ans-98--the-changelog-is-read-from-the-archive-into-a-table-of-its-own-and-changelogyaml-is-rendered-as-escaped-markdown)).

- **The source**, the first that is there and can be read: `changelogs/changelog.yaml` (antsibull-changelog's), rendered as Markdown as
  the collection's own antsibull-changelog writes it, the newest version first: the release summary under `prelude_section_title`, the
  categories in the order and with the titles of the `sections` of its `changelogs/config.yaml` (as a list of pairs or a mapping;
  antsibull-changelog's defaults Major Changes, Minor Changes, Breaking Changes / Porting Guide, Deprecated Features, Removed Features
  (previously deprecated), Security Fixes, Bugfixes, Known Issues where it has none), then a category it does not list by its key (which
  antsibull-changelog leaves out; Quader loses nothing), and the plugins (by type), modules and other objects (roles, playbooks) a release
  added, by their full names; `trivial_section_name` (`trivial`) is left out. At most 64 KiB of `changelogs/config.yaml` are read; one
  that cannot be read gives the defaults. Nothing is translated: the titles are in the language the collection's configuration writes
  them, the page around them in the reader's (R-UI-008); a raised `docgen.Version` renders the stored changelogs again; else `CHANGELOG.md` at the root or in `docs/`, Markdown as it
  is; else `CHANGELOG.rst` at the root or in `docs/`, shown as text and not rendered (R-ANS-039). These are the places Galaxy's importer
  looks for a changelog (`_check_collection_changelog` of galaxy-importer, read on 2026-11-26); the names are matched without regard to
  case, and of two of one kind the root's is read ([Q-ANS-144](#q-ans-144--a-changelog-in-docs-is-a-changelog-and-the-generator-version-is-4)).
  An archive with none of them is warned of at its publish (R-ANS-062). The places of `docs/` came with `docgen.Version` 4: the versions an
  older generator recorded are read again without an operator's act, by the reindex the task `describe` queues (R-ANS-044).
- **Untrusted.** An entry of changelog.yaml is escaped character by character, its reStructuredText literals become code spans and its
  `http`/`https` links links; the Markdown reaches the browser only through the README renderer and its sanitizer, the text in an escaped
  `pre` element.
- **Bounds.** At most 4 MiB of a member are read and 100,000 YAML nodes decoded, and a text with more than 200,000 YAML indicators is
  refused before its tree is built (Q-ANS-174); the stored body is at most 512 KiB, measured after what
  PostgreSQL refuses is replaced (Q-ANS-220), cut after the last whole version (or line) that fits, and `truncated` is set. A changelog.yaml beyond the read bound or refused is a warning, and the next
  source is used. A changelog is never a reason to refuse a publish. The conversion is linear in the bytes: 20,000 categories of one
  release convert in about 30 ms, one URL of 4 MiB in about 110 ms.
- **When it is read.** At a local publish (the generator) and at the fill of a remote's archive (`InspectFill`, the same pass under the
  bounds of R-ANS-031); the upstream's `docs-blob/` holds none. It is stored per version in `ansible_changelogs`, with a row of format
  `none` for an archive that has none; the reindex reads it again for a row of an older generator, for a remote from the cached archive
  (R-ANS-044).
- **Served** by the tree (`changelog`, its repository, source, format and `truncated`) and the file operation under the name `changelog`
  (`text/markdown` or `text/plain`), in every state of the documentation, since a remote's comes before or without the upstream's, and
  **announced** by `metadata.docs.changelog` of the version details in every state (R-ANS-036): a version whose documentation is
  `none` (a remote with `ansible.fetchDocumentation` off) shows its README and then its changelog on the Documentation tab (R-UI-060). The
  flag is computed at the read from `ansible_changelogs` (a primary-key read per holder until one has it), so no stored metadata and no migration carry it. It is
  wiki content (R-ANS-037): the operations it is read through are.

Acceptance criteria:

- `TestR_ANS_053_TheChangelogIsRenderedByVersionAndCategory`, `TestR_ANS_053_AChangelogIsRenderedWithTheTitlesItsConfigurationWrites`,
  `TestR_ANS_053_TheChangelogsSourcesAndBounds`, `TestR_ANS_053_AURLWithTrailingParenthesesConvertsInLinearTime`,
  `TestR_ANS_053_ACutChangelogKeepsItsValidPrefixInLinearTime`,
  `TestR_ANS_053_AChangelogReaderAloneReadsTheChangelogOfAnArchive` (unit, the generator); `TestR_ANS_053_APublishStoresTheChangelog…`,
  `TestR_ANS_053_TheFillOfARemotesArchiveReadsItsChangelog` (unit, the format); `TestR_ANS_053_AChangelogInReStructuredTextIsTextInAPreElement`
  (unit, the operation).
- `ansiblelocal` (integration): the tree's changelog, the file rendered with an entry's tag as text, and a changelog an older generator
  recorded read again by the reindex that the task `describe`, queued by a starting worker, queues. `ansibleremote` (integration): the changelog of a cached archive, the newest
  version first, read again from the cached archive after its row was lost.
- Measured once, 2026-11-26, not a test: of the 108 collections of the community package 8.7.0, 104 have a changelog (99 changelog.yaml,
  2 Markdown, 3 reStructuredText); none is cut, the largest changelog.yaml is 240 KB.
- The component test of the tab Documentation: in German, a changelog's headings stay as written beside the German page.
- The renders `ansible-doc-changelog` (a configuration's own category) and `ansible-doc-changelog-md`.

### R-ANS-060 · A collection is deprecated as a whole
Priority: **P1** · Covers: quader-only

A collection of Ansible Galaxy is deprecated as a whole, every version of it: the member `deprecated` of its collection document, which
galaxy_ng keeps per collection without a message and sets by a `PATCH` of that document (pulp_ansible `AnsibleCollectionDeprecated`,
source). The general rule is [api-and-ui.md](../api-and-ui.md) R-API-085.

- **A local repository's collection** is deprecated, its message changed and its deprecation cleared through the management operation of
  R-API-085, decided as a publish into the collection is: deploy on the collection and its ownership, the package's lock, a collection none
  of whose versions the caller may read answered as missing. A version is refused (`422`): Galaxy has no deprecation of one version. The
  row of `ansible_collection_deprecations` (migration 00137) holds who set it and an optional message, which only Quader's screens show
  ([Q-ANS-130](#q-ans-130--a-collections-deprecation-carries-a-message-for-quaders-screens-only)); the package's revision is raised, so
  the collection document's validator changes, and `package.metadata_changed` is recorded with the collection as the package, no
  version, the change `deprecate` or `undeprecate` and the message.
- **Galaxy's `PATCH`** of the collection document, `PATCH v3/collections/<ns>/<name>/` with `{"deprecated": true}` or `false`, as galaxy_ng's
  clients send it, is the same operation for a local repository: `true` deprecates and keeps the message of a collection deprecated already,
  `false` clears. The answer is `202 {"task": "<address>"}`; the change is made by then, so
  `GET v3/collections/<ns>/<name>/tasks/<id>/` answers a task whose `state` is `completed` to whoever may read the collection
  ([Q-ANS-5393](#q-ans-5393--galaxys-patch-is-answered-with-a-task-that-is-completed)).
- **Served** as `deprecated: true` in the collection document of the local repository, and of a virtual repository whose first member that
  holds the collection is deprecated ([Q-ANS-131](#q-ans-131--a-remote-takes-its-upstreams-flag-from-the-collection-document-it-fills-a-virtual-its-first-members)).
  Quader serves no search of collections (`ansible-galaxy` has no collection search); the screens' list filters by it (R-API-085).
- **A remote's collection** shows its upstream's flag: the fill of the collection document records it, and a document that says it is not
  deprecated clears it; the document a remote serves carries the upstream's flag. `ansible-galaxy collection install --no-cache` skips
  that document, so the fill of a collection archive queues the job `ansible-remote-describe` (queue `index`, coalesced per repository and
  collection, key `ansible-describe:<repository id>:<namespace>.<name>`, 5 attempts, 5 minutes): it reads the collection document through
  the remote as a background request, the stored copy while it is fresh, and records its flag
  ([Q-ANS-152](#q-ans-152--a-fill-of-a-collection-archive-queues-a-job-that-reads-the-collection-document-through-the-remote)).
  The flag goes with the last of the collection document and the collection's cached archives (R-ANS-018). A flag that changed raises the
  revision of the collection the remote holds ([bastion.md](../bastion.md) R-BAS-105).
  Galaxy's role documents carry no such member, so a role read through a remote is never marked deprecated.

| Event at a remote | What reads the collection document | What is recorded |
|---|---|---|
| A client or a mirror pass reads the collection document | the request's fill | the flag, in the fill's transaction |
| A client caches an archive (with or without `--no-cache`) | the job `ansible-remote-describe`, queued in the fill's transaction | the flag, in the job's transaction |
| An archive is fetched again after an eviction | the same job | the same |

- **What the client does**: no release of `ansible-core` (2.15 to the development branch, `lib/ansible/galaxy/` and `cli/galaxy.py`,
  source) reads the member: `ansible-galaxy collection install`, `download` and `list` install and list a deprecated collection as any
  other, without a warning. Galaxy's own pages say "This collection has been deprecated." and its search leaves deprecated collections out;
  Quader's version page says it in its banner and its lists mark it.

Acceptance criteria:

- Unit (`ansible`, milliseconds): `TestR_ANS_060_ACollectionIsDeprecatedAsAWhole`,
  `TestR_ANS_060_TheCollectionDocumentCarriesTheFlagAndAVirtualTakesItsFirstMembers`, the upstream's flag in
  `TestR_ANS_017_ACollectionDocumentMustBeThePathsCollection`, `TestR_ANS_060_AFillOfACollectionArchiveQueuesTheDescriptionOfItsCollection`
  (one job per repository and collection), `TestR_ANS_060_TheDescriptionRecordsTheFlagTheCollectionDocumentStates` (set, cleared, kept
  without a document, nothing asked for a collection not held); `TestR_ANS_060_TheDescribeJobHandsTheFormatTheUpstreamOfItsRepository`
  (data port, microseconds).
- Unit (`ansible`, milliseconds): `TestR_ANS_060_GalaxysPatchDeprecatesTheCollection` (true, true again, false, five refused bodies, a
  missing collection, the task read and another id's 404); kit check 9's change case of the `PATCH`.
- Integration (`ansiblelocal`, `TestR_ANS_060_ACollectionIsDeprecatedThroughTheManagementAPIAndServed`, about three seconds with its
  replica: the management operation, then Galaxy's `PATCH`, by a reader refused, `true` and `false`, and its task).

## Roles through a remote

### R-ANS-056 · A role read through a remote reads like a role, and `role search` passes through
Priority: **P1** · Covers: PKG-ANSIBLE-007

The owner chose on 2026-11-25 that roles are readable through a remote and published inside a collection
([Q-ANS-110](#q-ans-110--roles-are-readable-through-a-remote-and-published-inside-a-collection)). A role a remote of a Galaxy reads is shown
by its owner and name with what the Galaxy says of it, its README first, and `ansible-galaxy role search` passes through. Nothing of this
changes what a client is served (R-ANS-020).

What the role's page of the public Galaxy shows, what the client's three commands show, and what Quader shows (answers of the public
Galaxy of 2026-11-25, recorded in `internal/formats/ansible/testdata/roles/`):

| Element | The Galaxy | Quader |
|---|---|---|
| Owner and name | `username` and `name` of the role document | The display name `<owner>.<name>` of the package `role/<id>` in the list, the search (which finds the owner and name), the title, the version's page and the tab Upstream (Q-ANS-169); the page is addressed by `role/<id>` ([api-and-ui.md](../api-and-ui.md) Q-UI-1261) and says that the rules, the patterns and the grants see the role as `role/<id>`. A list by name sorts by that name, so roles stand together under `role/…`; the text filter finds one by its owner and name |
| Delivery | — | A version the remote's rules do not deliver says so at the top of its page with the reason and the way to the tab Upstream, and offers no install command ([api-and-ui.md](../api-and-ui.md) Q-UI-1260, for every format) |
| Description | `description` | The description of the package and of each version |
| Install command | `ansible-galaxy role install <owner>.<name>` | The install snippets of the client setup for the role's package: `ansible-galaxy role install <owner>.<name>,<version>` and a `requirements.yml` with `roles:` (R-API-030, [Q-ANS-114](#q-ans-114--a-roles-install-snippets-are-its-own-and-name-it-by-its-display-name)); for a role whose owner and name the remote has not read, `<owner>.<name>` stands as the reader's to fill. In a command, a name that starts with `-` leaves the example too |
| Tags | `summary_fields.tags` | The keywords of the package, shown as on every format's page |
| Repository | `github_user` and `github_repo` | The link "Source repository" (`repositoryUrl`), an `https://github.com/<user>/<repo>` address built from the two names of the facts, never an address the upstream sent; the branch as a fact. A client is served neither name (R-ANS-020) |
| Versions | the versions document (all) and `summary_fields.versions` (the newest) | The versions the remote cached, in the version switch; every version of the upstream with what the delivery rules say of it in the tab Upstream, looked up as `role/<id>` ([Q-ANS-115](#q-ans-115--a-role-is-looked-up-in-the-tab-upstream-by-the-name-the-rules-see)) |
| README | `v1/roles/<id>/content/`: `readme` (the file name) and `readme_html` (the HTML the Galaxy rendered; no Markdown is answered) | The README, the first thing of the page, the upstream's HTML sanitized on every serving (R-ANS-039) |
| Download count | `download_count` | "Downloads at the upstream", named apart from Quader's own downloads |
| Dependencies | `summary_fields.dependencies` | The dependencies, as names |
| Minimum Ansible version, platforms, licence | not in the API: the role's `meta/main.yml` holds them | Read from the archive of the version: the licence in the line of facts below the title, as every format's, the minimum Ansible version and the platforms with their releases among the package details; a fact the archive does not name has no row |
| Entry points | not in the API: the role's argument specs hold them | The tab Documentation of the version, when the archive names any: each entry point with its options in the tables of a collection's role (R-ANS-052) |
| `role info` | the lookup | Served (R-ANS-020) |
| `role search` | `v1/search/roles/` | Passed through (below) |

- **The facts.** The fill of a lookup writes, in the transaction that stores it, one row per role of the answer in `ansible_roles`: the
  upstream's id, the owner (`username`, else `summary_fields.namespace.name`), the name (both of the lookup's grammar), the description (at
  most 4,096 characters), the GitHub user, repository and branch (at most 256 bytes each, no control character), the tags and the
  dependencies (at most 64 of 64 and 129 bytes), the download count and the commit. A role the upstream sends without a usable id, owner or
  name is left out. The fill of a role's own document (Q-ANS-30180) writes the row of that role the same way. A role whose package exists gets the display name `<owner>.<name>` there and then. The facts of a role an earlier answer to
  the same lookup listed and this one does not go, or with the role's last archive when the remote holds one. The facts and the README go with
  the last of their document and the role's cached archives (R-ANS-018).
- **The package.** The fill of a role archive records the package `role/<id>` (display name `<owner>.<name>` when the facts are there,
  `role/<id>` otherwise) and the version named as the upstream names it, with the archive as its file, as a cached collection's are
  (Q-ANS-76). A version that is no semantic version sorts before the others (the order of R-ANS-002).
- **What the archive says** ([Q-ANS-19880](#q-ans-19880--what-a-roles-archive-says-of-it-is-kept-in-a-row-of-the-archive)). The check of
  a role archive (R-ANS-020) reads `galaxy_info` (`min_ansible_version`, `license`, `platforms`) of the role's `meta/main.yml` and the entry
  points of its argument specs, and the fill writes them in one row of `ansible_role_archives` that goes with the archive. The role is the
  directory with the shortest path that has one of the files of R-ANS-052 below `meta/`. The bounds:

  | What | Bound | Past it |
  |---|---|---|
  | Each file read | 512 KiB; YAML as R-ANS-052 reads it | None of the facts of that file |
  | Minimum Ansible version | 64 characters on one line | Not shown |
  | Licences | 8, each 256 characters on one line | The first 8; a longer one is left out |
  | Platforms, their releases | 64 of 64 characters, each with 32 of 32 characters | The first ones; a longer one is left out |
  | Entry points with their options | 1 MiB as stored, the bound of an entry (R-ANS-031) | No entry points, and the page says so (R-ANS-052) |

  The archive is stored and served the same whatever it names. A virtual repository's version shows what the archive of the member it is
  served from says; a Bastion's page shows what the main installation's does. The documentation operations (R-ANS-036) answer a role with entry
  points, or with argument specs that could not be read, as a version with one entry of type `role`, named by the role, and one without as a
  version without documentation. The entry points are
  wiki content (R-ANS-037).
- **The README.** The content document `roles/<id>/content.json` is a metadata document of the role's package, fetched through the engine
  from `<v1>roles/<id>/content/` by the job ansible-docs-fill (R-ANS-042) with the role's package as its name, and never served to a client.
  Its fill records the HTML (at most 512 KiB as stored, Q-ANS-220; a larger one is `unavailable` with the reason `too_large`) and the file name; a document
  without `readme_html` is a role without a README. The job is queued when a role has a page and no README for its commit: at the fill of
  an archive, and at a lookup that names another commit ([Q-ANS-111](#q-ans-111--a-roles-readme-is-fetched-by-the-documentation-job-once-per-commit-of-a-role-with-a-page)).
  The job reads the README from the document it gets, also when that is the stored one, whose fill does not run.
  `ansible.fetchDocumentation: false` fetches none. The README is wiki content, as a collection's (R-ANS-037).
- **The search.** `GET v1/search/roles/` of a remote passes the client's `autocomplete`, `tags_autocomplete`, `platforms_autocomplete` and
  `username_autocomplete` (each at most 128 characters of text) and `page` and `page_size` (1 to 1,000) to the upstream's
  `<v1>search/roles/`, through the engine's pass-through of a Volatile request (its egress rules, credential policy, fetch slots and
  circuit; an answer kept per replica for a minute, never stored; [Q-ANS-112](#q-ans-112--role-search-passes-through-and-keeps-what-the-caller-may-see));
  any other parameter is dropped and a value outside its bound is 400 in the `v1` shape without an upstream request. The answer keeps a hit
  whose package `role/<id>` the repository's patterns admit, its rules deliver and the caller may read; a hit's `url` and `related` are the
  repository's, a hit names no `download_url`, `github_user` or `github_repo` (R-ANS-020), `count` is the upstream's less the hits left out of the page (none for a page left empty, on which `ansible-galaxy` would fail),
  so a page can hold fewer hits than `page_size` while the next holds more, and the page links are the
  repository's search with the words that passed. For a caller whose read depends on the role the page is its own: `count` the hits it
  lists, `num_pages` the page asked, no `next` link (Q-ANS-168). A search with a word the remote's rules or a claim protect is not sent and finds no role ([remote-curation.md](../remote-curation.md) Q-CUR-1350). A repository that may not ask its upstream answers 503. A virtual repository answers by
  its first remote member that answers (a member without the `v1` API is passed over), with the member's id in every hit (Q-ANS-19).
- **Roles cached before.** A role whose archive was cached before the remote kept facts has no package: it appears when its archive is
  filled again, and a role whose package came without facts gets its name and README at its next lookup
  ([Q-ANS-113](#q-ans-113--a-role-cached-before-is-named-by-its-next-lookup-and-no-pass-fills-it)).
- **Publishing.** No role is published into Quader: the page of a role, the guide and the manual say that a role is published inside a
  collection's `roles/` directory (Q-ANS-110).

Acceptance criteria:

- Unit (milliseconds): the facts of the recorded lookup, the README of the recorded content, the bounds of a search's words, the
  rendering of the recorded search answer, the facts of a role's version, the queueing of a README once per commit, the role in the
  catalogue, a virtual repository's search through its first answering member, a role's install snippets; a caller whose grant names one
  role reads the API root, and a search and a lookup that list and count that role alone (`TestR_ANS_056_ACallerWhoReadsSomeRolesSearchesAndLooksUpThose`).
- Integration (`ansibleremote`, `TestR_ANS_056_RoleSearchPassesThroughWithinItsBoundsAndKeepsWhatTheRepositoryDelivers`): a caller whose
  grant names `role/16` reads the API root, a search page of two of the stub's three roles with `geerlingguy.pip` alone, `count` 1, one
  page and no `next`, a lookup of it and none of another, and the versions of role 16 and not of role 17.
- Integration `ansibleremote` (about 3 s, bytes of the stub): a role installed through a remote is listed as `geerlingguy.pip` with its
  description, its page shows its tags, repository, the upstream's download count and the name the rules see, its README is fetched once
  and served without script; a role cached without facts is named by its next lookup; `role search` passes through once per search and
  replica, refuses a page size above its bound without an upstream request, leaves out a role the rules block, whose install is refused
  with the rules' reason; `role info` names the description.
- What the archive says: `TestR_ANS_056_ARoleArchiveNamesItsFacts` and `TestR_ANS_056_ARoleArchivesFactsAreBounded` (unit, milliseconds),
  and in `ansibleremote` `TestR_ANS_056_ARolesPageShowsWhatItsArchiveNames`: the facts and the entry points on the page of a role installed
  through a remote and through a virtual repository of it, none for a role that names none, rebuilt by the reindex, gone with the archive.
- The renders `package-version-ansible-role`, `package-version-ansible-role-details`, `package-version-ansible-role-doc` and
  `package-version-ansible-role-bare`.
- End-to-end (the set `ansible`, one case, about 5 s): `ansible-galaxy role search pip` through a remote of the stub prints
  `geerlingguy.pip` and its description.

## Finding collections as on Galaxy

The owner's frame (2026-11-25): "Wir versuchen im Raum 'Ansible' die Galaxy vollständig und ebenbürdig zu ersetzen." Galaxy's own search
(`v3/plugin/ansible/search/collection-versions/`, pulp_ansible's filter) finds collections by keywords over the namespace, the name, the tags and
the description, filters by namespace, name, tags, `is_signed`, `is_deprecated`, `is_highest`, repository and dependency, and shows per hit
the namespace, the name, the version, the description, the tags, `requires_ansible`, the signed and the deprecated state and the namespace's
avatar. Requests of 2026-11-26 (three, anonymous): `keywords=docker&is_highest=true` answered 289 hits listed newest first, not by
relevance (`community.docker` is not on the first page), `namespace=community&is_signed=false&is_deprecated=false` narrowed it to 2, and
`order_by=-download_count` answered 400.

What Quader's search does of it, element by element (R-ANS-057, R-ANS-058, R-UI-220):

| Galaxy | Quader |
|---|---|
| Keywords over namespace, name, tags, description | The same four, every word a prefix of a word, the documentation search's configuration (Q-ANS-120) |
| Order: newest first (the public Galaxy, verified); `ts_rank` where the client asks for it | The best match first: the name, then the rank of namespace and name, tags, description (Q-ANS-121); the columns' sorts stay |
| Filter `namespace` | The filter `namespace`, a link on every name, and the page of the name (R-UI-220) |
| Filter `name` | The search's text matches the name; the package's page is its address |
| Filter `tags` | The filter `keyword`; every tag of a hit is a link that sets it (Q-ANS-123) |
| Filter `is_signed` | The filter `signed`: a verified signature of the latest version (Q-ANS-122), stricter than the Galaxy's "has a signature" |
| Filter `is_deprecated` | Yes: the filter Deprecated under State in the list's drawer (`deprecated=true`, R-API-085, R-ANS-060), beside `namespace` and `signed` |
| Filter `is_highest` | Every hit is a package with its latest version |
| Filter `repository_name` | The filter `repository`, and the project |
| Filter `dependency` | No search filter; a version's page lists the collections that require it under **Used by** (R-API-086) |
| Hit: namespace, name, version, description | The name with its namespace as a link, the latest version, the description |
| Hit: tags | The tags, five shown and "+N" |
| Hit: `is_signed` | The badge of a verified signature (R-SIG-035), shown only for a verified latest version |
| Hit: `is_deprecated` | Yes: the mark Deprecated beside the name, in the package list, the search's hits and the page of a name (R-API-085, R-ANS-060) |
| Hit: `requires_ansible` | Not shown in a hit; on the version's page |
| Hit: the namespace's avatar | None: a namespace is no object in Quader (R-UI-220, the owner's d2 = b) |
| — | The modules, plugins and roles of every collection's newest version (R-ANS-058, the owner's d3 = b) |

### R-ANS-057 · Collections are found by namespace, tags and description, ranked, filtered by namespace and signature
Priority: **P1** · Covers: quader-only

- **The text** of the package list and of the search's tab Packages (`GET /api/v1/packages?q=`) finds a collection when every word of the text
  (a run of letters and digits) begins a word of its namespace and name, of its tags or of its description, with the full-text configuration
  of the documentation search (`simple`, prefix words, R-ANS-036), instead of a substring of the description; a substring of the name finds it
  too, as for every format ([Q-ANS-120](#q-ans-120--a-collection-is-found-by-the-full-text-configuration-of-the-documentation-search)).
- **A role a remote read** (R-ANS-056) is found by the same rule: every word begins a word of its owner and name, of its tags or of its
  description, ranked with the same weights; a substring of its display name `<owner>.<name>` finds it too, and the relevance takes the
  better of the name and the display name. Its key `role/<id>` has no namespace, so it is in no namespace's list and its name in a list
  or a hit is one link to its page, addressed by the key.
- **The rank.** `sort=relevance` puts the best match first: a name equal to the text, then one that starts with it, then one that holds it,
  each ahead of a match elsewhere; within that the format's rank (`ts_rank` with the weights namespace and name A, tags B, description C)
  ([Q-ANS-121](#q-ans-121--the-package-list-ranks-by-the-name-first-and-by-the-formats-rank-within-it)). The package list sorts so while a text
  is searched and no column's sort was chosen; the search's tab Packages always.
- **The filter `namespace`** (with exactly one `format`): the packages of a namespace (R-UI-220). The namespace of every name in a list, a hit
  and a package's head is a link to the page of the name.
- **The filter `signed=true`**: the packages whose latest visible version carries a verified signature, the badge's rule of R-SIG-009 for
  `verified_internal` and `verified_public` ([Q-ANS-122](#q-ans-122--signed-is-a-verified-signature-of-the-latest-version)); every format.
- **A hit** shows its tags (links that filter by one, [Q-ANS-123](#q-ans-123--a-hits-tags-are-links-that-filter-by-one)) and the badge of a
  verified latest version (`signature` of `PackageSummary`, one statement per page).
- **Deprecated** (R-ANS-060, R-API-085): the filter `deprecated=true` keeps a package whose latest visible version is deprecated, a
  collection's by its deprecation as a whole; it stands in the drawer's State beside `signed`, and the statement picks the one latest
  version both filters read ([Q-ANS-124](#q-ans-124--the-filter-deprecated-is-the-deprecations-and-reads-the-same-latest-as-signed)). A hit,
  a row of the page of a name and an entry of the documentation search carry the mark Deprecated beside the collection's name.
- **The cost** (measured once on the integration stack, 2026-11-26, `TestMeasureTheSearchOfCollections`, which runs only with
  `QUADER_TEST_MEASURE_FIND` set): the find reads the matching versions through the index `ansible_collection_versions_search`
  (migration 00138; since 00172 on the stored vector `search`, built of words Quader folded, [ha-and-helm.md](../ha-and-helm.md)
  Q-HA-511) and only then joins them to the repositories asked. A word that 1 % of the
  collections hold: 0.4 ms with 1,000 collections, 2.5 ms with 10,000, 8.1 ms with 50,000 (447 ms with 50,000 before the index, when
  the statement built every version's vector); the list that asks it 24, 55 and 150 ms, of which the list itself, without a text, takes
  21, 45 and 132 ms (the list's aggregate over every visible version of the scope, R-API-029). A word that every collection holds costs in
  proportion to its matches: 14, 153 and 391 ms for the find (the rank of each match), 88, 156 and 717 ms for the list
  ([H-2157](#h-2157--a-word-that-nearly-every-row-holds-costs-the-search-in-proportion-to-its-matches)). The roles have no index: the
  statement reads the stored vector of each role of the repositories asked, of which a remote holds only those a client looked up. The
  top bar's suggestions do not run the find: their package statements read the name's indexes, whose words hold a role's display name
  (R-API-064, migration 00172).

Acceptance criteria:

- `TestR_ANS_057_CollectionsAreFoundAsOnGalaxy` (integration `ansiblelocal`, about 2 s): the namespace filter, a name before a description, a
  prefix of a word of the description, a tag, the first page by relevance, the badge and the filter of a verified version.
- `TestR_ANS_057_TheTwinFindsAsTheStatement` (unit): the in-memory port finds by the same rule over the repositories a host binds, so kit
  check 15 searches Ansible's description search for real (ranks in the order of the weights, not `ts_rank`'s values).
- The web unit tests: the list sends `namespace` and `signed`, sorts by relevance while a text is searched, a row's namespace and tags are links.

### R-ANS-058 · The documentation is searched across collections
Priority: **P1** · Covers: quader-only

The owner's decision of 2026-11-25 ([Q-ANS-125](#q-ans-125--the-documentation-is-searchable-across-the-newest-version-of-every-collection)).

- **What is found.** The modules, the plugins of every type and the roles of the **newest version** of every collection the reader may read,
  per repository: the version the package's page opens on (R-UI-218), the highest release, else the highest pre-release. An entry is found when
  every word of the text (a run of letters and digits) begins a word of its name, its short description, its options or its return values
  (the search vector of R-ANS-036, read through its index); a name that only holds the text inside a word is not found
  ([Q-ANS-127](#q-ans-127--the-search-starts-at-the-index-of-the-entries-no-new-storage)), and the name ranks the hits. Last come the entries whose
  name holds, as a whole word, a word like a one-word text of 4 characters or more: `contaner` and `cotnainer` find `container_info` ([Q-ANS-20240](#q-ans-20240--the-documentations-similar-names-come-from-the-vocabulary-which-its-writer-fills)).
- **The wiki gate** holds per repository and version (R-ANS-037, R-AUTHZ-034): a collection whose documentation the reader may not read is
  left out before any entry is read, so its entries are no hit and are counted nowhere
  ([Q-ANS-126](#q-ans-126--the-wiki-gate-is-decided-per-version-before-an-entry-is-read)).
- **At a Bastion** ([bastion.md](../bastion.md) R-BAS-125): the same rule over the trees of the
  public packages' newest versions in the Bastion's catalogue, at `/ui/data/v1/search/documentation` in this operation's shape, while the
  Bastion's switch `docs` is on; links and anchors (R-ANS-048) are those of the catalogue's documents.
- **Where.** `GET /api/v1/search/documentation?q=` (a list of R-API-010), the kind `documentation` of the suggestions (R-API-060), the group
  **Documentation** of the top bar's list and the tab **Documentation** of the results page (R-UI-097, R-UI-098). The search never leads into
  the admin area (R-UI-099).
- **A hit** is the entry: its type, its name, its short description, the collection and the version, and where it is (`<project>/<repository>`, R-UI-098). It
  opens the entry's page, the package's own address with `?doc=<type>/<name>` (R-ANS-049), which shows the newest version
  ([Q-ANS-128](#q-ans-128--a-hit-opens-the-entry-in-the-newest-version-and-the-name-ranks-first)). The hit of a collection that is
  deprecated in its repository (R-ANS-060) carries its `deprecation`, and the mark Deprecated stands beside the collection's name, read in
  the statement of the entries (no statement more). A role in a collection is one entry, found by the words of its entry points too; it
  opens the role's page, its entry points and then its README (R-ANS-052). The changelog (R-ANS-053) is no entry and no hit.
- **The order**: a name equal to the text, starting with it, holding it, then a match of the words elsewhere, then the similar names, the most similar word first; within
  that by the entry's name, the collection and the repository.
- **The cost** ([Q-ANS-127](#q-ans-127--the-search-starts-at-the-index-of-the-entries-no-new-storage)): it starts at the index. One
  statement finds the versions with a matching entry through `ansible_doc_entries_search` (`AnsibleDocsCandidates`), one the newest
  version of each of their collections, each package row by its key (`PackageViewLatestOfPackages`), and one the entries of the newest
  versions among them whose wiki the reader may read (`AnsibleDocsSearch`), besides the read scope and the withheld versions; a
  collection without a match costs nothing, and no new storage. More than 20,000 versions with a match are too broad: the list answers
  `400`, the suggestions none with `more`. Measured once (2026-11-26, `TestMeasureTheSearchOfCollections`): with 200,000 entries of 2,000
  collections among 50,000, a word of 200 entries in 20 collections takes 4.5 ms for the candidates (bitmap scan of the index) and 22 ms
  for the list, 31 to 44 ms for the suggestions of `do`, `doc` and `docker`; a word of every entry takes 31 ms for the candidates and
  350 to 370 ms for the suggestions ([H-2157](#h-2157--a-word-that-nearly-every-row-holds-costs-the-search-in-proportion-to-its-matches)).
  Before this design the search read the newest version of all 50,000 collections and every entry of the 2,000 with documentation: 770 ms.
  The statement budget's test holds the count: the same statements with 10 and with 10,000 entries. A page with room left reads the
  similar words and, when there are any, the same statements once more for them.

Acceptance criteria:

- `TestR_ANS_058_TheDocumentationIsSearchedAcrossCollections` (integration `ansiblelocal`, about 1 s): the newest version's module by name
  first, an older version's entries no hit, a second page by the cursor, the suggestions, and a reader of the artifacts without the wiki
  finding nothing.
- `TestR_ANS_058_TheDocumentationSearchCostsAFixedNumberOfStatements` (integration `querybudget`, about 2 s): the same statements with 10 and
  10,000 entries.
- The web unit tests: the tab Documentation, its hit's address with `?doc=`, the group of the suggestions.

## Publishing from the screen

### R-ANS-061 · A collection archive is published on a repository's screen
Priority: **P1** · Covers: PKG-ANSIBLE-004

On Galaxy and on a private hub a person uploads a collection's archive on a namespace's page and watches its import; in Quader the same is done
on the repository's page, by the client's own publish (the owner, 2026-11-25: "die Galaxy vollständig und ebenbürdig zu ersetzen").

- **The road** ([Q-ANS-140](#q-ans-140--the-screens-publish-sends-the-archive-to-the-clients-publish-route-with-a-token-the-management-api-issues)). The publish is the client's own route (R-ANS-008), served by the role `packages`, which
  makes the shadowing probes of a first version that the role `api` may not make (R-ARCH-001,
  [architecture.md](../architecture.md) Q-ARCH-294, Q-ARCH-301). The browser's session lives on the role `api`, and the protocol paths ignore
  a session cookie for a write. So the dialog takes three steps:
  1. `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/upload-tokens` (`createUploadToken`, the operation of every format whose
     packages are uploaded on the screen, [nuget.md](nuget.md) Q-NUGET-162; `deploy` on the
     repository) issues a personal access token of the caller, for five minutes, whose scope is `read` and `deploy` on this repository and,
     for a virtual repository, on its deployment target, and nothing else. Only a browser's session is answered, with its CSRF token like
     every management write: a caller with a token is refused `403`, so that a client publishes with its own token and a token never mints
     the next one. It answers the token's id, the token, its expiry and `publishPath`, the client's publish route of the repository. The
     token is an ordinary token: `token.created` is its audit event and it is in the caller's list of tokens (created via `upload`, named
     **Upload from the screen**); the dialog revokes it (`DELETE /api/v1/tokens/{id}`) once the publish answered, failed or was cancelled, so five minutes is its longest life and
     not its usual one. The token lives in the dialog's call only: it is never shown, written to the console, the address or the browser's
     storage, or put into a command (Q-UI-1336), and the error notice's report holds no request header.
  2. The archive goes as the raw body (`application/gzip`) to `publishPath` with `Authorization: Bearer <token>`; the answer, the address
     of the task, never echoes the token. Every check of
     `ansible-galaxy collection publish` applies, the coarse `deploy`, the read-only maintenance mode, the repository's state and format, the
     deployment target of a virtual repository (R-ANS-024), the name and the version of `MANIFEST.json` (never the file's name,
     [Q-ANS-142](#q-ans-142--the-name-and-the-version-come-from-the-manifest-and-the-file-name-is-not-compared)), `deploy` on that collection, the
     ownership of its namespace, the shadowing check with its probes, immutability and tombstones, and the size bounds
     (`ansible.max_archive_bytes`, the repository's and the system's upload limit; a declared length above them is refused before the body is
     read). The event `package.published` names the caller and the upload token.
  3. `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/imports/{taskId}` (`getAnsibleImportTask`, `read`; a virtual
     repository reads its deployment target's) reads the task the publish answered: `completed` with its messages (the warnings of R-ANS-062
     among them), or `failed` with the reason an archive that is no collection archive was refused for
     ([Q-ANS-141](#q-ans-141--the-dialog-reads-the-task-through-the-management-api-and-reads-a-galaxy-refusal-as-a-problem)).
- **Refusals.** A publish refused before the archive was read answers in the Galaxy error shape; the dialog reads its first error as the problem
  of the management API's code (`version_exists` is `ansible_version_exists`) and keeps every other fact of the answer. A remote repository, a
  virtual repository without a deployment target and a repository of another format issue no token (`422 not_applicable`, `405
  no_deploy_target` for a virtual repository without a target); the local administrator holds no token.
- **An installation with split roles** (the chart: the management API on `api`, the protocols on `packages`): step 1 and step 3 reach `api`,
  step 2 reaches `packages` through the edge's path rules, all on the origin of the page. A single replica of the role `web` or `all` serves
  the three. The UI of an endpoint whose surface holds no `packages` family has no publish route on its origin: its pages offer no upload
  and name the host that takes the publish
  ([Q-EP-25990](../endpoints.md#q-ep-25990--an-upload-is-offered-only-on-a-host-that-takes-it-and-the-page-names-the-host-that-does)).
- **The act.** **Upload collection** stands in the toolbar of the collections of a local repository and of a virtual one, where a generic
  repository's folder has **Upload files**, for a caller the page's batched check allows `deploy` there; a reader, a remote repository, a
  disabled one and a system one show none ([Q-UI-1320](../api-and-ui.md#q-ui-1320--upload-collection-stands-in-the-toolbar-of-the-collections-where-upload-files-stands)).
  The line of a role's page that says a role is published inside a collection (R-ANS-056) offers it too, with the project's Ansible Galaxy
  repositories the reader may publish into to choose from ([Q-UI-1323](../api-and-ui.md#q-ui-1323--a-roles-page-offers-upload-collection-with-the-projects-repositories-the-reader-may-publish-into)),
  and so does the head of an Ansible namespace's page (R-UI-220), with the repositories of its scope, the project or every project, the reader
  may publish into ([Q-UI-1324](../api-and-ui.md#q-ui-1324--an-ansible-namespaces-page-offers-upload-collection-in-its-head)).
- **The dialog** (`web/src/app/features/repositories/content/ansible-upload-dialog.ts`, [Q-UI-1321](../api-and-ui.md#q-ui-1321--upload-collection-is-one-file-the-repository-and-the-import-log-and-reads-nothing-again)):
  the repository it goes into (named, or a choice when it was opened with several), one archive chosen with a button or dropped, shown by its name
  and size, and **Upload**; nothing else in the first view. While the bytes go the button spins and a bar shows them; once they are sent the
  dialog says that Quader reads the archive. The answer's task is shown as the tab Import log shows a task (its state, its time, a failed task's
  reason and code, its messages with their levels), and a completed one leads to the version's page with **Open version**
  ([Q-UI-1322](../api-and-ui.md#q-ui-1322--a-completed-upload-shows-its-import-log-and-leads-to-the-versions-page-on-a-press)). A refusal is the
  shared error notice with every fact of the answer (R-UI-216), and the file stays chosen. The task is final when the publish answers
  (Q-ANS-8), so the dialog reads it once and not again.
- **Untrusted.** The browser reads nothing of the archive but its name and size; the server decides everything (R-ANS-010, R-ANS-031).
- **A repository whose signature gate is on** ([signatures.md](../signatures.md) R-SIG-061, [Q-ANS-145](#q-ans-145--a-gated-repository-takes-a-signature-on-the-screen-at-the-upload-and-at-the-versions-page)): the gate acts at
  download and never refuses an upload (Q-SIG-79), so the version is stored either way. Only there the dialog shows **Signature (optional)**, one
  detached armored signature file of `MANIFEST.json`, which it posts with the operation of R-SIG-031 once the import completed, through the
  repository it published to (a virtual one stores it in its deployment target); while none is chosen it says "This repository serves only
  artifacts with a verified signature: without one, the version is refused to readers until a signature is added." A refused signature leaves
  the version published and shows the notice. Every other repository's dialog is unchanged. A version refused for want of a signature offers
  **Add signature** on its page, also at a virtual repository's gate ([signatures.md](../signatures.md) R-SIG-074). The client's publish
  carries none (`ansible-galaxy collection publish` has no option for one).

Galaxy's upload and import log, element by element, and what Quader shows of each:

| Galaxy (ansible-hub-ui, read on 2026-11-26) | Quader |
|---|---|
| **Upload collection** on a namespace's page, for a holder of `upload_to_namespace`; **Upload new version** on a collection's page | **Upload collection** on the repository's page, a namespace's page (R-UI-220) and a role's page, for a holder of `deploy` on a repository; the namespace is no object of its own (R-ANS-008), so the right is the repository's |
| The title "New collection" or "New version of `<ns>.<name>`" | "Upload collection" |
| A file field "Select file", one file | One file, chosen with **Choose file** or dropped |
| Checks in the browser: the file's type, its name `namespace-name-version`, its namespace against the page's, with "Upload anyway?" | None: the server reads the identity from `MANIFEST.json` (Q-ANS-142) |
| A repository selector (staging or all repositories, "not filtered by permissions") | The repository named, or a choice among those the reader may publish into |
| A bar of the bytes sent; a spinner in the file field | The bar, and the spinning **Upload** |
| Cancel of a running upload | **Cancel upload** |
| An error of the upload: the answer's `detail`, `title` or code, or "API error. Status code: …" | The error notice: the sentence in the reader's language, status, call, time, request ID and the server's text (R-UI-216) |
| After the upload: the page My imports with the import console | The task in the dialog, then **Open version** |
| The console's Status (waiting, running, completed, failed) | The state's badge, completed or failed: the task is final when it is answered (Q-ANS-8) |
| Approval status (waiting for approval, approved, rejected) | None: a publish is visible at once (the owner's d5 = a) |
| Version | The collection, its name and version, in the sentence above the log |
| Error message: the code, the description and a traceback | The reason and the code; Quader keeps no traceback |
| The messages, coloured by level | The messages with their levels, a warning's and an error's in their colour |
| "Done" or "Failed" at the end | The sentence "The collection is published" or "The archive was not published" |
| Follow logs, scroll to end | Not needed: the log is complete when it is shown |
| The messages of ansible-doc and ansible-lint | None: Quader runs no program over an archive (R-ANS-034); its own checks and R-ANS-062's warnings |

Acceptance criteria:

- `TestR_ANS_061_TheScreensPublishRunsOnTheRolesTheChartRuns` (integration `ansiblelocal`, about 3 s with the stack's start, archives under
  a kilobyte; a replica of the role `api` and one of the role `packages`, the guard of the split roles): the token is issued to the session on
  `api`, a personal access token of five minutes created via `upload`, without a description (Q-UI-1653), whose scope names the
  repository only, answered with `no-store`; the publish with it on `packages` stores the version and does not echo it, its task with R-ANS-062's warning is read on `api`, and the event
  names the caller and the upload token; the token publishes into no other repository (`403`), reads none (`404`), mints no personal token
  (`403`) and no next upload token (`403`), and once revoked is refused (`401`); a client's token gets no upload token; an archive that is
  no collection is a failed task; a reader and a generic repository get no token; `packages` serves no management operation.
- The guards the upload shares with every session write and protocol route, each proven once for all of them
  ([docs/security/ansible.md](../../security/ansible.md#what-the-management-api-adds)): the CSRF refusal (`TestR_AUTH_012_CSRF`, unit, and
  integration `login`), the cookie on the Galaxy publish route (`internal/auth/apikey_test.go`, unit, and
  `TestR_EP_010_PackagesIgnoresASessionCookie`, integration `roles`), `ansible.max_archive_bytes`
  (`TestR_ANS_008_TheArchiveLimitCountsTheDecodedBytesOfABase64Part`, unit) and the read-only mode (R-OPS-024, integration `api`).
- `TestR_ANS_061_TheScreensUploadLandsInALocalRepositoryOrAVirtualOnesDeploymentTarget` (unit, `internal/api/v1/upload_tokens_api_test.go`,
  milliseconds): the token of a virtual repository is held by its deployment target and its scope names both, a local repository's names
  itself; a virtual repository without a target answers `405 no_deploy_target`, a remote and a generic repository `422 not_applicable`. The
  publish with the token is the local case above; the task read through the virtual repository is
  `TestR_ANS_009_TheImportTasksOfADeploymentTargetNeedReadOnTheTarget` (unit); the refusal `shadows_remote_package` without manage is
  `TestR_ANS_024_AFirstPublishOfANameARemoteMemberServesIsRefusedWithoutManage` (integration `ansiblevirtual`).
- The client of the three steps and the reading of a Galaxy refusal (`ansible-api.spec.ts`, unit, milliseconds).
- The dialog's unit tests (`ansible-upload-dialog.spec.ts`; of a gated repository: the field only with the gate on, its sentence, the
  signature posted after a completed import to the repository or a virtual one's deployment target, a refused signature beside a published
  version), the act on the repository's page (`repository-content.spec.ts`) and on a role's
  page (`ansible-role.spec.ts`); the dialog's states without a stack (`ansible-upload.states.spec.ts`, `make ui-states`).

### R-ANS-062 · The import warns of a missing changelog, README, requires_ansible and licence
Priority: **P1** · Covers: quader-only

The import task of a publish (R-ANS-009), by the client, the scripted raw body or the screens (R-ANS-061), carries a message of level
`WARNING` for each of the following that the archive lacks, after the reader's own warnings and before the generator's (R-ANS-034). A
publish is never refused for any of them ([Q-ANS-143](#q-ans-143--the-import-warns-of-what-galaxys-importer-checks-without-running-a-program-and-refuses-nothing-for-it)).

| What is missing | The message | Galaxy's importer (galaxy-importer, read on 2026-11-26) |
|---|---|---|
| A changelog in a place of R-ANS-053 (`changelogs/changelog.yaml` or `.yml`, `CHANGELOG.md` or `CHANGELOG.rst` at the root or in `docs/`) | `No changelog found: the collection has none of changelogs/changelog.yaml, CHANGELOG.md or CHANGELOG.rst, at its root or in docs/.` | Warns, `No changelog found. …` (`check_changelog`) |
| The README `collection_info.readme` names | `No README found: collection_info.readme names no file of the archive.` | Refuses, `No collection readme found`, where it runs ansible-doc |
| `meta/runtime.yml` | `meta/runtime.yml is missing, so requires_ansible is not set: no client can tell which versions of Ansible the collection supports.` | Refuses: `requires_ansible` is mandatory |
| `requires_ansible` in a `meta/runtime.yml` that was read | `meta/runtime.yml sets no requires_ansible: no client can tell which versions of Ansible the collection supports.` | Refuses, as above |
| A licence: no `license` entry that is not blank and no `license_file` | `No licence named: collection_info has neither license nor license_file.` | Refuses: one of the two is required |

- **The changelog is found by the documentation generator's finder** (`docgen.ChangelogReader`, R-ANS-053), which tells an archive without a
  changelog member from one whose changelog could not be read: the second has the generator's warning of why (`docs_changelog_not_read`,
  `docs_changelog_too_large`, `docs_yaml_refused`), not this one.
- **A `meta/runtime.yml` that cannot be read** keeps the reader's warning (`…; requires_ansible is left empty`, R-ANS-010) and gets neither
  message of `requires_ansible`.
- **What Quader does not check**, because it would run a program over an untrusted archive (R-ANS-034, Q-ANS-58) or is more than a line:
  ansible-lint and ansible-doc, whether a `license` entry is an SPDX identifier, the sanity-test ignore files below `tests/sanity/`, the
  dependency files `meta/execution-environment.yml` names ([H-2183](#h-2183--the-import-does-not-check-a-licence-against-spdx-the-sanity-ignore-files-or-the-execution-environments-files)).
- A repeat of the identical bytes (R-ANS-008 step 4) is answered by a task of its own with its one message, without these warnings.

Acceptance criteria:

- `TestR_ANS_062_TheImportWarnsOfAMissingChangelogReadmeRequiresAnsibleAndLicence` (unit, the format against its in-memory port, a few
  milliseconds, five archives under a kilobyte): a complete archive has none of the warnings; one without the four has the four in this
  order; a changelog in `docs/` and a `license_file` count; a `meta/runtime.yml` without the key has its own message; an unreadable one has
  the reader's warning alone.
- `TestR_ANS_062_AChangelogInDocsIsReadAfterTheRootsAndEveryKindCountsAsOne` (unit, the generator, microseconds).
- `ansiblelocal` (integration): the task the screens' publish answers carries `No changelog found` for an archive without a changelog
  (in `TestR_ANS_061_…`).

### R-ANS-063 · An entry takes over the fragments of other collections
Priority: **P1** · Covers: quader-only

A generated entry (R-ANS-034) that names a documentation fragment of another collection shows the fragment's options, attributes, notes,
requirements and see-also entries when the installation holds that collection and the reader may read it there
([Q-ANS-9940](#q-ans-9940--an-entry-takes-over-the-fragments-of-other-collections-when-it-is-read-from-any-repository-its-reader-may-read)).
The rows keep the names; each read merges, so nothing of another collection is stored with an entry.

| Question | Rule |
|---|---|
| Which repositories | Every Ansible repository of the installation that holds an **archive** of the collection, a remote's cached one included. Nothing is fetched. Looked in, in this order: the repository of the documentation; the other members of the virtual repositories the reader gets the version through; the project's others; every other |
| Which version | In the nearest of them, the highest version the declared dependency on the collection admits (`version.RequirementHolds`, as ansible-galaxy resolves); without a dependency, or with one ansible-galaxy cannot read, the highest. A release goes before a pre-release; with a dependency a pre-release counts only when it is pinned |
| Who | The caller of the read: `read` and the wiki check (R-ANS-037) for that collection in that repository, and a version that is not withheld from them. Anybody else sees the name in `extendsFragments`, and no word of the repository |
| How it merges | As a fragment of the collection's own (R-ANS-051), after them, in the order named, each once. A `version_added` of the fragment counts in the fragment's collection |
| What is shown | `mergedFragments` of the entry operation: the name, the collection, the version and the repository each was taken from. The page says "Parts of this page come from other collections" with a link to each. `extendsFragments` keeps the rest |
| A later upload, a replaced or a deleted version | Shows at the next read |
| `ansible.builtin`, `ansible.legacy`, a short name | Never looked up, and no text of them is part of Quader: they stay in `extendsFragments` |
| The bounds | R-ANS-031. A fragment past a bound stays listed |

- **`docs-blob/`** (R-ANS-035) answers for its address: it merges what the same repository holds, a virtual one what an install of the other
  collection through it takes (its claims, pin rules, patterns and the members' delivery rules apply). The validator covers the merged text.
- **Not merged:** an entry of a remote (its upstream merged it) and the pages of a Bastion's catalogue, which are renewed by the rows of the
  version alone ([bastion.md](../bastion.md) R-BAS-124); there the names stay listed.
- **The search** (R-ANS-036, R-ANS-058) finds the options of the collection's own fragments, not those of another collection.
- **What is kept.** `ansible_doc_fragments`: one row per collection version, fragment and attribute that can be read, written with the changelog
  at a publish, a copy and the fill of a remote's archive, read again by the reindex for a row of an older generator (R-ANS-044), and gone with
  the version.

Acceptance criteria:

- `TestR_ANS_063_AModuleTakesTheOptionsOfAFragmentOfAnotherCollectionOver` (integration `ansiblelocal`): a reader of both repositories gets the
  option from the newest version the dependency admits, with its provenance; a reader of the module's repository alone gets the name and
  nothing of the other repository; the own repository goes first; a later upload and a deletion show at the next read; `docs-blob/` merges
  what its repository holds, under another validator.
- `TestR_ANS_063_…` of `docgen` (unit): the merge, the provenance, the names never looked up, the bounds, the order of versions and
  repositories, what an archive gives. `TestR_ANS_063_DocsBlobTakesFragmentsOfWhatTheSameAddressServes` (unit, the format): the members, the
  claim, the closed wiki, the delivery rules, the withheld number. `TestR_ANS_063_TheNearestRepositoriesAreLookedInFirst` (unit, the API).
- `ansibleremote` (integration): the cached archive's fragments are kept, and read again by the reindex.
- Measured once, 2026-12-26, not a test: of 13 collections of the public Galaxy (8,497 pages with documentation, 8,791 fragments taken over), every
  page that took its own collection's fragments over by this path, as if they were another's, equalled the page the generator merged. A page
  took at most 2.3 ms; the largest set of fragments (`community.general` 14.1.0) is 53 rows of 47 KB.

## Used by

"Used by" of a version's page ([api-and-ui.md](../api-and-ui.md) R-API-086, Q-API-490, [ADR-333](../../decisions.md#adr-333--the-format-contract-gains-how-a-formats-client-reads-a-dependencys-range)) holds each dependent's requirement against the version as ansible-galaxy does when it resolves
(`version.RequirementHolds` of [requirement.go](../../../internal/formats/ansible/version/requirement.go)): `meets_requirements`, the
requirements joined by `,` and read in order, each an operator (`==`, `=`, `!=`, `>=`, `>`, `<=`, `<`) or none (`==`) and a version read
loosely (`1.0` is 1.0.0, a fourth number dropped), `*` every version; and the resolver's rule that a pre-release holds only a requirement
pinning exactly it. Nothing is trimmed: `>= 1.0` and an empty requirement, which ansible-galaxy fails on, are **range not read**. Every
case of the table test was answered by ansible-core 2.21.6 itself.

## Cleanup rules

A cleanup rule ([storage.md](../storage.md) R-STOR-038, [ADR-331](../../decisions.md#adr-331--the-format-contract-gains-the-version-line-and-the-protections-of-the-cleanup-rules)) reads a collection's version line as SemVer: major, minor and patch, one line, a pre-release in its
release's numbers (`VersionLine` of [cleanup.go](../../../internal/formats/ansible/cleanup.go)). Ansible protects no version of its own.
A rule removes the version's archive, which deletes the version with its tombstone as a person's delete does.

## Deferred

| Catalog ID or topic | Priority | Note |
|---|---|---|
| Deletion by the Galaxy API (`DELETE` of a collection or a version), namespaces (`v3/namespaces/`), collection deprecation, `move`/`copy` between repositories of the Galaxy API | P2 | `ansible-galaxy` does not call them; deletion is the management API's |
| Signing with Quader-held keys | P2 | Quader does not sign local collections ([signatures.md](../signatures.md) Q-SIG-68); uploaded signatures and the verification of a remote's signatures are built ([signatures.md](../signatures.md) R-SIG-031), and only the gate of stage 3 refuses by them (H-839) |
| Vulnerability evaluation of collections | P2 | H-841; needs an advisory source |
| Exposure rules for the format | P2 | Q-ANS-25; the Bastion: *superseded on 2026-11-22*, [bastion.md](../bastion.md#r-bas-050--every-formats-read-paths-at-the-bastions-host) R-BAS-050 (MVP; built) |
| Git and URL roles through a proxy; role publish | P2 | Not offered by design (R-ANS-014); the owner's choice of 2026-11-25 ([Q-ANS-110](#q-ans-110--roles-are-readable-through-a-remote-and-published-inside-a-collection)) |
| Automation Hub certified content beyond the token exchange (per-repository `content/<repo>/` paths, approval workflows) | P2 | Only the hub as an upstream is specified |
| Search over collections (`v3/plugin/…/search`, `ansible-galaxy collection list --remote`) | P2 | The client's `search` is for roles and uses `v1/search/roles`, which a remote passes through (R-ANS-056); collections are found on the screens (the tab Upstream, R-ANS-047) |
| The federated repository form | P2 | No federation exists |

## Security notes

- **A token never reaches a URL, a log or a snippet.** The scheme `Token` is read only on the routes that declare it, with the checks of
  a Bearer token; the setup uses an environment variable; the netrc line is the one place a token is written, by the user, with mode 600
  (R-ANS-006, R-ANS-015, R-ANS-025).
- **An archive is untrusted until it is inspected.** Publish and fill read it as a bounded stream, refuse links, traversal and
  inconsistent manifests, and never extract it to disk (R-ANS-010, R-ANS-031).
- **A published version cannot change, and a deleted one cannot come back with other bytes.** Immutability, tombstones and their
  journaled replay (R-ANS-008, R-ANS-012, R-ANS-029).
- **The digest is always checked.** A remote compares the SHA-256 its document announces with the bytes it fetched whatever the
  policy says, keeps the first digest it recorded for a version and writes an event when the upstream changes it (R-ANS-018).
- **Roles come from GitHub through Quader only from hosts the operator named, and without a digest.** A role version whose
  archive is on an unlisted host is dropped from the list (R-ANS-020, H-840).
- **What the upstream says of a role is untrusted** (R-ANS-056). Its words are text cut to bounds, its repository becomes a link only as
  an `https://github.com/` address built from its two names, its README is the upstream's HTML sanitized on every serving (R-ANS-039),
  and a role search passes only the client's bounded words and never a credential of the caller; a hit names no `download_url`.
- **Dependency confusion.** A collection's `dependencies` are resolved by the client through the same server, so claims, pin rules and
  the shadowing check (R-ANS-022, R-ANS-024) keep an internal name away from a public member; a role named in `requirements.yml` by Git
  URL bypasses all of it (H-844).
- **The hub's offline token is a long-lived credential.** It is a stored secret of the repository (sealed with the key ring), sent only
  to the realm, and the access token is kept in a replica's cache for its lifetime and no longer (R-ANS-019).
- **Documentation is text from the publisher or the upstream, shown to other people.** It is scanned and decoded under bounds, never executed, never stored as HTML for a
  local entry, converted by an escaping-first converter and sanitized by the one policy of R-UI-008 before it reaches a browser; an upstream's HTML is sanitized on the way
  out. A screen never makes Quader query an upstream (R-ANS-034 to R-ANS-039; [ansible-documentation.md](../../security/ansible-documentation.md)).
- **Documentation is wiki content.** Every surface that reads it asks one function, which calls the wiki check of R-AUTHZ-034 (R-ANS-037, H-894).
- **Task documents name no secret.** An import task is readable by whoever reads the repository and names the collection and the
  version (R-ANS-009).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-ANS-1 · One format `ansible` at `/api/ansible/`, on the page `formats/ansible.md` with the prefix `R-ANS`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Format ID `ansible`, display name "Ansible Galaxy" (chosen) | `/api/ansible/<projectKey>/<repoKey>/`; collections and roles are content of one format | The catalog's name; the client is `ansible-galaxy` and the repository URL is its "server"; one format because one client and one server list serve both | The display name says Galaxy, which is also the public service's name |
| (b) `galaxy` | The protocol's name | Matches the client's vocabulary | A format named after one service; the catalog page and the roadmap say Ansible |
| (c) Two formats, `ansible-collection` and `ansible-role` | Separate IDs | Roles and collections are different artifacts | One server URL serves both to one `server_list`; two formats would force two URLs and break the client's `RoleDistributionServer` choice |

**Choice:** (a).

**Rationale:** the client's unit is a server, and a server answers for both artifact kinds. The difference between the kinds is expressed
inside the format: roles exist only on remote and virtual repositories (Q-ANS-6). The development agent would revisit it if roles ever
became publishable (then they would be their own package kind inside the same format).

**Applied in the spec:** R-ANS-001; spec README (row and protocol line).

### Q-ANS-2 · What this work builds and what stays

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The client surface of the catalog's P1 entries; no `DELETE`, namespaces, search, signing, exposure, Bastion (chosen) | Collections local/remote/virtual, roles by translation, mirror, hub as an upstream, import, setup, screens | Everything `ansible-galaxy` calls and the owner's replacement needs | Operators who delete through the Galaxy API use the management API |
| (b) Also the galaxy_ng management routes | Namespaces, delete, move/copy | Closer to the product the owner replaces | `ansible-galaxy` calls none of them; the shapes were not verified |

**Choice:** (a).

**Rationale:** the unit F0 replaces a system for its clients' sake; what a client does not call is added when a user asks for it.

**Applied in the spec:** [Deferred](#deferred), [Catalog coverage](#catalog-coverage).

### Q-ANS-3 · The protocol routes are below the repository URL itself; the root answers the discovery document

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The repository URL is the API root: `<repo URL>` answers `available_versions`, `v3/…` and `v1/…` are below it (chosen) | Server `url=<repo URL>`; the client's first request succeeds and `api_server` stays | Shortest path layout (`…/v3/collections/…`); one request fewer; verified against `g_connect` of 2.17.14 and 2.21.6 | A user who writes `<repo URL>api/` meets 404 |
| (b) The routes are below `<repo URL>api/` and the root is 404 | The client's fallback appends `/api/` | Looks like a Galaxy's own `/api/v3/…` | Every client makes a failing first request; `/api/ansible/web/x/api/v3/…` repeats `api` |
| (c) Both | Two route sets | Tolerates either configuration | Ambiguous routes, twice the examples, an unclear canonical address in documents |

**Choice:** (a).

**Rationale:** the client's own rule makes the configured URL the API root when it answers the discovery document, in every version read.
The development agent would revisit it if a client in the matrix is found not to accept a root document served below a path with a
trailing component (the e2e set proves 2.17.14 and 2.21.6).

**Applied in the spec:** R-ANS-003, R-ANS-004; the table of canonical addresses. Tests: `TestR_ANS_003_...` (`ansiblelocal`).

### Q-ANS-4 · The authorization scheme `Token` is accepted on the routes that declare it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A route flag `Route.TokenScheme`, the stage reads `Authorization: Token <t>` as the token there (chosen) | Wired like `APIKey` (the dispatcher's match answers the stage); a new method label `galaxy_token` | The client sends exactly this for `token=` and `--token` (verified); no effect on any other route; the pattern exists | A contract addition (additive, `ContractVersion` stays, R-ARCH-025) |
| (b) Accept `Token` everywhere as Bearer | One more scheme in `credentialHeader` | Smallest change | Widens R-AUTH-001 for every endpoint, including those that never see a Galaxy client |
| (c) Tell users to use Basic (`username`/`password`) only | No auth change | No contract change | The catalog and the client's `--token` and `token=` forms would not work; every setup snippet would carry a password line |

**Choice:** (a). Details: `Route.TokenScheme bool`; `auth.EndpointRules.TokenSchemeRoute func(*http.Request) bool` wired by the composition
root from the dispatcher's match; `auth.MethodGalaxyToken` with the label `galaxy_token` (the request log and the metric vocabulary of
R-OPS-015); in `credentialHeader`, the scheme `Token` is returned as a Bearer-checked secret only when the route declares it; the session
cookie is not accepted on such a route when an `Authorization` header is present.

**Rationale:** a scheme that exists for one client family is scoped to that family's routes. The development agent would revisit it if
a second format needs a non-standard scheme (then the flag would name the scheme).

**Applied in the spec:** R-ANS-006; Changes to other pages (architecture.md, identity-and-authentication.md).

### Q-ANS-5 · Collection names are lower case, versions are semantic versions, the archive has one canonical path

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `[a-z0-9_]+` parts, no leading `_`, at least one letter, at most 64 characters; fold upper case in requests, refuse it on publish; semver 2.0.0; path `collections/<ns>/<name>/<ns>-<name>-<version>.tar.gz` (chosen) | One name per collection; path patterns per collection | Matches what the public Galaxy holds (names are lower case); no two spellings of one collection (dependency confusion by case) | Galaxy's own publish grammar was not verified; the rule is Quader's and may refuse a name Galaxy accepts |
| (b) The client's grammar `[a-zA-Z0-9_]` | Accept what the client accepts | Never refuses what the client builds | Two spellings of one name would need the folding anyway |
| (c) A flat path `<file>` | Fewer directories | Equals the download file name | Path patterns and listings cannot be per collection |

**Choice:** (a).

**Rationale:** names are identities that grants, claims and shadowing checks compare; folding in one place (`Names.Normalize`) makes that
exact. The development agent would revisit it when a real source holds a name outside the grammar (the import reports `invalid_name`).

**Applied in the spec:** R-ANS-002; R-ANS-010 (identity check).

### Q-ANS-6 · Roles are served by translation from a remote only; collections are the stored artifact

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Roles only through remote and virtual repositories, by translation of the `v1` role API and pull-through of the archive; no role publish, no Git roles (chosen) | The catalog's rule, made concrete from the verified role flow | Roles on the public Galaxy are GitHub archives, so nothing is "stored" by Galaxy that Quader could publish; the owner's clients keep working for public roles | No digest to verify (H-840); GitHub is a dependency of the role path |
| (b) No roles at all | Collections only | Smallest, strongest | Fails the catalog entry; a `requirements.yml` with a public role would not resolve through Quader |
| (c) Local role publish as a tarball | A new stored role kind with a `v1` API of Quader's own | Full control | Roles have no manifest to validate or identify; reproduces a deprecated packaging; the catalog says roles cannot be published |
| (d) A Git proxy for `scm: git` roles | The Git protocol | Covers the third role source | Quader has no Git format; a large new surface |

**Choice:** (a).

**Rationale:** it serves what a client does with the public Galaxy and stores nothing it cannot account for. The development agent would
revisit it if the owner's instance holds roles that matter: the import would then wrap them into collections or a role format would be
specified.

**Applied in the spec:** R-ANS-003, R-ANS-014, R-ANS-015, R-ANS-020; [H-840](#h-840--a-role-archive-has-no-announced-digest-and-the-source-is-not-byte-stable), [H-844](#h-844--git-and-url-roles-bypass-quader).

### Q-ANS-7 · Role archives are pulled from the hosts of the role's versions and cached without a digest

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The archive URL a versions document names is recorded in the URL map of that document's own role; hosts must be in `remote.extraHosts` (default the GitHub hosts) or be the upstream's own ([Q-ANS-56140](#q-ans-56140--a-roles-archive-may-lie-on-the-upstreams-own-origin)); first fetch is stored (chosen) | The rule of R-REPO-043 reused | No client-chosen host, no template; a client cannot fetch an arbitrary repository through the remote | The versions document must be fetched before the archive (a client always does) |
| (b) Build `https://github.com/<user>/<repo>/archive/<ref>.tar.gz` from the request path | A fixed template | No dependency on a prior document | Turns the remote into an open GitHub archive proxy |
| (c) Redirect the client to the upstream URL | Quader stores nothing | No bytes through Quader | The client would download from GitHub directly, bypassing egress control and the cache |

**Choice:** (a).

**Rationale:** the same rule that protects every other format's artifact URLs. The development agent would revisit it if GitHub archive
bytes prove unstable for a tag (then a cached copy diverges from the source; H-840).

**Applied in the spec:** R-ANS-020.

### Q-ANS-8 · A publish is processed in the request; the import task is a stored record

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Everything happens in the request; a task row is final when created; a content failure is a failed task, an admission failure an HTTP error (chosen) | `202` with a completed or failed task | The client's polling code works unchanged and finishes at once; no queue to drain, no state in a replica's memory | A 1 GiB archive is inspected inside the request (H-843) |
| (b) A background job inspects and commits; the task is `running` meanwhile | Galaxy's own behaviour | Request returns fast; progress | A job kind, a pending-state item model, and the idempotency of retries to design; more failure modes for a registry whose users publish rarely |
| (c) Return the result directly and no task | `201` with no `task` | Simplest | The client requires `task` in the answer (`resp['task']`, verified) |

**Choice:** (a).

**Rationale:** the client only needs the task URL and its `finished_at`. Inspection is bounded by streaming reads. The development agent
would revisit it when archives routinely take longer than the request timeout.

**Applied in the spec:** R-ANS-008, R-ANS-009; [H-843](#h-843--a-publish-inspects-the-archive-inside-the-request).

### Q-ANS-9 · A published version is immutable; a deleted one leaves a tombstone

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Identical retry succeeds, other bytes are 409, a deleted number is tombstoned until cleared (chosen) | The npm rule (R-NPM-008) | A client's cache and a lockfile never meet other bytes under one version; a retry is safe | An operator who deleted by mistake clears a tombstone |
| (b) Overwrite allowed with `overwrite` | Mutable versions | Convenient for development | Breaks the digest contract of every client that saw the version |
| (c) No tombstone: a deleted number may be reused | Simpler | No extra table | A restored cache elsewhere holds other bytes under the number |

**Choice:** (a).

**Rationale:** the digest in the version document is the integrity contract; reuse breaks it. Revisit if operators routinely need
number reuse (then a policy flag).

**Applied in the spec:** R-ANS-008, R-ANS-012, R-ANS-029.

### Q-ANS-10 · The version document leaves out the plugin listing

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Drop `metadata.contents`, `docs_blob`, `manifest`, `files` when serving (chosen) | Local: never stored; remote: stored as received, dropped by `Rewrite` | Every install reads a document; community.general's is 848 KB; no client in the matrix reads these fields (verified) | A tool that browses a collection's plugins through the API finds nothing |
| (b) Pass everything | Full fidelity | Nothing is lost | 0.85 MB for every version document, for every client, every install of a collection with many plugins |

**Choice:** (a).

**Rationale:** a registry serves what its clients read. Revisit when a client in the matrix reads `contents`.

**Correction of 2026-11-11 ([Q-ANS-62](#q-ans-62--the-documentation-is-served-at-docs-blob-and-the-version-document-keeps-leaving-the-plugin-listing-out)):** `docs_blob` is not a member of `metadata`; the Galaxy serves it as the sub-resource `docs-blob/` of the version, and `manifest` and `files` sit beside `metadata`, not in it. The choice stands; the documentation is served at its own route (R-ANS-035).

**Applied in the spec:** R-ANS-004, R-ANS-017.

### Q-ANS-11 · The upstream URL is an API root, and the adapter reads it as a discovery document

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `remote.url` must answer `available_versions`; the adapter is a `Discoverer` that stores it as `api-root.json` (chosen) | `https://galaxy.ansible.com/api/` | Works with any Galaxy-compatible server by its own advertised prefixes; the redirects of the public Galaxy are followed by the engine; one stored document | A user who gives `https://galaxy.ansible.com/` is told to append `/api/` |
| (b) Implement the client's fallback (try the root, then `/api/`) | Same URLs as `ansible.cfg` | Users copy their existing `url=` | Two requests to discover, an ambiguous stored URL |
| (c) Hard-code `/api/v3/plugin/ansible/content/published/collections/index/…` | The public Galaxy's real paths | No redirect hop | Breaks every other Galaxy-compatible server |

**Choice:** (a).

**Rationale:** the discovery document is the protocol's own mechanism. Revisit if the Hub's root does not answer it directly (H-842).

**Applied in the spec:** R-ANS-001, R-ANS-016.

### Q-ANS-12 · A remote stores the version list in pages of 100 and cuts the client's page when it serves

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Stored unit is the upstream page (`limit=100&offset=n`), variant `offset=n`; the handler assembles the client's range from stored pages (chosen) | Reads like NuGet's registration pages (Q-NUGET-82) | Any client `limit` works; the virtual merge reads the same pages; each page is a normal stored document | A request spanning pages reads several documents |
| (b) Store the client's request as asked (`limit=L&offset=O`) | One document per request | Simple | An unbounded number of variants chosen by clients |
| (c) Assemble the whole list into one stored document | One document per collection | Easy to merge | `PrepareFill` sees one fetched document and cannot fetch further pages (Q-NUGET-82 (b)) |

**Choice:** (a).

**Rationale:** the bounded variant space and one reading path for remote and virtual. Revisit if an upstream's page size cannot be set to 100.

**Applied in the spec:** R-ANS-017, R-ANS-022.

### Q-ANS-13 · The announced SHA-256 is always verified; the first recorded digest stays

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `ChecksumAlwaysVerified`; the digest of the version document is recorded in `ansible_upstream_versions` at fill and read by `BeforeArtifact`; a changed digest keeps the first (chosen) | The npm model (R-NPM-025) | The digest is part of the protocol (the client checks it too); a move of an upstream's bytes is loud | A fourth table |
| (b) The generic policy (`verify-if-available`, optional `require`) | Default engine behaviour | No format table | `ignore` and `pass-through` would be allowed for a format whose clients verify anyway; the digest would not be available to a virtual repository or the mirror plan |

**Choice:** (a).

**Rationale:** the digest decides the artifact and is needed in four places (fetch, mirror plan, virtual cached set, immutability event).
Revisit if the engine gains a per-path announced-digest store.

**Applied in the spec:** R-ANS-001, R-ANS-011, R-ANS-013, R-ANS-018.

### Q-ANS-14 · Signatures pass through; Quader signs nothing and verifies nothing

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.
**Superseded in part** on 2026-11-21 by the owner's decisions on signatures: Quader verifies and shows the signatures, and a local
version accepts them through the management API ([signatures.md](../signatures.md) R-SIG-031,
[Q-SIG-37](../signatures.md#q-sig-37--ansible-signatures-of-a-local-version-arrive-through-the-management-api)); it still signs
nothing. Stage 2 keeps that for the version document: no registry signature of a local collection
([Q-SIG-68](../signatures.md#q-sig-68--ansible-galaxy-quader-does-not-sign-local-collections-in-stage-2)); an archive's receipt
attestation is served by the management API (R-SIG-054, built).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `signatures[]` of a remote version pass through unchanged; a local version has none; no verification, no keys (chosen) | The protocol is ready, Quader adds nothing | The client verifies against its own keyring as against the upstream; no key store or trust decision in Quader | A remote of an unsigned or tampered signature is not caught by Quader (H-839) |
| (b) Verify a remote's signatures against configured keys on fill (as R-DEB-020 does for APT) | `internal/openpgp` exists | Catches a bad signature once, for every client | A key configuration and a trust policy for a feature the owner's clients may not use; the signature covers `MANIFEST.json` inside the archive, so verifying means reading the archive on fill |
| (c) Quader signs local collections | A signing service as galaxy_ng has | Signed internal content | A key lifecycle per repository (the Debian format's cost) for no stated demand |

**Choice:** (a).

**Rationale:** nothing in the catalog or the owner's use asks for more; the interface is open for (b). Revisit when a client of the owner
sets `--keyring`.

**Applied in the spec:** R-ANS-013; H-839; Deferred.

### Q-ANS-15 · No vulnerability adapter; the state is `not_covered`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No `VulnerabilityAdapter`; the repositories are `not_covered` (chosen) | The state the pipeline already has for a format without an adapter | OSV has no Ansible ecosystem (verified 2026-11-10); honest | No findings |
| (b) Map a collection to the PyPI ecosystem through its Python requirements | Read `requirements.txt` in the archive | Some signal | A collection is not a Python package; the mapping would report findings for something it is not, and miss everything else |
| (c) Wait for an advisory source of the Ansible community | Same as (a) now | | |

**Choice:** (a).

**Rationale:** a state that says "not evaluated" is true; a mapped one is not. Revisit if OSV adds an ecosystem.

**Applied in the spec:** R-ANS-013; H-841.

### Q-ANS-16 · A mirror of the collection index is offered; it keeps what the patterns select

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `MirrorLister` over the collection index (`listing`) and literal names (`names`), selected by patterns; roles and the hub's index excluded; no default selection (chosen) | The engine's mirror mode for Galaxy | The owner required the option for Docker and APT; the public Galaxy lists all 4,685 collections by offset; an offline copy of what a team uses | A full mirror is a big configuration choice, its size unmeasured (H-846) |
| (b) No mirror | Pull-through only | Less to build | An air-gapped installation cannot be prepared |
| (c) Mirror by default of the whole public Galaxy | Everything | Nothing missing | Unbounded storage; the engine refuses an unbounded include as a default anyway |

**Choice:** (a).

**Rationale:** the mechanism exists (R-REPO-050 to R-REPO-059) and the format's part is small. Revisit when the size of the public Galaxy is
measured.

**Applied in the spec:** R-ANS-021, Mirror discovery; H-846.

### Q-ANS-17 · The hub token exchange is a separate optional interface, built after the core class

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A new additive optional interface of the remote adapter that gets the stored credential for one exchange; built as the last package of the remote class (chosen) | The refresh-token grant with the stub's realm | Keeps the secret out of the existing handshake; the core class does not wait for it | A contract addition, and a service nobody could reach |
| (b) Reuse `Authenticator.TokenRequest` | The OCI handshake | No new interface | It hands the adapter a challenge, not the credential, and the form needs the offline token in its body |
| (c) Do not offer the hub | Catalog entry unmet | Nothing unverifiable | The catalog lists it P1 |

**Choice:** (a).

**Rationale:** the existing handshake cannot carry the secret into a request body. The development agent would revisit the shape when a
Red Hat account allows a run against the service.

**Applied in the spec:** R-ANS-019; H-842; ADR-191.

### Q-ANS-18 · The virtual merge unions the versions and lets the first tier win per version

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Merge lists, first match for documents and archives, local before remote, a counter for differing digests (chosen) | The core's tiers (R-REPO-019) | A version always comes from one member with its own document and archive; local content never loses to a remote | Differing bytes under one version are only counted |
| (b) Refuse a version that two members hold with different digests | Fail closed | Catches a confusion | A virtual repository would break on a legitimate mirror of an internal name |
| (c) The highest-priority member serves the whole name | Per-name first match | Simple | Local 1.0.0 and remote 0.9.0 would not both be installable |

**Choice:** (a).

**Rationale:** claims and pin rules, not the merge, are the confusion defence (R-REPO-023). Revisit if the counter fires in practice.

**Applied in the spec:** R-ANS-022.

### Q-ANS-19 · Role ids in a virtual repository name their member

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `id` becomes `<member tag>-<upstream id>`, decoded by the first `-` (chosen; the upstream's id may have tags of its own, Q-ANS-41580); the tag is `formats.MemberTag` of the member's row ID, 16 hex digits ([Q-EP-44290](../endpoints.md#q-ep-44290--an-answer-names-a-member-of-a-virtual-repository-by-a-tag-of-its-row-id)) | No stored mapping | Stateless, valid on any replica, validated against the current members; names no member and survives a rename | Not numeric; verified only by reading: the client uses it as a path segment (`_urljoin`) and never as a number |
| (b) A table of Quader-assigned numeric ids | Numeric ids | Looks like Galaxy's | A table and a sweep for a rarely used feature |
| (c) Roles not through a virtual repository | Simpler | | The recommended client target would not install roles |

**Choice:** (a). Revisit if a client rejects a non-numeric id (the e2e set proves it).

**Applied in the spec:** R-ANS-022.

### Q-ANS-20 · The import task of a publish through a virtual repository is read through the virtual repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The task URL is on the repository the client published to; the read looks the id up in the current deploy target (chosen) | One address for the client | The client polls the address it was given | A changed deploy target makes the task 404 |
| (b) The task URL always names the local target | Fixed | Always resolves | The client must reach the member path; the answer would reveal the member |

**Choice:** (a). **Rationale:** members are not named in answers (R-ANS-023). Revisit if targets change often.

**Applied in the spec:** R-ANS-009, R-ANS-024.

### Q-ANS-21 · The Galaxy import is one more `Format` of the importer, collections only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `internal/importer/ansible.go` implements `Format`; the road is the target's own publish protocol (chosen) | R-IMP-004 applies unchanged | Permissions, digests, immutability, audit, the quota apply to imported versions; no second door | Needs a running target |
| (b) A direct database copy | Fast | | Bypasses every rule |
| (c) Import roles by wrapping them | Converts roles to collections | Would keep roles | Invents package identities and versions the source never had |

**Choice:** (a).

**Rationale:** the importer's seam exists for this. The first run against the owner's instance (2026-11-11, R-ANS-027) found no difference; revisit when a later source does.

**Applied in the spec:** R-ANS-027; import.md Scope.

### Q-ANS-22 · The setup writes the token as an environment variable, not into `ansible.cfg`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `ansible.cfg` without the token, plus `ANSIBLE_GALAXY_SERVER_QUADER_TOKEN=${QUADER_TOKEN}` (chosen) | Verified variable name | The setup never holds a credential (R-API-030); `ansible.cfg` does not expand variables | Two snippets for one configuration |
| (b) `token=${QUADER_TOKEN}` in the file | One snippet | Matches the catalog's example | The literal would be sent as the token |
| (c) The API fills the token into the file | One snippet | | Violates R-API-030 |

**Choice:** (a). **Rationale:** the only form that works. Revisit if ansible-core expands environment variables in ini values.

**Applied in the spec:** R-ANS-025.

### Q-ANS-23 · The test strategy: a counting stub, integration areas per class, and an e2e set `ansible` with two client images

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `test/ansiblestub`, areas `ansiblelocal`/`ansibleremote`/`ansiblevirtual`, an e2e set `ansible` with ansible-core 2.17.14 and 2.21.6 (chosen) | The shape of the Debian and OCI tests | A stub that counts requests proves the one-request-per-document rule; two images bracket the matrix | A stub that must imitate the public Galaxy's redirects and shapes |
| (b) Tests against the public Galaxy | Real | | Not repeatable, not countable |
| (c) One client image | Cheaper | | The 2.17/2.21 `api.py` differences would go unproved |

**Choice:** (a). **Rationale:** repeatable and countable. Revisit when ansible-core 2.22 is released.

**Applied in the spec:** R-ANS-032.

### Q-ANS-24 · The format has four tables and a configuration section

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `ansible_collection_versions`, `ansible_tombstones`, `ansible_import_tasks`, `ansible_upstream_versions` and `ansible:` keys `max_archive_bytes`, `role_archive_max_bytes`, `import_task_keep` (chosen) | R-ANS-011, R-ANS-031 | Each table has one reason and one owner | Four tables |
| (b) Everything in generic package properties | No tables | | Dependencies and digests are queried per request; the tombstone and task have no property home |

**Choice:** (a). **Rationale:** each is read on a hot path or must survive item removal. Revisit if the engine gains per-path facts.

**Applied in the spec:** R-ANS-011, R-ANS-031.

### Q-ANS-25 · No exposure rules, no Bastion and no vulnerability matching for the format in this phase

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No exposure adapter; not served on endpoints with exposure rules or through the Bastion (chosen; the Bastion's part superseded on 2026-11-22, below) | As the Debian format | Nothing in F0 asks for them | They wait |
| (b) Build them | Complete | Uniform with npm | A design of its own per feature |

**Choice:** (a). **Rationale:** same as Q-DEB-26. Revisit when an endpoint needs Galaxy content.

**Superseded in part on 2026-11-22.** The owner decided that a Bastion serves every format as the main installation does ("Er soll alles
liefern wie die Hauptinstanz"). The format's routes are served through a Bastion by their kinds like npm's, and `ansible.version.deleted`
is a `content` entry of the feed ([bastion.md](../bastion.md#r-bas-050--every-formats-read-paths-at-the-bastions-host) R-BAS-050,
Q-BAS-175; built). The statements about exposure rules and vulnerability matching stand.

**Applied in the spec:** Deferred; endpoints.md.

### Q-ANS-26 · The reindex of a local repository is a job that reads the two documents of each archive

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Job `ansible-reindex`, ranged reads, checkpoint per name (chosen) | The NuGet reindex pattern | Never spools a package | A job kind |
| (b) 405 as npm and NuGet answer today | Nothing to build | | The catalog lists the recalculation as P1 |

**Choice:** (a). **Rationale:** the rows are derived data; a way to rebuild them is a safety net for imports and restores.

**Applied in the spec:** R-ANS-012.

### Q-ANS-27 · Errors are rendered in the Galaxy shape by route

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `errors[]` below `v3/` and the root, `default` below `v1/` (chosen) | The shapes `GalaxyError` reads | The client prints Quader's `detail` | Two shapes |
| (b) Quader's problem-details everywhere | One shape | | The client would print only the HTTP reason |

**Choice:** (a). **Rationale:** the client's own parser decides. Revisit if the client changes its parser.

**Applied in the spec:** R-ANS-007.

### Q-ANS-28 · A collection archive is validated for consistency, not only for identity

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Identity, `FILES.json` digest against the manifest, every listed file's digest, no unlisted member (chosen) | R-ANS-010 | `collection verify` has something true to verify; an archive cannot hide content from its file list | A pass over the archive's bytes at publish |
| (b) Identity only | Cheap | | Inconsistent archives enter the registry |

**Choice:** (a). **Rationale:** one streaming pass is paid once at publish. Revisit if a real archive from `ansible-galaxy collection build`
is refused (the e2e images build one).

**Applied in the spec:** R-ANS-010.

### Q-ANS-29 · The Galaxy error shape renders the registry code without its prefix

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Registry codes `ansible_*`; the Galaxy shape strips the prefix and names the generic kinds its own way (chosen) | `ansible_version_exists` is `version_exists`; `unauthenticated` is `not_authenticated`, `forbidden` is `permission_denied`, `malformed_request` is `invalid_request`, a 502 or 503 of an upstream is `upstream_unavailable` | The codes of this page are what a client sees; the problem catalog (`/api/v1/problems/<code>`) keeps unique, prefixed codes | A mapping function (`galaxyCode`) |
| (b) Register `version_exists`, `invalid_name`, … unprefixed | One name everywhere | No mapping | The registry's codes are global and prefixed per format (R-ARCH-025); a second format could not use the names |

**Choice:** (a). **Rationale:** the registry cannot hold the unprefixed names without taking them from every format, and the client prints
only `detail` and `title`. A local repository has no `v1` API (R-ANS-014): its route table lacks the `v1` routes, so a `v1` request
answers 404 in the `v1` shape with the sentence that says why, whether the dispatcher found no route or refused the class. Revisit if a
client reads `code`.

**Applied in the spec:** R-ANS-007 (the codes are the registry's without the prefix). Code: `internal/formats/ansible/errors.go`,
`internal/errs/codes.go`.

### Q-ANS-30 · A collection archive is read in one pass under the core's bounds

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One streaming pass with the core's tar reader; the format keeps the core's bounds and reads the three documents with bounds of their own (chosen) | Every member goes through a digest (`TarReader.Stream`, which counts against the inflated cap and not against the bytes read into memory); `MANIFEST.json` (1 MiB), `FILES.json` (16 MiB) and `meta/runtime.yml` (64 KiB) are kept; entries at most 10,000 and inflated bytes at most 2 GiB | The reader of R-ARCH-028 is used as it is; no random access, so a fill can hand it the body it stores; the consistency check of Q-ANS-28 needs one pass | A collection of more than 10,000 files or 2 GiB expanded is refused ([H-851](#h-851--a-collection-archive-beyond-the-cores-reader-bounds-is-refused)) |
| (b) Raise the core's limits for this format | 100,000 entries, 4 GiB | Room for the largest collections | A format may lower the core's defaults and not raise them (R-ARCH-028): the rule would change for every format |
| (c) A tar reader of the format's own | Own bounds | Any bound | A second reader of untrusted archives to keep correct |

**Choice:** (a). **Rationale:** the collections of the public Galaxy are far below both bounds (the largest version document describes
2.6 MB of archive); the one addition to the core is `TarReader.Stream`. `meta/runtime.yml` is read through the YAML module already in
`go.mod`, decoded into a node tree and walked, never into Go values: an anchor, an alias, an explicit tag, a merge key, more than 1,000
nodes, a top level that is not a mapping or a `requires_ansible` that is not a short plain string leave the field empty with a warning in
the task, and a file above 64 KiB is a bound crossed. `ReadArchive` takes an `io.Reader` and not the `io.ReaderAt` of the plan, because
the crafted inputs of the kit are streams. Revisit if a real collection is refused by the entry or byte bound.
Revisited on 2026-12-24: [Q-ANS-176](#q-ans-176--the-compression-ratio-of-a-collection-or-role-archive-is-the-archives-not-a-members) and
[Q-ANS-177](#q-ans-177--a-large-metaruntimeyml-never-refuses-an-archive) replace the bounds of `meta/runtime.yml` above and the ratio of an entry.

**Applied in the spec:** R-ANS-010 (the runtime file), R-ANS-031 (the table).

### Q-ANS-31 · The tables carry no revision column; the ETag follows the generic package row

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No revision column on the format's tables (chosen) | The documents are rendered from the version rows; the generic package row's `rev_seq` is raised by every writer (R-ARCH-009), and the validator of a document follows its bytes (Q-ANS-35) | `rev_seq` is already restored with a gap by the generic restore; one number to keep | A change of a version row that raises no package row would not change the ETag: there is none (every writer raises it) |
| (b) A revision column on `ansible_collection_versions` registered with `meta.RegisterRevisionColumn` | A second counter | | The reindex and the commit would have to raise two |

**Choice:** (a). **Rationale:** the reindex raises `rev_seq` of the packages it changes (R-ANS-012), which is all the ETag needs. Revisit if
a document is rendered from a row that no package change touches.

**Applied in the spec:** R-ANS-011 (the columns are the contract; no revision column).

### Q-ANS-32 · The reindex is an optional interface of the data port, not a hook of the contract

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The data port implements `api/v1.Reindexer`, which the endpoint already finds by format ID; the port's step is `RebuildRows` (chosen) | `POST …/reindex` enqueues `ansible-reindex` (queue `index`, coalesce, key `index:<repository id>`) exactly as Debian's does | No change to the format contract; ADR-191's consequences stay as written | The port has two methods about one job (the enqueue, the step) |
| (b) A new optional interface `formats.Reindexer` | A hook the core calls | The core knows the format's job | A contract addition for a job the endpoint already reaches |

**Choice:** (a). **Rationale:** the endpoint (`internal/api/v1/reindex.go`) takes any data port that implements `Reindex(ctx, tx,
repoID, by)`; the plan's `Store.Reindex(ctx, repo, reader, checkpoint)` would have collided with that name, so the step is `RebuildRows`.
A remote repository answers 405 `not_applicable`; a virtual repository drops its merged-document cache (R-REPO-016). Revisit if a second
format needs the same shape.

**Applied in the spec:** R-ANS-012.

### Q-ANS-33 · The data port speaks repository ids and the values of a rows leaf

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The port's methods take the repository id (`int64`) and the values of `internal/formats/ansible/rows`, a leaf (chosen) | As Debian's | The data port is a domain package and may not import the format (edge); `formats.RepoRef` is the format's | The plan's sketch used `formats.RepoRef` |
| (b) `formats.RepoRef` in the port | As the plan wrote it | | A layer breach (R-ARCH-002): the port could not implement the interface |

**Choice:** (a). **Rationale:** the archtest layer rule. `Task` and `CollectionSummary` live in `rows` and are aliased by `galaxydoc`, whose
signatures the plan fixed; `RecordAnnounced` returns the rows whose offered digest differs from the one that stays, so the remote class
can write its event (R-ANS-018). Revisit never: the rule is architectural.

**Applied in the spec:** none (a code-level contract of the plan, section 2.2).

### Q-ANS-34 · A collection is published through the Galaxy route only; a raw body is the scripted form

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The publish route takes the multipart form and, besides it, the archive as the raw body; `/files/` takes nothing (chosen) | `curl --data-binary` publishes with every check and a task; `PUT /files/…` answers the 409 of R-STOR-007 | The rule of the core stands (R-STOR-007, Q-ARCH-223): a format with a protocol of its own builds its documents from what that protocol receives; the format's `Inspect` and the checks that need a request (shadowing, ownership before the body) are reached by one road | The deploy dialog of the UI has no road into a Galaxy repository |
| (b) `/files/` deploys archives | The plan's reading of R-ANS-008 | The deploy dialog works | The generic upload calls no `Inspect` of the format and no shadowing check: an archive would be stored with no row, no identity check and no task; the core refuses it for every other format |

**Choice:** (a). **Rationale:** (b) needs a change of the core that every format would inherit. The raw body gives scripts what `curl -T` was
for. The screens (R-ANS-026) show the publish command instead of a dialog. Revisit if the core lets a format inspect a raw deploy.

**Applied in the spec:** R-ANS-001, R-ANS-005, R-ANS-007, R-ANS-008, R-ANS-026, R-ANS-031 and the catalog row PKG-ANSIBLE-004.

### Q-ANS-35 · A document is computed per request and its validator is a digest of its bytes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No rendition cache; the weak `ETag` is a digest of the rendered bytes (chosen) | Every request reads the rows of the collection and renders; `If-None-Match` is answered after the render | A validator that cannot be stale (the bytes hold the addresses, the rows and the caller's hidden versions); no cache key to keep in step | A request renders even when the client holds the document |
| (b) The rendition cache of the core, keyed by `rev_seq`, the serving address, the endpoint and the hidden-version fingerprint | As NuGet's documents | No render on a hit | A key with five inputs to keep equal to the validator by hand (Q-ARCH-261), for documents of a few KB |

**Choice:** (a). **Rationale:** a document is rendered from a handful of rows (a version list is one indexed scan), and the client reads each
once per command. Revisit if a list of a very large collection shows up in a profile.

**Applied in the spec:** R-ANS-004.

### Q-ANS-36 · A role is a package of the core's name machinery, named role/ and its id

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Classify` gives the paths of a role's version pages and archive the package `role/<id>`, and the format's name rule takes that name (chosen) | The URL map, the include and exclude patterns, the grants and the shadowing check treat a role like a package | The URL map of the archive of a role needs a package the document and the archive share (R-REPO-043); one mechanism for roles and collections | A role is named `role/<id>`, which no operator knows, in a pattern |
| (b) A classification without a package for roles | A role is decided by paths alone | Nothing to name | The URL map records only paths of the document's own package, so no role archive could be fetched (`OwnPath`) |

**Choice:** (a). **Rationale:** (b) cannot work: the engine records a URL-map row only when the document and the archive classify under the
same non-empty package. The name has no slash-free form, so it cannot collide with a collection (`<ns>.<name>`). The lookup document has no
package; each role of its answer is decided by its package, as a search hit is. Include and exclude patterns and delivery rules of a remote
match `role/<id>` (the format's pattern subject is the name), so an operator who limits a remote to `acme.*` also hides every role ([H-856](../../security/ansible-remote.md#h-856--the-patterns-of-a-remote-see-a-role-by-its-id-and-not-by-owner-and-name)).

The lookup is stored per role, for the screens (R-ANS-056,
[Q-ANS-110](#q-ans-110--roles-are-readable-through-a-remote-and-published-inside-a-collection)). The package stays `role/<id>` for the patterns,
the rules and the grants: a rule written as
`geerlingguy.pip` would name a collection, and the owner and name of a role can change at the upstream while its id stays. The screens show
the package by its display name `<owner>.<name>`, say which name the rules see, and the tab Upstream looks a role up by it (Q-ANS-115).

**Applied in the spec:** R-ANS-020.

### Q-ANS-37 · A fetched archive is held to the identity of its path; `requires_ansible` is not compared

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The fill hook compares the archive's namespace, name and version with the path and nothing else (chosen) | `identity_mismatch` is 502; the digest check of R-ANS-018 ties the bytes to the version document | The hook has no data port and no transaction (`FillInspector`), so it cannot read the recorded row | The `requires_ansible` of the manifest and of the document are not compared |
| (b) Also compare `requires_ansible` with the recorded row | The plan's reading of R-ANS-018 | A fully consistent upstream | Needs a data-port read inside the hook, which the contract does not give |

**Choice:** (a). **Rationale:** an archive whose bytes match the digest its document announced is the archive the upstream published; a
`requires_ansible` that differs between its two statements is the upstream's inconsistency and `ansible-galaxy` reads the document's. Revisit if
the contract hands the fill hook a read port.

**Applied in the spec:** R-ANS-018 (the last bullet of "Inspect on fill").

### Q-ANS-38 · The first digest of a version stays only while its archive is cached

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `RecordAnnounced` keeps the recorded digest while a live item exists at the archive's path, and follows the document when there is none (chosen) | Deleting the cached item (or a restore without caches) resolves a republished version | The operator's remedy of R-ANS-018 needs no second step; the rule is one statement | A version that was evicted and republished upstream in between is believed at its new digest |
| (b) The recorded digest stays forever | Strict immutability | Simple | The operator has to delete the row as well, and no API does |
| (c) The row follows the document always | No state | | The cached bytes become unverifiable and the engine's own check raises the event on every request |

**Choice:** (a). **Rationale:** the digest protects bytes that are in the cache; where there are none, nothing is protected and the fetch is
verified against what the upstream announces now. The served version document shows the recorded digest and size, so the document a client
checks the archive against is the one the cached bytes were verified against. The event `proxy.upstream_digest_changed` is queued by the data
port when the offered digest was not taken ([H-857](../../security/ansible-remote.md#h-857--a-republished-version-whose-archive-was-evicted-is-trusted-at-its-new-digest)).
Revisit if the audit shows an upstream that republishes versions as a habit.

**Applied in the spec:** R-ANS-018.

### Q-ANS-39 · A remote reads the version list at the upstream's page size, starting with the first page

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every request reads page 0 for the count, takes the page size from it when the upstream answers fewer than 100 entries, and reads the stored pages that cover the range (chosen) | An upstream that caps `limit` below 100 is read at its cap; one document per page, variant `offset=<n>` | Correct counts and ranges whatever the cap | A request for a later page also needs page 0 (cached after the first) |
| (b) Assume 100 | The public Galaxy's cap | No special case | A capped upstream would show holes at every page border |

**Choice:** (a). **Rationale:** the version list's cap of the public Galaxy was not probed (the page "Client and library behaviour"). The
variant space stays bounded: offsets below 51,200 (512 pages of 100), a page number of a role at most 1,000.

**Applied in the spec:** R-ANS-017.

### Q-ANS-40 · The role host rule is applied twice: when a version list is stored and when it is served

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `PrepareFill` records an archive address only for a version whose `download_url` is an https URL on the upstream's origin or on a host of `extraHosts` and counts the others, the served list leaves the others out (chosen) | The URL map holds addresses the operator allowed; a client is never offered another | The stored document still holds the dropped entries as received | The same rule in two places |
| (b) Only the engine's host check at fetch time | A version is listed and its download fails | Less code | A client is sent to an address that then answers an error |

**Choice:** (a). **Rationale:** [R-ANS-020](#r-ans-020--remote-repository-roles-by-translation) promises that no client is sent to download from elsewhere than the operator allowed. The
size bound `ansible.role_archive_max_bytes` is applied by `AcceptResponse` (the declared length) and by a reader around the body (the
bytes), from the configuration of the replica that was bound last ([H-858](#h-858--the-role-archive-limit-is-one-value-per-process)).

**Applied in the spec:** R-ANS-020, R-ANS-030 (the label of the metric is `repo`, the one label R-OPS-007 allows for a repository).

### Q-ANS-41 · A restore without remote caches deletes the recorded digests with the cache

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The purger `ansible-remote` of the restore fixups empties the caches of every Ansible remote and deletes `ansible_upstream_versions` of each (chosen) | As npm's `npm_remote_packages` | A restored installation fetches and records afresh | A purger of its own |
| (b) Leave the rows | Less code | | A digest recorded for bytes that are gone would refuse an upstream that republished meanwhile |

**Choice:** (a). **Rationale:** the rows describe documents and archives of the cache and must go with it (R-BAK-008).

**Applied in the spec:** R-ANS-029.

### Q-ANS-42 · The gate of an archive reads the recorded digest through the port, without the facts of the item lookup

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `BeforeArtifact` asks the data port for the row on every request (chosen) | One indexed read per archive request | No change of the frozen `ServeFacts` of the contract | One statement more per download than npm's gate |
| (b) Implement `FactsGate` and let the item lookup read the row | As npm | No second statement | A new member of `ServeFacts` and of the item lookup for one format |

**Choice:** (a). **Rationale:** a change of the contract for a statement that is a primary-key read is not earned yet. Revisit when the query
budget test of the Galaxy downloads shows the statement (the integration area `querybudget`).

**Applied in the spec:** R-ANS-018.

### Q-ANS-43 · The roles of the source are reported once per run, with the first collection

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format counts the roles once (`v1/roles/?page_size=1`) and names the count under `notKept` of the first planned collection (chosen) | `notKept` is per package in the report, the roles are not a package | No change of the runner, the report or the state file (R-IMP-009); the operator sees the loss | The note sits on an arbitrary collection of the report |
| (b) A report field for the run | A place of its own | Honest placement | Changes the runner and the report for one format |
| (c) Say nothing | Roles are not imported | Nothing to build | The operator learns of the loss when a playbook fails |

**Choice:** (a). **Rationale:** the seam promises that nothing in the runner changes. Revisit when a second format has a loss that belongs to the
source and not to a package: a run-level note then earns the report field of (b).

**Applied in the spec:** R-ANS-027.

### Q-ANS-44 · A merge that could not ask a member serves the partial list

Status: **Decided by the owner (2026-12-03)** — option (b), in his words: "Q-ANS-44: Option B". It replaces the development agent's
option (a).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The merge fails: 503 `upstream_unavailable`, `Cache-Status: detail=partial`, `Retry-After`, nothing cached | One answer of every member or none | A client never resolves against a list that lacks the versions of a member that was down | A remote that is down takes the virtual list of every collection it holds down with it, even when a local member holds the collection |
| (b) Serve the partial list uncached, as the NuGet class does (R-NUGET-017) (chosen) | The versions of the members that answered and the versions a left-out member holds (Q-REPO-500), `Cache-Status: quader; detail=partial`, nothing cached | The local and the held versions stay installable while an upstream is down | `ansible-galaxy` does not read `Cache-Status`, so a version only the upstream lists is missing without a sign |

**Choice:** (b). **Rationale:** a plain remote repository already serves its stored list while its upstream is down, stale; what the
partial list lacks is only what nobody can download while the upstream is down. Under D11 (a remote keeps serving what it cached) the
virtual repository serves what its members can deliver. Only when no member contributes anything, not even what a left-out member holds,
the first failure answers (R-REPO-019 step 7); a partial list without a single version answers 503 `upstream_unavailable`, never "no
such collection".

**Applied in the spec:** R-ANS-023. Code: `mergedList` of [handlers_virtual.go](../../../internal/formats/ansible/handlers_virtual.go).
Tests: `TestR_ANS_023_AMergeThatCouldNotAskAMemberServesThePartialList`, the integration test
`TestR_ANS_023_AMergeThatCannotAskTheRemoteMemberServesThePartialListAndIsCompleteWhenTheStubIsBack`.

### Q-ANS-45 · The digest conflict is looked for in the versions a local and a remote member share

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read the version document of a remote member for each version that a local member also holds, through the member; count once per merge built (chosen) | The digest of a remote version is known when its document was read; the merge makes it known where a conflict can be | The acceptance criterion holds without a prior read of the remote's document; the cost is the number of shared versions, each read cached by the remote class and paid from the page budget of the merge | A merge makes a few member reads |
| (b) Use the digests the remote class recorded (`ansible_upstream_versions`) only | No reads | Cheap | A conflict is seen only after somebody read the remote version's document: the first install after the publish does not count it |
| (c) Compare in every request that serves a version document | The counter follows the requests | Exact for the version served | The counter then counts requests, not versions |

**Choice:** (a). **Rationale:** a conflict is a property of the two members' versions, so it is counted where the merge sees both. Revisit if
the reads show up in the remote's request counts of a repository with many shared versions: (b) then becomes the rule and the criterion
the one of a version read at least once (R-ANS-022).

**Applied in the spec:** R-ANS-022.

### Q-ANS-46 · A publish through a virtual repository runs the local handler on the target and rewrites the task address

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The route serves the classes local and virtual; the virtual handler resolves the target, makes a request for it and runs the local class's handler, then gives the task address of the 202 the virtual repository's (chosen) | The OCI pattern (writes act on `Request.WriteTarget`) | The checks, the ownership and the shadowing check are written once; the client keeps polling the address it was given (R-ANS-024); no redirect, which would drop the `Authorization` header of some clients | The handler holds the 202 answer to rewrite it, and depends on the local handler putting the task address into the body |
| (b) The dispatcher redirects the write to the target (`redirectClass`) | NuGet's pattern | No code | The task address then names the target, and the client polls the repository that is not the one it configured: a deploy target changed later makes polls fail |

**Choice:** (a). **Rationale:** R-ANS-024 asks for the task on the address the client was given, and the polling is the part of the
protocol the client cannot do without. Revisit if the local handler stops writing the task address into the body; the unit test of the
rewrite fails then.

**Applied in the spec:** R-ANS-024.

### Q-ANS-47 · The conflict counter's label is `repo`, and the format has one `Bind`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The label is `repo`, the cardinality-capped label of every format (R-OPS-007); the class registers its families with `registerBinder`, run by the format's one `Bind` (chosen) | The metrics registry refuses any other name for a repository | The series leave with the repository; one rule for all formats | The text of R-ANS-030 said `repository` |
| (b) A label `repository` | As the first text | | Refused by the registry at start (the unit test of the bind proves it) |

**Choice:** (a). **Rationale:** the registry decides. The composition root binds a format through one `Bind(h, cfg, metrics)`, so the classes
add their families to that one function (`virtual_metrics.go` registers the virtual ones; a remote class adds its own there).

**Applied in the spec:** R-ANS-022, R-ANS-030.

### Q-ANS-48 · The setup snippets: ids by the core's convention, a `hostname` template function, and PowerShell and cmd forms of the token variable

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Template ids `ansible-galaxy.<name>.<section>`, a template function `hostname` in the API and the kit, `ini` as the language of the `~/.netrc` snippet, the token variable also in PowerShell and cmd (chosen) | The snippet ids come out as `ansible-galaxy.<section>.<name>` | The core derives the snippet id from `<client>.<name>.<section>`; the netrc line carries the host name alone, which is what the client looks up, also on the dev edge with its port | A new function in the template contract (a few lines in the API, one in the kit) |
| (b) The ids as the table of R-ANS-025 first wrote them (`ansible-galaxy.<section>.<name>`) | | Matches the earlier table | The core reads the middle part as the name and would render the id `ansible-galaxy.configure.configure` for all of them |
| (c) `machine <host>` as a placeholder the reader fills | No new function | | A line that is wrong until edited, and a test that cannot run it unchanged |
| (d) `schemeless` of the registry URL as the machine | No new function | | Carries the port and the path; the client's lookup is by host name, so the line never matches |

**Choice:** (a). **Rationale:** the id convention and the lookup by host name are facts of the core and of the client, not of taste. `hostname`
returns the host of an http or https URL without port, brackets or path, and the value unchanged for anything else. Revisit when a second
format needs a host-bound credential in a form `hostname` cannot give.

**Applied in the spec:** R-ANS-025 (the table), api-and-ui.md (R-API-030, the template functions).

### Q-ANS-49 · The client images: the Python each release supports, every dependency pinned, no credential and no CA baked in

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One image per release on the official Python image of a Python the release supports, `ansible-core==<exact>` installed under a constraints file that pins every dependency (chosen) | ansible-core 2.17.14 on Python 3.11 (the release supports 3.10 to 3.12), 2.21.6 on Python 3.13 (3.12 to 3.14); the constraints are frozen from the first build | The same bytes of the client on every run; a floating dependency cannot turn a client failure into a Quader finding | The constraints files are edited by hand when the release moves |
| (b) The newest of each series, unpinned dependencies | | Nothing to maintain | A run that is red tomorrow for a reason in jinja2 or cryptography |
| (c) The newest ansible-core (2.22.0, which needs Python 3.13) as the second client | | The newest client | The catalog and R-ANS-001 name 2.17 and 2.21; a third release is H-864 |

**Choice:** (a). **Rationale:** the tags of the Python images never move (digest only, renovate.json); `make versions-check` runs
`test/e2e/ansibleclients/check-pins.mjs`, which compares the versions, the tags and the constraints; `TestAnsibleClients` compares
`ansible-galaxy --version` with the pins. Revisit when a release of the matrix reaches its end of support.

**Applied in the spec:** R-ANS-032.

### Q-ANS-50 · The client pods: the dev CA by environment variable, every command in a clean home

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `SSL_CERT_FILE` in the pod's environment points at the mounted dev CA; the tests run each command through `quader-clean`, which makes a new home and removes it (chosen) | The environment of the pod reaches every exec | `ansible-galaxy` has no option for a CA file and uses Python's default verify paths, which OpenSSL reads from this variable; no ansible.cfg, `~/.netrc`, galaxy cache or collection of an earlier scenario can reach a command | The CA file replaces the system store for the pod; only the edge is asked, and Quader asks the stub and the public Galaxy itself |
| (b) The CA in the system store of the image | | No variable | The CA is baked into an image, or an entrypoint edits the system store at start |
| (c) `--ignore-certs` | | Nothing to mount | Does not test the certificate path the setup snippets describe |

**Choice:** (a). **Rationale:** the pods stay long-lived like the other clients, and a scenario that fails never poisons the next. Revisit if a
scenario needs the public store (a client that reaches a host outside the cluster).

**Applied in the spec:** R-ANS-032.

### Q-ANS-51 · The hub exchange is the optional interface CredentialExchanger, and the engine sends the exchanged token and never the credential

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `formats.CredentialExchanger`: the format builds the realm request from the credential and reads the answer; the engine sends it under the host rule, caches the token and sends the upstream request with the token in place of the credential (chosen) | The credential is handed to the format for one request only; the engine owns the I/O, the cache and the retry | The offline token never reaches the upstream; the host rule is the engine's, not each format's; reuses the handshake's bounded read and the token cache | An addition to the contract and a branch in the engine's `send` |
| (b) The format exchanges through `RemoteFetcher.Exchange` | No engine change | | The format would need the credential value, which it cannot read, and the first upstream request would still carry the credential |
| (c) Extend `Authenticator.TokenRequest` with the credential | One interface | | The handshake answers a 401 challenge and runs after a first request: the credential would already have gone to the upstream |

**Choice:** (a). **Rationale:** [R-ANS-019](#r-ans-019--remote-repository-a-hub-behind-single-sign-on) needs the refresh token in a form body. `ExchangeRequest` receives it and returns the request; the engine
(`internal/proxy/credential_exchange.go`) refuses a realm on a host the hop policy would not give the credential to, exchanges before the
first request of the repository to the upstream's origin, keys the cached token by the format's key, the realm and the digest of the
credential (a rotated offline token needs a new exchange), and on a 401 of the upstream exchanges once more and sends the request once more.
A realm's 4xx is `upstream_auth_failed`. The request to the realm carries no `Authorization` header of the credential (the hop policy is told to add none): the realm receives the refresh token once, in the body. A mirror's discovery request (`Upstream.Get`) takes the same exchange. The lifetime is the realm's `expires_in` less 30 seconds. Revisit when a second format needs
a credential exchange: the interface is not Galaxy-specific.

**Applied in the spec:** R-ANS-019, architecture.md R-ARCH-008, ADR-191.

### Q-ANS-52 · The mirror lists by offset and plans from the version lists, and the version bounds cut before documents are read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `listing` walks the collection index 100 entries at a time with the cursor `{"offset": n}`; the plan reads the stored version-list pages and, newest first, the documents of the versions the bounds keep (chosen) | One request per index page and per kept version | No document is read for a version the engine would drop; the digest of every kept version is recorded by its fill | A pass reads the whole index even for a narrow pattern |
| (b) Narrow the index by the `namespace` filter of a literal prefix | Fewer index pages | Cheaper for `acme.*` | A second request shape, and the filter was verified on the public Galaxy only; a collection of a namespace in another case is missed |
| (c) Read every version document, then apply the bounds | Simple | | A document per version of a collection whose versions are dropped |

**Choice:** (a). **Rationale:** the public Galaxy lists 4,685 collections, 47 index pages, which a pass reads in seconds; the cost of a
document per version is the cost that matters. Revisit with (b) when a mirror's index walk is measured as the pass's dominant cost (H-846).
The role index is never read. The hub's index is listed with the exchanged token, as a fetch is (`Get` of the engine takes the same exchange, Q-ANS-51).

**Applied in the spec:** R-ANS-021.

### Q-ANS-53 · A file part with Content-Transfer-Encoding base64 is decoded while it is spooled

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Decode a `file` part that says `Content-Transfer-Encoding: base64` while it streams into the spool (chosen) | `base64.NewDecoder` over the part; the digest, the size limit and the inspection see the decoded bytes | It is what the real client sends: `prepare_multipart` of ansible-core 2.17 and 2.21 encodes the archive as base64 in lines of 76 characters (the first run of the e2e set against the local class answered 400 `sha256_mismatch` for every `ansible-galaxy collection publish`, because the digest was that of the encoded text); streaming, no buffering | A body is a third larger on the wire than the archive. `ansible.max_archive_bytes` and the repository's upload limit (R-STOR-004) are one limit of the spool, the smaller of the two, and both count the decoded bytes; the encoded text is bounded through the decoder (verified in `Ingest.Spool` of `internal/formathost/ingest.go` on 2026-11-23; test `TestR_ANS_008_TheArchiveLimitCountsTheDecodedBytesOfABase64Part`) |
| (b) Accept only raw parts | | Nothing to build | No real client can publish |
| (c) Ask the client to change | | | Not in our hands |

**Choice:** (a). **Rationale:** what a client sends is what the real client sends, which the e2e set shows; raw parts are read as well. Revisit if a client sends another transfer encoding (the multipart reader of the standard library decodes
quoted-printable by itself).

**Applied in the spec:** R-ANS-008.

### Q-ANS-54 · The netrc snippet is a command that appends the line

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A shell command: `printf 'machine %s login quader password %s\n' <host> "${QUADER_TOKEN}" >>~/.netrc` after `touch` and `chmod 600` (chosen) | The shell expands the reference | A netrc file expands no variable; the pasted file of the first version held the reference as the password, the client sent it as Basic in place of its Token header, and every request answered 401 (seen in the e2e set with ansible-core 2.17 and 2.21) | One more way to write a credential into a file, as the Debian snippet does for `auth.conf` |
| (b) A file snippet with the reference | | Matches the table of R-ANS-025 as first written | Never works |
| (c) A placeholder the reader replaces | | | A line that is wrong until edited |

**Choice:** (a). **Rationale:** the only form that works. The finding behind it is also a fact about the client: a netrc line for the host wins over the
`Token` header for every request, so the guide says to keep the token in it valid. Revisit if ansible-core stops preferring netrc.

**Applied in the spec:** R-ANS-025, R-ANS-015.

### Q-ANS-56 · Quader stores and shows the documentation of a collection: generated for a local publish, kept as received for a remote

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the owner asked for the documentation on 2026-11-11. galaxy_ng shows the README, the modules, the plugins and the roles of a collection
with their pages. The
documentation is not in the archive as such: galaxy-importer builds `docs_blob` at import, by running `ansible-doc` (Client and library behaviour
above). So the question is what Quader, which never ran a collection through an importer, can honestly offer for a **local** publish.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Local: generated by Quader at publish from the archive's text; remote: kept as received; virtual: the winner's (chosen) | R-ANS-033 to R-ANS-036 | The owner's own collections are local ones and the screen he asked for needs exactly this; no process is run; the three classes show the same screens | A parser to maintain; the result is weaker than ansible-doc's where a plugin takes options over from `ansible.builtin` (Q-ANS-9940) |
| (b) Local: only the README and the contents list (file names), remote: as received | No parsing | Cheap and cannot be wrong | The pages "Modules (8)" would open empty for a local collection: the screen exists to read what a module takes |
| (c) Pass through from an upstream only | Remote and virtual only | Nothing to generate | Nothing for a local repository, the class the owner publishes his collections to |
| (d) Run `ansible-doc` as the importer does | Exact output, fragments merged | Fidelity | A Python and ansible-core installation in the image, a process that loads plugin code of uploaded archives: rejected as a trust boundary (R-ARCH-028) and as a second runtime |

**Choice:** (a). **Rationale:** (b) and (c) leave the repository the owner uses without the feature, (d) puts uploaded code next to the server.
The galaxy_ng of the owner shows `doc_strings` null for every entry of `hans_fischer.common` 1.5.0: even there the pages hold what the
importer's environment could produce, so "the plugin's own DOCUMENTATION string, shown as written" is not below the reference. Revisit if the
owner finds generated pages too thin for his collections (then the fragments of `ansible.builtin`, Q-ANS-9940) or if a safe way to run `ansible-doc` exists.

**Applied in the spec:** R-ANS-033 to R-ANS-036, R-ANS-038.

### Q-ANS-57 · The documentation of a publish is generated in the inspection pass and written in the commit transaction

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) In `Inspect`'s pass; rows written by `OnCommit`; bounded and non-fatal (chosen) | R-ANS-034 | One read of the archive; version and documentation commit or fail together; the import task can carry the warnings; no state "documentation missing" after a successful publish | The publish request does the work under the 30-second deadline (H-843); inputs sit in memory |
| (b) A job after the commit | Documentation appears seconds later | The request stays as fast as today | A second read of the archive for every publish; a state between publish and documentation; the warnings have no task to go to |
| (c) On first read | Generated when a person opens the tab | Nothing is done for versions nobody reads | The request path reads and inflates an archive (H-853 again), a write in a GET |

**Choice:** (a). **Rationale:** the archive is already being streamed and digested; the documentation inputs are text files in it. Measured on the
public Galaxy: 833 entries and 3.5 MB of output for the largest collection, a median entry of 3.6 KB, so memory and time are small next to the
archive. The reindex job covers the other direction (versions published before, a changed generator). Revisit if a publish of a very large
collection comes near the deadline in practice (then (b) for the bounds above a size).

**Applied in the spec:** R-ANS-034, R-ANS-033.

### Q-ANS-58 · The generator scans the Python source for its documentation strings and decodes them as YAML nodes; it runs no ansible-doc

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A lexical scan for module-level `DOCUMENTATION`, `EXAMPLES`, `RETURN` string literals, plus YAML sidecars; YAML decoded into a node tree under the bounds of `meta/runtime.yml`; fragments not merged (chosen) | R-ANS-034 | No execution; what ansible-doc itself does for modules (it reads these strings from the source); bounded; deterministic; a leaf package with a fuzz target | A value built by an expression is not read; fragments are listed, not merged (merged since: Q-ANS-96, Q-ANS-9940); a string built in Python warns (Q-ANS-150) |
| (b) A real Python parser | Parse the module to an AST | Handles every literal form | A Go Python parser is a large dependency and a new untrusted-input parser for little gain |
| (c) Merge same-collection fragments too | Resolve `extends_documentation_fragment` of `plugins/doc_fragments/` | Closer to ansible-doc for collections that use their own fragments | The merge rules (options override, lists extend, per-key exceptions) are ansible-doc's to define; a wrong merge shows wrong parameters; the builtin and other collections' fragments stay unresolvable anyway |

**Choice:** (a). **Rationale:** a documentation string that is not shown is a visible gap, a parameter table that is wrong is a lie; (a) shows exactly
what the author wrote and names the fragments, (c) can be added later without changing the stored shape (`extendsFragments` already carries the names). Revisit
when an owner collection uses fragments for its parameters.

**Applied in the spec:** R-ANS-034.

### Q-ANS-59 · The documentation is derived tables, one row per entry, not a document per version

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `ansible_version_docs`, `ansible_doc_entries`, `ansible_doc_files`, and for a remote the small `ansible_doc_fetches`; derived, not exported (chosen) | R-ANS-033 | A page is a primary-key read; the tree never loads entry bodies; search is SQL; the same rows for generated and upstream entries; rebuilt from the archive or the stored document | Three tables; the remote's data exists twice (document and rows) |
| (b) One `jsonb` per version | The Galaxy's `docs_blob` as is | One write, one read | A page loads up to 6.5 MB to show 4 KB; no search without scanning; the whole document is rewritten on any change |
| (c) Only the stored remote document, parsed per request | No rows for remotes | No duplication | 6.5 MB parsed per page view and per search; two code paths (rows for local, parse for remote) |
| (d) Files in the blob store | An item per entry | Reuses the item store | Thousands of tiny blobs per version, garbage collection and reads for what a table holds |

**Choice:** (a). **Rationale:** the access pattern is "the tree of a version" and "one entry of it", both small, from a table of at most 5,000 rows
per version. The remote's duplication is bounded (a stored document is a cache and is evicted like any, the rows are the index); the rows are derived,
so a backup does not carry them (R-BAK-004's classes are untouched) and a restore rebuilds them with the reindex. Revisit if the rows of a mirror of
the whole public Galaxy are measured to cost too much (H-890).

**Applied in the spec:** R-ANS-033, R-ANS-029 (the tables are not exported).

### Q-ANS-60 · A remote's documentation is an ordinary metadata document of the engine, filled by the route and by a job; a screen never queries the upstream

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Verified in this repository: a format cannot enqueue a job (R-ARCH-008), but its data port can, in the fill transaction (`Reindex` of the Debian port
does); `MirrorHost.Background(ctx, repoID)` returns the upstream a data port's job uses, and its `Document` is the engine's metadata fetch with
`PrepareFill` and `OnFill` (`internal/formathost/mirror_host.go`), throttled by the mirror window. So no change of the remote contract is needed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The route is a normal engine document (`UpstreamRequest`, `PrepareFill`, `OnFill`, `Rewrite`); `OnFill` of the version document queues `ansible-docs-fill`, whose handler calls `Background(...).Document`; a mirror pass queues the same job; setting `fetchDocumentation` (default true) (chosen) | R-ANS-035, R-ANS-040, R-ANS-042 | One code path for the route, the job and the pass; the credential, egress, rate limit and flight rules are the engine's; R-API-029 holds (a screen reads rows); an operator can switch it off | An upstream request per version, 150 KB to 6.5 MB; the first view after an install may find `pending` |
| (b) On the first screen read | The UI read fills | Only what is read | A GET that fetches 6.5 MB from an upstream on behalf of a viewer, breaking R-API-029 and giving an anonymous reader a lever on the upstream |
| (c) Inside the fill of the version document | One flight | No `pending` state | Every client install waits for up to 6.5 MB it does not use (the reason `metadata.contents` is left out of the version document) |
| (d) Never for remotes | Local only | Nothing to fetch | The owner's virtual repository over a remote Galaxy shows nothing for most collections |

**Choice:** (a). **Rationale:** it adds an upstream request that today does not exist, so it is a setting, and the work is the engine's own kind. The mirror
rule follows "keeps what the patterns select" (Q-ANS-16): a mirror that serves the archive should serve the page. Revisit when the size of a full mirror with
documentation is measured (H-890) or the public Galaxy is found to rate limit `docs-blob/`.

**Applied in the spec:** R-ANS-035, R-ANS-040, R-ANS-042, R-ANS-026 (the setting); H-890.

### Q-ANS-61 · A virtual repository shows the winner's documentation; the screen names the repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The member that serves the version document serves the documentation; the operations take a `repository` and answer which one was read (chosen) | R-ANS-035, R-ANS-036 | The document and its documentation always agree (one first-match plan); members are not named to a caller who may not see them; no merge | A version in two members shows one member's text |
| (b) Merge the entries of all members | Union of entries | More entries | Entries of different builds of one version mixed: wrong, since versions are immutable per member and the digests may differ (R-ANS-022) |
| (c) Prefer the member with the richest documentation | Highest entry count | Better pages | A rule nobody can predict |

**Choice:** (a). **Rationale:** same rule as the version document and the archive. Revisit with Q-ANS-18.

**Applied in the spec:** R-ANS-035, R-ANS-036.

### Q-ANS-62 · The documentation is served at `docs-blob/` and the version document keeps leaving the plugin listing out

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A route `…/versions/<v>/docs-blob/` in the Galaxy's shape; `metadata.contents` stays out of the version document (chosen) | R-ANS-035; Q-ANS-10 stands | Another Quader or a Galaxy-compatible tool reads the documentation where it expects it; a Quader remote over a Quader repository works; installs read the small document as before | One more route in the frozen table |
| (b) No protocol route; the UI operations only | Smaller surface | Less to build | A remote over another Quader has no documentation; the route is nearly free once the rows exist |
| (c) Bring `metadata.contents` back into the version document | The Galaxy's full document | Same bytes as the public Galaxy | 848 KB for every `ansible-galaxy` install of a large collection; Q-ANS-10's reason is unchanged: no client reads it |

**Choice:** (a). **Rationale:** the correction to Q-ANS-10: the documentation was never a member of `metadata`; it is a sub-resource (verified on both servers), so
serving it separately costs a route and keeps Q-ANS-10's reason intact. Revisit with Q-ANS-10 (a client that reads `contents`).

**Applied in the spec:** R-ANS-004, R-ANS-017, R-ANS-035.

### Q-ANS-63 · The screens read three operations: a tree per version, a page per entry, a file per document; the search is a parameter of the tree

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `getPackageVersionDocs` (tree and search), `getPackageVersionDocEntry`, `getPackageVersionDocFile` under the package and version of R-API-029 (chosen) | R-ANS-036 | The screen already holds package and version ids; tree and entry sizes are small and cacheable; the wiki marker is one per operation | Format-specific operations under the generic package path |
| (b) Under the repository: `/api/v1/ansible/{projectKey}/{repoKey}/…` | Next to `listAnsibleImportTasks` | Fits the management operations of the format | The package screen is cross-repository; it would have to pick the repository first and the virtual winner by hand |
| (c) One operation returning the whole `docs_blob` | The protocol document | One call | Up to 6.5 MB per tab view; no sanitized prose |
| (d) Client-side search over the whole tree | The tree carries all text | No search request | The tree would carry every description (hundreds of KB); a second matching implementation |

**Choice:** (a). **Rationale:** the tree carries only names and short descriptions (about 100 bytes per entry), so the UI can show the tree at once; `q` runs in SQL
over one version's rows, so it can match descriptions and parameter names without shipping them. Revisit if search across collections is asked for (Deferred).

**Applied in the spec:** R-ANS-036; api-and-ui.md R-API-029 (a pointer).

### Q-ANS-64 · Plugin prose is the Ansible markup converted by Quader; Markdown goes through the README renderer; reStructuredText is not rendered

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Escape first, convert the macros `I() B() C() U() L() R() M() O() V() E() P() RV()` to `em strong code a`, then the README renderer's sanitizer (R-UI-008); Markdown by goldmark; no reStructuredText (chosen) | R-ANS-039 | The author's text never reaches a browser as markup; one sanitizer policy; the importer renders no reStructuredText either | A README in `.rst` shows no README tab entry |
| (b) Pass the upstream's `readme_html` and own-rendered HTML unsanitized | As received | Faithful | An upstream or a publisher can inject script into the UI origin |
| (c) A reStructuredText renderer | `README.rst`, `docs/*.rst` | More collections show a README | A large parser for a format the reference does not render |
| (d) Render the macros in the browser | The UI converts | No server work | A second sanitizer policy in the client (R-UI-008 has one, server side) |

**Choice:** (a). **Rationale:** R-UI-008 puts rendering on the server so one policy serves every client; the converter is a pure function with a fuzz target and the sanitizer
behind it is the second layer. A `.rst` README is reported as "no README" by the documentation tab, which is what the reference does, and costs the author a Markdown file. Revisit if
the owner's collections use reStructuredText. Where the sanitizer is reachable from is Q-ANS-66.

**Applied in the spec:** R-ANS-039, R-ANS-036, R-ANS-034 (the README choice).

### Q-ANS-65 · Bounds: entries, bytes and files per version, and a bound crossed never fails the publish

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 512 KiB per literal, 2 MiB per source, 1 MiB per entry, 5,000 entries and 16 MiB per version, 512 KiB and 64 per Markdown files; a crossed bound drops that part and warns (chosen) | R-ANS-031 | About 6 times the largest collection seen (833 entries, 3.5 MB; the largest entry 59 KB; the largest `docs-blob/` 6.5 MB); a hostile archive cannot fill the table; a collection is never lost for its documentation | A giant collection loses its tail (the entries are in alphabetical order by type and name; `truncated` says so) |
| (b) Refuse the publish | `invalid_archive` | Strict | `ansible-galaxy collection build` accepted it; the documentation is a convenience |
| (c) No bounds on the Markdown/JSON of a remote | Take what comes | Fidelity | The document bound (`MaxDocumentBytes`) already applies; the rows need the per-entry bounds |

**Choice:** (a). **Rationale:** the numbers come from the measurements in the verification table; the same bounds apply to the rows of a remote. Revisit when a real
collection hits one.

**Applied in the spec:** R-ANS-031, R-ANS-034, R-ANS-035.

### Q-ANS-66 · The Host gains a `Markup` capability, because a format may import neither the renderer nor bluemonday

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Verified in this repository: `internal/archtest/imports.go` (`formatAllowed`) lets a format import the contract, its catalog, the untrusted-content leaf, the
error kinds, configuration, observability and a few leaves; `internal/packages/readme` and every third-party HTML library are outside it. The README is rendered in
`internal/api/v1` (`ps.Readme`). The `docs-blob/` route is served by the format and holds HTML members.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A Host method `Markup() formats.Markup` (`Markdown`, `SanitizeHTML`), implemented over `internal/packages/readme` by the composition root, in memory by the kit, an error-returning `NoMarkup` by a bare Host (chosen) | R-ANS-039 | One policy for every surface; the format stays inside its import rule; the same pattern as `Vulnerabilities()` | A change of the contract (ADR-196) |
| (b) The format ships its own sanitizer | A second policy | No contract change | Two allowlists that drift; a new HTML parser in the format; the format of untrusted input becomes a security component |
| (c) The route serves Markdown and the client renders | `readme_md` members | No renderer | Not the Galaxy's shape (`html`); a tool that reads `docs-blob/` gets no HTML |
| (d) Add `internal/packages/readme` to `formatAllowed` | The format imports it | Smallest change | Opens the rule for one package and pulls goldmark and bluemonday into every format's dependency set |

**Choice:** (a). **Rationale:** the rule exists so that a format cannot reach what it should not; a capability is how the contract lets it. The sanitizer of
untrusted HTML is exactly the thing that must not exist twice. Revisit if a second format needs more than Markdown and HTML sanitizing.

**Applied in the spec:** R-ANS-039; [ADR-196](../../decisions.md#adr-196--the-host-gains-a-markup-capability-for-the-rendering-and-sanitizing-of-a-formats-documentation).

### Q-ANS-67 · The search runs in SQL: substring on the name, prefix on a `simple` text-search vector, every term must match

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `strpos(lower(name), term) > 0` or `search @@ to_tsquery('simple', 'term:*')`, a term by each of its words (Q-ANS-55510), ANDed, over one version's rows (chosen) | R-ANS-036 | No injection (terms become bound parameters of a built tsquery from alphanumerics only); finds identifiers and words; no stemming surprises | No ranking, no typo tolerance |
| (b) `ILIKE '%term%'` over name, description and options | Simple | Easy | Scans `doc` jsonb text; slower for 5,000 rows; escaping of `%` and `_` |
| (c) Filter in the browser | No request | Instant | Names only; the tree must carry all text |
| (d) A search engine | Ranking | Better | A new component for a table of at most 5,000 rows |

**Choice:** (a). **Rationale:** the corpus is one version (at most 5,000 rows, the measured largest 833). Revisit if search across collections is asked for.

**Applied in the spec:** R-ANS-036, R-ANS-033 (`search_text`).

### Q-ANS-68 · For a virtual repository the wiki check is asked for the repository addressed and for the winning member

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Both must allow; a member whose wiki the caller may not read is skipped like a member it may not read (chosen) | R-ANS-037, R-ANS-041 | A virtual repository cannot widen a member's wiki; its own level also counts; the first-match plan stays one plan | A caller may see a later member's documentation where the first member's wiki is closed to it, which equals what it sees for artifacts |
| (b) Only the virtual repository's | One question | Simple | A virtual repository would publish the documentation of a private member's wiki |
| (c) Only the member's | One question | The member owns its content | The virtual repository's own wiki setting would mean nothing |

**Choice:** (a). **Rationale:** it is the rule R-AUTHZ-008 applies to artifacts, applied to the second part. Revisit with R-AUTHZ-034's treatment of virtual repositories.

**Applied in the spec:** R-ANS-037, R-ANS-041.

### Q-ANS-69 · The wiki of the format `ansible` is the documentation and the README; the version document is not wiki

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Wiki: `docs-blob/`, the three operations, `metadata.docs`, the README (generic operation and `hasReadme`), `metadata.contents` and `docs_blob` if ever served; not wiki: the version document and its description and links, the lists, the archive, the import tasks (chosen) | R-ANS-037 | The version document is what `ansible-galaxy` reads to install; making any field of it wiki would break installs for a caller who may read the artifacts; the list is exact and testable | The one-line `description` is visible with the artifacts |
| (b) Everything the screens show besides the install panel | A wider wiki | More closed | Breaks installs or hides data a client needs |
| (c) Only `docs-blob/` | A narrower wiki | Simple | The UI operations would leak the same text |

**Choice:** (a). **Rationale:** the line follows R-AUTHZ-034's definition: documentation of a version's contents and READMEs. Revisit when R-AUTHZ-034 changes the definition.

**Applied in the spec:** R-ANS-037; [ADR-197](../../decisions.md#adr-197--a-formats-documentation-is-gated-by-one-call-the-wiki-check-and-never-by-the-artifact-check).

### Q-ANS-70 · The end-to-end rows are one per class in the set `ansible`, with a real collection and a browser journey each

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A row per class (local, remote on the stub, virtual) plus the wiki row, each with the real `ansible-galaxy` and a Playwright journey, in the existing set `ansible` (chosen) | R-ANS-046 | The three defects of F0 that integration missed were client behaviours; a set is cut by what it tests (CLAUDE.md) | Kind time for three journeys |
| (b) One journey against the local repository | Less | Cheap | The remote's job and the virtual winner are the parts integration cannot show with a client |
| (c) A new set `ansible-docs` | A leg of its own | Isolation | Sets are cut by what they test, and this is the format's |

**Choice:** (a). **Rationale:** the rows are cheap beside a kind boot and are the only proof that a real client's install and the screen agree. Revisit if the leg's time matters.

**Applied in the spec:** R-ANS-046.

### Q-ANS-71 · The renderer of the protocol document takes its own two-method Markup interface, which the Host's value satisfies

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `galaxydoc` declares `Markup` with the two methods it calls (`Markdown`, `SanitizeHTML`), and the Host's `formats.Markup` satisfies it structurally (chosen) | `RenderDocsBlob(d, m galaxydoc.Markup)` | `galaxydoc` stays a leaf (the layer rule allows the standard library, `errs`, the YAML module and the rows leaf); the same pattern as the matcher's `Adapter` (ADR-150) | Two interfaces with the same methods; a drift is caught by the compiler at the call, not at the declaration |
| (b) `galaxydoc` imports `formats` for `formats.Markup` | The plan's literal signature | One interface | `formats` is the edge layer; a leaf may not import it (R-ARCH-002), and the architecture test fails |
| (c) Pass two functions | `RenderDocsBlob(d, markdown, sanitize)` | No interface | Every caller builds two closures; the capability is no longer one named thing |

**Choice:** (a). **Rationale:** the plan's signature `RenderDocsBlob(d, m formats.Markup)` cannot compile in a leaf; the structural form keeps the call the plan describes (`RenderDocsBlob(d, rq.Host.Markup())`). Revisit if the Host's capability grows beyond the two methods.

**Applied in the spec:** R-ANS-035, R-ANS-039; [ADR-196](../../decisions.md#adr-196--the-host-gains-a-markup-capability-for-the-rendering-and-sanitizing-of-a-formats-documentation).

### Q-ANS-72 · The tree the port reads carries the counts per type before the search

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `rows.DocTree` carries `Counts` (entries per type before `q`) beside `CountBeforeQuery`, and the stored `Warnings` (chosen) | One query answers the tree and every count of R-ANS-036 | The groups' and types' `count` stay constant while one searches without a second call; the API groups from one value | A map in the neutral form |
| (b) A second port method `DocCounts` | Two reads per tree | The tree stays a list | Two queries that can disagree under a concurrent rebuild |
| (c) The API counts the entries it got | No port change | Nothing to store | With `q` the entries are the matches, so the counts before `q` are lost (R-ANS-036 forbids exactly that) |

**Choice:** (a). **Rationale:** R-ANS-036 requires the type and group counts to be those before `q`, and the plan's `DocTree` has only the total. Revisit if a count per type is not needed once the tabs are built.

**Applied in the spec:** R-ANS-036.

### Q-ANS-73 · The address of the documentation is the URL-map row of the version document's fill, and a recorded none keeps the route from asking again

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The fill of a version document records, as a URL-map row (R-REPO-043) of the path `collections/<ns>/<name>/docs/<version>.json`, the `href` plus `docs-blob/` when its host is the upstream's or an extra host and its path ends in `/versions/<version>`; `UpstreamRequest` derives the default address from the API root, which the row replaces; a version document without a usable `href` writes the fetch row `none`, and a fresh `none` row (younger than an hour) keeps the route and the job from asking the upstream (chosen) | R-ANS-035, R-ANS-042 | The engine already takes the address of a stored document from the URL map; no column, no migration; the href is never read from a request; a foreign host is never fetched | A request for `docs-blob/` before the version document was filled uses the derived address, which is on the upstream's origin |
| (b) `UpstreamRequest` reads the stored version document | The spec's first wording | One place | `UpstreamRequest(ctx, RemoteContext, path, variant)` has no access to a stored document or to the data port |
| (c) A column `docs_url` in `ansible_upstream_versions` (a migration) | A recorded address | Explicit | `UpstreamRequest` cannot read it either, and the migration numbers are owned by several tasks |

**Choice:** (a). **Rationale:** the stub's foreign-host case is the acceptance criterion; with (a) the stub counts no request. Revisit if a format-side read of stored documents is added to the remote adapter.

**Applied in the spec:** R-ANS-035, R-ANS-042.

### Q-ANS-74 · The virtual route walks the plan itself, local members first, and a member without documentation falls through to the next

Status: **Decided by the development agent** — selected from the options below. **Superseded in part** on 2026-12-26 by
[Q-ANS-5391](#q-ans-5391--the-first-member-that-holds-the-version-ends-the-walk-for-its-documentation): the walk stays the format's own, and a
member that holds the version ends it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `virtualDocs` takes the plan of the resolver (`Resolver.Plan`), orders the members by tier and position, asks the wiki check for the addressed repository and for each member, and serves the first member that has documentation: the rows of a local one, the stored document of a remote one through the engine (chosen) | R-ANS-041, R-ANS-037 | The check depends on the caller, so no document is shared between callers through the merged-metadata cache; a remote member the caller may not fill is served from the cache only by the engine | A member that holds the version and has no documentation does not stop the walk: a later member's documentation of the same number is served |
| (b) The merged-metadata cache with a `LocalDocument` for the docs path | First match like the version document | One code path | A document cached for one caller reaches another whose wiki check differs; the winner is not known to the check |
| (c) Stop at the first member that holds the version | Exact winner | Never mixes members | Needs the version document of every remote member first (a request each) |

**Choice:** (a). **Rationale:** correctness of the wiki gate outweighs the exactness of the winner. Revisit when the check gets a cacheable key.

**Applied in the spec:** R-ANS-041.

### Q-ANS-75 · The README of a generated set is named README.md and the generator reads the README at the root or in docs/

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The README is stored as the file `README.md` whatever the manifest called it (`collection_info.readme` names a Markdown file at the root or directly in `docs/`); a name that is not `.md` is the warning `readme_not_markdown`; a file of `docs/` with the name of the README is left out with a warning (chosen) | R-ANS-033, R-ANS-034 | The README is found by one name in the rows, the file operation and the protocol document (`collection_readme.name`) | A README elsewhere in the archive is not read |
| (b) A column that marks the README | A migration | Any name | The tables are the contract of R-ANS-033 |
| (c) Keep the manifest's name | `readme.md`, `docs/intro.md` | Faithful | The reader must know which file is the README |

**Choice:** (a). **Rationale:** the tap wants members before the manifest is read, so it keeps every Markdown candidate and `Build(readmeName)` picks. Revisit if a real collection keeps its README elsewhere.

**Applied in the spec:** R-ANS-033, R-ANS-034.

### Q-API-264 · The documentation operations resolve the repository from the version details, and `metadata.docs` is added by the details handler

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The operations read the version details of the caller's scope (`view.Service.Version`) and take its repositories, local before remote, a virtual repository from the members the virtual engine's plan of the version's archive path takes (claims, pin rules and patterns applied), in the order of their tiers; the details handler of the format `ansible` adds `metadata.docs` with the same resolution (chosen) | R-ANS-036, Q-API-263 | No new optional interface of the format contract and no new method of the view service; the same code resolves the tabs and the pages | `metadata.docs` costs the resolution per details request; a replica without the virtual engine answers a virtual repository's read 503 |
| (b) `DocsAnnouncer` on the view adapter and `Service.VersionRepositories` | The plan's contract | The core builds the member | A format-side optional interface (ADR-141 addition) and a second path for the same answer |

**Choice:** (a). **Rationale:** the plan asks to stop if the plan order cannot be had without a change to the core; it can be had from the details. Revisit when `metadata` members move behind the wiki check (`ViewData.WikiMetadata`).

**Applied in the spec:** R-ANS-036, Q-API-263.

### Q-ANS-76 · A remote repository's cache is listed by the generic rows and described by a row of the manifest that the commit of a fill writes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Generic rows only | `CommitFill` creates the package and the version and links the item | No table of the format | The package has no description, licence, dependencies or links, and the owner's task asks for them for every class |
| (b) `CommitFill` also writes the row of `ansible_collection_versions` from the manifest the inspection read (`PutCachedVersion`: no event, no tombstone, no claim) (chosen) | R-UI-020, R-UI-021, R-ANS-026 | The screens read one row for every class (`AnsibleViewRows`), so the Install tab, the links, Requires Ansible and the Dependencies of a remote's collection are what a local one's are; the manifest was read under the bounds of R-ANS-031 by `InspectFill`, nothing is read again; the row is deleted with the cached item | A cache entry is in the table of the local class; the code that reads it by class stays scoped by the repository (the reindex and the version documents run for local repositories only) |
| (c) Read the manifest of the upstream's version document | The version document has the same facts | No archive needed | The listing is by cached archive (Q-ANS-78), and the version document is not stored per version in a row |

**Choice:** (b). **Rationale:** the gap found by the real clients was that a remote's collection was not listed at all; the owner's task shows the same page for local, remote and virtual. Revisit if the table is split by class.

**Applied in the spec:** R-ANS-018, R-ANS-026.

### Q-ANS-77 · A virtual repository lists the collections of its remote members through the rows of the members

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The view lists the holders of a version through the topology: a virtual repository holds what its members hold, so the rows of Q-ANS-76 are listed under the virtual repository without a row of its own (chosen) | R-UI-020, R-ANS-022 | One mechanism; the integration test of `ansiblevirtual` proves it | A collection the remote member has not cached is not listed |
| (b) A row per virtual repository | Rows in the virtual repository | Explicit | A virtual repository stores nothing (R-REPO-018) |

**Choice:** (a). **Applied in the spec:** R-ANS-022, R-ANS-026.

### Q-ANS-78 · A remote version is listed when its archive is cached, not when its version document is filled

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The row is written by the commit of the archive's fill (chosen) | R-UI-020 | A listed version has a file, a size and a digest; the same moment as the other formats' caches | The documentation of a version whose archive is not cached is reachable by the protocol route only |
| (b) At the fill of the version document | Earlier | The documentation tab appears before an install | A version without a file |

**Choice:** (a). **Applied in the spec:** R-ANS-026, R-ANS-036.

### Q-ANS-79 · The eviction of a cached archive removes the generic version as the core does and leaves the format's documentation rows

Status: **Decided by the development agent** — selected from the options below. **Superseded** on 2026-12-26 by
[Q-ANS-5390](#q-ans-5390--a-removed-archive-takes-the-documentation-no-stored-document-stands-for).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The core's removal of the item stands (it leaves the generic version, Q-ANS-14850); the documentation rows stay until the repository or the cache is purged (chosen) | R-ANS-040 | No removal hook for a cache | A viewer can reach rows of a version that is no longer listed (they need the package id, which is gone) |
| (b) A `RemovalHook` for the remote class | Rows follow items | Clean | A hook for every eviction of a cache |

**Choice:** (a).

### Q-ANS-80 · The version document and a HEAD of an archive are probes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. That a request
naming exactly one version without fetching it starts its download is the owner's (2026-11-19,
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-065).

Context: the version document of a collection names one version and announces its archive's digest and size; `ansible-galaxy` reads it
and then fetches the archive itself. A role's archive has no version document; a `HEAD` of an archive names one file.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The version document (`GET` and `HEAD`) and a `HEAD` of a collection's or a role's archive; the content is the archive (chosen) | The owner's rule applied to the Galaxy's requests | A version a client resolved is fetched once, by whichever comes first; the flights collapse the client's own fetch with the background one | For `ansible-galaxy collection install` the background download overlaps the client's fetch and saves nothing |
| (b) Only a `HEAD` of an archive | Narrow | No overlap with an install | The version document is the Galaxy's request that names one version |

**Choice:** (a). The collection document and the version lists name every version and are none. **Applied in the spec:** R-REPO-065.
Code: `remoteVersion`, `remoteArtifact`, `remoteRoleArchive` in [handlers_remote.go](../../../internal/formats/ansible/handlers_remote.go).
Through a virtual repository the version document and a `HEAD` of a collection's archive are the probes of the member that serves the
archive, and a `HEAD` of a role's archive the probe of the member its id names ([repositories-and-proxy.md](../repositories-and-proxy.md#q-repo-367--a-probe-through-a-virtual-repository-starts-the-download-at-the-member-that-serves-it) Q-REPO-367): `virtualVersion` and
`virtualArtifact` in [handlers_virtual.go](../../../internal/formats/ansible/handlers_virtual.go). Tests:
`TestR_REPO_065_WhatAProbeOfTheGalaxyIs`, `TestR_REPO_065_WhatAProbeOfTheGalaxyIsThroughAVirtualRepository` in
[probe_test.go](../../../internal/formats/ansible/probe_test.go).

### Q-ANS-91 · A symbolic link that stays inside a collection is admitted and never followed

Status: **Decided by the coordinator of the run** (2026-11-23: admitted where it stays inside the collection, never followed); the details
by the development agent. It stands until the owner objects.

Context: the read of the public Galaxy on 2026-11-23 ([ansible-remote.md](../../developer/ansible-remote.md#a-read-of-the-public-galaxy-2026-11-23-a-measurement))
found that `ansible.posix` 2.2.2, one of the most used collections, could not be fetched through a remote: its archive holds ten symbolic
links below `tests/utils/shippable/`, and the reader refused every link. What the client does, read on 2026-11-23 in the source of
ansible-core 2.21.6 and 2.17.14 inside the repository's client images (`ansible/galaxy/collection/__init__.py`): the build
(`_build_collection_tar`) writes a symbolic link (`SYMTYPE`) for a file or directory whose real path stays inside the collection, with a
target relative to the link's directory, and lists it in `FILES.json` as a `file` with the SHA-256 of its target (or a `dir`); it writes
no hard link. The install (`_extract_tar_file`, `_extract_tar_dir`) creates such a link after `_is_child_path` with the link's name: the
target, joined to the link's directory and normalized, must stay below the collection's directory; it reads a link's content through
`tarfile.extractfile`, which is the target's, to check the listed digest. `ansible-galaxy role install` (`ansible/galaxy/role.py`)
extracts regular files and symbolic links whose name and target stay inside the role's directory.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An option of the core's tar reader admits a symbolic link whose target, resolved against its directory, is relative and stays inside the archive; the format keeps it as a name and its target and reads regular entries only; `FILES.json`'s digest of a link is compared with its target's (chosen) | `untrusted.ContainedSymlinks`, `Entry.Link`, `Entry.Target`, `untrusted.ResolveLink`; `ReadArchive`, `ReadFile`, `checkRoleArchive`, the signature check of R-SIG-031 | What the client builds and installs, Quader stores; nothing is ever read through a link; the bounds stay the core's | One more rule in the reader, switched on per format |
| (b) Refuse every link, as before | Nothing to change | Simplest | Collections the client builds and installs every day cannot be published or fetched |
| (c) Follow a link and read its target as the file | Like an extraction | The documentation would list a linked module | A reader that resolves names through links is the path to a file Quader never meant to read; two readers could disagree |

**Choice:** (a), with two rules the client's lexical check does not make and its build never needs: a target whose resolution passes through
another link before its last step, and an entry below a link, are refused (the rule of npm's
[Q-NPM-55](npm.md#q-npm-55--a-link-target-may-not-pass-through-another-link)); a hard link stays refused, as the build writes none. Since
[Q-ARCH-1597](../architecture.md#q-arch-1597--an-archive-holds-no-entry-a-client-would-write-through-one-of-its-links) the second rule is
the shared reader's, for roles and every format that admits links; the collection reader keeps its own for a link that comes after the
entry. The reader is the core's for every format (R-ARCH-028, R-ANS-031); only the Ansible Galaxy format switches the option on, for its
local, remote and virtual classes alike (the virtual class reads through its members). For the other formats:

| Format | Does Quader's reader meet link entries | What the client does | Change |
|---|---|---|---|
| npm | Yes, in the package tarball, with npm's own reader (`internal/formats/npm/tarball`), which already admits a contained link and refuses a chain (R-NPM-007, Q-NPM-18, Q-NPM-55) | pacote skips link entries on install (R-NPM-007, verified in npm 11.17.0's sources on 2026-10-28) | none |
| NuGet | The `.nupkg` is a zip; NuGet's reader (`internal/formats/nuget/nupkg`) does not look at an entry's mode, and the signature reader (`untrusted.NewZip`) refuses an entry marked as a link | `dotnet pack` and `nuget pack` write files, and NuGet's extraction writes every entry as a file: not read in their sources here | none: no client of the format writes a link entry |
| Debian | No: only the control archive is read, with `archive/tar`, and only `control` must be a regular file; the data archive, where packages hold their links, is never decompressed (R-DEB-034) | dpkg installs the links of the data archive | none |
| OCI | No: layers are stored by digest and never opened by Quader; the image scan's analyser reads them in its own unit (R-VULN) | the engines extract layers with their links | none |
| generic | No: a file is stored as it is and never opened | — | none |

**Rationale:** the format follows its client: what the client builds and admits on extraction, Quader stores and serves unchanged; what it
refuses, Quader refuses with a sentence that names the entry. Quader never needs a link's target, because the digest of the target is the
digest of a regular entry it reads in its own right. The client's own containment check protects the machine that installs; Quader adds that
it serves nothing whose links could leave the collection by the lexical rule. The development agent would revisit the extra rules if a
collection the client built were refused by them.

**Applied in the spec:** R-ANS-010. Code: `ContainedSymlinks`, `containedTarget` and `ResolveLink` in
[tar.go](../../../internal/formats/untrusted/tar.go); `ReadArchive`, `checkFiles`, `checkLinkSteps` in
[archive.go](../../../internal/formats/ansible/collection/archive.go); `ReadFile` in [file.go](../../../internal/formats/ansible/collection/file.go);
`checkRoleArchive` in [remote_fill.go](../../../internal/formats/ansible/remote_fill.go); `filesMatch` in
[ansible.go](../../../internal/signatures/scheme/openpgp/ansible.go). Tests: `TestR_ANS_010_*` in
[tar_links_test.go](../../../internal/formats/untrusted/tar_links_test.go),
[archive_links_test.go](../../../internal/formats/ansible/collection/archive_links_test.go),
[remote_role_links_test.go](../../../internal/formats/ansible/remote_role_links_test.go),
[publish_links_test.go](../../../internal/formats/ansible/publish_links_test.go) (unit), `TestR_SIG_031_ALinkOfACollectionIsCheckedByItsTargetsDigest`,
kit check 20 (a download is the stored blob), and the integration case in
[ansibleremote/links_test.go](../../../test/integration/ansibleremote/links_test.go).

### Q-ANS-92 · A collection version with a pre-release part is a pre-release on the screens

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.
It applies [api-and-ui.md](../api-and-ui.md) Q-API-433 to the format.

Context: the format has no exposure adapter that could say "is a pre-release"; the mirror's selection leaves a pre-release out unless
`includePrereleases` is set (R-ANS-021). `ansible-galaxy collection install` takes a pre-release only with `--pre` or
the exact version.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A semantic version with a pre-release part (a `-` before any build metadata, R-ANS-002) is a pre-release; build metadata alone is none (chosen) | The view adapter's `Prerelease` reads the version as `Compare` does | The rule the mirror and the client use; one parse | — |
| (b) No pre-releases | Nothing to change | — | The latest version on the screens is one the client does not install |

**Choice:** (a). **Rationale:** the semantic version says it, and the client acts on it. **Applied in the spec:** R-ANS-026,
[api-and-ui.md](../api-and-ui.md) R-API-029. Code: `Prerelease` in [view.go](../../../internal/formats/ansible/view.go); migration
[00126](../../../internal/meta/postgres/migrations/00126_version_prerelease.sql). Tests:
`TestR_API_029_ACollectionVersionIsAPrereleaseByItsSemanticVersion` (unit), kit check 11 (`TestR_ARCH_010_Conformance`, the sample holds
`2.0.0-beta.1`).

### Q-ANS-93 · An anchor is parameter- or return- and the path of names, and a generated version_added counts in its own collection

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

Context: R-ANS-048 gives every option an anchor, and a link of the documentation site to an option (`…/mount_module.html#parameter-src`) should
read the same in Quader. The site writes two anchors per row: `parameter-<path>` (the path joined by `/`) and a long one that repeats the
collection and the plugin.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `parameter-<path>` and `return-<path>`, the path joined by `/`, an alias an anchor of its own, as a fragment of the page's address (chosen) | `?doc=module/mount#parameter-retry/backoff/seconds` | The site's short anchor, so a reader who knows one knows the other; the address names the version and the entry already | A name outside `[A-Za-z0-9_-]` makes an anchor the converter does not link to (it stays code) |
| (b) The site's long anchor | `#ansible-collections-ns-coll-mount-module-parameter-src` | Equal to the site's second anchor | Repeats what the address says; longer to read and to share |
| (c) A query parameter `option=` | `?doc=…&option=src` | No fragment | Not how a reader links to a place in a page; the browser's own scrolling and history do not know it |

**Choice:** (a). **Rationale:** the short anchor is the site's, and a fragment is what a link to a place in a page is. For `version_added`:
ansible-doc counts a number without a collection in the collection it documents; for a local publish the generator is that reader, so
it does the same; an upstream's document was made by ansible-doc already and is shown as sent. **Revisit** when the site changes its anchors.
**Applied in the spec:** R-ANS-048, R-ANS-049.

### Q-ANS-94 · A link to the documentation is a page-relative address the server builds from names it found

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

Context: the prose of an entry is untrusted content of an uploaded or fetched archive, converted on the server and sanitized there
(R-ANS-039) and again in the browser. A link from `M()`, `P()`, `O()` or `RV()` must open an entry or an option of the same version, and
the page's address is the UI's (the version page's route, its tab and its search), which the server does not know.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Page-relative addresses of one grammar (`?doc=<type>/<name>`, `#parameter-<path>`, `#return-<path>`, or both), built by the server from the names it found in the tree and the entry; the sanitizer keeps a relative link only in that grammar, the browser's component only in that grammar and turns it into the page's address (chosen) | The server decides what is linked, the UI where the page is | Nothing of the text becomes an address: a hostile `M(javascript:…)` matches no name of the tree and stays code; the grammar admits no other parameter and no path | The UI and the server each hold the grammar (a test on each side) |
| (b) Structured references (`{kind, type, name, path}` per link) beside the HTML, rendered by the UI | No link in the HTML | The HTML holds no address at all | The prose is HTML with the links inside a sentence; a second structure would have to be woven back into it |
| (c) Absolute paths of the UI (`/ui/packages/ansible/…?doc=…`) | The server builds the whole address | The link works without the UI's help | The server would know the UI's routes, which change (the version page moved on 2026-11-25) |

**Choice:** (a). **Rationale:** the address is built only from names the server validated against the version's own rows, and the one
grammar is what both sanitizers keep, so the converter is not the weak point. **Revisit** when the documentation is shown outside the
version page. **Applied in the spec:** R-ANS-039, R-ANS-048. Code: `docgen.PageLink`, `keepPageLink` in
[ansible_docs.go](../../../internal/api/v1/ansible_docs.go), `Renderer.SanitizeHTMLLinked`, `DOC_LINK` of
[package-readme.ts](../../../web/src/app/views/packages/package-readme.ts).

### Q-ANS-95 · Examples are highlighted by a tokenizer of the web application, not a library

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A tokenizer of the web application for the YAML Ansible writes, Jinja included, drawn as text in spans (chosen) | `shared/yaml-highlight.ts`, about 250 lines | No dependency; no HTML built from the text; the colours are the code tokens whose contrast a test holds | Ours to keep; not a full YAML grammar (anchors, tags and multi-line flow keys are plain text) |
| (b) A highlighting library (highlight.js, Prism) | A new dependency | Many languages | A dependency for one language; most return HTML strings, which would have to be bound as HTML |
| (c) The code window's tokenizer (`shared/code/code-syntax.ts`) | One tokenizer | One place | It reads one-line snippets of configuration: no block scalars, no Jinja, no numbers or booleans, and its colours mark a reader's values |

**Choice:** (a). **Rationale:** an example of a module is YAML with Jinja and block scalars, which (c) does not read, and (b) adds a
dependency and HTML. **Revisit** when a second page highlights YAML: then the code window's YAML moves onto this tokenizer. **Applied in the
spec:** R-ANS-050.

### Q-ANS-96 · A fragment of the collection is merged as ansible-doc merges it, from the literal of its class

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: Q-ANS-58 left fragments unmerged and named option (c) of it for later; the owner's "Galaxy vollständig und ebenbürdig ersetzen" makes
the documentation site the measure, which merges them. A fragment is a Python class whose attributes are YAML strings.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Merge the collection's own fragments by ansible-doc's rules, read from the literal attributes of `class ModuleDocFragment` by the scanner; the entry's option keeps its place, the fragment's follow (chosen) | `fragments.go` | What ansible-doc shows, proven against its output for the same files; nothing is executed; one fragment serves every entry | A fragment computed in Python is not read; it warns `docs_fragment_not_read` |
| (b) As (a), with the options sorted by name, as the documentation site lists them | — | The site's order | Quader's tables keep the source's order everywhere else, and a remote's entry (ansible-doc's JSON) is in (a)'s order: the two classes would differ |
| (c) Also fetch fragments of other collections from repositories this installation holds | — | `community.general.*` fragments merged | A publish would depend on another repository and on the reader's rights to it; `ansible.builtin` is not in any repository. Done since at the read, not at the publish: Q-ANS-9940 |

**Choice:** (a). **Rationale:** it is the measure's behaviour for what the archive holds, and the order is the one a remote's
upstream sends. **Revisit** when the owner wants `ansible.builtin`'s fragments (a bundled copy of ansible-core's fragments, then a
version question). **Applied in the spec:** R-ANS-034, R-ANS-051.

### Q-ANS-97 · A role's entry points are groups of its page, with the tables of a plugin's options

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The entry points in the role's stored documentation (`doc.entry_points`, options with `suboptions`), answered as `entryPoints` of the entry and drawn as one group per entry point with the two-column tables; anchors `parameter-<entry point>--<path>` (chosen) | One page per role, as the site's | The site's anchors; the tables, anchors and links of A1 serve unchanged; the role's README stays on the same page | A role with many entry points is a long page (one scrollbar, R-UI-215) |
| (b) A page per entry point (`?doc=role/web:main`) | The site's own split for some roles | Short pages | A new kind of address in the grammar of Q-ANS-94 for a split the site does not make (its role page lists every entry point) |
| (c) Argument specs as a code block of YAML | — | Nothing to shape | Not searchable, no anchors, unlike every other option on the page |

**Choice:** (a). **Rationale:** the documentation site shows one page per role with a section per entry point, and the option tables
exist. Anchors and plain aliases in argument specs are expanded within the node bound (ansible-doc reads them). **Revisit** if a role's page with many entry points is
too long to read. **Applied in the spec:** R-ANS-036, R-ANS-048, R-ANS-052.

### Q-ANS-98 · The changelog is read from the archive into a table of its own, and changelog.yaml is rendered as escaped Markdown

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below. **Confirmed by the owner's rule** of
2026-12-04, after (c) had been built and was rejected: "ein markdown welches nur in einer Sprache angeboten wird, wird nicht partiel
übersetzt. Quader bleibt in der eigestellten Sparache, aber das Markdown wird im original angezeigt. Gibt es optionen, das Markdown auch
in der eigestellten Sprache auszuliefern, tut wird das." The headings are the collection's antsibull-changelog's, with the titles of its
`changelogs/config.yaml` (they are not translated); the page around the changelog is in the reader's language
(R-UI-008).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A table `ansible_changelogs` per version, written at a publish, at a remote's fill and by the reindex, with a row `none` for an archive without; changelog.yaml rendered by the server to Markdown as antsibull-changelog writes it, every character of an entry and of a title escaped, then served through the README renderer (chosen) | `changelog.go`, migration `ansible_changelogs` | A remote shows it although the upstream's docs-blob has none; one renderer and sanitizer for every Markdown; the record `none` keeps the start-up check from reading an archive twice; the changelog reads as its author's tooling wrote it | — |
| (b) A file of `ansible_doc_files` | No table | — | A remote's files are the upstream's and are replaced when its docs-blob is fetched; the changelog would vanish or have to be merged back |
| (c) The structure of changelog.yaml as JSON, the headings titled by the web application in the reader's language | — | Headings in the reader's language | Translates part of an author's document, against the owner's rule |

**Choice:** (a). **Rationale:** it is the one form that serves both classes and all three sources through the operations that exist, and
it shows the author's document whole. **Applied in the spec:** R-ANS-033, R-ANS-044, R-ANS-053, R-UI-008.

### Q-ANS-99 · The task describe queues the reindex of what an older generator made

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: a raised `docgen.Version` changes what a local version's documentation holds. A reindex an operator starts (R-REPO-016) or a restore
queues rebuilds the rows. The task
`describe` (Q-NPM-92, R-OPS-019) is the one mechanism that queues describe work by itself: at a worker's start while work is left,
daily, and at an operator's call, bounded.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An entry of the task `describe` (`ReindexPort`): a batch selects the local and remote Ansible Galaxy repositories after the cursor (by id) with a version whose changelog row is missing or older, or whose generated rows are older, than `docgen.Version`, and queues `ansible-reindex` for each, at the task's priority (chosen) | One mechanism with the task's bounds | The bounds, the cursor, the daily run and the operator's run are the task's; a second start finds nothing | The unit is a repository, not a version: one job may read many archives |
| (b) A start-up rule of its own that queues the reindex of every such repository at once | — | Nothing to share | A second mechanism beside the task; no bound on how many jobs one start queues |
| (c) Leave it to the operator's reindex | — | Nothing to build | A local collection keeps its old documentation, and a remote shows no changelog, until someone acts |

**Choice:** (a). **Rationale:** a local collection must not keep its old documentation until someone acts, and two mechanisms that queue
describe work at a start are one too many. The unit is the repository because the reindex is the job that reads its archives and is
bounded in itself: it coalesces on the repository's key (the key of an operator's reindex, R-REPO-016), walks the versions in batches of
25 with a checkpoint and writes one transaction per version, and reads each archive once under the bounds of R-ANS-031. **Bounds on an
installation with thousands of collections:** a batch queues at most 100 repositories (the task's `Batch`), a run at most 1,000, and none
while 200 describe jobs of every kind wait (`MaxPending`, which counts `ansible-reindex` too); the jobs run at the task's priority 200,
after a publish's or a fill's work. One job costs a read of every stale archive of its repository (the archive streamed through the
generator once; a cached archive of a remote only for its changelog), so the cost follows the stored versions, not the number of
collections in a call. A version without any documentation is selected by the reindex again (it has no row of `ansible_version_docs`) but
does not make its repository stale for the task, so the task does not requeue a store whose archives hold none. **Revisit** if a
repository with tens of thousands of stale versions keeps one job busy too long (then a job per batch of versions). **Kept on 2026-12-10** ([Q-ARCH-341](../architecture.md#q-arch-341--code-shaped-only-by-the-compatibility-rules-is-cleaned-up-the-cluster-minimum-version-stays)):
the entry follows `docgen.Version`, which every change of what the generator makes raises: it rebuilds what the running release stored with the generator before, and is no path for an earlier release's data. **Applied in the
spec:** R-ANS-044, R-ANS-053; [operations-and-observability.md](../operations-and-observability.md) R-OPS-019.

### Q-ANS-110 · Roles are readable through a remote and published inside a collection

Status: **Decided by the owner on 2026-11-25** — option (b), the favourite (his words: "überall
Favorit. Genau so umsetzen wie dort im Fav beschrieben").

Context: a role is the older way of sharing Ansible content, a folder in a GitHub repository the Galaxy only points to (R-ANS-014). A remote
installs roles by translation (R-ANS-020), and a cached role is `role/<id>`, which says neither its name nor its README; nobody can publish a
role into Quader, because `role import` asks the Galaxy to fetch from GitHub.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As built | Nothing to do | No cost | The screen stays unreadable for roles |
| (b) Roles readable through a remote (chosen) | Name, description, README, versions and `role search` pass through; publishing stays with collections; a role can be put into a collection's `roles/` folder, which Ansible itself recommends since 2.10 | It makes what is used readable and builds no path no client takes | One table, one e2e case |
| (c) Also a local upload of a role archive | Quader invents an upload | Teams that publish roles to a hub of their own could publish to Quader | No client sends such an upload (galaxy_ng serves roles only as an import from GitHub), and a role carries no name, version or digest of its own (R-ANS-014) |

**Choice:** (b). **Applied in the spec:** R-ANS-014, R-ANS-020, R-ANS-056, [H-856](../../security/ansible-remote.md#h-856--the-patterns-of-a-remote-see-a-role-by-its-id-and-not-by-owner-and-name).
If his teams still publish roles to a hub of their own, (c) comes back to him as a decision.

### Q-ANS-111 · A role's README is fetched by the documentation job once per commit of a role with a page

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

Context: the Galaxy answers a role's README at `v1/roles/<id>/content/` as the HTML it rendered (R-ANS-056). A fill may not ask the upstream
inside its transaction (R-ARCH-019), and a screen never makes Quader query an upstream (R-ANS-039).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The content document is a metadata document of the role's package, fetched by the job ansible-docs-fill when a role has a page and no README for its commit; its fill writes the README (chosen) | The archive's fill and a lookup that names another commit queue it | One path for a collection's documentation and a role's README; one request per role and commit; a role only looked up (`role info`) costs nothing | The README arrives a moment after the first install |
| (b) Fetch it at every lookup | The lookup's fill queues it | Fresh | A request per lookup, also for roles never installed |
| (c) Read it through when the page is opened | No storage | Always current | A screen would make Quader query the upstream, and the page could not be read offline |

**Choice:** (a). **Rationale:** the README changes with the role's commit, which the lookup names; a role with a page is one a client
installed. Revisit if the Galaxy answers a README's own validator. **Applied in the spec:** R-ANS-042, R-ANS-056.

### Q-ANS-112 · Role search passes through and keeps what the caller may see

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The client's bounded words pass through the engine's Volatile pass-through; the answer keeps the hits whose package the patterns admit, the rules deliver and the caller may read (chosen) | As NuGet's forwarded search keeps its results (R-NUGET-016) | The upstream's ranking and paging; a hit the client lists is one it may install, the others are not named | `count` and a page can be short by the hits left out (R-ANS-056) |
| (b) Pass the answer as it came | Simplest | — | Names roles the repository refuses, and the upstream's addresses |
| (c) Search the roles a remote cached | No upstream request | Offline | Finds almost nothing: a remote holds the roles its clients installed |

**Choice:** (a). **Applied in the spec:** R-ANS-056.

### Q-ANS-113 · A role cached before is named by its next lookup, and no pass fills it

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

Context: a cached role archive has its package and a lookup's facts from the lookup (R-ANS-056). Quader has no installation that must keep working (pre-alpha). The task `describe` describes npm and Debian versions cached earlier from what is
stored; a role's facts are the upstream's lookup, which a maintenance task would have to ask the upstream for.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No pass: an archive filled again records its package, the next lookup of a role writes its facts, renames its package and queues its README (chosen) | What a client does fills it | No request to the upstream that no client caused | A role cached before stays off the list until its archive is filled again |
| (b) A step of `describe` that records the package of every cached role archive and asks the upstream for its lookup | Everything at once | Complete | A loop of requests to the Galaxy, and a migration path the owner's rule of no backward compatibility forbids |

**Choice:** (a). **Applied in the spec:** R-ANS-056.

### Q-ANS-114 · A role's install snippets are its own and name it by its display name

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

Context: the server owns the snippets (R-API-030), and the install command of a version's page is the first install snippet of the
client. `ansible-galaxy role install` names a role `<owner>.<name>`, which is the display name of the package `role/<id>`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An install template declares the package names it is for (`Packages`, a prefix of the normalized name); for a package it claims, the unprefixed install templates are left out and the package is written by its display name, read in the caller's scope (chosen) | `ansible-galaxy role install <owner>.<name>,<version>` and a `requirements.yml` with `roles:` | Every format may have kinds of packages with commands of their own; the name is the one the client knows | A contract field (ADR-285) |
| (b) The page builds the command | No server change | — | The server owns the snippets (R-API-030) |

**Choice:** (a). **Applied in the spec:** R-ANS-025, R-ANS-056, [api-and-ui.md](../api-and-ui.md) R-API-030.

### Q-ANS-115 · A role is looked up in the tab Upstream by the name the rules see

Status: **Decided by the development agent** on 2026-11-25 — selected from the options below; it stands until the owner objects.

Context: the refusal of a rule names `role/<id>` and sends the person to the tab Upstream (`…/upstream?name=role%2F16`), whose lookup has to
find a role.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The catalogue's lookup of `role/<id>` lists every version of the role's list whose archive is on the upstream's origin or on a host of the repository's `extraHosts`, newest first by its date, and a download from the tab names the version's archive (chosen) | The rules' switch, ranges and downloads work for a role | The link of the refusal leads somewhere; one name for a role everywhere a rule is made | The tab showed `role/<id>`, not the owner and name, until Q-ANS-169 ([H-856](../../security/ansible-remote.md#h-856--the-patterns-of-a-remote-see-a-role-by-its-id-and-not-by-owner-and-name)) |
| (b) Roles stay out of the tab | Nothing | — | A role can be blocked by an API call only |

**Choice:** (a). **Applied in the spec:** R-ANS-047, R-ANS-056.

### Q-ANS-120 · A collection is found by the full-text configuration of the documentation search

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The documentation search's configuration over namespace and name, tags and description, as an expression index (`ansible_collection_versions_search`, migration 00138, built concurrently, no row written) that the statement repeats word for word and reads first (chosen) | `simple`, prefix words, weights A, B, C | Galaxy's four fields; one configuration for both searches; 8 ms with 50,000 collections | The expression stands twice, in the migration and the statement |
| (b) The same vector built per row | No migration | Simple | 447 ms with 50,000 collections, measured on 2026-11-26 |
| (c) A substring of the description, as before | — | Nothing to build | No tags, no namespace, no word order, no rank, no index |
| (d) A stored generated vector column with its index | A column of every row | One expression | A rewrite of the table for what an expression index gives |

**Choice:** (a); the measurement of (b) decided it. **Revisit** when a word that most collections hold must be fast:
then a bound of the matches ranked (H-2157). **Applied in the spec:** R-ANS-057. **Since migration 00172** the vector is (d): the
`simple` dictionary lowers ASCII letters only, so the vector is built of words Quader folded and stored with the row
([ha-and-helm.md](../ha-and-helm.md) Q-HA-511); the index reads the column.

### Q-ANS-121 · The package list ranks by the name first and by the format's rank within it

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A sort `relevance`: 3000 a name equal to the text, 2000 one that starts with it, 1000 one that holds it, plus the format's rank 0 to 999 (chosen) | An optional `formats.ViewRanker` (ADR-287); a format without it ranks 0 | Every format ranks by the name; Ansible ranks its fields; a cursor of integers | The weights are ours |
| (b) `ts_rank` alone | — | Galaxy's measure | A name equal to the text can rank below a description that repeats it; other formats have no rank |
| (c) No rank, the name's order | — | Nothing to build | The owner's "finding as on Galaxy" asks for a rank |

**Choice:** (a). **Rationale:** a reader who types a collection's name expects it first. **Revisit** when a format's own search (NuGet's,
npm's) ranks by downloads. **Applied in the spec:** R-ANS-057, R-API-029.

### Q-ANS-122 · Signed is a verified signature of the latest version

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The latest visible version carries a signature that verifies (`verified_internal`, `verified_public`, R-SIG-009) (chosen) | The badge's rule in SQL, the trust row of the repository's project else the installation's | The badge a hit shows and the filter say the same | Stricter than the Galaxy's `is_signed`, which counts any signature |
| (b) Any signature of any visible version | — | Galaxy's word | A hit marked signed whose latest version is not, and an untrusted signer counted |
| (c) Any signature of the latest version | — | Closer to Galaxy | An invalid or untrusted signature passes the filter |

**Choice:** (a). **Rationale:** Quader verifies; a filter that passes what the badge calls untrusted would mislead. **Revisit** if the owner wants
the untrusted state found too. **Applied in the spec:** R-ANS-057.

### Q-ANS-123 · A hit's tags are links that filter by one

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Links: in a project the list filtered by the tag (`keyword`), across projects the search for it; five shown, "+N" (chosen) | `PackageTags` | Galaxy's chips are a way into the search; the filter exists | A list row grows by a line |
| (b) Text | — | Quieter | A tag the reader sees and cannot follow |
| (c) Not shown in a hit | — | As before | The owner's list names tags in a hit |

**Choice:** (a). G3 put the tags on the version page as chips with the same component, every one of them there, and a tag of a list
filters by the format of its row too (`?format=ansible&keyword=…`, [api-and-ui.md](../api-and-ui.md) R-UI-221, Q-UI-1312). **Applied in the
spec:** R-ANS-057.

### Q-ANS-124 · The filter deprecated is the deprecation's, and reads the same latest as signed

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The filter `deprecated` of R-API-085 and `signed` read one latest visible version, picked once in the list's statement; both under State in the drawer (chosen) | `PackageViewList` | One rule of "latest" for both; a list without either reads nothing more | — |
| (b) Each filter picks its own latest | — | Independent | Two rules that can disagree on a package's latest |
| (c) A filter of its own for collections | — | Galaxy's word | A second filter beside the one every format has |

**Choice:** (a). **Applied in the spec:** R-ANS-057, R-API-085.

### Q-ANS-125 · The documentation is searchable across the newest version of every collection

Status: **Decided by the owner** on 2026-11-25 (option (b): "überall Favorit. Genau so umsetzen wie dort im Fav beschrieben").

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Inside one version, as before | — | Nothing to build | "Which collection has a module for firewalld" has no answer |
| (b) Across the newest version of every collection the reader may read, from the global search, with the entry as the hit (chosen) | One query over rows that already have a search index; no new storage | The question an Ansible user has; more than Galaxy | — |
| (c) Across every version | — | Older modules found | Hits repeat per version; the cost grows with history |

**Applied in the spec:** R-ANS-058, R-UI-097, R-UI-098, R-API-060.

### Q-ANS-126 · The wiki gate is decided per version before an entry is read

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The newest versions are read, each kept only where the reader may read its wiki, and only their entries are searched (chosen) | `ReadScope.MayReadWiki` per version, then one statement | Nothing of a hidden collection is read, found or counted | The newest versions of the scope are read once per search |
| (b) Search, then drop the hits of a hidden wiki | — | One statement | Pages and `more` would count what is dropped |

**Choice:** (a). **Applied in the spec:** R-ANS-058.

### Q-ANS-127 · The search starts at the index of the entries; no new storage

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The versions with a match through `ansible_doc_entries_search` first, then the newest version of each of their collections, then the entries of those (chosen) | 5 statements; 22 ms for a rare word with 200,000 entries | A collection without a match costs nothing; the existing index | An entry is found by the start of a word only |
| (b) The newest version of every collection first, then their entries through the primary key, each checked against the terms | The first build | Finds a name that holds the text inside a word | 770 ms with 2,000 collections of 100 entries among 50,000: every collection and every entry read |
| (c) An index over `(repo_id, name)` and the vector together | A migration | Fewer rows for a rare word | (a) already reads few |

**Choice:** (a), after the measurement of (b) on 2026-11-26; no migration. **Revisit** when a word that most entries hold must be fast
(H-2157). **Applied in the spec:** R-ANS-058.

### Q-ANS-128 · A hit opens the entry in the newest version, and the name ranks first

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The package's own address with `?doc=<type>/<name>`; a name equal to, starting with, holding the text first (chosen) | The address R-ANS-049 built | The page the hit was found in; no address of a version | — |
| (b) The version's address with `?doc=` | — | Exact | The same version, since the hit is the newest; a longer address |

**Choice:** (a). **Applied in the spec:** R-ANS-058.

### Q-ANS-129 · The upstream's tags, downloads and signed state are optional members of every format's catalogue

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `discover.Popularity` in `Hit` and `PackageInfo`, each member only where the upstream's answer carries it; the count named "downloads at the upstream" (chosen) | Galaxy fills them; a search hit has no count because the search answers none | One shape for every format; no request per hit | A hit of the search shows no count while a namespace's listing does |
| (b) One request per hit for the collection document's count | 50 requests a page | A count on every hit | The budget of the catalogue (R-CUR-008) |
| (c) Ansible members only | — | Smaller | Another shape per format; npm and NuGet would add theirs |

**Choice:** (a). **Applied in the spec:** R-ANS-047; ADR-287.

### Q-ANS-140 · The screens' publish sends the archive to the client's publish route with a token the management API issues

Decided by the development agent — selected from the options below; it stands until the owner objects. Context: an upload was asked for on the
screen that runs the same checks as the Galaxy route with the reader's principal. The chart runs the management
API on the role `api` and the protocols on the role `packages` (R-ARCH-001); `api` builds no format host and asks no upstream, and the
shadowing probes of a first version are `packages`' ([architecture.md](../architecture.md) Q-ARCH-294; Q-ARCH-301: an operation that
needs the remote engine "belongs on `packages` or on a `worker`, not on `api`"). `packages` holds no session store, and the protocol paths
ignore a session cookie for a write (R-AUTH-001 item 3). A management request handed to the publish route in process would answer `503` on a replica of the role `api`, because the dispatcher it needs exists only on the filling roles.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `api` issues the session a token of five minutes for this repository; the browser publishes with it on the client's route, `packages` serves it, and the dialog revokes it then (chosen) | Four calls: the token, the publish, the task, the revocation | Every check, the shadowing probes included, is the client's on the role that may make them; no role gains a part; the session stays on `api`, `packages` sees a token, as the owner's trust cut has it (ADR-155) | A short-lived credential in the page's memory; it is in the caller's token list until it is revoked; the page's endpoint must serve the `packages` family (Q-EP-25990) |
| (b) The management operation hands the request to the publish route in process | One call | One road in code | Works on `web` and `all` only; on `api` there is no dispatcher |
| (c) Build the format host and the remote engine on `api` | One call | Works everywhere | `api` would fill caches and ask upstreams, against Q-ARCH-294; with the read-only view only, the shadowing check of every first version a remote could serve fails closed |
| (d) `api` stores the archive and a job on a `worker` publishes it | The task becomes waiting and running | No credential in the browser | A new job kind, task states and a schema change; a publish is no longer processed in the request (Q-ANS-8) |
| (e) The session cookie on the protocol's publish route | One call | — | Opens the protocol paths to a browser's ambient cookie for writes, and `packages` has no session store |

**Choice:** (a). **Revisit** if the owner wants no token in the page: then (d). **Applied in the spec:** R-ANS-061; the operations
`createUploadToken` and `getAnsibleImportTask`.

### Q-ANS-141 · The dialog reads the task through the management API, and reads a Galaxy refusal as a problem

Decided by the development agent — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The task by `GET …/ansible/imports/{taskId}` with the session; a refusal of the publish route, in the Galaxy shape, read as a problem with the management API's code (chosen) | One shape for the screens | The error notice reads every failure as R-UI-216 says; the task is the management API's `AnsibleImportTask` the tab Import log reads | The client maps the Galaxy codes that carry the prefix `ansible_` |
| (b) The task at the Galaxy task address with the upload token | No new operation | — | A second shape of the task in the browser, and the token used past its purpose |

**Choice:** (a). **Applied in the spec:** R-ANS-061.

### Q-ANS-142 · The name and the version come from the manifest, and the file name is not compared

Decided by the development agent — selected from the options below; it stands until the owner objects. Context: Galaxy's upload refuses a
file name that is not `namespace-name-version` in the browser, and its importer refuses a file name that disagrees with the manifest.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The manifest alone; the file name is shown and not read (chosen) | `acme-tools-1.0.0 (1).tar.gz`, as a browser names a second download, publishes | The server decides from what it verifies (R-ANS-010); nothing of the archive is parsed in the browser | A misnamed file is not caught by its name |
| (b) Refuse a file name that disagrees, as Galaxy | — | Galaxy's behaviour | Refuses a correct archive for a name the browser gave it; the name proves nothing |

**Choice:** (a). **Applied in the spec:** R-ANS-061.

### Q-ANS-143 · The import warns of what Galaxy's importer checks without running a program, and refuses nothing for it

Decided by the development agent — selected from the options below; it stands until the owner objects. Context: the owner's task of
2026-11-25 ("die Galaxy vollständig und ebenbürdig zu ersetzen") asks for the changelog's warning and for the importer's other checks that are
one line each. galaxy-importer (read on 2026-11-26) warns of a missing changelog and refuses an archive
without a README (where it runs ansible-doc), without `requires_ansible` and without a licence.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Warn of the four, refuse nothing (chosen) | Messages of level `WARNING` in the import task | A collection `ansible-galaxy collection build` made is stored as before; the publisher learns what Galaxy would say; the client prints the messages | A team that wants Galaxy's strictness gets advice, not a gate |
| (b) Refuse where Galaxy refuses | A failed task for a missing README, `requires_ansible` or licence | The same verdict as the hub | Archives stored today would be refused tomorrow; Quader is the store of what a team built, and the checks say nothing of whether it works |
| (c) Only the changelog's warning | The plan's one line | Smallest | Leaves the other three unsaid, although each is a line |

**Choice:** (a). The checks that run a program (ansible-lint, ansible-doc) stay out (R-ANS-034, Q-ANS-58); an SPDX check, the sanity ignore
files and the execution environment's files are more than a line (H-2183). **Revisit** when the owner asks for a gate on these facts: it would
be a setting of the repository, in the detail view. **Applied in the spec:** R-ANS-062.

### Q-ANS-144 · A changelog in docs/ is a changelog, and the generator version is 4

Decided by the development agent — selected from the options below; it stands until the owner objects. Context: galaxy-importer finds a
changelog also as `docs/CHANGELOG.md` and `docs/CHANGELOG.rst`; the finder of R-ANS-053 looked at the root and `changelogs/` only, so the warning
of R-ANS-062 would have named a collection whose changelog Galaxy finds.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The finder reads docs/ too, the root's first; `docgen.Version` 4 (chosen) | One finder for the tree and the warning | The page shows the changelog the warning looked for; the reindex reads the changelogs of versions an older generator recorded as none | Every stored version is read again once after the upgrade |
| (b) The warning looks in docs/, the finder does not | Two lists of places | No reindex | A collection is told it has a changelog that its page does not show |

**Choice:** (a). The rebuild needs no act of an operator: a worker that starts after the upgrade queues the task `describe`, which
queues the reindex of every local and remote repository whose versions an older generator made (R-ANS-044,
[Q-ANS-99](#q-ans-99--the-task-describe-queues-the-reindex-of-what-an-older-generator-made)), under that task's bounds. **Applied in the
spec:** R-ANS-053, R-ANS-062.

### Q-ANS-145 · A gated repository takes a signature on the screen, at the upload and at the version's page

Decided by the development agent — selected from the options below; it stands until the owner objects. A version behind a gated virtual
repository is signed on the screen too, since the operation of R-SIG-031 takes a virtual repository. Context: the signature gate of a repository
(R-SIG-061) acts at download and never refuses
an upload (Q-SIG-79); `ansible-galaxy collection publish` sends no signature; a detached signature of `MANIFEST.json` is posted with the
operation of R-SIG-031.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The dialog takes the archive only; the version's page says it is refused until signed | As the client publishes | The simple path stays one file | Signing needs a token and the API: on the screen a dead end |
| (b) An optional signature field in every dialog | — | Signing in one place | A field most never use, in every dialog |
| (c) The field only where the gate is on, and **Add signature** at a version refused for want of one (chosen) | Simple by default, the signature where it counts | An ungated repository's dialog is unchanged; a version uploaded unsigned is signed later on its page | A second write after the publish |

**Choice:** (c). **Applied in the spec:** R-ANS-061, R-SIG-074.

### Q-ANS-130 · A collection's deprecation carries a message for Quader's screens only

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: Galaxy's collection document carries the flag alone; npm's and NuGet's deprecations carry a message that says what to use instead.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An optional message, kept with the row and shown on Quader's pages; the document carries the flag (chosen) | The same dialog as the other formats | A reader on the screen learns why and what to use; the protocol stays Galaxy's | A client never sees the message |
| (b) No message | Exactly Galaxy | — | A deprecation without a word of why on the one place that can show it |

**Choice:** (a). The dialog says that `ansible-galaxy` shows nothing. **Applied in the spec:** R-ANS-060.

### Q-ANS-131 · A remote takes its upstream's flag from the collection document it fills, a virtual its first member's

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The fill of a collection document records the flag in the same table, without a principal; a virtual repository's merged document takes the flag of the first member that holds the collection, the member whose versions come first (R-ANS-022) (chosen) | The upstream's word, kept as the document is | The screens read one table for both classes; a restore without the remote caches drops the remote's rows with them | Known only once the document was fetched ([Q-ANS-152](#q-ans-152--a-fill-of-a-collection-archive-queues-a-job-that-reads-the-collection-document-through-the-remote) closes it) |
| (b) Any member that marks it deprecated | — | — | A local collection someone keeps current reads deprecated because a remote's upstream gave up its own |

**Choice:** (a). **Applied in the spec:** R-ANS-060, R-ANS-022.

### Q-ANS-150 · A documentation string built in Python warns; a plugin without one does not

Status: **Decided by the development agent under the owner's rule of 2026-12-02** on 2026-12-03 — selected from the options below; it stands
until the owner objects. Context: the scanner of R-ANS-034 reads literals and runs no Python (Q-ANS-58); a plugin whose `DOCUMENTATION` was
built in Python was listed without documentation and without a word of why.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A statement at the start of a line that assigns one of the three names with `=` and no literal the scanner reads warns `docs_not_read`, with the name and the line; no assignment, no warning (chosen) | `assigns` in `scan.go` | The author learns why the page is empty; lexical, so the scanner stays the bounded one it is; a plugin that has no documentation stays quiet | An import or an indented assignment stays without a warning; ansible-doc does not read those either |
| (b) Warn for every plugin without documentation | — | Nothing is missed | Every `module_utils`-like helper and every undocumented filter warns; the import's log fills with noise |
| (c) Also warn for `from … import DOCUMENTATION` | — | One more form named | A small parser of import statements for a form `ansible-test sanity` refuses anyway |

**Choice:** (a). The last assignment wins, as in Python: a literal followed by `DOCUMENTATION = DOCUMENTATION + EXTRA` warns. A fragment's
attribute assigned that way warns `docs_fragment_not_read` with the same text. `docgen.Version` is 5, so the reindex adds the warning to the stored `warnings` of versions
published before. **Applied in the spec:** R-ANS-034.

### Q-ANS-151 · A remote collection's documentation is fetched with the version a client installs, not with its version list

Status: **Decided by the development agent under the owner's rule of 2026-12-02** on 2026-12-03 (decision queue #89): no wrong
answers. Context: the search across collections (R-ANS-058) must miss no collection a remote holds. The search reads the newest version the
remote holds, which
is a cached archive; an archive is fetched only after its version document (R-ANS-018: the gate fills the version document for the digest),
and that fill queues `ansible-docs-fill` (R-ANS-042), as a mirror pass does (R-ANS-040).

| Path to a cached archive | What fills the version document | Who queues `ansible-docs-fill` |
|---|---|---|
| `ansible-galaxy collection install` | the client's request for it, before the archive | the fill of the version document |
| a request for the archive alone, a download ahead (R-CUR-010) | the gate of the archive (`BeforeArtifact`) | the same fill |
| a mirror pass | the pass's plan | the pass, after the archive |

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep R-ANS-042: the fill of a version document queues the job (chosen) | Every version a remote holds has its documentation fetched | Already built and tested (`TestR_ANS_042_TheVersionDocumentQueuesTheFetchAndTheJobFillsTheRows`, `TestR_CUR_010_ADownloadAheadOfAVersionStoresItsArchive`) | — |
| (b) The fill of a version list also queues the job for its newest version | Decision queue #89 as asked | — | The newest version of the list is one the remote may not hold: the search does not read it, and the job ends at once for a version without a version document, leaving a fetch row `queued`; a newest version the remote holds has its job already |

**Choice:** (a), nothing is queued at a version list's fill.

### Q-ANS-152 · A fill of a collection archive queues a job that reads the collection document through the remote

Status: **Decided by the development agent under the owner's rule of 2026-12-02** on 2026-12-03: no wrong answers, and
every format follows one pattern. Context: R-ANS-060, Q-ANS-131. `ansible-galaxy collection install --no-cache` skips the collection
document, so a collection cached that way showed "not deprecated" on Quader's screens while Galaxy marks it deprecated, until a client with
its cache on or a mirror pass read the document through the remote.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The fill of a collection archive queues a job per repository and collection that reads the collection document through the remote and records its flag (chosen) | The pattern of npm (R-NPM-050) and NuGet (Q-NUGET-170): the fill queues, a job describes | The fill stays as fast as before; the stored copy answers while it is fresh, so a client that read the document leaves the job nothing to ask | One document read per collection after a fill, coalesced |
| (b) The fill reads the collection document itself | In the request that cached the archive | No job | An upstream request inside a client's install, before its answer |
| (c) Keep Q-ANS-131 alone | The document's fill records it | No request of its own | The screen says "not deprecated" while Galaxy says deprecated |

**Choice:** (a), no new setting. The job reads with the background share of the remote (R-REPO-055) and writes through the data port in a
transaction of its own; a repository that is gone ends it, an upstream that fails makes it try again, a collection the repository no
longer holds and a document the upstream does not have record nothing. A role is not described: Galaxy's role documents carry no
deprecation. **Applied in the spec:** R-ANS-060, R-ANS-018.

### Q-ANS-155 · The reindex after a restore stays the repository's whole reindex

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner
objects. Context: a restored version is in no document until the reindex ran (R-ANS-012). The restore queues `ansible-reindex` under the
dedup key `index:<repository id>` that R-REPO-016's endpoint uses, and the job checkpoints per package name and coalesces a second request into the one waiting [V,
[reindex.go](../../../internal/formatdata/ansible/reindex.go)].

| Option | For | Against |
|---|---|---|
| (a) Keep the whole reindex (chosen) | One job, one dedup key; a restore and the endpoint's reindex coalesce | The restored version is in no document until the job has read every archive |
| (b) A narrowed job with the restored versions as arguments | The version is served after reading one archive | A second job kind or arguments merged across coalesced requests, and a checkpoint per archive list: a change to the reindex beyond the restore's package |
| (c) The restore writes the version's row itself, in its transaction | Served at once | Reads the archive's two documents inside the restore's transaction, from the object store |

**Choice:** (a), then (b) without arguments to merge (Q-ANS-159). **Applied in the spec:** R-ANS-012.

### Q-ANS-159 · A restore and a copy queue the reindex narrowed to what is missing

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects. Built. Revises Q-ANS-155.

Context: a restore leaves an archive without a version row; a copy from a remote leaves a version row without documentation (Q-ANS-157).
Both queued the whole reindex, which reads every archive of the repository. The job queue upgrades a waiting job's arguments when a
request asks for more (`MergeArgs`, Q-ARCH-384), and the documentation step reads only the versions without current documentation already.

```mermaid
flowchart LR
  R["restore / copy"] -->|"{missing: true}"| W{"a reindex waits?"}
  E["POST …/reindex"] -->|"{}"| W
  W -- "no" --> N["queued as asked"]
  W -- "the narrowed one, the endpoint asks" --> U["upgraded to the whole reindex"]
  W -- "otherwise" --> K["kept: it covers the request"]
  N --> J["rows: archives without a row (narrowed) or all;<br/>then documentation of versions without it"]
```

| Option | For | Against |
|---|---|---|
| (a) Keep the whole reindex (Q-ANS-155) | Nothing changes | Every archive read per restore and per copy from a remote |
| (b) The same job with one argument, `missing`: its rows step reads only archives without a row; the data decides what is missing, so nothing is listed, a waiting job covers any later request, and the endpoint's whole reindex upgrades a narrowed one that waits (chosen) | One kind, one key, one checkpoint; a restore reads its own archives | A narrowed job that runs when the endpoint asks gets the whole one queued behind it |
| (c) The restore writes the row in its transaction | Served at once | Reads the archive from the object store inside the restore's transaction |

**Choice:** (b). **Applied in the spec:** R-ANS-012. Q-ANS-166 runs the same steps for the request's first versions
before the job.

### Q-ANS-156 · A target's tombstone holds against a copy as against a publish

Status: **Decided by the development agent on 2026-12-14** — selected from the options below; it stands until the owner objects.
R-ANS-012, [storage.md](../storage.md) R-STOR-019.

Context: a deleted version leaves a tombstone of its number in its repository
([Q-ANS-9](#q-ans-9--a-published-version-is-immutable-a-deleted-one-leaves-a-tombstone)); a move leaves one in the source, so a move back
meets it. A copy may bring the very bytes the tombstone holds.

| Option | For | Against |
|---|---|---|
| **(a) The tombstone refuses the copy (`ansible_version_tombstoned`), also with its own bytes; an administrator's clearing or the restore from the trash lifts it (chosen)** | One rule for every way in; a version deleted because it was bad does not come back by a copy from a repository that kept it | A move back needs the tombstone cleared first |
| (b) A copy of the tombstone's bytes lifts it, as a restore does | A move back works at once | Anyone with `deploy` on the target undoes a deletion that `delete` made and journaled for the restore |

**Choice:** (a). **Rationale:** a restore lifts the tombstone because it undoes the deletion in the same repository, under its trash's
rules; a copy is a new write and is decided as a publish. **Applied:** `copyNumberFree` of [copy.go](../../../internal/formats/ansible/copy.go).
Test: `TestR_ANS_012_ACopyIsRefusedWhatAPublishOfItsArchiveIsRefused` (unit, milliseconds).

### Q-ANS-157 · A copy takes the generated documentation along, and the target generates what the source did not

Status: **Decided by the development agent on 2026-12-14** — selected from the options below; it stands until the owner objects.
R-ANS-012, R-ANS-033, [ADR-496](../../decisions.md#adr-496--a-copy-writes-what-the-targets-publish-writes-at-once-from-the-sources-rows-and-leaves-the-rest-to-the-targets-jobs).

Context: a publish generates the documentation and the changelog from the archive in its transaction (R-ANS-033). A copy reads no byte.
A local source holds documentation generated from the same bytes; a remote's documentation is its upstream's (HTML, source `upstream`),
or none yet.

| Option | For | Against |
|---|---|---|
| **(a) Copy the source's rows when the source generated them; otherwise queue the target's reindex, which generates them from the archive (chosen)** | A local promotion shows its documentation at once; a local repository never holds an upstream's HTML as its own | A copy from a remote past the request's bound shows its documentation once the reindex ran |
| (b) Copy whatever the source holds | Nothing waits | A local repository serves an upstream's documentation as if its generator had made it |
| (c) Always queue the reindex | One path | Reads every archive of the target for a copy whose rows exist |

**Choice:** (a). **Applied:** `copyDocs` of [copy.go](../../../internal/formats/ansible/copy.go), `QueueReindex` of
[copy_store.go](../../../internal/formatdata/ansible/copy_store.go). Tests: `TestR_ANS_012_ACopyStoresAVersionWithItsRowsDocumentationAndSignatures`,
`TestR_ANS_012_ACopyWithoutGeneratedDocumentationQueuesTheTargetsReindex` (unit, milliseconds),
`TestR_ANS_012_ACopiedVersionIsServedByTheTargetWithItsSignatureAndDocumentation` (`ansiblelocal`, about 2.5 s).

### Q-ANS-158 · A collection's highest_version is its highest release, a pre-release only without one

Status: **Decided by the development agent on 2026-12-14** — selected from the options below; it stands until the owner objects. R-ANS-004, R-ANS-017, R-ANS-022, R-ANS-047.

Context: by precedence alone the `highest_version` of a collection document would name `2.0.0-rc.1` above `1.9.0`, while the package screens'
latest version is `1.9.0` ([Q-ANS-92](#q-ans-92--a-collection-version-with-a-pre-release-part-is-a-pre-release-on-the-screens)).
The reference Galaxy server picks the highest release and a pre-release only where none exists (pulp_ansible
`get_highest_version_string_from_cv_objects`, main), so a tool that reads the document expects that.
`ansible-galaxy collection install` picks from the version list, so what it installs does not depend on it.

| Option | For | Against |
|---|---|---|
| **(a) The highest release; a pre-release only where the collection has none (chosen)** | The document names what the screens name and what the reference server names; one rule for local, remote and virtual | A collection that publishes only release candidates for a while names its last release, not the candidate |
| (b) The highest by precedence, pre-releases included | The plain order of semantic versioning | A tool reading the document sees a pre-release as the collection's version; differs from the screens and the reference server |

**Choice:** (a). **Rationale:** a pre-release is what a person asks for by name; the version a collection is known by is its release, as
on the screens. **Applied:** `version.CompareHighest` of [version.go](../../../internal/formats/ansible/version/version.go), used by
`highestOf` and `higher` of [delivery.go](../../../internal/formats/ansible/delivery.go) (a remote's delivered and held versions),
`MergeCollection` of [merge.go](../../../internal/formats/ansible/merge/merge.go) (a virtual's document) and the query
`AnsibleCollectionSummary` of [ansible_local.sql](../../../internal/meta/postgres/queries/ansible_local.sql) (a local document). A remote
without delivery rules and without a held version above it passes the upstream's own `highest_version` through, as before.
**Applied in the spec:** R-ANS-004, R-ANS-017, R-ANS-022, R-ANS-047. Tests:
`TestR_ANS_017_TheHighestVersionIsTheHighestReleaseAPreReleaseOnlyWithoutOne`,
`TestR_ANS_022_TheMergedHighestVersionIsTheHighestRelease` (unit, milliseconds), the subtest
"R-ANS-004 the collection document's highest version is the screens' latest version" of
`TestR_ANS_026_ThePackageScreensShowACollection` (`ansiblelocal`, one request, 0.01 s).

### Q-ANS-161 · Galaxy's PATCH of the collection document is R-API-085's deprecation, answered with the document

Status: **Decided by the development agent on 2026-12-14** — selected from the options below. **Superseded in
part** on 2026-12-26 by [Q-ANS-5393](#q-ans-5393--galaxys-patch-is-answered-with-a-task-that-is-completed): the answer is `202` with a completed
task. **Built.** R-ANS-060.

Context, read in the source on 2026-12-14 [V-code]: pulp_ansible maps `PATCH` of the collection document (`collections/index/<ns>/<name>/`
below a distribution, and the legacy `v3/collections/<ns>/<name>/`, which redirects) to `CollectionViewSet.update`, which reads the
boolean `deprecated` (`CollectionSerializer`, `partial=True`, the other members read-only), adds or removes an `AnsibleCollectionDeprecated`
in a task and answers `202 {"task": "<href>"}`. galaxykit's `deprecate_collection` and `undeprecate_collection` send
`{"deprecated": true}` and `false` and then poll the task until its `state` is no longer `running` or `waiting`; no `ansible-galaxy` command
sends it (ansible-core's `lib/ansible/galaxy/api.py` has no `PATCH`).

| Option | For | Against |
|---|---|---|
| **(a) `PATCH v3/collections/<ns>/<name>/`, the path whose `GET` Quader serves, with `deprecated` a JSON boolean required; `200` with the collection document (chosen)** | One operation with R-API-085's decision, lock and event; the answer shows the result; a body without the member is refused instead of read as `false` | A client that polls the answer's task finds none |
| (b) As (a), answered `202` with a task Quader keeps as completed | galaxykit's wait passes | A task store and route for an operation that is done when it answers; a task's id leads nowhere else in Quader |
| (c) Also the distribution form `v3/plugin/ansible/content/<distro>/collections/index/<ns>/<name>/` | galaxykit's URL as written | Quader's repository is the base URL; a distribution segment it ignores would answer for a name it does not read, and no `GET` is served there |

**Choice:** (a). **Rationale:** the deprecation is the management operation's, with its rules; `true` keeps a message the screens gave, since
Galaxy carries none; a missing or non-boolean `deprecated` is `400 invalid_request` with the body to send, where pulp_ansible would clear the
deprecation of a `PATCH` without it. **Applied:** `handleCollectionPatch` of
[deprecation.go](../../../internal/formats/ansible/deprecation.go), the route `ansible.collection.deprecate` of
[routes.go](../../../internal/formats/ansible/routes.go). Tests: `TestR_ANS_060_GalaxysPatchDeprecatesTheCollection` (unit, milliseconds),
the `PATCH` of `TestR_ANS_060_ACollectionIsDeprecatedThroughTheManagementAPIAndServed` (`ansiblelocal`).

### Q-ANS-162 · The cache cleanup takes the rows a removed Galaxy document wrote, but what a cached archive needs

Status: **Decided by the development agent on 2026-12-14** — selected from the
options below; it stands until the owner objects. **Built.** [storage.md](../storage.md) R-STOR-045.

Context: a remote's fill writes rows from six kinds of document; the cache cleanup removes a document whose use is older than the period
(R-STOR-045). The screens read the rows, never the documents, so a document's last use says nothing about whether its page is viewed.

| Document (canonical path) | Rows its fill wrote | Kept while |
|---|---|---|
| `collections/<ns>/<name>/collection.json` | the upstream's flag (`ansible_collection_deprecations`, R-ANS-060) | the remote holds a live version of the collection |
| `collections/<ns>/<name>/<version>.json` | the announced digest (`ansible_upstream_versions`), the documentation's fetch row | the version's archive is a live item (R-ANS-018, Q-ANS-38) |
| the docs-blob document of a version | the documentation (`ansible_version_docs`, entries and files cascade) and its fetch row | the version's archive is a live item |
| `roles/lookup.json` (variant `owner=…&name=…`) | the facts of the roles it matched, owner and name without case (`ansible_roles`) | the remote holds a live version of the role (`role/<id>`) or its own document |
| `roles/<id>/role.json` | the facts of the role (`ansible_roles`) | the remote holds a live version of the role or a lookup that names it |
| `roles/<id>/content.json` | the role's README (state back to none) | the remote holds a live version of the role |

| Option | For | Against |
|---|---|---|
| **(a) A document's rows go with it, but those of what the remote holds an archive of (chosen)** | A collection or role nobody asks for leaves the screens and the search; a cached archive keeps its first digest, its documentation and its README, which its page shows | A held version's documentation stays when its docs-blob document went, until the archive goes too (Q-ANS-5390) |
| (b) Every row goes with its document | One rule | A cached archive loses the digest it was verified against (R-ANS-018) and its page its documentation until a client reads the version again |
| (c) Rows stay, as before | No change | A collection nobody asks for keeps the upstream's flag of the day its document was fetched |

**Choice:** (a). The version lists, the root and a role's version pages wrote only the engine's own rows. One `package.metadata_changed`
change notice goes per collection whose documents the batch removed, as npm sends (Q-STOR-787). **Applied:** `DropDocumentRows` of
[remote_rows.go](../../../internal/formats/ansible/remote_rows.go), `DropDocuments` of
[formatdata/ansible/remote_rows.go](../../../internal/formatdata/ansible/remote_rows.go), the statements `AnsibleRemoteDrop*` and
`AnsibleRolesDrop*`; `Descriptor.DocumentRows`. Tests: `TestR_STOR_045_ARemovedGalaxyDocumentTakesTheRowsItsFillWrote` (unit, milliseconds),
kit check 34, and the statements against PostgreSQL in `TestR_STOR_045_TheCleanupsStatementsTakeTheRowsOfWhatTheRemoteDoesNotHold`
(integration `ansibleremote`, about 3 s: a held and an unheld collection, a held and an unheld role looked up in mixed case).

### Q-ANS-163 · A remote's `docs-blob/` validator is its stored document's digest

Status: **Decided by the development agent on 2026-12-14** — selected from the options below; it stands until the owner
objects. **Built.** R-ANS-035.

Context: a validator computed from the rows parsed out of a remote's stored document costs a revalidation the read of the document (up to 16
MiB) and its parse (about 40 ms at 16 MiB) before a 304. The remote's other documents take their validator from the
stored document's digest and read the body only for a full answer (`remoteReply`).

| Option | For | Against |
|---|---|---|
| **(a) The digest of the stored document, the shape's version and the markup policy (`galaxydoc.StoredDocsTag`); the document is read and parsed only for a full answer (chosen)** | A revalidation costs the engine's lookup of the entry and nothing of the document; the set is a function of the document, so the digest decides it as the rows do | A change of the parser must raise the shape's version, as a change of the renderer does |
| (b) The validator of the rows (`DocsTag`), read from `ansible_version_docs` instead of the document | One validator for every class | A read of up to 5,000 entries' rows per revalidation |
| (c) Keep parsing per request | Nothing to build | A revalidation costs as much as the document |

**Choice:** (a). `If-Modified-Since` is not answered: no document of an Ansible remote sends `Last-Modified`, so a client has no date to send.
**Applied:** `remoteDocs` of [handlers_remote_docs.go](../../../internal/formats/ansible/handlers_remote_docs.go), `storedDocs` of
[docs_build.go](../../../internal/formats/ansible/docs_build.go), `StoredDocsTag` of
[galaxydoc/docs.go](../../../internal/formats/ansible/galaxydoc/docs.go). Test:
`TestR_ANS_035_ARemotesDocumentationIsRevalidatedFromItsStoredDocumentsDigest` (unit, milliseconds, a stored document of 150 bytes).


### Q-ANS-164 · An archive address is checked by the rule the fetch applies

Status: **Decided by the development agent on 2026-12-15** —
selected from the options below; it stands until the owner objects. **Built.** R-ANS-017, R-ANS-035.

Context: a version document names its archive (`download_url`) and its documentation (`href`). The engine's client (`Client.Allowed`) fetches
from the upstream's origin: scheme, host and port. A version whose document names another origin could be listed and never fetched.

| Address under the upstream `https://galaxy.example/api/` | Taken |
|---|---|
| `https://galaxy.example/…`, `https://galaxy.example:443/…` | yes: the origin, the default port written out or not |
| `https://galaxy.example:8443/…` | no: another port |
| `http://galaxy.example/…` | no: `http` under `https` |
| `https://cdn.example:8443/…` with `cdn.example` in `extraHosts` | yes: an extra host at any port |

| Option | For | Against |
|---|---|---|
| **(a) The rule of the fetch: the origin's host at its effective port, `https` under `http` too, an extra host at any port, never `http` under `https` (chosen)** | What is stored is what can be fetched; one rule at both places | The format restates the engine's rule |
| (b) Scheme, host and port all equal | Strictest | Refuses an `http` upstream's archive on `https`, which the fetch takes |
| (c) As before, host names only | No change | A version listed whose archive is never fetched |

**Choice:** (a). A version document that names another address is refused whole (502) and the previous entry stays; a documentation `href`
outside the rule is not used and the address is derived. **Applied:** `collectionHostAllowed` of
[remote_docs.go](../../../internal/formats/ansible/remote_docs.go). Test: `TestR_ANS_017_AnArchiveAddressIsTheUpstreamsOriginOrAnExtraHost`
(unit, microseconds).

### Q-ANS-165 · A role answer names no GitHub repository

Status: **Decided by the development agent on 2026-12-15** (by the owner's rule of 2026-12-15 that no client is sent on to
a remote outside Quader) — selected from the options below; it stands until the owner objects. **Built.** R-ANS-020, R-ANS-056.

Context: for a version without a `download_url` in the list it read, `ansible-galaxy` downloads the entry's `source`, else
`https://github.com/<github_user>/<github_repo>/archive/<version>.tar.gz` of the role (`GalaxyRole.fetch`, the same in 2.15.8, 2.17, 2.20
and `devel`). Quader drops the versions whose `download_url` is off its extra hosts, and `role install <o>.<n>,master` asks for a version no
list has, so a remote's lookup sent the client to github.com past Quader.

| Option | For | Against |
|---|---|---|
| **(a) The lookup and the search drop `github_user` and `github_repo`, a version entry its `source`; the facts keep both (chosen)** | The client has no address but the repository's: a version Quader does not list fails at the client; the screens' "Source repository" link reads the stored facts, not the served document | `role info` prints no GitHub repository |
| (b) Answer a lookup 404 when the version list would be empty | Keeps the names in `role info` | A version missing from a non-empty list, and `,master`, still fall back to GitHub |
| (c) Keep both, as before | `role info` unchanged | A client downloads from github.com past the repository's rules, scans and cache |

**Choice:** (a). `github_branch` stays: a branch name builds no address. **Applied:** `withoutGitHubRepository` and `renderRoleVersions`
of [remote_docs.go](../../../internal/formats/ansible/remote_docs.go), `renderRoleSearch` of
[role_search.go](../../../internal/formats/ansible/role_search.go); a virtual repository serves its member's rendering. Tests:
`TestR_ANS_020_ALookupNamesNoGitHubRepositoryTheClientCouldDownloadFrom`,
`TestR_ANS_020_AVersionOnAnUnlistedHostIsDroppedAndTheRestPointsToTheRepository`, `TestR_ANS_056_ARoleSearchAnswerKeepsWhatTheCallerMaySee`
(unit, milliseconds, the recorded lookup of 1.6 KB and search of 2.4 KB), the lookup of
`TestR_ANS_020_ARoleIsInstalledByTranslationFromTheGitHubArchive` (integration `ansibleremote`, one assertion).

### Q-ANS-166 · A restore and a copy reindex their first versions in the request, after the commit

Status: **Decided by the development agent on 2026-12-15** — selected from the options below; it stands until the owner
objects. **Built.** R-ANS-012.

Context: a restore from the trash leaves an archive without its version row, and a copy from a remote a version without generated
documentation; with the narrowed reindex alone ([Q-ANS-159](#q-ans-159--a-restore-and-a-copy-queue-the-reindex-narrowed-to-what-is-missing)) the
version would be missing from the documents until a worker ran it. A copy runs all its units in one transaction, each in a savepoint
([storage.md](../storage.md) Q-STOR-742), and so does a restore: a promotion of a whole package is one request.

| Option | For | Against |
|---|---|---|
| **(a) After the commit, the request runs the job's two steps for the versions it brought, bounded; the job is queued the budget later and does the rest (chosen)** | Served and documented when the request answers; the transaction reads no blob; one code path with the job | The request waits for at most the budget |
| (b) The transaction writes the row from the archive (Q-ANS-155 (c)) | No job at all | Reads the object store with the row locks held; a refused archive fails the restore |
| (c) The job alone, as before | Nothing to build | Missing until a worker ran |
| (d) The request reindexes every version it brought | Nothing left to the job | A promotion of hundreds of versions reads hundreds of archives in one request |

**Choice:** (a). The decisions it holds:

- **The bound:** the versions in the order the request brought them, until four are done, the next archive would pass 32 MiB together with
  those before it, or five seconds have passed. They are constants, not settings: past them the queued job does the same work, so a
  larger bound would only move it from a worker into a request.
- **The answer:** the request answers as its commit does, also when its own reindex fails: the commit stands, the failure is logged
  with the request's logger (warn; info when the budget ran out) and the queued job does the version.
- **The job:** queued five seconds later, so that it normally finds the request's versions done; a job that waits already keeps its earlier
  run time (Q-ARCH-384). A version of a unit rolled back to its savepoint is not read (Q-STOR-776).
- **A large copy** stays within the request's time: at most four archive reads after the commit, whatever the number of versions.

```mermaid
sequenceDiagram
  participant C as client
  participant R as request
  participant D as PostgreSQL
  participant J as ansible-reindex
  C->>R: restore / copy
  R->>D: transaction: items, tombstone, queue J (+5 s), note versions
  D-->>R: commit
  R->>R: first versions within the bound: row, documentation
  R-->>C: answer
  J->>D: 5 s later: what is still missing
```

**Applied:** `queueMissing`, `note` and `reindexNow` of [reindex_now.go](../../../internal/formatdata/ansible/reindex_now.go), the queries
`AnsibleArchiveAt` of [ansible_local.sql](../../../internal/meta/postgres/queries/ansible_local.sql) and `AnsibleDocsStaleVersion` of
[ansible_docs.sql](../../../internal/meta/postgres/queries/ansible_docs.sql), the reader wired in
[wire_formats.go](../../../internal/app/wire_formats.go). Tests: `TestR_ANS_012_TheRequestReindexesAtMostFourVersionsOf32MiB`,
`TestR_ANS_012_ARestoreOrCopyQueuesTheReindexBehindItsOwnAndTakesBackARolledBackUnit` (unit, microseconds),
`TestR_ANS_012_ARestoredVersionIsInTheDocumentsWhenTheRestoreAnswers` (`ansiblelocal`, 1.7 to 2.9 s, one archive of a kilobyte), the
documentation assertion of `TestR_ANS_012_AVersionCopiedFromARemoteTakesItsUpstreamsSignaturesAlong` (`ansibleremote`).

### Q-ANS-160 · A copy from a remote holds its upstream's signatures as posted ones

Status: **Decided by the development agent on 2026-12-14** — selected from the options below; it stands
until the owner objects. **Built.** R-ANS-012, R-ANS-013, [signatures.md](../signatures.md) R-SIG-031.

Context: a remote's version document lists its upstream's `signatures[]`; the signature store attaches each at the document's path
(`…/versions/<v>/#/signatures/<i>`, source `document`), not at the archive. The copy takes the attachments at the archive's path only
([storage.md](../storage.md) Q-STOR-764), and a local repository serves `signatures[]` from `ansible_version_signatures`, so a version promoted
out of a remote arrived unsigned: a client with `--required-valid-signature-count` and a target with a signature gate (R-SIG-061) refused
it. A copy reads no byte ([ADR-496](../../decisions.md#adr-496--a-copy-writes-what-the-targets-publish-writes-at-once-from-the-sources-rows-and-leaves-the-rest-to-the-targets-jobs)).

| Option | For | Against |
|---|---|---|
| **(a) In the copy's transaction, each object the source's documents name for the archive becomes a row of `ansible_version_signatures` and an `upload` attachment at the target's archive, from the bytes the store holds (chosen)** | Served and gated at once; the signature row and its check are the source's, reached from the target; a PostgreSQL read only | Only a block a client could post is taken: one armored packet with an issuer fingerprint |
| (b) The target's reindex reads the remote's cached document | Every entry as the upstream wrote it | Unsigned until a worker ran; a document evicted from the cache is gone |
| (c) No signatures; the copy dialog says so | Nothing to build | A gate on the target refuses every promoted version |

**Choice:** (a). **Rationale:** a promoted version keeps the signatures that made it trusted in the remote, and the target's own rules
(gate, anchors) judge them as they judge a posted one. A block of several packets, one without an issuer fingerprint or one that is no
signature stays the source's; at most 16 are taken, as a version holds. The rows name the copy's caller as poster.

```mermaid
flowchart LR
  D["remote: version document<br/>signatures[] (source document)"] --> S["signature store:<br/>object bytes, signature row"]
  S -- "copy, same transaction" --> R["target: ansible_version_signatures"]
  S -- "copy, same transaction" --> A["target: upload attachment<br/>at the archive"]
```

**Applied:** `CopySignatures` of [copy_store.go](../../../internal/formatdata/ansible/copy_store.go), the query `AnsibleDocumentSignatures` of
[ansible_local.sql](../../../internal/meta/postgres/queries/ansible_local.sql). **Applied in the spec:** R-ANS-012. Tests:
`TestR_ANS_012_ACopyStoresAVersionWithItsRowsDocumentationAndSignatures` (unit, milliseconds),
`TestR_ANS_012_AVersionCopiedFromARemoteTakesItsUpstreamsSignaturesAlong` (`ansibleremote`, 5.5 s as the area's first test, its
one-time start included).

### Q-ANS-167 · An archive without documentation records an empty set that reads as none

Status: **Decided by the development agent on 2026-12-15** — selected from the options below; it stands until the owner
objects. **Built.** R-ANS-044, R-ANS-033.

Context: an archive without a README, `docs/` files or content items got no row of `ansible_version_docs`, and the documentation step reads
every version without one, so each reindex, restore and copy read such an archive again for nothing. A row is what the documentation state
reads as `available` (`docState` of [docs_store.go](../../../internal/formatdata/ansible/docs_store.go)).

| Option | For | Against |
|---|---|---|
| **(a) Store the empty set with the generator's version, at the publish and in the step; a generated row without an entry and a file reads as no documentation (chosen)** | Read once per generator version; the screens, the `docs-blob/` route and a copy see none, as before; rows the reindex lost are still rebuilt (R-ANS-044) | One reading query filters it |
| (b) Take the changelog row, which every read writes, as the mark | No new row | Documentation rows lost while the changelog row stays are never rebuilt (R-ANS-044's acceptance) |
| (c) Read it again, as before | Nothing to change | Every reindex, restore and copy reads the archive |

**Choice:** (a). A remote's empty upstream set stays `available`, as before: the filter applies to generated rows only. A copy of such a
version still queues the target's reindex, which reads the archive once for the target. **Applied:** `PutDocs` of `OnCommit` in
[hooks.go](../../../internal/formats/ansible/hooks.go) and of `rebuildVersionDocs` in
[docs_store.go](../../../internal/formatdata/ansible/docs_store.go), `DocSet.Empty` of [docs.go](../../../internal/formats/ansible/rows/docs.go),
the query `AnsibleDocsGetVersion` of [ansible_docs.sql](../../../internal/meta/postgres/queries/ansible_docs.sql). Tests:
`TestR_ANS_044_AnArchiveWithoutDocumentationRecordsAnEmptySetThatReadsAsNone` (unit, milliseconds, one archive of a few hundred bytes), the
third version of `TestR_ANS_012_TheRestoreOfATrashedArchiveBringsItsVersionBack` (`ansiblelocal`, one more archive of a few hundred bytes):
its empty row of the current generator, a documentation step that reads no archive, and `docs-blob/` 404.

### Q-ANS-168 · A caller whose grants name roles or collections reads a remote's API root, role lookup and role search

Status: **Decided by the development agent on 2026-12-18** ([permissions.md](../../security/permissions.md) H-4174) — selected from the options below; it stands until the owner objects. **Built.** R-ANS-003, R-ANS-020, R-ANS-056.

Context: `api-root.json`, `roles/lookup.json` and `roles/search` are paths in no package, which a grant by name never matches (R-AUTHZ-005,
Q-AUTHZ-160). `ansible-galaxy` reads the API root before anything, so a caller with a package include needs it to install a collection or a
role, on a remote and through a virtual. The upstream's `count`, `num_pages` and `next` are totals of all its hits, also of roles the caller may
not read.

| Option | For | Against |
|---|---|---|
| **(a) `Classify` marks the three paths `NameFiltered`; a caller whose read depends on the package is decided on the repository, its fetches ask the populate check anywhere; its page counts the roles it lists, `num_pages` is the page asked and `next` is none (chosen)** | The mechanism of Conda, Cargo and Helm (Q-AUTHZ-456); the root names nothing and the lookup and search are filtered already; no count of a hidden role reaches the caller | Such a caller's client sees one page per request and follows no link past it; a fill of the three documents is asked anywhere (H-4183) |
| (b) Mark the search alone, as the gap first named | Smallest change | The client reads the root first: the search stays unusable, and so does every install through a remote |
| (c) Keep the upstream's `count` and links | Paging as the upstream pages | Tells the caller how many roles it may not read the upstream holds |

**Choice:** (a). A caller who reads the whole remote is decided at the path as before and its page counts as R-ANS-056 says; a role's
versions and archive stay decided on `role/<id>`, a collection's documents on its name. `ansible-galaxy` takes the first result of a
lookup (`lookup_role_by_name`, above); that `role search` reads only `count` and `results` of the one page it asks for (`page_size` 1000)
was not read in the client's source here.
**Applied:** `Classify` of [paths.go](../../../internal/formats/ansible/paths.go), `namesRead` of
[handlers_remote.go](../../../internal/formats/ansible/handlers_remote.go), `ownPage` of
[role_search.go](../../../internal/formats/ansible/role_search.go), `renderRoleLookup` of
[remote_docs.go](../../../internal/formats/ansible/remote_docs.go), `remoteMembers` of
[virtual_gate.go](../../../internal/formats/ansible/virtual_gate.go). Tests:
`TestR_ANS_056_ACallerWhoReadsSomeRolesSearchesAndLooksUpThose`, `TestR_ANS_056_ARoleSearchIsAnsweredByTheFirstRemoteMemberThatAnswersWithTheMembersIdInIt`,
`TestR_ANS_002_ClassifyAndCanonicalPaths` (unit, milliseconds, documents of a few hundred bytes), the kit's check 3,
`TestR_REPO_019_TheResolutionExplanationDescribesAPathAsTheRequestPlansIt`; integration `ansibleremote` (one more user, eight requests).

### Q-ANS-169 · The tab Upstream names a role by its owner and name, and the rules keep its ID

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the
owner objects. It revises the "Against" of [Q-ANS-115](#q-ans-115--a-role-is-looked-up-in-the-tab-upstream-by-the-name-the-rules-see)
(a). **Built:** `DisplayName` of `discover.PackageInfo` ([catalogue.go](../../../internal/mirror/discover/catalogue.go)), `roleByID` and
`roleByName` of [catalogue_roles.go](../../../internal/formats/ansible/catalogue_roles.go), `displayName` of the answer
([upstream_catalogue_api.go](../../../internal/api/v1/upstream_catalogue_api.go)), the title of
[remote-upstream.html](../../../web/src/app/features/repositories/upstream/remote-upstream.html).

Context: measured on 2026-12-19 through the tab Upstream of a remote of the public Galaxy. `geerlingguy.docker`, the role's Galaxy page
and `role/10923` all name the package `role/10923`, which as a title says nothing to a person. A collection (`community.general`) is already
named `<namespace>.<name>`.

| Option | For | Against |
|---|---|---|
| **(a) The answer carries `displayName` `<owner>.<name>` beside `name` `role/<id>`; the tab titles the package by it and says in one line that the rules, the patterns and the permissions name it `role/<id>`; a lookup of `role/<id>` reads the role document `v1/roles/<id>/` once for it (chosen)** | A person reads the name they typed; the switch, a range and a download keep the name every rule and request decides by (H-856) | One request more for a lookup by id; `null` where the Galaxy does not answer the document |
| (b) Name the package `<owner>.<name>` in the catalogue | One name on the tab | A rule written on the tab would name what no request is decided by: the patterns, the rules and the grants see `role/<id>` (Q-ANS-36) |
| (c) Keep `role/<id>` as the title | Nothing to build | A person reads an id they never typed |

**Choice:** (a). **Applied:** R-ANS-047, R-ANS-056, [remote-curation.md](../remote-curation.md) R-CUR-009 and Q-CUR-293, `UpstreamPackage`
of [openapi.yaml](../../../api/openapi.yaml), [H-856](../../security/ansible-remote.md#h-856--the-patterns-of-a-remote-see-a-role-by-its-id-and-not-by-owner-and-name).
Tested by `TestR_CUR_007_ALookupOfARolesNameFindsTheRole`, `TestR_ANS_056_ARoleLookedUpByTheNameTheRulesSeeIsNamedAsAPersonKnowsIt`
(unit, milliseconds, recorded Galaxy answers of 2 KB), `TestR_CUR_009_ALookupHidesWhatTheRulesDoNotDeliverUnderTheNameTheAnswerStores`
(unit, milliseconds) and the spec of the tab (`R-ANS-056 a role is titled by its owner and name`).

### Q-ANS-170 · The replay of a restore's clearing lifts the withholding of the bytes it names

Status: **Superseded on 2026-12-22 by [Q-ANS-172](#q-ans-172--the-archives-of-a-deletion-follow-the-platforms-journal-and-ansibles-events-mirror-the-numbers)**. It was decided the same day: the entry of a
restore's clearing named the restored archive, and its replay deleted the tombstone and queued the narrowed reindex while those bytes were
stored live. The archive now comes back by the platform's `artifact.restored`, whether the backup holds it live or in the trash, and both
clearings carry one entry.

Context: a version deleted into the trash and restored from it is listed and served at the source. A replay that takes its tombstone away and
leaves its row out would serve its download and answer its document with 404.

**Choice then:** the entry names the restored archive. Rejected: every clearing's replay queues the reindex (it would list bytes an
administrator's clearing left in the trash); the replay writes the row itself (its process reads no archive, which still holds).

### Q-ANS-171 · The replay of an administrator's clearing keeps the deleted bytes withheld

Status: **Superseded on 2026-12-22 by [Q-ANS-172](#q-ans-172--the-archives-of-a-deletion-follow-the-platforms-journal-and-ansibles-events-mirror-the-numbers)**, which took its option (c). It was decided the same day: the tombstone stayed while the restored database held the deleted bytes live, so a version published again after the
clearing stayed withheld (settled by Q-ANS-172). What it protects stands: a clearing's replay keeps the tombstone of an archive
that is live, which happens only where the deletion's own entry is missing or was refused.

Context: an administrator clears a tombstone to free its number; the deleted archive stays in the trash and is not served. A backup that
predates the deletion holds it live, and so the clearing has to reach the replay too.

**Choice then:** (a) keep the tombstone. Rejected: (b) delete it and queue the reindex (serves bytes a person deleted); (c) move the
archive into the trash, then delete the tombstone (the source's state exactly, but not from a format's handler).

### Q-ANS-172 · The archives of a deletion follow the platform's journal, and Ansible's events mirror the numbers

Status: **Decided by the development agent on 2026-12-22** — selected from the options below; it stands until
the owner objects. **Built:** the descriptor of [format.go](../../../internal/formats/ansible/format.go) states no
`RemovalJournal` and sets `StoredJournal` ([Q-ARCH-1523](../architecture.md#q-arch-1523--a-format-may-ask-the-platform-to-journal-each-stored-file));
`replayVersionDeleted`, `replayTombstoneCleared`, `clearingOf` of [journal_replay.go](../../../internal/formatdata/ansible/journal_replay.go);
`clearTomb` of [local_store.go](../../../internal/formatdata/ansible/local_store.go). R-ANS-012, R-ANS-029.

Context: a replay has to end in the source's state after any sequence of publish, delete, clear and restore (measured through `quader admin
post-restore` on 23 of them). Ansible's own journal sets a tombstone and knows the version's number; the platform's journal moves the archive,
names no file that was stored and knows no number. Three cases need both: published again after a clearing; restored after a clearing; restored
where the backup holds the archive in the trash
([Q-ARCH-1522](../architecture.md#q-arch-1522--a-restores-entry-lifts-what-its-deletion-holds-in-the-trash-can-as-the-backup-had-it-too)).

```mermaid
sequenceDiagram
  participant J as journal
  participant A as Ansible's handler
  participant I as item store
  Note over J: deleted, cleared, published again
  J->>A: ansible.version.deleted: the tombstone
  J->>I: artifact.deleted: the archive to the trash can
  J->>A: ansible.tombstone.cleared: the tombstone goes
  J->>I: artifact.deployed, stored: the archive back, with its rows
```

| Option | For | Against |
|---|---|---|
| **(a) The platform's journal moves the archive, with each stored file journaled; Ansible's two events set and clear the tombstone (chosen)** | Each entry repeats one act of the source, so every sequence ends where the source did; the hooks write and drop the rows as they always do; the tombstone of a number the backup never held stays | One small journal object more per publish, copy or move into a local Ansible repository |
| (b) The platform's journal alone | No handler of Ansible's own | A number published and deleted after the backup is free again; a cleared one is taken again |
| (c) Ansible's own journal, extended by the publish and by a trash operation of its own | The item store unchanged | A second removal path beside the platform's, and a handler that moves files |

**Choice:** (a). In a deletion's or restore's transaction Ansible's event is recorded before the file's, so its replay runs first and the
storage hook finds the tombstone as the source's did and writes no entry inside the replay. The entry of a clearing names the digest the
tombstone held, so an entry from before the backup clears no later tombstone. The serve check stays: at the source an archive can lie live
below the tombstone of a later deletion. **Measured** after the change on 28 sequences with the trash can on and 11 with it off, with a
replay margin of 1 s and of 10 min: every version shows what the source showed, except those whose bytes the backup does not hold (two and
four), whose numbers are free. Tests: R-ANS-029.

### Q-ANS-173 · A fragment is merged once per entry, and a merge past the bounds of the entry or the version is not made

Status: **Decided by the development agent on 2026-12-23** — selected from the options below; it stands until the owner objects.
**Built:** `mergeFragments`, `mergeFits` and `merging` of [fragments.go](../../../internal/formats/ansible/docgen/fragments.go). R-ANS-051.

Context: a module of a few KB can name one fragment thousands of times; notes and see-also appended once per naming, with the 1 MiB of an entry
compared after the merge, would cost gigabytes (computed). Thousands of different small fragments cost time in the square of their number where
each merge copies what the entry holds: 4,000 take 1.6 s.

| How a repeated fragment reads | For | Against |
|---|---|---|
| **(a) Merged once per entry, by the fragment its name resolves to (chosen)** | Notes and see-also behave as options, attributes and requirements do; no reader wants a note twice | ansible-doc appends the notes of a name written twice, twice (run on 2027-01-02 with ansible-core 2.21.6) |
| (b) Merged each time, only bounded | As ansible-doc | Repetitions fill the entry's 1 MiB, and real fragments then stay out |
| (c) The entry refused | Simplest | A slip of the author costs the page |

**Choice:** (a), with each merge measured before it is made. The measure is the sum of the fragments' JSON, compared with the bounds of
what is stored (R-ANS-031), so no bound is new. The sum overstates what a merge adds where the entry or an earlier fragment holds the same
option, so an entry can lose a fragment with which it would still have fitted 1 MiB; the largest real entry is 59 KB. A fragment refused
counts for the version as well, since it was read and is kept.

### Q-ANS-174 · A documentation text far denser in YAML than its node bound is refused before its tree is built

Status: **Decided by the development agent on 2026-12-23** — selected from the options below; it stands until the owner objects.
**Built:** `parseTree` of [shape.go](../../../internal/formats/ansible/docgen/shape.go) over
[yamlscan.go](../../../internal/formats/yamlscan/yamlscan.go). R-ANS-034, R-ANS-052, R-ANS-053.

Context: 4 MiB of changelog can become more than a million nodes, some hundred megabytes, if the nodes are counted in the finished tree. The
scan of [Q-GEMS-34](rubygems.md#q-gems-34--the-specifications-yaml-tree-is-bounded-before-it-is-built)
counts the bytes that may begin a node, those of prose too.

| Option | For | Against |
|---|---|---|
| **(a) Refuse above twice the node bound (chosen)** | Room for the commas and colons of prose; the tree stays below about 30 MB for a plugin's text and 150 MB for a changelog (computed) | A second number |
| (b) Refuse above the node bound, as RubyGems does | One number | An entry of a changelog has about three indicators per node, so a real one near its bound would be refused |
| (c) The bound on the bytes only | Nothing to do | The tree of 4 MiB stays unbounded |

**Choice:** (a). A refusal is the warning `docs_yaml_refused`: the entry is listed without documentation, a changelog.yaml gives way to the
next source, and no publish is refused.

### Q-ANS-175 · The generator's loops ask no context

Status: **Decided by the development agent on 2026-12-23** — it stands until the owner objects. R-ANS-034.

| Option | For | Against |
|---|---|---|
| **(a) `Build` takes no context (chosen)** | Its work is in proportion to bytes that R-ANS-031 bounds, so a deadline would stop nothing that a bound does not stop first | A new loop that is not linear would run to its end: the growth tests of `docgen` guard that |
| (b) `Build(ctx, …)`, asked in every loop | Ends with its request | A parameter through a leaf package for work of at most seconds |

**Choice:** (a).

The generator is given the context when it is made, for the charge of its memory alone; its loops
do not ask it. What it holds is charged by `room` of [room.go](../../../internal/formats/ansible/docgen/room.go): the texts it keeps before they
are read, the tree of a YAML text by its indicators (`yamlscan.TreeCost`) before it is built, a fragment of another collection by its values
(`workmem.JSONCost`) before it is decoded. A tree is given back when it is shaped; that of a fragment kept for the next entry stays charged
until the pass ends, since it is above what the shape holds. What a pass returns, the documentation of an archive, is charged by its size and
stays charged until the request that stores it ends, in a reindex until the archive is done
([Q-ARCH-179560](../architecture.md#q-arch-179560--every-process-that-runs-jobs-has-a-memory-guard)). Not chosen: fragments kept as JSON and decoded at each merge, since thousands of
entries may name one, and lower bounds, which would cost real collections their fragments.

The argument specs of a role expand aliases, so their work is not in proportion to their
bytes; the copies of one pass are bounded together (`room.copied`), which restores it. The bound is ten files at the bound of one, so an archive
of up to ten roles with argument specs never reaches it, and a role that shares an option by an alias copies a few nodes of it. The loops still
ask no context.

### Q-ANS-176 · The compression ratio of a collection or role archive is the archive's, not a member's

Status: **Decided by the development agent on 2026-12-24** — selected from the options below; it stands until the owner objects.
**Built:** `Stream` of the shared reader, for every format since [Q-ARCH-4300](../architecture.md#q-arch-4300--what-a-tar-reader-streams-is-held-to-the-ratio-of-the-archive-in-every-format), in `ReadArchive` ([archive.go](../../../internal/formats/ansible/collection/archive.go)),
`checkRoleArchive` ([remote_fill.go](../../../internal/formats/ansible/remote_fill.go)) and `readCollection` of the signature check
([ansible.go](../../../internal/signatures/scheme/openpgp/ansible.go)). R-ANS-010, R-ANS-020, R-ANS-031, R-SIG-031.

Context: a member that compresses by more than 100:1 refused its archive. `community.general`, the most used collection, ships a test image of up to
144:1 and `theforeman.foreman` one of 769:1, so neither could be published or fetched, while `ansible-galaxy` installs both.

| Option | For | Against |
|---|---|---|
| **(a) 100:1 over the whole archive read so far, beyond 128 KiB (chosen)** | The form of [Q-ARCH-1401](../architecture.md#q-arch-1401--a-pass-that-digests-every-entry-holds-the-ratio-over-the-whole-stream); bounds the processor time per byte sent, all that the ratio protects in a pass that keeps nothing; stops many small files of zeros, which passed (2.9 MB became 1.18 GB) | A small collection with one large file of zeros stays refused ([H-851](#h-851--a-collection-archive-beyond-the-cores-reader-bounds-is-refused)) |
| (b) 1,000:1 per member | Every bound keeps its form | A margin of a third over a real collection; bounds little; a format may not raise a default (R-ARCH-028) |
| (c) The ratio of a member only above an absolute size | A rule of one line | 1.6 MB of files just below it cost 1.68 GB |
| (d) The whole-stream form for every format that streams | One rule | Not looser everywhere, and no real package of the other formats was measured |
| (e) No ratio | Refuses nothing a client installs | 1 MB sent costs 1 GiB and 2.7 s of a core |

**Choice:** (a), beyond 64 MiB ([Q-ARCH-219290](../architecture.md#q-arch-219290--an-archive-is-held-to-one-ratio-as-a-whole-whatever-is-done-with-what-it-unpacks-to)).
What is read into memory (`MANIFEST.json`, `FILES.json`) and the zeros after the archive's end keep the ratio of an entry.
Measured on 2026-12-24 over the newest version of the 200 most used collections, which are 98 % of the Galaxy's downloads, and the other 14
majors of `community.general`: 213 of 214 are accepted, where 18 were refused before; the one left lists a file it does not hold. The largest ratio
is 21:1 (`vmware.alb` 32.1.4), so the margin is about five times.

### Q-ANS-177 · A large meta/runtime.yml never refuses an archive

Status: **Decided by the development agent on 2026-12-24** — selected from the options below; it stands until the owner objects.
**Built:** `runtimeFile` and `requiresAnsible` of [runtime.go](../../../internal/formats/ansible/collection/runtime.go). R-ANS-010, R-ANS-031.

Context: Quader takes one string of at most 256 characters from this optional file. A fault of it leaves the field empty (Q-ANS-30). Five majors
of `community.general` and `community.network` have a file above 64 KiB, and that of `community.aws` has more than 1,000 nodes.

| Option | For | Against |
|---|---|---|
| **(a) Digested as every member; read up to 1 MiB, 40,000 indicators and 20,000 nodes, else ignored with a warning (chosen)** | The numbers of the documentation's YAML ([Q-ANS-174](#q-ans-174--a-documentation-text-far-denser-in-yaml-than-its-node-bound-is-refused-before-its-tree-is-built)); the indicators are counted before the tree is built | A hostile file costs up to 48 MB allocated and 8 MB held (measured), against 8 MB allocated before |
| (b) Higher numbers, a larger file still refuses | The smallest change | The next larger file refuses a whole collection again |
| (c) Scan the text for the key without a tree | No memory to bound | A YAML reader of Quader's own |

**Choice:** (a). The file is kept beside its digest, so only the archive's ratio applies to it. The largest real one, of `community.general`
8.6.11, holds 229,667 bytes, 4,177 indicators and 7,204 nodes. The tree is charged to the request by its indicators before it is built
([Q-ANS-175](#q-ans-175--the-generators-loops-ask-no-context)); without room the import is `503 server_busy`, never an empty field.

### Q-ANS-178 · A bound an upstream's archive crosses is named as Quader's

Status: **Decided by the development agent on 2026-12-24** — selected from the options below; it stands until the owner objects.
**Built:** `boundCrossed` of [remote_fill.go](../../../internal/formats/ansible/remote_fill.go). R-ANS-018, R-ANS-020, R-ANS-031,
[R-UI-299](../api-and-ui.md#r-ui-299--a-failed-download-from-a-remote-says-why-with-its-technical-details-on-demand).

| Option | For | Against |
|---|---|---|
| **(a) The code `upstream_item_too_large` and a sentence that begins "Quader refused the upstream's archive of" (chosen)** | Shown as Quader's refusal and not tried again; Hex does the same | The sentence names the bound, the downloads show no limit and value of it |
| (b) `upstream_failed` as before | Nothing to do | Sends the administrator to the Galaxy for a bound of Quader's |
| (c) A key per bound with limit and value | The downloads show the numbers | The shared tar reader would hand out numbers for every format |

**Choice:** (a). An archive refused for its structure or a `FILES.json` that does not match stays the upstream's. Since
[Q-CUR-27530](../remote-curation.md#q-cur-27530--a-failed-download-names-a-remedy-only-where-its-bound-says-who-raises-it)
the shared reader marks its bounds, so the downloads name the limit and its value too.

### Q-ANS-179 · A role archive may start with the global header of git archive

Status: **Decided by the development agent on 2026-12-24** — selected from the options below; it stands until the
owner objects. **Built:** `checkRoleArchive` of [remote_fill.go](../../../internal/formats/ansible/remote_fill.go). R-ANS-020.

Context: GitHub's archive of a tag starts with a PAX global header. The check refused it, so no role of Ansible Galaxy could be installed
through a remote.

| Option | For | Against |
|---|---|---|
| **(a) The shared reader's option, in the one form of [Q-ARCH-1599](../architecture.md#q-arch-1599--a-pax-global-header-is-passed-over-only-as-git-archive-writes-it) (chosen)** | One line; Quader and the client read one archive | Another global header is refused; none was found in 98 of the 100 most used roles |
| (b) Write the archive anew without the header | Any header is admitted | Has to carry links and modes |
| (c) Refuse as before | Nothing to build | Roles stay unusable |

**Choice:** (a). The test upstream writes its role archives with the header, so every role case reads the form GitHub serves.

### Q-ANS-220 · What the database refuses in Ansible text is replaced before the text is measured

Status: **Decided by the development agent on 2026-12-24** — selected from the options below; it stands
until the owner objects. **Built:** the places of the table. R-ANS-031, R-ANS-034, R-ANS-035, R-ANS-053, R-ANS-056.

Context: PostgreSQL takes no U+0000. One in a role's README, a documentation file or `collection_info` failed the statement: the role could
not be installed through a remote, and a publish ended in a database error that names nobody.

| Option | For | Against |
|---|---|---|
| **(a) Replace it by U+FFFD, for a publish and a remote alike (chosen)** | The rule of [Q-ARCH-1596](../architecture.md#q-arch-1596--what-quader-reads-out-of-a-package-is-cleaned-where-it-is-written); a remote serves what its upstream serves; the archive is untouched | The page differs by a character nobody sees |
| (b) Refuse a publish, replace only a remote's | The publisher can repair it | Two rules for one character; refuses a collection Galaxy may take, over its README |
| (c) Document it | No code | An install fails with an error that names nobody |

**Choice:** (a). Some columns count bytes, and U+FFFD has three where U+0000 has one, so a text is cleaned before it is measured or cut:

| Text | Cleaned by |
|---|---|
| A role's description and README | `roleFacts`, `parseRoleContent` of [roles.go](../../../internal/formats/ansible/roles.go) |
| An upstream's `docs-blob/` | `ParseUpstreamDocs` of [docs.go](../../../internal/formats/ansible/galaxydoc/docs.go), the whole document at once |
| A generated README, file, entry and search text | [docgen.go](../../../internal/formats/ansible/docgen/docgen.go): `fileText`, `entry`, `text`; `roleDoc` of argspecs.go. A YAML escape makes a U+0000 the file does not hold, so the bytes of the file are not enough |
| The changelog | [changelog.go](../../../internal/formats/ansible/docgen/changelog.go), before its cut |
| `collection_info` | `reduceInfo` of [archive.go](../../../internal/formats/ansible/collection/archive.go) |

A name is not changed: a content name above 256 bytes, its column's length, makes an upstream's document invalid like every other bad name,
and in an archive it is a warning (`docs_invalid_name`) and no item; so is a file of `docs/` with such a name.

### Q-ANS-250 · A name pattern is folded as the name it is compared with

Status: **Decided by the development agent on 2026-12-24** — selected from the options below; it stands
until the owner objects. **Built:** `names.Normalize` of [names.go](../../../internal/formats/ansible/names.go), `namePattern` of
[checks.go](../../../internal/formats/formattest/checks.go). R-ANS-002, R-AUTHZ-005, R-ARCH-010 check 10.

Context: names are folded to lower case; a pattern kept as written, `Acme.*`, would match no collection, also as an exclude pattern, a claim or
a pin.

| Option | For | Against |
|---|---|---|
| **(a) Fold the pattern as the name, and let the format kit hold every format to it (chosen)** | The contract of the name rule; one line, and a check that covers every later format | The pattern is stored in lower case, not as typed |
| (b) Refuse an upper-case letter in a pattern | Nothing typed is changed | An exact name with capitals is folded without an error, so names and patterns would differ |

**Choice:** (a). The kit takes a pattern as it stands where the format's rule does not know one (npm, whose names keep their case).

### Q-ANS-251 · The multipart body of a publish ends at twice the archive limit and 1 MiB

Status: **Decided by the development agent on 2026-12-24** — selected from the options below; it stands
until the owner objects. **Built:** `maxPublishForm`, `readPublish` and `discard` of
[publish.go](../../../internal/formats/ansible/publish.go). Test: `TestR_ANS_008_AFormIsReadNoFurtherThanItsArchiveAllows` (unit). R-ANS-008.

Context: the archive's limit counts the decoded bytes of the part `file`. Part headers, repeated parts, the rest of an unknown part and the
line breaks of a base64 part counted toward nothing, so one request could be read without an end.

| Option | For | Against |
|---|---|---|
| **(a) A bound of raw bytes over the whole form, twice the archive limit and 1 MiB (chosen)** | Holds whatever the form is made of; base64 in lines is 1.37 times the archive, so no real publish meets it | A second number beside the archive limit, fixed and not a setting |
| (b) The upload limit over the whole form, as Helm, Pub and RubyGems ([Q-HELM-110](helm.md#q-helm-110--an-uploads-form-is-held-to-the-upload-limit-as-a-whole)) | One rule for every form | A repository limit close to an archive's size would refuse the archive as the client encodes it |
| (c) One form reader for every format, with a budget for everything beside the file | One loop instead of several | A change of four formats that closes nothing more |

**Choice:** (a). The archive keeps its own limit and its own answer; the bound of the form only ends what is no archive.

### Q-ANS-1360 · A role lookup of a protected name is not sent

Status: **Decided by the development agent on 2026-12-25** — selected from the options below; it stands until
the owner objects.

Context: `role install` and `role info` look a role up by its owner and name. The lookup is a stored document and no query, so the search guard
of [Q-CUR-1350](../remote-curation.md#q-cur-1350--a-query-names-no-package-the-remote-keeps-from-its-upstream-and-a-search-text-is-read-word-by-word)
does not see it. The rules name a role by the upstream's number
(Q-ANS-36), which only this lookup tells.

| Option | For | Against |
|---|---|---|
| (a) Ask `KeepsAway` for the name, as for a word of a search | One call | It holds the stems of a pattern and, in mode `onlyAllowed`, every name no rule allows: a role allowed as `role/16` could not be installed |
| **(b) Judge the name exactly: a block, a claim or a pin rule of that name keeps it here (chosen)** | What the rules deliver installs as before | In mode `onlyAllowed` the number of an allowed role has to be turned into its name first ([Q-ANS-30180](#q-ans-30180--a-remote-that-allows-roles-by-number-looks-up-those-roles-alone)) |
| (c) Send no lookup in mode `onlyAllowed` | No name leaves | No role can be installed in that mode |

**Choice:** (b), the exact name decides.

| `<owner>.<name>` | The lookup |
|---|---|
| a rule blocks it, or a claim or a pin rule keeps it from the remote | not sent, no role found |
| no rule allows it, and none can allow a role (mode `onlyAllowed`) | not sent, no role found |
| no rule allows it, and rules allow roles by number alone (`role/16`) | sent if it is the name of one of those roles, else not sent, no role found (Q-ANS-30180) |
| no rule allows it, and a pattern can match a role (`role/*`, `**`) | sent; each role of the answer is kept as its number is delivered ([H-5070](../../security/ansible-remote.md#h-5070--a-remote-that-allows-roles-by-a-pattern-looks-every-role-up-by-its-name)) |
| anything else | sent |

Through a virtual repository the member is passed over and the next one is asked; the role search passes a member over the same way, so the
virtual repository's own claims and pin rules count for both.

**Applied in the spec:** R-ANS-020, R-ANS-022; [remote-curation.md](../remote-curation.md) R-CUR-002, R-CUR-003. Code: `roleLookupKept` of
[role_search.go](../../../internal/formats/ansible/role_search.go), `virtualRolesFind` and `virtualRoleSearch` of
[virtual_roles.go](../../../internal/formats/ansible/virtual_roles.go), `KeepsName` of
[searchguard.go](../../../internal/formats/searchguard/searchguard.go). Tested by `TestR_ANS_020_ALookupOfAProtectedNameStaysHere`,
`TestR_ANS_022_AMemberARolesNameIsKeptFromIsNotAskedForIt` and kit check 23 (unit).

### Q-ANS-5390 · A removed archive takes the documentation no stored document stands for

Status: **Decided by the development agent on 2026-12-26** — selected from the options below; it stands until
the owner objects. **Built.** R-ANS-043.

Context: the cache cleanup removes a version's stored `docs-blob/` document and keeps its rows while the archive is cached (Q-ANS-162). When the
archive goes later, they have to go too, and so do the announced digest and the fetch row.

| Option | For | Against |
|---|---|---|
| (a) A sweep in the cleanup drops rows whose stored document and archive are both gone | One statement | Rows stay until a cleanup runs, and it does not run for a person's deletion or the retention of a mirror without an unused period |
| **(b) The removal of the archive takes them in its own transaction, when the document is gone (chosen)** | Exact for every way an archive goes | A removal reads which of its versions still have a stored document |
| (c) The removal of the archive takes them always | Simplest | The stored document would stand without its rows: the route would serve what the screens do not show |

**Choice:** (b). Whichever of the two goes last takes the rows: the document through `DropDocumentRows`, the archive through `ItemsRemoved`.
The documentation follows the `docs-blob/` document, the announced digest the version document; each takes the fetch row with it. The read
locks the stored documents it finds, so a cleanup that removes one at the same moment waits and sees the archive gone. Supersedes Q-ANS-79.
[Q-ANS-14850](#q-ans-14850--what-a-remote-keeps-beside-an-archive-goes-with-the-last-of-what-it-was-read-from)
holds every other row a remote keeps to the same rule.

**Applied:** `ItemsRemoved` of [remote_rows.go](../../../internal/formats/ansible/remote_rows.go), the statement
`AnsibleRemoteStoredDocuments`. Tests: `TestR_ANS_043_ARemovedArchiveTakesTheRowsOfItsVersionThatNoStoredDocumentStandsFor` (unit),
`TestR_ANS_043_ARemovedArchiveTakesTheDocumentationOnlyOnceTheDocumentIsGone` (integration `ansibleremote`).

### Q-ANS-5391 · The first member that holds the version ends the walk for its documentation

Status: **Decided by the development agent on 2026-12-26** — selected from the options below; it stands until
the owner objects. **Built.** R-ANS-041, R-ANS-036.

Context: two members can hold one version number with different archives. If a member that holds the version without documentation does not end
the walk, a page shows the documentation of an archive the virtual repository does not serve.

| Option | For | Against |
|---|---|---|
| (a) Local members end the walk, remote ones only when their version document is stored | No upstream request | A remote whose document is not stored yet is passed, and the answer changes once it is |
| **(b) Every member that holds the version ends it; a remote one without documentation is asked for its version document through the engine (chosen)** | Exact, and the same before and after a fill | At most one more upstream request per remote member while the document is fresh, only where a member follows |
| (c) As before | No request | Documentation of other bytes |

**Choice:** (b). A caller who may not fill a remote member's cache starts no request: the member's stored documents decide. A member whose wiki
the caller may not read stays passed (R-AUTHZ-034). The screens follow the same rule for a named virtual repository. Such a caller's read
also no longer records the version's documentation as `unavailable`: a refusal of the caller is no failure of the upstream. Supersedes the
fall-through of Q-ANS-74.

**Applied:** `virtualDocs`, `docsMembers`, `memberDocs` and `memberHolds` of
[handlers_docs.go](../../../internal/formats/ansible/handlers_docs.go), `docsHolder` of
[ansible_docs.go](../../../internal/api/v1/ansible_docs.go). Tests: `TestR_ANS_041_TheDocumentationComesFromTheMemberTheVersionComesFrom`,
`TestR_ANS_033_ARefusedCallerIsNoFailureOfTheUpstream`, `TestR_ANS_036_TheDocumentationOfANamedRepositoryIsItsFirstHoldersAlone` (unit).

### Q-ANS-5392 · A replica builds four docs-blob answers at a time and charges them to the memory guard

Status: **Decided by the development agent on 2026-12-26** — selected from the options below; it stands until
the owner objects. **Built.** R-ANS-035.

Context: a full answer reads up to 16 MiB, renders it and holds the document until it is written; and many may do so at once. The caller's
budget applies as to any document (R-LIM-004, R-LIM-006), an anonymous caller's per address, and counts requests, not memory.

| First build, measured on 2026-12-26 | Answer | Held beside the source | Time |
|---|---|---|---|
| 6.3 MB of prose | 6.3 MB | 21 MB | 0.34 s |
| 15.9 MB of prose | 15.9 MB | 31 MB | 0.99 s |
| 6.3 MB of links | 15.2 MB | 46 MB | 1.5 s |
| 6.3 MB of images | 31.2 MB | 81 MB | 1.4 s |

| Option | For | Against |
|---|---|---|
| (a) A number of builds at a time per replica | Bounds processor time and memory | The answer waits in memory for a slow client, outside the count |
| (b) A charge to the memory guard | Bounds memory across all routes | Four builds or forty take the same processors |
| **(c) Both: a place while it is built, a charge until it is written (chosen)** | Each bounds what the other does not; a slow client holds no place | Two refusals, both `503 server_busy` |
| (d) Keep the built answer in the object store | A repeated read costs a copy | A second stored form that every change of the policy makes stale |

**Choice:** (c). Four places, 2 seconds of waiting, `Retry-After: 1`; the charge is four times the source, which prose stays below and markup of
nothing but images exceeds. A remote's 304 takes neither a place nor a charge; a local one takes a place while its rows are read.

**Applied:** [docs_build.go](../../../internal/formats/ansible/docs_build.go). Tests:
`TestR_ANS_035_AReplicaBuildsAtMostItsSlotsOfDocumentationAtATime`,
`TestR_ANS_035_ADocumentationAnswerIsChargedAndHoldsNoSlotWhileItIsWritten` (unit).

### Q-ANS-5393 · Galaxy's PATCH is answered with a task that is completed

Status: **Decided by the development agent on 2026-12-26** — selected from the options below; it stands until
the owner objects. **Built.** R-ANS-060.

Context: pulp_ansible answers the `PATCH` of the collection document with `202 {"task": "<href>"}`, and galaxykit polls that address until the
`state` is neither `running` nor `waiting` (Q-ANS-161). A `200` with the document makes such a client fail after the change is made.

| Option | For | Against |
|---|---|---|
| (a) `200` with the collection document, as before | One request | A client that waits for the task fails |
| (b) `202` with a task kept in a table | A task per change | Rows and their cleanup for a change that is done when it is answered |
| **(c) `202` with a task derived from the collection, always `completed` (chosen)** | The client's wait ends at its first read; nothing is stored | Every change of a collection names the same task |

**Choice:** (c). The task's id is the collection's; its times are the collection's last change; another id is 404. Reading it takes `read`, the
`PATCH` now `deploy` alone, for its answer shows no document. Supersedes the `200` of Q-ANS-161.

**Applied:** `handleCollectionPatch` and `handleChangeTask` of [deprecation.go](../../../internal/formats/ansible/deprecation.go), the route
`ansible.collection.task`. Tests: `TestR_ANS_060_GalaxysPatchDeprecatesTheCollection` (unit), kit check 9, the `PATCH` of
`TestR_ANS_060_ACollectionIsDeprecatedThroughTheManagementAPIAndServed` (`ansiblelocal`).

### Q-ANS-5394 · The client images install every package by its hash

Status: **Decided by the development agent on 2026-12-26** — selected from the options below; it stands until
the owner objects. **Built.** R-ANS-032.

| Option | For | Against |
|---|---|---|
| (a) Exact versions | A short file | A file replaced under its version is not noticed |
| **(b) `pip install --require-hashes` from a file that pins every package with the SHA-256 of its files for both architectures (chosen)** | The build fails on other bytes and on a package the file does not name | The hashes are resolved again with every change of a version |

**Choice:** (b). The file is given to pip as a requirements file: pip 24.0 of the older image refuses a package whose hash stands only in a
constraint. [check-pins.mjs](../../../test/e2e/ansibleclients/check-pins.mjs) fails on a package without a hash and on an install without
`--require-hashes`.

### Q-ANS-9940 · An entry takes over the fragments of other collections when it is read, from any repository its reader may read

Status: **Decided by the development agent on 2026-12-26** — selected from the options below; it stands until
the owner objects. **Built.** R-ANS-063.

Context: the owner decided on 2026-12-26 that a generated entry merges the fragments of the collections the installation holds and names the
others, and that no text of `ansible.builtin` is shipped. That leaves what "holds" means: for whom, which version, and what a later change does.

| When it is merged | For | Against |
|---|---|---|
| (a) At the publish, into the stored entry | One read of the rows shows it; the search finds it | The publisher's rights would decide what every reader sees; a collection uploaded later never shows, a deleted one stays |
| (b) As (a), with a job that writes the entries again when a collection changes | A later change shows, after the job | The rights as in (a), or rows per reader; one upload of a widely used collection writes every entry that names it |
| **(c) At each read, from the fragments kept with their own version (chosen)** | The reader's own rights decide; a change shows at the next read; nothing is stored twice | A few statements more for an entry that names such a fragment; the search does not see the options |

| Which repositories count | For | Against |
|---|---|---|
| (d) The documentation's own repository | The simplest rule | A collection is seldom beside those it builds on: most names would stay listed |
| (e) Its project | The project's people know its repositories | Narrower than the decision |
| **(f) Every repository of the installation the reader may read, the nearest first (chosen)** | The decision as it was given, narrowed by the permissions alone | A page can hold text of a project that has nothing to do with it; it is named with its repository |

**Choice:** (c) and (f). The highest version the declared dependency admits is what an install takes; a version outside the range would show
options the module does not get. `docs-blob/` is a client's document of one address, so it takes what that address serves. A Bastion's
catalogue merges nothing: it renews a page by the version's rows, and what another collection adds would go stale unseen.

**Revisit** when the search must find such options, or when the fragments of `ansible.builtin` are wanted after all (then the question of which
ansible-core's). Supersedes the rejection of option (c) of Q-ANS-96.

**Applied:** `Foreign` and `PickHeld` of [foreign.go](../../../internal/formats/ansible/docgen/foreign.go), `foreignDocs` of
[ansible_fragments.go](../../../internal/api/v1/ansible_fragments.go), `withFragments` of
[docs_fragments.go](../../../internal/formats/ansible/docs_fragments.go), the table `ansible_doc_fragments`.

### Q-ANS-14850 · What a remote keeps beside an archive goes with the last of what it was read from

Status: **Decided by the development agent on 2026-12-26** — selected from the options below; it stands until
the owner objects. **Built.** R-ANS-018, R-ANS-056, R-ANS-060.

Context: by Q-ANS-5390 the documentation and the digest leave with the last of archive and document. More belongs to a removed archive: the
generic version, the upstream's deprecation, the facts of a role and its README, rows the statements of Q-ANS-162 keep for a held version. A
document that is fresh or answered as unchanged runs no fill, so a
row dropped beside a stored document would not come back either.

| Option | For | Against |
|---|---|---|
| (a) Each row goes with the archive, whatever is stored | One rule, no read of the documents | A stored lookup would name a role whose facts are gone, until the upstream's answer changes |
| (b) Each row goes with its document, whatever is held | One rule | The page of a held version loses its deprecation, facts, README and documentation while clients still install it |
| (c) Each row goes with either and is read again at the next request | Nothing outlives its source | A page view would ask the upstream, or show nothing until a client comes |
| **(d) Each row goes with the last of the two, in the transaction that removes it, and comes back with the archive (chosen)** | Nothing shown is without a source; a held version keeps its page | A removal reads which documents are stored; a role's removal reads the names of the stored lookups |

**Choice:** (d); the table of R-ANS-018 names the source of each row. The generic version comes from the archive alone and always goes
with it, first: the statements then see what is still held. A lookup is stored as it was asked, so its owner and name are compared with the
facts without case. A lookup whose answer no longer lists a role drops its facts; those of a held role are marked (`recorded_at` is
`-infinity`) and go with its last archive. A cached archive queues the fetch of its documentation when it has none, and the README's job reads
a stored content document itself. No migration.

**Applied:** `ItemsRemoved`, `dropVersions` and `dropRoleFacts` of [remote_rows.go](../../../internal/formats/ansible/remote_rows.go),
`onRoleFacts` of [roles.go](../../../internal/formats/ansible/roles.go), `queueMissingDocs` of
[remote_fill.go](../../../internal/formats/ansible/remote_fill.go), `roleReadme` of
[docs_job.go](../../../internal/formatdata/ansible/docs_job.go). Tests: `TestR_ANS_018_WhatARemoteShowsOfARemovedArchiveGoesWithIt`,
`TestR_ANS_018_ACachedArchivesDocumentationIsFetchedAgain` (unit), `TestR_ANS_018_WhatARemoteKeepsOfAVersionGoesWithWhatItWasReadFrom`
and `TestR_ANS_018_R_STOR_045_ARemovalBesideTheCleanupWaitsForItAndLeavesNoRow` (integration `ansibleremote`).

### Q-ANS-20240 · The documentation's similar names come from the vocabulary, which its writer fills

Status: **Decided by the development agent on 2026-12-26** — selected from the options below; it stands until
the owner objects. **Built:** `PutDocs`, `DocCandidates` and `SearchDocs` of [docs_store.go](../../../internal/formatdata/ansible/docs_store.go),
`similarDocs` of [docs_search_api.go](../../../internal/api/v1/docs_search_api.go). Tests:
`TestR_ANS_058_TheDocumentationIsSearchedAcrossCollections`, `TestR_ANS_058_TheDocumentationSearchCostsAFixedNumberOfStatements`.

Context: the search across collections (R-ANS-058) reads an index of word beginnings (Q-ANS-127), which finds no misspelled module.
Unlike the kinds of [Q-API-7500](../api-and-ui.md#q-api-7500--the-kinds-read-row-by-row-compare-the-text-with-the-names-themselves) it may
hold hundreds of thousands of entries and must not read them all.

| Option | For | Against |
|---|---|---|
| **(a) The writer of the documentation adds the words of the entries' names to `search_words`; the 8 words most like the text are looked up through the index there is (chosen)** | No migration and no index; one statement per version written | Which 8 words are followed depends on every name ([Q-API-500](../api-and-ui.md#q-api-500--every-search-of-names-matches-on-one-ladder-equal-prefix-word-start-part-similar)) |
| (b) A trigger on `ansible_doc_entries`, as on files and packages | No writer can forget it | A migration; a trigger's run per entry, of which a version may have thousands |
| (c) The text against every entry's name | No vocabulary | Reads every entry, which Q-ANS-127 ended |

**Choice:** (a). `PutDocs` is the only writer of the entries. Only the name is matched, not the description or the options: a guess on a
word of a text would answer far more than was meant. The similar names are read only when the page has room, and an entry the text
itself finds is not repeated. More than 20,000 versions with a similar word find nothing instead of refusing the search. Documentation
stored before this is found by a similar name once it is built again.

**Applied in the spec:** R-ANS-058; [api-and-ui.md](../api-and-ui.md) R-API-062.

### Q-ANS-19880 · What a role's archive says of it is kept in a row of the archive

Status: **Decided by the development agent on 2026-12-26** — selected from the options below; it
stands until the owner objects. **Built.** R-ANS-018, R-ANS-020, R-ANS-044, R-ANS-052, R-ANS-056.

Context: the owner decided on 2026-12-26 that a role's page shows its minimum Ansible version, its platforms, its licence and its entry points.
None is in the Galaxy's API; all are in the role's archive, which the fill reads once to check it. The facts of `ansible_roles` are one row
per role and stand for a lookup (Q-ANS-14850); an archive speaks for one version.

| Option | For | Against |
|---|---|---|
| (a) Columns of `ansible_roles` | No table | One row for every version of a role; it stays while a lookup stands, so it would outlive the archive it was read from |
| (b) The entry points as rows of `ansible_version_docs`, the rest beside them | The documentation search finds them | Those rows name no archive: each way an archive goes would have to remove them; two places for one read |
| **(c) A table `ansible_role_archives`, one row per archive, which references its item with `ON DELETE CASCADE` (chosen)** | Goes with the archive however that is removed; no removal hook; one read, one row | The documentation search across collections does not read it ([H-5114](#h-5114--the-documentation-search-across-collections-does-not-find-the-entry-points-of-a-role-read-through-a-remote)) |
| (d) Reading the archive when the page is opened | Nothing stored | Up to 256 MiB read for a page view |

**Choice:** (c), as `ansible_collection_versions` holds the manifest. The row is written in the transaction of the fill, also for a role that
names nothing, so that the reindex reads each archive once; it names the generator that read it. The entry points have the shape of a collection's
role, so the operations and the screens of R-ANS-036 and R-ANS-052 show them, under the role's name. The tab Documentation is there only
for a version with entry points. A fact past its bound is left out and never refuses an archive: a remote delivers what its upstream has.

**Applied:** [rolearchive.go](../../../internal/formats/ansible/docgen/rolearchive.go), `checkRoleArchive` and `commitRole` of
[remote_fill.go](../../../internal/formats/ansible/remote_fill.go),
[role_archives_store.go](../../../internal/formatdata/ansible/role_archives_store.go), the migration
[00388_ansible_role_archives](../../../internal/meta/postgres/migrations/00388_ansible_role_archives.sql).

### Q-ANS-30180 · A remote that allows roles by number looks up those roles alone

Status: **Decided by the development agent on 2026-12-31** — selected from the options below; it stands until the
owner objects. **Built.** R-ANS-018, R-ANS-020, R-ANS-056.

Context: a client looks a role up by its owner and name; a rule names it by the upstream's number (Q-ANS-36). In mode `onlyAllowed` a lookup
should leave only for a role the operator allowed.

| Option | For | Against |
|---|---|---|
| (a) A rule may name a role by owner and name | An operator writes what a person reads | `geerlingguy.pip` is a collection's name, and a role's name can change while its number stays; every place that decides `role/<id>` would need both ([H-856](../../security/ansible-remote.md#h-856--the-patterns-of-a-remote-see-a-role-by-its-id-and-not-by-owner-and-name)) |
| (b) Every lookup is sent once a rule allows a role | Nothing to read first | The mode promises "only what is allowed" |
| **(c) The name of each allowed number is read by the number, and a lookup is sent for those names alone (chosen)** | The rules stay as they are; the upstream is asked for a number it gave | The first lookup after new rules reads the allowed roles |
| (d) As (c), and the lookup is answered from the documents read | No lookup leaves | Quader would compose the upstream's lookup answer from another document |

**Choice:** (c).

| Question | Rule |
|---|---|
| Which rules | the numbers of the rules on `role/<id>` or on one of its versions that allow, and that the repository's patterns admit; a pattern that can match a role allows any, and the lookup is sent (H-5070) |
| Where the name is from | the facts of the role (`ansible_roles`) while they are at most the metadata period old and were read at the address the repository has (`remote_url`, [Q-REPO-206370](../repositories-and-proxy.md#q-repo-206370--a-cached-document-carries-the-address-it-was-asked-at)), else its document `v1/roles/<id>/`, at most 1 MiB, stored as every document; a number the upstream does not have is remembered for the period of a missing document; a role the upstream removes later keeps its stored document and with it its name (R-REPO-029) |
| How much one lookup reads | at most 64 documents, four at a time: first the role last known by the name, then the roles never read, then the others |
| Names still unread after that | the lookup finds no role and is not sent; the next one reads on |
| A document that cannot be read | the lookup fails with that error and is not sent, unless the role was last known by the name: then it goes on as with every stored document |

**Applied:** `AllowedBelow` of [rules.go](../../../internal/remotecuration/rules/rules.go), `roleLookupKept` of
[role_search.go](../../../internal/formats/ansible/role_search.go), [role_names.go](../../../internal/formats/ansible/role_names.go),
`checkRoleDocument` and `onRoleFacts` of [roles.go](../../../internal/formats/ansible/roles.go), `DropDocumentRows` and `dropRoleFacts` of
[remote_rows.go](../../../internal/formats/ansible/remote_rows.go), `RoleNames` of
[roles_store.go](../../../internal/formatdata/ansible/roles_store.go). No migration. Tests: `TestR_ANS_020_ALookupIsSentForAnAllowedRoleAlone`,
`TestR_ANS_020_ALookupReadsABoundedNumberOfRoles`, `TestR_CUR_002_WhatTheRulesAllowBelowAFolder` (unit),
`TestR_ANS_020_ARemoteThatDeliversAllowedRolesAsksForThoseAlone` (integration `ansibleremote`),
`TestR_ANS_022_ARoleLookupPassesOverAMemberThatDoesNotAllowTheRole` (integration `ansiblevirtual`).

### Q-ANS-40730 · The argument specs of a remote's roles are rows of their own, joined when the documentation is read

Status: **Decided by the development agent on 2026-12-31** — selected from the options below; it stands
until the owner objects. **Built.** R-ANS-052, R-ANS-036, R-ANS-058.

Context: a remote's documentation of a collection is the upstream's document, which has a role's README and no entry points; the argument
specs are in the archive. The two arrive in either order, and each can be read again alone.

| Option | For | Against |
|---|---|---|
| (a) The specs are written into the rows of the upstream's entries | One table to read | Whichever arrives second has to find and keep what the other wrote |
| (b) The archive's documentation replaces the upstream's | One source for both classes | The upstream's document is what the Galaxy shows and what a client gets |
| **(c) A table of their own, joined to the role's entry at the read (chosen)** | Each source replaces its own rows whole; the upstream's document stays as received | One table more |

**Choice:** (c). `ansible_role_specs` holds one row per role whose specs can be read, written with the changelog and the fragments at the fill of
the archive, read again by the reindex for a row of an older generator (R-ANS-044), and gone with the version. The tree, the entry, the
searches and the words of a Bastion's catalogue join it; the short description is the specs' where the upstream's is empty.

**Applied:** `ArchiveTextsReader` of [archivetexts.go](../../../internal/formats/ansible/docgen/archivetexts.go), `Generator.RoleSpecs` of
[argspecs.go](../../../internal/formats/ansible/docgen/argspecs.go),
[rolespecs_store.go](../../../internal/formatdata/ansible/rolespecs_store.go), the statements of
[ansible_docs.sql](../../../internal/meta/postgres/queries/ansible_docs.sql). Migration `ansible_role_specs`.

### Q-ANS-41580 · A role's id is the upstream's number, or the text of another Quader's virtual repository

Status: **Decided by the development agent on 2027-01-01** — selected from the options below; it stands until
the owner objects. **Built.** R-ANS-020, R-ANS-022.

Context: a virtual repository serves a role under `<member tag>-<number>` (Q-ANS-19), and the upstream of a remote can be such a repository.

| Option | For | Against |
|---|---|---|
| **(a) The id is a text, the number or the number behind member tags, and is kept as it came (chosen)** | One id from the lookup to the archive, as the client has it; a virtual repository puts its own tag before it | The column and the lists of ids are texts |
| (b) The remote gives each role a number of its own | Ids stay numbers | A table of ids, and a rule by `role/<id>` would name a number nobody else knows |
| (c) The remote reads the number behind the tags alone | No new form | Two members of the upstream can hold different roles under one number |

**Choice:** (a).

| Question | Rule |
|---|---|
| The form | `([0-9a-f]{16}-){0,3}[1-9][0-9]{0,11}`, at most 64 characters: one spelling per role; any other id names no role |
| Whose tag is which | the first tag is the member's of the repository that serves the id, and it is checked against that repository's members; what follows is the upstream's and never names a member here |
| What names the role | its package `role/<id>` with the whole id, to the patterns, the rules and the grants; the package belongs to one repository, so an upstream's id names no role of another |
| The archive | its `download_url` is on the other Quader's origin, which the remote takes ([Q-ANS-56140](#q-ans-56140--a-roles-archive-may-lie-on-the-upstreams-own-origin)) |

**Applied:** `roleIDOK` and `roleIDIn` of [paths.go](../../../internal/formats/ansible/paths.go), `decodeRoleID` of
[virtual_roles.go](../../../internal/formats/ansible/virtual_roles.go), the migration
[00425_ansible_role_ids](../../../internal/meta/postgres/migrations/00425_ansible_role_ids.sql). Tests:
`TestR_ANS_020_ARoleKeepsTheIdItsUpstreamGivesIt`, `TestR_ANS_020_ARoleHasOneSpellingOfItsId`, `TestR_ANS_022_ARoleIdNamesItsMember` (unit),
`TestR_ANS_020_ARemoteOfAnotherQuadersVirtualRepositoryServesItsRoles` (integration `ansibleremote`),
`TestR_ANS_022_ARoleOfAnotherQuadersVirtualRepositoryIsServedThroughAMember` (integration `ansiblevirtual`).

### Q-ANS-55510 · A term of the search inside a version is matched by each of its words

Status: **Decided by the development agent on 2027-01-01** — selected from the options below; it stands
until the owner objects. **Built:** `termQueries` of [docs_store.go](../../../internal/formatdata/ansible/docs_store.go), `docEntryMatches` of
[docs-model.ts](../../../web/src/app/views/packages/docs-model.ts). Tests: `TestR_ANS_036_ATermIsSearchedByItsWords`, the fixture of
`TestR_BAS_124_TheBrowsersSearchOfAVersionIsTheMainInstallations`.

Context: an entry's search text is stored as its words, split at every character that is no letter, mark or digit, so the option `listen_port`
stands there as `listen` and `port`.

| Option | For | Against |
|---|---|---|
| **(a) Each word of the term begins a word of the entry (chosen)** | The rule of the search across collections (R-ANS-058); no stored value changes | Finds an entry that has both words apart too, as a search of two terms does |
| (b) The words of the term beside each other | More exact | The words a Bastion's catalogue carries have no positions, so the two installations would differ |
| (c) The stored text keeps the joined name too | Exact | Every version read again, more words within the bound of the search text, and a third rule |

**Choice:** (a), at the main installation, for a role of its own and in the browser of a Bastion alike.

**Applied in the spec:** R-ANS-036, Q-ANS-67, [bastion.md](../bastion.md) Q-BAS-418.

### Q-ANS-55520 · A role whose argument specs could not be read says so to every reader

Status: **Decided by the development agent on 2027-01-01** — selected from the options below; it stands
until the owner objects. **Built.** R-ANS-052, R-ANS-036, R-ANS-056.

Context: a role's options are missing on its page where Quader could not read its argument specs, and a remote has nobody who published the role
and reads the warnings.

| Option | For | Against |
|---|---|---|
| **(a) One sentence on the role's page for every reader, in both classes, the code under Technical details (chosen)** | A fact of the package, as an unread file is | One more member of the entry |
| (b) The warning for who publishes alone | Nothing new | A remote's reader takes the role for one without options |

**Choice:** (a). The warning's text stays with who may deploy. The code is kept beside the specs: in `ansible_role_specs` for a collection's role,
a local one's included, whose document is then empty, and in `ansible_role_archives` for a role of its own.

**Applied:** `refusedSpecs` of [argspecs.go](../../../internal/formats/ansible/docgen/argspecs.go), the migration
[00430_ansible_role_specs_refused](../../../internal/meta/postgres/migrations/00430_ansible_role_specs_refused.sql), `quader-unread-note` of
[unread-note.ts](../../../web/src/app/views/packages/unread-note.ts).

### Q-ANS-56140 · A role's archive may lie on the upstream's own origin

Status: **Decided by the development agent on 2027-01-01** — selected from the options below; it stands until
the owner objects. **Built.** R-ANS-020, R-ANS-022.

Context: the public Galaxy names role archives on GitHub, another Quader on its own address. A collection's archive is taken from the
upstream's origin ([Q-ANS-164](#q-ans-164--an-archive-address-is-checked-by-the-rule-the-fetch-applies)).

| Option | For | Against |
|---|---|---|
| **(a) The upstream's origin passes as it does for a collection, over `https` alone (chosen)** | The address the administrator entered is enough; one rule of the origin for roles and collections | The upstream's documents decide the address on its own host, as they do for a collection |
| (b) The upstream's host is entered under `remote.extraHosts` | No change of the rule | The same host twice; an entry lets every port of the host pass |

| A role's archive under the upstream `https://quader.example/api/ansible/web/roles/` | Taken |
|---|---|
| `https://quader.example/…`, `https://quader.example:443/…` | yes: the origin, the default port written out or not |
| `https://quader.example:8443/…` | no: another port |
| `https://quader.example/…` under the upstream `http://quader.example/…` | yes: the same host, each scheme at its default port; without the credential |
| `http://quader.example/…`, also under an `http` upstream | no: a role's archive announces no digest and comes over `https` alone |
| `https://user:password@quader.example/…` | no: an address with a user part |

**Choice:** (a). The fetch carries the remote's credential where scheme, host and port are the upstream's, as the fetch of a collection's
archive does; the `https` address of an `http` upstream's host is taken without it. **Applied:** `onOrigin` and `roleHostAllowed` of [remote_docs.go](../../../internal/formats/ansible/remote_docs.go). Tests:
`TestR_ANS_020_ARolesArchiveIsOnTheUpstreamsOriginOrAnExtraHost` (unit), the two integration tests of Q-ANS-41580, whose remotes name no
further host.

### Q-ANS-15610 · A page link names no origin

Status: **Decided by the development agent on 2027-01-02** — selected from the options below; it stands until
the owner objects. **Built.** R-ANS-004, R-ANS-017, R-ANS-020, R-ANS-022.

Context: Quader wrote every page link as an absolute URL, and ansible-core 2.17.14 did not install a collection of more than 100 versions
through it. How the clients join `links.next` of a version list and `next_link` of a role's versions, read in `galaxy/api.py`:

| ansible-core | `links.next` | `next_link` |
|---|---|---|
| 2.15.8, 2.17.14 | the list's address without its query, its path replaced by the link: an absolute URL gives `https://hosthttps://host/…` | the origin of the server's address, then the link |
| 2.21.6 | `urljoin(<server's address>, link)`: takes both forms | as 2.17.14 |

| Option | For | Against |
|---|---|---|
| **(a) The absolute path with the query, a path of the base URL included (chosen)** | Every supported release resolves it to the right address; the public Galaxy writes it | None found |
| (b) The absolute URL | Names its host | A release that joins as 2.17.14 stops after 100 versions; a role offers every release only its first 50 |
| (c) A link relative to the document, `?limit=…&offset=…` | Short | 2.21.6 refuses a link that has no scheme and does not start with `/` |

**Choice:** (a), for the four `links` of a version list in every class and for `next_link` and `previous_link` of a role page; its `next` and
`previous` stay whole, as the Galaxy's. A remote reads the page's number or offset out of either form, so a Quader over another Quader
works with both. A Bastion passes the links through as they are.

**Applied:** `HostRelative` and `RenderVersionList` of [galaxydoc.go](../../../internal/formats/ansible/galaxydoc/galaxydoc.go),
`renderRolePage` of [remote_docs.go](../../../internal/formats/ansible/remote_docs.go). Tests:
`TestR_ANS_004_EveryClientFollowsTheLinksOfAVersionList` (unit, the two ways to join), the paging tests of `ansibleremote`, and
`TestAnsibleRemote`, where 2.17.14 installs a version from the third page. Run once by hand on 2027-01-02: both releases installed the newest
version and one of the last page through a remote (250 versions), a local repository (105) and a virtual one over each, and 2.17.14
through a remote over another repository of Quader.

### Q-ANS-15620 · A plugin an upstream lists twice is one entry

Status: **Decided by the development agent on 2027-01-02** — selected from the options below; it stands until
the owner objects. **Built.** R-ANS-035.

Context: on 2027-01-02 the public Galaxy's documentation of `community.general` was refused with "content filter from_toml is listed
twice", and the collection had none in Quader. The reader compares the type and the name, so the list names the filter twice and no filter
is taken for a test. Its importer lists one item per file of `plugins/<type>/`; a filter whose documentation stands in a `.yml` of its name
is two files there, as in several collections. That `from_toml` is such a pair is concluded from this, not read: the document was not
kept.

| Option | For | Against |
|---|---|---|
| **(a) One entry per type and name: the first item that holds documentation or a README, else the first (chosen)** | The documentation shows, whichever of the two files the upstream attached it to | Of two documented items the second is not shown |
| (b) The first item | Simpler | The entry is empty where the source comes first and only the sidecar's item is documented |
| (c) Both entries | Nothing left out | Two rows with one address and one key in the database |
| (d) Refuse the document (as built before) | Strict | One repeat hides the documentation of a whole collection |

**Choice:** (a). Every item counts towards the 5,000 of the list and is held to the grammar of its name and type; the bounds of an entry and of a
version stand. **Applied:** `addContents` of [docs.go](../../../internal/formats/ansible/galaxydoc/docs.go). Test:
`TestR_ANS_035_APluginListedTwiceIsOneEntry` (unit).

## What this does not cover

### H-5112 · The facts of a role are matched to a stored lookup by owner and name

Stage: the removal of a role's last archive and of a lookup at a remote (R-ANS-018, Q-ANS-14850). A lookup's row records what was asked, not the
ids it was answered with. An upstream that answers with a role of another owner or name than asked keeps that role's facts after the lookup
went, or loses them while it is stored; and a removed lookup takes the facts of a role the remote holds no archive of though the same lookup in
another spelling of the case is stored. The role is then shown as `role/<id>` until its next changed lookup. Dormant with the public Galaxy, which
answers the owner and name asked; the second case needs two spellings and is live but shows nothing until an archive of the role is cached.
What makes it real: an upstream with aliases for owners.

### H-2181 · A refusal of the archive's identity comes after its bytes were sent

Stage: the screens' publish and the client's (R-ANS-008, R-ANS-061). The name, the version and so the namespace's claim, a stored or tombstoned
version and the shadowing check are known only once the archive was read, so such a refusal comes after the whole upload; only the coarse
`deploy` on the repository and a declared length above the bounds are refused before the body is read. Live for every publish; bounded by
`ansible.max_archive_bytes`. Galaxy's upload behaves alike.

### H-2183 · The import does not check a licence against SPDX, the sanity ignore files or the execution environment's files

Stage: the import of a local publish (R-ANS-062). galaxy-importer refuses a `license` entry that is no SPDX identifier, warns of the files
`tests/sanity/ignore-*.txt` with the count of their lines, and warns of a dependency file `meta/execution-environment.yml` names that the
archive lacks. Quader checks none of the three: the first needs the SPDX list in the binary, the other two read members the reader only
hashes today. Live for every publish. What makes it real: a team that relies on Galaxy's import log to catch a misspelt licence.

### H-2157 · A word that nearly every row holds costs the search in proportion to its matches

The find of collections ranks every collection that matches, and the documentation search reads the newest version of every collection
whose documentation matches and all their matching entries before it sorts them (R-ANS-057, R-ANS-058). With 50,000 collections a word that
every one holds costs the find 391 ms and the list 717 ms; with 200,000 entries of 2,000 collections a word of every entry costs the
documentation's suggestions 350 to 370 ms, where a word of 1 % of them costs 8 ms and 31 to 44 ms (measured on 2026-11-26). Live for a short or
common word on a large mirror; the top bar's suggestions of collections do not run the find, its documentation group does.

### H-5114 · The documentation search across collections does not find the entry points of a role read through a remote

Stage: the documentation search of the top bar and its page (R-ANS-058), at the main installation and on a Bastion. It reads the entries of
collection versions; the entry points of a role read through a remote are kept with the role's archive
([Q-ANS-19880](#q-ans-19880--what-a-roles-archive-says-of-it-is-kept-in-a-row-of-the-archive)) and are not among them. The role itself is found by
its owner and name, its tags and its description (R-ANS-057). Live for every such role with argument specs. What makes it real: a person who
looks for a role by the name of one of its options.

### H-839 · A remote's signatures are verified and shown, and refuse nothing

A remote version document's `signatures[]` reach the client unchanged (R-ANS-013). Quader verifies and shows them
([signatures.md](../signatures.md) R-SIG-031), and a bad or missing signature at the upstream is still served unless the repository's
signature gate of stage 3 is on ([signatures.md](../signatures.md) R-SIG-061 to R-SIG-078; a detail setting, off by default), which
refuses such an archive and its version document with `403 signature_not_verified`; otherwise only a client with `--keyring` refuses it.
Live today for every remote that serves signed versions and has the gate off; real for a fleet whose clients do not set a keyring (the
default of `ansible-galaxy`).

### H-840 · A role archive has no announced digest and the source is not byte-stable

A role archive is a GitHub archive of a tag (R-ANS-020); the upstream announces no digest, and a tag can move or GitHub's archive bytes can
change. Quader stores the first fetch and serves it ever after, so a cached copy can differ from what GitHub serves later, and a never
cached role is fetched without verification beyond its form. Live whenever a remote serves roles; two fetches seconds apart were equal
(2026-11-10), longer spans were not observed. Under `integrity.checksumPolicy: require` roles are refused.

### H-841 · Collections are not evaluated for vulnerabilities

The format has no vulnerability adapter (R-ANS-013, Q-ANS-15): OSV has no Ansible ecosystem. Every repository of the format is
`not_covered`, and nothing about a collection's plugin code or the packages its roles install is checked. Live today; real for any
installation that relies on the dashboard for Ansible content.

### H-842 · The hub token exchange is specified from documentation and never run against the service

The Automation Hub's API root, its realm and client identifier, and the response shape are taken from the catalog page and the usual OAuth
refresh-token grant (R-ANS-019); no Red Hat account was available to the development agent. The mechanism is proven against a stub
realm only. Dormant until a remote is pointed at the hub; real the first time it is, when the URL or the shape may differ.

**Read from the service without an account on 2026-11-24** (02:29 UTC, curl, a dummy token): the realm's token endpoint of R-ANS-019
answers the refresh-token grant with `client_id=cloud-services` `400` `{"error":"invalid_grant","error_description":"Invalid refresh
token"}`, and with a client it does not know `401` `invalid_client`, so the address and the default client id are the service's. The stub's realm answers both as the service does, and `TestR_ANS_019_TheRealmsRecordedRefusalsAreUpstreamAuthFailedAndNameTheRealm`
(unit, `internal/proxy`, milliseconds) holds the recorded answers: the `401` is the realm's refusal, and its detail names the realm. The hub's API root and the root `content/published/` that Ansible's documentation names answer
`401` "Missing Authentication" without a token and "JWT token header is malformed." with a token that is no JWT, as JSON of the hub's
gateway: the discovery of R-ANS-016 is behind the token there.

**What only a run with an account shows:** the realm's answer to a valid offline token (the members `access_token`, `expires_in` and
`token_type` that `ReadExchange` reads, the lifetime, whether it rotates the refresh token); whether the hub takes that access token as a
`Bearer`; which of the two roots answers `available_versions` and serves collections; whether the realm limits the sessions of one offline
token across replicas (H-850); and whether it limits the rate of exchanges.

### H-843 · A publish inspects the archive inside the request

The inspection of a collection archive (a streaming pass over up to 1 GiB, R-ANS-010) runs in the publish request (Q-ANS-8). A slow
storage or a large archive can run into the request or ingress timeout, and the client sees a failed request, not a failed task; the
idempotent retry makes the retry safe but pays the upload again. Live for archives that take longer than the timeout to upload and
inspect; none is expected for the sizes collections have (the public Galaxy's largest version document describes 2.6 MB of archive).

### H-844 · Git and URL roles bypass Quader

A `requirements.yml` entry with `scm: git`, a `git+https` source or a tarball URL is fetched by the client from where it names, never
through Quader (R-ANS-014). Egress control, the cache and the dependency-confusion rules do not see it. Live for every project whose
requirements file has such entries; Quader can only document it. The address is the author's content (the owner, 2026-12-15: "(a) Inhalt
gehört dem Autor").

### H-846 · The size of a full mirror of the public Galaxy is not measured

The public Galaxy listed 4,685 collections (2026-11-10); the number of versions and the bytes were not counted, and the hosting
requirements of a full mirror (storage, the time of a pass, the Galaxy's rate limits) are unknown (R-ANS-021). Dormant until an operator
configures an unbounded mirror; real when they do.

### H-850 · Each replica exchanges the refresh token for itself

The access token is kept in the replica's own cache (R-REPO-033), so every replica of an installation asks the realm once per token lifetime
and the realm sees one session per replica for one offline token. A realm that limits the sessions of an offline token, or rotates it on
use, would refuse the second replica; neither was observed, because the service was never reached ([H-842](#h-842--the-hub-token-exchange-is-specified-from-documentation-and-never-run-against-the-service)). Live for a hub on several replicas.

### H-851 · A collection archive beyond the core's reader bounds is refused

The archive reader runs under the core's bounds, 10,000 entries, 2 GiB inflated and 100:1 over the whole archive beyond the first 64 MiB
(R-ANS-031, Q-ANS-30, Q-ANS-176), and a format cannot raise them. A collection past one of them is refused at publish, in a fill and by the
reindex, and the refusal names the bound. Dormant: the 200 most used collections of the public Galaxy need at most 21:1; real for an internal
collection that vendors a large tree, or one that ships far more than 64 MiB of zeros. The bounds
are kept by design and are no defect of the format: they are the core's for every format that reads an archive (R-ARCH-028), and
`untrusted.Limits.Tighten` lowers a bound and never raises one (`TestR_ARCH_028_DefaultLimitsAndTighten`), so an operator who meets
it learns it from the task and has no setting to change; raising them for one format would be a decision of R-ARCH-028, not of this
page (checked on 2026-11-23).

### H-853 · A version without a stored README row is read by streaming the archive

A screen reads the README from the generated row `README.md`. A version without one (documentation not generated, a README that is
reStructuredText, larger than 512 KiB or not UTF-8, an upstream's documentation of a remote) streams its gzip archive, which has no
offsets, up to the member, within R-ANS-031's bounds and 20 seconds, per request. Live for those versions; the cost is the size of what
precedes the README. Where the manifest names a README the archive lacks, a root `README.md` the generator took is shown.

### H-858 · The role archive limit is one value per process

`ansible.role_archive_max_bytes` reaches the response check of a fetch through the configuration of the replica that was bound last in the
process (`internal/formats/ansible/remote_bind.go`): the check has no Host to ask. Dormant: the replicas of one process share one configuration
in production. Real only for a test that starts replicas of different limits in one process.

### H-864 · Only two ansible-core releases are tested

The e2e set runs ansible-core 2.17.14 and 2.21.6 (R-ANS-032, Q-ANS-49). The releases between them, and 2.22, which PyPI offers and which needs
Python 3.13, are not run. Live: a change of the client between 2.17 and 2.21, in how it reads a document or retries, would meet Quader for the
first time in a user's pipeline. The differences in the source (`api.py`, `token.py`, the role code) were compared for 2.17.14 and 2.21.6 only.

### H-866 · The guide's statements about roles are not run

The guide's cache statements (`~/.ansible/galaxy_cache`, `--clear-response-cache`) are checked at every build of the two client images
([Dockerfile](../../../test/e2e/ansibleclients/Dockerfile)): a release that changes either fails the build. Which server a role install
takes and that a role with a Git source bypasses Quader are read from the documentation and the source, not run. Live while a client
release can change them unnoticed.

### H-868 · The versions of one name in two members are not run with the real clients

`TestAnsibleVirtual` and `TestAnsibleMirror` run (R-ANS-032), but a name that a local member published first is claimed by it (R-REPO-023,
the default `local.autoClaim`), so the end-to-end set never has one name with versions in a local and in a remote member at once, and nothing
runs with the real clients that the merged list of such a name is the union, first tier winning per version (R-ANS-022, Q-ANS-18). The kit
(check 5) and the unit tests prove the merge; the clients' view of it, and of a conflict of digests, is not run. Live for a virtual
repository whose local member has the claim switched off. No case with the clients is added for it (checked on 2026-11-23): the union and the
first tier per version are properties of the documents the virtual repository answers, held where they are cheapest
(`TestR_ANS_022_TheVersionListIsTheUnionNewestFirstCutAfterTheMergeAndTheDigestConflictIsCounted`,
`TestR_ANS_022_ALocalVersionNeverLosesToARemoteOneAndTheSameDigestIsNoConflict`, unit, with the requests `ansible-galaxy` sends), and
the client reads a virtual repository's version list and version document as it reads any other (`TestAnsibleVirtual` installs through
one with `ansible-galaxy`). A case with the clients follows only if a client is found to treat such a list differently.

### H-890 · The size of the documentation of a full mirror and of many local versions is not measured

The rows of R-ANS-033 cost, for the largest collections of the public Galaxy, 1 to 7 MB per version (community.general 14.0.1 3.3 MB, fortinet.fortios
2.6.0 6.5 MB of JSON; the stored `jsonb` is compressed, by how much was not measured), and a remote keeps the document as well. A mirror (R-ANS-021) with
`fetchDocumentation` on keeps both for every version it keeps, and each version is one upstream request. Nothing bounds the total per repository, only
the bounds per version (R-ANS-031). Live for a mirror whose patterns select large collections with many versions, and for a local repository that
publishes a documented version often; dormant for a pull-through remote that only fills what clients ask for. The setting switches the fetch off per remote.

### H-894 · The wiki gate registry proves the surfaces it lists, not that it lists every surface

Stage: R-ANS-037. Every surface of the format that serves documentation calls `wikiReadable`, and `TestR_ANS_037_EverySurfaceAsksTheWikiGate` walks a registry of the
surfaces that the handlers register themselves into. A handler added later that serves documentation text (a new route, a new field of the version document, a
search that returns a description from the documentation) and is not registered is not gated, and nothing fails. Live today for none of the routes and operations of
the format (the list is complete as of this specification); what makes it real is a later change to the format or to the generic package operations. Check 15 of the format kit (R-ARCH-010) narrows it for the routes: it serves every content case again for a caller who reads the artifacts and not the wiki and fails when a README text of the fixture is in an answer, so a new route that leaks the README text is found; it proves nothing for documentation text that is no sample of the fixture, and not for a management operation. The gate itself,
its levels and their enforcement are R-AUTHZ-034's and appear on [permissions.md](../../security/permissions.md).

### H-4183 · A caller with `read` of some names and `deploy` of others fills a frozen Ansible or Helm remote's repository-wide documents

Component: the populate check of an Ansible remote's API root, role lookup and role search (R-ANS-003, R-ANS-056,
[Q-ANS-168](#q-ans-168--a-caller-whose-grants-name-roles-or-collections-reads-a-remotes-api-root-role-lookup-and-role-search)),
directly and as a member of a virtual. Subject: a caller who may read some roles or collections of a remote whose `cacheFillAction` is
`deploy`, and deploy only others. Live. `namesRead` asks these three fetches with `formats.Request.WithRepositoryFill`
for such a caller, and the engine's populate check of a path in no package is then decided anywhere in the repository
(`populate.on` of [remote.go](../../../internal/formathost/remote.go)), for `Metadata` (the root and the lookup, kept for their period)
and `Query` (the search, kept per replica for its TTL) alike: the remote asks the upstream though no one role has both. What it is served
stays the roles it reads, and a role's archive is decided on its role. What makes it real: a frozen mirror with `deploy` granted by name
to other roles than `read`.

A Helm remote's index (R-HELM-013, [Q-HELM-43](helm.md#q-helm-43--a-caller-whose-grants-name-charts-reads-the-index-of-those-charts)) is the
same case, directly and as a member of a virtual (R-HELM-017): a path in no chart, so a caller with `read` of some charts and `deploy` of
others makes the remote fetch the upstream's index; what it is served stays the charts it reads, and an archive is decided on its chart. A Conda
remote's indexes and shards (R-CONDA-015,
[Q-CONDA-68](conda.md#q-conda-68--a-caller-whose-read-depends-on-the-name-fills-a-remotes-indexes-and-shards-when-it-may-fill-the-remote-anywhere))
are the same case too, directly and as a member of a virtual (R-CONDA-017, Q-CONDA-74): what the caller is served stays the names it reads, and
a file is decided on its name.

### H-5060 · An import task read through a virtual repository asks no `read` on the deployment target

Stage: `GET v3/imports/collections/<task id>/` and the management API's read of one task through a virtual repository (R-ANS-009, R-ANS-024,
R-ANS-061; `virtualImport` of [virtual_gate.go](../../../internal/formats/ansible/virtual_gate.go), `GetAnsibleImportTask` of
[ansible_upload.go](../../../internal/api/v1/ansible_upload.go)). Subject: a caller with `read` on the virtual repository and not on its
deployment target, who knows the id of a task of the target. They read the collection, the version, the state and the messages of that
import, and through the management API the publisher's principal ID. The id has 122 random bits, only the publish answers it, the list of
the tasks asks for `read` on the target, and the audit event of a failed task does not name it. Live for every virtual repository with a
deployment target. What makes it real: a publisher's output or a link that shows the id to someone who may not read the target. A `read`
asked here would answer 404 to a publisher who may deploy and not read, whose client polls until its timeout.
