# Ansible Galaxy collection documentation

Status: built in the backend (owner task T-19; requirements [R-ANS-033 to R-ANS-046](../spec/formats/ansible.md)). The screens are not part of this page's mechanism yet; the wiki check is
the one of R-AUTHZ-034 (`Host.WikiReadable`, `authz.ReadScope.MayReadWiki`; see [visibility.md](visibility.md)).

This page describes what the text of a collection's documentation can make Quader do and show, and who may read it. Two parties write that text and
neither is trusted: a **publisher** (the plugin sources and fragments, a role's argument specs, the README, the `docs/` files and the changelog of an
archive, read at publish) and an **upstream Galaxy** (the `docs-blob/` document of a remote repository, and the changelog of the archive it served, read at
the fill under the archive reader's bounds). The reader is any caller who may read the repository, and a browser on Quader's own origin. The archive
reader's bounds are on [ansible.md](ansible.md); the remote engine's checks on [remote-repositories.md](remote-repositories.md) and
[ansible-remote.md](ansible-remote.md); the README renderer's policy is the one of [R-UI-008](../spec/api-and-ui.md), its bounds on [untrusted-markup.md](untrusted-markup.md); who may read the wiki part is
decided by [permissions.md](permissions.md) (R-AUTHZ-034). The code is `internal/formats/ansible/docgen` (the generator and the
markup converter), [internal/formats/ansible](../../internal/formats/ansible) (`wikigate.go`, the route and the fill), the data port
[internal/formatdata/ansible](../../internal/formatdata/ansible) and the operations in [internal/api/v1](../../internal/api/v1).

## What reads the publisher's text, and what it cannot do

| Step | What is decided | Where | Result |
|---|---|---|---|
| 1 | Only text is read: members under `plugins/<type>/` (the fragments of `plugins/doc_fragments/` included), `roles/<role>/README.md`, a role's argument specs below `roles/<role>/meta/`, `README.md`, `docs/*.md`, sidecar `.yml` files, and the changelog (`changelogs/changelog.yaml`, `CHANGELOG.md`, `CHANGELOG.rst`). Of a remote's archive only the fragments and the changelog are read, of a role's own archive only its `meta/main.yml` and argument specs ([ansible-remote.md](ansible-remote.md#what-a-remote-shows-of-a-role-and-the-role-search)). **Nothing is executed**: no `ansible-doc`, no Python, no import of a plugin, no template. `go list -deps` of the generator names no `os/exec` (a test) | `docgen` | A crafted source is data |
| 2 | A source is read up to 2 MiB, a literal up to 512 KiB, 256 MiB of Python source scanned per archive, 64 files of `docs/` kept. Everything the generator keeps (sidecar YAML, Markdown, role READMEs and argument specs, changelogs, literals) is at most 40 MiB together, reserved from the member's declared size before it is read, and within the 64 MiB that one read of an ingest may hold with the reader's own documents (R-ARCH-028); the rest of a member is discarded while it streams through its digest | the archive reader's tap (`Generator.Wants`, `collection.TapBytes`) | A bound crossed drops that part with a warning and never fails the publish; a publish holds at most 40 MiB of documentation, whatever its archive |
| 3 | The three strings are found by a lexical scan of module-level assignments of one string literal, a fragment's by the same scan of the statements of its class `ModuleDocFragment`; an f-string, a call, a name or a literal inside a function is not read | `docgen` | No expression is evaluated; the entry is listed without documentation, a fragment stays unmerged with a warning |
| 3a | A publish merges a fragment only from its own archive and only into its own collection's entries, so it reads nothing outside its archive (R-ANS-051). The names of other collections are resolved when an entry is read ([below](#what-an-entry-takes-over-from-other-collections)). A fragment is merged once per entry, and only while the fragments of the entry stay within 1 MiB of JSON and those of the version within 16 MiB, compared before the merge (Q-ANS-173) | `docgen/fragments.go` | At a publish a hostile fragment changes only the documentation of its own collection, which its publisher writes anyway; naming fragments thousands of times multiplies nothing |
| 3b | A changelog member is read up to 4 MiB; changelog.yaml is decoded under the walker below with a bound of 100,000 nodes and converted in time linear in its bytes; the stored changelog is at most 512 KiB, cut after a whole version or line; every character of an entry of changelog.yaml is escaped as Markdown, its literals become code spans and only `http` and `https` targets become links (R-ANS-053) | `docgen/changelog.go` | A changelog of megabytes is cut, never refused; an entry's `<script>` is text before the renderer and the allowlist see it |
| 4 | `DOCUMENTATION`, `RETURN`, a fragment's attribute and a role's argument specs (at most 512 KiB) are decoded as a YAML node tree and walked, never into Go values; an anchor, alias, tag, merge key, more than 20,000 nodes or nesting beyond 24 refuses that entry, fragment or role. A role's argument specs alone expand an anchor's plain alias into a copy, every copy counted against the 20,000 nodes, the depth and 1 MiB of text, so an alias bomb is refused. A text with more YAML indicators than twice its node bound is refused before the tree is built (Q-ANS-174) | `parseTree`, then the walker of `meta/runtime.yml` | The entry has no documentation (a role keeps its README), a warning says why |
| 5 | The result is stored as structured text and Markdown (a reStructuredText changelog as text), never as HTML, with U+FFFD in place of what the database refuses, so no text fails the publish or the fill that stores it (Q-ANS-220) | `ansible_doc_entries`, `ansible_doc_files`, `ansible_changelogs`, `ansible_doc_fragments` | Nothing stored can run |
| 6 | Names are values of columns; no name builds a path, a statement or an object-store key | the data port | A hostile name is a string |

## What reaches a browser

| Text | Path | Control |
|---|---|---|
| A generated README or `docs/` file, a changelog in Markdown | Markdown row, rendered when an answer needs it, once per text, policy and replica | goldmark and the README allowlist, link and image rules of R-UI-008 |
| A changelog in reStructuredText | Text row | Escaped into a `pre` element, then the same allowlist |
| The prose of a plugin or of a role's entry point | Ansible markup in the row, converted at every read, sanitized once per converted text, policy and replica | `docgen.RenderMarkup` escapes all text first and recognizes a fixed macro set, links only for `http` and `https` and to addresses of `docgen.PageLink` built from names the server found; then the same allowlist. A link to another collection's page is built only from the caller's package view, so it names no collection and no project the caller may not read, and a Bastion's catalogue builds none, so its pages name no project of the main installation (R-ANS-048); a link to `ansible.builtin` goes to the fixed address of the public documentation with the `rel` of every link out, and the page shows its host beside it |
| An upstream's `html`, `readme_html` | Stored as received, sanitized when an answer needs it (once per text, policy and replica), by `docs-blob/` and by the file operation | `Host.Markup().SanitizeHTML`, the allowlist of R-UI-008 |
| An example, a sample, a default | JSON text | The UI binds it as text in a code block; it is never highlighted or evaluated |

`docs-blob/` carries a validator computed from the rows (a remote's: from its stored document's digest, Q-ANS-163) and the Host's markup
policy before anything is rendered, and for a remote before the document is read, so a revalidation costs neither, and a changed policy never
confirms an answer sanitized under the old one.

A full answer reads up to 16 MiB and can be larger than its source. A replica builds four at a time, whoever asks; a request without a place
within 2 seconds gets `503` with `Retry-After`. Four times the source, then the answer until it is written, are charged to the memory guard
([docs_build.go](../../internal/formats/ansible/docs_build.go),
[Q-ANS-5392](../spec/formats/ansible.md#q-ans-5392--a-replica-builds-four-docs-blob-answers-at-a-time-and-charges-them-to-the-memory-guard)).
The caller's budget counts the request as a document (R-LIM-004, R-LIM-006), an anonymous caller's per address.

The format cannot sanitize on its own (R-ARCH-008 refuses it the renderer): the Host hands it the one implementation ([Q-ANS-66](../spec/formats/ansible.md#q-ans-66--the-host-gains-a-markup-capability-because-a-format-may-import-neither-the-renderer-nor-bluemonday)),
so there is one policy, and a policy change applies to stored upstream documents at once because nothing sanitized is stored.

The converter is linear in its input (one pass pairs the parentheses, then one pass converts; R-ANS-039): a prose string of its 64 KiB
bound converts in a few milliseconds whatever its shape, and the search text of a publish is built with the same converter. The
sanitizing of the converted prose, linear too and the larger cost (up to about 50 ms for 64 KiB of links), is kept in the README
renderer's cache under the digest of the converted text, so a repeated read of an entry, a revalidation included, pays the conversion
alone. The entry's validator is computed from its answer, so a revalidation still converts.

## What an upstream can make Quader do

| Step | What is decided | Where | Answer |
|---|---|---|---|
| 1 | The address of the document is the version document's `href` plus `docs-blob/`, recorded as a URL-map row when the version document is filled and never taken from a request; its host is the upstream's or an `extraHosts` entry and its path ends in `/versions/<version>/docs-blob/` ([Q-ANS-73](../spec/formats/ansible.md)) | `PrepareFill` of the version document | Otherwise no row is recorded, the fetch row says `none` and the route and the job send no request |
| 2 | The document is at most `MaxDocumentBytes` (16 MiB) and its shape is checked before anything is stored: at most 5,000 items, valid types and names of at most 256 bytes, 1 MiB kept per entry | `PrepareFill` | 502, the previous entry stays |
| 3 | The credential, egress rules, the rate limit, the circuit and the one-flight rule are the engine's | the engine | As for every document |
| 4 | A screen never contacts the upstream; only a client's request for the route and the job `ansible-docs-fill` do | the operations read rows | A viewer cannot make Quader fetch |

## Who may read it

The documentation is the wiki part of the repository. Every surface that serves it asks **the wiki check of R-AUTHZ-034** through `wikiReadable` in
`wikigate.go`, and a registry test proves that each listed surface does ([R-ANS-037](../spec/formats/ansible.md#r-ans-037--the-documentation-is-wiki-content-which-routes-documents-and-fields-the-wiki-check-gates)).
The version document, the lists and the archive are not wiki and follow the artifact check. For a virtual repository the check is asked for the repository
addressed and for the member read; a member whose wiki the caller may not read is passed.

A virtual repository shows the documentation of the member that holds the version, or none: a later member may hold other bytes under the
number ([Q-ANS-5391](../spec/formats/ansible.md#q-ans-5391--the-first-member-that-holds-the-version-ends-the-walk-for-its-documentation)).

## What an entry takes over from other collections

An entry of a generated documentation can name fragments of other collections; each read merges those the caller may read (R-ANS-063,
[Q-ANS-9940](../spec/formats/ansible.md#q-ans-9940--an-entry-takes-over-the-fragments-of-other-collections-when-it-is-read-from-any-repository-its-reader-may-read)).

| Question | Control |
|---|---|
| Whose rights decide? | The caller's, at each read: the read scope and the wiki check for the other collection, its version and its repository, and the version must be one the caller is shown (a withheld one gives nothing). Nothing merged is stored, so no reader gets it by another's rights |
| What does a caller without the right see? | The name the entry itself holds. Neither the repository nor that the collection exists there |
| What does `docs-blob/` merge? | What the same address serves: the repository's own collections; through a virtual repository those of the members an install takes, under its claims, pin rules, patterns and the members' delivery rules, each member's wiki asked |
| Can it reach an upstream? | No. Only archives the installation holds are used |
| Can it stand in for `ansible.builtin`? | No. `ansible.builtin`, `ansible.legacy` and short names are never looked up, whatever a repository holds |
| What does it cost? | At most 16 collections, 16 versions tried of each, 64 fragments and 4 MiB read; 1 MiB merged into an entry and 16 MiB into a `docs-blob/` answer. The merge is linear in the fragments (Q-ANS-173) |
| How does it reach the browser? | As the entry's own text: the same converter and sanitizer. The page names the collection, the version and the repository of what it took over |

The code is `Foreign` in [foreign.go](../../internal/formats/ansible/docgen/foreign.go), `foreignDocs` in
[ansible_fragments.go](../../internal/api/v1/ansible_fragments.go) and `withFragments` in
[docs_fragments.go](../../internal/formats/ansible/docs_fragments.go).

## How long it stays

| Class | The rows of a version go |
|---|---|
| Local | with the version |
| Remote | in the transaction that removes the last of its archive and its stored document: an eviction, the mirror's retention or a person's deletion ([Q-ANS-5390](../spec/formats/ansible.md#q-ans-5390--a-removed-archive-takes-the-documentation-no-stored-document-stands-for)) |

## What this does not cover

- [H-890](../spec/formats/ansible.md#h-890--the-size-of-the-documentation-of-a-full-mirror-and-of-many-local-versions-is-not-measured): the size of a full mirror's documentation is not measured.
- [H-893](../spec/formats/ansible.md#h-893--an-upstreams-html-and-the-sanitizer-policy-can-differ-in-what-they-keep): an upstream's HTML and the policy differ in what they keep.
- [H-894](../spec/formats/ansible.md#h-894--the-wiki-gate-registry-proves-the-surfaces-it-lists-not-that-it-lists-every-surface): the registry proves the surfaces it lists.

### H-4836 · What the generator builds of a text is bounded, and not charged to the memory guard

Stage: the generator of a local publish and of the reindex (R-ANS-034), and the changelog and the fragments of a remote's fill (R-ANS-053, R-ANS-063). The 40 MiB of
`Limits.Held` count the texts kept of an archive, not what is built of them. Two shapes are much larger than their text: the fragments
read are kept shaped until the documentation is built, within 16 MiB of JSON, and fragments of thousands of empty options held 417 MiB
(measured on 2026-12-23, 15 MB of source, which compresses well); the YAML tree of a changelog is at most about 150 MB (computed, Q-ANS-174).
Both are gone when the archive has been read. Live for every local repository and, for the changelog, every remote. What makes it real: a few
such archives published at once by a caller with `deploy`, or served by a remote's upstream, on a replica with little memory.

### H-5107 · What an entry takes over from another collection is that collection's publisher's word, and only the page shows it

Stage: the read of a generated entry (R-ANS-063). A collection's name belongs to nobody across repositories, so whoever may `deploy` to any
Ansible repository a reader may read can publish the collection a fragment is named after, and its options, notes and links then stand on
that reader's page of the module. The nearer repositories go first, the declared dependency bounds the version, and the page names the
collection, the version and the repository; nothing checks that it is the collection the module's author meant. It is documentation: no
install takes anything from it. Live for an entry that names a fragment of a collection no nearer repository holds.

The search of the documentation does not find an option that is taken over this way, and the pages of a Bastion's catalogue name such
fragments without merging them.

### H-895 · A request for `docs-blob/` of a public remote makes Quader fetch up to 6.5 MB per version

Stage: the route on a remote repository (R-ANS-035). A caller who may read the repository, and an anonymous caller where the repository is public, can
request the document of any version the remote's version document names; the engine fetches it from the upstream and stores it. The engine's
one-flight rule, the negative entry, the circuit and the rate limit apply, and `fetchDocumentation: false` closes the route. The caller's budget
(R-LIM-004, per address for an anonymous caller) counts the request as a document and charges it the upstream request and the bytes read as
uncached bytes (R-LIM-006), as for any fetch of the remote; no bound is kept for documentation of its own. Live for a public remote of an
upstream that serves large documents (fortinet.fortios 2.6.0: 6.5 MB); dormant for a repository that requires authentication. What makes it
real: anonymous readers on many addresses walking the versions of a large collection, each address with a budget of its own (H-1007), where
the remote sets no ceiling for anonymous callers (R-LIM-015).

*Kept on 2026-12-02 by the development agent (decision #71):* a `docs-blob` fetch is a document fill (`Host.Remote().Metadata`): it counts
as a document of its caller's budget (the Galaxy row of R-LIM-009), and its upstream request and the bytes it reads are charged to the caller
by R-LIM-006, the same bounds as any fetch of that remote.

### H-896 · The jobs that fetch documentation are not capped per repository

Stage: `OnFill` of a version document queues `ansible-docs-fill` (R-ANS-042). A client that asks for the version documents of many versions queues a job for each
(coalesced per version, not per repository), again at a fill an hour after a fetch that failed with `upstream_error`, and a mirror queues one per kept version. The window and the engine's throttle space the requests; nothing caps the
number of queued jobs or the bytes a repository's documentation may take. Live for a remote that proxies a client resolving many versions of a large collection;
bounded by the mirror's own retention rule for a mirror.

*Kept on 2026-12-02 by the development agent (decision #71):* the fill jobs are system work coalesced per version, so their number is
bounded by the versions the upstream lists; a cap per repository would drop the documentation of real versions.

### H-897 · The displayed documentation is what the publisher's literal says, not what Ansible would load

Stage: the generator (R-ANS-034). The scan reads module-level string literals and, where there are several assignments, the last one, as Python does for a
straight-line module. A module that assigns `DOCUMENTATION` under a condition, or replaces it at import, shows Quader's reading and not ansible-doc's. The
publisher can already ship code that runs on the controller, so the text carries no new capability, but a reader who trusts the page more than the source is misled.
Live for every generated entry whose source is not straight-line; the page states the source of the documentation (generated by Quader, not by ansible-doc).

### H-898 · The kit's Markup is a stand-in and proves wiring, not the policy

Stage: the conformance kit's Host (R-ANS-039). Unit tests of the format run against a deterministic in-memory `Markup`; the real allowlist is exercised only by the integration
areas and the e2e rows that go through the composition root. Live for every test that does not; a change that weakens the real policy is caught by the README renderer's own tests
and the e2e row with the stub's `<script>`, not by the format's unit tests.

### H-899 · An upstream's search text is stored from its prose

Stage: `ansible_doc_entries.search_text` (R-ANS-033). The text is the upstream's or the publisher's, cut to 4 KiB and never rendered, but it is stored per entry and
indexed, so a hostile document of 5,000 entries holds 20 MiB of it besides the entries themselves. The per-version bound of 16 MiB counts `doc`, Markdown and `search_text`
together, so the figure is bounded; the cost of the index on a large mirror is part of H-890.
