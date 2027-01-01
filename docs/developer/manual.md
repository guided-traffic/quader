# The documentation site

Quader's user and administrator documentation is a static site the binary renders from [docs/manual/](../manual/) and serves
under `/docs/` in the family `ui`; the UI's **Documentation** link opens it in a browser tab of its own. Requirements
[R-API-054](../spec/api-and-ui.md#r-api-054--the-documentation-is-served-under-docs) (serving) and
[R-UI-050](../spec/api-and-ui.md#r-ui-050--the-documentation-site) (the site); decision
[ADR-318](../decisions.md#adr-318--the-documentation-leaves-the-application) and
[Q-UI-1669](../spec/api-and-ui.md#q-ui-1669--the-documentation-is-a-static-site-of-its-own-served-by-every-installation-under-docs-and-published-for-the-internet)
to Q-UI-1682. Every release also publishes the same pages as a public site of its own, the image `guidedtraffic/quader-docs`
([R-ARCH-039](../spec/architecture.md#r-arch-039--each-release-publishes-its-documentation-as-a-container-of-its-own)). What both expose:
[documentation.md](../security/documentation.md).

```mermaid
flowchart LR
  accTitle: How a page reaches the reader
  accDescr: The Markdown pages and nav.yaml are embedded into the binary; the docs build adds styles and script; internal/manual renders the site on the first request and internal/docserver serves it under /docs, which the UI's Documentation link opens in a new tab; the image quader-docs renders the same pages at start for the public site.
  MD["docs/manual/<br/>nav.yaml, &lt;section&gt;/&lt;page&gt;.md"] -->|go:embed| M["internal/manual<br/>Load, NewSite"]
  WEB["web/src/docs/<br/>docs.scss, main.ts"] -->|"npm run build:embed"| DIST["internal/manual/dist"]
  DIST --> M
  M -->|"first request (Q-OPS-157)"| H["internal/docserver<br/>/docs/…"]
  UI["UI · Documentation ↗"] -->|new tab| H
  M -->|"at start, NewPublicSite"| P["internal/docsite + cmd/quader-docs<br/>image quader-docs, /"]
  M -->|go generate| TS["web/src/app/core/<br/>docs-pages.generated.ts"]
  SRCS["schema.json, values.yaml,<br/>openapi.yaml, errs, audit"] -->|"go generate (refdocs)"| MD
```

## Files

| File | Responsibility |
|---|---|
| [docs/manual/nav.yaml](../manual/nav.yaml) | The tree: sections in order, each with its Material icon, its one-line summary and its pages with their kind |
| [docs/manual/embed.go](../manual/embed.go) | `manual.Files`: `nav.yaml`, `*/*.md`, `_diagrams/` and `shots/`; a package of its own because `go:embed` cannot reach a parent directory |
| `docs/manual/_diagrams/` | The drawn diagrams, `<hash>.svg`, and `manifest.json` (Mermaid's version); written by `make docs-diagrams` |
| `docs/manual/shots/` | The screenshots, `<id>.light.webp`, `<id>.dark.webp`, `<id>.aria`; written by `make docs-shots` |
| [internal/manual/manual.go](../../internal/manual/manual.go) | `Load`: the tree against the files, the pages' titles and summaries, the reading order |
| [internal/manual/render.go](../../internal/manual/render.go) | goldmark with GFM; heading slugs (`readme.HeadingSlug`, GitHub's), links to `/docs/<section>/<page>#<slug>`, alerts, the availability box, code blocks, inline code with a `<wbr>` at its separators (`breakAtSeparators`), tables in their container; refuses every defect |
| [internal/manual/site.go](../../internal/manual/site.go), [layout.html](../../internal/manual/layout.html) | `NewSite`: every document (home, section indexes, pages, 404, sign-in) laid out once, with the slots the server fills per request; `NewPublicSite`: the same without **Open Quader** and the sign-in page, with the legal pages and their footer; `ContentSecurityPolicy`, the documents' CSP for both servers |
| [internal/manual/illustrations.go](../../internal/manual/illustrations.go) | Diagrams and screenshots: the drawing of a block by its hash, the pictures' checks and bounds, `ShotName`, `SiteAssets` (the build plus the pictures under hashed names) |
| [internal/manual/rules.go](../../internal/manual/rules.go) | The page rules (Q-UI-1678): `measure`, `CheckRules` |
| [internal/manual/search.go](../../internal/manual/search.go) | The search index (Q-UI-1675): `pageEntries` per page, `SearchIndexName` (`search-<hash>.json`) |
| [internal/manual/pagesgen/](../../internal/manual/pagesgen/main.go) | `go generate ./internal/manual` writes the typed page list for the UI |
| [internal/tools/refdocs/](../../internal/tools/refdocs/main.go), `docs/manual/reference/` | `go generate ./internal/manual` writes the section Reference from the sources, before the page list ([below](#the-generated-reference)) |
| [internal/manual/dist/](../../internal/manual/dist/embed.go) | The docs build (`docs-<hash>.css`, `main-<hash>.js`, fonts, notices, `favicon.svg`), copied by `build:embed`; git ignores all but `embed.go` |
| [internal/docserver/docserver.go](../../internal/docserver/docserver.go) | The handler: gate, the error shape of `/docs/` (`WriteError`: a refused credential gets the sign-in page or the page of an ended session, another error the error page for a browser, `Site.Error`, and the problem body for every other request), slots (version, theme, the CSP nonce of `<meta name="csp-nonce">`, the script, the stylesheet and the diagrams), ETag, CSP (none on a `304`), the files below `/docs/_/` with `webui.FileCSP`, the search index behind the gate and in gzip, the shared asset store; `HashedFiles` for the publish |
| [internal/docsite/](../../internal/docsite/docsite.go) | The public site (R-ARCH-039): `Build` lays out every document for a base path, fills the version, adds the files below `_/`, the search index, `sitemap.xml`, `robots.txt`, `llms.txt` (R-AGENT-023) and the legal pages (README sanitizer); `ServeHTTP` (headers, nonce, ETag, gzip, 404 in the layout); `Logged`, the request log without client address |
| [cmd/quader-docs/](../../cmd/quader-docs/main.go), [deploy/helm/quader-docs/](../../deploy/helm/quader-docs/values.yaml) | The public site's server (flags, TLS reloader, ops listener, shutdown) and its chart; the image is the Containerfile's target `docs` (`make image-docs`) |
| [internal/app/wire_docs.go](../../internal/app/wire_docs.go) | Builds the handler (`sync.OnceValues` render, `publicContent`, `system.public_version`, the stored theme); hands the rendered index to the store's keeper (`Keeper.Add`) |
| [web/src/docs/](../../web/src/docs/) | Project `docs` of `angular.json`: `docs.scss` (the tokens of the app, the spinner, the diagram tokens `--docs-diagram-*`), `main.ts` with `scheme.ts`, `nav.ts`, `search.ts`, `toc.ts`, `copy.ts`, `zoom.ts` (the lightbox); `docs.spec.ts`, `search.spec.ts` |
| [web/scripts/docs-diagrams.mjs](../../web/scripts/docs-diagrams.mjs) | `make docs-diagrams`: every Mermaid block drawn in the pinned Chromium and `mermaid`, colours rewritten to the diagram tokens |
| [web/e2e/renders/docs-shots.ts](../../web/e2e/renders/docs-shots.ts), [docs-shots.spec.ts](../../web/e2e/renders/docs-shots.spec.ts) | The list of screenshots, `make docs-shots`, and `staleDocsShots`, which the renders call |
| [web/e2e/renders/webp.ts](../../web/e2e/renders/webp.ts) | The pictures' encoder: a capture's pixels as lossless WebP, by the libwebp of the pinned Playwright |
| [web/src/app/core/help-topics.ts](../../web/src/app/core/help-topics.ts) | `docHref(page, anchor)` (typed by the generated file), `HELP_TOPICS`, `helpFor` |

## The page

```text
┌ header (48 px, frame fill): mark · Docs · [search /] · version · theme · Open Quader ↗┐
├ nav 16 rem ┬ breadcrumbs ─────────────────────────────┬ On this page 15 rem ──────────┤
│ sections   │ h1 · lead (the summary)                  │ h2/h3, scroll-spy             │
│ (current   │ text ≤ 52 rem, 16 px on 1.6              │ (from 1,200 px; below: a      │
│ one open)  │ tables, code, alerts, availability box   │  closed disclosure under h1)  │
│            │ ← previous · next →                      │                               │
└────────────┴──────────────────────────────────────────┴───────────────────────────────┘
below 1,024 px the nav is a drawer behind the header's menu button
```

The script (`main.ts`, a classic script in the head, no framework) sets the scheme before the page is drawn: the reader's own choice
in the browser's storage (`quader-docs-scheme`), else the account's mode the server wrote into `data-account-scheme`, else the browser's
setting. The theme, Cold or Warm, is the server's `data-theme`: the reader's own, else the installation's (R-UI-293, R-UI-294); the
static site is Warm. It wires
the drawer, the search, the scroll-spy and the copy buttons, building every element with `createElement` and `textContent`: the CSP
requires Trusted Types and allows no policy.

**Search** (Q-UI-1675). The render collects an entry per page and per `##` heading; `Load` writes them as one JSON file, named by its
hash, which the header's field (`data-index`) fetches on first use. A replica renders on the first request, so the store's keeper gets
the index then (`Keeper.Add`) and publishes it for the other release of a rolling upgrade.

| Step | Where | Cost (measured 2026-11-29, 47 pages, 178,383 words) |
|---|---|---|
| Entries collected while the pages render | `pageEntries`, `renderAll` | within the render (~0.1 s for the whole site) |
| Served behind the pages' gate, gzip | `serveIndex` | 1,177,048 bytes, 374,880 in gzip, once per browser and release |
| Searched on each keystroke from two characters | `searcher` of `search.ts`: words sorted per field, binary search per prefix | ms |

## Write a page

A page is GitHub-compatible Markdown (Q-UI-1682); contributors read the same files on GitHub.

- **Title and summary.** One `# Title` line, then one paragraph of plain text (no link, code, emphasis or angle bracket): the lead
  and the section index's line. Below it `##` and lower only.
- **Links** between pages are relative `.md` links with an optional GitHub slug: `[tokens](../use/access-tokens.md#create-a-token)`.
  A link to a missing page or heading, or to a file outside the manual, fails the test. Upstream documentation and the repository's
  root README are linked by absolute address.
- **Alerts:** `> [!NOTE]`, `> [!WARNING]`, `> [!TIP]` on a line of their own, the text on the next lines.
- **Availability box:** a paragraph right under a heading whose lines start with `**Who:**`, `**Where:**` or `**Formats:**`.
- **Raw HTML** only `<details>` and `<summary>`; a literal angle bracket is written `\<` and `\>`.
- **Illustrations:** a ` ```mermaid ` block at the top level, and a screenshot as a paragraph of its own (below).
- **English**, present tense, second person; UI labels in bold as the English UI shows them (**Admin area › Endpoints**). Values in
  snippets are marked `# default` or `# example`. **Only what is built**: every statement checked against the code of this version.
- **As short as possible** (the owner, 2026-11-28): the fact, the rule and the reason; a table or a short list where the text explains
  a sequence or a structure.

## Illustrations

R-UI-276. Where the text explains a flow, a decision or a sequence, draw it; where the reader works on a screen, show the region.

| Page kind | Words at most | Must carry |
|---|---|---|
| concept | 800 | a diagram |
| task | 1,200 | a screenshot |
| format | 1,500 | the client's configuration as code, a screenshot |
| runbook | 2,500 | a table |

Every page: a summary of one sentence, at most 25 words, not "This page …"; no sentence over 40 words outside tables and code; a table,
diagram or screenshot. The docs test holds every page of the manual to these rules
([rules_test.go](../../internal/manual/rules_test.go)).

**A diagram.** Write the block with `accTitle:` and `accDescr:` (one line each; `%% accTitle:` for `block-beta`, which has no such
statement), then `make docs-diagrams` (seconds, no stack) and commit the new `_diagrams/<hash>.svg` and `manifest.json`. A changed block
is a new hash: the old drawing goes. Colours come from the tokens; a colour the script does not know fails it.

```mermaid
flowchart LR
  accTitle: How an illustration reaches the page
  accDescr: A Mermaid block is drawn by make docs-diagrams and a screenshot taken by make docs-shots; both are committed under docs/manual; the docs test holds them to their pages and the renders of ui-layout to their screens.
  B["mermaid block"] -->|make docs-diagrams| S["_diagrams/hash.svg"]
  R["screen of the renders"] -->|make docs-shots| P["shots/id.light.webp, .dark.webp, .aria"]
  S --> T["go test ./internal/manual"]
  P --> T
  P -->|".aria"| L["ui-layout legs"]
```

**A screenshot.** Add an entry to `docsShots` of [docs-shots.ts](../../web/e2e/renders/docs-shots.ts): the screen of `screens.ts`, its
kind of user and walk state, and the region (one element); `height` bounds the picture (560 px by default). Write
`![what the picture shows](../shots/<id>.light.webp)` as a paragraph of its own, run `make docs-shots GREP=<id>` (the profile, the
seed, about 3 s a shot) and commit the three files. A picture is at most 64 KiB, all together at most 6 MiB, the formats' setup shots
not counted.

The pictures are lossless WebP and nothing else
([Q-UI-2548](../spec/api-and-ui.md#q-ui-2548--the-manuals-pictures-are-lossless-webp-encoded-by-playwrights-libwebp)): `make docs-shots`
encodes each capture's pixels with the libwebp that the pinned Playwright carries ([webp.ts](../../web/e2e/renders/webp.ts)), the same
bytes on macOS and Linux. The docs test refuses any other file under `shots/`, a PNG among them, and names it. A PNG another branch
still brings is taken again with `make docs-shots GREP=<id>`, and its page names the `.webp`.

The renders compare only the `.aria`, never the bytes: an unchanged shot's picture differs from run to run by what the snapshot masks
as much as a real change does, so a change of colour or spacing alone is caught by no check
([Q-ARCH-1506](../spec/architecture.md#q-arch-1506--a-docs-shots-picture-is-not-compared-its-snapshot-stays-the-check),
[H-4681](../spec/api-and-ui.md#h-4681--a-docs-shots-picture-can-change-while-its-snapshot-stays-the-same)): a change of a style or a
shared component takes the shots it reaches again. A change of a screen that
moves its region's text or structure fails the leg of `ui-layout` that renders it ("docs shot `<id>` is stale", with the first line
that differs): take the shot again in the same change. A rendering of the shot's screen and kind that never shows its state at
1,024 px fails as well (Q-UI-2128), so a walk names the screen as it opens `''`. A change of `_tokens.scss` takes them all again
(`make docs-shots`). What honestly changes from run to run is masked in the snapshot (`ariaOf`: times in every form a reader can choose and
ages, a day beside a clock time one `<time>` so a shot does not change with the hour it is taken at, IDs, digests, which
have a letter among their hex digits, unlike a size in bytes, token hints, the instance's ports; with `maskNumbers` every number, with a shot's own
`masks` what the seed or earlier passes decide: the count of repositories, a project's or a remote's stored size; and `comparable` leaves a finding's "EPSS n%" out of the comparison, because findings of one severity stand in the order their scans wrote
them, another on each machine, and only the advisories with a CVE have a probability, and the time of a dependency's check beside "Connected" on the dashboard,
because a replica reports none for Valkey after one failed probe, and the quotes the snapshot sets around a count below 1,000); what a shot shows must not depend on
the screens rendered before it, on the instance's scanners (a quader that runs them is refused,
[Q-UI-2570](../spec/api-and-ui.md#q-ui-2570--the-renders-and-the-docs-shots-are-of-a-quader-without-scanners-one-with-them-is-refused))
or on the instance's age, so a state it needs is the seed's own, written by the global setup (the
backup runs of `backups.ts`, for example) and written again when a reused instance drifted from it (the cleanup rules of
`cleanup.ts`, Q-UI-2129), never left by another screen's walk. Nor may it depend on the run's pace:
the snapshot is read once the screen stands still (`settle`: the app's first navigation ended, no call open), and a region that shows
late is settled again before it is read, since a region stands before its own reads answer (the token page without its table).

## The generated reference

The section **Reference** ([Q-UI-1681](../spec/api-and-ui.md#q-ui-1681--the-reference-is-generated-from-the-codes-sources)) is written by
`go generate ./internal/manual` ([refdocs](../../internal/tools/refdocs/main.go), a developer tool, never in the binary) and committed;
never edit its pages. A change of a source changes its page in the same commit, and `make generate-check` fails on a page that does not
match.

| Page | Source | One row per |
|---|---|---|
| `configuration.md` | `internal/config/schema.json`, `bastion.schema.json` | key: type with its bounds, default, variable, `doc` tag; a closed group per top-level key |
| `helm-values.md` | `values.yaml` of both charts | value: default as YAML, its line and head comment; a group per banner `# ── Title ──`, commented-out blocks as examples (the entries commented out below an empty list or map are that value's example) |
| `api.md` | `api/openapi.yaml` | operation: method and path, summary, `x-quader-permission` in words; a group per tag |
| `error-codes.md` | `errs.Codes()` | code: title, meaning; a group per status |
| `audit-events.md` | `audit.Types()` | stored event type: how it is recorded, the members of its details; a group per category |
| `formats.md` | the registered formats (`formats.List()`, their descriptors and `formats.CapabilitiesOf`), the UI's `UPLOAD_FORMATS` | format a person can create: what works with it, in the screens' words, four tables ([Q-UI-2430](../spec/api-and-ui.md#q-ui-2430--the-manual-says-what-works-with-which-format-generated-from-the-formats-code)) |

The same run writes [format-capabilities.md](format-capabilities.md), one row per registered format and a column per capability, for a
contributor ([Q-ARCH-1405](../spec/architecture.md#q-arch-1405--what-each-format-can-do-is-a-generated-page)). `TestR_ARCH_008_EveryCapabilityIsShownOrLeftOutByName`
fails on a field of `formats.Capabilities`, `formats.RemoteCaps`, `catalog.Facts` or `formats.Descriptor` that the generator neither
reads nor names in `notShown` with its reason ([formats_test.go](../../internal/tools/refdocs/formats_test.go)), so a new capability gets
its column or a stated reason in the change that adds it.

A bracket that holds only identifiers or page names of the specification (`(R-ANS-009)`, `(storage.md R-STOR-027)`) is left out of a
cell; an identifier in running text stays, so write a source's text for its reader. A new form of `x-quader-permission`, a new audit
mode or category, or an operation with a tag the document does not list stops the generator until `refdocs` describes it.

## Add a page

1. Write `docs/manual/<section>/<page>.md` by the rules above.
2. Add `{ id: <page>, kind: <concept|task|format|runbook|reference> }` to its section in `nav.yaml`, at its place in the reading order.
3. Run `go generate ./internal/manual` (the typed page list); if a screen should open the page, add its route prefix to
   `HELP_TOPICS`, and link a heading from a screen with `docHref('<section>/<page>', '<slug>')`. A format's page is the topic of its
   guide `/guides/<id>`, which `TestR_UI_050_EveryFormatsGuideOpensItsPage` asks of every format a person can create.
4. Run `go test ./internal/manual/ ./internal/docserver/`, `make web-lint`, and the white-label scan of the page.
5. Look at the page: `make ui-dev` serves it at `https://localhost:<web port>/docs/` (the backend builds the styles with
   `build-embed.mjs docs`).

## Tests

| Test | Tier, time | What it pins |
|---|---|---|
| `TestR_API_054_TheSiteLoads` | unit, the embedded docs, ~0.1 s | every page of `nav.yaml` loads and lays out; home, indexes, 404, sign-in |
| `TestR_API_054_NavCoversEveryFileOnce`, `…_LinksAndAnchorsResolve`, `…_DefectsAreRefused` | unit, `fstest.MapFS`, ms | the tree against the files; links and slugs; every refused defect |
| `TestR_UI_050_PageLayout` | unit, ms | one `h1`, breadcrumbs, `aria-current`, TOC twice, neighbours, availability box, alerts, code, tables, `<details>`, no style attribute |
| `TestR_UI_276_IllustrationsAreShown`, `…_IllustrationDefectsAreRefused`, `…_TheShotsTogetherStayWithinTheirBound`, `…_TheManualsDrawingsAreCurrent` | unit, `fstest.MapFS` and the embedded docs, ms | drawings inlined with the nonce slot, pictures under hashed names, 20 defects (a lossy picture, a PNG in the folder or on a page among them), the bounds, Mermaid's pin |
| `R-UI-276 a docs picture is a lossless WebP …` of [docs-shots-mask.spec.ts](../../web/e2e/renders/docs-shots-mask.spec.ts) | `make ui-layout-test`, Chromium, ~0.1 s | the encoder of `make docs-shots` writes a lossless WebP with the capture's pixels, smaller than Chromium's |
| `TestR_UI_276_PageRules`, `…_TheManualKeepsThePageRules` | unit, ms | each rule on a page of its own; every rewritten page |
| `TestR_UI_276_TheDiagramsCarryTheResponsesNonce` | handler in process, ms | each diagram's `<style>` gets the response's nonce; a picture served as immutable and published to the store |
| `TestR_API_054_DocsGate`, `…_ETagAndCSP`, `…_VersionFollowsItsGate`, `…_UnknownPageIsTheLayout404`, `…_TheSiteIsRenderedByTheFirstRequest`, `TestR_HA_020_TheDocsFilesOfTheOtherRelease` | handler in process behind the client chain, ms | gate, headers, version variant, 404 and 503, lazy render, the shared store |
| `TestR_AUTH_001_SessionRules` (the `/docs` case) | unit, ms | the session cookie is a credential on `/docs` for GET and HEAD only |
| [docs.spec.ts](../../web/src/docs/docs.spec.ts) | vitest, jsdom, ms | the drawer, the scroll-spy, the scheme, the copy button |
| `TestR_UI_050_TheSearchIndex`, `TestR_UI_217_TheSearchSpinnerIsTheMark` | unit, `fstest.MapFS` of three pages, ms | the entries, anchors and text; the hashed name; the field in every document but sign-in; the spinner's stones |
| `TestR_UI_050_TheSearchIndexIsServedBehindThePagesGate` | handler in process, ms | gate, gzip, caching, the other release's index from the store |
| `TestKeeperAdd` of `internal/webui/shared`; the search index case of `TestR_HA_020_SharedUIAssets` | unit, ms; integration, the stack, ~1 s | an added file joins the build and asks for a publish; a rendered site's index is in the store |
| [search.spec.ts](../../web/src/docs/search.spec.ts) | vitest, jsdom, ms | ranking, eight results, snippet, spinner, a failed load, the keys, "No results" |
| `app.spec.ts`, `help-topics` lookups in the feature specs | vitest | the Documentation link's address per screen, `target="_blank"` |
| Renders `docs-home`, `docs-page`, `docs-section`, `docs-not-found`, `docs-illustrated`, `docs-reference`, `docs-search` | `make ui-renders GREP=docs`, 54 pictures | the six documents, both schemes, three widths; the pilot page's lightbox; a reference group open with its wide table; the search's results |
| `staleDocsShots` in every English leg of `ui-layout` | the renders, ms per shot | a shot's region whose snapshot differs from its `.aria`; the German pass compares none |
| `docs-shots.spec.ts` with `UI_DOCS_SHOTS=check` in `make ui-renders GREP=…` ([web-ui.md](web-ui.md#which-screens-a-landing-renders)) | the profile, about 1.8 s a shot | the same comparison for every shot the change reaches, whatever screens the grep names |
| `TestR_ARCH_039_TheExportOfAThreePageSite`, `…_TheReleasesDocumentationExports`, `…_TheHandlersAnswers`, `…_TheRequestLogKeepsNoClientAddress` (`internal/docsite`) | unit, `fstest.MapFS` of three pages and the embedded docs, ~0.9 s | the public export for `/` and `/handbook/`, every link resolving, no part of an installation, legal pages only with texts; headers, nonce, 404, ETag, gzip, no cookie; a log line without the client |
| `TestR_ARCH_039_TheServerStartsOnATemporaryCertificate`, `…_TheFlagsRequireTLSUnlessAPlainRunIsAsked` (`cmd/quader-docs`) | in process, a temporary CA, ~1.8 s | the site, the imprint and the probes over TLS, a renewed certificate without a restart, TLS 1.1 refused, no client address in the log |
| `TestR_ARCH_039_TheDocsChart…`, `TestR_ARCH_039_TheReleaseBuildsThePublicDocumentation` (`test/chart`, `make chart-test`) | helm template, ~0.5 s | the chart's pods, TLS, policy, legal ConfigMap and refusals; the release's image and chart steps |
| `TestR_UI_050_TheConfigurationReference`, `…HelmValues…`, `…API…`, `…ErrorCodes…`, `…AuditEvents…`, `…ReferencesToTheSpecificationAreLeftOut` (`internal/tools/refdocs`) | unit, a fixture each, rendered by `manual.Load`, ms | each generator's rows, groups and escapes; the forms it refuses |
| `TestR_UI_050_TheReferenceNamesEverythingOfItsSources` | unit, the real sources, ~0.1 s | every key, value, operation, code and stored event type is on its committed page |

A page or heading a screen links to that is renamed fails `tsc` through the generated types; `make generate-check` fails on a stale
`docs-pages.generated.ts` or a stale page of the reference.

## At a Bastion

A Bastion serves no documentation. Its application binds `DOCS_SERVED` ([help-topics.ts](../../web/src/app/core/help-topics.ts)) to
false, and a view it shares links no page there: an Ansible role's line keeps its sentence without "How to publish a role".
