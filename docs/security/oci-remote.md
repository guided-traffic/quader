# OCI remote repositories

Status: built (T-16, WP8): the remote class of the OCI format, a cache in front of another registry (R-OCI-021 to R-OCI-025). The handshake's I/O, the
credential hosts and the token cache are the engine's and are on [remote-repositories.md](remote-repositories.md#the-token-handshake-and-the-credential-hosts);
this page is what the format adds: what a registry can make Quader store and show, in pull-through and in mirror mode ([the mirror](#the-mirror)). The virtual class is another page.

The upstream is a party Quader does not trust. A registry names the realm Quader asks for a token, the host a blob is redirected to, the bytes of a manifest
and the tags it lists; Quader stores some of it and serves it to clients that trust Quader. The outbound rules it relies on are on [egress.md](egress.md) and
[transport-encryption.md](transport-encryption.md), the read permission on [permissions.md](permissions.md). The requirements are R-OCI-020 to R-OCI-025 in
[spec/formats/oci.md](../spec/formats/oci.md); the code is [internal/formats/oci](../../internal/formats/oci) (`remote.go`, `remote_auth.go`,
`remote_revalidate.go`, `remote_handlers.go`).

## Where an address comes from

| Address | Built from | Checked by |
|---|---|---|
| A manifest, blob or tags list | `remote.url` (origin and namespace prefix), the image name and the tag or digest of the canonical path; the path passed the grammars of R-OCI-002 | `registryURL`; a path outside the layout is 404 and sends nothing |
| The token realm | The `realm` of the upstream's challenge | The engine: the origin or an `extraHosts` entry, else 502 `foreign_host_denied` and nothing is sent; the credential goes to a `sendCredentials` host only |
| A blob's redirect target | The upstream's `Location` | The engine's redirect rules (R-REPO-039): up to `proxy.max_redirects` hops, `https` to `http` refused, every hop through the egress rules and TLS verification. `extraHosts` does **not** gate a redirect (Q-OCI-125), so the upstream chooses the host a blob comes from; the repository's credential and the token go to no redirect target (the stub's CDN answers 400 to an `Authorization`) |
| A pass-through query | The image name and a digest or the `n` and `last` of the client, as the grammars admit them | `UpstreamQuery`; a path that is none of the two shapes is 404 |

The scope of a token is taken from the request and never from the challenge (Q-OCI-82): a hostile or stale challenge cannot make Quader ask the realm for
a repository the request does not address. The scope is read from the right of the path, so an image name that holds a protocol word (`a/manifests/b`) is
scoped as itself. The token goes to the upstream origin only.

The upstream test asks `/v2/` at the root of the host, never below the namespace prefix of the URL (Q-REPO-281).

## What is read of an upstream document

| Document | Bound | What is checked | Where |
|---|---|---|---|
| A manifest by tag or by digest | 4 MiB, 32 levels, 100,000 values, 10,000 descriptors (R-OCI-020); a longer answer is refused by its announced length or while it is read, before it is spooled | The strict parser of the format; every digest in a descriptor passes the grammar; `schemaVersion` 1 and the schema 1 types are refused; the `Content-Type` is a manifest type and the type the document reads as, so the type served is the type the rows read; a manifest by digest is verified against the digest of the path by the engine, a tag against the `Docker-Content-Digest` it announces | `PrepareFill`, `InspectFill`, `AcceptResponse` |
| A tags list | 4 MiB and 100,000 entries | JSON of `name` and `tags`; a tag outside the grammar is dropped; the page a client gets is rendered by Quader, with Quader's name | `PrepareFill`, `parseTaglist` |
| A referrers answer | 4 MiB; at most 1,000 descriptors are decided and listed | An image index of descriptors; a descriptor with a digest outside the grammar, one the caller may not read, or (with a filter) of another `artifactType` is dropped | `readableReferrers` |
| A token document | 64 KiB; the token 16 KiB | `token` or `access_token`; a token with a space, a control character or a non-ASCII byte is refused | `ReadToken` |
| A blob | `limits.maxArtifactBytes` | The SHA-256 of the bytes against the digest of the path | the engine; blobs are not parsed or unpacked |

A document that fails is a 502 and nothing is stored: no entry, no item, no row, no negative entry. A manifest carries rows into the format's tables only
after it passed the parser, in the transaction that stores it; the rows go with the alias item (Q-OCI-34).

## Names

On a repository whose upstream is Docker Hub itself (no namespace prefix) a one-component name is below `library/` (Q-OCI-14, R-OCI-025):
`nginx` and `library/nginx` are one image, `library/nginx`, and every read is decided once on it (Q-OCI-279). A rule written for either spelling applies:

| Rule | Of `nginx` or `library/nginx` |
|---|---|
| An include of a grant, a token scope, a CI grant or an exposure rule | admits the image |
| An exclude of any of them | refuses the image, whichever spelling the client types, cached or not |
| A global claim | refuses the image at the remote |
| A delivery rule (package, version or section) or the mirror's scope | decides the image |

A registry token's grant names `library/nginx`; the enforcement point compares a request for `nginx` on it, and its challenge names the spelling the
client typed, so it tells a caller without a grant nothing about the repository's upstream. A cross-repository mount whose source is a Docker Hub remote's cache is decided the same way for the source
(`SourceSpeller`). Below a namespace prefix nothing is mapped. The catalog of the registry root decides each name with the decision point only, not with the patterns
and the claims of a remote (R3-2): a name of a remote whose row predates a pattern or a claim is listed and unreadable.

## When Quader cannot ask the upstream

A repository that is offline, the installation in offline mode, an open circuit and a caller who may not fill the repository (`cacheFillAction`) are answered
from the cache: a tags list ends at the stored window, without a `Link`, and referrers answer 404 so that a client falls back to the tag schema through the same
remote. They are not answered with an empty index, which would say that nothing refers to the digest (Q-OCI-128). The populate check of these pass-through queries
decides the image name the query carries (`Query.Package`) and the query's path as written: a grant scoped by package admits them, and one scoped by path
does when its pattern covers `<name>/**`.

## A tag the upstream does not allow Quader

A registry answers `401` with `error="insufficient_scope"` to a valid token for a repository that does not exist or is private (Docker Hub). That is read as a
missing image: 404 `MANIFEST_UNKNOWN` with a negative entry, and the remembered challenge is kept (Q-OCI-127). It is read only after the engine's own token was
refused; it is a miss only (a stored tag whose revalidation meets it keeps serving stale, and no gone mark is set, so the cached manifests and blobs of the image keep
serving). It is also what a private image of the upstream looks like to a client of Quader, so Quader does not tell the two apart. The negative entry is keyed by
repository and path, not by credential: a rotation of the secret does not clear it, the not-found period or `POST …/cache/invalidate` does.

## What a reader of the cache may see

A caller who may read a repository reads every image name of its cache that its grants admit, by the same decisions as the local class: the pull of a tag and of a
digest are decided on the name and the path, a tags list is filtered tag by tag, referrers descriptor by descriptor. A caller who may not fill the
repository (`cacheFillAction`) gets what the cache holds and a refused fill is audited as every refused fill is.

A blob another name holds is linked to the requested name instead of fetched only after the request passed every check of a fill, and
only when a manifest recorded for the requested name names the digest
([Q-OCI-280](../spec/formats/oci.md#q-oci-280--a-remote-links-a-blob-another-image-name-holds-instead-of-fetching-it-again)): asking for
another name's digest under one's own name links nothing and goes to the upstream, and the linked item's `upstream_url` names the requested
name's address, never the other name. The same link answers while the remote is offline or its circuit is open, with the same checks;
under the global offline switch nothing is linked, since a link writes an item. What remains visible is in [H-714](#h-714--a-layer-two-remotes-share-is-fetched-once-per-remote).

## The mirror

A mirror pass (R-OCI-026) fetches without a client asking, so what the upstream names decides what Quader requests. The engine's rules are on [mirror.md](mirror.md) (the system actor, the
background slots, the bounds); this is what the OCI lister adds.

| What the upstream controls | What Quader does with it | Where it stops |
|---|---|---|
| The names of a catalog | Each name is checked against the include and exclude patterns, the claims and the name grammar before anything is asked for it; a name below another namespace prefix is dropped | `Scope.Admits`; the engine checks the name again before it plans it |
| The tags of an image | At most 100,000; only those `oci.mirror.tags` selects, minus `excludeTags`, and, of the wildcard matches, the newest `maxVersionsPerPackage` | The tag grammar (R-OCI-002), `selectTags`; a longer list fails the plan (`too_many_tags`) |
| The manifests an index names | Read by digest, only for the platforms selected, at most 1,000 per index, into an index nested in it one level deep; each distinct child once per tag, however many entries name it; each is verified against its digest and parsed within the limits of R-OCI-020 before it is stored | `BeforeArtifact` (the digest the path names), `readFetched`, `maxIndexChildren`, `maxIndexDepth` |
| The blobs a manifest names | Fetched from the upstream by digest and verified, an index's entries of no manifest type among them (R-OCI-053); a manifest that names a foreign layer is refused (502 to a client, a skipped tag in a mirror's plan) and nothing of it stored, and no URL a descriptor names is ever requested, so a manifest can send neither the mirror nor a client to another host (R-OCI-056) | `Descriptor.Foreign` in `Parse`, `upstreamRefused`, `refuseForeignImage` of [foreign.go](../../internal/formats/oci/foreign.go), `indexBlobs`; the upstream's path by digest is the only address; the redirect rules of R-REPO-039 for the host a blob is served from |
| The sizes a descriptor announces | Checked against `maxBytes` before a fetch, and the real bytes are counted after it | `byteBound`; an upstream that announces less than it sends overshoots the bound by at most the concurrency times the layer (the engine's rule, R-REPO-052) |

Who decides what is mirrored: `oci.mirror`, like the include and exclude patterns, is kept from a project Owner (`admin_only`, Q-OCI-22): only a holder of
`repositories:write-config` changes which images, tags and platforms a mirror pulls, so a project Owner cannot make the installation fetch a registry's worth of images.

Whose allowance a pass draws on: with `authMode: none` the egress address of the installation, which every client behind it shares; with `authMode: basic` the account of the stored credential.
The credential goes to the upstream origin and to `extraHosts` entries with `sendCredentials` only, never to a blob host a redirect names (R-REPO-039). A rate-limit answer makes the pass wait
(`quota_header` for Docker Hub's `RateLimit-Remaining: 0;w=21600`); it does not retry in a loop.

## What this does not cover

- [H-3371](../spec/formats/oci.md#h-3371--a-remotes-referrer-is-not-exposed-until-it-is-stored): on an endpoint with exposure rules, a
  referrer the remote has not stored is not exposed until it is stored, and a tag refreshed without a new revision of its name is decided
  with the set computed before; both expose less, never more.

### H-666 · A cut tags list is assumed to be in byte order

A window beyond the stored part of a tags list the upstream cut is passed through, and a window inside it is answered from the stored document, which
`parseTaglist` sorts. An upstream that cuts a list it does not list in byte order stores a part that is not the first tags in byte order, and a client that
pages by `last` can miss tags (a tag listed after the cut that sorts before the last stored one). Distribution registries, Docker Hub and GHCR list in byte
order. Live for such an upstream only; the effect is a missing tag in a listing, never a wrong image, because a pull names its tag.

### H-667 · A tag is checked against the digest the same upstream announces, and against nothing else

The digest of a manifest by digest and of a blob is verified against the path. A tag is verified against the `Docker-Content-Digest` of the same answer, which
catches an inconsistent upstream, a proxy that changed the bytes or a cut transfer; it does not catch an upstream that serves other bytes with a matching header,
and an upstream that sends no such header (the distribution specification makes it optional for a `GET`) is believed: the manifest is stored under the digest of
the bytes received and served by its tag. The control against an attacker on the path is TLS ([transport-encryption.md](transport-encryption.md)), and against a
hostile upstream the client pinning by digest. Live today for every remote.

### H-668 · The descriptors of a referrers answer are the upstream's claims

A referrers answer is passed through after the caller's readability filter. The `artifactType`, the `annotations` and the sizes of its descriptors are what the
upstream says; Quader does not fetch the manifests to compare them. A client that reads them (a signature verifier selecting by `artifactType`) trusts the
upstream for the listing and verifies the manifest it then pulls by digest. Live today for every remote; the answer is kept for the metadata period.

### H-710 · A first pass draws on an allowance that other clients of the same address or account share

Docker Hub counts a manifest `GET` as a pull against the allowance of the address (anonymous) or the account (authenticated). A first pass of n kept tags costs about n manifest `GET`
requests plus one per kept child manifest. The pass reads what is left from each answer and pauses once a tenth of the allowance is left (R-REPO-054), so it takes at most nine tenths of it.
Live today for a Docker Hub mirror with `authMode: none` or with an account that other people use: they share the last tenth until the allowance is renewed, and see the
registry's own `429` once it is used up. The control is `authMode: basic` with an account of the mirror's own, which the guide recommends, and the bounds `tags` and `maxVersionsPerPackage`.

### H-711 · The sizes of a mirror's bound are the upstream's claims

`maxBytes` is checked against the `size` of each descriptor before the blob is fetched. A manifest that announces small sizes for large layers passes the check, and the layers are stored in full;
the bytes are counted after the fetch, so the next item is refused, but the pass can overshoot the bound by the layers it had in flight. Live for any upstream that lies or is hostile; the
effect is storage above the bound by at most the concurrency (`remote.mirror.concurrency`) times the largest layer, never a wrong image, because the digest of every blob is verified.

### H-713 · A skipped tag is not shown on the repository's status

A tag whose manifest the registry does not accept (Docker schema 1, a manifest the reader refuses, R-OCI-020) gets no items, so one old tag
does not fail an image every pass. The pass logs each skip with its reason and counts them as `versionsSkipped` in the job's result and in
`mirror.pass_completed`; the status screen does not show them. Live for a mirror whose `tags` select such a tag (`*` on an old image).

### H-714 · A layer two remotes share is fetched once per remote

Narrowed by [Q-OCI-280](../spec/formats/oci.md#q-oci-280--a-remote-links-a-blob-another-image-name-holds-instead-of-fetching-it-again): within
one remote a blob another image name holds is linked, not fetched, once a manifest recorded for the requested name names its digest. What
stays: two remotes of one upstream fetch a shared layer once each (their credentials and rules differ), and a blob a client asks for before
its name's manifest is recorded is fetched. The cost is the upstream's request count, not storage. A caller of a name whose manifest names
a digest can tell from `detail=shared` (or the answer's speed) that some other name of the remote holds that layer; it learns no name and
no byte it was not entitled to.
