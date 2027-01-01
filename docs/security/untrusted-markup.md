# Untrusted Markdown and HTML

Status: built (R-UI-008 of [api-and-ui.md](../spec/api-and-ui.md#r-ui-008--sanitized-readme-rendering)). This page says what a Markdown
or HTML text that Quader renders for a reader can make the reader's browser and the rendering replica do. The code is the README renderer
[internal/packages/readme](../../internal/packages/readme/render.go) (`render.go`, `work.go`, `shape.go`) and its wiring in
[wire_markup.go](../../internal/app/wire_markup.go). What each surface adds is on its own page: [legal-pages.md](legal-pages.md),
[ansible-documentation.md](ansible-documentation.md).

## Who writes the text, and where it is shown

| Text | Writer | Surface |
|---|---|---|
| A package's README of every format whose view has one (`HasReadme`: npm, NuGet, Ansible Galaxy's collections and roles, Cargo, Composer, Conda, Go, Helm, Hugging Face's model cards, OCI, pub, PyPI, Terraform) | the publisher, or the author at a public registry through a remote | the README operation of the package screens; the Bastion's pages |
| An upstream's README of an npm or NuGet package | the author at the public registry | the upstream README operation |
| A Chocolatey package's description, stored or upstream ([Q-NUGET-254](../spec/formats/nuget.md#q-nuget-254--a-chocolatey-packages-description-is-markdown-and-shows-as-its-readme)) | the package's maintainer, or its author at Chocolatey's community repository through a remote | the README operations as the package's README where it embeds none; its line (summary or first paragraph) is text |
| A collection's README, `docs/` files, changelog, role READMEs | the publisher, or the author at the public Galaxy | the documentation operations and `docs-blob/` ([ansible-documentation.md](ansible-documentation.md)) |
| An upstream Galaxy's rendered HTML | the upstream | `docs-blob/` and the file operation, sanitized as HTML |
| An advisory's details | the advisory source | the vulnerability screens |
| The imprint and the privacy notice | the operator | the legal pages ([legal-pages.md](legal-pages.md)) |

Every one of them is untrusted, the operator's text included: one renderer and one policy serve them all.

## What it can make a browser do

Nothing that runs, styles or loads from a third party. goldmark renders, bluemonday's allowlist keeps the elements and attributes of
R-UI-008, and the finisher removes link targets other than `http`, `https`, `mailto` and fragments, adds `rel="nofollow noopener noreferrer"`,
turns every image of an origin the operator did not list into a link and drops one of Quader's own origins, so a text cannot make a
reader's browser send an authenticated request to Quader. One exception, decided by the server and not by the text: a model card's
relative image is the content route of a file of the same commit that the remote holds and the reader may read (R-HF-018, Q-ARCH-1261).
That route reads stored items only and never asks an upstream, so the request is a read the reader could make anyway; a path out of the
commit, a file not stored or one the reader may not read is the image's alternative text. The UI binds the result through Angular's sanitizer and the Trusted Types policy
of R-UI-001.

A text can hold bidirectional controls, invisible characters that change the order in which it is displayed
([internal/bidi](../../internal/bidi/bidi.go)):

| Where | What the renderer does | Why |
|---|---|---|
| `pre`, `code`, `kbd`, `samp`, and every text shown as escaped source or plain text | Removes them, also one written as a character reference | A command reads in the order it is copied |
| A text no renderer reads (a description, a maintainer, a dependency, a path) | The page shows each as its sign, `a[RLO]b` ([R-UI-14180](../spec/api-and-ui.md#r-ui-14180--no-text-changes-the-order-in-which-a-page-shows-it)) | A name is not shown as another name; links and copy buttons keep the real one |
| A property's value, which no renderer reads | The page shows it literally, each control as a named mark ([item-properties.md](item-properties.md#bounds)) | The stored text is found by its characters |
| Prose | Keeps them | Right-to-left scripts use them ([H-133](repository-model.md#h-133--paths-are-compared-byte-for-byte-without-unicode-normalisation)) |

## What it can make a replica do

goldmark cannot be stopped once it runs, and some shapes cost it time that grows with their square: at 512 KiB, `[a](` repeated took
2 min 15 s, `> ` repeated 51 s, `*a_` repeated more than 4 min (goldmark v1.8.7); `1. ` repeated, 0.5 s at 64 KiB, grows the same way. Four bounds keep that off
the replica:

```mermaid
flowchart LR
  A[source, cut to its bound] --> B{kept in readme_renderings?}
  B -- yes --> R[answer]
  B -- no --> C{same input in flight?}
  C -- yes --> W[wait for it, up to 2 s]
  C -- no --> D{slot free within 2 s?}
  D -- no --> P[escaped text, not kept]
  D -- yes --> E{shape estimate over 0.25 s?}
  E -- yes --> F[escaped text, kept]
  E -- no --> G[goldmark, allowlist, finisher, kept]
  W --> R
  F --> R
  G --> R
```

| Bound | Rule | What it takes from an attacker |
|---|---|---|
| The shape estimate | `shapeCost` reads the source once and estimates goldmark's quadratic work: the bytes link destinations read, closers times the delimiters of their paragraph, the square of the container markers that open a line. Above a quarter second the source is not rendered | The known slow shapes. At their bound each renders in at most 0.25 s, a 512 KiB source holding one in 0.7 s (one core of an Apple M1 Ultra at a load average of 50); 22,000 Markdown files of Go modules and the repository's own pages stay below a tenth of the bound |
| The slots | Half the replica's processors, at least one. A rendering holds its slot until goldmark returns, also after its caller stopped waiting | Renderings of an unknown slow shape take at most half the processors; the other half serves everything else |
| The time limit | A caller waits two seconds for a slot and the result, then gets the escaped text with `truncated` | The answer's time |
| The cache | `readme_renderings`, 32 MiB per replica, 15 minutes; the key is the kind of call, the policy (`PolicyHash`: the renderer version, the versions of goldmark, bluemonday with its CSS parser, golang.org/x/net and Go as the binary's build information names them, so a library upgrade changes it without a hand-raised constant, and the image origins) and the input's digest. The fallback of a rendering over its time is kept until its own result replaces it | One rendering per input, policy and replica: a slow text costs one slot once, not once per request |

The cache answers only a caller who already holds the input's bytes, because the key is their digest. A refused or abandoned rendering
answers the escaped source in a `pre` element, as a README over its size does; the reader sees the text and the notice that it was cut.

Sanitizing HTML (an upstream's, or the Ansible converter's output) takes no slot and no time limit: bluemonday and the finisher are
linear, at most about 80 ms for the 1 MiB HTML bound in the deepest nesting tried, and the result is cached like a rendering. A result over
1 MiB (an image that becomes a link grows several times) is answered, and cached, as the escaped source. HTML whose
relative links go through a caller's rule is cached only when the caller names the rule (the Ansible prose's page links,
`SanitizeHTMLLinked`); the name and its version are part of the key.

| Converter before the renderer | Runs | Cost |
|---|---|---|
| The Ansible markup (`docgen.RenderMarkup`, `PlainText`) | at every read of an entry, at a publish for the search text | Linear, a few ms at its 64 KiB bound (R-ANS-039) |
| A changelog.yaml to Markdown (`docgen/changelog.go`) | at a publish and at the fill of a remote's archive | Linear in its bytes, about 70 ms at the 100,000-node bound and 110 ms for one URL of 4 MiB (R-ANS-053) |

## What this does not cover

- [H-539](../spec/architecture.md#h-539--a-cache-that-grows-after-a-request-was-admitted-is-outside-the-memory-charges): the cache's growth after a request was admitted is outside the memory charges.

### H-298 · A rendering over its time limit runs to its end in its slot

Stage: every caller of the README renderer; on the `api` and `packages` replicas. Subject: the replica's processors and the readers of
rendered texts on it.

Live today. A shape that the estimate does not know and that costs goldmark more than the time limit still runs to its end. It holds its
slot meanwhile, so it takes no more than one processor. Distinct texts of such a shape, as many as there are slots, fill them all, and for
as long as they run every rendering on the replica answers the escaped text after waiting its two seconds. Such texts can come from
anyone who may publish a package with a README, or from an author at a public registry whose package a remote fills. The other half of the
processors keeps serving everything else. What makes it real: a shape outside the three families, found by trying goldmark's parsers,
and published several times with distinct bytes. Whether a newer goldmark fixes the known shapes is not checked.
