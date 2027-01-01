# Ansible Galaxy remote repositories

Status: built: the remote class of the Ansible Galaxy format, the proxy and cache of a Galaxy API v3 and of its v1 role API
([R-ANS-016 to R-ANS-018 and R-ANS-020](../spec/formats/ansible.md)), the mirror (R-ANS-021) and the token exchange of a hub behind single
sign-on (R-ANS-019), the last proven against the stub's realm, and its refusals against the service realm's recorded answers ([H-842](../spec/formats/ansible.md#h-842--the-hub-token-exchange-is-specified-from-documentation-and-never-run-against-the-service)).

This page describes what an upstream Galaxy can make Quader do and show, and what limits that. The upstream is a party Quader does not trust:
its documents decide which addresses Quader contacts, which bytes it stores and what its clients are told. The outbound rules it relies on
(addresses, TLS, credentials, redirects) are on [egress.md](egress.md), [transport-encryption.md](transport-encryption.md) and
[data-and-secret-flow.md](data-and-secret-flow.md); the patterns, claims and the shadowing check on [repository-model.md](repository-model.md); the read
permission on [permissions.md](permissions.md). The code is [internal/formats/ansible](../../internal/formats/ansible) (`remote*.go`,
`handlers_remote.go`) and the data port [internal/formatdata/ansible](../../internal/formatdata/ansible/remote_store.go).

## Where an address comes from

A Galaxy names its API in its root document, `GET <remote.url>`: `{"available_versions": {"v3": "v3/", "v1": "v1/"}}`. Quader reads it first
and builds every later upstream address from `remote.url`, a prefix that document announced and the canonical path of the request, never from a
host or a URL a client sent.

| Step | What is decided | Where | Answer |
|---|---|---|---|
| 1 | The API root is a metadata document of the repository: stored, revalidated, collapsed and counted like every other | the engine's discovery step (`Discoverer`), [remote_discovery.go](../../internal/formats/ansible/remote_discovery.go) | 502 `upstream_unavailable` when the document is no API root, with the hint that a Galaxy's API root usually ends in `/api/`; nothing is stored |
| 2 | A prefix is a relative path of at most 128 characters: no scheme, no leading slash, no `.` or `..` segment, no query | `parseDiscovery` | 502 `upstream_unavailable` |
| 3 | A collection name, a version and a role id that reach the wire are the ones the grammar of the path accepts; every segment, those of the API prefixes the root announced included, is one escaped segment | `parseTarget`, `galaxyURL` (through `upstreamurl`) | the path is no resource of the remote: 404 |
| 4 | The host of an address is the upstream's origin or matches `remote.extraHosts`; a redirect leaves `https` for `http` never | the upstream client of the engine (`Allowed`) | 502 `foreign_host_denied`, 502 `insecure_redirect`; no request is sent |
| 5 | The credential of the remote goes to the origin and to the `extraHosts` entries with `sendCredentials`, and nowhere else | the client's hop policy | the request carries no `Authorization` to a host the remote does not send it to |

The address of an archive is the `download_url` of its version document, kept as a URL-map row (R-REPO-043) only for the archive of the
document's own collection and version, and only on an address step 4 would let the fetch reach: the upstream's host at its effective port, or
an `extraHosts` host at any port, and never `http` under an `https` upstream. A version document that names any other address is refused
whole (502), and a documentation `href` outside the rule is not used
([Q-ANS-164](../spec/formats/ansible.md#q-ans-164--an-archive-address-is-checked-by-the-rule-the-fetch-applies)). A role's archive follows
the same rule over `https` alone ([below](#roles-from-github)).

## What is read of an upstream document

| Document | Bound | What is checked | Where |
|---|---|---|---|
| API root | 16 MiB (`MaxDocumentBytes`) | the shape above | `parseDiscovery` |
| Collection | 16 MiB | the namespace and the name are the path's | `checkCollection` |
| Version list (a page) | 16 MiB; at most 51,200 versions per collection | `meta.count` and the entries parse; a longer list is 502 | `parsePage` |
| Version | 16 MiB | the namespace, name and version are the path's; `artifact.sha256` is 64 lower-case hexadecimal digits; `download_url` is `http` or `https` on an allowed host without user information | `checkVersion` |
| Role lookup, a role's version page | 16 MiB | a JSON object with a list of results; a role without an id of the grammar (Q-ANS-41580) is left out | `renderRoleLookup`, `parseRoleVersions` |
| A role by its id | 1 MiB | the id is the one asked for; an owner or a name that no lookup can carry is left out | `checkRoleDocument` |

A document that fails is 502 and the previous stored entry stays; nothing of it is stored. The stored bytes are the upstream's, as received; a
client sees a rendering of them with Quader's addresses and without the plugin listing (`metadata.contents`, `docs_blob`, `manifest`, `files`), so
the 0.85 MB version documents of the public Galaxy cost the client nothing and no upstream address reaches it.

## The digest rule

The announced SHA-256 decides the archive ([Q-ANS-13](../spec/formats/ansible.md#q-ans-13--the-announced-sha-256-is-always-verified-the-first-recorded-digest-stays)):

- the gate (`BeforeArtifact`, [remote_gate.go](../../internal/formats/ansible/remote_gate.go)) returns the recorded SHA-256 of the version, and the engine
  verifies the bytes against it whatever `integrity.checksumPolicy` says; `ignore` and `pass-through` are refused when the repository is saved
  (`ChecksumAlwaysVerified`). A mismatch is 502, nothing is stored, the integrity event is written;
- the fill hook reads the archive before any byte reaches a client and holds its `MANIFEST.json` to the namespace, name and version of the path
  (`identity_mismatch`), so an upstream that serves another collection under a valid digest is refused too ([Q-ANS-37](../spec/formats/ansible.md#q-ans-37--a-fetched-archive-is-held-to-the-identity-of-its-path-requires_ansible-is-not-compared));
- the digest recorded first for a version stays while its archive is cached; the served version document keeps the recorded digest and size and
  the event `proxy.upstream_digest_changed` is written when the upstream announces another ([Q-ANS-38](../spec/formats/ansible.md#q-ans-38--the-first-digest-of-a-version-stays-only-while-its-archive-is-cached), the SQL rule is
  [ansible_remote.sql](../../internal/meta/postgres/queries/ansible_remote.sql) `AnsibleUpstreamRecord`).

Signatures pass through unchanged and are verified and shown; they refuse nothing unless the repository's signature gate is on ([H-839](../spec/formats/ansible.md#h-839--a-remotes-signatures-are-verified-and-shown-and-refuse-nothing)).

## Roles from GitHub

A role is not an archive the Galaxy stores: each version names a `download_url`, usually a GitHub archive. Quader serves roles by translation
(R-ANS-020, [Q-ANS-6](../spec/formats/ansible.md#q-ans-6--roles-are-served-by-translation-from-a-remote-only-collections-are-the-stored-artifact), [Q-ANS-7](../spec/formats/ansible.md#q-ans-7--role-archives-are-pulled-from-the-hosts-of-the-roles-versions-and-cached-without-a-digest)):

- **The host rule.** A version is offered only when its `download_url` is an `https` URL without user information on the
  upstream's origin (its host at its effective port, [Q-ANS-56140](../spec/formats/ansible.md#q-ans-56140--a-roles-archive-may-lie-on-the-upstreams-own-origin)) or on a host of
  `remote.extraHosts` at any port (the defaults are `github.com` and `codeload.github.com`). Any other version is left out of the list the client sees,
  counted in `quader_ansible_role_versions_dropped_total{repo}`, and no URL-map row is recorded for it, so neither the list nor a direct request
  can make Quader fetch from another host ([Q-ANS-40](../spec/formats/ansible.md#q-ans-40--the-role-host-rule-is-applied-twice-when-a-version-list-is-stored-and-when-it-is-served)). The engine's host check applies at the fetch as well.
- **Another Quader as the upstream.** It serves a role's archive itself, on the origin the remote names. The remote's credential goes
  there by row 5 of the table above, where scheme, host and port are the upstream's, as for a collection's archive. A role's id is then that repository's text
  ([Q-ANS-41580](../spec/formats/ansible.md#q-ans-41580--a-roles-id-is-the-upstreams-number-or-the-text-of-another-quaders-virtual-repository)),
  and a pattern, a rule or a grant names the role by the whole of it.
- **No address to fall back to.** For a version without a `download_url` in its list, `ansible-galaxy` downloads the entry's `source`, else
  `https://github.com/<github_user>/<github_repo>/archive/<version>.tar.gz` (`GalaxyRole.fetch`). A served version entry carries no `source`
  and a served role (lookup and search) no `github_user` or `github_repo`, so a version the list lacks, or `role install <o>.<n>,master`,
  fails at the client instead of reaching GitHub past the host rule ([Q-ANS-165](../spec/formats/ansible.md#q-ans-165--a-role-answer-names-no-github-repository)).
- **The path is built from the document's own id.** The archive path `roles/<id>/<ref>.tar.gz` is mapped only by the version page of the same
  `<id>`, so a document of one role cannot map another role's archive.
- **No digest.** The upstream announces none, so nothing is verified except that the archive is a gzip-compressed tar archive within the bounds of
  R-ANS-031 (no link that leaves the role, no duplicate name, no PAX global header but the one `git archive` writes, no bomb, no data after its end) and within `ansible.role_archive_max_bytes` (the declared length and the
  bytes read). Under `integrity.checksumPolicy: require` the archive is refused with 502 `upstream_digest_missing` ([H-840](../spec/formats/ansible.md#h-840--a-role-archive-has-no-announced-digest-and-the-source-is-not-byte-stable)).
  An archive past a bound is refused in Quader's name, `upstream_item_too_large`, as a collection's is ([Q-ANS-178](../spec/formats/ansible.md#q-ans-178--a-bound-an-upstreams-archive-crosses-is-named-as-quaders)).
- **The credentials.** The client downloads a role archive without the token header and sends `~/.netrc` instead; the role archive route accepts Basic
  with a Quader token as the password and answers 401 with `WWW-Authenticate: Basic realm="quader"` without one (R-ANS-015). Git and URL roles bypass Quader
  ([H-844](../spec/formats/ansible.md#h-844--git-and-url-roles-bypass-quader)).

## What a remote shows of a role, and the role search

A remote keeps what the upstream says of a role to show it ([R-ANS-056](../spec/formats/ansible.md#r-ans-056--a-role-read-through-a-remote-reads-like-a-role-and-role-search-passes-through)):
the facts of a lookup ([roles.go](../../internal/formats/ansible/roles.go), the table `ansible_roles` of [roles_store.go](../../internal/formatdata/ansible/roles_store.go))
and the README of the role's content document. Every part of it is untrusted, and one part decides a request: in mode `onlyAllowed` the owner and name the upstream gives for an allowed
id are the ones a lookup is sent for ([Q-ANS-30180](../spec/formats/ansible.md#q-ans-30180--a-remote-that-allows-roles-by-number-looks-up-those-roles-alone)).
What is served stays decided by the id.

| What the upstream sends | What Quader does with it | Where |
|---|---|---|
| Owner, name, description, tags, dependencies, branch, commit | Text within the bounds of the table (an owner and a name of the lookup's grammar, a description of at most 4,096 characters, at most 64 tags and dependencies, no control character but in the description, where U+0000 becomes U+FFFD); a role without a usable id, owner or name is left out. The screens bind it as text | `roleFacts` |
| `github_user`, `github_repo` | Kept as facts and never served to a client; a link only as `https://github.com/<user>/<repo>`, built from two names of GitHub's grammar; no address the upstream sent becomes a link | `roleRepositoryURL`, `withoutGitHubRepository` |
| `readme_html` of `v1/roles/<id>/content/` | Stored as received but for U+0000, which becomes U+FFFD (at most 512 KiB as stored), sanitized by the README renderer's policy on every serving ([R-ANS-039](../spec/formats/ansible.md#r-ans-039--rendering-and-sanitizing-markdown-html-and-the-ansible-markup)), wiki content of the repository | `parseRoleContent`, the README operation (`Renderer.RenderHTML`) |
| The role's archive: `galaxy_info` of `meta/main.yml` and the argument specs | Read as text in the pass that checks the archive: at most six files of 512 KiB, YAML under the refusals of a collection's argument specs ([ansible-documentation.md](ansible-documentation.md#what-reads-the-publishers-text-and-what-it-cannot-do)), every fact within a bound of its own and on one line; one past it is left out and the archive is delivered as it came. A licence is text, never an address. The entry points are wiki content, rendered as a collection's | `RoleArchiveReader` ([rolearchive.go](../../internal/formats/ansible/docgen/rolearchive.go)), the table `ansible_role_archives` |
| A role search's answer | The hits the repository's patterns admit, its delivery rules deliver and the caller may read; their `url` and `related` on the repository; no `download_url`, `github_user` or `github_repo`; the page links on the repository | `renderRoleSearch`, `roleSearchKeep` |

The search passes the client's words through ([role_search.go](../../internal/formats/ansible/role_search.go)): only `autocomplete`, `tags_autocomplete`,
`platforms_autocomplete`, `username_autocomplete` (each at most 128 characters of text, no control character), `page` and `page_size` (1 to 1,000)
pass; any other parameter is dropped and a value outside its bound is 400 before the upstream is asked. The request is built from `remote.url`
and the `v1` prefix of the API root, never from the client's host or path, and goes through the engine's pass-through of a Volatile request, so
the egress rules, the hop policy of the remote's credential and the circuit apply as to every fetch; the caller's own credential is never part of
it. A caller who may not fill the repository is served from the replica's cache only (R-ARCH-013).

## The hub's credential

A hub repository stores an offline token (a refresh token) as its credential and `ansible.authUrl`, the token endpoint of the realm
([Q-ANS-51](../spec/formats/ansible.md#q-ans-51--the-hub-exchange-is-the-optional-interface-credentialexchanger-and-the-engine-sends-the-exchanged-token-and-never-the-credential)). The token is in the body of the request to the realm, where the hop policy that strips an `Authorization` header cannot withhold it,
so the rule is stricter than for a header:

| Step | What is decided | Where | Answer |
|---|---|---|---|
| 1 | `authUrl` is an `https` URL (`http` only for a loopback address) without user information, query or fragment; the repository's `authMode` is `bearer`; the host is the upstream's or an `extraHosts` entry with `sendCredentials` | [validate_ansible.go](../../internal/repository/validate_ansible.go) when the document is saved | 422 `invalid_value` at `/ansible/authUrl` |
| 2 | The same host rule, again, at every exchange: the realm must be a host the credential may go to, and an https upstream is never left for cleartext | [credential_exchange.go](../../internal/proxy/credential_exchange.go) `sendExchanged` | 502, nothing is sent |
| 3 | The offline token goes to the realm and to nothing else; the upstream is called with the access token, never with the offline token, and a request is not sent at all when the exchange failed | `sendExchanged`, the hop policy (`outbound.WithAuthorization`) | 502 `upstream_auth_failed` |
| 4 | The access token is kept in the replica's memory only, under a key that holds the digest of the credential, so a rotated offline token needs a new exchange; neither token is logged, audited or returned by an API | `proxy_upstream_tokens` cache | |

The request to the realm carries no `Authorization` header: the engine marks it as one without the repository's credential
(`outbound.WithoutCredentials`), so the realm receives the refresh token once, in the body. It follows no redirect
(`outbound.WithCredentialInBody`): a `307` or `308` would send the body again to any host, so a redirect fails the exchange with
`502 upstream_auth_failed` and the host it names is never asked ([egress.md](egress.md#which-hosts-receive-credentials)). A mirror's request for the collection index takes
the same exchange as a fetch (`Engine.Get`), so a mirror of a hub lists with the access token.

## What this does not cover

### H-856 · The patterns of a remote see a role by its id and not by owner and name

Stage: the include and exclude patterns of a remote repository (R-REPO-005), its delivery rules and the caller's grants, which decide a role
by the package name `role/<id>`: its versions and archive, and each role of a lookup and a search (`roleSearchKeep` in
[role_search.go](../../internal/formats/ansible/role_search.go);
[Q-ANS-36](../spec/formats/ansible.md#q-ans-36--a-role-is-a-package-of-the-cores-name-machinery-named-role-and-its-id)).

Live today for every remote of the format, and for the patterns of a virtual repository above one. An operator who limits a remote to `acme.*` hides every role, because no role is named `acme.…`; an
operator who wants to hide one role writes `role/16`, the upstream's id. What makes it real: a repository that must serve roles of some owners
only. A role that is excluded answers 404 like any package that is not admitted.

Revised on 2026-11-25 ([R-ANS-056](../spec/formats/ansible.md#r-ans-056--a-role-read-through-a-remote-reads-like-a-role-and-role-search-passes-through)):
the id is no longer hidden. The page of a role says that the rules, the patterns and the grants see it as `role/<id>`, the refusal of a rule
names it, and the tab Upstream looks the role up by it and offers its switch ([Q-ANS-115](../spec/formats/ansible.md#q-ans-115--a-role-is-looked-up-in-the-tab-upstream-by-the-name-the-rules-see)),
titled by its owner and name with a line that names `role/<id>` ([Q-ANS-169](../spec/formats/ansible.md#q-ans-169--the-tab-upstream-names-a-role-by-its-owner-and-name-and-the-rules-keep-its-id)).
What stays: a pattern or a rule by owner (`geerlingguy.*`) cannot be written, and a role search or a lookup of a virtual repository is the
answer of its first member with a role left, whose own rules and the caller's read of it decide each role; the virtual repository's own
patterns do not see a role.

### H-5070 · A remote that allows roles by a pattern looks every role up by its name

Stage: a role lookup on a remote in mode `onlyAllowed` (`roleLookupKept` in
[role_search.go](../../internal/formats/ansible/role_search.go);
[Q-ANS-30180](../spec/formats/ansible.md#q-ans-30180--a-remote-that-allows-roles-by-number-looks-up-those-roles-alone)).

- **A pattern.** Live once a rule allows roles by a pattern (`role/*`, `**`): any role may be meant, so the owner and name of each lookup are
  sent, except a name that a rule blocks or a claim protects. Rules on numbers (`role/16`) end it.
- **A renamed or removed role.** A role renamed at the upstream is looked up by its former name until its number is read again, at most the
  metadata period later, and longer while the upstream does not answer. A role the upstream removed keeps its last name while its stored
  document stays. The upstream gave that name.

On a remote with such a pattern, and in the mode that delivers everything not blocked, a role blocked by its number alone (`role/16`) is looked
up by its name too; that number came from the upstream, which knows the role.

### H-857 · A republished version whose archive was evicted is trusted at its new digest

Stage: `RecordAnnounced` ([remote_store.go](../../internal/formatdata/ansible/remote_store.go)); the recorded digest of a version stays only while its
archive is cached ([Q-ANS-38](../spec/formats/ansible.md#q-ans-38--the-first-digest-of-a-version-stays-only-while-its-archive-is-cached)).

Live today. After the cached archive of a version is evicted or deleted, the next fill of its version document records the digest the upstream
announces then, and the archive fetched next is verified against that one. An upstream that republished the version with other bytes in between is
believed, and no event says it, because there is no cached copy the new digest contradicts. What makes it real: an upstream that republishes
versions and an installation whose cache evicts them (`unusedRetentionHours`). The first fetch of any version is trusted the same way, as for every
format: the digest protects bytes Quader holds, not the upstream's history.

### H-859 · The event of a digest that stayed is queued before the fill commits

Stage: the data port queues `proxy.upstream_digest_changed` (an asynchronous event) from `RecordAnnounced`, inside the fill's transaction
([remote_store.go](../../internal/formatdata/ansible/remote_store.go) `digestChanged`).

Live today, with a narrow effect. A fill whose transaction fails afterwards has queued the event already, and the fill is repeated by the next
request, which queues it again; the audit trail may name a changed digest twice. It never hides one. Closing it moves the event to a hook that runs
after the commit, which the contract's `OnFill` does not offer.
