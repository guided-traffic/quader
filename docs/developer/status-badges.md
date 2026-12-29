# Status badges

A public package's state as a picture another site embeds ([api-and-ui.md](../spec/api-and-ui.md) R-API-087,
[vulnerability-scanning.md](../spec/vulnerability-scanning.md) R-VULN-055, [malware-scanning.md](../spec/malware-scanning.md) R-MAL-043,
[signatures.md](../spec/signatures.md) R-SIG-079; the security view on [status-badges.md](../security/status-badges.md)): the renderer,
the main installation's address, a Bastion's, and the panel **Badge** that offers the snippet.

What to have in your head first: a picture is a function of a `statusbadge.State` and nothing else, so it is rendered once per state and
kept; the address answers every caller as the anonymous one; a request reads nothing in the steady state.

```mermaid
flowchart LR
  subgraph web[web workspace]
    fonts[Inter 700, material-icons] --> gen[status-badge-drawing.mjs]
    src[grade-shield.ts, _tokens.scss, mark-geometry.ts] --> gen
    spec[status-badge-looks.spec.ts] -. holds .-> looks
  end
  gen --> drawing[drawing.json]
  looks[looks.json] --> r[statusbadge.Render]
  drawing --> r
  verdana[verdana.json] --> r
  r --> store[(status_badge)]
  store --> cache[replica cache] --> api[GET /api/v1/…/badges/…]
  r --> keep[pictures by state] --> bastion[GET /ui/data/v1/…/badges/…]
  catalogue[(Bastion's catalogue)] --> bastion
```

## Files

| File | Responsibility |
|---|---|
| [internal/statusbadge/state.go](../../internal/statusbadge/state.go) | The states: `Vulnerabilities(Grade)`, `MalwareScan(Malware)`, `Signature(state, untrustedReason)`, `NotFound(check)`; the grade's words as `gradeText` says them |
| [internal/statusbadge/render.go](../../internal/statusbadge/render.go) | The picture of the approved sheet and the badge service's document; `Picture` with strong tags |
| [internal/statusbadge/jsnum.go](../../internal/statusbadge/jsnum.go) | The numbers and path data as opentype.js writes them, so the bytes are the approved sheet's |
| [internal/statusbadge/age.go](../../internal/statusbadge/age.go) | `AgeBySignatures`, the class by dates of a Bastion's pages, beside the renderer because a Bastion imports nothing of the main installation |
| [internal/statusbadge/looks.json](../../internal/statusbadge/looks.json) | The labels, the grade's words, every malware and signature state's words, glyph and tone; edited by hand, held to the web by tests, but for the malware scan's words, which keep the approved sheet's short ones beside the label that names the subject (the web's mark names it itself, Q-UI-1708) |
| [internal/statusbadge/drawing.json](../../internal/statusbadge/drawing.json) | Generated: the wall, the crest, its gradients and rim, the colours, the letters and the glyph outlines |
| [internal/statusbadge/verdana.json](../../internal/statusbadge/verdana.json) | Generated once with `--verdana <Verdana.ttf>`: the advance widths of the badge's characters |
| [internal/statusbadge/store/store.go](../../internal/statusbadge/store/store.go) | The table `status_badge` (00170, 00354, 00364, 00391): one row per address and endpoint, its three pictures and the fingerprint of its states, keyed by the repository, the endpoint ([Q-API-20900](../spec/api-and-ui.md#q-api-20900--a-kept-badge-belongs-to-the-endpoint-it-was-asked-on)), the SHA-256 of the subject, which the statements compute, and the version ([Q-API-650](../spec/api-and-ui.md#q-api-650--a-badges-row-is-keyed-by-the-hash-of-its-subject)). Its rows go with their repository (the key cascades), and the purge of a retired repository of the project `upstream` deletes them with the content (00171, R-REPO-067) |
| [internal/api/v1/status_badges_api.go](../../internal/api/v1/status_badges_api.go) | The address: the decision in memory, the cache, the kept refusals (by the address's hash, `refusalKey`), the row, the first request's live read (no row in read-only maintenance); the job's live read (`WithBadgeSink`); the version answer's member `badge`, the same decision for the anonymous caller (`addBadges`) |
| [internal/statusbadge/answer.go](../../internal/statusbadge/answer.go) | How long an answer is fresh at both doors (`CacheControl`, `NotFoundFor`) |
| [internal/bastion/gui/badges.go](../../internal/bastion/gui/badges.go) | A Bastion's address: the states from the catalogue's index entry, a version's documents or a file's description, kept until the next round; the stale replica's withheld green (`badgeVouched`) |
| [internal/app/wire_status_badges.go](../../internal/app/wire_status_badges.go) | The area: the store, the caches `status_badge` and `status_badge_refusal` where the API is served, the job `status-badges` and its trigger where jobs are claimed; the job's readers, one per configured endpoint that serves `api` (`badgeReaders`) |
| [web/scripts/status-badge-drawing.mjs](../../web/scripts/status-badge-drawing.mjs) | The drawing's generator |
| [web/src/app/views/packages/status-badges.ts](../../web/src/app/views/packages/status-badges.ts) | The snippet: the address at either door, the page it links to, the Markdown and the HTML, the hosts it may name (`badgeHosts`: the Bastions whose web interface is on, else this installation) |
| [web/src/app/views/packages/status-badge-menu.ts](../../web/src/app/views/packages/status-badge-menu.ts) | The panel **Badge** in a package's and a version's head, hung from its button with the commands' placement (`placePanel` of client-command-menu.ts); present only for a repository the version's answer marks `badge` (a Bastion: every one it shows); the chosen repository's hosts are read when the panel opens (`RepositoryDestinationReads`) |

## The drawing and where it comes from

`make generate` runs the generator after `go generate` when `web/node_modules` is installed, and `make generate-check` holds the output
fresh (CI: the job `web`, [generated files](build-and-test.md#generated-files)). `TestR_VULN_055_EveryGlyphOfTheTableIsDrawn` also holds the
drawing to the glyphs looks.json names and to the font versions `web/package-lock.json` pins, so a font that moved fails the unit tests.

| Data | Source | Licence |
|---|---|---|
| The letters S, A to E and N/A | `@fontsource/inter` `inter-latin-700-normal.woff`, the static Inter of the UI's variable font | SIL Open Font License 1.1; its notice travels in the build's `3rdpartylicenses.txt` (Q-UI-144) |
| The nine glyphs | `material-icons` `material-icons.woff`, by the ligature the UI writes (`verified_user`, …) | Apache-2.0; its licence travels in the same notices (`build-embed.mjs`) |
| The words' widths | Verdana 11 px, from a font file outside the workspace (macOS ships it); no glyph of it is kept, only advance widths | widths are metrics, no font software |
| The crest, gradients, rim, letter size and place | `grade-shield.ts` | the product's |
| The colours | `_tokens.scss`: the mark's stones, the status tones, the grades | the product's |
| The wall | `mark-geometry.ts`, generated by `brand-logo.mjs` | the product's |

"Signed · signer blocked" and "Signed · expired" came after the owner's sheet (Q-SIG-8370): its picture of "Signed · signer not trusted" with
other words, added to the test's sheet from the renderer.

The renderer places a glyph with opentype.js's arithmetic (`Glyph.getPath` then `toPathData(2)`), so the pictures are the owner's approved
sheet byte for byte (`TestR_VULN_055_ThePicturesAreTheApprovedSheets`, testdata/approved-sheet.json). A changed word or glyph in the web
fails `status-badge-looks.spec.ts` (Vitest) or `TestR_VULN_055_EveryWordIsTheApplications` (Go, against `web/src/locale/messages.xlf`)
until looks.json follows.

## Adding a state or a check

1. Add the state's row to looks.json with the web's word, glyph and tone; a new glyph needs `make generate` to draw it.
2. Map the member to the row in [state.go](../../internal/statusbadge/state.go).
3. Add the case to `status-badge-looks.spec.ts` and the word to `TestR_VULN_055_EveryWordIsTheApplications`.
4. A new check also needs its label in looks.json, `Check.Valid`, the address's enum in `api/openapi.yaml` and the live read in
   `liveStates`.

## Tests and their cost

| Test | Tier | Time | Data |
|---|---|---|---|
| `internal/statusbadge` (the sheet, XML and words, widths, symbol height, words and glyphs against the web, the class by dates) | unit | under a second | the sheet's 23 pictures, the two case tables |
| `internal/api/v1` `TestR_API_087_…` (refusals, headers, reads, names, formats, kept refusals and their bound, an address of 60 KiB, a padded query, maintenance, the version's member `badge`) | unit | about 0.1 s | the renderer's pictures |
| `internal/bastion/gui` `TestR_API_087_…` (a Bastion's pictures from the catalogue, a pinned version and a file, refusals, stale, the class `gui`) | unit | milliseconds | the reader in memory, documents of a few hundred bytes |
| `internal/auth` `TestR_AUTH_037_AnonymousAccess/R-API-087…`, `internal/app` `TestR_API_087_TheJobWritesOnlyWhatMoved`, `TestR_BAS_105_AFindingChangeStartsTheBuilder` | unit | milliseconds | none |
| `status-badge-looks.spec.ts`, `malware-age.spec.ts` | Vitest | under a second | the tables |
| `status-badges.spec.ts`, `status-badge-menu.spec.ts` | Vitest | about 0.2 s | the fakes' repositories |
| `querybudget` `TestR_API_087_AKeptBadgeCostsNoStatementAndAfterAChangeOneRow` | integration | about 5 s | one npm package, one file of five bytes at a path of 2,048 bytes, two rows of the longest subject |
| `endpoints` `TestR_API_087_ABadgeIsReadOnTheEndpointItNames` (two endpoints, one of them without the newest version: the pictures, the refusals, the job's rewrite and its deletion) | integration | about 6 s | three npm packages of about 150 bytes |
| `bastion` `TestR_BAS_109_…`, one badge in its malware mark | integration | about 0.1 s | the walk's package |

A request served from a replica's memory measured 21 µs, 22 KB and 116 allocations in the unit fixture (a ping 3.7 µs, 41 allocations);
the first request of an address 29 statements (npm), of a generic file 5, of a name that names nothing 5 (integration).
