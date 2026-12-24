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
| 1 | Only text is read: members under `plugins/<type>/` (the fragments of `plugins/doc_fragments/` included), `roles/<role>/README.md`, a role's argument specs below `roles/<role>/meta/`, `README.md`, `docs/*.md`, sidecar `.yml` files, and the changelog (`changelogs/changelog.yaml`, `CHANGELOG.md`, `CHANGELOG.rst`). **Nothing is executed**: no `ansible-doc`, no Python, no import of a plugin, no template. `go list -deps` of the generator names no `os/exec` (a test) | `docgen` | A crafted source is data |
| 2 | A source is read up to 2 MiB, a literal up to 512 KiB, 256 MiB of Python source scanned per archive, 64 files of `docs/` kept. Everything the generator keeps (sidecar YAML, Markdown, role READMEs and argument specs, changelogs, literals) is at most 40 MiB together, reserved from the member's declared size before it is read, and within the 64 MiB that one read of an ingest may hold with the reader's own documents (R-ARCH-028); the rest of a member is discarded while it streams through its digest | the archive reader's tap (`Generator.Wants`, `collection.TapBytes`) | A bound crossed drops that part with a warning and never fails the publish; a publish holds at most 40 MiB of documentation, whatever its archive |
| 3 | The three strings are found by a lexical scan of module-level assignments of one string literal, a fragment's by the same scan of the statements of its class `ModuleDocFragment`; an f-string, a call, a name or a literal inside a function is not read | `docgen` | No expression is evaluated; the entry is listed without documentation, a fragment stays unmerged with a warning |
| 3a | A fragment is merged only from the archive being published and only into its own collection's entries; a name of another collection or of `ansible.builtin` is never resolved, so a publish reads nothing outside its archive (R-ANS-051). It is merged once per entry, and only while the fragments of the entry stay within 1 MiB of JSON and those of the version within 16 MiB, compared before the merge (Q-ANS-173) | `docgen/fragments.go` | A hostile fragment can change only the documentation of its own collection, which its publisher writes anyway; naming fragments thousands of times multiplies nothing |
| 3b | A changelog member is read up to 4 MiB; changelog.yaml is decoded under the walker below with a bound of 100,000 nodes and converted in time linear in its bytes; the stored changelog is at most 512 KiB, cut after a whole version or line; every character of an entry of changelog.yaml is escaped as Markdown, its literals become code spans and only `http` and `https` targets become links (R-ANS-053) | `docgen/changelog.go` | A changelog of megabytes is cut, never refused; an entry's `<script>` is text before the renderer and the allowlist see it |
| 4 | `DOCUMENTATION`, `RETURN`, a fragment's attribute and a role's argument specs (at most 512 KiB) are decoded as a YAML node tree and walked, never into Go values; an anchor, alias, tag, merge key, more than 20,000 nodes or nesting beyond 24 refuses that entry, fragment or role. A role's argument specs alone expand an anchor's plain alias into a copy, every copy counted against the 20,000 nodes and the depth, so an alias bomb is refused. A text with more YAML indicators than twice its node bound is refused before the tree is built (Q-ANS-174) | `parseTree`, then the walker of `meta/runtime.yml` | The entry has no documentation (a role keeps its README), a warning says why |
| 5 | The result is stored as structured text and Markdown (a reStructuredText changelog as text), never as HTML, with U+FFFD in place of what the database refuses, so no text fails the publish or the fill that stores it (Q-ANS-220) | `ansible_doc_entries`, `ansible_doc_files`, `ansible_changelogs` | Nothing stored can run |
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
policy before anything is read or rendered, so a revalidation costs neither, and a changed policy never confirms an answer sanitized under the
old one. A remote's full answer reads and parses its stored document ([H-2473](#h-2473--a-full-answer-of-a-remotes-docs-blob-reads-and-parses-the-stored-document-and-is-up-to-42-mb)). The format cannot sanitize on its own (R-ARCH-008 refuses it the renderer): the Host hands it the one implementation ([Q-ANS-66](../spec/formats/ansible.md#q-ans-66--the-host-gains-a-markup-capability-because-a-format-may-import-neither-the-renderer-nor-bluemonday)),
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
addressed and for the winning member.

## What this does not cover

### H-900 · A remote version's documentation outlives the eviction of its archive

The rows of a remote version are deleted with the repository and by the purge of the remote caches (R-BAK-008), and not when the cached archive of the version is evicted or a mirror drops the version: the remote class has no removal hook for them. Live today for every remote repository that evicts archives; real for a viewer who sees the documentation of a version whose archive is gone, and for the storage of the rows (they stay small next to an archive). The stored document of the engine follows its own retention.

### H-901 · A virtual repository falls through to a later member's documentation

The route walks the members by tier and position and serves the first that has documentation ([Q-ANS-74](../spec/formats/ansible.md)). A member that holds the version and has none does not stop the walk, so a later member that holds the same number with other bytes can supply the documentation. Live today where two members hold one version number with different archives (the digest conflict counter of R-ANS-022 counts those); the documentation never mixes members within one answer.

- [H-890](../spec/formats/ansible.md#h-890--the-size-of-the-documentation-of-a-full-mirror-and-of-many-local-versions-is-not-measured): the size of a full mirror's documentation is not measured.
- [H-891](../spec/formats/ansible.md#h-891--fragments-of-ansiblebuiltin-and-of-other-collections-are-not-merged-into-a-generated-entry): fragments of `ansible.builtin` and of other collections are not merged.
- [H-893](../spec/formats/ansible.md#h-893--an-upstreams-html-and-the-sanitizer-policy-can-differ-in-what-they-keep): an upstream's HTML and the policy differ in what they keep.
- [H-894](../spec/formats/ansible.md#h-894--the-wiki-gate-registry-proves-the-surfaces-it-lists-not-that-it-lists-every-surface): the registry proves the surfaces it lists.

### H-4836 · What the generator builds of a text is bounded, and not charged to the memory guard

Stage: the generator of a local publish and of the reindex (R-ANS-034), and the changelog of a remote's fill (R-ANS-053). The 40 MiB of
`Limits.Held` count the texts kept of an archive, not what is built of them. Two shapes are much larger than their text: the fragments
read are kept shaped until the documentation is built, within 16 MiB of JSON, and fragments of thousands of empty options held 417 MiB
(measured on 2026-12-23, 15 MB of source, which compresses well); the YAML tree of a changelog is at most about 150 MB (computed, Q-ANS-174).
Both are gone when the archive has been read. Live for every local repository and, for the changelog, every remote. What makes it real: a few
such archives published at once by a caller with `deploy`, or served by a remote's upstream, on a replica with little memory.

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

### H-2473 · A full answer of a remote's `docs-blob/` reads and parses the stored document and is up to 42 MB

Stage: `remoteDocs` and `replyDocs` ([handlers_remote_docs.go](../../internal/formats/ansible/handlers_remote_docs.go),
[handlers_docs.go](../../internal/formats/ansible/handlers_docs.go)). Subject: the CPU and heap of the `packages` replica. Live for every
remote that fetches documentation, anonymous where the repository and its wiki are public. A revalidation is answered `304` from the stored
document's digest without reading it (Q-ANS-163), but a request without the validator reads the stored document (up to 16 MiB), parses it
(about 40 ms at 16 MiB) and builds the whole answer, about 42 MB for a document of 16 MiB of links and images (measured on 2026-11-30; the
renderer's cache keeps the renderings, not the answer). What makes it real: many such requests in parallel for a large document; whether
the format routes' anonymous request limits bound them is not verified.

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
