# The documentation site

Status: implemented on 2026-11-28 (R-API-054, R-UI-050 of [api-and-ui.md](../spec/api-and-ui.md#r-api-054--the-documentation-is-served-under-docs),
[ADR-318](../decisions.md#adr-318--the-documentation-leaves-the-application)). Every installation serves its documentation under `/docs/`;
since 2026-11-29 every release also publishes it as a public site of its own ([below](#the-public-site-of-a-release), R-ARCH-039).
This page says what both expose, to whom, and what a page may run in the browser.

It describes [internal/docserver](../../internal/docserver/docserver.go), [internal/manual](../../internal/manual/manual.go), the composition
root's [wire_docs.go](../../internal/app/wire_docs.go) and the session path rule of the authentication stage
([stage.go](../../internal/auth/stage.go), `sessionAllowed`).

## What `/docs` exposes

| Path | Who reads it | What it holds |
|---|---|---|
| `/docs/`, `/docs/<section>/`, `/docs/<section>/<page>` | a caller with a credential; an anonymous one while the endpoint shows public content (R-AUTH-037) | the binary's own pages, the same for every reader |
| the same, any other caller | everyone | the sign-in page (`401`): the header, a title and a link to `/ui/`; no navigation, no page title; for the cookie of an ended session the title says the session has ended |
| `/docs/_/<file>` | everyone | the site's stylesheet, script, fonts and their notices, and the screenshots' pictures (`shots/<id>.<scheme>-<hash>.webp`): the binary's own files, no secret; served with `nosniff` and no Content-Security-Policy ([H-2472](#h-2472--the-files-below-docs_-carry-no-content-security-policy)) |
| `/docs/_/search-<hash>.json` | as the pages; any other caller gets `401` without a body | the search index: the pages' text, so it stands behind their gate and is cached `private` |

The text is the binary's own, rendered from `docs/manual` at the first request; no request, setting or database row changes it, and no
page names an installation's address, user or setting. The section Reference is generated from the version's sources (the configuration
schema, the charts' `values.yaml`, the OpenAPI document, the problem catalog, the audit registry): it shows built-in defaults and names,
never the configuration an installation runs with. The gate is that of the management API's public reads (Q-UI-1676), so `/docs`
tells an anonymous caller nothing that `publicContent: false` hides elsewhere. `/docs` belongs to the family `ui`: an endpoint whose surface
leaves `ui` out answers it like any unknown path (R-EP-005).

```text
browser ──GET /docs/…──► stage ── session cookie (GET, HEAD), token, or anonymous ──► docserver
           │                                                                            │ anonymous and no public content → 401 sign-in page
           │                                                                            │ otherwise → the page, version and theme filled in
           ├── refused (an ended session, a rejected token) ──► docserver.WriteError → 401 sign-in page, the files below /docs/_/ served
           └── another error (rate limit, overload) ──► docserver.WriteError → error page for a browser, problem body otherwise
```

## The session cookie on `/docs`

The session cookie is a credential on `/docs` for `GET` and `HEAD` (R-AUTH-001 item 3), as on `/api/<format>`. A page is read-only and
changes nothing, so no CSRF check is needed; the cookie extends the session's idle deadline as any read of the UI does. A cookie of an ended
session is refused with the stage's `401 session_expired`, as on every route but `whoami`; the site renders that refusal as its page "Your
session has ended" (`WriteError`, the error shape of `/docs/`), never as a problem body, and serves the files that page loads. It does
not turn the refused request into an anonymous one: the refusal stands, only its form is the site's. On another method the cookie is
ignored and the handler answers `405`.

Another error is a page for a browser whose `Accept` prefers HTML (Q-UI-1878): it shows what the problem body would have said, the
title, the sentence (for an internal error only the generic one, never the cause) and the request ID, and no navigation, search or
version, so it tells a refused or throttled caller nothing the gate hides. It carries the site's CSP with a fresh nonce and
`Cache-Control: no-store`, so no cache keeps a page with one request's ID.

## The version and the theme

- **Version.** The header names the binary's version where `GET /api/v1/system/version` would answer the caller: a caller with a
  credential, or anyone with `system.public_version`. An anonymous reader of a public installation without that switch sees no version
  label, but the pages still tell one release from another
  ([H-2458](#h-2458--the-pages-tell-one-release-from-another-without-the-version-switch)).
- **Theme.** The root element carries the theme stored in the signed-in user's preferences (`light`, `dark` or nothing), read with a 2 s
  bound; a failed read gives the browser's scheme. It is the caller's own preference and is written into the caller's own answer only.

Both are part of the entity tag, so a cached answer of one variant is never revalidated as another; the answers are `private, no-cache`.

## What a page may run

Each document carries its own Content-Security-Policy with a fresh nonce:

```text
default-src 'self'; script-src 'self'; style-src 'self' 'nonce-…'; img-src 'self' data:; font-src 'self'; connect-src 'self';
object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; require-trusted-types-for 'script'; trusted-types 'none'
```

- The document names its nonce in `<meta name="csp-nonce">`, and every diagram's one `<style>` carries it (R-UI-276): the server
  writes the response's nonce into each slot the layout and the diagrams hold, and a page's text that holds the slot's name stops the
  render, so no text of a page gets the nonce. A `304` carries no CSP, so the browser keeps the stored policy with the stored document
  and its nonce.
- No inline script and no style attribute: the renderer writes a table's alignment as an attribute, and a test refuses a style attribute
  in a document.
- `trusted-types 'none'`: the site's script creates no policy; it builds its elements with `createElement` and `textContent`, so no
  string reaches an HTML sink.
- The pages are trusted text: raw HTML other than `<details>` and `<summary>`, and every image that is not a screenshot of
  `docs/manual/shots`, stop the render, which the unit test holds, so an untrusted string never reaches a page.
- A diagram is an SVG that `make docs-diagrams` draws from the page's own Mermaid block and that is inlined as it is committed. The
  render refuses a drawing with a script, a foreign object or a style attribute, or one whose id is not its block's hash; its colours
  are CSS custom properties, and its scripts never run (Mermaid draws at writing time, the site loads no Mermaid).
- `frame-ancestors 'none'`: no other site frames a page.

## Its files in a rolling upgrade

The replicas publish the site's hashed files to the UI's shared asset store under the directory `docs`, beside the UI's locales, and a
replica serves a hashed name its build lacks from there (R-HA-020): the store, its digest check and its retention are those of
[ui-asset-store.md](ui-asset-store.md). The search index joins them once the replica's site is rendered; read from the store, it stands
behind the same gate as the replica's own.

## The public site of a release

Every release publishes its documentation as the image `guidedtraffic/quader-docs` and the chart `quader-docs`, which the operator of the
public site runs on a host of its own (R-ARCH-039 of [architecture.md](../spec/architecture.md#r-arch-039--each-release-publishes-its-documentation-as-a-container-of-its-own)).
It is internet-facing, so its footprint is the smallest that serves text: [cmd/quader-docs](../../cmd/quader-docs/main.go) and
[internal/docsite](../../internal/docsite/docsite.go).

```text
reader ──HTTPS (the edge's public certificate)──► Ingress / Gateway ──TLS (cert-manager pair, verified by name)──► quader-docs :8443
                                                                                     kubelet ──TLS──► :8081 /healthz /readyz
```

| What | How it is held |
|---|---|
| What it exposes | The release's pages, the search index, the styles, script, fonts, diagrams and screenshots, `sitemap.xml`, `robots.txt`, `llms.txt` (the pages' list for language models, with the MCP endpoint's address where `mcp.service` routes one), a 404 page, and the operator's `/imprint` and `/privacy`: text that is public anyway, no gate. No page names an installation, a user or a setting; the generated reference shows built-in defaults only |
| What it holds | The binary's embedded pages, rendered once at start, and its TLS key. No session, no database, no other secret; it writes nothing (read-only root, no writable volume) and dials nothing |
| What it may link | Only the site, its renderer, the README sanitizer, the TLS reloader and the version of this module; never the product's configuration, listeners, stores or outbound client (`CheckDocsSiteImports`, [internal/archtest](../../internal/archtest/docsite.go)) |
| Headers | A document: the CSP above as a header with a fresh nonce per response, `frame-ancestors 'none'` included. Any other answer: `default-src 'none'; frame-ancestors 'none'; sandbox`. Every answer: `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: same-origin`, `Cross-Origin-Opener-Policy` and `Cross-Origin-Resource-Policy: same-origin`; `GET` and `HEAD` only |
| What it keeps of a reader | Nothing: no cookie, no third-party request (an image in a legal text becomes a link), and a log line of method, path without query, status, duration and bytes; no address, forwarded header, agent or referrer, and net/http's own lines lose the peer's address (`TestR_ARCH_039_TheRequestLogKeepsNoClientAddress`) |
| The legal texts | The operator's Markdown from the chart's values, rendered under the README sanitizer of R-UI-225 (no raw HTML the policy refuses, no external image) |
| TLS | Both listeners serve the mounted pair, reloaded by content every 10 s (R-ARCH-035); TLS 1.2 at least; plain HTTP only with `--plain-http`. The pod admits the site's port from the edge's pods and the ops port from the probe peers only; ingress rules only (ADR-154) |

## What this does not cover

- The public site's transport policy is the edge's: the redirect from HTTP to HTTPS and `Strict-Transport-Security` are set by the
  Ingress or Gateway (HAProxy Ingress does both by default), not by `quader-docs`, which sees only TLS from the edge.
- The public site has no request limit of its own: a flood costs the pods' CPU and nothing else, since every answer is held in memory; an
  edge limit (HAProxy Ingress's `limit-rps` in `ingress.annotations`) bounds it where wanted.
- What a legal text says is the operator's; the site only renders it safely.
- [H-543](ui-asset-store.md#h-543--a-writer-of-the-database-can-make-every-ui-replica-serve-a-script-of-its-choosing): a writer of the
  database can make the replicas serve a script of its choosing under a hashed name below `/docs/_/` too.
- [H-544](ui-asset-store.md#h-544--a-request-for-a-name-the-store-holds-costs-an-object-read-once-per-replica-and-ui-has-no-request-limit): a hashed
  name below `/docs/_/` costs at most one read of the list of names a second, a published one an object read per replica, and `/docs` has no request limit of Quader's either.
- [H-545](ui-asset-store.md#h-545--the-files-of-a-release-stay-servable-for-a-week-after-its-last-replica-stopped): the docs' files of a
  release stay servable for a week after its last replica stopped.

### H-2458 · The pages tell one release from another without the version switch

Live where anonymous readers may read `/docs` (`publicContent: true`) and `system.public_version` is off: the reference's operations, keys
and error codes differ between releases, as `/api/v1/openapi.json` does without sign-in. The switch hides the version label only. Closing it
would put both behind a credential on such an installation.

### H-2472 · The files below `/docs/_/` carry no Content-Security-Policy

Stage: `serveFile` of [docserver.go](../../internal/docserver/docserver.go). Subject: the browsers of an installation's readers. Live, with
nothing to exploit today: the files are the build's styles, script, fonts and pictures (diagrams are inlined), and a file from the shared
store is held to its digest. A file is served with its type and `nosniff`, while the public site gives every answer that is no document
`default-src 'none'; frame-ancestors 'none'; sandbox` ([handler.go](../../internal/docsite/handler.go)). What makes it real: a file of an
attacker's choosing under a hashed name, which a writer of the database can place
([H-543](ui-asset-store.md#h-543--a-writer-of-the-database-can-make-every-ui-replica-serve-a-script-of-its-choosing)); an SVG or an HTML
file opened at its own address then runs on the installation's origin without the policy the public site would give it.
