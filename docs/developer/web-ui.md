# Web UI: workspace, build and serving

The UI is an Angular 22 workspace in [web/](../../web/) and a small Go package,
[internal/webui/](../../internal/webui/), that serves the build under `/ui/{locale}/`; [internal/webui/dist](../../internal/webui/dist/embed.go) embeds it.
Requirements: [R-ARCH-004](../spec/architecture.md), [R-UI-001](../spec/api-and-ui.md),
[R-UI-045](../spec/api-and-ui.md), [R-UI-046](../spec/api-and-ui.md),
[R-UI-047](../spec/api-and-ui.md).

The shell (skip link, top bar with the mark, the search field of R-UI-095, the Admin button, the Documentation link, the theme button and the user menu, a sidebar per area
pinned from 1024 CSS px with folding groups, collapsible, and a drawer below, the content panel with the breadcrumb bar, banner area, notice regions, router outlet; see
[Shell, design tokens and the list components](#shell-design-tokens-and-the-list-components)), the HTTP layer, the session handling and every
cross-cutting UI mechanism are in place, so the screens are content. Built: sign-in, signed out, the system status
screen with its jobs screen, the repository list, the format chooser, the creation form and the settings page with the format settings rendered from the format's schema (see
[The repository settings form](#the-repository-settings-form-rendered-from-the-formats-schema)), the files of a repository on its page, the endpoint screens with the exposure rule editor and
the audit log (see [Screens of the catalog area](#screens-of-the-catalog-area)), and the package screens: the list, the page of a package and the page of a version with the install panel (see [Package screens and client setup](#package-screens-and-client-setup)), and the page **Set up client** of a repository with its guide and the guides area (see [Set up client and the guides](#set-up-client-and-the-guides)), the documentation site the app links in a tab of its own (see [manual.md](manual.md)), the Bastions screen (see [The Bastions screen](#the-bastions-screen)), and the vulnerability screens with the package page's tab (see [The vulnerability screens](#the-vulnerability-screens)); the other routed screens are built too, and no route
leads to the placeholder screen any more. Requirements: [R-UI-002 to R-UI-005](../spec/api-and-ui.md),
[R-UI-010, R-UI-011](../spec/api-and-ui.md), [R-UI-020, R-UI-021](../spec/api-and-ui.md), [R-UI-037, R-UI-038](../spec/api-and-ui.md),
[R-UI-042 to R-UI-047](../spec/api-and-ui.md), [R-EP-017](../spec/endpoints.md); decisions Q-UI-10 to Q-UI-19 and Q-UI-68 (shell and list layout) on the same page.

## Workspace layout

| Path | Responsibility |
|---|---|
| [web/package.json](../../web/package.json), `package-lock.json` | Exact versions (no `^`/`~`), committed lockfile. `overrides` lets openapi-typescript 7 (peer `typescript ^5`) install next to TypeScript 6, which Angular 22 uses |
| [web/.nvmrc](../../web/.nvmrc) | The one Node.js version for local runs and CI. Angular 22.3 requires `^22.22.3 \|\| ^24.15.0 \|\| >=26.0.0` (`engines` in package.json) |
| [web/angular.json](../../web/angular.json) | Locales (`en` source, `de`), `baseHref: /ui/`, `localize: true`, `i18nMissingTranslation: error`, bundle budgets, the Vitest unit-test builder |
| [web/tsconfig.json](../../web/tsconfig.json) | `strict`, `noUncheckedIndexedAccess`, `strictTemplates`, extended diagnostics as errors |
| [web/src/index.html](../../web/src/index.html) | Root element `<quader-root ngCspNonce="QUADER_CSP_NONCE">`; `internal/webui` replaces the literal on every response |
| [web/src/main.ts](../../web/src/main.ts) | `bootstrapApplication(App, appConfig)` |
| [web/src/locale/](../../web/src/locale/) | `messages.xlf` (extracted source), `messages.de.xlf`, [GLOSSARY.md](../../web/src/locale/GLOSSARY.md) |
| [web/src/styles/](../../web/src/styles/) | `_tokens.scss` (Quader custom properties: spacing, type, radii, elevation, the page palette, the navigation and search-field colours, light/dark), `_controls.scss` (Quader's own buttons, fields, checkboxes, tab strip and badges, Q-UI-126), `_dialog.scss` (the dialog panel and the drawer), `_icons.scss` (self-hosted icon font; the scheme switch of the format logos, Q-UI-226), `_shell.scss` (top bar, sidebar, rail, breadcrumbs, the frame of the screens without the shell; the link of a page, `page-link`, for the screens, that frame and every overlay, Q-UI-1212), `_search.scss` (the search field, its list and its sheet), `_list-screens.scss` (the head of a list and its chips, the drawer's filters, the icon-and-name cell, the project's mark, the data table, the stacked rows), `_catalog-screens.scss` (older shared classes, among them `.error-detail`, the wrapping server text under a job's error code or a source's error title), `main.scss` (the partials in order, the CDK's overlay structure, the body type, the page title, the focus ring of what is no control, and `legend` without the browser's padding, Q-UI-2605; [design-language.md](design-language.md)), `palette.spec.ts` (the contrast of the accent pairs, computed from `_tokens.scss`, which it imports as text through `stylesheet-text.d.ts`) |
| [web/src/app/app.ts](../../web/src/app/app.ts), `app.html` | Root standalone component: skip link, top bar (mark, the search field with its keys `/`, Ctrl+K and ⌘K, Admin button, Documentation link to the screen's page of the documentation site, in a new tab, the button **Downloads** of the downloads from upstreams (`<quader-upstream-downloads-button>`, R-UI-210), the light and dark toggle of the current view (`PreferencesStore.toggleScheme`, stores nothing), user menu with the avatar: **Settings**, guides, language, sign out), the sidebar of the current area from `core/navigation.ts` (the project's with its switcher, the start's, the user settings', or the admin's; collapsible, a drawer below 1024 CSS px), the content panel with breadcrumbs, banner, notices, outlet; screens with `data.bare` without any of it; opens the session dialogs, and the non-modal warning before the session ends (`<quader-session-expiry>` under `@defer`, planned by `core/session-expiry.ts`, R-UI-002) |
| [web/src/app/app.config.ts](../../web/src/app/app.config.ts) | Router (component input binding, `QuaderTitleStrategy`), `HttpClient` on fetch with the XSRF configuration of R-AUTH-012 and the three interceptors, `provideApiServices()`, global error listeners |
| [web/src/app/app.routes.ts](../../web/src/app/app.routes.ts) | `/login`, `/logged-out` and the legal pages `/legal/imprint`, `/legal/privacy` (`legalPageGuard`, the resolver `legalBare` of [core/legal-guard.ts](../../web/src/app/core/legal-guard.ts)) without `authGuard`; everything else under `authGuard`; one lazy `loadChildren` per area |
| [web/src/app/api/](../../web/src/app/api/) | `client.ts` (`ApiClient`), `problem.ts` (`Problem`, `ApiError`), `pagination.ts` (`collectAll`, `PagedList`), `types.ts` (helpers over the generated types), one `*-api.ts` per endpoint family (abstract service class, hand-typed DTO where the OpenAPI document lacks the operation, HTTP implementation), `providers.ts`, `testing/fakes.ts`. Catalog services typed from the generated schema: `repositories-api.ts` (repositories and the format catalog), `files-api.ts` (items, children, statistics, delete, upload and folder creation), `upload-transfer.ts` (the XHR client of Q-UI-16 that reports a transfer's progress, shared by the deploy dialog and Upload collection of R-ANS-061), `endpoints-api.ts` (endpoints, exposure rules, the dry run), `audit-api.ts`, `jobs-api.ts` (jobs and tasks); `csrf.ts` holds the CSRF cookie and header names; their fakes are in `testing/fakes-catalog.ts` and `provideFakeApis()` spreads them |
| `web/src/app/api/generated/` | `schema.d.ts` from openapi-typescript, committed, never edited |
| [web/src/app/core/](../../web/src/app/core/) | `session-store.ts`, `session-expiry.ts` (`SessionExpiry`: when the warning before the session's end stands; reads `whoami` again only while the tab is seen, and at a returning person's first act, Q-UI-2104), `person-activity.ts` (`PersonActivity`: whether a person used the tab within the last 60 s), `page-visibility.ts` (`PageVisibility`: whether the window is seen, as a signal, for a poll that serves only the eye), `authz-epoch.ts`, `auth-guard.ts`, `navigation.ts` (areas, their titled blocks, groups, icons, capabilities, the area of a route), `nav-state.ts` (collapsed, folded and opened groups per principal; which group the viewer moved, so that it slides, Q-UI-8322), `disclosure-memory.ts` (the **Details** sections a viewer left open, per principal, screen and section, Q-UI-967), `format-names.ts` (`formatName`: a format's name for a header, read once per page load, R-UI-006; `formatDisplayName` and `withFormatWords`: `generic` and `clamav` in the UI's words and the presets by their well-known repository's, applied where the formats are read, R-UI-272; `newRepositoryHeading`, `newSetHeading`, `formatSettingsHeading`, `formatRepositoriesHeading` and the namespace page's `namespaceDescription` and `namespacePublishingIntro`: the titles and sentences that name a format, in German after the noun for a name of several words (Q-UI-2565, Q-UI-2579), each format's tested in English and German by `format-titles.spec.ts` over `format-names.fixture.ts`, which `go test ./internal/formats/all/ -run TestR_UI_272_EveryFormat -update-format-names` writes from the server's formats, Q-UI-2573), `recent-repositories.ts` (the side bar's **Recently opened**, confirmed once per session), `breadcrumbs.ts`, `preferences-store.ts` (the preferences, the mode as `data-scheme`), `theme-store.ts` (`ThemeStore`: the theme in force as `data-theme`, the reader's or the installation's, R-UI-293; the themes themselves are `shared/theme.ts`, which the Bastion reads too), `project-context.ts` (the project of the URL, the projects of the caller with `upstream` first, the recent ones), `upstream-project.ts` (the key of the built-in project `upstream`, `upstreamFirst`, `isSystemRepository`, `isSystemRepositoryName` (the same test on a qualified name) and `systemRepositoryNames` (`scanner-trivy`, `clamav`), `systemBadge` (the word **System** of a system repository among others, Q-UI-902) and `systemClientSentence` (why a file or a version of one has no download or command, Q-UI-899), `projectDescription` (the project's description as the UI's localized sentence), `repositoryDescription` and `wellKnownName` (a declared repository's name by its key in the UI's words, every key of `wellknown.Declared` in one table, R-UI-272), the one place that knows them, R-UI-190, R-UI-192, R-UI-193, Q-UI-837, Q-UI-895), `project-links.ts` (links to a repository and its files; `setupCommands` is `null` for a system repository, so every place that builds **Set up client** decides by its type, Q-UI-896), `notifier.ts`, `title-strategy.ts`, `focus-on-navigation.ts` (the focus to the new screen's `h1`, and left where it is by a navigation that changes only the query, such as a list's filter, R-UI-044), `menu-trigger-press.ts` (`provideMenuTriggerPress`, in both applications: a second click on a menu's button closes the menu in Safari too, Q-UI-2606), `shown-text.ts` (`provideShownText`, in both applications: every text Angular's renderer writes goes through `shownText`, R-UI-14180), `storage.ts` (the only user of browser storage), `browser-navigation.ts` (`safeReturnTo`), `layout.ts`, `banner-store.ts`, `legal-store.ts` (`LegalStore`: the imprint and the privacy notice of `GET /api/v1/legal` in the build's locale, read by the banner store's `refresh`, R-UI-226), `legal-guard.ts`; `http/interceptors.ts` and `http/problem-messages.ts` |
| [web/src/app/shared/](../../web/src/app/shared/) | `ErrorNotice` (`told`: the problem's members the screen shows itself beside the notice, and `report`, their text in **Copy report**; the preview's stages, R-UI-299), `Notices`, `SessionDialog`, `ConflictDialog` with `ConflictResolver` (a form passes how it names and shows its fields, `ConflictFields`, so the dialog shows the form's labels and values, Q-UI-1210), `ui/dialog.ts` (`QuaderDialog`, `DialogTitle`, `DialogClose`), `ui/checkbox.ts`, `ui/tabs.ts`, `ui/tooltip.ts` (Quader's own controls, see Controls below), `Banner`, `ScreenPlaceholder` and `placeholderRoute`; `access/` (building blocks of the identity and permission screens, see below); for the forms and lists of the catalog area: `PagedResource` (a "Load more" list as signals, with `start`, `more`, `reload`, `replace`, `remove`; used by every list screen) with `asApiError`, and `valueOf` (a resource's value without the throw of the error state), `merge-patch.ts` (RFC 7396 diff and apply), `field-errors.ts` (`ErrorSummary`, `fieldMessage`, `fieldErrorAt`, `problemsAt`), `unsaved-guard.ts`, `drafts.ts` (`DraftStore`: a draft across a re-authentication and the registry behind "Copy draft as JSON"), `ui/data-table.ts`, `ui/list-head.ts`, `ui/filter-panel.ts` and `ui/drawer.ts` (the list components, see below), `ui/project-mark.ts` (`<quader-project-mark>`, `<quader-project-level>` (a project's level in a list, the en dash for `upstream`, Q-UI-844), `letterOf`: a project's mark, R-UI-102; the built-in project `upstream` gets the class `upstream` and the icon font's `arrow_upward` drawn by `::before` in place of its letter, the mixin `project-arrow` of `_icons.scss`, Q-UI-837), `ui/project-link.ts` (`<quader-project-link>`, a row's project by the session's projects, a module of its own so the mark brings no session into the Bastion's bundle), `ui/switch.ts` (`<quader-switch>`, the switch of Q-UI-830), `ui/spinner.ts`, `ui/loading.ts` and `ui/busy.ts` (the spinner of every load, `<quader-loading>`, `[quaderBusy]` and `busyActInterceptor`, R-UI-217), `ui/time-ago.ts` (`<quader-time-ago>`, `timeAgo`: the one wording of a relative time, R-UI-103), `confirm-dialog.ts` (`Confirm`: confirm, type-to-confirm, an optional choice that starts ticked or not), `diff-dialog.ts`, `copy-button.ts`, `technical-details.ts` (`<quader-technical-details [text] [code]>`, the one fold of a server's own text under the screen's sentence, R-UI-214), `ui/connection-test.ts` (`<quader-connection-test [run] [running] [at]>`, the stages of every connection test with **Copy report**, R-UI-288; its words in `connection-test-words.ts`, the stream read by `runConnectionTest` of `api/connection-test.ts`), `ui/stages.ts` (`<quader-stages [stages] [running] [testid]>`, the list of stages in words, `StageRow`, which the connection test and a failed download's row show, Q-UI-2460), `job-progress.ts` (polling progress component), `format-count.ts` (`formatCount`: every count of a job, the downloads queue or a bulk, grouped as the reader's language does, Q-UI-1885), `format-icon.ts` (`formatIcon` and the permission table `FORMAT_ICONS`, the one place that decides a format's icon: its owner's logo or Quader's own icon, `<quader-format-icon [format]>`, which draws it, and `<quader-format-mark [format] [name]>`, the 32 px icon that leads a repository's row with the format's name as its tooltip, R-UI-020; [Q-UI-225](../spec/api-and-ui.md#q-ui-225--a-format-shows-its-owners-logo-where-the-owners-terms-allow-it-else-the-neutral-glyph)) with `logo-files.d.ts` (the text import of the logo files in its spec); `scanner/` (`<quader-scanner-replicas>`, the one table of the scanner replicas of the System page and the settings of both scannings, and `scannerGroups`, R-OPS-048, Q-UI-897); `upstream-downloads/` (the top bar's button **Downloads** and its panel in the drawer, `download-words.ts` with the panel's words, a failed row's sentence and a transfer's figures each with its sentence, `transfer-figures.ts` (`<quader-transfer-figures [figures]>`, the figures of a transfer as focusable parts with their tooltips, R-UI-300), R-UI-210 to R-UI-212, R-UI-299, Q-UI-1070 to Q-UI-1073); `ui/progress-bar.ts` (`<quader-progress-bar [value] [max] [label] [valueText] [tip]>`, the one bar of a running transfer, moving without a share where `max` is null, Q-UI-2522); `duration-text.ts` (`durationText`, `elapsedText`: a length of time in the UI's short form); `sha256-stream.ts` (`sha256Of`: a file's SHA-256 read in slices of 64 MiB, yielding to the browser, for the deploy dialog and the Hugging Face upload, [Q-HF-135](../spec/formats/huggingface.md#q-hf-135--the-screen-hashes-a-file-in-slices-with-a-sha-256-of-its-own)); `value-list.ts` (`aroundValue`, a sentence split at the place of its value, `valueText` with `<quader-value-text>`, a sentence built in code with its values marked, a `NamedValue` shown by its name whose card holds the whole value (Q-UI-2063), and `<quader-value-list>`, values as one list of the reader's language, each a `code` of running text, Q-UI-1213); `sentence.ts` (`typedName`, `sentenceText` and `<quader-sentence [text]>`: a sentence built in code whose names a person typed stand as `span`s marked `translate="no"`, R-UI-214, Q-UI-1901) |
| [web/src/app/views/](../../web/src/app/views/) | The views of the package screens (R-UI-223): `packages/`, `vulnerabilities/`, `signatures/`, `files/` (a repository's folders and files), `repositories/` (a repository's lists of items, an opened item's versions, the ClamAV databases), `setup/` (the steps of Set up client), and `acts.ts`, the places where a page draws its acts; no file below it imports the session, the API client, a dialog or an act (`views-rule.mjs`). See [The views of the package screens](#the-views-of-the-package-screens-r-ui-223) |
| [web/src/app/features/](../../web/src/app/features/) | One folder per area with an `<area>.routes.ts` (`login`, the identity and permission areas of the section below, `system`, `repositories`, `endpoints` and `audit` carry built screens), `not-found` |
| [web/src/app/testing/](../../web/src/app/testing/) | `axe.ts`, the accessibility helper of the component specs, and `spokenText` (the text alternative axe computes for an element's content, for a spec that checks a name is said once); `screen.ts`, `renderScreen` (a screen against the fakes, a catch-all route; `loading: true` returns before it settles, for a screen whose list `holdCalls` or `holdPages` holds), `settle` (rounds of `whenStable`, each followed by a turn of the event loop through a message channel, so a chain of awaits runs through and fake timers do not stop it), `answerOf` (an act and its answer on the test's clock, no time passing: a fake's answer stands when it returns; a debounce's pause is its third argument), `steppedClock` (the rest of a test on the test's clock, for a pause tested from both sides; the test's clock is `setTimeout` and `setInterval`, so an RxJS `timer` steps with it, and the window's animation frames stay on the host's clock), `waitUntil` (a state that comes on the host's clock), `drawUntil` (a state of a screen that a held read keeps unstable, drawn by hand), `expectAccessible`, `browserStorage` and `storedText`, and the small DOM helpers of the specs (`text`, `button`, `buttonByText`, `type`, `typeInto`, `openFilters`) |
| [web/e2e/](../../web/e2e/) | The Playwright journeys of R-UI-047 and their support code, the renders of every screen (`renders/`, [Renders of every screen](#renders-of-every-screen)), a TypeScript project of its own (`web/e2e/tsconfig.json`), type-checked by `make web-lint` (`npm run lint` runs `tsc -p e2e/tsconfig.json`, about 2.4 s, [Q-ARCH-1108](../spec/architecture.md#q-arch-1108--a-renders-answer-is-type-checked-against-the-apis-schemas)); `@playwright/test`, `@axe-core/playwright` and `@types/node` are devDependencies of this workspace, so one lockfile pins them. Not part of the Angular build. Described in [e2e.md](e2e.md#browser-journeys) |
| [web/scripts/](../../web/scripts/) | `build-embed.mjs`, `check-budget.mjs`, `check-rules.mjs` with `field-width-rule.mjs`, `mono-rule.mjs` (no monospace face but the token's, Q-UI-1211), `tab-strip-rule.mjs`, `test-names-rule.mjs`, `last-time-rule.mjs` (no "last" before a relative time, R-UI-045), `busy-rule.mjs` (every load shows the spinner, R-UI-217), `views-rule.mjs` (the views act nowhere, R-UI-223), `sort-rule.mjs` (a list's sort has the type `SortOf<'<path>'>` of the API description and a table's columns its keys, Q-UI-2607, Q-UI-2611), `open-has-rule.mjs` (a shared `:has()` names its element, Q-UI-125575), `shown-text-rule.mjs` (no text past the renderer, R-UI-14180), `upload-notice-rule.mjs` (every format's upload dialog says what its package stands in front of, R-REPO-048) and `dialog-width-rule.mjs` (a dialog with a failure is at least the shared width, Q-UI-2559), `lint-rules.test.mjs`, `brand-logo.mjs` (writes the marks, the lockups, the two applications' favicons and the inline marks' geometry, see [design-language.md](design-language.md#logo)), `readme-banner.mjs` (the README's two banners, `make readme-banner`) |
| [web/public/brand/](../../web/public/brand/) | The marks as SVG, generated by `scripts/brand-logo.mjs`: the mark, the horizontal lockup and the square app icon of Quader (`quader-mark.svg`, `quader-horizontal.svg`, `quader-square.svg`) and of the Bastion, its lockup "Bastion" with "BY QUADER" beneath (`quader-bastion-*.svg`). The app draws its own mark inline (`<quader-mark>`); these files are for use outside it |
| [web/public/formats/](../../web/public/formats/NOTICE.txt) | The format logos, each its owner's file unchanged, one folder per format (`deb/`, `nuget/`, `oci/` with the artwork's Apache-2.0 `LICENSE.txt`, `helm/`), and `NOTICE.txt` with each file's owner, source, licence and SHA-256 ([Q-UI-225](../spec/api-and-ui.md#q-ui-225--a-format-shows-its-owners-logo-where-the-owners-terms-allow-it-else-the-neutral-glyph), [Q-UI-227](../spec/api-and-ui.md#q-ui-227--the-logos-owners-sources-and-licences-travel-with-the-notices-and-the-readme-says-they-imply-no-endorsement)). A copy of `web/public`, so never hashed and never in the shared asset store |
| [web/eslint.config.js](../../web/eslint.config.js) | angular-eslint plus the R-UI-046 rules |

## Commands

Run in `web/` after `nvm use` (or any Node matching `.nvmrc`).

| Command | What it does |
|---|---|
| `npm ci` | Install exactly the lockfile |
| `npm start` | Dev server, English only (the `development` configuration builds one locale), without a backend |
| `npm run start:local` | Dev server of the `local` configuration: HTTPS, and every path outside `/ui/` proxied to the Quader of the [UI development profile](#local-ui-development) |
| `npm run lint` | ESLint (including the four R-UI-046 rules) and `scripts/check-rules.mjs`. It also checks the types of the journeys and renders (`web/e2e`), of the unit tests and of the component states: the test runner compiles them without judging their types |
| `npm test` | Vitest through `@angular/build:unit-test`, jsdom, single run, headless, with as many workers as the run's memory holds ([The web tests' memory](build-and-test.md#the-web-tests-memory)); `src/test-setup.ts` raises the per-test timeout to 30 s, because the accessibility check of a large screen takes several seconds on a shared CI runner (the default of 5 s guards against hangs, it is no budget) |
| `npm run test:lint` | The tests of the four R-UI-046 lint rules (`scripts/lint-rules.test.mjs`, `node --test`), of the render selection, the renders' egress check, the count of Vitest's workers, the report of a crashed build (`scripts/build-crash.mjs`), the check of an install and the report of the advisories (`scripts/audit-report.mjs`); `make web-test` runs it after `npm test`. `npm test` writes `.out/test-web.xml` and this writes `.out/test-web-lint.xml`, the JUnit reports of the coverage generator ([coverage.md](coverage.md#report-formats)) |
| `npm run test:coverage` | The same with a V8 coverage report (`src/app/**`, generated code excluded) |
| `npm run extract-i18n` | Rewrites `src/locale/messages.xlf`; then add the `<target>` units to `messages.de.xlf` |
| `make web-i18n` | Extracts into `src/locale/messages.xlf` and rewrites `messages.de.xlf` in the extraction's order with its location notes, dropping the units the extraction no longer has and keeping every target ([i18n-check.mjs](../../web/scripts/i18n-check.mjs) `--write`); it still fails on a unit without a German text and on a unit whose English source changed, which a person writes. The last step of a UI change |
| `make web-i18n-check` | The same without writing: fails when `messages.xlf` differs from a fresh extraction by a byte, or `messages.de.xlf` lacks a unit, holds a removed one, or holds one with other location notes or another English source, or a German text holds a word of more than 20 letters without a soft hyphen (`&#xAD;`) at a joint of its compound (`longWords`, [Q-UI-1091](../spec/api-and-ui.md#q-ui-1091--a-long-german-word-carries-soft-hyphens-at-the-joints-of-its-compound-and-a-heading-never-breaks-inside-a-word)), or a German target lacks a placeholder or an element of its source or puts one into another element (`shapes`; the German build breaks there: a dropped `with-stop` span kept the import dialog of the signing settings from opening), or a German target gives a term of [glossary.json](../../web/src/locale/glossary.json) a second word (`glossary`, R-UI-045, [GLOSSARY.md](../../web/src/locale/GLOSSARY.md)) (CI: the job `web`, after `make web-test`). The extraction builds the application once: 10 to 14 seconds on the development machine (four runs), which the job `web` gains; not measured on a runner yet |
| `npm run generate:api` | `openapi-typescript ../api/openapi.yaml` into `src/app/api/generated/schema.d.ts`, committed; `make generate` runs it and `make generate-check` fails on a stale file ([generated files](build-and-test.md#generated-files)) |
| `npm run build` | Localized production build into `web/dist/web/browser/<locale>/` |
| `npx playwright install --with-deps chromium firefox webkit` | The browser builds of the locked Playwright version, outside the repository (Chromium for the journeys and the renders, all three for `make ui-layout-test`; not needed for `npm test`) |
| `npm run build:embed` | the production builds of both applications (`web` and `bastion-gui`) and of the documentation site's styles and script (`docs`, copied to `internal/manual/dist/`, [manual.md](manual.md)), the Bastion bundle check of R-UI-228, the compressed-size budget check, the check of the hashed names ([hashed.mjs](../../web/scripts/hashed.mjs)), then copy each locale to `internal/webui/dist/<locale>/` and `internal/bastion/gui/dist/<locale>/` with its `3rdpartylicenses.txt` (Q-UI-144). `QUADER_UI_BUNDLE_MARK=1` builds the second bundle of the upgrade test (`--extract-licenses=false`: the same code under other hashed names, Q-HA-124) |

`make web` runs `make web-ci` (`npm ci`) and `make web-embed` (`npm run build:embed`); lint and the unit tests are
`make web-lint` and `make web-test`.

### The packages of the workspace

[web-packages.sh](../../deploy/ui-dev/web-packages.sh) is the one script that installs `web/node_modules`. `web.sh` (`make ui-dev-web`)
and `renders.sh` (`make ui-renders`, `make docs-shots`) call it before they start a dev server, `make web-ci` and the jobs of the pipeline call it with `--ci`. Its `npm ci` gets three attempts of
at most 300 s, and one that left out a package the lock file names for this platform has failed
([installed-packages.mjs](../../web/scripts/installed-packages.mjs)): npm says nothing of an optional package whose download broke off.
What only a module of another platform needs is not one of them.

| `web/node_modules` | What happens |
|---|---|
| A symbolic link, or `web/` leads out of the checkout | Refused, nothing installed or deleted: `npm ci` empties the folder a link leads to, and did so to the main checkout's under every worktree that used it (2026-12-26). Remove the link |
| Not older than `web/package-lock.json` | Nothing; `make web-ci` runs `npm ci` all the same |
| Missing or older, in a git worktree, and the main checkout has the same lock file and packages not older than it | Cloned from the main checkout (`cp -c` on macOS, `cp --reflink=auto` on Linux, a plain copy where the file system has no clones); nothing is fetched. `make web-ci` also wants the same `package.json`, since only `npm ci` finds one that disagrees with the lock file |
| Missing or older otherwise | `npm ci` |

`UI_NO_INSTALL=1` forbids `npm ci`: the script stops and says what is missing. The clone stays allowed, and `make web-ci` then
accepts packages that are up to date. It may be exported for a whole session. With or without it the scripts and Make targets call
`npx --no`, which fails where a program is not installed instead of installing it.

## Local UI development

Hot reload against a real Quader, without the kind cluster: the Angular dev server serves the UI from the
working tree, and everything else goes to one Quader replica on the host, backed by its own small set of
containers ([deploy/ui-dev/](../../deploy/ui-dev/)). Containers, volumes and ports are its own, so it runs next to
the integration stack (`quader-it-*`) and the [kind profile](local-profile.md) (cluster `quader`, edge on `:8080`)
without touching either.

```mermaid
flowchart LR
  browser["browser"] -- "https://localhost:4200" --> ng["ng serve (local)<br/>/ui/ from web/src, hot reload"]
  ng -- "every other path, https,<br/>verified against the profile's CA" --> quader["quader serve --role all<br/>127.0.0.1:19080, ops :19081"]
  quader -- "verify-full" --> pg[("PostgreSQL<br/>127.0.0.1:25432")]
  quader -- "TLS" --> vk[("Valkey standalone<br/>127.0.0.1:26390")]
  quader -- "https" --> s3[("SeaweedFS S3<br/>127.0.0.1:28333")]
```

```shell
make web-ci            # once, and after a change of web/package-lock.json
make ui-dev-up         # the containers, the buckets, .dev/ui-dev (certificates, secrets, key ring, quader.yaml)
make ui-dev-backend    # terminal 1: writes quader.yaml again, builds quader, migrates, runs it in the foreground; prints the sign-in
make ui-dev-web        # terminal 2: https://localhost:4200/ui/
make ui-dev-down       # stops the containers, keeps the data; PURGE=1 removes the data and .dev/ui-dev
```

Sign in with `admin` and the password in the file `make ui-dev-backend` names (`.dev/ui-dev/secrets/break-glass-password`,
random per checkout; the log names the file and never prints the password, since logs are read and pasted), or as one of the three kinds of user of R-UI-067 or the auditor through **UI development users**: the
profile's sign-in provider ([test/devidp](../../test/devidp/devidp.go)) lists `sam`, `priya`, `ada` and `noor` and signs the one
you choose in without a password; Quader creates the user at its first sign-in, and what each may do is granted in Quader (the
seed of [`make ui-renders`](#renders-of-every-screen) makes them a reader, an Owner, an administrator and an auditor; until a seed
has run, bind `noor` to the role `auditor` under **Admin area › System roles** as `ada`). A change under `web/src`
reaches the open page at once; a change of the Go code needs Ctrl-C and `make ui-dev-backend` again, which rebuilds the
binaries and applies new migrations. Repositories, packages and users created in the UI stay in the volumes across restarts.

**The dev server is the edge.** Quader's `server.base_url` is `https://localhost:4200`, so the `__Host-` cookies,
the origin check of R-AUTH-012 and Quader's redirects work exactly as behind a real edge, and the proxy rewrites
nothing: it keeps the Host header, adds `X-Forwarded-For` (Quader trusts `127.0.0.1` as its edge) and verifies
Quader's certificate against the profile's CA, which `npm run start:local` hands to Node.js in
`NODE_EXTRA_CA_CERTS`. The proxy is [web/proxy.conf.mjs](../../web/proxy.conf.mjs) (`^/(?!ui(/|$))` to Quader, and a page of
the app whose path ends in a file name, such as the page of a file, `…/repositories/<repo>/files/README.md`, to the app's index: the dev server
serves the index only for paths without an extension it knows); the
`local` configuration of the `serve` target in [web/angular.json](../../web/angular.json) sets it, HTTPS, the
certificate and the listen address `127.0.0.1`, the one Quader and the sign-in provider listen on. Without it Node.js
resolves `localhost` to `::1` first and the dev server listens there only, which a browser with IPv6 lookups switched off
(Firefox, `network.dns.disableIPv6`) cannot reach. `QUADER_UI_DEV_BACKEND` points the proxy at another Quader (default `https://localhost:19080`); a sign-in
through the dev server works only against a Quader whose base URL is `https://localhost:4200`.

| Piece | Where | Set by |
|---|---|---|
| PostgreSQL, Valkey (standalone), SeaweedFS | containers `quader-ui-dev-*`, volumes `quader-ui-dev_*` (instance n: `quader-ui-dev<n>-*`, [Instances](#instances-one-per-builder)); images `INTEGRATION_POSTGRES_IMAGE`, `VALKEY_IMAGE`, `SEAWEEDFS_IMAGE` of [tools/versions.env](../../tools/versions.env) | [compose.yaml](../../deploy/ui-dev/compose.yaml), [up.sh](../../deploy/ui-dev/up.sh) |
| Certificates: a CA of its own, one certificate per service with the SANs `localhost` and `127.0.0.1` | `.dev/ui-dev/certs` | [test/integration/certs.sh](../../test/integration/certs.sh), called by `up.sh` |
| Secret files, the key ring (`dev`), the local administrator's password. PostgreSQL, Valkey and the S3 store use fixed credentials that stand in the repository, as the integration stack's do; only the key ring, the local administrator's password and the sign-in provider's client secret are random per checkout. The three services listen on `127.0.0.1` and hold seed data, so the profile is for a machine whose local users may all read that data, not for a shared host | `.dev/ui-dev/secrets`, written once | `up.sh`; the fixed credentials also in [compose.yaml](../../deploy/ui-dev/compose.yaml) |
| Quader's configuration | `.dev/ui-dev/quader.yaml`, rewritten from the paths of the state directory by every `up.sh` and every `serve.sh`, so a change of the profile's configuration reaches an existing `.dev/ui-dev` at the next `make ui-dev-backend`; it creates no certificate, secret or container, and fails naming the file when one `up.sh` writes is missing. It trusts the one backup signing key of [backup-signing.pub](../../deploy/ui-dev/backup-signing.pub), so the seed's backups read as signed; no private half exists | [config.sh](../../deploy/ui-dev/config.sh), run by `up.sh` and `serve.sh` |
| Quader binary | `.dev/ui-dev/bin/quader` | [serve.sh](../../deploy/ui-dev/serve.sh) |
| The Docker Hub account of `upstream/docker-hub`, when the main checkout's `.dev/credentials/upstream-registries.env` holds one ([below](#the-docker-hub-account)) | `.dev/ui-dev/upstream-accounts/docker-hub/username` and `password` (`0600`), and their paths in `quader.yaml` | [upstream-accounts.sh](../../deploy/dev/upstream-accounts.sh), run by `up.sh` and `serve.sh`; `config.sh` declares the account |
| The sign-in provider `ui-dev`: `https://localhost:19090`, the loopback address only, the certificate `server.crt` of the profile; the client secret | `.dev/ui-dev/bin/devidp`, `.dev/ui-dev/secrets/idp-client-secret` | `serve.sh` starts and stops it with Quader; `up.sh` writes the secret, `config.sh` the provider into `quader.yaml` |
| The image scanner `vuln-scanner-trivy` (Q-ARCH-1064): the role `scanner` of the kind `trivy` on `https://127.0.0.1:19083` (ops `:19084`) and the loader of its database, the kind `trivy-db` (ops `:19085`), both Quader from the working tree; Quader's scan listener on `127.0.0.1:19082`; the analyser Trivy of `TRIVY_IMAGE`, one container per call; the pair `trivy.crt` for `vuln-scanner-trivy.quader.test` from the profile's CA | `.dev/ui-dev/scanners/` (configurations, logs `trivy.log` and `trivy-db.log`, the analyser's wrapper `trivy`, the spool, the database's copy `trivy-db`) | [scanners.sh](../../deploy/ui-dev/scanners.sh) prepares, `serve.sh` starts and stops both processes and starts the task `vuln-sync-trivy-db` once; `config.sh` writes the scanner's address and the scan listener; `UI_SCANNERS=0` runs none |
| The malware scanner `malware-scanner-clamav` (Q-ARCH-1065): the chart's pod on Docker, the containers `quader-ui-dev-malware-scanner-clamav-quader` (the role `scanner` of the kind `clamav`, Quader from the working tree on `RUNTIME_BASE_IMAGE`, published on `https://127.0.0.1:19086`, ops `:19087`) and `-clamd` (`clamd` of `CLAMAV_IMAGE` with [clamd.conf](../../deploy/ui-dev/clamd.conf), the chart's), joined by the socket of three volumes; the updater `malware-updater-freshclam`, the role `scanner` of the kind `freshclam` on the host (`https://127.0.0.1:19088`, ops `:19089`); the pairs `clamav.crt` and `freshclam.crt` | `.dev/ui-dev/scanners/` (the configurations `clamav.yaml` and `freshclam.yaml`, the logs `clamav-quader.log`, `clamav-clamd.log`, `freshclam.log`, the updater's directory `freshclam-db`); the signatures in `<main checkout>/.dev/clamav-signatures` | [malware.sh](../../deploy/ui-dev/malware.sh) prepares and builds, `serve.sh` starts and stops both units; `config.sh` writes their addresses; `UI_SCANNERS=0` or `UI_MALWARE=0` runs neither, `down.sh` removes the containers and volumes and with `PURGE=1` the image, never the signatures |

**Where it differs from an installation**, so a finding is checked in the embedded build before it is called a defect:

- English only. The dev server builds one locale and serves it at `/ui/`, not `/ui/en/`. Choosing German in the user
  menu stores the preference and loads `/ui/de/…`, which the dev server does not have; keep the language on English
  here and check German with `make web` and the embedded build.
- No Content Security Policy. The dev server sends `index.html` without Quader's CSP header and leaves the nonce
  placeholder in place, so a CSP or Trusted Types violation shows only in the embedded build.
- Local administrator sessions last 8 h idle and 24 h absolute instead of 15 min and 1 h, and sessions through the provider the same
  instead of 1 h and 12 h, and a sign-in counts as recent for 24 h instead of 1 h (`auth.sessions.recent_auth_window`). So neither the
  session-expiry dialogs nor the question for a new sign-in appear during a normal working session, and the sessions
  `make ui-renders` opens at its start serve the whole pass. The only OpenID provider is the profile's own, which asks for no
  password; the sign-in screen offers it beside the local form (`auth.login_page.auto_redirect: false`).
- A sign-in through the provider returns under the page's own base href, `/ui/` on the dev server, which builds one locale
  there (UI-A-49).
- The outbound clients trust the profile's CA and may reach the loopback addresses (`proxy.outbound.tls.ca_files`,
  `proxy.outbound.address_policy.allow_cidrs`), so that Quader reaches the provider; a remote repository of this profile can
  therefore reach a service on this machine, which an installation's default egress policy refuses (R-REPO-038).
- **The image scanning and the malware scanning run as in an installation**
  ([Q-ARCH-1064](../spec/architecture.md#q-arch-1064--the-ui-development-profile-runs-the-image-scanner-beside-the-backend),
  [Q-ARCH-1065](../spec/architecture.md#q-arch-1065--the-ui-development-profile-runs-the-malware-scanner-as-the-charts-pod-on-docker)). The role
  `all` builds no scanner ([Q-ARCH-563](../spec/architecture.md#q-arch-563--the-role-all-builds-no-image-scanner)); `serve.sh` starts
  `vuln-scanner-trivy` beside it as two processes of the role `scanner`, the kinds `trivy` and `trivy-db`, the chart's two containers of
  the pod, both named `<project>-vuln-scanner-trivy` as the chart names both after the pod (only the scanner reports itself; Q-HA-496), and
  `config.sh` points Quader at it and opens its scan listener. The analyser is the pinned Trivy of `TRIVY_IMAGE`, whose
  binary is built for Linux only: `vulnerabilities.images.binary` is a wrapper that runs each call in a container of that image with no
  network and the scanner's directory mounted at the same path, the database read-only. The database comes as in an installation,
  through `upstream/scanner-trivy` from `mirror.gcr.io` (143 MB, 1.7 GB unpacked in `.dev/ui-dev/scanners/trivy-db`); `serve.sh` starts
  the task once when Quader is ready (a check of the tag's document when the database is there), and its schedule runs every sixth
  hour. An image stored on the profile is then queued, scanned and graded as R-VULN-050 says, and the lists say each step (R-VULN-039).
  Measured from nothing on 2026-11-25 (instance 6, the Go build cache warm): `up.sh` 8 s, Quader ready after 10 s, the database
  recorded after 17 s and loaded after 22 s; `quay.io/prometheus/busybox:latest` fetched ahead through `upstream/quay` read **Queued**
  5 s later, **Scanning** after its 30 s `scan_delay` and **S · no findings** 2 s after that (since 2026-12-06 a list says "no vulnerabilities"). The two processes hold about 68 MB each
  while idle. The links: Quader presents `server.crt` (`localhost`), which the scanner admits by that name; the scanner presents its own
  pair for `vuln-scanner-trivy.quader.test` (issued by `scanners.sh` from the profile's CA), which the scan listener records the
  scanner's report by, so the System page lists a real replica; in the role `all` the CA alone admits at the scan listener
  (Q-ARCH-553). Everything listens on `127.0.0.1`.
  The malware scanner runs as the chart's pod on Docker beside it ([The malware scanner](#the-malware-scanner)).
  `UI_SCANNERS=0 make ui-dev-backend` runs no scanner and fetches no database: then the images read **No database** and the files
  **No scanner**; `UI_MALWARE=0` leaves out the malware scanner alone, whose `clamd` holds about 1 GiB. The render runs
  set it (`renders.sh`, unless a walk needs them): the scanner replicas their screens show are rows the render seed writes
  (`web/e2e/renders/scanners.ts`).
- The public Sigstore root is not refreshed (`signatures.trust_root.refresh: false`): the profile's root is the snapshot the
  release embeds, and no request goes to `tuf-repo-cdn.sigstore.dev`; the walk of **Settings › Signatures** answers a refreshed
  root in the browser ([Q-UI-1047](../spec/api-and-ui.md#q-ui-1047--the-ui-development-profile-keeps-the-releases-sigstore-root-and-the-walk-answers-a-refreshed-one)).
- The public chart repository is not asked for a newer version (R-OPS-1080): `system.release_index_url` names an address nothing listens
  on, so the dashboard's card **Version** shows a failed check; the renders answer it in the browser
  ([release-check.ts](../../web/e2e/renders/release-check.ts)).
- The seed's Bastion `dmz-berlin` reported `https://packages.dmz-berlin.example.com`, which `server.additional_base_urls` lists, so
  that Set up client answers a Bastion's snippets (R-BAS-007); no request reaches that address.
- No advisory source reaches the network: KEV is off, and OSV reads only npm and CRAN from the mirror repository `platform/advisory-mirror` (R-VULN-005), which the render seed fills with records of its own (npm) and the CRAN format's test archive (CRAN) ([Renders of every screen](#renders-of-every-screen)); until then a sync run fails for the missing repository and the vulnerability screens stay empty.
- The `read` class of the API's rate limits admits 800 requests per 4 s instead of 200 (`api.rate_limits.read`): `make
  ui-renders` opens three pages of one user at a time, and a full run reached 197 reads of one user in 4 s, at the default's
  edge. One person in one browser stays far below the default.
- The `anonymous` class admits what `read` admits here, 800 requests per 4 s per client address instead of 20
  (`api.rate_limits.anonymous`, [Q-UI-686](../spec/api-and-ui.md#q-ui-686--the-ui-development-profile-gives-an-anonymous-address-the-budget-of-a-signed-in-reader)):
  every anonymous visitor of `make ui-renders` comes from 127.0.0.1, and the anonymous screens send up to 239 requests in 4 s
  ([build-and-test.md](build-and-test.md#the-anonymous-screens-and-the-rate-limit)).
- The `write` class admits 100 requests a second with a burst of 400 instead of 10 and 50 (`api.rate_limits.write`): the seed
  of `make ui-renders` writes a whole instance as one administrator within seconds, and on a new database, which is every run
  of CI, it passed the default with the rules of the download limits and got 429.
- A new installation is empty: repositories and packages are created through the UI or the API, or by the seed of
  `make ui-renders`.
- A database that applied a migration which has changed since is refused by `migrate up` ("a changed migration needs a new
  database"), and a volume initialized before the profile set `LC_COLLATE` and `LC_CTYPE` `C` is refused by `up.sh` (R-HA-013):
  `make ui-dev-down PURGE=1` and `make ui-dev-up`, with the instance's `UI_INSTANCE`.

**What a cold load asks of the read class** (measured once on 2026-11-23 on instance 2 of the profile with the render seed, `UI_RENDERS_COUNT=1
make ui-renders GREP=…`): Home and Projects 8 GETs of the API (9 as the administrator), Repositories of a project 9 (10), all repositories
10 (13), a generic repository 11 (12), Profile 10 (11), an npm package 13 (14), the administrator's dashboard 14, the security dashboard 14
as the auditor and 15 as the administrator. Against the default class `read` of R-API-016 (50 a second, burst 200, per token or session)
a browser that restores tabs at once stays within the burst up to about 13 tabs of the heaviest screen and 25 of the lightest; past
that the class refills 50 a second, about three tabs, and a tab beyond it meets a `429` for a moment. Not measured: a browser that
restores tabs, and whether the screens retry such a `429`.

### The malware scanner

What the profile runs so that an artifact stored on it is scanned for malware at once (R-MAL-035), decided in
[Q-ARCH-1065](../spec/architecture.md#q-arch-1065--the-ui-development-profile-runs-the-malware-scanner-as-the-charts-pod-on-docker) under
the owner's conditions: only on the development machine, nothing of it in the shipped images, no new open port in the product. Nothing of
the product changes; [malware.sh](../../deploy/ui-dev/malware.sh) builds and starts it, `serve.sh` runs it beside Quader and ends it with
Quader.

```mermaid
flowchart LR
  subgraph vm["Docker Desktop's VM"]
    q["quader serve --role scanner<br/>kind clamav (…-malware-scanner-clamav-quader)"]
    c["clamd of CLAMAV_IMAGE<br/>(…-malware-scanner-clamav-clamd, no network)"]
    q -- "Unix socket on the volume clamd-run" --> c
    q -- "writes clamd-db, the marker .quader-loaded" --> c
  end
  subgraph host["the Mac, 127.0.0.1 only"]
    all["quader serve --role all<br/>scan listener :19082"]
    upd["malware-updater-freshclam<br/>:19088, ops :19089"]
    cache[(".dev/clamav-signatures<br/>of the main checkout")]
  end
  all -- "the call, 127.0.0.1:19086 (published)" --> q
  q -- "blob and database, host.docker.internal:19082" --> all
  all -- "malware-sync-db" --> upd
  cache -- "copied at start" --> upd
```

| Piece | What | Where |
|---|---|---|
| `<project>-malware-scanner-clamav-quader` | The role `scanner` of the kind `clamav`, the working tree's binary cross-built for the VM's platform on `RUNTIME_BASE_IMAGE`, as the image `localhost/<project>/quader:dev`; UID 65532, read-only root, no capability, 1.5 GiB. Its listener is published on `127.0.0.1:19086`, its ops listener on `127.0.0.1:19087`; it reads the scan listener through `host.docker.internal` and requires the name `localhost` of `server.crt` | `.dev/ui-dev/scanners/clamav.yaml` (mounted at `/etc/quader/quader.yaml`), the pair `clamav.crt` for `malware-scanner-clamav.quader.test`; log `clamav-quader.log` |
| `<project>-malware-scanner-clamav-clamd` | `clamd` of `CLAMAV_IMAGE` with [clamd.conf](../../deploy/ui-dev/clamd.conf), the chart's line for line (`TestR_HA_068_TheUIProfileRunsTheChartsClamdConf`); it waits for the marker of the first load, as in the pod; UID 65532, read-only root, no capability, no network, 2 GiB | log `clamav-clamd.log` |
| The volumes `<project>-clamd-run`, `-clamd-db`, `-clamd-tmp` | The socket's directory, the database directory (read-only for `clamd`) and `clamd`'s temporary directory; made new at every start, handed to 65532 first, mounted `nocopy` | Docker's VM |
| `malware-updater-freshclam` | The role `scanner` of the kind `freshclam`, a process on the host, the replica `<project>-malware-updater-freshclam`; its directory holds a copy of the machine's signature cache | `.dev/ui-dev/scanners/freshclam.yaml`, `freshclam-db/`, the pair `freshclam.crt`; log `freshclam.log` |
| The signature cache | `freshclam` of `CLAMAV_IMAGE` with [freshclam.conf](../../deploy/ui-dev/freshclam.conf), the chart's (`TestR_HA_069_TheUIProfileRunsTheChartsFreshclamConf`): one run at most every 24 hours per machine, under a lock, for every instance and checkout; freshclam's state (`freshclam.dat`, its cool-down) stays in it; `PURGE=1` never removes it | `<main checkout>/.dev/clamav-signatures/` (the stamp `.quader-ui-dev-run`, the log `freshclam.log`) |

**Stopping.** `serve.sh` ends the scanner units first and quader after them, the malware scanner's container with `TERM` (`malware.sh
down`), as the kubelet stops a pod while `packages` serves: each signs off while the scan listener runs, and its row leaves the System
page at once. Stopped the other way round, every restart left the rows of before listed as lost for a day (seen 2026-11-25,
[Q-HA-495](../spec/ha-and-helm.md#q-ha-495--a-stopping-scanner-tries-its-sign-off-again-for-ten-seconds-a-replica-that-vanished-without-a-word-stays-lost-by-the-registrys-rule)).
A process killed with `SIGKILL`, or a terminal closed under it, still leaves its row lost, as a pod killed past its grace period does.

The variables: `UI_SCANNERS=0` runs no scanner at all (the render runs' default), `UI_MALWARE=0` leaves out the malware scanner alone.
Quader's side of the links is `config.sh`'s `malware` section: the scanner's and the updater's addresses and names, and the names the scan
listener's malware routes admit.

**The signatures, and what ClamAV's network sees.** ClamAV's network limits whole downloads per address and blocks an address that fetches
too often, and this site's address is shared with the pipeline's runners and the owner's cluster. The first start of the day on the
machine runs `freshclam`: measured on 2026-11-25, 6 s, `daily.cvd` 28194 (23,446,329 bytes), `main.cvd` 63 (89,072,577) and `bytecode.cvd`
339 (281,702), each with its `.cvd.sign` (9,078 bytes each), 112,827,842 bytes in all: one DNS query for the versions and at least six
downloads (the requests were not traced one by one). Every later start within 24 hours, of any instance in any checkout, fetches nothing
("refreshed within 24 hours; nothing is fetched"). After 24 hours `freshclam` asks the DNS record again and fetches a database whole only
when it is newer than the cached one (`daily` changes about daily, about 23 MB; `main` rarely); patches are off as in the chart, because
the updater lists whole containers only. No test and no render run starts it. The way to the scanner is then the product's: the worker's
task `malware-sync-db` reads the updater's listing, verifies each container against ClamAV's key and stores it in `upstream/clamav`, and
the scanner's loader loads the set from the scan listener into `clamd-db`.

**Measured from nothing on 2026-11-25** (instance 3, after `make ui-dev-down PURGE=1`, the signature cache of the day and the Go build cache
warm): `up.sh` 10 s; after `serve.sh` started, Quader ready after 25 s (the scanner's image built first), the updater after 30 s, the malware
scanner after 49 s with `main-63.daily-28194.bytecode-339`. `clamd` holds 959 MiB resident, the scanner's Quader 33 MiB, the updater
63 MB. On disk for the malware part: the cache 108 MB once per machine, the updater's copy 108 MB per instance (a clone on APFS, which `du`
counts again; not measured whether the blocks are shared), `clamd-db` 108 MB in the VM, `upstream/clamav` in the instance's S3 store, and
the image 115 MB. An EICAR file uploaded to a generic repository read **Malware found** (`Eicar-Test-Signature`) about half a second after
its upload, a plain file **clean**, and the download of the first was refused (`403 malware_found`); an npm version whose tarball holds it
was found 38 ms after its publish.

### The Docker Hub account

`upstream/docker-hub` of the profile pulls with the owner's Docker Hub account when he keeps one in
`<main checkout>/.dev/credentials/upstream-registries.env` (`DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN`; the file, how to fill it and what the
kind profile does with it are on [local-profile.md](local-profile.md#the-docker-hub-account)), as an installation's operator declares one
([Q-ARCH-1066](../spec/architecture.md#q-arch-1066--the-development-profiles-hand-the-owners-upstream-accounts-to-quader-through-the-products-own-mechanism)):
`up.sh` and `serve.sh` run [upstream-accounts.sh](../../deploy/dev/upstream-accounts.sh) `files`, which writes the user and the token to
`.dev/ui-dev/upstream-accounts/docker-hub/username` and `password` (files `0600`, directories `0700`), and `config.sh` writes their paths
into `quader.yaml` as `repositories.upstream_accounts.docker-hub` (R-REPO-077) with an empty `secret_name`. `serve.sh`'s `migrate up` applies
the declaration, and the registry's page (**Admin area › Upstream registries › Docker Hub**) shows the account read-only: **Source** "Helm configuration",
**Files** "Readable on this server", no value, and **Remove account** unavailable (R-UI-270).

- **A placeholder file, or none:** the script says `upstream/docker-hub pulls without an account: …` in one line and removes the files,
  `quader.yaml` declares nothing, `migrate up` removes the declaration of an earlier start, and the page shows the form of an account an
  administrator may store ("Docker Hub allows more requests with an account.").
- **Instances 2 to 8 and every worktree** read no account unless `UPSTREAM_ACCOUNTS_FILE` names a file
  ([Q-ARCH-1067](../spec/architecture.md#q-arch-1067--a-git-worktree-and-an-instance-other-than-1-read-no-account-unless-a-variable-names-a-file)),
  so a builder's instance never pulls with the owner's account by accident; a builder that needs the declared state renders it with a file
  of made-up values: `UPSTREAM_ACCOUNTS_FILE=<file> make ui-renders GREP=admin-upstream-docker-hub`.
- **Rotation:** edit the file and run `deploy/dev/upstream-accounts.sh files .dev/ui-dev/upstream-accounts main` (or the next
  `make ui-dev-backend`): the running backend reads the new files within 10 s (the re-read of R-REPO-077, held by the unit tests of
  `internal/proxy/upstream`; not observed on the profile, where it would take a request to Docker Hub). Adding or removing the account changes `quader.yaml` and the
  declaration, so it takes effect at the next `make ui-dev-backend`.
- Rendered on 2026-11-25 on instance 3 with a file of made-up values and with the placeholder file: the two states above, light and dark,
  1440 and 390 px; the backend's log and the run's output held no value.

### What an open tab asks of the server, measured

Measured once on 2026-11-25 from 06:44 to 07:08, a measurement and not a test
([H-1847](../spec/api-and-ui.md#h-1847--a-live-list-reads-its-rows-again-there-is-no-answer-of-what-changed)). The calls a tab sends while
it is seen, while it is hidden and in the first 3 s after it is seen again, with the renders' seed on instance 3 of the profile in
headless Chromium, one tab per screen, 60 s each, three tabs at a time (the hidden state is the page's `document.visibilityState`, as a
browser reports a tab in the background); fourteen screens on the code before the fix of the same day, then four of them again for 75 s
each with every call traced, on the code after it (a version's page, the tab Downloads, the audit log, the security dashboard):

```shell
UI_RENDERS_LIVE_COST=60 make ui-renders GREP='live cost'                          # UI_RENDERS_LIVE_COST_TRACE=1 prints every call
QUADER_TEST_MEASURE_LIVE=50 test/integration/run.sh -run TestMeasureTheServerCostOfALiveRefresh -v ./test/integration/querybudget/
```

([live-cost.spec.ts](../../web/e2e/renders/live-cost.spec.ts), [live_cost_test.go](../../test/integration/querybudget/live_cost_test.go);
both are skipped without their variable.) The second gives the server's cost of each call: one replica of the integration stack with the
request tracer, 20 npm packages, each call 50 times one after the other; statements per call (the median, the same in every repetition),
and the process's CPU per call (the replica and the test's plain client together). The host had 20 cores at a load average of 10 to 16
from two other builders.

| Screen (as) | Seen: calls a minute, bytes | Hidden | Statements a minute | CPU a minute |
|---|---|---|---|---|
| A version's page whose image scan has not answered (plain): the version and its report every 3 s | 37 to 41, 35 KiB | 0 | about 330 | about 115 ms |
| The tab Downloads with a running queue (power): the queue and the bulks every 5 s | 27, 94 KiB | 24 until the fix, 0 after it | about 70 | about 50 ms |
| The administrators' dashboard (admin): six reads every 15 s | 28, 18 KiB | 0 | about 130 | about 40 ms |
| System status (admin): six reads every 15 s | 27, 71 KiB | 0 | about 105 | about 35 ms |
| Storage (admin) | 17, 38 KiB | 0 | about 45 | about 15 ms |
| Security dashboard (admin): with its findings every 30 s, counted as Q-UI-1216 counts (15, 29 KiB) | 11, 11 KiB before | 0 | about 30 | about 10 ms |
| Jobs, Home (admin) | 8 to 9, 1 to 25 KiB | 0 | 20 to 25 | about 8 ms |
| Audit log (admin): its page of 100 rows every 30 s (the rows of R-OPS-055 since 2026-11-26, two statements a page where it holds a download) (measured again with the count of Q-UI-1216) | 12, 97 KiB | 0 | not measured | not measured |
| A repository's content, a package's page, the tab Upstream, Vulnerabilities (plain) | 6 to 7, 1 to 36 KiB | 0 | 11 to 26 | 5 to 10 ms |
| Home (plain): the banner and the mode | 2 to 4, under 1 KiB | 0 | 8 | 2 ms |

The calls by their cost: a version's detail 14 statements and 5 ms of CPU, System status's `info` 13 and 4.5 ms, a repository's page of
50 packages 9 and 3.5 ms, a package's lookup 6, the encryption's status and the backups' summary 8 each, a version's report 4, every
other call 0 to 3 statements and about 1 ms; the top bar (banner and mode every 30 s, an administrator's Downloads summary every 10 s)
8 statements a minute, 26 for an administrator. The tab Upstream's level is the catalogue's, cached per replica for 300 s (R-CUR-008),
and answered 400 in the integration stack, whose stub has no catalogue: its cost there is not measured.

What it means:

- **A hidden tab costs nothing** for every screen measured once the tab Downloads and a job's progress stop as well (both built on
  2026-11-25; before, the tab Downloads read the queue and the bulks every 5 s in a hidden window, 24 calls and 94 KiB a minute, and a
  job's progress every 2 s). A tab seen again reads at once: up to seven calls (System status), up to about 100 KiB (the audit log's
  page of 100 events).
- **How many tabs of one user fit the read class** (R-API-016, 50 a second and 200 in 4 s, per session or token): only the tabs that
  are seen read, so the number that counts is the windows a person sees at once, not the tabs. A seen window of the heaviest screen
  asks 41 calls a minute, so 73 seen windows reach the class's rate; a list asks 6, so 500 do. A window seen again sends at most seven
  calls at once against the burst of 200.
- **50 users with 5 tabs each**, one window seen per user: 50 seen tabs. All on a list: 300 calls, 1,300 statements and 0.5 s of CPU a
  minute, under 1 % of a core. All administrators on System status: 1,350 calls (23 a second), 5,250 statements (90 a second) and 1.7 s
  of CPU a minute, 3 % of a core. All on a version's page whose scan waits: 2,050 calls (34 a second), 16,500 statements (275 a second),
  5.7 s of CPU a minute, about 10 % of a core. With all 250 tabs seen at once (five windows each), five times that; the version's page
  then asks 1,375 statements a second of PostgreSQL, which is the one number that would show in an installation.
- **H-1847 stays a gap**, with these numbers: a "what changed since" answer would save the idle reads (a list's 9 statements every 30 s),
  but no idle view costs more than about 130 statements a minute; the cost that showed was a fast view that stayed fast, which
  `slowingWhile` (live-refresh.ts) now steps down to 15 s after two minutes and to 60 s after ten (R-UI-213).
- **Answered calls count** ([Q-UI-1216](../spec/api-and-ui.md#q-ui-1216--a-list-others-write-is-read-every-30-s-and-a-measured-call-is-one-that-answered)):
  the audit log and the security dashboard's findings seemed to send no read while seen (Q-UI-1216); they read at their interval, and
  Angular's fetch backend aborts an answered request when the client unsubscribes, which the browser reports as failed for a large
  answer it has not marked finished. The measurement counts a call with an answer, finished or not; the findings read every 30 s now.

### Instances, one per builder

`UI_INSTANCE=<n>` (2 to 8) starts another instance of the profile beside instance 1, with its own containers, volumes, ports and
state, so that a builder renders the screens of its worktree without touching the stack someone is looking at (F-207, F-208; the
shape of the integration stack's instances, [build-and-test.md](build-and-test.md#instances-and-their-ports)).
[instance.sh](../../deploy/ui-dev/instance.sh) derives every name from the number, and every script of the profile (`up.sh`,
`config.sh`, `serve.sh`, [web.sh](../../deploy/ui-dev/web.sh), `renders.sh`, `down.sh`) and every `make ui-*` target reads it:

| | Instance 1 | Instance n (2 to 8) |
|---|---|---|
| Compose project, container prefix | `quader-ui-dev` (`quader-ui-dev-postgres`, ...) | `quader-ui-dev<n>` (`quader-ui-dev2-postgres`, ...) |
| Volumes | `quader-ui-dev_<service>` | `quader-ui-dev<n>_<service>` |
| State (certificates, secrets, key ring, `quader.yaml`, binaries) | `<checkout>/.dev/ui-dev/` | `<checkout>/.dev/ui-dev-<n>/` |
| Dev server, quader, ops, sign-in provider | 4200, 19080, 19081, 19090 | each plus `(n - 1) * 100` (instance 2: 4300, 19180, 19181, 19190) |
| The scan listener, `vuln-scanner-trivy`, its ops, its loader's ops ([scanners.sh](../../deploy/ui-dev/scanners.sh)) | 19082, 19083, 19084, 19085 | each plus `(n - 1) * 100` |
| `malware-scanner-clamav`, its ops, `malware-updater-freshclam`, its ops ([malware.sh](../../deploy/ui-dev/malware.sh)) | 19086, 19087, 19088, 19089 | each plus `(n - 1) * 100` |
| The malware scanner's containers, volumes and image | `quader-ui-dev-malware-scanner-clamav-quader`, `-clamd`; volumes `quader-ui-dev-clamd-run`, `-clamd-db`, `-clamd-tmp`; image `localhost/quader-ui-dev/quader:dev` | `quader-ui-dev<n>-…`, `localhost/quader-ui-dev<n>/quader:dev` |
| ClamAV's signatures, fetched at most once a day | `<main checkout>/.dev/clamav-signatures/`, one for every instance and checkout | the same |
| The Docker Hub account ([below](#the-docker-hub-account)) | the main checkout's `.dev/credentials/upstream-registries.env` | none, unless `UPSTREAM_ACCOUNTS_FILE` names a file |
| PostgreSQL, Valkey, S3 | 25432, 26390, 28333 | each plus `(n - 1) * 100` |

```shell
make ui-dev-up                 # in a worktree: claims a free instance of 2 to 8 (or the one it claims), its containers and .dev/ui-dev-<n>
make ui-renders GREP=...       # the claimed instance's quader, provider and dev server, seeds its database, renders
make ui-dev-down PURGE=1       # removes the instance's containers, volumes and state, nothing of another, and ends the claim
make ui-dev-up UI_INSTANCE=3   # a number of its own: refused while another checkout that still exists claims it
```

**An instance is claimed, not chosen** ([Q-UI-1044](../spec/api-and-ui.md#q-ui-1044--an-instance-of-the-ui-development-profile-is-claimed-not-chosen)):
on 2026-11-23 two builders chose instance 6 a minute apart, and the second recreated the first's containers with its own
certificates. A claim is the file `.dev/ui-dev-claims/<n>` of the main checkout, holding the claiming checkout's path; every script
of the profile reads and writes the claims under a lock on `.dev/ui-dev-claims.lock`. A claim stays through `make ui-dev-down` (the
data is the checkout's) and ends with `PURGE=1`; a claim whose checkout no longer exists is taken over by the next worktree, which
first removes that instance's containers and volumes. So is a claim whose checkout is idle, when no instance is free or when its number
is named ([Q-UI-1614](../spec/api-and-ui.md#q-ui-1614--a-claim-of-an-idle-checkout-is-taken-over)): no process has its working
directory in the checkout or names it on its command line, no file outside `node_modules`, `.angular`, `.out` and `.bin` changed, and
the claim was not used, for `UI_CLAIM_IDLE_MINUTES` (default 60). A builder that pauses longer than that without a process finds its
instance gone and gets a new one, seeded from scratch, on its next `make ui-renders`. An instance that runs without a claim (started before claims existed) is
never picked and is refused when named, since its owner is not known; `make ui-dev-down` with its number ends it from the checkout
that started it. Instance 1 has no claim: it is the main checkout's.

Instance 1 is the profile as it was before instances existed: its compose configuration resolves to the same values (the same
configuration hash), so a running stack is not recreated, and every leg of the pipeline's job `ui-layout` runs it unchanged. **Instance 1 is
refused in a git worktree**: its names and ports belong to the main checkout's stack, and before instances existed a worktree's
`make ui-renders` recreated that stack's containers with the worktree's certificates under whoever was looking at it (2026-11-20).
A worktree claims its instance; a new instance is a new database, so `make ui-renders` seeds it from scratch. The number stops at 8:
instance 9 would put the dev server on port 5000, which macOS's AirPlay receiver holds. `renders.sh` sets `UI_RENDERS_EDGE`,
`UI_RENDERS_STATE` and `UI_RENDERS_POSTGRES` of the render configuration to the instance's dev server, state directory and
PostgreSQL container, so the seed's SQL writes the instance's database.

The browser warns about the dev server's certificate until the CA is trusted. Trusting it system-wide is your choice,
not something the scripts do (macOS: `sudo security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain .dev/ui-dev/certs/ca.crt`).
The CA has no name constraints and its key lies in `.dev/ui-dev/certs/ca.key` (mode 0600): whoever can read that file
can then issue certificates your machine trusts for any host. Remove the trust entry when you run `make ui-dev-down PURGE=1`.

## Renders of every screen

`make ui-renders` renders every screen of the UI into pictures to look at: a UI change is rendered and the pictures of every
changed screen are looked at, in both schemes and at 390 px, before it is committed (hard rule 11 of
[rules.md](../projektplan/rules.md#2--hard-rules); the [checklist](ui-style-guide.md#checklist) of the style guide). A unit test or a browser
journey that checks a value is not a look at the screen. It runs locally, and Test and Release runs it on every push with its
layout checks, in parts: the job `ui-layout-fixtures` runs the checks' fixtures and the dialog states once, and each leg of the job
`ui-layout` ("UI layout checks (screens, part i of n)") renders one part of the push's screens ([Which screens a push
renders](#which-screens-a-push-renders)) against a stack of its own; the nightly's job `ui-layout` renders every screen ([Q-ARCH-1071](../spec/architecture.md#q-arch-1071--the-layout-checks-render-the-screens-in-parallel-legs-each-every-n-th-pair-of-screen-and-kind-of-user));
a finding fails the job that finds it, and neither gates a release until the first stable release ([Q-ARCH-510](../spec/architecture.md#q-arch-510--the-layout-checks-of-the-ui-run-on-every-push-in-test-and-release-and-gate-no-release-until-the-first-stable-release),
[releasing.md](releasing.md#ci)); a red run uploads its findings and the pictures of its failed screens. Decision:
[Q-UI-304](../spec/api-and-ui.md#q-ui-304--make-ui-renders-renders-the-working-tree-through-the-dev-server-signs-the-three-kinds-of-user-in-through-a-provider-of-the-profile-and-seeds-through-the-api).

```shell
make web-ci                       # once, and after a change of web/package-lock.json
make ui-layout-test               # the layout checks and the run's request tracking on their own fixture pages: seconds, no stack (also the first step of ui-renders without SHARD)
make ui-states                    # the dialogs' and the overlays' states, measured by the same checks without a stack (Dialog states, below)
make ui-renders                   # every screen, into an empty .out/ui-renders
make ui-renders GREP=repositories # the screens whose test title matches; the other pictures stay, the sheet reports these alone
make ui-renders SHARD=2/6         # the second of six parts, as the second leg of CI renders it; the same
UI_RENDERS_FORMATS=none make ui-renders   # what a push that changes no format renders: the screens of no format and each format's budget
UI_RENDERS_FORMATS=deb make ui-renders    # ... and Debian's screens whole, as a push that changes Debian's code
make ui-renders-parts-check       # the six parts against the pass of the nightly and of a push, from Playwright's lists: seconds, nothing rendered (PARTS=n)
UI_RENDERS_LOCALE=de make ui-renders            # the screens marked `de`, in German, into .out/ui-renders-de
UI_RENDERS_ENGINE=firefox make ui-renders GREP=vulnerabilities  # in Firefox (or webkit), into .out/ui-renders-firefox
UI_RENDERS_THEME=cold make ui-renders GREP=login                # in the theme Cold (every other run is Warm), into .out/ui-renders-cold
make ui-dev-down                  # when done (keeps the data)
```

**German and other engines.** `UI_RENDERS_LOCALE=de` renders the screens marked `de: true` in `screens.ts` (Set up client, the
tabs Details, Downloads and Upstream, the command menus, a tooltip, the toasts, an image's missing-data notice, the top bar's downloads panel, a version's files with the widest signature state so far, an Ansible collection's version with the strip of the most tabs and the longest German labels, the authentication settings with the longest German heading, the profile editor of the download limits with its longest help (the group Transfers), a repository's sections Malware scan and Download links, a remote's section Cache with Keep a copy held by an image gate, Settings › Signatures with its dialogs, and a server's failure on each screen that says one, its Technical details opened (`failure-…`, [server-texts.ts](../../web/e2e/renders/server-texts.ts), R-UI-214)) against a dev server that builds the German locale (`UI_LOCALE=de` of [web.sh](../../deploy/ui-dev/web.sh),
the configurations `de` of [angular.json](../../web/angular.json)) on the instance's port; `renders.sh` starts it, and refuses a dev
server that runs already in the other language (stop it first). Every walk finds its controls by their place (a selector, a test ID,
an `aria-controls`, a value) or by the message ID of their words (`ui(id, locale)` of [e2e/texts.ts](../../web/e2e/texts.ts)), never by
an English word ([Q-UI-1048](../spec/api-and-ui.md#q-ui-1048--a-german-pass-of-the-renders-for-the-screens-marked-for-it)), so a screen
joins the German pass with the flag alone: `make web-lint` reports a literal of a walk that locates or asserts words messages.xlf holds
with a different German, also inside a selector (`[aria-label="…"]`, `:has-text()`) ([walk-words-rule.mjs](../../web/scripts/walk-words-rule.mjs),
[Q-ARCH-1109](../spec/architecture.md#q-arch-1109--the-walks-of-the-renders-find-their-controls-by-place-or-by-message-id-never-by-english-words));
a literal whose English is the point (a value the page shows as the server names it, a branch's name) carries `walk-words: <why>`.
**Answers in the browser.** A walk that answers a call of the page writes the body through the helpers of
[renders/answer.ts](../../web/e2e/renders/answer.ts): `answer<'Name'>(route, body)` and `amend<'Name'>(route, change)` (the server's
answer, changed) against the schema of api/openapi.yaml, `problem(route, body)` for a refusal, `answerAs<T>`/`amendAs<T>` against the
application's own type for a read the document does not describe; `make web-lint` type-checks them, and reports a `route.fulfill` with a
body past them unless it carries `answer-untyped: <why>` ([render-answers-rule.mjs](../../web/scripts/render-answers-rule.mjs),
[Q-ARCH-1108](../spec/architecture.md#q-arch-1108--a-renders-answer-is-type-checked-against-the-apis-schemas)). A walk that shows a state
the seed does not hold calls `reloadWith` of [reload.ts](../../web/e2e/renders/reload.ts), which changes a read's answer and loads the
page again ([its wait](build-and-test.md#a-screens-loads)), or `changeAnswer`, which leaves the page as it is. The flag may name kinds
(`de: ['plain']`): the German pass renders the screen as those only, where one kind shows what the pass is for (an Ansible
collection's version, 42 pictures instead of 126, [Q-UI-1090](../spec/api-and-ui.md#q-ui-1090--a-tab-strip-takes-its-tabs-closer-before-it-scrolls)).
**The seed is the one writer.** The workers render screens side by side, so a walk that stores or deletes something changes what
another screen shows at that moment: an issuer a walk had saved stood in the list of issuers and in its docs shot (2026-12-20). A walk
answers every act it pictures in the browser, a create with the reads of the new object's page
([assistant-saves.ts](../../web/e2e/renders/assistant-saves.ts)). [writes.ts](../../web/e2e/renders/writes.ts) fails a screen when the
installation or its Bastion carried out a write (`POST`, `PUT`, `PATCH`, `DELETE`) of its pages or of its walk through
`page.context().request`. It judges once the screen has ended, so a write of the last act counts too:

| Write | Counts as |
|---|---|
| Fulfilled or aborted by a walk's handler (`answer`, `problem`, `route.abort`) | answered in the browser |
| Passed on, sent by its handler (`amend`, `route.fetch` of the write), or held (`holdCalls`) and never released | carried out by the server |
| Refused by the server (4xx, 5xx) | nothing changed; the screen names the answer in `expected` |
| A question sent with a write's method (`NOTHING_SHOWN`, each with its reason: a permission check, a preview, a dry run) | changes nothing a screen shows |

Not watched: a client the walk opens itself (`request.newContext`: [cli-login.ts](../../web/e2e/renders/cli-login.ts) starts
command-line logins, which no list shows), and a read that changes something (a download counts).
[writes.spec.ts](../../web/e2e/renders/writes.spec.ts) holds the rule on a fixture server (`make ui-layout-test`, about 0.2 to 2 s an engine).

**A walk acts on what stands still.** The run settles a screen before each picture, not between a walk's acts. So a walk names the
section it acts in by a mark of its own (a test ID, a class), never as the first of sections that come with different calls, and it
presses a control inside or below a region it has just opened or closed only after `settleAct` of
[settle.ts](../../web/e2e/renders/settle.ts) ([Q-UI-2519](../spec/api-and-ui.md#q-ui-2519--a-walk-acts-on-what-stands-still)). A `yield`
waits only at the widths its state is taken at (`states` of the screen). After its own load a walk needs no wait for motion, since a load
animates no size and no place (`load-moved` below holds that); it waits for the load's calls as before:

| Walk | Acted on | What happened (failure seen) |
|---|---|---|
| `mirrorFailures`, as plain | the first panel of the consumer view, read before the mirror's status answered | opened **Package metadata**; the gate of chain 66 at 1,024 px |
| `deletionFiles` ([trash.ts](../../web/e2e/renders/trash.ts)) | the link to a deletion's files, while its details opened | at 390 px the details moved 12 px when their opening ended (until [Q-UI-2545](../spec/api-and-ui.md#q-ui-2545--a-list-of-cards-measures-itself-with-its-closed-details-hidden)), and they move while they open; pressed before, released beside the link (CI run 50792866080) |
| `auditRows` ([audit-rows.ts](../../web/e2e/renders/audit-rows.ts)) | the pull's chevron, right after the push's row was closed | at 390 px the closed items of the rows above moved the pull 72 px about 150 ms after the close (until Q-UI-2545); pressed before, released beside it (CI run 50875856890); now it waits for the push's items to go and settles ([Q-UI-2571](../spec/api-and-ui.md#q-ui-2571--the-audit-logs-walk-opens-the-second-row-once-the-first-rows-items-have-folded)) |
| `openScripts` ([debdocs.ts](../../web/e2e/renders/debdocs.ts)) | the next maintainer script's toggle, while the script above it opened | the script above moves it down (42 px and more); `press-moved` named it; now the walk settles before each script ([Q-UI-51540](../spec/api-and-ui.md#q-ui-51540--the-walk-of-a-debian-versions-maintainer-scripts-opens-each-script-once-the-screen-stands-still)) |

**Parts.** `SHARD=i/n` (`UI_RENDERS_SHARD` of [paths.ts](../../web/e2e/renders/paths.ts)) renders every n-th pair of screen and kind
of user, from the i-th, in the order of `render.spec.ts` (the screens of `screens.ts`, each with its kinds): the parts of one n hold
each pair exactly once, differ by one pair at most, and a new screen joins one by its place in `screens.ts`, without a list to edit.
A part loads `render.spec.ts` alone (the measurements run with the whole set and their `GREP`), leaves out the checks' fixtures
(`make ui-layout-test` runs them, in CI the job `ui-layout-fixtures`) and keeps the pictures of the other parts; its contact sheet reports
its own part (below). `make ui-renders-parts-check` ([renders-parts-check.sh](../../deploy/ui-dev/renders-parts-check.sh))
lists the tests with Playwright's `--list`, once for the whole pass and once per part, for the nightly's pass and for a push's that names
no format (`UI_RENDERS_FORMATS=none`), the lists of a pass side by side, and fails on a screen in two parts or in none, on a screen of a
push's pass that the nightly's lacks and on a spec file of `renders/` that no part loads; it renders nothing, needs no stack and takes
about 4.4 s on the development machine (6.4 s before, for the nightly's pass alone and one list after the other). The job
`ui-layout-fixtures` runs it for the number of legs of `ui-layout`. The pipeline renders six parts in six legs ([Q-ARCH-1071](../spec/architecture.md#q-arch-1071--the-layout-checks-render-the-screens-in-parallel-legs-each-every-n-th-pair-of-screen-and-kind-of-user),
[releasing.md](releasing.md#ci)); the German pass and another engine take the argument too.

`UI_RENDERS_ENGINE=firefox` or `webkit` runs the same walk in that engine, its layout checks first in that engine; it is a look by
hand for a screen that draws (the severities' trend, a bar), not a job of the pipeline
([Q-UI-1049](../spec/api-and-ui.md#q-ui-1049--the-renders-run-in-firefox-or-webkit-on-demand-into-a-folder-of-their-own)).
WebKit reports two refused styles on a page served with the content security policy, and neither is the interface's: one of its own inside
every `<select>`, which looks the same without it, and the browser driver's, which hides the caret and stops animations for a picture. The
run in WebKit leaves both out. The interface writes no style attribute: `make web-lint` refuses `style="…"`, `[attr.style]` and
`setAttribute('style', …)`; a class or a `[style.x]` binding does it.
The renders run in Warm, the installation's theme unless set; `UI_RENDERS_THEME=cold` renders the same screens in Cold, a look by hand
for a change of a colour or a form, not a job of the pipeline (it adds no second to a leg). The seed sets the installation's theme
(`PUT /api/v1/system/theme`) and resets each user's own. The docs shots are Warm's: `make docs-shots` refuses Cold, and a Cold run
compares none (`SHOT_THEME` of [docs-shots.ts](../../web/e2e/renders/docs-shots.ts)). Each such run writes into a folder of its own
beside `.out/ui-renders` (`-de`, `-firefox`, `-webkit-de`, `-cold`), with its own contact sheet.

| What | Where |
|---|---|
| The pictures | `.out/ui-renders/<kind>/<screen>[--<tab>]-<scheme>-<width>.png`; `<kind>` is `plain`, `power`, `admin`, `auditor` or `anonymous`, `<scheme>` `light` or `dark`, `<width>` 1440, 1024 or 390 |
| The contact sheet | `.out/ui-renders/index.html`: the failures, the screens whose page scrolls sideways at any width and those with a region that scrolls sideways at 1024 px and wider, each with its widest element, then every screen with a row per kind and tab |
| What each picture measured | `.out/ui-renders/report.json` (how far the content and each region scroll sideways, the `offender`: the innermost element that reaches furthest past the panel's edge, hidden ones in closed sections included, not one a box between it and the panel scrolls or clips, Q-UI-2374), `failures.txt` |
| The logs of what it started | `.out/ui-renders.backend.log` (read for requests to the internet, below), `.out/ui-renders.web.log`, `.out/ui-renders.bastion.log` |
| The log of the quader a failed pass started | `.out/ui-renders-failed/backend-<UTC time>.log.gz`, the newest five: the next pass overwrites `.out/ui-renders.backend.log`, and a request that waited is found by its `time` and `duration_ms` ([renders.sh](../../deploy/ui-dev/renders.sh)) |

**A pass reports what it rendered** ([Q-UI-2157](../spec/api-and-ui.md#q-ui-2157--a-pass-of-the-renders-reports-only-what-it-rendered)).
The global setup stamps the pass with its start (`UI_RENDERS_PASS`, `startPass` of [paths.ts](../../web/e2e/renders/paths.ts)), each
manifest of `.manifest/` carries it, and the contact sheet, `report.json` and `failures.txt` ([sheet.ts](../../web/e2e/renders/sheet.ts))
count only the manifests of this pass. A grep or a part keeps the other pictures in the folder; the sheet says how many it left out
(`earlier` in `report.json`). [sheet.spec.ts](../../web/e2e/renders/sheet.spec.ts) holds it on a folder of two passes
(`make ui-layout-test`, milliseconds).

| Pass | The folder before it | Its sheet |
|---|---|---|
| Every screen (`make ui-renders`) | emptied | every screen |
| A grep or a part, in either language | kept | the grep's or the part's screens alone |
| A leg of CI's `ui-layout` (`SHARD=i/n`) | the leg's own, empty | its part: one sheet per leg |
| `make docs-shots` | kept | none written: the last pass's stays |

**What it does.** [deploy/ui-dev/renders.sh](../../deploy/ui-dev/renders.sh) brings [the packages](#the-packages-of-the-workspace) up
to date unless a dev server runs already, runs `up.sh` (idempotent), then starts what is not
running and stops only what it started: the dev server first, which builds while Quader with the sign-in provider (`serve.sh`) and
the profile's Bastion (`bastion.sh`) build and start one after the other, and it waits for the dev server last. The dev server it
starts builds once and does not watch (`--watch=false`): a pass renders the tree as it was when it began, and an edit under `web/src`
during the pass no longer reloads every open page (one reload closed the SCIM section before the snapshot of `scim-settings`; a dev
server it finds running keeps its own watch). Then Playwright with
[web/e2e/playwright.renders.config.ts](../../web/e2e/playwright.renders.config.ts):

1. **The seed** ([renders/seed.ts](../../web/e2e/renders/seed.ts), [setup.ts](../../web/e2e/renders/setup.ts)), idempotent, through
   the public API; one that fails on an instance an earlier pass seeded ends with the command that ends that instance's data
   ([older-seed.ts](../../web/e2e/renders/older-seed.ts)). As the local administrator: the projects `web-frontend`, `platform`, the empty `sandbox` and `customer-portal-release-delivery` (a long key and a long name); repositories of every
   format and class with short and long keys, some with a description, an empty one (`scratch`); the address of
   `platform/collections`, `https://localhost:4200/api/ansible/platform/collections/` (56 characters), is as long as an
   installation's with a real host name (`https://quader.k8s-main.wds18.net/api/ansible/test/galaxy/`, 57), and the long keys give
   addresses of 89 and 96; the memberships, the role `admin`
   of `ada`, the role `auditor` of `noor`, a group and two service accounts. Through the formats' own routes, with a token of the power user that is revoked
   afterwards: npm packages with versions and a README (the longest name with three versions), generic files in folders, two OCI
   images of `images` as a pipeline pushes them, a version and its commit tag `sha-…` on each manifest (`portal/web`, six images of
   16 tags, 1.4.0 also as `1.4`, `1`, `latest` and `stable`, one image only `main`, one with a branch's tag of 95 characters;
   `portal/worker`, twelve images of 26 tags, more than an opened item shows; `portal/api`, one tag; a few hundred bytes each),
   the NuGet package `Acme.Logging.Abstractions` (three versions, built as a `.nupkg` in
   `seed.ts`), the Debian package `acme-agent` (two versions, an `ar` archive of `control.tar.gz` and `data.tar.gz`) and the
   Ansible collection `acme.platform` (two versions, with the `MANIFEST.json` and `FILES.json` ansible-galaxy writes). Three
   versions of `chart-render-kit` are fetched once, so the column **Last download** has times and "Never" (R-API-065). Requests
   that meet the rate limit are sent again after its `Retry-After` (`patient`). The remotes of public registries (`publicRemotes`, no URL:
   the format's well-known upstream) are offline through the seed and online after it, as configured, and stay empty: no render reaches a
   host outside this machine (below, **No render reaches the internet**). Four of the public registries of the project `upstream`, none of them a format's default preset, are switched on
   (`switchedOnRegistries`: `ghcr`, `quay`, `ubuntu`, `debian-security`), so that its page shows some on and some off beside its two
   system repositories (R-UI-192); switching on fetches nothing, and the plain user reads those four at their level Internal. The remote `platform/image-cache` has this installation as its upstream (`platform/image-source`, under the namespace `vendor`): the seed pushes an image of two platforms there and pulls through the remote one single-platform tag, one platform of an index and an index alone, so that its rows show a known size, a size of the platforms fetched so far and one that is not known (W-24, R-API-080). The malware
   verdicts ([malware.ts](../../web/e2e/renders/malware.ts)) mark every stored part of `images`, `image-cache` and `image-source` clean
   under the seed's signatures, with no download since and one rank, so an image is decided by its lowest digest; before them, a verdict
   a real malware scanner wrote (a backend of `make ui-dev-backend` runs one) goes back to waiting and every request for a check ends. A part
   left without a seeded verdict read Unchecked, or Checked under the real signatures when the run found such a backend, and a seeded one
   turned to Recheck due under the real scanner's newer signatures or the seed's own pulls of earlier runs, so the two images' screens
   (`malware-marks-image-partial`, and the Bastion's `image-source` image with both platforms stored) showed what the instance had run before.
   The image scanning goes back the same way (`resetImageScans` of [scanners.ts](../../web/e2e/renders/scanners.ts)): every image's
   scan waits again and the image database's source row is gone, as on an instance no `vuln-scanner-trivy` has seen, so the images read
   **No database** with the render's backend, which runs no scanner; on an instance where one had run they read a grade with no findings.
   The run gives the instance its database back: the global teardown ([renders/teardown.ts](../../web/e2e/renders/teardown.ts)) writes the
   contact sheet and then asks `vuln-sync-grype-db` to run once through the API as the administrator, as **Import now** does
   (R-VULN-053), so an instance that scans images (`make ui-dev-backend`) does not wait for the task's next six-hourly slot with every image
   waiting. The task reads Grype's listing again and records the archive `upstream/scanner-grype` still holds. A job of CI (`CI` set) and
   a run that started its backend skip it: that backend ends with the run, and the next one with scanners fetches the database at its start. **Grades** ([advisories.ts](../../web/e2e/renders/advisories.ts), R-VULN-038): the profile's OSV
   source reads npm advisories from the generic repository `platform/advisory-mirror` instead of the network (`mode: repository`
   in `up.sh`, R-VULN-005); the seed uploads an archive of its own `DEMO-…` records there that affect the packages it vendors into
   `web-frontend/npm-vendor` (`matchPublicAdvisories: always`), and OSV's `CRAN` archive of the format's tests
   (`internal/formats/cran/testdata/osv/all.zip`) for `readxl` in `platform/cran-vendor`, runs `vuln-sync-osv` and waits until `image-convert-tools@4.0.1`
   is graded E with its 112 fixable findings and `chart-render-kit` is graded (the database is shared, and another worktree's seed may
   have imported its own archive since). A finding with a fix is a record whose range ends in a `fixed` event at the next version.
   `chart-render-kit` has 30 stable versions and three pre-releases of 4.0.0, the grades S to E in a cycle, about half of the
   findings of a stable version fixed in the next one, and the tags `latest`, `next` and `lts`: the package page's versions table
   (R-UI-110) with search, sort and **Load more**. So the lists hold S, A, B, C, D (and E with the counts of the owner's reference card), the internal `@acme`
   packages are N/A (claimed names), and the images are N/A (the profile cannot scan an image: no analyser on the host, so an
   image's end of life, the C at best, is shown by the unit tests only). **Runtimes' end of life** (`syncEndOfLife` of
   [seed.ts](../../web/e2e/renders/seed.ts), R-VULN-056): the profile's source `eol` reads the same mirror repository; the seed uploads the
   unit tests' cut of endoflife.date's document there ([testdata](../../internal/vuln/runtimeeol/testdata/products-full.json)), runs
   `vuln-sync-eol` and waits until `stream-buffer-legacy@1.4.2` (`engines.node` `^14`) grades C by it. `date-format-lite` and
   `stream-buffer-legacy@1.0.0` declare a supported Node.js, `tar-stream-lite` an ended one beside its D (a Bastion's page of it), the
   first version of `Acme.Logging.Abstractions` targets `net6.0`, and `acme.notes` declares ansible-core `>=2.9,<2.11` (N/A, the fact
   beside it). **Malware** ([renders/malware.ts](../../web/e2e/renders/malware.ts),
   Q-UI-881): no scanner runs in the profile, so after the content the seed uploads the files of `web-frontend/assets/quarantine` (one
   of them the same bytes as a file of `customer-portal-release-delivery/signed-release-artifacts` and of `platform/advisory-mirror`)
   and publishes `@acme/build-helpers` (four versions) to `npm-internal`, makes `npm-internal` strict (`malware.onlyChecked`), and writes
   by SQL the verdicts of those files (clean, infected with a long signature in an archive's member, unscannable, failed), two releases
   by the auditor, the signature database in use and two scanners; a file without a row waits ("Checking"), as every other file of the
   seed does. The installation's switch stays off: the switch on, a stale or missing database and the scanning off are the real answers
   changed in the browser by the walks of the malware screens. **Scanner replicas** ([renders/scanners.ts](../../web/e2e/renders/scanners.ts),
   R-OPS-048): the profile runs no scanner pod, so the seed writes by SQL two ready image scanners (one busy) that hold no database yet,
   two ready malware scanners with the database in use and one malware scanner of a release with a long name that waits for its first
   database, with their heartbeat a day ahead (a run outlasts `system.heartbeat_stale_after`); "no scanner reported" and the profile's own
   answer (the role `all` runs no scanner pod) are the walks of the System page, the malware settings and the advisory sources. The
   database each image scanner's pod holds is answered in the browser (`trivyDatabases` of `scanners.ts`, Q-UI-915), because the list
   names the build time only for the database in use and the profile fetches none: one pod on the database in use, one on an older one,
   one ready without one and one that starts (`…-scanners-databases`), and every pod on the database in use (`…-scanners-current`).
   **Three roles** ([renders/role-replicas.ts](../../web/e2e/renders/role-replicas.ts), R-UI-277): the profile runs one replica of the
   role `all`, so `admin-system-roles` answers the replicas and the role counts in the browser with three, two and four replicas of `api`,
   `packages` and `worker`, names and nodes of different lengths: the owner's page, whose tables and the scanner kinds' share their lines. **ClamAV definitions**
   ([renders/clamav.ts](../../web/e2e/renders/clamav.ts), R-UI-187, R-UI-188, R-UI-194): the seed switches **ClamAV definition updates**
   of `upstream/clamav` on at Public, so that its client setup is the server's and the plain user reads it; only the database task writes
   the repository, so the walks answer its packages, versions and a version's details in the browser (three databases, a daily in use with
   the one before it and a history row, a bytecode 8 days old) and change the switch's state (off, on, on at Internal where Public is not
   allowed) in the answers of the upstream list and item. **A Bastion** ([renders/bastions.ts](../../web/e2e/renders/bastions.ts),
   R-BAS-007): the registration `dmz-berlin`, created through the API, with the contact of one replica written by SQL as a handshake
   leaves it (the profile runs no Bastion), distributing `npm` and `images` of the main project, so that Set up client offers it under
   **Install from** and answers its snippets (`setup-npm-bastion`, `setup-oci-bastion`) and their panels offer it as **From**; the
   Bastions page's empty state and its other registrations are answers of its walk.
2. **The three kinds of user** of [R-UI-067](../spec/api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)
   and the auditor of the security dashboard (R-UI-158) sign in through the provider; their sessions are kept in
   `.out/ui-renders/.auth/` for the run:

   | Kind | User | Grants |
   |---|---|---|
   | `plain` | `sam` | `reader` of `web-frontend` and `platform`; no system role; holds one personal token `laptop`, so the token pages show a list and **Revoke all tokens** |
   | `power` | `priya` | `owner` of `web-frontend`, `developer` of `platform`; publishes the seed's packages |
   | `admin` | `ada` | the system role `admin`; member of no project |
   | `auditor` | `noor` | the system role `auditor`; member of no project; the security dashboard's screens (`security…`), the auditor's read of the admin area's malware settings, the usage and the limits. Its cases ran from 2026-11-20 on: before, the run's configuration had no project for the kind, and they were skipped without a word |
   | `anonymous` | nobody | the sign-in and signed-out screens |

   The local administrator itself is not rendered: it signs in only through the local form and seeds the data.
3. **The screens** ([renders/screens.ts](../../web/e2e/renders/screens.ts)): every route of the app with the seed's parameters,
   each with the kinds of user that reach it. For each width the screen is loaded, then every tab of it (`role=tab` inside
   `main`) is opened in turn; each view is taken light and dark (`prefers-color-scheme`, which the app follows while no theme is
   stored, the theme button's "Follow the system"). A view is taken when the pointer has left it and no call of the app's API has been open and no finite animation has run for 400 ms (at most
   15 s; looked at every 100 ms, a call that began and answered between two looks counts, from the page's own count of its calls;
   a new document drops the calls of the one before it when it commits, not when its navigation begins: the old document
   sends on until then, and Chromium cancels what it left open without a word to the run; a call carries the document that began it,
   since Firefox reports a new document's first call before its commit; a navigation inside the document keeps
   them, [requests.ts](../../web/e2e/renders/requests.ts), proven on pages of its own by `make ui-layout-test`). After a screen's load
   once its calls and files have ended and its first paint is gone, and after a walk's act or a tab's click, a view whose document
   stood still for three frames, with no timer due within 500 ms, no idle callback, no call begun or open and no file of the page
   loading, is taken without those 400 ms (`settleLoad` and `settleAct` of [settle.ts](../../web/e2e/renders/settle.ts),
   [build-and-test.md](build-and-test.md#a-screens-loads), [build-and-test.md](build-and-test.md#a-walks-acts)). The window grows by what the content panel hides (the one thing of a page
   that scrolls, R-UI-215) and what a box or a navigation column that keeps a scroll of its own hides, so a picture shows the whole length; not for a boxed list that `inner-scroll` allows (framed, at most 24 rem high), which keeps its height whatever the window's (the profile's usage table grew to the cap of 16,000 px before). The dark picture is taken in the window the light one grew to, since the two schemes have one layout, and the window shrinks back once without a wait of its own: every picture follows a `settleAct` or a `settleLoad`, which waits for what the shrink began ([build-and-test.md](build-and-test.md#the-shrinks-wait)). A resize that grows the window waits for the screen as a view's load does only when it began a call (counted in the page, `watchCalls` of requests.ts) or one is open; otherwise until the document changed in none of three frames in a row (`resizeAndSettle` of [settle.ts](../../web/e2e/renders/settle.ts)): a change of the window's height begins no call of the app, whose breakpoints are widths ([build-and-test.md](build-and-test.md#the-render-walks-resizes)). It does not grow while a pane of the overlay container holds content (a dialog, a drawer, a menu, a tooltip): such a state is pictured and measured in the window a person has, where a dialog's body scrolls and a drawer is the window's height ([Q-UI-1171](../spec/api-and-ui.md#q-ui-1171--a-state-with-an-open-overlay-is-pictured-and-measured-in-the-window-a-person-has)). A walk that pictures a tooltip focuses its element or pins the bubble: a hovered one closes when the pointer leaves, before the picture ([settle.ts](../../web/e2e/renders/settle.ts)); a focused one stays, also where the pointer that `settleAct` moves off the screen passed over it (until 2026-12-22 that hid it, and the window grew to the page without the bubble: Chocolatey's terms note at 1,440 px). A flow is a screen with a `walk`: the creation form is walked for OCI, npm, Ansible, NuGet and Debian,
   local, remote and virtual, as the power user in a project and as the administrator in the admin area: as it opens, with two
   members for a virtual repository, with Advanced settings open, and with the key's error (`new-<format>-<class>-…`); the format
   chooser as it opens and with a search that leaves no tile (`repository-new-…`); nothing is created. A repository's settings are
   taken as they open and with every section opened, the fold **Wiki visibility** too (`…-sections-…`), and once with a change of
   the levels that the walk refuses in the browser, so that the server's answer stands under each level's group
   (`repository-settings-visibility-refused-…`, R-UI-055); nothing is saved. An OCI and a Debian remote's list after a mirror pass
   (`repository-oci-mirror-filled`, `repository-deb-mirror-filled`, the walk `mirrorFilled` of [renders/mirror.ts](../../web/e2e/renders/mirror.ts),
   W-24, [Q-UI-1092](../spec/api-and-ui.md#q-ui-1092--the-rows-a-mirror-pass-filled-are-rendered-from-answers-changed-in-the-browser)):
   no pass runs on the render stack, so the list's answers are changed in the browser, each row and version shaped as the server answers
   one of the format's seeded repository (`image-cache`, the long Debian key; an image's version as the opened item reads it, by content,
   in the server's tag order with its other tags as `aliases`) with the values a pass leaves: long tags and names, a count
   of 214, partial sizes and one not known, 0 downloads where no client fetched, the row of the most versions opened. Every list
   with a filter drawer is taken as it opens and with the drawer open (`<screen>-filters-…`, the walk `filtersOpen`), and the
   repositories, the packages, the findings and the users once more with filters set through the drawer (`<screen>-chips-…`:
   the chips beside **Filters**, at 390 px more than fit); a list whose only filter is the name is taken with a text in its search
   (`<screen>-search-…`, the walk `searched`). The scrollbars are shown, as on a desktop with a mouse, also on a Mac whose
   setting lays them over the content (`shownScrollbars` of [paths.ts](../../web/e2e/renders/paths.ts); below 600 px they take no room, as
   on a phone, on every load of the page, a walk's own too), and before the window grows each picture's regions are measured once more,
   sideways (a boxed list taller than its box has its scrollbar beside its rows then, which takes their width) and for `inner-scroll`. The page's panel keeps its
   scrollbar's room whether it scrolls or not (R-UI-215), so the grown window of a picture has the width a person's window has.
4. **A failure is loud.** A screen fails when it shows an error notice, when a call of the app's own API (`/api/`, `/auth/`)
   answers 4xx or 5xx, when the console reports an error or a warning of Angular's or `@angular/aria`'s own development checks (an
   `NG0…` code, and aria's `Violations found on element` with the violations that follow it; other warnings are no failure), when its
   walk or a tab stops (`stopped at <width> px: …`, with the
   pictures it took so far), when the server carried out a write of its page or walk (**The seed is the one writer**, above), or when a
   layout check finds a defect (below); the pictures are taken first. Playwright lists the
   failures and exits non-zero; `failures.txt` has one line per failure, the contact sheet marks the rows and lists the layout
   findings at its top. A screen whose normal state includes such an answer lists it in `expected` of `screens.ts` with its reason; a
   walk that answers a failure in the browser to render an error state (`repositories-unavailable`: the shared error notice in each of
   its states, with **Retry** for a 503, with the server's sentence, the request ID and **Copy** for a code the app does not know, and
   the app's own sentence for a 403, G5-20) names that notice in `notices`. The row menus of the lists that have one are taken open
   once each (`…-menu`, the walk `rowMenuOpen`: a project's and every project's repositories, a service account's technical tokens, an
   endpoint's rules, the registries of upstream), and a tooltip once (`profile-tokens-tooltip`: the token's **Rotate** focused, in German too, Q-UI-1065); no walk takes every hover. Every load of a screen is a first visit: the **Details** a walk opened at the width before
   are not reopened from the browser's memory (Q-UI-967), unless the walk sets `KEEP_OPEN` for its next load
   (`file-details-remembered`). A screen whose lists keep the form of a table from 1,024 px on whatever they hold names them in
   `tables` (a selector inside `main`; the signatures' screens, Q-UI-969; the audit log, the findings, the malware finds, the rules of the download limits and a version's files, Q-UI-997 to Q-UI-1002): one that stands as blocks there is the finding `stacked` (every format's table of versions, `versionList`; `package-nuget-widest-row` with the widest German row; every list of packages, `packageList`, `repositoryItems` of [descriptions.ts](../../web/e2e/renders/descriptions.ts) and the search's `searchHits`, Q-UI-1702). An allowed finding may carry a bound (`atMost`, the most px its measurement may say): the exemption of a code block ends at 4,000 px, so a block of a value no page should print whole fails its screen (Q-UI-995).

   **A quader without scanners.** Every screen and docs shot is of a quader that runs no scanner (`UI_SCANNERS=0`, the one
   `renders.sh` starts): the seed's files read "Malware unchecked", the dashboard **Degraded**. A quader of the instance found running
   with its scanners (`make ui-dev-backend`) scans the seed during the pass, so `renders.sh` refuses it when its scan listener or a
   scanner answers on the instance's port; `UI_SCANNERS=1` accepts it for the renders, never for `make docs-shots`
   ([Q-UI-2570](../spec/api-and-ui.md#q-ui-2570--the-renders-and-the-docs-shots-are-of-a-quader-without-scanners-one-with-them-is-refused)).
   The pass runs `up.sh` with its own `UI_SCANNERS`, so a fresh instance renders with no hand edit and its `quader.yaml` is the pass's
   ([Q-ARCH-1516](../spec/architecture.md#q-arch-1516--a-pass-of-the-renders-writes-the-instances-quaderyaml-without-scanners)).

   **No render reaches the internet** ([Q-UI-2149](../spec/api-and-ui.md#q-ui-2149--no-render-reaches-the-internet-and-a-pass-whose-quader-asked-a-host-outside-the-machine-fails)).
   A public remote is online after the seed, so a call of its tab Upstream that no walk answers went to the public registry, and the
   screen failed only when that registry was slow (`repository-ansible-upstream-readme`, a 504 after 36 s). Once the screens are rendered,
   `renders.sh` reads the log of the quader it started for upstream requests (`upstream request completed`) to a host other than
   loopback or `localhost` and fails the pass on one, naming the request and the API call that asked it
   ([render-egress.mjs](../../web/scripts/render-egress.mjs)). A walk answers such a call in the browser; a screen whose first load
   already asks the upstream names its answers in `answers` of `screens.ts`, which are routed before every load. A backend the run found
   running is not read. The quader `renders.sh` starts refuses every address but loopback (`UI_LOOPBACK_ONLY=1` of
   [config.sh](../../deploy/ui-dev/config.sh),
   [Q-UI-2381](../spec/api-and-ui.md#q-ui-2381--a-quader-the-renders-start-reaches-no-host-but-this-machines-and-a-screen-whose-call-it-refused-fails)):
   a call no walk answers is answered 502 `egress_denied` at once, and the screen fails with the call and the host, whatever it expects
   ([egress.ts](../../web/e2e/renders/egress.ts)).

   | What asked the internet | Answered by |
   |---|---|
   | `galaxy`'s tab Upstream: its first level, Galaxy's namespaces, as it opens and in the README walk | `readmeTab('ansible')`, `answerGalaxy` as `answers`; `upstream/levels` in the README walks |
   | `nuget-org`'s tab Upstream: its capabilities, nuget.org's service index, as it opens | `readmeTab('nuget')` as `answers` |
   | An image's dry-run copy into `base-images`, which shares `containers` with the Docker Hub remote (R-REPO-048) | the walk copies into `image-source` |
   | The teardown's run of `vuln-sync-grype-db` | skipped for a backend the run started |
   | `npmjs`'s package `gitlab-ai-provider`, read again by the tab's refresh in the moment a walk had removed its answers and not yet added the next ones (nightly run 49678236850) | `replaceRoutes` of [routes.ts](../../web/e2e/renders/routes.ts) in `answerNpm` and the README walks' `answer`: the new answers first, then the old ones go; a walk that ends on an upstream's answer leaves the page first (`leaveRoutes`), [Q-UI-2176](../spec/api-and-ui.md#q-ui-2176--a-walk-replaces-its-answers-with-no-moment-without-them) |
   | The build of the virtual `gems` when the seed puts its member `rubygems` online: the `versions` of a remote member that stored none (R-GEMS-020) | the remote stores the `versions` of `gems-local` while the seed runs (`seedRubygemsVersions` of [rubygems.ts](../../web/e2e/renders/rubygems.ts), `filledFrom` of [seed.ts](../../web/e2e/renders/seed.ts)) |
   | `npmjs`'s package `lodash`, the README walk's lookup at 1,024 px, which its route did not answer for 15 s (CI run 50255785821, part 3) | not known ([H-4189](../spec/api-and-ui.md#h-4189--why-a-call-a-walk-routes-went-unanswered-and-reached-the-server-is-not-known)); since Q-UI-2381 refused, and the screen fails with the call |

5. **The layout checks** ([renders/layout.ts](../../web/e2e/renders/layout.ts), R-UI-170 to R-UI-176,
   [Q-UI-682](../spec/api-and-ui.md#q-ui-682--the-render-run-measures-the-layout-in-the-page-and-a-finding-fails-the-screen)) measure each
   picture's page once (one `page.evaluate`, in the light scheme: the dark one has the same layout; `contrast` and `picture` in both). A finding is a line
   `layout <check> (<width> px, light[, <state>]): <element path> "<its text>": <what was measured> (and N more like it)` (its text
   without an icon's glyph name and without a comment, such as the `container` anchor Angular leaves for a block) in
   `failures.txt` and in `report.json` (`findings` of each shot). A finding that is right as it is goes into `allowed` of
   `layout.ts` with its reason (`allowedFindings` in the report), matched by its check and by patterns of the screen, the element, its text
   and what was measured (`detail`: the list of every project's repositories may build its action cells two ways, a system
   repository's row having no **Set up client**, Q-UI-896, and no third); a check is never switched off. An allowed finding names its
   element by its place (the screen and the path of `what`), never by the words it shows: the German pass renders the same screens,
   and the exception of `policy-new` that matched "Add selector" reported "Selektor hinzufügen" as a defect.

   <details>
   <summary>The checks, what each catches, and what it does not see</summary>

   | Check | Catches | Blind spots |
   |---|---|---|
   | `off-line` | A control or an icon (a button, a link in the form of a button, a check box, a radio button, a switch, a select, a text field, a badge, a status, a chip, an avatar, a project's mark, a format's or a visibility level's icon, a grade's shield, a copy button, a `.picture`, a glyph of the icon font; a unit inside a unit is the outer one: the glyph of a button is the button) whose middle is more than 1 px off the middle of its text's first line, measured on the line's text in the face of its block, so that a value in the system's monospace face that starts the line does not move it (R-UI-175, Q-UI-722). Its text is the nearest text of its row: the next sibling with visible text outside every unit, else the previous one, else the same among the siblings of its parent and so on, up to a table's cell; what is a row is read from the layout (a flex row, a grid's row, running text), Q-UI-721. The owner's row of 2026-11-19 (the button that opens an image's row 8 px under its name) | The exceptions of Q-UI-724: a unit laid out above or below its text (a flex column, a grid's other row, a block of its own); a unit in a grid's cell with another cell between it and the text (a top bar's actions and its name); a unit after its text may stand on its last line; a picture (avatar, mark, shield, `.picture`) 1.5 lines high and more may be centred on the first two lines or on its whole text; a unit beside a framed box (a code block, a list box) stands on the box and is not measured. Not measured: an image (`img`, `svg`) that is not one of the units, a unit positioned out of the flow, a text drawn by CSS (`::before` content, a stacked cell's column name) |
   | `icon-apart` | An icon, a mark, an avatar, a shield, a check box or a copy button that shares no height with the line of its text (the same search as `off-line`; in a wrapping row or in running text, one that the row moved to another line than its text): W-3's key under its visibility icon, the jobs' state, a hash's copy button under the hash. Since R-UI-175 every control is measured too, against its text's middle by `off-line` | A control that a wrapping row moved to its next line (a toolbar at 390 px) and a unit with a word of its own (a badge, a status, a chip) that wrapped like a word |
   | `broken` | More than one line box in what stays on one line: a status or badge (`.badge`, `span.ok`, `span.warn`, `span.bad`), a chip, a button's label (the toggle of an inline fold, `button.inline-toggle`, too: Q-UI-810), a tab, a list's header (not one that may wrap, `th.wrap-label`, nor its sort button, which is measured for a word broken inside itself as a cell is, Q-UI-1666; such a header over a column of figures, `th.num`, is no number either), a `time`, a cell or row header marked `translate="no"` (its `.secondary` line left out), `td.num`, a format, a class, a level; and a word of at most 16 letters and digits in a list's cell or in a fact's value (`dl > dd`) broken inside itself (the audit log's "Platfor" / "m enginee" / "ring"); a stacked row's column name broken inside a word (Q-UI-1068: "Veröffentli" / "cht"), measured letter by letter in the span that stands in for the name; in a fact's value a longer token too where the term's column took more room than the value (G4-10: "3rdpartylicenses.txt" beside "Licences of the bundled software" at 390 px) | A name that may break beside its icon (`.icon-name`, Q-UI-425), a key a list lets break (`wrap`, `wrap-name`), a row header of a stacked table, an identifier of a stacked block longer than its field's column of values (measured: an image's media type at 390 px, Q-UI-1050), a `button.link` (a row's name in the look of a link), a relative time and its date in brackets on two lines (Q-UI-431), a sentence (`p.warn`), the tables of a document (the manual, a guide); a longer token broken where it must (Q-UI-425), a word broken at its soft hyphen (each letter by its last box, Q-UI-2583), the text of `code`; the toggle that is a section's heading (`h2 > button.toggle`) wraps as a heading does and is not measured; the toggle of a script's row on an RPM version's page (`button.inline-toggle.named`), named by what a trigger watches, is measured and in `allowed` |
   | `row-offset` | A cell of any table's row, head and body (R-UI-172, R-UI-176), whose first text line has its middle more than 1 px off the middle of the row's name; a cell without text by each of its controls (an action cell, a check box's cell); a cell whose first control stands on a line of its own above its text by that control (a state's badge with the rule or a link under it, Q-CUR-157); a row that stands as a block on its first line (the name and the actions); a header that may wrap by the first line of its sort button's label (Q-UI-1666) | The second and later lines of a cell; a stacked row's later lines (each a fact with its column's name, `stacked-place`, `stacked-offset` and `label-apart` measure them); a control in a cell with text, which `off-line` measures against that text; the tables of a document (`.readme`) |
   | `stacked-place` | In a data table that stands as blocks, a field that does not stand at the same place as the list's other fields (R-UI-174, Q-UI-1050): its column's name more than 1 px off the x where the list's names start, its value more than 1 px off the x where its values start, or two fields of a block on one line. Side by side, as many to a line as fit, "Format" stood beside "Project" in one block and beside "Class" in the next (T-25's renders, 2026-11-23). The name is measured by a span of its text with the box of its pseudo-element; the value by its first text or its first box without text of its own (a control, an icon, a meter's bar), in reading order. A row's check box (a cell of the box alone, native or `<quader-checkbox>`) that does not stand before the name on its first line ([Q-UI-2355](../spec/api-and-ui.md#q-ui-2355--a-rows-check-box-stands-at-its-cards-head-whichever-control-draws-it): it stood under the token's name in Tokens of the admin area) | A fact without a column's name (`stackLabel: false`, a download), which takes a line of its own across the block; the first line of a block; a table that stacks by its own rules |
   | `stacked-offset` | In a data table that stands as blocks, the facts side by side on one line of a block (`td[data-label]`, its column's name drawn before the value) whose names' middles are more than 1 px apart (Q-UI-762): an ended token's "Ended" with two lines centred against "Limit" and "Last used" stood a line above them. The name is drawn by CSS and has no box: for the measurement it is replaced by a span of the same text in its place (an inline box of a block cell, an item of a flex cell) and put back in the same task. A mark of no width beside the name, the first form, wrapped to a line of its own in a flex cell (a class with its icon) and reported a visibility level 2.5 px off a neighbour it did not share a line with (the full render run of 2026-11-19) | The first line of a block (the name and the actions, `row-offset`'s); a fact without a column's name; a table that stacks by its own rules; a value's own middle against its name's |
   | `label-apart` | In such a block, a fact whose value starts below its column's name, on a line of its own, though the value's first piece would fit beside the name (Q-UI-762, Q-UI-763): the overview's meter under its "Now", a CI issuer's one audience in a block of its own, an import's inline fold of messages. The first piece is measured: the first word of the value's first text, or its first box that does not break inside (an inline-block such as a link of a table, a picture, a control); the room is the block's width less the cell's padding and its name | A value whose first piece is wider than the room beside the name starts on the next line by right: a media type that does not break, a repository's long key as a link of its own box. A value meant to start on a line of its own has no other allowed form: give the cell a layout that keeps the name on the value's first line (`td.meter-cell`) |
   | `facts-apart` | In a list of facts laid out as a grid (`dl`), a term and its value side by side whose content boxes start more than 1 px apart (R-UI-175): the mirror status at 390 px in German put each value 8 px above its term, its two columns kept under the narrow lists' rule that sets a space above each term (2026-12-03) | A term above its value (one column); a list that centres its rows or aligns them by baseline; a list of facts not built as `dt` and `dd` in a grid (a flex row, a table) |
   | `copy-apart` | A field's joined copy button (`quader-address-field`) and a snippet window's (`quader-code-window`) in one section that end on the same edge within 1 px, whose buttons' centres stand more than 1 px apart (R-UI-175): the ClamAV setup's lines centred their buttons 16 px inside the edge, its windows 21 px (2026-12-03); the window now has no end padding and a copy button 2 px narrower for its border | Fields and windows that end at different places; a copy button outside a field or a window (a table's, a fact's) |
   | `facts-lines` | Lists of facts (`dl`, terms beside values) that are children of one element and stand one under the other whose values start more than 1 px apart (the owner's rule of 2026-11-29): the mirror status's groups, each as wide as its own longest term, put the values of Grenze at 163 px and the others at 187 px (2026-12-03). Built right, the lists are subgrids of one grid. Inside a `.fact-groups` the lists of its blocks count too: a signature report's "Herkunft" stood at 131 px, its signature's facts at 185 px (2026-12-04) | Lists in different elements (two panels, two cards) outside a `.fact-groups`; a list in a fold or a table row inside one (its own section: an image's platform opened in its row); lists side by side; a list whose terms stand above their values |
   | `name-over` | In such a block, a fact whose column's name runs into its value on the line they share (R-UI-174): the name ends more than 1 px right of where the value starts. A stacked row's name in a number's cell (`td.num`, nowrap) inherited `nowrap` and ran over its figure at 390 px (a place's usage, 2026-11-26). The name is measured by the span of `stacked-offset`, which takes the name's `white-space` as well as its box | A value that starts on a line of its own under its name (`label-apart`'s) |
   | `joined` | The button joined to a field (`quader-address-field`: an address or a one-line command with its copy button) whose top or bottom is more than 1 px off the input's (R-UI-175): the line rule's margins on the joined button made it 48 px beside a field of 32 in an opened row | A button joined to a field by other markup than the address field's |
   | `row-actions` | The `td.actions` cells of one table built different ways (a menu, a word, an icon, counted per row) | Action cells without the class `actions`; two rows that differ by permission show as a finding and are allowed by reason |
   | `cell-overflow` | A cell's text or icon in a table that stands as a table whose right edge reaches past its cell's (R-UI-173): content that claims a least width of 0 (a grid column of `minmax(0, 1fr)`, a flex item of `min-inline-size: 0`) lets the table make its column narrower than its longest word, and the word runs under the next column's value (the System page's replicas at 1,280 px, 2026-11-23: "worker" under the heartbeat). The text measured is each text node's own boxes, so a word that runs past the box of its element is found | A table that stands as blocks; a text that a box inside the cell clips or scrolls (an ellipsis is `clipped`'s), a unit positioned out of the flow (a menu, a tooltip) |
   | `card-overflow` | In a card of a data table that stands as blocks, or in any box with a border seen on both sides (a card, a panel, a fieldset; [Q-UI-2594](../spec/api-and-ui.md#q-ui-2594--the-render-check-card-overflow-measures-every-framed-box)), a text, a unit or a framed box whose edge reaches more than 1 px past either side of the card's frame, its padding box (R-UI-174, [Q-UI-2375](../spec/api-and-ui.md#q-ui-2375--the-render-check-card-overflow-measures-a-cards-content-against-its-frame)): a signing key's "14.12.2026 23:38:36 (Mo.)", kept on one line, stood 7 px past its card at 390 px in German (Q-UI-2370); the card stands in the panel with room, so `sideways` did not see it, nor **Löschen** past a Bastion's card. Each text node's own boxes are measured, and the outermost unit; the one that reaches furthest is named, once per card | A text past its cell in a table that stands as a table (`cell-overflow`'s); a control, and a box that scrolls or cuts its own content; a card without a border; a text or a unit that a box inside the card clips or scrolls (`clipped`'s and `cut`'s) or that is placed out of the flow; a row of one cell across the list (an opened row's expansion), which has no frame |
   | `clipped` | Anywhere on the page, the shell included: a text cut with an ellipsis, or a read-only field's value cut (an address, a command; the field and its joined button measured as one), where the box that holds it has the room for the rest beside it, up to the next element on its line, its own or a box's it ends (a copy button beside a cut digest holds its room, the remove button a squeezed chip's value; a host of `display: contents`, the deprecation mark beside a suggestion's name, by its first child's box); the gap of the flex or grid row they share (a squeezed filter chip's text before its remove button) and the padding of a box the text fills to its end (a badge as wide as its cell) are spacing, not room | A text cut by `overflow: hidden` without an ellipsis; a cut where the room is in a neighbouring column rather than the cell (a file's hash at 24 characters); a field the user types into, which is as wide as its expected input (R-UI-085) and scrolls a longer value |
   | `label-cut` | Anywhere on the page, the shell included: the words of a control (a chip, a button, a tab, a link, an option, a menu item) cut by an ellipsis, with or without room beside them (R-UI-171, [Q-UI-2412](../spec/api-and-ui.md#q-ui-2412--a-filter-chips-name-is-never-cut-and-the-renders-find-a-controls-words-cut-by-an-ellipsis), [Q-UI-2416](../spec/api-and-ui.md#q-ui-2416--the-checks-clipped-and-label-cut-measure-the-whole-page-and-a-cut-link-or-option-offers-its-whole-text)): words whose whole text neither a title nor a tooltip's description of the control offers, and a filter chip's name (`.chip-label`) cut by an ellipsis of its own or reaching into the place of the one that cuts its chip. The audit log's chip "Outcome: maybe" stood as "Outco…" at 1,440 px, its whole text in the tooltip and its row's room taken by the search beside it, which `clipped` passes; the project switcher's name, its panel's names and the search's suggestions stood cut without a title | A name or a value cut in a control that offers its whole text (the design: a version in its switch, a principal's chip, a squeezed chip's value, a recent repository's key in the sidebar); a cut in what is no control (a breadcrumb's step, which wraps; a cell's text); a cut without an ellipsis (`cut`'s) |
   | `field-apart` | Two controls of a form that follow each other as siblings, stacked (a field, a check box, a `fieldset`; a line of the assistant that shows nothing between them left out), whose later one starts less than the form's rhythm of 12 px (`--quader-space-3`, half a pixel spared) below the earlier one's last pixel, without what floats over the form, such as an open list of suggestions ([Q-UI-2451](../spec/api-and-ui.md#q-ui-2451--a-check-box-or-a-group-that-a-field-follows-keeps-a-fields-room-before-it), [Q-UI-2566](../spec/api-and-ui.md#q-ui-2566--field-apart-holds-the-forms-rhythm-of-12-px)): New user's select against the box **External user** (the owner, 2026-12-20) | Two check boxes of one group; controls side by side |
   | `box-apart` | An action or a box less than 12 px (`--quader-space-3`, half a pixel spared) below the list or the card before it, two boxes of one kind less than 8 px apart, or a line of text less than 4 px below ([Q-UI-59600](../spec/api-and-ui.md#q-ui-59600--box-apart-measures-the-space-under-a-box-that-draws-its-edge)): **Re-encrypt now** against the list of key IDs (2026-12-17). The box before is a data table or a block framed above and below; what follows is the next block shown, also across the components the two stand in. A button `on-line` is measured from its line; a section's rule is one line with a table's last | A list without an edge (a `dl`, a `ul`); what a wrapping row puts under the box; what follows a region that scrolls over the box; a line of text at 4 to 12 px that is no note of the list |
   | `switch-apart` | The switches (`[role="switch"]`) of one column of a table, in its own rows, whose tracks start, or whose boxes (the track's parent) are wide, more than 1 px apart: a switch before a word of its own width in a column aligned to its end (Upstream registries, the owner on 2026-12-03), a spinner after the track while it saves | A column with one switch; a switch hidden or in a nested table |
   | `column-lines` | Two data tables shown as tables, in the page or in one overlay, whose headers read the same in their first n ≥ 2 columns (their words without icons) and whose shared columns but the first, or the column after them, do not start at the same x within 1 px (R-UI-277): a table per role on the System page, each laid out by its own values (the owner, 2026-11-29), or a role's table beside a scanner kind's. Two such tables that do not name one `group` are found whatever their widths: tables of no group line up only while their values happen to be equally wide | The first column, which starts where its table does (an indented section's table starts further right); a table that stands as blocks, or in a block of a stacked list; tables whose headers differ in their first two columns; a table marked `data-lines-own`, and one marked `data-lines-columns` beside a table of other columns (its group's shared lines did not fit) |
   | `column-side` | In a table that stands as a table, a column whose header stands at one side (its `text-align`: a figure's `th.num` and a `th.end` at the end, the rest at the start) and a value of it that stands at the other: its content (text, controls, boxes without text, a box drawn without words such as a meter's bar, an inline box that keeps its width such as a switch) touches that side of its content box within 1 px and not this one (R-UI-172, [Q-UI-2155](../spec/api-and-ui.md#q-ui-2155--the-render-check-column-side-compares-a-headers-declared-side-with-where-its-values-stand)). The finding names the table by its caption and the column by its header: the trash can's sizes at the start under **Size** | A value as wide as its column, or centred (no side); a column whose header shows no word (an action's, a check box's) or is centred; a table that stands as blocks; a row with a cell across columns |
   | `cramped` | In a table that stands as a table, a short text (at most 40 characters, a `.secondary` line left out: a summary, a count with its unit) in two or more lines while the other columns have together the room its one line needs and no row uses it: a column wider than its widest content in every row, its head included, which only a set width makes (W-5's grade "3 findings ·" / "0 fixable" at 1,024 px beside such a column; [Q-UI-1060](../spec/api-and-ui.md#q-ui-1060--what-a-layout-check-can-hold-of-the-render-sets-blind-spots-and-what-stays-to-the-eye)). The one-line width is measured with the cell set on one line, undone in the same task | A text longer than 40 characters (a name, a sentence, which wrap as prose); room a column leaves that a row of another table of its group (R-UI-277) uses; lines a cell keeps when it is set on one line (a mark laid out under a time, the sessions' "This session"); a short value in a column that also holds a long value that wraps (an owner's path: the short ones wrap at the column's width as the long ones do); room in a column that has a wrapped text of its own; the room a column of relative times or of stamps keeps for the widest one (Q-UI-1069, Q-UI-2145); a table that stands as blocks, and a row with a cell across columns |
   | `empty-cell` | A cell of a table with a head (`table.data`) that shows nothing (R-UI-146, Q-UI-561): a cell without a value is the dash, heard as "None"; empty, it reads as not loaded. The start page's **Your role** was empty for an administrator who is a member of no project (2026-11-23) | The cell of a column whose header is for assistive technology only (an action, a check box, a download), which a row without that action leaves empty; `td.actions`; a cell across the row (an opened row's region); a table without a head |
   | `heading-broken` | A heading (`h1` to `h6`, `role="heading"`) broken between two letters or digits of a word (R-UI-171, [Q-UI-1091](../spec/api-and-ui.md#q-ui-1091--a-long-german-word-carries-soft-hyphens-at-the-joints-of-its-compound-and-a-heading-never-breaks-inside-a-word)): the German heading of the authentication settings read "Authentifizierungseinstellung" / "en" at 390 px. Measured letter by letter in each heading of two lines or more, by each letter's last box (Chromium gives the first letter after a soft hyphen a second box, the hyphen's, on the line above) | A break after a hyphen or at a soft hyphen, where the browser draws the hyphen; a name (`translate="no"`) or `code` longer than 16 characters, a token that breaks where it must (Q-UI-425); a text that is not a heading (`broken` measures a cell's and a fact's short words) |
   | `stacked-fits` | In the window's first height, light scheme, `stackedFits`: a data table that stands as blocks although its columns at their least widths fit its region (measured as the table measures itself, Q-UI-680, in the window a person has: in the grown window a long list taken out of its blocks loses the panel's scrollbar it has for the person); also one whose stacked rows stand elsewhere (`stacked-elsewhere`, its frame hidden, the upstream registries' cards, Q-UI-2271) | Raw tables that stack by their own rules; a table of a group that stands as blocks with a fellow whose columns do not fit (a group stacks together, R-UI-277) |
   | `header-word` | On a page that is not English (the German pass), in the window's first height, light scheme, `headerWords`: a data table that stands as blocks for a word of a header ([Q-UI-2583](../spec/api-and-ui.md#q-ui-2583--a-list-that-stands-as-cards-for-a-headers-word-names-the-word-and-a-header-breaks-at-its-soft-hyphen-in-every-engine)). The list is measured as a table; each header's widest word of 8 letters or more (its widest piece between spaces, hyphens and soft hyphens, the last with the arrow) gets one soft hyphen between two letters, three on each side at least, where it narrows the list most, written into the text and taken out in the same task; where the marks together let the columns fit, the finding names the words and what each saves, and a header that does not wrap with "declare its column `wrap`". Mark the word at its joint in the translation (`&#xAD;`, Q-UI-1091); a word without a joint joins `WHOLE` of the check | A list that stands as a table; a list that the marks would not make fit; a header of several words that does not wrap; an English page |
   | `sideways` | The panel or the page scrolls sideways (any width); a region inside it scrolls sideways (from 1,024 px); from 1,024 px a region inside a dialog, a drawer or a pane of the overlay container that scrolls sideways (in `layoutFindings`, so `make ui-states` measures it too, [Q-UI-1170](../spec/api-and-ui.md#q-ui-1170--the-render-checks-see-overlays-and-clipping-as-a-person-does-correcting-q-ui-1060)): a table wider than its dialog scrolled in the dialog's body (the states of 2026-11-25); below 1,024 px, in the page or an overlay, a region that scrolls a table wider than its content box that no document holds (`.table-wrap`, `.readme-table`, `.readme`): a data table stacks instead (R-UI-174, [Q-UI-2191](../spec/api-and-ui.md#q-ui-2191--below-1024-px-the-render-check-sideways-finds-a-data-table-that-scrolls-in-its-region)). The panel's finding names the element that reaches furthest past the panel's right edge, the innermost of equals, and skips one that a box between it and the panel scrolls or clips (`panelOverflow` of layout.ts, [Q-UI-2374](../spec/api-and-ui.md#q-ui-2374--the-render-check-sideways-names-what-pushes-the-panel-not-what-a-box-inside-it-holds)): a CI page in German at 390 px named its tab strip, which scrolls by itself, for the `nowrap` line that pushed the panel | Below 1,024 px a tab strip, a code block and a document's table, which may scroll there; allowed with their reason: a code block (`pre.code-block`, its lines as they are copied) up to 4,000 px (`atMost` of the allowed finding, `CODE_BLOCK_SCROLL`; a wider one is a value the page should have shortened, Q-UI-995) and a document's table (`div.readme-table`) scroll in their own region at every width |
   | `empty-scroll` | In the window's first height, the window scrolls at all, or the panel scrolls more than 24 px past its last visible content: a positioned element (a text for assistive technology only) whose containing block is not the box it belongs to | Empty room inside the content (a gap between sections) |
   | `tall-page` | In the window's first height, light scheme, `tallPage` of [tall-page.ts](../../web/e2e/renders/tall-page.ts) (a file of its own beside layout.ts): the panel (`main.content`, or the window without the shell) scrolls more than `TALL_PAGE_MARGIN`, 64 px, further than the lowest box a person sees: an element not `visibility: hidden`, not `fixed`, not for assistive technology only, that paints something of its own (no element inside, a text of its own, a background, a bottom border), cut at each ancestor that clips or scrolls (R-UI-215): a closed fold whose 38,900 px keyring lengthened the page. 64 px: the excess measured 0 or 1 px on 97 pictures that scroll (11 screens, 2026-12-13), and 64 is twice the 24 to 32 px bottom margin a box outside the panel's flex column may keep and a fifth of a phone's window; one walk over the panel's elements per light picture, 2 ms median and 12 ms at most on those pictures | A gap inside the content (a box that paints nothing between two that do); a page shorter than its window; what an overlay holds |
   | `inner-scroll` | In the window's first height, light scheme, `innerScroll`: a box in the page (`main.content`) that scrolls up and down by itself, its `overflow-y` `auto` or `scroll` with content more than 1 px taller than its box or a `max-block-size` that caps it (R-UI-215, [Q-UI-1113](../spec/api-and-ui.md#q-ui-1113--the-render-check-inner-scroll-measures-every-box-that-scrolls-by-itself-in-the-windows-first-height)); and in the page or an overlay a box that scrolls inside another that does (the owner's picture of 2026-11-25: an opened image's tags inside the list's region inside the page) | A framed box of at most 24 rem inside no other box that scrolls (the trend's and the usage history's tables, the members' list box); a navigation column that sticks (the element or an ancestor below `main` sticky, holding `nav`, `[role=navigation]` or `[role=tree]`); a popup (absolutely or fixed placed), judged as an overlay; an overlay's one scroll (`.cdk-overlay-container`); a text area, a select, an input; the side bar (`sidebar-scroll`), the window, a tab strip, a sideways scroll |
   | `sidebar-scroll` | At 1,440 px in the window's first height of 900 px, light scheme, `sidebarScroll`: the side bar's navigation (`aside.sidebar nav`) scrolls up and down by itself, more than 1 px (R-UI-215, [Q-UI-2229](../spec/api-and-ui.md#q-ui-2229--the-render-check-sidebar-scroll-judges-the-side-bars-navigation-at-1440--900)); only the group of the current page starts open ([Q-UI-2228](../spec/api-and-ui.md#q-ui-2228--the-side-bar-opens-only-the-group-of-the-current-page-so-its-navigation-does-not-scroll-by-itself)) | Any other width or a shorter window, where the navigation may scroll to reach its entries; a closed drawer |
   | `hash-primary` | Once per light picture, over the whole grown page, `hashPrimary`: visible text that looks like a hash outside a detail place (R-UI-283, [Q-UI-1958](../spec/api-and-ui.md#q-ui-1958--the-render-check-hash-primary-reads-the-pages-text-for-the-shapes-of-a-hash-outside-the-detail-places)): a digest with its algorithm (`sha256:…`, an SRI `sha512-…`, an SSH `SHA256:…`), twelve hex digits or more in one case with letters and digits, seven to eleven cut with `…`, an image's commit tag of `sha-` and seven hex digits or more (Q-OCI-356), a key fingerprint in groups of four or colon-separated pairs, and the content address after the version in the name of a gem's file (`acme-1.0-a6fa4896.gem`, eight digits or more, [Q-UI-2625](../spec/api-and-ui.md#q-ui-2625--a-file-its-upstream-names-by-a-content-address-is-named-by-what-it-is-built-for)). A value the break helpers show in pieces (`<quader-version-text>`, `<quader-parts-text>`) is read whole at its host ([Q-UI-2173](../spec/api-and-ui.md#q-ui-2173--a-detail-places-own-list-heading-and-link-name-things-a-hash-there-is-a-finding)): the downloads panel's `sha256:<12 hex>` went unseen in its pieces. The names a screen reader speaks are read too: an `aria-label`, an image's `alt`, visually hidden text, of an element neither hidden, inert nor a tooltip's description (a row's button "<commit hash>: Download", HFDS-FOLLOW). The owner's model page of 2026-12-11, its commits by their short hash | The detail places: an opened `<details>` but its `summary`, the body of a `quader-disclosure`, a detail popover (`.detail-popover`, `<quader-hash-details>`), a tooltip, `pre` and `.code-block`, an element marked `[data-detail]` (a version's and a repository's tab **Details**, an import's log), except a cell, a caption, a heading or a link's text of that place itself, which names things ([Q-UI-2173](../spec/api-and-ui.md#q-ui-2173--a-detail-places-own-list-heading-and-link-name-things-a-hash-there-is-a-finding)); a detail place inside such an element (a card in a cell) is the place; a value of a hash's shape that is no hash, marked `[data-not-hash]` (a request ID, Q-UI-1961); an artifact's own text the screen quotes as it stands, marked `[data-quoted]` (an image's labels and environment, Q-UI-2173); a hash inside a URL (its word holds `://`); the reader's query echoed back in typographic quotes (“…”, „…“); hex joined to a word by `-`, `_`, `.`, `+`, `/`, `:` or `@` (an image's tag `main-1a2b3c4d5e6f`, a pseudo-version, a UUID's last group), except a whole step of a path in a link's or a button's text or name, which names what the control opens (Conan's files by their stored paths, [Q-UI-2567](../spec/api-and-ui.md#q-ui-2567--hash-primary-reads-a-hash-as-a-step-of-a-path-in-a-links-or-a-buttons-text)); a field's value; a `title` (a tooltip) |
   | `direction-control` | Once per light picture, over the whole grown page, `directionControl`: a text, a `title`, an `aria-label` or the tab's title that holds a character which shows the others in another order, where its sign belongs ([R-UI-14180](../spec/api-and-ui.md#r-ui-14180--no-text-changes-the-order-in-which-a-page-shows-it)). The seed holds one in a PyPI version's texts (`package-version-pypi-turned`) and in a layer's paths (`package-version-oci-layer-files`) | A mark (ALM, LRM, RLM) in a text with a letter or a digit of a right-to-left script; the prose of a README |
   | `contrast` | In every picture, light and dark, `lowContrast` of [contrast.ts](../../web/e2e/renders/contrast.ts): a visible text below 4.5:1 (3:1 at 24 px, or 18.66 px bold) or an icon's glyph below 3:1 against its ancestors' fills composited (R-UI-044, [Q-UI-2147](../spec/api-and-ui.md#q-ui-2147--the-render-check-contrast-measures-every-text-and-icon-against-what-it-is-painted-on-in-both-schemes)): a principal chip's icon and the badge **Pre-release** in the muted text tone stood at 1.37:1 on the dark scheme's grey (2026-12-15). A colour in its transition is measured at its end | A text on a picture or a gradient; a text placed over a box that is not its ancestor; an inactive control's text (exempt) and one at opacity 0 (not seen); the edge of a chip or a badge |
   | `tab-scrollbar` | A tab strip (`.tab-nav`, a `tablist`) with a scrollbar that takes room under its tabs (R-UI-173, Q-UI-1074): a strip wider than its place scrolls without one, with a fade at the edge (`shared/ui/tab-strip.ts`); a version's tabs in German at 390 px showed one under **Schwachstellen** | An overlay scrollbar, which takes no room (the fixtures' Chromium hides its scrollbars and Firefox overlays them, so the fixture that finds one finds it in WebKit; the renders' Chromium draws them); a strip that scrolls without its fades (`check-rules.mjs` refuses a strip without `quaderTabStrip` and a component with one that does not import `TabStrip`) |
   | `english` | In a page whose language is German (the German pass), a shown text of six words or more with three English function words, outside code and outside a text marked `lang="en"` or `translate="no"` (R-UI-214): a server's English sentence shown as the screen's own, as the vulnerability trend's basis stood on 2026-11-24 | A short English phrase; an English text marked `translate="no"` (the lint rule of [server-text-rule.mjs](../../web/scripts/server-text-rule.mjs) refuses a server's sentence bound in a template); every English page |
   | `press-moved` | Every press a walk makes, at every width (`watchPresses` of [presses.ts](../../web/e2e/renders/presses.ts), [Q-UI-2584](../spec/api-and-ui.md#q-ui-2584--a-walks-click-whose-target-moves-between-its-press-and-its-release-fails-its-screen)): a press made while an animation moved something (anything but colour, opacity, a shadow, a filter, visibility, a clip) whose point, once the animations ended (2 s at most), lies outside the pressed control, where a late release lands; and a release outside the pressed control. With `UI_RENDERS_PRESS_CALLS=1` also a press made while a call was not answered, whose answer then moved the target ([Q-UI-2612](../spec/api-and-ui.md#q-ui-2612--a-press-can-also-be-judged-by-the-answers-of-the-calls-that-were-open-at-it)); the finding names the call. `UI_RENDERS_HOLD_FOLDS=1` lets every fold stand still for the first half of its motion: a walk that presses below a fold it has just opened is then named on an idle machine too. For a change of a fold or of many walks; no leg of CI sets it. Fix the walk: wait for the region it opened (`settleAct`) before it acts in it (Q-UI-2519) | A press while only a colour fades; an animation that ends with the control still under the point |
   | `toggle-moved` | With `UI_RENDERS_HOLD_FOLDS=1` alone: every press on a control with `aria-expanded` whose `aria-controls` names a region ([Q-UI-51540](../spec/api-and-ui.md#q-ui-51540--the-walk-of-a-debian-versions-maintainer-scripts-opens-each-script-once-the-screen-stands-still)). Once the fold has ended the control lies where it was pressed, the page's scroll counted. Fix the layout: a line that keeps its height and its top edge (`align-items: start`). It names a fold in a dialog or in a mark's card, which are placed again as they grow, a section whose tables share their column lines once it is open (R-UI-277), and a file's **Signatures**, whose answer adds a line to the fact above | A label that grows (one edge moves); a control its own press takes away; a toggle whose fold the walk did not wait for before its next press; a toggle that stands after the region it opens (**Show more** under a cut description, R-UI-275) |
   | `load-moved` | An animation or a transition that changes a size or a place in the flow (a width, a height, a margin, a padding, an inset, a grid's tracks, a gap, a font size, a border's width) and starts before the first act in a document (a press, a key, a click, an input, a resize of the window), at every load of a screen and of its walk (`watchPresses` of [presses.ts](../../web/e2e/renders/presses.ts), [Q-UI-8321](../spec/api-and-ui.md#q-ui-8321--a-load-that-animates-a-size-or-a-place-fails-its-screen-and-a-walk-needs-no-wait-for-it)). Fix the product: what comes with a page is drawn in its state, and a fold carries `still` until the viewer's first act on it ([ui-style-guide.md](ui-style-guide.md#opening-and-closing)) | A `transform`, paint, an endless animation, one of no length; a native `<details>`, for whose animation the engines send no event; a load that moves something without an animation ([H-4701](../spec/api-and-ui.md#h-4701--a-load-that-moves-a-walks-target-without-an-animation-is-judged-only-when-the-pass-asks-for-it)) |
   | `picture` | In every picture, light and dark, `settlePictures` of [settle.ts](../../web/e2e/renders/settle.ts) before anything is measured: every `<img>` the page shows is told to load at once, also one below the window that loads lazily, and is waited for until it is decoded, at most 10 s. One that failed or did not come is named by its address: the screenshot of a documentation page had been missing in some passes (2026-12-30) | A picture that is not shown (the other scheme's), which is not loaded; one the app replaced after its error |
   | `overlay-out` | Measured in the window a person has (the window does not grow while an overlay holds content, above). A box over the page (a pane of the overlay container: a dialog, a drawer, a menu, a tooltip; a box placed `fixed`; a list in the top layer, `:popover-open`) that holds a text or a unit and reaches more than 1 px past the window's edge; inside a pane or a dialog, the outermost element that reaches more than 1 px past the pane's sides, and past its top or bottom unless it is placed over the page itself (R-UI-173, [Q-UI-1170](../spec/api-and-ui.md#q-ui-1170--the-render-checks-see-overlays-and-clipping-as-a-person-does-correcting-q-ui-1060)): W-12's person-search list, 24 rem wide in a drawer of 21 rem (2026-11-18); a row's menu hung past a phone's window. A pane of a detail card or of a client's commands nearer than 16 px to a side of the window, its gutter ([Q-UI-2192](../spec/api-and-ui.md#q-ui-2192--an-overlay-hung-from-a-control-keeps-16-px-from-each-edge-of-the-window-whatever-the-cdks-push-does)): a Maven build's card of 358 px stood at 0 px at 390 px | What a region of the pane scrolls or cuts (that region's `sideways`, `inner-scroll`, `cut`), unless the element is placed over the page, which no region cuts; a list placed over the page that hangs below a dialog's last field past the dialog's bottom, as a list opens; an overlay over a control of the page (overlap is the design of an overlay, and stays to the eye), except a details card over its own button (`card-over-mark`); a box placed `absolute` outside a pane (a skip link) |
   | `card-over-mark` | An open details card (`quaderDetailPopover`) that covers its button, the one whose `aria-controls` names it, by more than 1 px both ways where a side of the button has the card's width, 4 px and the gutter of 16 px (R-UI-256, [Q-UI-158580](../spec/api-and-ui.md#q-ui-158580--a-details-card-too-tall-for-under-and-above-stands-beside-its-button)) | A card over its button where no side has that width, as in a phone's window |
   | `cut` | A line of a text that reaches more than 1 px past the box of its nearest ancestor that cuts sideways: an `overflow-x` of `hidden` or `clip` (its padding box) or a `clip-path: inset(…)` (the inset of its border box) (R-UI-173, Q-UI-1170): "ov 18, 2026", a part of a line of facts (`.dot-separated`) that wrapped inside itself and started its second line under the clip that hides each line's first dot (2026-11-19). The text's nearest box that cuts, scrolls or is placed out of the flow decides | A text cut with an ellipsis (`clipped`'s); a text in a region that scrolls (`sideways`); a line above or below the box (a closed section, a height cut on purpose); text for assistive technology only; an icon's glyph; a text inside a box placed `absolute` or `fixed`, which an ancestor's clip need not hold |
   | `separator-start` | A separator drawn before the thing it separates (the middle dot of `.dot-before` and of a part of `.dot-separated`, _controls.scss) that stands at the start of a line: the text before it in its line's box ends on an earlier line, or nothing stands before it (R-UI-171, Q-UI-1170): "repositories" / "· found 1 hour ago" on the page Malware (2026-11-23). The pseudo-element has no box: it is replaced for the measurement by a span of its text with its box's properties, put back in the same task | A dot the clip of `.dot-separated` hides (each line's first). Any other separator ends its item (`:not(:last-child)::after`, a breadcrumb's slash, a folder's path) and never starts a line; the lint rule of [separator-rule.mjs](../../web/scripts/separator-rule.mjs) refuses a separator drawn by CSS in any third way, so the check's list is complete |

   </details>

   The checks are tested on fixture pages of their own (`make ui-layout-test`,
   [layout-checks.spec.ts](../../web/e2e/renders/layout-checks.spec.ts), [playwright.layout.config.ts](../../web/e2e/playwright.layout.config.ts),
   [Q-UI-723](../spec/api-and-ui.md#q-ui-723--the-checks-are-tested-on-fixture-pages-in-the-playwright-chromium-not-in-the-angular-test-runner)):
   Chromium, Firefox and WebKit each set a page's content with the app's fonts and run `layoutFindings`, each worker in one page that
   every case writes a new document into ([fixture-page.ts](../../web/e2e/renders/fixture-page.ts); a page of its own cost a case up
   to 0.7 s in Firefox, [build-and-test.md](build-and-test.md#the-layout-checks-fixtures-time)) (the screens themselves are
   rendered in Chromium only; [Q-UI-1045](../spec/api-and-ui.md#q-ui-1045--the-layout-checks-fixtures-run-in-three-engines-and-chromium-sets-text-without-hinting);
   no fixture is marked for one engine: `label-apart` takes a value as under its name when the value's middle is below the name's
   bottom, since the box of a line of text outgrows its line by a different pixel in each engine), and Chromium runs with
   `--font-render-hinting=none` here and in the renders (`CHROMIUM_TEXT` of [paths.ts](../../web/e2e/renders/paths.ts)): with hinting,
   the runner's Chromium on Linux set the app's text up to 3 % wider than the development machine's, and the walk passed a table there
   that fell to blocks on the runner; without it both measure the same widths to a twentieth of a pixel. The owner's row of 2026-11-19 must fail with the
   8 px he saw, each exception must pass, an offset of 1.5 px must fail and one of 0.5 px must not, and the shared patterns of the
   style guide, built from the global classes and rendered with `web/src/styles` compiled, must have no finding (the guard of the
   line rule without a stack, [Q-UI-725](../spec/api-and-ui.md#q-ui-725--the-guard-without-a-stack-renders-the-shared-patterns-with-the-global-stylesheet-and-a-lint-rule-refuses-the-off-line-declarations)).
   A new check, or a change of one, gets a fixture that fails without it. `make ui-renders` runs them before the screens.

   **What the checks leave to the eye, on purpose** (the readings of 2026-11-23 and 2026-11-25;
   [Q-UI-1060](../spec/api-and-ui.md#q-ui-1060--what-a-layout-check-can-hold-of-the-render-sets-blind-spots-and-what-stays-to-the-eye),
   corrected by [Q-UI-1170](../spec/api-and-ui.md#q-ui-1170--the-render-checks-see-overlays-and-clipping-as-a-person-does-correcting-q-ui-1060)).
   A check is added when a defect of its shape is seen, with the fixture of that defect; each shape the record of 2026-11-12 to
   2026-11-25 showed has one now: an overlay past the window or its content past the overlay (`overlay-out`, W-12), a text cut at the
   start of a wrapped line (`cut`, "ov 18, 2026"), a separator at a line's start (`separator-start`; a separator drawn by CSS is
   measured through a span in its place, as a stacked cell's column name is). What stays to the eye:
   - **An offset of 1 px or less** passes: the threshold is R-UI-175's ("within 1 px"), which the fixtures hold from both sides
     (1.5 px fails, 0.5 px passes); a picture at 1x cannot show less, and engines differ by 1 to 2 px in a line's box.
   - **A control beside a framed box** stands on the box and is not measured (Q-UI-724); the address field's joined button is held by
     `joined`. The general rule, `on-box` (beside a box at most 1.5 times the control's height their middles agree within 1 px, beside
     a taller box their tops do), was measured once over the whole English render set on 2026-11-25 and is not a check:
     576 pairs of a control and a framed box in 3,478 measured pictures, 18 flagged, in three places: the copy button on the top of a one-line code block in a guide and in the backups' manual run (13, 6 to 7 px above the block's middle; Q-UI-724's form), and the Add button beside an open person-search list (5, which the frame search takes for a box); no defect among them. It is built when a second defect of the shape is seen.
   - **Overlap:** an overlay covers the page by design (a menu over a row, the toasts over the side bar's control), so no rule tells a
     wrong cover from a right one.
   - **Colour** (the pale tooltip in dark): the checks measure the light scheme's layout.
   - **What CSS draws that never was wrong:** the letter of a project's mark (`attr(data-letter)`), a code window's line numbers and
     prompts.
   - **Room between columns** (the address field that took all of a list's room, T-20), beyond what `cramped` measures.
   - **A stacked label off its control** in a form (no defect seen; `label-apart`, `stacked-offset` and `stacked-place` hold a stacked
     row's facts), **two words for one thing** (vocabulary, not layout), and **the states the set does not open** (screens, not checks:
     a walk in `screens.ts`, or a state of `make ui-states`).

   A screen can add widths of its own (`widths` in `screens.ts`) where a list changes its form between the run's three: the
   start page's projects and a project's repositories at 1,100 px, the start page with its administrator's columns and the list of
   every project's repositories at 1,100 and 1,280 px. A walk's state can be taken at some widths only, and its dark picture at some
   widths only (`states` in `screens.ts`, by the name the walk yields: `{ menu: { widths: [1440, 390], dark: [1440] } }`; the light
   picture is taken wherever the state is, since the checks measure it): a state that only an overlay changes shows at 1,024 px
   nothing that 1,440 and 390 px do not, and its dark picture only a colour
   ([Q-UI-1172](../spec/api-and-ui.md#q-ui-1172--a-walks-state-is-taken-at-the-widths-and-in-the-schemes-its-screen-names-for-it)). A
   screen whose every state an overlay alone changes is loaded at those widths only (`only` in `screens.ts`, `narrowAndWide`:
   [Q-UI-1231](../spec/api-and-ui.md#q-ui-1231--a-screen-whose-every-state-an-overlay-alone-changes-is-loaded-at-the-widths-its-states-are-taken-at)).
   The states the set took before 2026-11-25 keep every width and both schemes.

   **The page and shell states** ([renders/states.ts](../../web/e2e/renders/states.ts),
   [Q-UI-1232](../spec/api-and-ui.md#q-ui-1232--the-page-and-shell-states-the-render-set-did-not-open-are-taken-in-the-full-stack-once-each)):
   what needs the real page and shell behind it, once each, as the kind of user that shows it whole; an overlay at 1,440 and 390 px and
   dark at 1,440 px, a page state at every width with its dark picture at 1,440 px.

   | Screen | States |
   |---|---|
   | `shell-menus` (plain, also German) | the user menu, its language submenu, the top bar after its light and dark toggle |
   | `shell-notices` (plain, also German), `login-notices` (anonymous) | the maintenance mode's notice and a critical banner with a link above a list, answered in the browser; the banner on the sign-in page |
   | `owner-menus` (power) | a repository's **More**, the packages' saved views (two, the first the default) and a view's menu, a CI mapping's row menu |
   | `admin-lists` (admin) | the drawers of the jobs, the backups and the refused downloads, the owner's person search inside the tokens' drawer, two tokens selected and their question, the issued CI tokens of one issuer and project with **Revoke matching tokens** |
   | `…-sections` (`admin-user`, `admin-group`, `profile`, `admin-settings-auth`, `admin-settings-general`, `project-settings`, `admin-endpoint`, `admin-ci-new`, `repository-settings-ansible`) | every closed section and fold of the page opened (the walk `everySection`); a screen's tabs are its own screen's pictures |
   | `repository-settings-deb-keys` (admin) | a Debian repository's keys with a next and a withheld one answered in the browser, a certificate unfolded, the next key's menu, a promotion that fails with a code the page has no sentence for (the error notice inside the section) |
   | `finding` (power), `security-finding` (auditor) | a finding's page opened from the report, and its advisory's page |
   | `admin-ci-issuer`, `admin-ci-issuer-states`, `admin-ci-test`, `admin-ci-mapping`, `admin-ci-mapping-new` (admin); `project-ci-test`, `project-ci-mapping` (power); `policy` (power), `admin-permission` (admin) | the pages of a CI issuer, its claim tester and mappings, a project's, a project's and the installation's policy (the seed's `seedPoliciesAndMappings`); the issuer's sections and a mapping's row menu; a change of a mapping and of a policy refused by the server, its problems under the fields and in the summary |
   | `admin-roles-configured`, `admin-ci-issuer-configured` (admin, also German) | a role binding and a CI issuer of the Helm configuration answered in the browser: **Unbind** and **Delete issuer** unavailable, each tapped with its reason pinned (R-UI-270, [helm-fixed.ts](../../web/e2e/renders/helm-fixed.ts)) |
   | added to another walk (`withStates`) | the menus of an open request and of a version on the tab Upstream (`repository-npm-remote-upstream`), **Run a pass now**'s menu (`repository-settings-oci-mirror-stored`), a rule's change refused by the server (`admin-endpoint-rule`) |

   A walk that loads another page (`page.goto`) gets the phone's style too: the run adds it by an init script on every load of a width
   below 600 px, not once after the screen's load.

**Add a screen.** A new route gets a line in `screens.ts` with the kinds that reach it from the navigation and the seed's
parameters (a policy and a CI mapping of the project and of the installation are seeded, `seedPoliciesAndMappings`); data the screen needs goes into `seed.ts`, idempotent and through the API; a flow gets a `walk` that yields the name
of each state to render (an empty name is the screen as it opens). A walk that changes an answer in the browser uses `page.route`
and ends with `page.unroute`; in a render the page's `unroute` waits for the handler's calls in flight before it removes it
([renders/routes.ts](../../web/e2e/renders/routes.ts)), because a live view's read of itself (R-UI-213) can arrive as the walk ends,
and Playwright's own `unroute` let such a call go to the network and then failed the screen with "Route is already handled!" when
the handler fulfilled it. The answer for something the walk made up and the view goes on reading (a running job, polled every 2 s) stays
for the whole screen instead: the run judges the screen while its routes still answer and removes them only then, from a page it has
left and that asked nothing any more before it went (`endScreen` and `leaveRoutes` of the same file,
[Q-UI-2176](../spec/api-and-ui.md#q-ui-2176--a-walk-replaces-its-answers-with-no-moment-without-them)).
A walk that adds rows to a paged list's answer adds them to the first page only and keeps it a page long:
a live list reads its pages again, and rows added to every page stood twice in it (NG0955, `failure-system-jobs`). A walk or a
journey that opens a fold waits for `aria-expanded` and the end of the fold's animation before it acts on the page: a click while the
fold still opens can be lost (`setup-npm-virtual`, journey 19). A journey does both with `openSection(toggle)` of
[support.ts](../../web/e2e/support.ts); a section the page remembers (`remember`, R-UI-067) it expects open after a reload, because a
click would close it.
The seed writes some rows by SQL (`psql` of `seed.ts`, used by
`seed.ts`, `malware.ts`, `scanners.ts` and `signatures.ts`), which no compiler and no unit test checks against the schema, so a
migration that renames or removes a column is followed by a search of `web/e2e/renders/` for it and by a render run (on 2026-11-21
the signatures' seed still wrote `signature_trust.epoch` after migration 00100 had renamed it, and the job `ui-layout` failed in its
setup; each leg seeds the whole set, whatever its part). `UI_RENDERS_WIDTHS=1440,1280,1024,390` adds a width, `UI_RENDERS_WORKERS` sets the browsers at a time
(3), `UI_RENDERS_DEBUG=1` prints the time of each step, `UI_RENDERS_COUNT=1` prints the GETs of the API of each screen's cold load
(its first width, a new browser context; a measurement, not a check), `UI_RENDERS_EDGE` names another dev server and `UI_RENDERS_POSTGRES` another PostgreSQL container for the seed's SQL ([Local UI development](#local-ui-development)). The variables do not start with `QUADER_`: Quader refuses an unknown
`QUADER_` variable, and the backend that `make ui-renders` starts inherits the environment.

**How to look.** Open the contact sheet; for each changed screen open the light and the dark picture at 1440 px and the one at
390 px, and go through the [checklist](ui-style-guide.md#checklist). Before a screen lands it is rendered at every width the
job `ui-layout` renders, with 0 failed and 0 layout findings: 1440, 1024 and 390 px, and the screen's own `widths` (1,100 px for
the start page's projects and a project's repositories, 1,100 and 1,280 px for the list of every project's repositories and the
start page's administrator's columns); a change rendered at 1440 and 390 px alone left the admin area's former list of repositories
7 px wider than its region at 1,280 px (2026-11-21).

### Which screens a push renders

A screen is a format's when its ID names the format as a word (`setup-npm-local`, `package-version-deb-details`); every other screen
is the same for every format. A push renders every screen of no format, each format's **budget** (at most 12 pairs of screen and kind
of user: its creation form, its setup page, its settings, its package and its version, as far as it has them) and the whole of the
formats it names; the nightly renders every screen
([Q-ARCH-1096](../spec/architecture.md#q-arch-1096--a-push-renders-each-formats-screens-up-to-a-budget-and-the-whole-of-the-formats-it-changed)).

| A push that changes | renders whole | the output `screens` of e2e-scope |
|---|---|---|
| a format's own code (its leg's paths; generic's and ClamAV's packages) | that format's screens | `deb` |
| shared code, or a file under `web/` (not a unit test, not a browser journey) whose name names no format | npm's (the reference) | `npm` |
| a file under `web/` (or `web/e2e/renders/`) whose name names a format | that format's | `ansible` |
| only documentation, tests or another workflow | nothing beyond the budgets | `none` |
| (a dispatch) | every screen | `all` |

The rule is [selection.ts](../../web/e2e/renders/selection.ts) (`FORMATS`, `BUDGET`, `UI_RENDERS_FORMATS`), applied where
`render.spec.ts` declares its tests, before the parts are counted; the decision is `screens_of` of
[e2e-legs.sh](../../.github/scripts/e2e-legs.sh) (`e2e-legs.sh --screens` prints it per path). A new format adds its ID to `FORMATS` and
to `SCREEN_FORMATS` of `e2e-legs.sh` and a budget; a new screen of a format renders on a push of that format and every night, and joins
the budget only in place of another.

| Held by | What |
|---|---|
| the load of `render.spec.ts` (every run, list and part) | a budget over 12 pairs, a budget's screen that is gone or another format's, a format with screens and no budget, a screen that names two formats |
| [selection.spec.ts](../../web/e2e/renders/selection.spec.ts) (`make ui-layout-test`, milliseconds) | the same against the real screens; a push renders the budget of every format and every screen of no format; the nightly every screen |
| `make ui-renders-parts-check` | each pair of a push's pass and of the nightly's in exactly one part |
| [renderselection_test.go](../../internal/tools/ciworkflows/renderselection_test.go), [e2elegs_test.go](../../internal/tools/ciworkflows/e2elegs_test.go), [workflows_test.go](../../internal/tools/ciworkflows/workflows_test.go) | `FORMATS` and `SCREEN_FORMATS` are the registered formats; the output `screens` per path; the job `ui-layout` takes it, the nightly's job runs the same steps without it |

### Which screens a landing renders

The lander's gate ([hack/lander](../../hack/lander/README.md#the-gate)) renders before the push the screens a landing shows, not every
screen: `make lander-gate` without `GREP` derives them from the change, with
[render-selection.mjs](../../web/scripts/render-selection.mjs), and renders them in English and German; an explicit `GREP` still wins.
A grep chosen by hand missed screens twice: the claim tester's mock of the render harness lacked `claimGroups` (CI run 48408451589,
the screen `failure-ci-claim-tester`), and a landing left the docs shots `remote-downloads` and `explain-access` stale (run 48451818771).

```shell
node web/scripts/render-selection.mjs                       # the change from origin/main to the working tree: a line per reason
node web/scripts/render-selection.mjs --base main~3 --json  # another base; the selection as JSON
node web/scripts/render-selection.mjs --out .out/sel       # grep-en.txt, grep-de.txt, selection.txt and near-left.txt, as the gate writes them
```

The derivation is static: it parses the TypeScript of `web/src` and of the render harness, the route tables, the global stylesheets
and the translation files of the checkout, renders nothing and reads nothing of an earlier run, so it is the same on every machine,
and no map can be missing or stale. It takes 1 to 7 s: 1 to 2 s for a change of ten files, 5 to 7 s for one of 185 (the landings below).

Its unit is a declaration: a top-level function, class, variable or statement of a module, a template, a component's stylesheet. A
screen's **page** is what the routes its path matches name (their components, guards, resolvers and titles), through every module; an
app's **shell** is what its entry names, without the route table. A changed line that holds only a comment touches nothing.

| A change of | reaches |
|---|---|
| a declaration of `web/src` | the screens whose page reaches it; for one of the shell, the screens whose walks name a component of the shell that uses it (its custom element, a class or test ID that at most three files carry), the docs shots that show the shell (region `body` or `main`), and one screen at least |
| a line of a route table | the screens whose path the innermost route that holds the line matches |
| a rule of a global stylesheet (`web/src/styles`) | the screens that reach a declaration carrying each of the rule's classes and custom elements, intersected; a line outside such a rule (an element's rule, a variable, a mixin) every screen |
| the words of a unit of `messages.xlf` (`messages.de.xlf`) | the screens that reach the declaration of the unit's location notes, and the walks that find a control by it; the German file's in German only |
| the render harness (`web/e2e/renders`) | the screens whose entry in `screens.ts` uses a changed declaration, through others; one the seed (`setup.ts`) or the run (`render.spec.ts`) uses every screen, the docs shots' comparison every shot |
| a committed docs shot (`docs/manual/shots/<id>.*`) | that shot's screen, as its kind of user |
| the manual (`docs/manual`, `internal/manual`) | the screens of the documentation site |
| the apps' build (`web/package.json` but its scripts, its lock, `angular.json`, the apps' `tsconfig`, `index.html`, `web/public`, the Bastion's `build-embed.mjs`) or the render run (`deploy/ui-dev`, `playwright.renders.config.ts`) | every screen |
| other Go code, scripts, specs | nothing: a changed answer of the API shows in CI's layout legs after the push |

Every docs shot whose screen a change reaches is checked, outside the budget below: a stale shot turns the push red, and a red push
costs a whole CI run. The gate prints the docs shots' minutes as a line of their own. A screen renders in German only when
`screens.ts` marks it `de`.

**A grep chosen by hand.** `make ui-renders GREP=<screens>` in English renders those screens and compares besides the snapshot of every
docs shot the change from `origin/main` reaches (`grep-shots.txt` of the selection, `docs-shots.spec.ts` with `UI_DOCS_SHOTS=check`):
no picture, about 1.8 s of a worker a shot. A builder's renders of the screens it changed left `repository-images` and `setup-oci`
stale on 2026-12-13, since neither shot's screen was in the grep; with the check a grep of one other screen fails on both (71 shots
reached: 126 s of the workers' time, about 42 s on three). `UI_RENDERS_SHOTS=0` leaves the check out; the gate's derived grep holds
the shots already.

| Run | Screens | Docs shots compared |
|---|---|---|
| `make ui-renders` | every screen | every shot, inside the renders |
| `make ui-renders GREP=…` (English) | the grep's | the grep's screens' shots, and every shot the change reaches |
| `make lander-gate` | the derived selection | every shot the change reaches, inside the renders |
| `make docs-shots GREP=…` | — | none: the shots are taken |

**The budget.** Within 20 minutes of local rendering besides the docs shots (`--budget`; the passes' starts count in it) every reached
screen renders as every kind of user. Past it the screens are taken in this order, each step while it fits
([Q-ARCH-140630](../spec/architecture.md#q-arch-140630--past-the-budget-a-landing-renders-the-screens-made-to-show-what-changed-first)):

| Step | Screens |
|---|---|
| 1 | those whose own entries in `screens.ts` changed |
| 2 | the **near** screens of each reason, one of each reason in turn, as every kind of user and in both languages |
| 3 | the other reasons whole, smallest first |
| 4 | the cheapest screen (one without a walk, as its first kind) of each reason that has none yet; steps 2 and 3 leave its minutes free |
| 5 | the other screens of the cut reasons, a screen of each in turn, spread over the order of their IDs (first, middle, quarters, …), which groups them by area and format |

The near screens were made to show what changed: their walk names a mark (a custom element, a class or a test ID that at most three files
carry) on a changed line, or else in a changed declaration; or their ID holds two neighbouring words of the changed file's name
(`malware-mark.ts`, `malware-marks-file`). Where no changed declaration has such a mark (a function, a table of words), those come last
whose walk names one of the component that uses it. A near screen shows the component, not always the state that changed.

A file that most screens show (a table of the shell's problem messages, `value-list.ts`, `malware-mark.ts`, a seed's data) reaches 400 to
1,200 screens and cuts its landing; each reason's line says how many of its screens render and names near ones that do not:

```text
render selection of d36f741970 (d36f74197)..de8625c424: 116 pairs of screen and kind of user in English, 60 in German, about 20 min within the budget (cut from about 173 min)
  the docs shots: 60 checked as 59 pairs, about 7 min outside the budget
  web/src/app/features/ci/claim-tester.ts: 4 screens, 2 rendered; near: 2, all rendered
  web/src/app/shared/signatures/anchor-table.ts: 10 screens, 2 rendered; near: 3, 1 rendered; not rendered: failure-signature-root, project-settings-anchors
  web/src/app/shared/value-list.ts: 597 screens, 83 rendered; docs shots remote-upstream-package, vulnerabilities-report, … and 47 more
```

`near-left.txt` of the selection names the near screens the budget left out, an ID a line; the gate does not fail for them. A landing's
author renders those that matter with `make ui-renders GREP=…`, or all of them:

```shell
make ui-renders GREP="$(sed 's/.*/ & as /' .out/lander/selection/near-left.txt | paste -sd'|' -)"
```

`COST` of the script holds what a pair of screen and kind of user and a pass's start cost locally, measured on 2026-12-10 with an
earlier selection of the first landing below (105 pairs in English, 26 in German), on a machine with 20 cores and a load average of 20
to 28 from other builders: 7.2 s of wall time a pair with three workers, and a start of 258 s (the instance claimed and set up) and
127 s (the German build), so 7 s and 190 s. The English pass took 17.5 minutes, the German one 4.6. The 60 docs shots are 59 pairs,
about 7 minutes on top of the budget, so a landing that reaches every shot renders for about 27 minutes. Every screen in both
languages, 982 and 509 pairs of 704 screens, would take about 180 minutes.

| Landing | Changed files | The widest reason reaches | Renders, pairs in English and German | Docs shots checked, minutes | Minutes in the budget, whole and cut | Derived in |
|---|---|---|---|---|---|---|
| `52d5c0b11..9334800105`, red run 48408451589 | 96 | 684 of 704 screens (`problem-messages-ci.ts`) | 132 and 44, with `failure-ci-claim-tester` in both | 60, 7 | 169, cut to 20 | 2.3 s |
| `d36f74197..de8625c42`, red run 48451818771 | 185 | 704 (`signatures.ts` of the seed) | 116 and 60, with `explain`, `repository-npm-remote-downloads`, `cleanup-tab-npm` | 60, 7 | 173, cut to 20 | 4.9 s |
| `80adbeac5` alone, a fix of the install command | 8 | 188 (`version-command.ts`, every version's page) | 70 and 52 | 5, 1 | 58, cut to 20 | 1.5 s |
| `85c51c9ff` alone, a registry's cache | 37 | 687 (`problem-messages.ts`) | 138 and 38 | 60, 7 | 170, cut to 20 | 2.0 s |
| `107ccdd43..64564ea94`, whose screen `malware-marks-file` an earlier selection left out | 251 | 1,237 of 1,237 (the seed's `malware.ts`); 889 (`malware-mark.ts`) | 173 and 47, all 28 near screens (54 pairs) among them, `malware-marks-file` in both | 106, 12 | 306, cut to 20 | 2.8 s |

The two red pushes replayed: the first selects `failure-ci-claim-tester` through `claim-tester.ts` and through the harness's
`ci-derived.ts`; the second checks the docs shots `remote-downloads`, `explain-access` and `cleanup-tab`, through `value-list.ts` and
the rule `.with-stop` of `main.scss` among others. The measured English pass, on `de8625c42`, failed on exactly the two shots that were
still stale there, `remote-downloads` and `explain-access`.

**Not seen.** What only the server or the seed puts on a screen is not followed: a problem code in a server's answer, a seeded row, a
class put together from strings at run time. A table of the server's problem messages therefore reaches every screen whose page can
show an error (about 690), and is cut. A docs shot that depends on the time of day is no change at all: `cleanup-tab` failed in run
48451818771 because its schedule's next run read "Today 02:30" before 02:30 UTC, two masked words where the committed shot, taken later
in the day, has one (a date); no selection finds that, a mask of `ariaOf` in [docs-shots.ts](../../web/e2e/renders/docs-shots.ts) does.

Held by [render-selection.test.mjs](../../web/scripts/render-selection.test.mjs) (`make web-test`, about 0.4 s, an app of a few
kilobytes in memory): the reach of each kind of change above, the near screens, the budget's order and cut, the greps and the diff's lines.

### Dialog states

`make ui-states` opens the states of the overlays that no walk of the render set opens and measures each with the render set's
own `layoutFindings` and `innerScroll` ([layout.ts](../../web/e2e/renders/layout.ts), imported, not copied; an overlay has one
scroll of its own at most, its body, R-UI-215): every dialog in its long shapes, its
failure and its validation, the confirm dialog's shapes, the token's secret shown once, and tooltips at the window's right edge. No
stack, no backend: the Angular unit-test builder's browser mode (the target `states` of [angular.json](../../web/angular.json))
runs the `*.states.spec.ts` in headless Chromium with the app's global stylesheet and fonts, and each state is opened through the
real dialog service or the real component against the in-memory fakes of `api/testing`
([Q-UI-1140](../spec/api-and-ui.md#q-ui-1140--the-states-of-the-overlays-are-measured-at-the-component-tier-in-the-unit-test-builders-browser-mode),
R-UI-176). A state fails when the function reports any finding; nothing is allowed by a list. One test reads that list: the toggle of a
script's row in [disclosure.states.spec.ts](../../web/src/app/shared/ui/disclosure.states.spec.ts), whose exception for the renders names
its place in the component. Every state is measured twice: in
English, then in German (the target's configuration `de`), where a longer word breaks a line the English one fits. The job
`ui-layout-fixtures` ("UI layout checks (fixtures and dialog states)") runs both on every push after the checks' fixtures, without a
stack, bounded at 10 minutes. A state that a component can show alone is a component state, not a screen of the renders: it needs no
stack and no seed. A state of a whole screen that the seed cannot hold is one changed answer of the API
([state-answers.ts](../../web/e2e/renders/state-answers.ts)).

```shell
make web-ci && (cd web && npx playwright install chromium)   # once; the Chromium of the locked Playwright, the renders' own
make ui-states                                                # every state at 390x844 and 1440x900, light, in English, then in German
UI_STATES_PICTURES=1 make ui-states                           # and pictures into .out/ui-states/<state>-<width>.png and <state>-dark-<width>.png, the German ones in de/
(cd web && npx ng run web:states --no-watch --include src/app/features/limits/limits.states.spec.ts)   # one area
(cd web && npx ng run web:states:de --no-watch)                                                      # German only
```

| Part | Where |
|---|---|
| The runner's browser | [vitest.states.config.mts](../../web/vitest.states.config.mts): the provider `@vitest/browser-playwright` of the workspace's Vitest, the Chromium of the locked Playwright (no second browser), `--font-render-hinting=none` as the renders (`CHROMIUM_TEXT` of [paths.ts](../../web/e2e/renders/paths.ts)), the light scheme, UTC, English; the German pass's [vitest.states.de.config.mts](../../web/vitest.states.de.config.mts) reads `messages.de.xlf` with Angular's own reader, and [states-locale.ts](../../web/src/app/testing/states-locale.ts) loads it before the first spec (`loadTranslations`, the locale `de`) ([Q-UI-1141](../spec/api-and-ui.md#q-ui-1141--the-runners-browser-is-configured-in-a-runner-file-of-its-own-with-the-one-playwright-and-text-without-hinting)) |
| The helper | [testing/states.ts](../../web/src/app/testing/states.ts): `expectState(name, open)` opens the state afresh in each window, hides the page behind an open dialog, measures, writes the picture with `UI_STATES_PICTURES=1`, in the light scheme and in the dark one; `openDialog` opens through `QuaderDialog` with the options of the dialog's call site; `click` and `fill` take a button's or a field's English text and find its German words in the German pass; `openInPage` renders a component inside the shell's panel (`quader-root > main.content`); `serverFailure()` and `fieldRefusal()` are the two refusals a state shows, `failNext` and `failAlways` make a fake's method give them ([Q-UI-1142](../spec/api-and-ui.md#q-ui-1142--a-state-is-measured-in-two-windows-in-the-light-scheme-and-fails-on-any-finding), [Q-UI-1143](../spec/api-and-ui.md#q-ui-1143--a-dialogs-failure-is-shown-in-its-longest-shape-and-its-validation-by-the-refusal-a-person-meets)) |
| The states | one `*.states.spec.ts` per area beside its code: `shared/` (the confirm shapes; conflict, diff and both session dialogs; tooltips; the error notice's seven failures, R-UI-216; a control that stays in place while its fold opens; a list of cards that measures itself and moves nothing; the crop dialog of `picture/`, moved by the real pointer and by touch, its previews' pixels, and its fit into 390 by 700 px), `features/projects`, `users` (users, groups, service accounts), `tokens` (Rotate, the secret, Bastions, an issued CI token), `limits`, `upstream`, `settings` (signing), `repositories` (and Upload collection, `ansible-upload.states.spec.ts`), `permissions`, `vulnerabilities` (triage, malware, signatures), `packages` (a version's npm tags: a tag's tooltip with the longest package name, **+N more**) |
| The proof | [testing/states.states.spec.ts](../../web/src/app/testing/states.states.spec.ts): a copy of a dialog whose Copy stands 8 px under its name must report `off-line` in this browser, and the same button on its line nothing |

**Add a state.** A new dialog gets its states in its area's file: as it opens, with long realistic data (a long name, a word of
German length where the text is data, many items); after a submit with invalid fields; with the shared error notice of a failure
the screen has no sentence for (`serverFailure()`: the status's sentence, then the status, the time, the request ID with Copy, the code
and the server's text, R-UI-216). The open options are those of the
dialog's call site, named in a comment. Look at each picture (`UI_STATES_PICTURES=1`) against the
[checklist](ui-style-guide.md#checklist): a state passes the checks and can still be wrong to the eye.

**Its own check.** `id-broken` (`brokenRequestIds` of [states.ts](../../web/src/app/testing/states.ts)): at 1,440 px a failure's request ID
in a dialog stands on one line; a dialog narrower than the shared width broke its last letter onto a line of its own in German
(Q-UI-2559). The renders do not run it.

**What it does not do.** The page behind a dialog is hidden for the measurement. The checks of the overlays are `layoutFindings`' own, so they hold here as in the renders: an overlay
inside the window and its content inside the overlay (`overlay-out`), and from 1,024 px no region of a dialog that scrolls sideways
(`sideways`; a table wider than its dialog had been found in these pictures before the check existed). Focus rings show where a
state's dialog put the focus (the CDK's first tabbable element): what a keyboard user sees. Pictures are never written in the
pipeline and never committed. The gap is H-1911 of
[api-and-ui.md](../spec/api-and-ui.md#h-1911--no-check-measures-a-dialog-states-colours).

## How the build reaches the binary

```text
web/ ──npm run build:embed──> web/dist/web/browser/{en,de}/          ──copy──> internal/webui/dist/{en,de}/
                              web/dist/bastion-gui/browser/{en,de}/  ──copy──> internal/bastion/gui/dist/{en,de}/
                                                                       internal/webui/dist/index.html, internal/bastion/gui/dist/index.html
                                                                       (committed placeholders)
internal/webui/dist (package dist):  //go:embed all:*     (dist.FS(), imported by internal/app only)
internal/bastion/gui:                //go:embed all:dist  (gui.Bundle(), the Bastion's own)
web/ ──npm run build:embed──> web/dist/docs/browser/{docs-*.css,main-*.js,media/}  ──copy──> internal/manual/dist/
                                                                       (embed.go committed; the documentation site, manual.md)
```

The second application is the Bastion's read-only web interface ([The Bastion's application](#the-bastions-application)).

- `internal/webui/dist/index.html` is committed. It is a one-page notice and carries the nonce
  placeholder, so `go build ./cmd/quader` works on a clean checkout without Node.js (R-ARCH-003).
- The locale directories `internal/webui/dist/<locale>/` are **not committed**
  ([internal/webui/.gitignore](../../internal/webui/.gitignore) ignores `/dist/*/`). Release builds
  run `npm run build:embed` first. `build:embed` deletes stale locale directories and copies the new
  ones; it never touches `dist/index.html`, so a clean checkout and a built tree both start.
- `webui.New` decides at start-up: no locale directory in the tree means placeholder mode (every
  configured locale serves the placeholder page, `Handler.Placeholder()` is true); every configured
  locale built means normal mode; a mix fails start-up, so a half-built UI cannot ship.
- `build:embed` checks every locale directory against the hashed pattern of
  [internal/webui/hashed.go](../../internal/webui/hashed.go) (Q-UI-140): every file but `index.html` and the copies of
  `web/public` must match it, and no copy of `web/public` may. A change of the builder's names fails here, not in a rolling
  upgrade; `TestHashedPatternOfTheBuild` keeps [hashed.mjs](../../web/scripts/hashed.mjs) equal to the Go pattern.
- The notices of the bundled software (Q-UI-144). Angular writes its `3rdpartylicenses.txt` to `web/dist/web/`, next to
  `browser/`, so the locale directories do not hold it. `build:embed` appends the icon font's licence (`material-icons`,
  Apache-2.0, from `node_modules/material-icons/LICENSE`, which Angular does not collect) and the format logos' notice
  (`public/formats/NOTICE.txt`, Q-UI-227), and writes the file into every locale
  directory after the hashed-name check, because it is not a hashed file. The build fails when Inter's OFL-1.1, the icon
  font's section or a logo's notice is missing; the same check holds for DiceBear (`@dicebear/core`, `@dicebear/styles` with the Bottts entry
  and its "Free for personal and commercial use" text, Q-UI-167), and the build fails when a script of the bundle names
  `api.dicebear.com`. It is served at `/ui/<locale>/3rdpartylicenses.txt` as any file of the locale: `text/plain;
  charset=utf-8`, `no-cache`. The shared asset store does not hold it, since the store takes hashed names only. With
  `QUADER_UI_BUNDLE_MARK=1` a second build that only extracts the licences provides the file, so every binary has one.
  The web job of [release.yml](../../.github/workflows/release.yml) runs `TestR_UI_001_ThirdPartyNotices` on the built tree
  (`make web-embed-test`, `QUADER_UI_BUILT=1`), where the unit job skips it on the placeholder; its report goes to the artifact `test-web`.
- The Go package does not compress. Compression belongs to the edge or a middleware of the server
  shell.

## Serving rules

[internal/webui/webui.go](../../internal/webui/webui.go), mounted at `/ui/` by the server shell:

| Request | Answer |
|---|---|
| `/ui/` or `/ui/<route>` without locale | `302` to `/ui/<locale>/<route>` with the query kept. Locale: `Options.Preference` (the app sets it to `uiLocalePreference` in [internal/app/ui_locale.go](../../internal/app/ui_locale.go): it resolves the `__Host-qdr_session` cookie with `session.Store.Check` as a background request (no touch, no ending of sessions, under the failed-credential throttle), because the authentication stage ignores the cookie on `/ui/`, and reads `user_preferences.locale`; Q-API-184), then `Accept-Language` (q-values, `de-DE` matches `de`), then `Options.InstallationLocale` (the Bastion's, which changes while it runs), then `Options.DefaultLocale` (`webui.Choose`). `Cache-Control: no-store`, `Vary: Accept-Language` |
| `/ui/<locale>` | `302` to `/ui/<locale>/` |
| `/ui/<locale>/`, any path whose last segment has no `.`, the page of a package (`…/packages/<format>/<name>`, `isPackageRoute`) and the page of a folder or file of a repository (`…/repositories/<key>/files/<path>`, `isFilesRoute`), whose last segment may have one | The locale's `index.html` with nonce and document headers (SPA fallback) |
| Any other `/ui/<locale>/<file with extension>` | The file; `404` problem+json if missing or a directory. It never falls back to the index |
| `/ui/<locale>/<hashed file>` the build lacks | From the shared asset store with the headers of the build's own files; `404` when no release published it, `503` with `Retry-After: 1` and `no-store` when the store cannot be asked ([The shared asset store](#the-shared-asset-store)) |
| Method other than `GET`, `HEAD` | `405` with `Allow` |

**Nonce.** `New` reads each `index.html` once. Per response it draws 128 bits from `crypto/rand`
(`rand.Text()`), replaces every `QUADER_CSP_NONCE` with it, and puts the same value in
`script-src 'nonce-…'` and `style-src 'nonce-…'`, which admit nothing else. The Angular build copies the placeholder into the `nonce` attribute of the
script, modulepreload and stylesheet tags and keeps `ngcspnonce` on the root element, from which
Angular reads the nonce for styles it inserts. `New` refuses an `index.html` without the
placeholder, or with a script, style, stylesheet or modulepreload tag that lacks it (`checkIndex`). A file gets `webui.FileCSP`. The CSP is the one of R-UI-001; image origins come from `Options.ImageOrigins` and
must be exact `https://host[:port]` values.

**Caching.** Hashed files get `Cache-Control: public, max-age=31536000, immutable`: a last segment
`<name>-<8 characters of A–Z, a–z, 0–9, _ and ->.<extension>` in at most two plain directories (`webui.IsHashed`, Q-UI-140).
esbuild names the entry files with eight upper-case base32 characters (`main-6E6OBYEH.js`), the chunk optimizer the chunks with
eight base64url characters of either case (`chunk-Bo__WLzq.js`, `chunk-b3RHWPW-.js`); the earlier pattern took only the first, so
the chunks were served `no-cache`. `index.html` and other files (`favicon.ico`, `favicon.svg`) get `no-cache`. The build runs with
`outputHashing: all`, so every script, stylesheet and font is hashed. Unhashed files have no validator yet, so `no-cache` means a
full download each time; that is acceptable for the favicon and revisited if the unhashed set grows.

Mount and options:

```go
h, err := webui.New(webui.Options{
    Locales:       config.Locales(),              // the languages of the build
    DefaultLocale: cfg.UI.InstallationLocale(),   // ui.default_locale, English where it is empty
    ImageOrigins:  nil,                           // exact https origins, appended to img-src
    Preference:    nil,                           // func(*http.Request) string, the user's stored locale
})
mux.Handle("/ui/", h) // do not strip the prefix
```

`Assets` is required: the app passes the build of [internal/webui/dist](../../internal/webui/dist/embed.go) (`dist.FS()`), or the
test's (`app.Options.UIAssets`, `testenv.ReplicaOptions.UI`). The app sets two more: `Shared` (the shared asset store, `nil` on a
replica without the area `ui-assets`) and `OnSharedError` (the log line of a `503`). The Bastion's web interface
([internal/bastion/gui](../../internal/bastion/gui/gui.go), R-BAS-116, R-BAS-117) serves its own bundle with the same handler and sets
the other four: `CSP` (its stricter policy with the nonce's slot), `ReferrerPolicy` (`no-referrer`), `Page` (a page's status and the
fill of its two slots `<!--QUADER_HEAD-->` and `<!--QUADER_PAGE-->`, written after the nonce went in: the head and the text a crawler reads,
R-BAS-121, and `503` with `Retry-After` while the replica holds no catalogue) and `Problem` (its own problem details for the handler's
`404`, `405` and `503`). `IsDocument` says which paths below a locale are a page, `Choose` the locale of an address without one (`Accept-Language`, then the
defaults it is given); the Bastion's page of a refusal and the page of a failed sign-in choose by it too (R-BAS-123).

## The Bastion's application

W-35's P9 (2026-11-26): the Bastion's read-only web interface for anonymous visitors is a second project of this workspace,
`bastion-gui` (root `src/bastion`), built from the main installation's views ([api-and-ui.md](../spec/api-and-ui.md) R-UI-227 to R-UI-230,
[bastion.md](../spec/bastion.md) R-BAS-116 to R-BAS-120). The Go side that serves it is [internal/bastion/gui](../../internal/bastion/gui/gui.go)
([bastion.md](bastion.md#the-web-interface-package-p9)).

| File | Responsibility |
|---|---|
| [public/](../../web/src/bastion/public/favicon.svg) | the Bastion's favicon (`favicon.svg`, `favicon.ico`, the tower), written by `scripts/brand-logo.mjs`; the build `bastion-gui` copies it in place of `web/public`'s (Q-UI-1617); `scheme.js`, the head's script that shows a kept mode before the first paint, which `build-embed.mjs` renames to a hashed name (Q-UI-2598) |
| [main.ts](../../web/src/bastion/main.ts), [index.html](../../web/src/bastion/index.html), [app.config.ts](../../web/src/bastion/app.config.ts) | the bootstrap; the providers: the reads of `data/reads.ts`, the router, an HTTP client with `bastionDataInterceptor` alone (no session, no CSRF), the title suffix "Bastion by Quader" (`TITLE_SUFFIX`, Q-UI-1617); `REPOSITORIES_SHOWN` bound to the state's switch (R-UI-274); the first paint's "Loading Bastion." |
| [app.ts](../../web/src/bastion/app.ts) | the shell `<quader-root>`: the Bastion's mark (`BASTION_MARK`) and its lockup "Bastion" with "by Quader" beneath (Q-UI-1617), the language button with its menu, the mode's toggle, the band of an old state, the way from the start (`BastionTrail`, R-UI-273), the not-ready sentence, the footer with the legal links and "As of"; reads the state with `live()` |
| [app.routes.ts](../../web/src/bastion/app.routes.ts) | the start, a project (`projectDefault`: its repositories, or its packages while hidden), a project's repositories, a repository (`…/repositories/<key>`, by its format; a generic one's folders and files below it, `…/files/<path…>`), a project's packages, a package, a version, the versions' table, the legal pages, Set up client (`…/repositories/<key>/setup`), not found; the guards wait for the state's first answer; the matchers of [package-matchers.ts](../../web/src/app/features/packages/package-matchers.ts) and [files-matchers.ts](../../web/src/app/features/repositories/files-matchers.ts) |
| [data/languages.ts](../../web/src/bastion/data/languages.ts), [data/scheme.ts](../../web/src/bastion/data/scheme.ts) | `BastionLanguages`: the served languages from the page's meta `quader-locales`, their names from `Intl.DisplayNames`, `open` (Q-UI-2597); a new language needs no line here. `BastionScheme`: the system's mode, or the visitor's choice kept in local storage (`quader.scheme`) while it differs (Q-UI-2596) |
| [data/repositories.ts](../../web/src/bastion/data/repositories.ts), [data/trail.ts](../../web/src/bastion/data/trail.ts) | `BastionRepositories`: the public repositories (`repositories`, 404 while hidden) and one of them (`repositories/<p>/<r>`), each read shared for 5 s; `BastionTrail`: the steps a page binds for as long as it lives (R-UI-273) |
| [data/http.ts](../../web/src/bastion/data/http.ts) | `BastionData` (GET below `/ui/data/v1/`; a segment is `seg` of [query.ts](../../web/src/app/api/query.ts), the main application's), `bastionDataInterceptor` (the `ApiError` of a failure, one retry of a read) |
| [data/reads.ts](../../web/src/bastion/data/reads.ts) | `provideBastionReads`: `PackageReads`, `ClientSetupReads` (a file's set-up by its path too), `VulnerabilityReads`, `SignatureReads`, `FileReads` (a folder's document cut into the view's pages, Q-UI-1454), `LegalApi`, `FormatCatalog`, `SystemClients`, `SIGNED_IN`; a package's grade per version from `packages/<id>/vulnerabilities` (R-BAS-128); `MALWARE_SIGNATURES_READ` bound to `malware/signatures`, today's set from the catalogue's state, so the shared malware mark shows at every place and classes a check by the signatures' dates (`ageBySignatures`, R-UI-258); `VULNERABILITY_DATABASE_READ` bound to `vulnerabilities/database`, so an image's grade on a version's page compares its database then with today's (R-VULN-052); `list` by `namePrefix` from the search in the order `relevance` |
| [data/contents.ts](../../web/src/bastion/data/contents.ts) | `narrowContents`: a Debian version's files filtered and continued in the catalogue's document (Q-BAS-151330) |
| [data/times.ts](../../web/src/bastion/data/times.ts) | `VersionTimes`: the times of a version's documents (built, checked, scanned) read from its state document and put back at their JSON pointers (Q-UI-1451) |
| [data/formats.ts](../../web/src/bastion/data/formats.ts), [data/state.ts](../../web/src/bastion/data/state.ts) | the catalogue's document `formats` as the views' format descriptors (bastion.md Q-BAS-590); the state store (`notReady`, `off`, the legal pages read with it, the installation's form of a time set as the form in force, Q-UI-1467, and its theme as the root's `data-theme`, R-BAS-128) |
| [data/projects.ts](../../web/src/bastion/data/projects.ts) | `BastionProjects`: the projects with their display names and descriptions (`/ui/data/v1/projects`), one read shared for a moment by a page and its title (Q-UI-1470) |
| [pages/](../../web/src/bastion/pages) | the start (`/ui/data/v1/projects`, the main installation's table of projects with the count of each one's repositories), a project's head with its tabs (`project-head.ts`), its repositories (`project-repositories-page.ts`), a repository by its format (`repository-page.ts`, composing `views/repositories/` under `repository-head.ts`, R-UI-273), a project's packages (search, sort, a tag's link as the search, the view `package-table`, and below it `documentation-hits.ts`, the documentation the same text finds while `docs` is on, R-UI-232), a package and a version (the views `package-detail-view` and `package-version-view`, never signed in, no act, with the inputs `namespaceLinks`, `downloads`, `dependents` and `advisoryLinks` false: what the Bastion has no page or no figure for; `documentation` bound to the state's `docs`, R-BAS-126); the project's repositories with files above its list (`/ui/data/v1/files`, Q-BAS-400); a generic repository's root, folder or file (`files-page.ts`: the views of `views/files/` with no act, Signatures off, a folder decided by the file's 404); a public repository's Set up client (`setup-page.ts`: the format and class from `/ui/data/v1/repositories/<p>/<r>`, the chosen client's set-up document on the rail of `views/setup/`, no token and no guide, the tower in its picture, R-BAS-129) |

Commands: `npx ng build bastion-gui` (both locales; `--localize=false --stats-json` for a quick look at the metafile in
`dist/bastion-gui/browser-stats.json`), `npx ng serve bastion-gui` (development, no backend: its reads need a Bastion), and
`make web-embed`, which builds both applications and runs the bundle check of R-UI-228 (`scripts/bastion-bundle-rule.mjs`). The specs
of `src/bastion` run with `make web-test` (`npx ng test web --include 'src/bastion/**/*.spec.ts'` alone), its pages' states with `make ui-states` (`bastion.states.spec.ts`, Q-UI-1442). `make web-i18n` extracts both
applications into the one pair of translation files (Q-UI-1441).

### The profile's Bastion

The UI development profile runs a Bastion of its own beside an instance's quader (`make ui-dev-bastion`,
[bastion.sh](../../deploy/ui-dev/bastion.sh); W-35's P9b): one replica of the role `bastion`, its web interface and its documentation
switched on, serving the instance's public catalogue at `https://localhost:19091/ui/` in instance 1 and `19091 + (n - 1) * 100` in
instance n (its operations listener one port above). Instance 1 is the main checkout's; a worktree's builder runs the Bastion of the
instance its checkout claims. What one start does:

1. builds the Bastion's application alone (`node scripts/build-embed.mjs bastion-gui`, about 7 s, with the bundle check of R-UI-228) into
   `internal/bastion/gui/dist/<locale>` (git ignores it) and a binary of its own, `<state>/bin/quader-bastion` (`UI_BASTION_BUILD=0`
   keeps both of the last start);
2. registers the Bastion `ui-dev` at the instance through the management API as the local administrator, switches `gui` and `docs` on,
   and issues a token into `<state>/bastion/token` once; a registration that exists is kept;
3. writes `<state>/bastion/quader.yaml` (the instance's certificate on both listeners, the instance's quader as the main installation with
   the profile's CA, a volume cache of 1 GiB with a catalogue share of 128 MiB, a poll of 2 s, its own imprint in English and privacy
   notice in German) and starts the replica in the foreground, without a `QUADER_` variable of the caller's environment: those are the
   main installation's, which the backend inherits (`QUADER_AGENT_DOCS_SEARCH_URL` of a render with the docs search declared), and the
   role `bastion` refuses every variable that is not one of its settings (R-BAS-002);
4. starts the public catalogue's builder once, after the handshake has reported the base URL, which `server.additional_base_urls` of
   the instance lists (`config.sh`); its triggers follow every publish after that.

A Bastion serves only what it distributes ([authorization.md](../spec/authorization.md) R-AUTHZ-043), and the script registers no
distribution: the renders' setup does, after the seed's repositories exist (`seedDistribution` of
[bastions.ts](../../web/e2e/renders/bastions.ts)): `ui-dev` allows every project with a public repository and distributes every public
repository, the project `upstream`'s included, so its catalogue holds what its renders show; the seed's registration `dmz-berlin`
distributes `web-frontend/npm`, whose **Set up client** offers it (`setup-npm-bastion`). A Bastion started by hand on an instance the
renders never seeded shows an empty start until its projects are allowed and its repositories chosen.

Nothing of it reaches an image, a chart or a release's configuration: the script, the configuration it writes and the second binary are
the profile's. `make ui-renders` starts the Bastion with the backend unless it runs (`UI_BASTION=0` starts none), and its setup waits
until the Bastion has mirrored a builder's run after the seed (`awaitBastionCatalogue` of
[bastion-gui.ts](../../web/e2e/renders/bastion-gui.ts)). The Bastion's pages are screens of the render suite like any other
(`bastion-*`, the kind `anonymous`, in the German pass too, at the Bastion's origin), so the parts of `make ui-renders SHARD=i/n` hold them
([Q-UI-1444](../spec/api-and-ui.md#q-ui-1444--the-bastions-pages-are-rendered-against-the-profiles-bastion-in-every-part-of-the-renders)).

**What a search engine reads** (W-35's P10, [api-and-ui.md](../spec/api-and-ui.md) R-UI-231, [bastion.md](../spec/bastion.md) R-BAS-121).
`index.html` holds two slots the Bastion's Go handler fills, `<!--QUADER_HEAD-->` after the charset and `<!--QUADER_PAGE-->` in the root
element after the spinner, and no `<title>` of its own; keep both where they are. The routes of a project's list, a package, a version and
the versions take their titles from the address (`packagesTitle` and its neighbours in `app.routes.ts`), in the words of the server's head
(`internal/bastion/gui/page/texts.go`): a change of one is a change of the other. The same holds for the project Upstream's description
and the declared repositories' names (`UpstreamDescription`, `WellKnown`, R-UI-272): `TestR_UI_272_TheCrawlerTextsMatchTheApplicationsGermanWords`
reads `messages.de.xlf` and fails when the two differ, and a preset a format adds needs its words in both tables
(`TestR_UI_272_EveryDeclaredRepositoryHasItsWords`, `upstream-project.spec.ts`). In the shared views the grade and the findings stand in a
`span` or `div` with `data-nosnippet`, and `quaderDownload` sets `rel="nofollow"` on its link.

**A view stays usable by both.** A view takes its reads from the abstract classes of `api/` and the plumbing that each application
binds (`FormatCatalog`, `SystemClients`, `MEMORY_OWNER` of the disclosure's memory, `LegalApi`); a helper it imports lives in a module
without a client (`api/refs.ts`). A new import that brings the API client, the session, a screen or a dialog into the Bastion's bundle
fails `make web-embed` with the module's name.

## The shared asset store

A rolling upgrade runs two releases side by side, and the edge spreads one page's requests over both: the `index.html` of one
release names `main-<hash>.js`, `polyfills-<hash>.js` and `chunk-<hash>.js`, which the other release's build does not have (F-58,
R-HA-020). Every replica that serves the UI therefore publishes the hashed files of its build to a store that every replica reads,
and serves a hashed file its own build lacks from there ([Q-HA-120](../spec/ha-and-helm.md#q-ha-120--how-a-replica-serves-a-hashed-ui-file-of-the-other-release)
to [Q-HA-125](../spec/ha-and-helm.md#q-ha-125--the-rolling-upgrade-from-a-release-without-the-store-stays-strict)).

```text
replica of release N (api, web, all)                         replica of release N-1
  start-up: wireUIAssets ─ Publish(build of N) ─┐              GET /ui/en/main-<N>.js
  hourly:   Keeper ─ renew, publish missing,    │                own build? no ─ hashed? yes
            prune rows not renewed for 7 days   ▼                       │
                                     blob store (content, INV-4)  ◄─────┤ Store.Asset: ui_assets (locale, path) → blob,
                                     ui_assets  (locale, path,         │ read and verified, kept in memory
                                                 blob, seen_at)  ──────┘ → 200 with the headers of its own files
```

| File | Responsibility |
|---|---|
| [internal/webui/hashed.go](../../internal/webui/hashed.go) | `IsHashed` (the pattern of R-UI-001, Q-UI-140), `HashedFiles` (a build's hashed files by locale and path) |
| [internal/webui/dist/embed.go](../../internal/webui/dist/embed.go) | `FS`: the main installation's build as the binary embeds it, a package of its own that only `internal/app` and the tests import, so the Bastion's closure never holds it (R-BAS-116) |
| [internal/webui/shared.go](../../internal/webui/shared.go) | The interface `Shared` and `ErrNotShared`; the replica's memory of the store (files up to 32 MiB, read again after an hour and served on while the store cannot be asked, misses for 10 s, one read per name in flight that ends even when the store panics, 10 s per read); `serveShared`: the file, `404` or `503` (Q-UI-141) |
| [internal/webui/shared/shared.go](../../internal/webui/shared/shared.go) | `Store`: `Asset` (the list of names first, read at most once a second and only for a name it lacks, [names.go](../../internal/webui/shared/names.go); then the row and `readVerified`: the blob read with verification whatever `storage.download.verify` says and a second check of the length and the SHA-256, Q-UI-143), `Publish` (hash the build's files; renew the rows that hold its bytes; read which files have a row with its bytes and a live, `ok` blob; commit the others in batches of 32 through `blob.CommitAll`, whose link inserts or replaces a row as Q-UI-142 says; a blob whose row stays with other bytes is queued for the collector), `Prune` |
| [internal/webui/shared/keeper.go](../../internal/webui/shared/keeper.go) | `Keeper`: `PublishAtStart` (attempts and retries within `PublishWait`, a minute, as one deadline), the loop (`RenewEvery` after a cycle that succeeded, a minute after one that failed), the retention (`Retention`, 7 days) |
| [internal/app/wire_ui_assets.go](../../internal/app/wire_ui_assets.go) | The area `ui-assets` (`api`, `web`, `all`): the store over the `infra` area's database and blob store, the publish before ready, the keeper; `uiShared` for `startClient` |
| [00043_ui_assets.sql](../../internal/meta/postgres/migrations/00043_ui_assets.sql), [ui_assets.sql](../../internal/meta/postgres/queries/ui_assets.sql) | The table (primary key `(locale, path)`, `blob_sha256` with the guard and release triggers of R-STOR-003, `seen_at`), export class transient ([tables_ui.go](../../internal/meta/postgres/tables_ui.go)); the statements `GetUIAsset`, `UIAssetsPresent`, `InsertUIAsset`, `TouchUIAssets`, `PruneUIAssets` |

Rules the code keeps:

- A file is named by its locale and its path. The name's hash covers the code before the translations are inlined, so the `en` and
  `de` builds share every name and most of the files differ between them; a later release that changes only a translation keeps the
  names too. A replica always serves its own file first. A replica renews only the rows that hold its own bytes; a row with other
  bytes stays while a build with those bytes renews it, and is replaced when no such build renewed it for 2 hours or its blob is
  damaged ([Q-UI-142](../spec/api-and-ui.md#q-ui-142--which-bytes-the-shared-store-keeps-for-a-name-that-two-builds-fill-differently)).
- Every read of the store is verified, whatever `storage.download.verify` says
  ([Q-UI-143](../spec/api-and-ui.md#q-ui-143--a-file-of-the-shared-store-is-verified-whatever-storagedownloadverify-says)).
- Only `IsHashed` paths are published and looked up; `index.html`, the routes and `favicon.ico` are always the replica's own.
- The publish at start-up runs before the client listener opens, so the first `index.html` a new replica serves names only files the
  old replicas can already serve. A store that does not take the build within a minute is logged and the replica starts anyway
  (Q-HA-123).
- The first release with the store cannot serve the files of a release before it (they were never published): an upgrade from such
  a release can still meet the `404` once (Q-HA-125).

Tests: `TestIsHashed`, `TestHashedFiles`, `TestSharedAssets`, `TestSharedCacheBound`, `TestChunkCaching` and
`TestHashedPatternOfTheBuild` ([internal/webui](../../internal/webui/shared_test.go)); `TestR_UI_001_ThirdPartyNotices`
([notices_test.go](../../internal/webui/notices_test.go)); `TestAssetAsksOnlyForHashedNames`,
`TestKeeperLifecycle` ([internal/webui/shared](../../internal/webui/shared/shared_test.go)); `TestR_HA_020_SharedUIAssets` and
`TestR_HA_020_SharedUIAssetsWithoutTheObjectStore` ([test/integration/uiassets](../../test/integration/uiassets/uiassets_test.go)): two
replicas with different builds on one database and object store, every file of one's `index.html` loaded from the other with its
own bytes, a lazy chunk and a font, an unknown name `404`, an unhashed path never from the store, the rows put back after they were
deleted, the retention and the queued blobs, and `503` while the object store is away; `TestUpgrade_R_HA_020_AcrossTwoBundles`
([e2e.md](e2e.md#the-upgrade-tests)).

## Screens of the catalog area

| Route | Component | Services | Notes |
|---|---|---|---|
| `/repositories`, `/projects/:project/repositories` | [repository-list](../../web/src/app/features/repositories/repository-list.ts) | `RepositoriesApi`, `JobsApi` (progress) | Data table (no sort control: the API takes no `sort`); the name cell `.icon-name` (`<quader-format-mark>` before the key, the format's name its tooltip, the description under it, Q-UI-425, R-UI-020); visibility (`repositoryVisibilityColumn` of `repository-class.ts`), class (a system-only format's repository as **System** with its tooltip, the filter's Local and System mapped onto the API's `class` and `format` by `classFilterQuery`, Q-UI-1202, Q-UI-1203), the size (`logicalBytes`, `formatSize`, the exact bytes as its title, R-STOR-049) and **Set up client** beside the menu, no address (Q-UI-426); at `/repositories`, the repositories the caller can see in every project (`GET /api/v1/repositories`, Q-UI-1040, Q-UI-1042), also the column project (`<quader-project-link>`, Q-UI-424) after the repository and the last activity for `repositories:write-config`, the repository and the project sharing the room by their content and the others as wide as their values (Q-UI-563), a system repository of `upstream` with the badge **System** after its key and, while it answers no client, no **Set up client** (R-UI-193, Q-UI-896, Q-UI-902), the drawer's project a select of `ProjectContext.projects()` by display name, the line under the heading saying where a repository is created, and no **New repository**; the format's display name (`formatLabel`) names the icon and the drawer's options; the head of the list with the search `q` and the drawer's `project`, `format`, `class`, `state`, applied into the query, the set ones as chips; every row links to `/projects/<project>/repositories/<key>` and records the visit in the search's store (`FrequentPlaces`); inside a project (the route carries `:project`) the list is that project's, without the Project column and the project filter, and **New repository** opens the project's format chooser; on the page of the project `upstream` its system repositories are none of the list's rows and stand below it in the closed `<quader-disclosure>` **System repositories** with their number (R-UI-192, Q-UI-891): read by name once per visit (`systemLoad`, Q-UI-893), filtered in the browser by the head's filters with `listAdmits`, opened by a filter that matches one of them and closed by one that matches none (Q-UI-894), each row the list's own (`ng-template #repositoryRow`) without **Set up client**; the Settings action of a row goes to the repository's `…/settings`; cursor "Load more"; delete with typed key and job progress; no "Recently opened" (the side bar's, R-UI-167); inside a project the header's one muted line is the project's description and, for a plain user, whom to ask (`headerLine`, [Q-UI-323](../spec/api-and-ui.md#q-ui-323--a-projects-repository-list-says-in-one-muted-line-what-the-project-is-and-whom-to-ask-recently-opened-is-the-start-pages)) |
| `/projects/:project/repositories/new` | [repository-format-chooser](../../web/src/app/features/repositories/repository-format-chooser.ts) | `RepositoriesApi` | The format chooser ([R-UI-080](../spec/api-and-ui.md#r-ui-080--a-new-repository-the-format-first-then-one-form-that-names-it), Q-UI-340): the installed formats of `GET /api/v1/formats` but a system-only one (`creatableFormats` of [repository-class.ts](../../web/src/app/features/repositories/repository-class.ts), Q-UI-1200) as tiles under the choice **What to create** (the input `kind`: **Repository set** unless `?kind=one`), each a link to `/projects/<project>/repositories/new/<format>/set` while the set is chosen and the format forms one (`formsSet` of [repository-set-model.ts](../../web/src/app/features/repositories/repository-set-model.ts)), else to `/projects/<project>/repositories/new/<format>`, under **Search by package type** ([Q-UI-2095](../spec/api-and-ui.md#q-ui-2095--the-chooser-offers-the-repository-set-first-and-the-set-has-its-own-form)); Enter opens the one format left; no Next; the input `systemOnly` adds the note of a system-only format's address with the link to its repository, found by `GET /api/v1/repositories?format=` (Q-UI-1201) |
| `/projects/:project/repositories/new/:format/set` | [repository-set-create](../../web/src/app/features/repositories/repository-set-create.ts) | `RepositoriesApi`, `ProjectsApi` | The repository set ([R-UI-023](../spec/api-and-ui.md#r-ui-023--quick-repository-setup)), titled by `newSetTitle`: the [Upstream](#the-upstream-section-of-a-remote-repository) section of the remote (a `RepositoryForm` of class remote), one **Visibility** for the three, the three keys from `getRepositoryDefaults` per class under the closed **Advanced settings**, **Show as API request**; one `quickSetup` request, errors mapped to their part (`partOf`), then the virtual repository's `setup` page (Q-UI-2096); a format without remote or virtual gets one sentence and the link to the single form |
| `/projects/:project/repositories/new/:format` | [repository-create](../../web/src/app/features/repositories/repository-create.ts) | `RepositoriesApi`, `ProjectsApi` | One form titled after the format (`newRepositoryTitle` titles the route, Q-UI-353): the project is the address's, named in the line under the title (a repository is created in its project, Q-UI-1040), **Class** (a radio group preset to local), **Key** from `suggestedKey` and **Visibility** from `getRepositoryDefaults` (R-REPO-063; both left to the server when the defaults cannot be read; the key, the cache periods and the mirror numbers take a default that arrives while they have the focus only once they are left, `heldWhileFocused` of [shared/held-while-focused.ts](../../web/src/app/shared/held-while-focused.ts), [Q-UI-702](../spec/api-and-ui.md#q-ui-702--a-default-that-arrives-while-its-field-has-the-focus-waits-until-the-field-is-left)), **Description**, the class's own group (the [Upstream](#the-upstream-section-of-a-remote-repository) section, or the member picker and the deployment target), one closed **Advanced settings** (notes, paths, access details, the Mirror group with the format's `mirror` member, the format's settings), **Show as API request**; `createBodyOf` writes only what differs from a default; an unknown format shows the chooser with a notice, a system-only format the chooser with its note and no form (`systemOnlyFormat`, Q-UI-1201); errors after a field was left or Create pressed, with a summary that opens Advanced settings; `Idempotency-Key` from the moment the form opens |
| `/projects/:project/repositories/:key` | [repository-content](../../web/src/app/features/repositories/content/repository-content.ts) | `RepositoriesApi`, `PackagesApi`, `VulnerabilitiesApi`, `FilesApi`, `ClientSetupReads` | The content of a repository (R-UI-052): the shared page header (key, description, format, class; no address field, R-UI-169; the actions **Set up client**, **Settings** and the menu, **Set up client** opening `…/setup` of the repository (`setupCommands` of [project-links.ts](../../web/src/app/core/project-links.ts), R-UI-126, [Q-UI-321](../spec/api-and-ui.md#q-ui-321--a-repositorys-client-setup-is-reached-one-way-the-headers-set-up-client-opens-the-setup-for-the-repository)); a system repository of `upstream` (`system`) has none, no upload or new folder and no sentence about clients, [Q-UI-896](../spec/api-and-ui.md#q-ui-896--no-screen-offers-a-client-action-for-a-system-repository-one-function-decides-the-link), no address for downloads by path on the tab **Details** and no button **Pull** or **Install** in a row, [Q-UI-898](../spec/api-and-ui.md#q-ui-898--nothing-offers-what-a-system-repository-refuses-no-address-no-download-no-command)), then `<quader-repository-tabs>` of [repository-tabs.ts](../../web/src/app/features/repositories/content/repository-tabs.ts) where the page has two tabs or more (`tabStrip`: **Upstream** and **Downloads** of a remote for a signed-in caller, `remoteTabs`; **Details**, the last, where `hasDetails`, Q-UI-1067; the route `…/details` with `data.tab` `details`, whose address leads to the content when the page has no details for its reader), then the content, captioned Images, Packages or Files. A package format lists through `<quader-repository-items>` (`GET /packages` with `repository`, `format`, `q`, `sort`, `include=vulnerabilities`; the column of grades, `<quader-grade>` of `vulnerabilityGrade` in the words of the versions table (R-UI-143), appears when the answer carries grades, and `sort=grade`/`-grade` is the server's sort over the whole list, Q-UI-373; a row opens `<quader-repository-item-versions>` in a `collapse-region`: its ten newest from `…/versions?repository=…&sort=-version` (`OPENED_VERSIONS`, read on past a short page by `PagedList`; a model's ten newest by their date, every commit read and sorted by `newestCommitsFirst` of [commit-name.ts](../../web/src/app/views/packages/commit-name.ts), [Q-HF-55](../spec/formats/huggingface.md#q-hf-55--a-models-commits-are-listed-newest-first-by-their-date-never-by-their-hash)), for OCI the list by content (`group=content`): one row per image, tracked by its digest, the cell `<quader-image-tags>` of [image-tags.ts](../../web/src/app/views/packages/image-tags.ts) with the leading tag, four other tags (`OPENED_OTHER_TAGS`) and "+N more", the signature badge, and the link **All N tags** where the list goes on or a row leaves a tag out (Q-UI-1130, Q-UI-1150); the grade of each from `…/vulnerabilities?repository=…`, read again every 3 s while a version shown waits for its scan (`checkWaits`, Q-UI-1151), and at the end of each version's row, as of each item's row for its latest version, `<quader-client-command-menu>` of [client-command-menu.ts](../../web/src/app/views/packages/client-command-menu.ts) (Q-UI-1066): a button with the format's client verb (`commandVerb` of content-shape.ts: **Pull**, **Install**, **Download**) and a chevron that opens a non-modal dialog in a CDK connected overlay (`cdkConnectedOverlay`, 48 rem wide and at most the window less 32 px, placed again as it grows), a section per client of `clientsOf` with `<quader-client-command>` (a one-line command as `<quader-address-field>` across the panel, `in-menu`), read ahead on the button's pointer, press or focus through the page's `CommandReads` ([command-reads.ts](../../web/src/app/views/packages/command-reads.ts)) and, still read on open, a `<quader-skeleton>` bar of its field (R-UI-217); the focus goes into the panel, Tab stays in it (`cdkTrapFocus`), and Escape, a click outside and the button close it with the focus back on the button; for a system repository and a disabled one no button and no column of actions, `closed` of the components, Q-UI-898, Q-UI-965); generic lists `<quader-repository-files>` as its root (see the next row); an empty repository's empty state is a sentence without a button, whose second half (`fill`: `publisher` for a caller who may `deploy` at the root, `other`, `none` for a disabled repository) says what fills it and for whom (`emptyContentText` of content-shape.ts, R-UI-144); the words and columns per format, and for an OCI remote the words of a cache (Fetched, Q-UI-217), are [content-shape.ts](../../web/src/app/views/repositories/content-shape.ts). The tab **Details** (the view `details`, `.repository-details`) holds the further addresses with their labels (`otherAddresses`: the address for downloads by path, which Set up client does not show; for the full document built from the catalog after the format's address, `addresses`), the upstream (**Caches**) and the members (**Resolves from**) |
| `/projects/:project/repositories/:key/setup` | [client-setup](../../web/src/app/features/setup/client-setup.ts) | `RepositoriesApi`, `ClientSetupReads`, `GuidesApi`, `TokensApi` | Set up client (R-UI-120); see [Set up client and the guides](#set-up-client-and-the-guides) |
| `/projects/:project/repositories/:key/files/{path…}` (and the root of a generic repository) | [repository-content](../../web/src/app/features/repositories/content/repository-content.ts), [repository-files](../../web/src/app/features/repositories/content/repository-files.ts), [repository-file](../../web/src/app/features/repositories/content/repository-file.ts) | `RepositoriesApi`, `FilesApi`, `SessionStore.check`, `QuaderDialog`, `Confirm` | The folders and files of a repository on its page (R-UI-010 to R-UI-012, [ADR-203](../decisions.md#adr-203--browse-goes-a-repositorys-files-live-on-its-page)). `filesMatcher` in [repositories.routes.ts](../../web/src/app/features/repositories/repositories.routes.ts) binds the path after `files` to the input `filePath`, the title is the path's last segment (`filesTitle`) and the breadcrumb ends at the repository (`data.belowTrail`, Q-UI-510); the path below the header carries the folders, collapsed below 64 rem (Q-UI-521); `filesCommands` of [project-links.ts](../../web/src/app/core/project-links.ts) builds every link. The shell reads the item at the path once (`itemRead`) and shows `<quader-repository-files>` for a folder or `<quader-repository-file>` for a file, under a trail of the folders with a copy button for the path; a package format's root says that these are its raw files (Q-UI-511). `permissions` is one batched `SessionStore.check` of `deploy`, `overwrite` and `delete` at the path, narrowed to what the repository allows (Q-UI-512). The folder lists `GET …/children` in pages of 200 (`FILES_PAGE`, Q-UI-513) through `PagedResource`, with a client-side filter, the time as `<quader-time-ago absolute="title">` (Q-UI-518, Q-UI-431) and **Upload files** (`UploadDialog`), **New folder** (`FolderDialog`), and **Delete folder** in the folder's menu (`folderMenu`); a file's **Download** (`contentUrl`, else `downloadUrl`) and **Delete** stand at the end of the path's row (the shell's); in a generic repository **Download** is the `[mainAct]` of `<quader-client-command-menu split>`, whose panel holds the address, a tab per client (curl, wget, PowerShell) with the server's command for the file's `path` and its check by `sha256` (R-GENERIC-017), a file's row has the same panel as its act and **Upload files** the folder's upload (`section="publish"`); the file shows the download address (a package format's raw file, or a refused generic file), the facts (the media type in a word, `media-type-words.ts`; a package's file names its version as a link, from the description's `package`, Q-API-573), and a closed **Details** with every checksum, the statistics (read when it opens) and the API's view. A system repository of `upstream` answers every download by path 404: its file has no **Download**, no download address (one sentence, `data-testid="file-system"`, in its place) and no **Download with curl**, and its folder's rows no copy button and no column for it (`system` of each component, from the qualified name, R-UI-193, Q-UI-898, Q-UI-899). The shell runs a delete (`remove`: the count of `countBelow`, the confirmation, `deleteItem`, a job's progress, the folder above) |
| `/projects/:project/repositories/:key/settings` | [repository-detail](../../web/src/app/features/repositories/repository-detail.ts) | `RepositoriesApi`, `ProjectsApi`, `UpstreamApi` (a well-known repository's state) | A repository of the project `upstream` (`managed`, R-UI-190, Q-UI-842): the key and the description, the visibility, the upstream's address and account read-only with the line "Managed in Admin area › Upstream registries." linked to its page, **Offline**, the patterns and the notes editable (`canSave`), no Mirror, Hide existence or Service accounts, Advanced only with **Delete cache** of a registry that is off (`cacheAlone`, no system repository), the state's badge in the header. Every other repository: one column of sections ([R-UI-087](../spec/api-and-ui.md#r-ui-087--the-repositorys-settings-page), Q-UI-351): the key (read-only) and the description at the top, then open: Visibility, the [Upstream](#the-upstream-section-of-a-remote-repository) of a remote, the Members of a virtual repository; then closed `<quader-disclosure>`s: Mirror (the [status panel](#the-mirror-status-panel) while open), the format's settings, Access details, **Names** (a local repository of a format with claims: [repository-names.ts](../../web/src/app/features/repositories/repository-names.ts) over `ClaimsApi` of [claims-api.ts](../../web/src/app/api/claims-api.ts), the rows of [names-model.ts](../../web/src/app/features/repositories/names-model.ts); one `PUT …/claims` of every manual claim with `If-Match` through `ShadowingConfirm`, a 412 of an automatic claim written again on the new tag, Q-UI-1730; also under the reduced view's facts for a holder of `manage`), Administrator notes, Signing keys and Indexes (a local or virtual Debian repository, [The Debian screens](#the-debian-screens)), Import tasks and Tombstones (Ansible), **Cache** (a remote or virtual repository that serves, for whoever may manage it, the consumer view too: `RemoteCacheInvalidation` of [remote-cache.ts](../../web/src/app/features/repositories/remote-cache.ts), one **Invalidate cache** button whose question `CacheInvalidateDialog` posts `…/cache/invalidate` with `scope` `all` for a remote, path prefix and scope under its own **Advanced**, Q-UI-2098), Details, API, and **Advanced** (Disable or Enable after a confirmation; **Delete cache** of a disabled remote, [remote-cache.ts](../../web/src/app/features/repositories/remote-cache.ts) over the storage figures' `usedBytes` and `DELETE …/cache`, shown by the session's permission check of `delete` and `alone` in an Advanced of its own for a holder who may not change the settings (`cacheAlone`, `consumerCache` in the consumer view), Q-REPO-505; Move, Delete, Q-UI-352). Each section that edits the document saves its members only (`sectionPatch` of [settings-sections.ts](../../web/src/app/features/repositories/settings-sections.ts)) with `If-Match`; a 412 opens the conflict dialog for that section, and every other section keeps its unsaved edits (`rebaseForm`); a closed section with an unsaved change says so after its title (the disclosure's `note`); the lists of a closed section load when it is first opened; consumer view without a form; no client address, neither in Details nor in the consumer view (R-UI-169); the guide is on the repository's **Set up client** (R-UI-120) |
| `/admin/endpoints` | [endpoint-list](../../web/src/app/features/endpoints/endpoint-list.ts) | `EndpointsApi` | Data table; the page header's description says where endpoints come from (Q-UI-569); name and rule count sort in the browser because the API answers the whole list; inert names flagged |
| `/admin/endpoints/:endpoint` | [endpoint-detail](../../web/src/app/features/endpoints/endpoint-detail.ts) | `EndpointsApi`, `RepositoriesApi` | Read-only configuration, mode `all` banner, rule table with the enable switch (`PATCH {enabled}`), client addresses |
| `/admin/endpoints/:endpoint/rules/new`, `…/rules/:name` | [exposure-rule-editor](../../web/src/app/features/endpoints/exposure-rule-editor.ts) | `EndpointsApi`, `RepositoriesApi` | Dimensions by pattern subject; preview through `check-exposure` after 500 ms; diff dialog before `PUT`; create with an idempotency key |
| `/admin/audit`, `/security/audit` | [audit-log](../../web/src/app/features/audit/audit-log.ts) | `AuditApi`, `SearchApi`, `TokensApi`, `RepositoriesApi` | One screen under two entries (`AUDIT_CAPABILITY`, the route of [security.routes.ts](../../web/src/app/features/vulnerabilities/security.routes.ts) guards itself). The horizon in the header (`HORIZONS`, the storage page's periods); the search beside **Filters** ([audit-search.ts](../../web/src/app/features/audit/audit-search.ts), projected into the list head's `headSearch` slot: people, service accounts and tokens from the suggestions, an address or a network recognised as typed by [audit-address.ts](../../web/src/app/features/audit/audit-address.ts), one chip per kind in the field); the strip ([audit-strip.ts](../../web/src/app/features/audit/audit-strip.ts) over the shared [cell-strip.ts](../../web/src/app/shared/ui/cell-strip.ts), `countLevel` and `levelRanges`; read with the list, every 5 min in the live cycle for cells longer than an hour). Data table (always newest first, no sort control); the target first, its parts and their pages from [audit-target.ts](../../web/src/app/features/audit/audit-target.ts) (the packages' formats read in one list through `RepositoriesApi.listAll` when a row names a repository not known yet, at most once a minute; a namespace by `NamespaceRules`), each opened in a new tab; the action is text, its key breaking after its dots only (`keyParts`, Q-UI-567); the row's **Details** (`a.details-link`, under the outcome, so the log keeps five columns beside an opened event) opens the event in the same tab; the outcome is a badge; the search, the filters, the horizon and the open event in the query; keyset "Load more"; UTC switch; export links. The rows come from `AuditApi.rows` (`GET /api/v1/audit/rows`, R-OPS-055, R-OPS-056): one act of several items (a download, a push or a publish, a delete, the writes, the data keys) is one row, its act's word in the action (`actLabel`) and its unit and figures in the target ([audit-group.ts](../../web/src/app/features/audit/audit-group.ts)), opened in place by its chevron to its first ten items (`opened`, kept by the first event's ID across the live refresh; an item that is no file named by its action and version, `isFileItem`) with **All N items** to `?group=<id>`, which lists `AuditApi.rowEvents` as rows of single events, oldest first, without the exports; the fake `FakeAuditApi.rows` forms the rows as the server does (`auditRowsOf`). Every event type has a name in [audit-labels.ts](../../web/src/app/features/audit/audit-labels.ts): [audit-actions.fixture.ts](../../web/src/app/features/audit/audit-actions.fixture.ts) is the audit registry, written by `TestR_UI_037_EveryAuditEventTypeIsInTheUIFixture` (`go test ./internal/api/v1 -run EveryAuditEventType -update-audit-actions`), which fails while it is stale, and `audit-labels.spec.ts` fails on a type without a name or with another type's name. The action filter's suggestions (`actionSuggestions`) are the same fixture's prefixes and types |
| `/admin/dashboard` | [dashboard](../../web/src/app/features/system/dashboard.ts), [dashboard-model.ts](../../web/src/app/features/system/dashboard-model.ts) | `SystemApi` (`info`, `replicas`, `overview`, `releaseCheck`), `EncryptionApi`, `BackupsApi` (`summary`) | The first admin screen ([Q-OPS-175](../spec/operations-and-observability.md#q-ops-175--the-admin-dashboards-runtime-figures-come-from-a-snapshot-each-replica-writes-with-its-heartbeat)); `/admin` leads here with `settings:read` (`adminHomeGuard`). Cards: instance bar, whose state is the worst error or warning of `serviceStatus` (the status screen's rule) and the informing "Replicas are being replaced"; **Version** ([version-card.ts](../../web/src/app/features/system/version-card.ts), R-OPS-1080: the stored check beside the running version, its sentence by `state`, a failure's reason in the words of the connection tests); one per role from `roleGroups` with `roleLoad` (sums of the replicas' `runtime` snapshots, worst p95, lost replicas left out, `nodes` null and its row left out where no ready replica names its node, Q-UI-604); PostgreSQL, Valkey and the object store with `checkSummary` (slowest `durationMs`); counts of `/system/overview` with links, the card **Artifacts** first (`artifacts.count`, `artifacts.bytes` gross and `storage.bytes` deduplicated, linked to Settings › Storage, R-OPS-004); the row **Last backup** of the card Operations from `lastBackup` (the time, **Overdue**, **No backup yet**) and **View backups**, both left out where the summary cannot be read (R-UI-165). Refresh every 15 s with a pause; reads every resource through `valueOf`, because a resource in its error state throws on `value()` and would stop the whole template |
| `/admin/system` and its tabs | [system-page](../../web/src/app/features/system/system-page.ts), [system-refresh.ts](../../web/src/app/features/system/system-refresh.ts) | `SessionStore` | The page **System status** (R-UI-164): one header with **Pause automatic refresh** and **Refresh now**, which act on the shown tab through `SystemRefresh` (the tab registers its reload and reads `paused`, Q-UI-651), the strip of the tabs **Status**, **Jobs**, **Backups** as `tab-nav` links for a holder of `settings:read` (Q-UI-652), and the `router-outlet` of the three routes below. The routes are children of a route without a title, so the breadcrumb and the document title end with the tab's |
| `/admin/system` (tab Status) | [system-status](../../web/src/app/features/system/system-status.ts) | `SystemApi`, `EncryptionApi`, `JobsApi` | The summary line from `serviceStatus` (same file as below): the conditions with their levels, errors and warnings first, then what informs; the level of a replica lost without draining is the constant `LOST_REPLICA_LEVEL` (Q-UI-600 to Q-UI-603). Replicas by role (`roleGroups` in [system-status-model.ts](../../web/src/app/features/system/system-status-model.ts): the groups `api`, `packages`, `worker`, then `web` and `all` while listed, a sub-group per pool, Q-UI-107, Q-UI-110), then the group `scanner` from `SystemApi.scanners()` (`GET /api/v1/system/scanners`, R-OPS-048): a sub-group per kind named with its tool and `<quader-scanner-replicas view="system">` in it, the shared table of [shared/scanner](../../web/src/app/shared/scanner/scanner-replicas.ts) (`scannerGroups` and `waitingScanners` of [scanner-model.ts](../../web/src/app/shared/scanner/scanner-model.ts); the header warns "No ready replica of `<kind>`" for a reporting kind without a ready replica; a failure of the read stands in the group's place, Q-UI-897; an image scanner's rows carry the database their pod holds under the tool, `podDatabase`, and the kind's heading an informing line from `databaseLag` while ready pods do not hold the database in use, Q-UI-915), key card with per-replica rings, scheduled tasks card, recent jobs The section **Workers** is [worker-load.ts](../../web/src/app/features/system/worker-load.ts), its words and figures [worker-load-model.ts](../../web/src/app/features/system/worker-load-model.ts) (R-UI-038, Q-UI-2527 to Q-UI-2529) |
| `/admin/system/jobs` (tab Jobs) | [jobs-page](../../web/src/app/features/system/jobs-page.ts) | `JobsApi` | The head of every list, **Filters** with `kind` and `state` in its drawer and the set ones as chips (Q-UI-566); refreshes itself while a job is active, paused by the page's header; cancel; the state a badge in the words of `jobStatusText` ([job-table.ts](../../web/src/app/features/system/job-table.ts)). The result cell shows a failed job's `error` code, `detail` and "Attempt n of m" (Q-UI-172) |
| `/admin/system/backups` (tab Backups) | [backups-page](../../web/src/app/features/system/backups/backups-page.ts) | `BackupsApi` | The backup job (R-UI-048, [the backup page](backup.md#the-backups-screen)): read-only, every request a GET; the card Verification and the list Verifications (R-BAK-019); the runs' filters `operation` and `state` in the drawer of the list head (Q-UI-566) |

Every screen has a loading, an empty, an error and a filled state, covered by component specs that run axe (no serious or critical violation).
Decisions: Q-UI-14 (forms), Q-UI-15 (`ui.*` constants), Q-UI-16 (upload), Q-UI-17 (tree), Q-UI-18 (repositories), Q-UI-19 (endpoints, audit, status),
Q-UI-78 to Q-UI-81 (the format settings).

## The repository settings form rendered from the format's schema

R-UI-021 and R-ARCH-004: the member of the repository document named after the format (`npm`) is edited in a form rendered from the
format's settings schema, `settingsSchema` of `GET /api/v1/formats` (Q-ARCH-229; npm's is
[settings.schema.json](../../internal/formats/npm/settings.schema.json)). Nothing in the UI names a setting: a format adds, changes or removes one
by editing its schema, and the creation form and the settings page follow. The server validates the member against the whole schema; the form only
offers controls ([Q-UI-78](../spec/api-and-ui.md#q-ui-78--the-repository-settings-form-renders-the-subset-of-json-schema-the-formats-use)).

| File | Responsibility |
|---|---|
| [settings-schema.ts](../../web/src/app/features/repositories/settings-schema.ts) | `settingNodes(schema, class, format)`: the members that apply to the class, as a tree of nodes with pointer, control id, label, description (both in the reader's language) and default; `pruneDefaults`, `valueAt`, `withValue`, `numberOrText`, `targetOf` and `errorTarget` (the control a field error belongs to), `settingEntries` (the review) |
| [setting-texts.generated.ts](../../web/src/app/features/repositories/setting-texts.generated.ts) | `settingTexts()`: every title, description and value label of every format's schema as a `$localize` unit, by the member's pointer; written by `go generate ./internal/formats/all` ([formats.md](formats.md#the-texts-in-both-languages)) |
| [format-settings.ts](../../web/src/app/features/repositories/format-settings.ts) | `<quader-format-settings [nodes] [pointer] [(value)] [fieldErrors]>`: the controls, the defaults, the descriptions and the field errors |
| [repository-model.ts](../../web/src/app/features/repositories/repository-model.ts) | `RepositoryForm.formatMember` holds the member; `settingsOf(form, {name, schema})` writes it without its defaults; `documentOf` names it after the format |

**What each schema construct becomes.**

| Schema | Control |
|---|---|
| `type: object` with `properties` | a group (`role="group"`) under a heading of `title` or the member name, the description below it, its members inside, without a frame ([Q-UI-78](../spec/api-and-ui.md#q-ui-78--the-repository-settings-form-renders-the-subset-of-json-schema-the-formats-use), amended). The heading is one level below the one the part stands under, `headingLevel` of the component: 3 on the settings page, 4 in the creation form, one more per enclosing object; it has the type of the page's other group headings (`:host-context(.advanced-settings)` in the creation form). Left out when no member applies to the class |
| `type: boolean` | a checkbox showing the value in effect (stored, else `default`); "Default: on" or "Default: off" |
| `enum` (any type) | a select of the values, each shown by its label in `x-quader-enum-titles` (else as written); the default is selected while the member is absent; **Automatic** as a first option when there is no default |
| `type: string` | a text field, empty while absent; `format: uri` makes it a URL field; `maxLength` above 1 KiB makes it a textarea (a pasted key block). Durations and byte sizes (`30s`, `10MiB`) are strings with a pattern: the field takes the text, the server checks the pattern |
| `type: array` of `type: string` items ([Q-UI-200](../spec/api-and-ui.md#q-ui-200--an-array-of-strings-in-a-settings-schema-is-a-list-control-a-long-string-an-area)) | a textarea, one entry per line, empty while absent ("Default: a, b" below it); when the items are an `enum`, a checkbox per option under the setting's label, without a frame, each by its label in the items' `x-quader-enum-titles` (else the option). An empty list leaves the member out, so the default applies. A list `lockedSettings` names is read-only for a reader without `repositories:write-config` (`apk.directories`) |
| `type: integer` or `number` | a text field with a numeric keyboard; a number is sent when the text is one as JSON writes it, otherwise the text, which the server refuses at the field |
| `type: [<type>, "null"]` | the control of `<type>`; an empty field leaves the member out, so the default (which may be `null`) applies |
| `x-quader-classes` | at every level, a member whose list lacks the repository's class is not rendered (the server checks it at the top level and answers 422 with the reason `not_for_kind`) |
| `x-quader-host-defaults` | on a remote, the value of the upstream's host is the default of the field while that address stands in the form, and the choice `null` goes (`withHostDefaults`, `rpm.distribution`) |
| `default`, `description`, `title` | the value shown while a member is absent, the hint below the control, the label |
| anything else (an array of anything but strings, `oneOf`, `$ref`, an object without `properties`) | the label, the description, the stored value as JSON and "Set it through the API"; the value is kept as it is |

**Rules.**

- *A default is not written* ([Q-UI-80](../spec/api-and-ui.md#q-ui-80--a-setting-equal-to-its-default-is-not-written)). `settingsOf` leaves out a setting equal to its default, an
  object left empty by that, and the member when nothing is left; a `required` member and a member the schema does not know stay. Both sides of the
  edit form's merge patch are pruned the same way, so a stored explicit default is no change, and a value set back to its default sends `null`.
- *Texts* ([Q-UI-79](../spec/api-and-ui.md#q-ui-79--the-labels-and-descriptions-of-the-settings-form-are-the-schemas), amended; [R-UI-088](../spec/api-and-ui.md#r-ui-088--a-title-and-a-heading-name-one-thing)). Labels, descriptions and value labels are the schema's
  texts in the reader's language: `settingNodes` takes each from its unit in `settingTexts()`, whose English is the schema's
  ([formats.md](formats.md#the-texts-in-both-languages)); a member no format's schema has (a test's) shows the schema's text, else its key. A
  description says in one or two sentences of plain words what the setting does and when to change it; the specification's wording is in the
  format's spec page and the OpenAPI member. `TestR_UI_088_EverySettingOfAFormatHasATitleAndPlainTexts` in `internal/formats` refuses an ID, an
  HTTP status, a configuration key, an error code, a camelCase member name or `null` in a text, a description of more than two sentences and an
  `enum` value without a label.
- *Defaults as values* ([R-UI-084](../spec/api-and-ui.md#r-ui-084--a-default-is-the-value-of-its-field)). A text, a number and a list show the member's
  value or the schema's `default` (`text`, `listText`); a field the user empties shows the default again once left (`showDefaultAgain`) and the member
  stays unwritten. A choice without a static default offers **Automatic** first. No "Default: …" line remains.
- *Where it is* ([Q-UI-344](../spec/api-and-ui.md#q-ui-344--where-the-details-go)). The group **<Display name> settings** of the creation form's
  **Advanced settings** and a closed section of the settings page, only when the part has members. `part` splits the member: `settings` is every member
  but the format's `mirror` object, `mirror` that object's members, which the Mirror group shows (`formatPartNodes`). Another class in the creation form
  empties the member (`chooseClass` in [repository-create.ts](../../web/src/app/features/repositories/repository-create.ts)).
- *Field errors.* The control id is the pointer with every run of other characters than letters, digits and `_` turned into `-`, prefixed with `f`
  (`/npm/audit/timeout` is `f-npm-audit-timeout`). An error goes to the deepest rendered member its pointer names, else to the enclosing object, else
  to the section (`f-npm`); the error summary focuses the same element.
- *Tests.* [settings-schema.spec.ts](../../web/src/app/features/repositories/settings-schema.spec.ts) and
  [format-settings.spec.ts](../../web/src/app/features/repositories/format-settings.spec.ts) run against `RICH_SETTINGS_SCHEMA` of
  [fakes-catalog.ts](../../web/src/app/api/testing/fakes-catalog.ts) (npm's members plus a nested object of the remote class with an enum of one labelled and one bare value, a nullable URL,
  durations, an integer and an array); the creation form's and the settings page's specs against `NPM_SETTINGS_SCHEMA`, a copy of npm's schema. The browser journey
  `formats/npm/packages.spec.ts` creates and edits an npm repository with it ([e2e.md](e2e.md#a-formats-browser-journeys)).

### The Debian screens

Debian (APT) has no settings panel of its own: its settings are the generic format settings (the lists are the list control above, `upstreamKeys` a textarea; the `mirror` object of a remote is in the section Mirror), and the signing keys and the indexes are closed sections of the settings page that load when first opened (R-UI-087).
What the schema cannot express is three components and the Debian additions to shared code ([Q-DEB-100](../spec/formats/debian.md#q-deb-100--the-signing-keys-and-the-index-state-are-two-lazy-tabs-of-a-local-or-virtual-repositorys-edit-form) to Q-DEB-104; the API is [api/deb-api.ts](../../web/src/app/api/deb-api.ts), `DebApi`, with the fake in [fakes-deb.ts](../../web/src/app/api/testing/fakes-deb.ts); the keys' is [api/signing-keys-api.ts](../../web/src/app/api/signing-keys-api.ts), `SigningKeysApi`, with [fakes-signing-keys.ts](../../web/src/app/api/testing/fakes-signing-keys.ts)).

| File | Responsibility |
|---|---|
| [repository-signing-keys.ts](../../web/src/app/features/repositories/repository-signing-keys.ts) | `<quader-repository-signing-keys [key] [canManage] [format]>`, the panel of every format that declares keys (R-UI-290, [repokeys.md](repokeys.md)), shown when the catalog's `signingKeys` is set and the repository is local or virtual (`keysFormat` of the detail page): the key table (each key named by its creation time, its fingerprint behind its `<quader-hash-details>`, state as word and badge, type, origin, times, the public certificate in a `details`), the banners for a repository without a primary key and for withheld keys, the overlap note in the words of the rotation the list answers (`co-sign` or `announce`, with how long the next key has been announced), the key file's address `signing-key.asc` below the protocol path with a copy button (Q-UI-2300), **Generate a next key**, **Import a key** (secret key textarea, passphrase `type="password"`, both cleared after any answer), and the menu of a next key's row (**Promote**, **Remove**) or a withheld key's (**Reinstate**, **Confirm retirement**), named **Actions for the key created** its date (R-UI-163); the dialogs name the key by that date too. Promote, remove and confirm-retirement go through `Confirm`. The list is read again after every call. `keyErrorText` words the refusals (`deb_key_in_use`, `deb_key_unsupported`, `deb_key_state`, `deb_no_next_key`); other codes use the shared error notice |
| [repository-index-state.ts](../../web/src/app/features/repositories/repository-index-state.ts) | `<quader-repository-index-state [key] [format] [intervalMs]>`, the units of the section **Indexes** (R-UI-291, [index-builds.md](index-builds.md)), shown where `GET …/index` answers (`indexRead` of the detail page, Q-REPO-682): one row per unit named in the format's words (`unitWords`; Debian's suites, the unnamed root "Top level"), state as word, icon and badge, change number, published number with "behind by n", generation, the time it was published, the count of the keys that signed it with their fingerprints behind its button, for Debian the release the suite's codename names with `runtimeVerdict`'s words (Q-UI-1850, Q-UI-2319), `failureReasonText` for a failed build, a read every 3 s while a unit is `pending`; its client is [index-state-api.ts](../../web/src/app/api/index-state-api.ts) with [fakes-index-state.ts](../../web/src/app/api/testing/fakes-index-state.ts) |
| [repository-upstream-index.ts](../../web/src/app/features/repositories/repository-upstream-index.ts) | `<quader-repository-upstream-index [key] [format]>`, the section **Indexes** of a remote whose format has words for it (`upstreamWords`): a Debian remote's suites (Q-DEB-30090), an RPM remote's folders with revision, last change and a refused update, its reason by the code (`refusalText`), its keys behind the button, the server's sentence under **Technical details** (Q-UI-28100); read again every 30 s |
| [repository-index-rebuild.ts](../../web/src/app/features/repositories/repository-index-rebuild.ts) | `<quader-index-rebuild [key] [source] [reindex]>`, **Rebuild all indexes** of every format but npm and NuGet, in **Indexes** where `GET …/reindex` answered (Q-UI-2407): what it builds from by the class (`rebuildText`), the question, `POST …/reindex`, the newest build in place from the page's read (progress while it runs; its state and time after), a `409 reindex_running` followed |
| [reindex-read.ts](../../web/src/app/features/repositories/reindex-read.ts) | `reindexRead`, the detail page's one read of `GET …/reindex` for the rebuild and npm's and NuGet's **Package metadata** (Q-UI-2408): whether a panel stands (a refusal offers none, another failure shows its notice), the newest job, read every 3 s while it runs and every 30 s while a section showing it is open, and `ended`, with which the page reads the units again after a build it saw running |
| [deb-upload-dialog.ts](../../web/src/app/features/repositories/content/deb-upload-dialog.ts) | Upload package of a local or virtual repository ([Q-DEB-152](../spec/formats/debian.md#q-deb-152--upload-package-on-the-screen-offers-the-repositorys-own-suites-and-components)), opened from the items list's toolbar for a caller who may deploy: one `.deb`, **Suite** (the suite published last, `latestSuite`; `stable` without one) and **Component** (`main`) as values in the fields with the repository's names offered from the index state, several names separated by commas (`namesOf`, Q-DEB-153), `DebApi.publish` through the upload token, the stored package with its coordinates and **Open version**, a refusal in the error notice with the file kept. The frame is NuGet's dialog; the states are `deb-upload-*` |
| [upstream-keys.ts](../../web/src/app/features/repositories/upstream-keys.ts) | `<quader-upstream-keys [keys] [label] [fieldId] [canChange] [error] [(replacement)]>`: the `upstreamKeys` of a Debian or an RPM remote in the format tab above the other settings, so that **Accept signatures of expired keys** stands under the keys, its keys from the read-only `upstreamKeyList` in `<quader-archive-keys>` ([archive-keys.ts](../../web/src/app/shared/archive-keys.ts), shared with the upstream registry's page): each key named by its user ID and creation date, with its end (`endOf`: "Valid until", "Ends on" within 30 days, "Ended on"), the fingerprint behind its button, **Replace the keys** with an empty field for a new block (Q-UI-2064). `replaceUpstreamKeys` of the detail page puts a typed block into the form's format member and an emptied field back to the stored one |
| [deb-contents.ts](../../web/src/app/views/packages/deb-contents.ts), [deb-files.html](../../web/src/app/views/packages/deb-files.html) | What a package file tells beyond its control paragraph ([R-DEB-039](../spec/formats/debian.md#r-deb-039--a-package-files-changelog-copyright-and-file-list-are-read-from-its-data-archive-under-bounds), Q-UI-1272): `<quader-deb-changelog [contents]>` (the tab Changelog), `<quader-deb-copyright [contents]>` (the fold under Package details) and `<quader-deb-files [packageId] [version] [contents]>` (the section under the package files of Files: a filter on the path, an architecture choice, "Show more" by 500, its own reads of `GET …/contents`, with `texts=false`; `[metadata]` names the version's architectures, of which a reader without `filesOfEveryArchitecture`, a Bastion, says which it holds no list of, Q-BAS-151331). The version page reads the contents once per version (`debContents`, the first 100 files) and again with the page while the state is `pending`, and the version once more after that, for the names of its scripts; the texts are bound as text in a `pre-wrap` box. A refusal's reason is worded by `reasonText` (R-UI-214), the server's sentence under Technical details |
| [package-scripts.ts](../../web/src/app/views/packages/package-scripts.ts), [script-words.ts](../../web/src/app/views/packages/script-words.ts) | `<quader-package-scripts [packageId] [version] [words] [names] [active]>` ([R-UI-221](../spec/api-and-ui.md#r-ui-221--a-versions-general-properties-read-the-same-in-every-format)): a fold per script a package file carries, under Package details, for every format with an entry in `script-words.ts`. It reads `GET …/scripts` itself once Details is open (`active`), again while the state is `pending`, and another package file when the person picks one; with an empty `names` it reads nothing |
| [bidi-note.ts](../../web/src/app/views/packages/bidi-note.ts) | `<quader-bidi-note [count] [text]>` (R-UI-221, R-DEB-039): the sentence above a script, a changelog or a copyright file that says how many characters that change the reading direction were left out; nothing for 0 |
| [deb-path-altered.ts](../../web/src/app/views/packages/deb-path-altered.ts) | `<quader-deb-path-altered />` (R-DEB-039): the badge **Characters left out** under an installed file's path whose entry has `altered`, with its tooltip |
| [masked-note.ts](../../web/src/app/views/packages/masked-note.ts) | `<quader-masked-note [count]>` ([R-BAS-107](../spec/bastion.md#r-bas-107--links-on-the-bastions-base-url-and-its-data-path)): the sentence above a text of a package in which a Bastion's catalogue put marks for the main installation's addresses; nothing for 0 or none |

Shared code that names the format: `FORMAT_CLIENTS.deb` (the client `apt`) and the four explanations of its snippets in [clients.ts](../../web/src/app/features/setup/clients.ts) (the ids are held equal to the API by `snippet-ids.fixture.ts`),
`formatIcon('deb')` ([format-icon.ts](../../web/src/app/shared/format-icon.ts): Debian's Open Use Logo, on the plate in the dark scheme, Q-UI-225), and `debFacts`, `debRelations`, `debLongDescription` and `debSource` of [version-metadata.ts](../../web/src/app/views/packages/version-metadata.ts) (the version page's Details tab: the long description, the relations as the dependency block of every format, one line per group with "or" between the alternatives and the names a repository of the version holds as links (Q-UI-1270, Q-UI-1311, R-UI-221), the "Package details" block with Multi-Arch, Essential, the Installed size in the product's unit (Q-UI-1316) and the source package as a link to the list of its binaries (Q-UI-1271)); the package list names its keyword chip "Source package" while it shows Debian alone (Q-DEB-142).
`canManage` is `canManage` of the detail page, which the Tombstones share: the rule of "Save changes" (`repositories:write-config` or Owner of the project) or `manage` on the repository by a permission check; the server decides. The panels are the templates `keysPanel`, `indexPanel`, `importsPanel` and `tombstonesPanel` of [repository-detail.html](../../web/src/app/features/repositories/repository-detail.html), shown in the settings and under the facts of the consumer view (`consumerPanels`, R-UI-087): the import tasks to every reader, the others to a holder of `manage`, and a remote's mirror status with **Run a pass now** (`canRun` of `<quader-mirror-status>`) to a holder of `manage` while the status read (`consumerMirror`) says `mode: mirror`.
The format form leaves `upstreamKeys` to that component (`formatFormNodes`); `upstreamKeyList` rides in the form's format member but is equal on both sides of the merge patch, so a save never writes it.

`standingWarnings` of [repository-warnings.ts](../../web/src/app/features/repositories/repository-warnings.ts) derives from the stored document what the settings page warns of for as long
as it is stored so (`rpm_expired_keys_accepted`, `deb_expired_keys_accepted`, Q-RPM-14500; `deb_expired_releases_accepted`, Q-DEB-23060): the API sends warnings with a write alone. `banners()` of the detail page shows them with
those of the last save (`writeWarnings`), each once. **Remove the keys** sends `null` for `acceptExpiredKeys` and `acceptExpiredReleases` too, since both need keys.

*Tests.* [repository-signing-keys.spec.ts](../../web/src/app/features/repositories/repository-signing-keys.spec.ts), [repository-index-state.spec.ts](../../web/src/app/features/repositories/repository-index-state.spec.ts), the Debian blocks of `format-settings.spec.ts`, `settings-schema.spec.ts`, `repository-detail.spec.ts`, `package-detail.spec.ts` and `package-version.spec.ts` (`debFixture`, `DEB_SETTINGS_SCHEMA`).
The browser journey [formats/deb/repository.spec.ts](../../web/e2e/formats/deb/repository.spec.ts) (the leg `deb`) walks the key rotation, the section Indexes, the creation form and the setup page; it was written against the generated client and the documented shape of the index state and has not been run (the index endpoint was being built in parallel and the cluster was in use).

### The Mirror section of a remote repository

[mirror-settings.ts](../../web/src/app/features/repositories/mirror-settings.ts) (`quader-mirror-settings`) renders `remote.mode` and the members of `remote.mirror`
for a remote repository of a format whose descriptor has `mirror: true` (R-UI-021, R-REPO-050; [Q-UI-117](../spec/api-and-ui.md#q-ui-117--the-mirror-section-where-it-sits-what-it-writes-who-may-change-it)).
The creation form shows it as the group **Mirror** of **Advanced settings**, with the format's `mirror` member below it in mode mirror; the settings page in its section **Mirror**, which also holds the status panel ([below](#the-mirror-status-panel)). The caller gives the heading. A member shows its value or its default (`shown`), and an emptied one shows the default again once left. The defaults are the server's: the `remote.mirror` of `getRepositoryDefaults` (R-REPO-063, `mirrorDefaultsOf`), which the creation form reads for its class and the settings page for a remote with a mirror; the client keeps no copy, and while they are not known the fields of unset members are empty and every set member is written.

- *The form holds* `remoteMode` and `mirror` (the members that were set) in `RepositoryForm`. `FormatMemberOf.remote` says how `settingsOf` writes them:
  `sparse` for a create (nothing in mode `pullThrough`; in mode `mirror` the mode and the members that differ from the server's defaults) and `structural` for
  the edit form (the mode and the mirror object are always present on both sides of the merge patch, so a patch carries only the changed members, clears a member set
  back to its default with `null` and never touches the rest of `remote`).
- *Who.* `restricted` is `!SessionStore.has('repositories:write-config')`: an Owner of a project without the capability sees every member disabled except **Paused**, cannot choose
  mode `mirror`, and has a **Turn off** button (Q-REPO-142; the server's `422 admin_only` is the check).
- *The bound notice* (`unbounded`, `boundsMirror`) repeats the rule of `discover.Bounding` in `internal/mirror/discover/discover.go` and the sentences of
  `checkMirrorBound` in `internal/repository/validate_mirror.go`; the server decides ([Q-UI-118](../spec/api-and-ui.md#q-ui-118--the-unbounded-mirror-notice-is-an-early-warning-with-the-servers-rule)).
  The notice follows the URL of the upstream form (`upstreamUrl` input, Q-UI-122): the URL entered, or the format's default preset (`defaultPreset(format)` of
  [upstream-model.ts](../../web/src/app/features/repositories/upstream-model.ts)) while it is empty.
- *Field errors.* `/remote/mode` is `f-remote-mode`, `/remote/mirror/<member>` is `f-remote-mirror-<member>`, anything else under `/remote` the section (`f-remote-mirror`);
  `mirrorTarget` and `mirrorPointerLabel` serve the error summaries of both screens.
- *Tests.* [mirror-settings.spec.ts](../../web/src/app/features/repositories/mirror-settings.spec.ts) (the rules, the creation form, the edit form, axe).

### The Upstream section of a remote repository

[upstream-settings.ts](../../web/src/app/features/repositories/upstream-settings.ts) (`quader-upstream-settings`) edits `form.upstream` (`UpstreamForm` of
[upstream-model.ts](../../web/src/app/features/repositories/upstream-model.ts), which holds the upstream's form state, its defaults and what a create, an edit
and Test connection send; `repository-model.ts` builds the whole document from it) of every remote repository (R-UI-082, R-UI-084, R-UI-085, R-REPO-024,
R-REPO-033, R-REPO-062, R-REPO-064; Q-UI-122 to Q-UI-124, Q-UI-345, Q-UI-346). Inputs: `form` (a model), `format`, `project`, `fieldErrors`, `defaults` (the
`repository` document of `getRepositoryDefaults`, whose remote's periods win over the descriptor's) and `edit` (the settings page: Offline is offered). In this
order:

- *Well-known registries.* A `btn btn-default` per entry of the format's `upstreamPresets`, the display name with `translate="no"`, `aria-pressed` while the
  URL the repository would use (`effectiveUrl`) equals the preset's as the server normalizes it (`normalizedUrl`); a click sets the URL. No group for a format
  without presets, whose URL starts empty and says what to type once it was left empty (`urlError`).
- *Registries of this installation.* The input `own` (the creation form passes `registryPresets` of `getRepositoryDefaults`, R-REPO-076; the settings page
  none, Q-UI-907) gives a second group of the same buttons after the well-known ones. Their hosts follow their URL like a well-known preset's
  (`hostsOfUrl` looks in `UpstreamDefaults.own` after `presets`), but the server stores none of them, so a create compares the shown hosts with
  `storedHostsOfUrl` (the well-known presets only) and names them (Q-REPO-418); `upstreamTestBody` takes `own` for the same reason.
- *URL, authentication, credentials.* The URL is `field-w-full`, the authentication select, the username and the password `field-w-name`. Under the password
  `credentialLine` names every host the credential goes to (`credentialHosts`: the URL's host and the further hosts with `sendCredentials`), joined with
  `Intl.ListFormat` of `LOCALE_ID`. An emptied URL of a format with presets shows the default preset's again once left (`leaveUrl`, R-UI-084).
- *Test connection.* `RepositoriesApi.testUpstream` posts `upstreamTestBody(form.upstream, format)`: the format and the section with the URL the repository would
  use and the further hosts as shown, without a stored password, and reads the stages as the server streams them (`runConnectionTest`).
  They show in `<quader-connection-test>` ([connection-test.ts](../../web/src/app/shared/ui/connection-test.ts), R-UI-288, Q-UI-2258), the one
  component of every connection test; the admin area's registry page uses it too (`UpstreamApi.testSaved`, `testUnsaved`). Any change of the
  form aborts a running test and clears the result. What a failure offers is projected into the component and shows under the failed
  stage's reason: a stage Credential failed with `token_service_not_allowed` names the fact `tokenService` and offers **Allow <host>**
  (`foreignTokenHost`, `allow`): the host becomes a further host, receiving the credential unless the authentication is none, and the test
  runs again; a folder's `403` or `404` of a format without package names offers **Try a file** (`folderRefused`, `tryFile`), which stays
  below the result after a file's test. A format whose descriptor has a `folderProbe` offers **Try a folder** (RPM) or **Try a suite** (Debian,
  also where the stage Signature was skipped: `nothingSigned`) in its words (`triedWords`), and the test asks that file with the name in its
  place holder (`probePathOf`, Q-UI-28110, Q-DEB-76160); **Use this key** then tests the same folder again.
- *Upstream details.* A `btn-tertiary` toggle with `aria-expanded` and `aria-controls` over a `collapse-region`, closed at first and opened by the user or by a
  field error under `/remote/extraHosts`, `/remote/cache` or `/remote/availability` (`detailsOpen`, R-UI-083). It holds **Further hosts** (a row per host: the
  pattern `field-w-name`, **Receives the credential**, **Remove**; **Add host**), the two cache periods (`field-w-duration`) and, with `edit`, **Offline**.
- *Further hosts.* `UpstreamForm.extraHosts` is null while the list follows the URL (`hostsOfUrl`: the hosts of the preset whose URL it is, none for any other
  URL, as the server stores them, Q-REPO-322); the first edit of a row makes it the form's own list (`shownHosts`). A stored repository's list is its own
  (`formOf`).
- *Periods as values.* A period shows its value or the default (`shown`); an emptied field holds `''`, which is written as the default, and shows the default
  again once left (`leavePeriod`).
- *What is written.* `upstreamOf(form, defaults, write)` returns only what differs from the defaults of `upstreamDefaultsOf(format, remote)` (the default preset's
  `url`, the periods, the presets): `sparse` (a create) names `extraHosts` only when the shown list differs from what the server stores for the URL without them;
  `structural` (the settings page) names the URL as entered, `extraHosts` always, and `cache` and `availability` as objects even when empty, so the merge patch
  clears a member inside them with `null` and never nulls an object that holds members the form does not edit. `remoteOf(form, write, {mirror, upstream})` merges
  it with the mirror part; `FormatMemberOf` carries `remote` (`sparse` or `structural`), `mirror` and `upstream`.
- *The creation form's start.* `chooseClass` gives a new remote `initialUpstream(format)` (the default preset's URL), and the form passes the document of
  `getRepositoryDefaults` as `defaults` and `submitted` once Create was pressed; a draft restored after a sign-in is merged over `EMPTY_FORM`.
- *The password.* `UpstreamForm.password` is what was typed; `passwordStored` (`none`, `sealed`, `reference`) is read from `password: {set: true}` or `{secretRef}`; `clearPassword` writes `null`.
  `maskSecrets` replaces `password.value` in the request shown on the review and on the **API** tab; both screens blank the password in what they hand to `DraftStore.keep`
  (R-UI-043). `FakeRepositoriesApi` seals a given value into `{set: true}` the way the server does.
- *Presets and defaults.* A format's well-known registries are `upstreamPresets` of its descriptor (R-REPO-062); `defaultPreset(format)` is the one an
  empty URL means. The settings a registry carries are named by its `settingNames` and read on their own: `RepositoriesApi.presetSettings`
  asks once per page load, the creation form's `presetRead` while the registry's address stands (`presetWithSettings`), as the defaults of
  their fields (`withPresetDefaults`), held while one of them has the focus. `RepositoriesApi.defaults(project, format, cls)` reads `getRepositoryDefaults` (R-REPO-063), the document a bare create would
  store and a free key, for the values of a creation form. The fake formats of [fakes-catalog.ts](../../web/src/app/api/testing/fakes-catalog.ts)
  carry the presets of their real formats (`NPM_PRESETS`, `OCI_PRESETS`, `DEB_PRESETS`, ...), and `FakeRepositoriesApi.defaults` answers
  `sampleRepositoryDefaults(format, cls, takenKeys)` unless a test sets `defaultsFor`.
- *Field errors.* `/remote/url` is `f-remote-url`, `/remote/password/...` is `f-remote-password`, `/remote/extraHosts/...` the further hosts
  (`f-remote-extraHosts`, a row `f-remote-extraHosts-<i>`), the cache periods `f-remote-cache-<member>`, `/remote/availability/mode`
  `f-remote-availability-mode`, any other member under `/remote` that is not the mode or the mirror the section (`f-remote-upstream`); `upstreamTarget` and
  `upstreamPointerLabel` are consulted before the mirror's.
- *Tests.* [upstream-settings.spec.ts](../../web/src/app/features/repositories/upstream-settings.spec.ts) (the rules, the section alone with each preset list,
  the credential line, Allow, the details, the periods and the widths, the creation form, the edit form, axe) and the journey `14-mirror.spec.ts`
  ([e2e.md](e2e.md#browser-journeys)); the renders `upstream-oci`, `upstream-npm` and `upstream-deb` of
  [screens.ts](../../web/e2e/renders/screens.ts) walk the section's states with the test answers routed in the browser.

### The Mirror status panel

[mirror-status.ts](../../web/src/app/features/repositories/mirror-status.ts) (`quader-mirror-status`) is the top of the Mirror tab of a remote repository that is stored in mode `mirror`
(R-UI-021, R-REPO-056; Q-UI-104, Q-UI-105, Q-UI-119 to Q-UI-121). The tab content is a `matTabContent` template, so the panel exists, and polls, only while the tab is open.

- *Reading.* `RepositoriesApi.mirrorStatus` (`GET …/mirror`). `mirrorActive(state)` (`running`, `waiting`) keeps a `setTimeout` loop at `intervalMs` (`MIRROR_POLL_INTERVAL_MS`, 5 s, the value of the jobs screen);
  `DestroyRef` and every new load end the old loop. The `refresh` input is a counter the parent bumps when the document changed (a save, a pause); the panel reads again at once.
- *The words.* `stateInfo(status, canSetBound)` gives the label, icon, tone and sentence of each of the states (`canSetBound`, the
  holder of `repositories:write-config`, is the reader told to set a bound of a mirror in the state `unbounded`; every other reader reads
  that an administrator can, [Q-UI-1061](../spec/api-and-ui.md#q-ui-1061--a-mirror-without-its-bound-offers-no-run-and-says-who-can-set-the-bound)); only `scheduled` after a complete pass is `ok` (green), `failing` is `bad`, `bound_reached` is `warn`, `running` uses the primary colour.
- *Facts.* The groups (pass in progress, last complete pass, next pass, last error, rate-limit waits, bound) stand in one `.fact-groups` of `_catalog-screens.scss`, each `dl` a subgrid: one term column as wide as the widest term of all groups, here two columns at every width (the owner's rule of 2026-11-29; the render check `facts-lines`).
  While the pass's job runs and its index step is not through (`pass.readingIndexes`), **Discovery** is a `quader-loading` with the sentence "Reading the package indexes: 7 of 24" and its help sign; the poll of the panel moves the count.
  Beside **Discovery saw everything: No** stands a sentence for each suite and index a pass over a Debian archive left out
  (`mirrorLeftOut`, [Q-DEB-73960](../spec/formats/debian.md#q-deb-73960--the-mirror-status-says-in-a-sentence-which-suite-a-pass-left-out-and-why)); the note itself is in the technical details.
- *The versions left out.* [mirror-skipped.ts](../../web/src/app/features/repositories/mirror-skipped.ts) (`quader-mirror-skipped`,
  [Q-REPO-69110](../spec/repositories-and-proxy.md#q-repo-69110--the-versions-a-mirror-left-out-are-rows-of-their-own-replaced-by-the-packages-next-plan))
  stands under the failed packages while `versionsSkipped` is above 0; the fact **Versions left out** leads to it. A reason is a sentence of
  `skippedReason`, a commit tag a detail (R-UI-283).
- *Buttons.* `canChange` is `canWrite() && lifecycle !== 'deleting'` of the edit form, the permission of Save (Q-UI-120): **Pause**, **Resume** and the run. `canRun` is `canManage()`, Save or `manage` by the page's check: the run alone. **Pause** and **Resume** emit `setPaused`; `RepositoryDetail.setMirrorPaused`
  patches `{remote: {mirror: {paused}}}` with the loaded `ETag`, takes the answer as the new baseline with `takeStored` (the form keeps its other edits) and settles a 412 in `handlePauseError`: a stored
  document that already says it is a success, otherwise `ConflictResolver.resolve` with the two sides of the settings. **Run a pass now** and **Run a full pass** call `RepositoriesApi.runMirror`
  (`POST …/mirror/run`, `{full}`, a fresh `Idempotency-Key`), and are disabled in the state `unbounded` with the reason beside them (`#mirror-run-why`); `runError` turns `mirror_pass_running` (with its `job` extension), `mirror_off`, `mirror_paused` and `not_applicable` into the sentences under the buttons and
  leaves every other error to `quader-error-notice`. The jobs screen has no route per job, so the job is shown with its id and state and a link to `/admin/system/jobs?kind=mirror-pass`.
- *Tests.* [mirror-status.spec.ts](../../web/src/app/features/repositories/mirror-status.spec.ts) (the panel alone: every state, the facts, polling, buttons, run, axe), `mirror-skipped.spec.ts` and
  [mirror-tab.spec.ts](../../web/src/app/features/repositories/mirror-tab.spec.ts) (the tab in the edit form: who sees what, pause and resume with `If-Match`, the 412 paths).

**A format that needs more.** A setting the subset cannot express (a list of strings, a choice between shapes) is first a case for extending
`settingNodes` and the component with one more kind; a panel under `features/formats/<id>/` is for an interaction a schema cannot express at all
(R-ARCH-004), such as NuGet's view of the effective `deleteMode`.

## Package screens and client setup

R-UI-006 to R-UI-009, R-UI-016 and R-UI-017 against the contract of R-API-029 and R-API-030, which the server implements
([packages.md](packages.md)); the component specs run against the generated types and the fakes of
[fakes-packages.ts](../../web/src/app/api/testing/fakes-packages.ts), and the Playwright journeys against the real server. The clients are the
format's own ids (`npm`, `pnpm`, `yarn`, `yarn-classic`, Q-UI-77; `curl` for generic, R-GENERIC-016). The setup fake answers the npm repositories with
npm's snippets, `generic-local` with curl's, the NuGet and OCI repositories with theirs and `ansible-local` (`ANSIBLE_REPOSITORIES`, the repository of `ansibleFixture`) with
the `ansible-galaxy` snippets of [setup.go](../../internal/formats/ansible/setup.go), so the install panel of an Ansible package opens without an error notice and the specs
look for an alert anywhere on the page.

OCI (R-OCI-030, R-OCI-031, Q-UI-177, Q-UI-178): the clients are `docker` and `podman` in [clients.ts](../../web/src/app/features/setup/clients.ts) with an
explanation for each snippet id the API derives from the template ids of [setup.go](../../internal/formats/oci/setup.go) (`<client>.<section>[.<name>]`, Q-API-160: `docker.configure.shell`, `docker.configure.kubernetes`, `docker.publish.buildx`); the setup fake renders the same snippets (`ociSetup` in `fakes-packages.ts`,
`OCI_REPOSITORIES` (only `oci-local`: the format registers the class local), `OCI_FORMAT`). The ids are not typed by hand twice: [snippet-ids.fixture.ts](../../web/src/app/features/setup/snippet-ids.fixture.ts) is generated by `TestR_API_030_RenderedSnippetIdsMatchTheUIFixture` from the real templates of every format (`go test ./internal/api/v1 -run RenderedSnippetIds -update-snippet-ids`), and [clients.spec.ts](../../web/src/app/features/setup/clients.spec.ts) fails for an id without an explanation. The package page needs no OCI route: an image name is the package and a tag the version (`…/portal/web@1.4.0`). The Details tab of the version page reads the
view API's `metadata` (`digest`, `mediaType`, `size`, `artifactType`, `platforms`, `imageFacts` in `version-metadata.ts`) into an "Image" list and, for an index,
a "Platforms" table; `ociFixture` in the fakes adds a single-platform tag and an index with two images, two attestations (both `unknown/unknown`) and a child without a platform. Selectors a browser journey can rely on (the journey
itself would be the end-to-end tier's, [e2e.md](e2e.md#browser-journeys); it is not written, by the development agent's decision of 2026-11-23: what it would show is held at cheaper tiers, the version page's Image list and Platforms table by the component tests on `ociFixture` in `package-version.spec.ts`, the OCI package and version pages against the real backend by the renders of the job `UI layout checks` (`package-oci`, `package-version-oci` and the cached and probed versions in `web/e2e/renders/screens.ts`), the view's tags, manifests and platforms by the integration test `TestTheViewReadsTheTagsTheirManifestsAndThePlatformsOfAnIndex`, and the clients by the set `oci`; a journey would add a browser to the OCI leg for nothing these miss): the heading `team/app` at level 1; the tab `Metadata`; the
level-2 headings `Image` and `Platforms`; the table named `Platforms of this image index` with the column headers `Platform`, `Media type` and `Size`
and one row per child, whose row header is the platform (`linux/amd64`, `No platform` for none; an attestation is no platform, the server lists it with the image's attestations; a repeated one, a Windows image's `windows/amd64` per OS release, is followed by its place among its equals for assistive technology, "windows/amd64 (2 of 2)", never by its digest, so every row header and every button name is unique) and the button `Checksums of <platform>` at its end (with the place where the platform repeats), whose card copies with `Copy digest of <platform>`
(with the same short digest in brackets for those rows); the image's own digest is copied with `Copy digest`.

| Route | Component | Services | Notes |
|---|---|---|---|
| `/projects/:project` | redirect to `/projects/:project/repositories` | | The start of a project is its repositories (Q-UI-216); the sidebar lists Repositories first; the project switcher and the start page link to `/projects/:project` and arrive there |
| `/projects/:project/packages` | [package-list](../../web/src/app/features/packages/package-list.ts), its rows the view [package-table](../../web/src/app/views/packages/package-table.ts) | `PackagesApi`, `RepositoriesApi`, `PackageMemory` | Shared data table and head of a list; columns package (the name with `<quader-format-word>` after it and the description as its second line), **Latest** (`<quader-latest-cell>`: the version and under it `<quader-time-ago absolute="title">`; `latestColumn` of [package-list-cells.ts](../../web/src/app/views/packages/package-list-cells.ts), which the search's packages, the namespace page and the repository's list share, Q-UI-1702), **Vulnerabilities** and **Malware scan** where the list has the room, else **Security** (`packageSecurityColumns`, a pair of the data table, and `<quader-security-cell>` of [security-cell.ts](../../web/src/app/shared/vulnerability/security-cell.ts), the grade over the malware scan's word, Q-UI-1708; a row has a cell for each of the three), as in the repository's list, the namespace page and the search's packages; every one of these lists is a `quader-data-table.package-list`, whose cells keep 12 px each side (`_list-screens.scss`, Q-UI-1666); sortable in the headers: package, **Latest** (`sort=updatedAt`, the time under the version) and, where the rows carry grades, the grade (`sort=grade`, Q-UI-373; the namespace page and the search's packages too) (first created stays a saved view's sort), as the API sorts; the search by name or description in the head, the drawer's package type, repository, keyword, created period; chips; tabs All, Recently opened, Saved views (`tab`); the list is the project's (`GET /packages?project=`), its repository filter offers the project's repositories, and `PackageMemory` keeps the recent packages and saved views per principal and project (`quader.packages.<name>.<project>`) |
| `/projects/:project/packages/{format}/{name…}` (every format but those that lead with their documentation) and `…/{name…}/-/versions` (npm, NuGet, Ansible Galaxy: `LEADS_WITH_DOCUMENTATION` of [leads-with-documentation.ts](../../web/src/app/views/repositories/leads-with-documentation.ts)) | [package-detail](../../web/src/app/features/packages/package-detail.ts), the page of the view [package-detail-view](../../web/src/app/views/packages/package-detail-view.ts) | `PackageReads`, `VulnerabilityReads` (the view), `PackageMemory`, `Breadcrumbs` (the page) | `packageMatcher` in [packages.routes.ts](../../web/src/app/features/packages/packages.routes.ts) (a last segment without `@<version>`); `lookup`, then every version (`sort=-version`, every page while a cursor is set; for OCI `group=content`, `listsByContent` of [image-tags.ts](../../web/src/app/views/packages/image-tags.ts)), the package report's grades and the latest version's details (its `distTags` and `hasReadme`); `?q=`, `?sort=`. The page is its versions (R-UI-110), an image's its images (Q-UI-1130: the header counts tags, the field **Filter tags** also matches a row's `aliases` and, where a row has more (`aliasesMore`), asks the server for the text (`tagSearch`, `q` of the list by content, 250 ms after the last key, the table under the spinner; not on a Bastion: `searchesTags` of `PackageReads`, Q-UI-51470), "M of N images", the column **Tag** with `<quader-image-tags>` and every tag; the images only commit tags name in a second table of the same rows in `<quader-commit-tags-section>`, split by `splitCommitBuilds`, Q-UI-2395): the shared page header with the description, the field **Filter versions**, the data table (Version with its npm tags as `<quader-dist-tags>` of [dist-tags.ts](../../web/src/app/views/packages/dist-tags.ts), the tab Upstream's badges with their tooltip, at most three and "+N more" (Q-UI-1190), and **pre-release**, the size under it as a muted line (an image's beside its digest), Vulnerabilities and Malware scan where the table has the room, else Security as `<quader-security-cell>` of [security-cell.ts](../../web/src/app/shared/vulnerability/security-cell.ts) (the grade over the malware scan's word; `securityColumns`, a pair of the data table, Q-UI-1708; Vulnerabilities or Malware scan alone where the rows carry only one of them), Published, Last download, Repositories only when the rows differ), searched, sorted and paged (50, **Load more**) in the browser by the pure functions of [package-versions-model.ts](../../web/src/app/views/packages/package-versions-model.ts) (a model's commits open on **Committed**, newest first, and **Commit** sorts nothing, [Q-HF-55](../spec/formats/huggingface.md#q-hf-55--a-models-commits-are-listed-newest-first-by-their-date-never-by-their-hash)); then the README of the latest version and **Details** (`<quader-disclosure>`: repositories, keywords, downloads, first published, and the page's act at `PACKAGE_OWNERS_ACT` of [views/acts.ts](../../web/src/app/views/acts.ts): [package-owners.ts](../../web/src/app/features/packages/package-owners.ts) over `OwnershipApi` of [ownership-api.ts](../../web/src/app/api/ownership-api.ts) reads `…/owners` of each repository that holds the package and keeps those with `checked`, rows of `<quader-principal-line>`, **Add owner** with the person field of [owner-picker.ts](../../web/src/app/features/repositories/owner-picker.ts), **Remove** and **Release**, and the fold **Who may publish the next version**, `<quader-publishers-table>` of [publishers-table.ts](../../web/src/app/features/packages/publishers-table.ts) over `GET /authz/effective` with the words of [owners-model.ts](../../web/src/app/features/packages/owners-model.ts), for `policies:read` or `manage`; R-API-048, Q-UI-1770) |
| `/projects/:project/packages/{format}/{name…}@{version}`, and `…/{name…}` of a format that leads with its documentation (npm, NuGet, Ansible Galaxy: the newest version, R-UI-218) | [package-version](../../web/src/app/features/packages/package-version.ts), the page of the view [package-version-view](../../web/src/app/views/packages/package-version-view.ts) | `PackageReads`, `VulnerabilityReads` (the view); `PackagesApi`, `SessionStore`, `QuaderDialog`, `FormatCatalog` for the deprecation, the yank and the acts of [package-acts.ts](../../web/src/app/features/packages/package-acts.ts) (the page) | `versionMatcher` (the last `@` of the last segment, `splitVersion` of [package-links.ts](../../web/src/app/features/packages/package-links.ts); links are built by `versionCommands`); the breadcrumb adds the package and the version (`data.crumbVersion`, [breadcrumbs.ts](../../web/src/app/core/breadcrumbs.ts)); `?tab=`, `?severity=`, `?doc=`, `?q=`. The page of one version (R-UI-111): header (name and version, tags, **pre-release**), one line of facts (grade with total and fixable, published or an image's pushed, copied or fetched by `arrivalWord` of [content-shape.ts](../../web/src/app/views/repositories/content-shape.ts), from the version's `arrivedBy`, size, last fetched, downloads, licences with the licence's address), the row of links and the install script's note (`VersionLinks` of [version-facts.ts](../../web/src/app/views/packages/version-facts.ts), R-UI-221) and the banners, then the tabs Vulnerabilities (first when graded), Documentation, Contents, README, Files, Details (the blocks of every format, R-UI-221: the keywords as the chips of every list, `<quader-package-tags>` of [package-tags.ts](../../web/src/app/views/packages/package-tags.ts), `DependencyList` of [version-facts.ts](../../web/src/app/views/packages/version-facts.ts) fed by each format's functions of [version-metadata.ts](../../web/src/app/views/packages/version-metadata.ts), the image's facts, **Package details** from `npmFacts`, `nugetFacts`, `debFacts`, `ansibleFacts` or the image's labels, the authors and the repositories), Import log; the page names the package in the breadcrumb by its name where its address holds its key (`name` of [breadcrumbs.ts](../../web/src/app/core/breadcrumbs.ts), Q-UI-1317); the routes choose by `leadsWithDocumentation` of the format's content shape (`canMatch` in [packages.routes.ts](../../web/src/app/features/packages/packages.routes.ts), `versionsMatcher` for `…/-/versions`, `crumbTail` of the breadcrumb); for those formats the head has the switch between the versions ([version-switch.ts](../../web/src/app/views/packages/version-switch.ts), the ten newest, Q-UI-1243) and the documentation is the first tab, the one the page opens on where the version carries it (`firstTab`, Q-UI-1245); whether the README tab stands and may be opened on is one rule for every format, after the README's answer (`readmeTabOf`, Q-UI-2156) |
| (the head of a version's page, a version's row) | [client-command-menu](../../web/src/app/views/packages/client-command-menu.ts), [version-command](../../web/src/app/views/packages/version-command.ts) | `ClientSetupReads` | The verb's button and its panel (Q-UI-1240, Q-UI-1241); in a list's row (`icon`) the terminal sign alone, named "<version>: <verb>", the verb its tooltip (Q-UI-1633), the version and the panel's name as a reader names it (`versionName`: `rowVersionName`, `latestName` and `commitName` of [commit-name.ts](../../web/src/app/views/packages/commit-name.ts), a commit by its branches and tags, an image's commit tag by `imageTitle`; never a hash, R-UI-283): a select **Repository** where several can serve the version (`clientRepositories`), a tab per client (`<quader-tab-group keepAll compact>`, every client's command asked on opening and stacked, so the panel is as wide as the longest; hung below its button as tall as the shown tab, above it as the tallest, Q-UI-2417), **Set up client** to `…/setup?client=` of the chosen repository and client at the row's end (`tabsEnd`); the install snippet with `credentials=none` (`<quader-client-command>` of [client-command.ts](../../web/src/app/views/packages/client-command.ts)); a command of one line is `<quader-address-field>`, one of several lines the snippet's `<quader-code-window>` (Q-UI-801), collapsed above three lines (`shownLines`); a command the page writes itself (`content`: freshclam's lines on the admin page of `upstream/clamav`, Q-UI-909) is shown the same way, never folded, and reads nothing. `versionCommand` says what the head offers where no client can install the version (a note) and for the ClamAV definitions (Set up client); `versionCommandFacts` adds the name the clients install by, the kind and an image's digest, the one rule of the head and of a list's row. A row that knows its version but not its repositories (the flat list's `<quader-package-table>`, the versions table of `<quader-package-detail-view>`, R-UI-269) gives the menu `resolve` (one function per version from `versionCommandReads`): the panel shows **Loading the commands.** while it reads the version's details, then the menu, the note or ClamAV's Set up client, a failure as `<quader-error-notice>` with Retry; the answer is kept for the version. The select **Repository** stands only while `REPOSITORIES_SHOWN` ([repositories-shown.ts](../../web/src/app/core/repositories-shown.ts), Q-UI-1632) is true |
| (inside the package page) | [package-readme](../../web/src/app/views/packages/package-readme.ts) | none | Binds the server's sanitized HTML; finishes it (below), including a `.readme-table` container per table that scrolls sideways (Q-UI-97) |
| `/search` | [search-results](../../web/src/app/features/search/search-results.ts) | `RepositoriesApi`, `PackagesApi`, `ProjectsApi` | The results page of the search (R-UI-098): `?q=&kind=`; the tabs Repositories, Packages and Projects (`quader-tab-group`), each the list of its kind with `q`, 25 rows with **Load more**, read when its tab is shown; the tab from `kind`, else from the field's navigation state `firstKind`, else Repositories; a chosen tab goes into the address. Repositories from the parts of the repository list (Q-UI-430, R-UI-020: the format's icon, the key and its description, the project's mark and name, visibility and class; no address, no copy button), packages with their project (`<quader-project-link>`) and repository (the first of `repositories`), projects with the start page's columns and the project's mark; fewer than two characters ask nothing; no link into `/admin` |

Files by purpose: [clients.ts](../../web/src/app/features/setup/clients.ts) (the clients per format and the explanation by snippet `id`),
[token-shape.ts](../../web/src/app/features/setup/token-shape.ts) (prefix, length, alphabet and CRC-32 of a pasted token),
[package-links.ts](../../web/src/app/features/packages/package-links.ts) (`safeHttpUrl`: only `http` and `https` metadata links become links; `packageCommands`, `versionCommands`, and `versionsCommands`, the table of a package's versions),
[package-memory.ts](../../web/src/app/features/packages/package-memory.ts) (recent packages and saved views in browser storage per principal),
[format-size.ts](../../web/src/app/features/packages/format-size.ts), [format-time.ts](../../web/src/app/features/packages/format-time.ts).

**Rules the screens follow.**

- *Sorting and filtering are the server's.* The list screen sorts and filters nothing; a column is sortable only where `PackageSort` of
  [packages-api.ts](../../web/src/app/api/packages-api.ts) names it. Every change of filter or sort restarts the cursor walk.
- *The page Set up client owns its tokens* (R-UI-043, Q-UI-74, R-UI-122). The created and the pasted token are private signals of the component
  (`createdToken`, `pasted`); `fillToken` replaces `{{token}}` literally and only in the mode **Write a token into the snippets**; a pasted value that fails
  `checkTokenShape` never reaches the snippets; another repository or client, and leaving the route, clears both, and a creation whose answer arrives
  later is revoked (`generation`).
  The specs scan both storage areas and the URL. Security note: [tokens-and-credentials.md](../security/tokens-and-credentials.md#tokens-in-the-browser-the-client-setup-page).
- *The README component finishes the HTML* (Q-UI-71). Angular's sanitizer removes every `id` and `name`, so the component derives `user-content-<slug>`
  from each heading with `headingSlug`; the server's renderer uses the same rule for its table-of-contents links
  (`readme.HeadingSlug`), and both tests carry one corpus of 35 headings (Q-UI-76: a change of the rule is made in both). The CSP lists the image origins
  of `ui.readme.external_image_origins` ([csp.go](../../internal/webui/csp.go)); the component keeps an `https` image or a path of this origin and removes
  anything else.
- *Metadata links* (`homepage`, `repositoryUrl`, `bugsUrl`) become links only for `http` and `https`, with `rel="nofollow noopener noreferrer"`.
- *Breadcrumbs.* A matcher route with `data.crumbParam` adds one step with that parameter (`@team-a/ui`); see `collect` in
  [breadcrumbs.ts](../../web/src/app/core/breadcrumbs.ts).
- *New texts.* A snippet's sentence and fold are `$localize` texts keyed by the snippet's stable `id` (`snippetText`); a snippet with an
  unknown `id` is shown without one. A name of a file, a setting or a command stands between escaped backticks and is shown as code;
  a translation keeps them.

## The views of the package screens (R-UI-223)

The reading parts of the package screens are views: components below [web/src/app/views/](../../web/src/app/views/) that a second
application composes without a session and without acts (the Bastion's web interface, W-35, the owner's g3 of 2026-11-26). A page of the
main installation composes a view and adds what only the main installation has. Decisions:
[Q-UI-1400](../spec/api-and-ui.md#q-ui-1400--the-views-are-one-directory-below-which-a-new-formats-view-falls-by-its-place) to
[Q-UI-1406](../spec/api-and-ui.md#q-ui-1406--the-view-of-a-list-of-packages-is-its-table-the-filters-the-saved-views-and-the-recent-packages-are-the-pages).

| Path | What it holds |
|---|---|
| `views/packages/` | The page of a version (`package-version-view.*`), of a package's versions (`package-detail-view.*`), the table of a list of packages (`package-table.*`) and the parts every list of packages shares (`package-list-cells.ts`: the format after the name, the cell **Latest** with its time, the column), the documentation of an Ansible collection (`ansible-docs.*`, `ansible-doc-entry.*`, `ansible-contents.ts`, `docs-model.ts`, `doc-prose.ts`), a role (`ansible-role.ts`), an image (`image-facts.ts`, `image-details.ts`, `image-tags.ts`, `commit-tags-section.ts`: the section **Commit tags** of its page and of the tab Upstream), a version's facts, metadata, size, switch, signatures and the clients' commands (`version-*.ts`, `client-command*.ts`), Debian's contents (`deb-contents.ts`, `deb-files.html`), the ClamAV definitions (`clamav-definitions.ts`), Used by, the README, the tags, a name and its namespace, the delivery note |
| `views/vulnerabilities/` | The tab Vulnerabilities (`package-vulnerabilities.ts`) and a version's findings (`version-findings.ts`) |
| `views/signatures/` | The badge, the report, the gate's decision and their words (`signature-*.ts`, `gate-words.ts`) |
| `views/files/` | A repository's folder (`folder-view.ts`: the filter, the entries, a file's Download; the page's acts projected as `[folderActs]`), a file (`file-view.ts`: address, facts, Signatures where `signatures`, Details with the checksums and the page's `[fileDetails]`), the path of either with a file's Download (`files-head.ts`, the page's `[fileActs]`); read through `FileReads` (Q-UI-1454, Q-UI-1457). A folder whose own name is a hash, a Conan revision's or package's, or a Hugging Face commit's, is named by `folderWords` and, where it stands alone, `itemTitle` of [folder-names.ts](../../web/src/app/shared/folder-names.ts) (Q-UI-143390, Q-UI-158560); an image's or a model's manifest and parts by `fileTitle` of [blob-name.ts](../../web/src/app/shared/blob-name.ts) |
| `views/repositories/` | A repository's lists (Q-UI-1630): its images or packages (`repository-items.ts`: filter, sort, grades, a row's command, the page's act projected as `[listActs]`, the column Downloads while `downloads`), an opened item's newest versions with their grades for every reader (`repository-item-versions.ts`, Q-UI-1631), the ClamAV databases (`clamav-databases.ts`), the words and columns per format (`content-shape.ts`) and their sheet (`repository-lists.scss`, which the main installation's `repository-files.ts` and `views/files/folder-view.ts` share) |
| `views/setup/` | The steps of Set up client on their rail (`setup-steps.ts`: Configure, Install, Publish where the page offers it, Verify; the main installation projects its Publish's `[publishWhy]`), composed by both applications' page Set up client (Q-UI-1469) |
| `views/acts.ts` | The places where a view draws an act of the page: `GATE_ACT`, `SIGNATURE_ADD_ACT`, `ROLE_UPLOAD_ACT`, `VERSION_IMPORT_LOG`, `FILE_LINK_ACT`, `CONAN_DELETE_ACT` (with `allowed`, the reader's `delete`, so the view adds the act's column only where it acts) |

**Reads.** A view injects an abstract read class of `api/`: [PackageReads and ClientSetupReads](../../web/src/app/api/package-reads.ts),
[VulnerabilityReads](../../web/src/app/api/vulnerability-reads.ts), [SignatureReads](../../web/src/app/api/signature-reads.ts). The main
installation's `PackagesApi`, `VulnerabilitiesApi` and `SignaturesApi` extend them; `provideViewReads()` of
[providers.ts](../../web/src/app/api/providers.ts) binds each read to its service (`useExisting`) and `SIGNED_IN`
([core/signed-in.ts](../../web/src/app/core/signed-in.ts)) to the session, and both `provideApiServices()` and the fakes'
`provideFakeApis()` spread it, so a spec of a page and of a view read the same fake. The addresses a browser loads of a version (an icon,
a licence file) and of a receipt attestation are reads too (`iconUrl`, `licenseUrl`, `attestationUrl`).

**How a second application provides them.** It binds its own implementation of each read class (`{ provide: PackageReads, useClass: …
}`), reading the main installation's JSON shapes from wherever it reads, binds no `SIGNED_IN` and provides no place of `acts.ts`, and passes
`signedIn` as false. A view then draws no act: a place without a provider, or whose slot says it is not offered, leaves no element. The
views still use injectables of `core/` the application binds itself: `FormatCatalog` (the formats' names, `core/format-names.ts`),
`SystemClients` (whether `upstream/clamav` serves clients, `core/system-clients.ts`), `DisclosureMemory` (an opened **Details**,
`core/disclosure-memory.ts`, behind `<quader-disclosure>`), and the error notice's words of a limit's refusal; that the second
application's bundle holds no session and no write is the import-graph check of its build (W-35 P9).

**Acts.** A view never acts. A version's page ([package-version.ts](../../web/src/app/features/packages/package-version.ts)) projects the
menu of the deprecation and the yank into the view's head (`<ng-container versionActs>`) and its refusal above the tabs
(`<ng-container versionNotices>`), reads the permission with `session.check` (`deploy`, and `manage` for a
version's mark where the repository's entry says `upstreamCopy`) and the yank's offer from `yanks` of `FormatCatalog`, and
calls `changed()` of the view after an act, which reads the version, its switch and its package again. An act two or three components deep is a place: the page lists `providePackageActs()`
([package-acts.ts](../../web/src/app/features/packages/package-acts.ts)) in its `providers`, each an `ActSlot` with the act's component
and an `offered` signal, and the view draws it with `NgComponentOutlet`: the gate's release and withdrawal
([gate-act.ts](../../web/src/app/shared/signatures/gate-act.ts), offered to the holder of `vulnerabilities:triage`; the file's page of a
repository provides it too), a role's Upload collection, the tab Import log, and Share by link of a version's file
([file-link-act.ts](../../web/src/app/features/file-links/file-link-act.ts), which draws itself only for a reader who may `deploy` in the
file's repository; a repository's page provides it for the rows of its folder view, offered where a link can exist). A repository's page
([repository-content.html](../../web/src/app/features/repositories/content/repository-content.html)) projects its Upload collection or
Upload package into the items list's toolbar (`<div listActs>`) and styles it itself, since projected content carries the page's styles. A view tells its page what it opened (`packageOpened`,
`versionShown`); the page keeps "recently opened" and the breadcrumb.

**The rule.** [views-rule.mjs](../../web/scripts/views-rule.mjs), run by `check-rules.mjs` (`make web-lint`), tested in
`lint-rules.test.mjs`: a TypeScript file below `src/app/views/` (not a spec) imports no `SessionStore`, no `ApiClient`, no `QuaderDialog`,
no name ending in `Api`, nothing from a dialog's module, and no module of `features/` or `shared/` that imports one of those itself.
`import type` passes. A new format's view is a file below `views/`; the rule holds it without a list.

**How to add a view.** Put the component below `views/`; read through a `…Reads` class (add the method to the read class, to the
service that extends it and to the fake); take "signed in" as an input; where the view offers an act, add a place to `acts.ts` and
the act's component to the page's providers, or let the page project it. A pure helper many features use may stay in its feature
(`features/packages/package-links.ts`, `format-size.ts`, `format-time.ts`).

## Set up client and the guides

R-UI-016, R-UI-049 and R-UI-120 to R-UI-127 against R-API-030, R-API-053 and R-API-070; the owner's decision of 2026-11-18
([ADR-202](../decisions.md#adr-202--the-client-setup-and-the-guide-are-one-page-of-a-repository)): the client setup and the guide are one page of a
repository, the snippets first and the explanation below them. The guide's text is the format's, rendered and sanitized by the server; the UI knows no
format. Everything offered comes from `GET /api/v1/formats`: a format with `clients` has a guide (kit check 8).

| Route or place | Component | Services | Notes |
|---|---|---|---|
| `/projects/:project/repositories/:key/setup` (`?client=&bastion=&address=`) | [client-setup](../../web/src/app/features/setup/client-setup.ts) | `RepositoriesApi`, `ClientSetupReads`, `GuidesApi`, `TokensApi`, `ServerAddress`, `SessionStore` | The design the owner chose, variant A of W-27 (Q-UI-800). The header with the context (`.context`: the repository, the format and the class as the badges `.format-badge` and `.class-badge` of the repository's header), the address and, projected as `art`, `<quader-setup-flow-art>`; one select **Client** where the format has several (`pickClient` writes `?client=`) and beside it, in `.client-choice`, the select **Install from** while the repository is distributed through a Bastion (`pickTarget` writes `?bastion=&address=`, [Set up client for a Bastion](#set-up-client-for-a-bastion)); the framed row `.credential` with the key, **Token**, **Create a token** (`btn-confirm`, `createToken`, R-UI-122) and, inside it, the inline `<quader-disclosure class="more-options">` with **Token in the snippets** (`mode`: `env` or `paste`); the steps `section.step` in `.steps` (the rail) Configure, Install and, for who may publish (`offerPublish`), Publish, each a list of `<quader-setup-snippet>`, a second way inside `<quader-disclosure class="second-way">`; then `section.explanation`, the heading **Guide** and `<quader-guide-view>` with the repository's guide, none for a Bastion. The host sets `--quader-art-accent` to the format's accent (`formatAccent`) |
| `/guides/:format/:class` | the same component | `RepositoriesApi`, `GuidesApi` | The guide of a class (R-UI-124): no repository, so no setup request, no token and no More options; the snippets are the guide's (`Guide.snippets`) |
| `/guides` | [guides-home](../../web/src/app/features/guides/guides-home.ts) | `RepositoriesApi` | The formats with clients as `<quader-format-tiles>`, each to `/guides/<format>`; the grid takes the page's width (Q-UI-488) |
| `/guides/:format` | [guide-format](../../web/src/app/features/guides/guide-format.ts) | `RepositoriesApi` | The readable, enabled repositories of the format (`listAll`), virtual first, as a repository list built from its parts (Q-UI-430): the `.icon-name` cell with the format's icon, the key and the description, `<quader-project-link>`, the visibility, the class with its icon (`classIcon` of [repository-class.ts](../../web/src/app/features/repositories/repository-class.ts), the one place that names a class and shows a repository of a system-only format as **System**, `shownClass`, Q-UI-1203) and the row action `row-setup` (Q-UI-487); below, one link per class to `/guides/<format>/<class>` |
| (inside the page) | [setup-snippet](../../web/src/app/features/setup/setup-snippet.ts) | none | One snippet: its sentence (`snippetText(id).caption` of [clients.ts](../../web/src/app/features/setup/clients.ts), a part between backticks shown as code), then `<quader-code-window>` with the snippet's `content`, `language`, `fileName`, `marks` and `id` |
| (inside the page) | [setup-flow-art](../../web/src/app/features/setup/setup-flow-art.ts) | none | The picture of the flow: inline SVG of the machine, the token (signed in only) and the repository as a piece of Quader's wall with parcels; the lane to the repository only for who may publish; shown where the content is at least 55 rem wide |
| (shared) | [code-window](../../web/src/app/shared/code/code-window.ts) with [code-syntax](../../web/src/app/shared/code/code-syntax.ts) | none | A snippet as an editor window (a file) or a terminal window (a command), the style guide's [Code windows](ui-style-guide.md#code-windows): the tokenizer per `language`, the marks laid over it (`overlay`), the prompts (`commandLines`), the wrap rule (`keepsTogether`, `breakPieces`), **Download** through a Blob URL revoked after the click; the install panel uses it for a command of several lines |
| (inside the page) | [guide-view](../../web/src/app/features/guides/guide-view.ts) | none | The sections in the server's order, each a closed `<quader-disclosure class="guide-more" [level]="3">` titled with its heading (Q-UI-805); the HTML through `quader-package-readme`; a copy button (**Copy code**) is created into every `pre` of the prose after render; not encapsulated, its rules are scoped by its element |

Files: [guides-api.ts](../../web/src/app/api/guides-api.ts) (`GuidesApi`, `HttpGuidesApi`, the types `Guide`, `GuideSection`, `FormatClient`),
[fakes-guides.ts](../../web/src/app/api/testing/fakes-guides.ts) (`FakeGuidesApi`: the section ids and topics of npm's guide and of generic's for curl, a
short guide for the NuGet, OCI and Ansible fakes, the snippets taken from the setup fake beside the sections, no publishing for a reader who may not
publish, `anonymous` and `exposureRules` switches, `failure`), [guides.routes.ts](../../web/src/app/features/guides/guides.routes.ts) (`/guides` and its
children), the repository route `setup` in [repositories.routes.ts](../../web/src/app/features/repositories/repositories.routes.ts), the tiles in
[format-tiles.ts](../../web/src/app/shared/ui/format-tiles.ts) (also the format chooser's), the side bar entry in
[navigation.ts](../../web/src/app/core/navigation.ts). `helpFor` maps `…/repositories/<key>/setup` to the manual's client setup page. Specs:
[client-setup.spec.ts](../../web/src/app/features/setup/client-setup.spec.ts) and [client-setup-bastion.spec.ts](../../web/src/app/features/setup/client-setup-bastion.spec.ts)
(the context, the steps, the client control, the token in place and in the snippets, each reader, the class guide, the Bastion),
[guides.spec.ts](../../web/src/app/features/guides/guides.spec.ts) (the tiles, a format's repositories, the explanation's layout), the routes in
`app.routes.spec.ts`, the window in [code-window.spec.ts](../../web/src/app/shared/code/code-window.spec.ts) and
[code-syntax.spec.ts](../../web/src/app/shared/code/code-syntax.spec.ts), the words of each snippet id in
[clients.spec.ts](../../web/src/app/features/setup/clients.spec.ts). The browser journey is `09-guides.spec.ts` ([e2e.md](e2e.md#browser-journeys)); the render screens are `guides`, `guides-format`,
`guides-format-oci` (the trail names the format by its display name), `guides-format-anonymous`, `guides-class` and `setup-<format>-<class>`.

**Words** (Q-UI-804). A snippet's sentence and the fold of a second way are `snippetText(id, reader)` of
[clients.ts](../../web/src/app/features/setup/clients.ts): a new snippet id of the API needs an entry there (`clients.spec.ts` fails
otherwise), at most one sentence of what its window does not say, `null` where the window says it all. A fold's label is a button's:
at most 32 characters in English and in German, so it stays on one line at 390 px; `clients.spec.ts` reads the German targets of
`setup.fold.*` and `setup.more` from `messages.de.xlf` and holds both to the bound
([Q-UI-810](../spec/api-and-ui.md#q-ui-810--a-folds-label-is-a-buttons-label-at-most-32-characters-in-every-locale)). The words a reader passes
from the `h1` to the end of step 2, code excluded, as the power user, measured on 2026-11-20 against the render seed:

| Format | Client | Before (Q-UI-485 page) | After (Q-UI-800) |
|---|---|---|---|
| npm | npm | 73 | 38 |
| npm | pnpm | 73 | 44 |
| npm | Yarn Berry | 69 | 42 |
| npm | Yarn Classic | 75 | 40 |
| NuGet | .NET CLI | 153 | 58 |
| NuGet | nuget.exe | 106 | 44 |
| NuGet | Visual Studio | 101 | 57 |
| OCI | Docker CLI | 157 | 45 |
| OCI | Podman | 112 | 38 |
| Debian | APT | 171 | 61 |
| generic | curl | 85 | 47 |
| Ansible | ansible-galaxy | 297 | 63 |

## Conventions that CI enforces

- **A monospace text takes the token's face** ([mono-rule.mjs](../../web/scripts/mono-rule.mjs), run by `check-rules.mjs`, tested in
  `lint-rules.test.mjs`): no `font-family` or `font` of a stylesheet or a component's styles names a monospace face (`monospace`,
  `ui-monospace`, Menlo, Courier, …); `code`, `kbd`, `pre` and `samp` take `--quader-font-mono` from `main.scss`, and another element
  names the token (Q-UI-1211).
- **A number field names its width** ([field-width-rule.mjs](../../web/scripts/field-width-rule.mjs), run by `check-rules.mjs`,
  tested in `lint-rules.test.mjs`): a template's `<input>` with `type="number"`, `inputmode="numeric"` or `"decimal"` or a pattern
  of digits carries `field-w-number`, `-duration` or `-bytes` (or a `[class]` binding that names the width), a
  `<quader-text-field type="number">` the `width` number, duration or bytes (Q-UI-335). A schema-driven field of the repository
  settings takes `widthOf` of [settings-schema.ts](../../web/src/app/features/repositories/settings-schema.ts).
- **A shared `:has()` names its element** ([open-has-rule.mjs](../../web/scripts/open-has-rule.mjs), run by `check-rules.mjs`, tested in
  `lint-rules.test.mjs`): in `web/src/styles` the compound before `:has(` holds a type, a class, an id or an attribute and is not the
  page's root, or it is the child or the sibling of one that does ([The data table](#the-data-table)).
- **No text past the renderer** ([shown-text-rule.mjs](../../web/scripts/shown-text-rule.mjs), run by `check-rules.mjs`, tested in
  `lint-rules.test.mjs`): `textContent =`, a text node, a shown attribute, the tab's title and the CDK's `AriaDescriber` and
  `LiveAnnouncer` take `shownText(…)`, or a comment `shown-text: <why>` says why the text needs no sign (R-UI-14180). Everything a template
  writes has it already. The rule does not read a template, a property of an element set by a script (`title`, `alt`) or an attribute a
  style sheet shows (`content: attr(…)`): such a text takes `shownText` by hand. A component's spec runs without the provider and sees the
  text as it is.
- **An upload dialog says what its package stands in front of** ([upload-notice-rule.mjs](../../web/scripts/upload-notice-rule.mjs), run by
  `check-rules.mjs`, tested in `lint-rules.test.mjs`): every `*-upload-dialog.ts` holds `<quader-uploads-in-front />`
  ([in-front.ts](../../web/src/app/shared/in-front.ts), R-REPO-048). Nothing else is needed for a format: the notice reads what
  [upload-transfer.ts](../../web/src/app/api/upload-transfer.ts), which sends every upload, found in the header `Quader-Shadows`.
- **No server sentence in a template** ([server-text-rule.mjs](../../web/scripts/server-text-rule.mjs), run by `check-rules.mjs`,
  tested in `lint-rules.test.mjs`): a template does not interpolate a member the API gives to its English sentences (`detail`,
  `basis`, `message`, `lastMessage`, `lastError`, `discoveryNote`, …); the screen says a code with `$localize` and passes a raw text
  to `<quader-technical-details>` (R-UI-214, [How a server text reaches the screen](#how-a-server-text-reaches-the-screen-r-ui-214)).
- **A test's name carries a requirement ID, never a decision's number** ([test-names-rule.mjs](../../web/scripts/test-names-rule.mjs),
  run by `check-rules.mjs`, tested in `lint-rules.test.mjs`): no title of a `describe`, `it` or `test` call (with `.describe`,
  `.each(…)(…)`, `.step` and the other modifiers, a title on its own line, a concatenation or a template literal) in a spec of
  `web/src`, a file of `web/e2e` or a `web/scripts/*.test.mjs` names a `Q-…` or an `ADR-…`. The evidence record reads the
  requirement IDs from the names; a decision's number belongs in a comment beside the test.
- **Every load shows the spinner** ([busy-rule.mjs](../../web/scripts/busy-rule.mjs), run by `check-rules.mjs`, tested in
  `lint-rules.test.mjs`, R-UI-217, [Q-UI-1239](../spec/api-and-ui.md#q-ui-1239--a-lint-rule-refuses-a-load-without-the-spinner-by-its-sentence-its-list-its-button-and-a-spin-of-its-own)):
  a template's element with an i18n ID whose text starts with Loading, Reading, Searching, Checking, Testing, Fetching or Redirecting is
  a `<quader-loading>` (an `<option>` excepted); a `<quader-data-table>` that binds `[loading]` has a `loadingText`; a `<button>` whose
  `[disabled]` reads a flag of an act (`busy()`, `saving()`, `testing()`, `creating()`, …) carries `quaderBusy`, unless it closes or
  cancels or stands in the rule's `allowed` with its reason; no stylesheet has a `@keyframes` that rotates. It reads text: a section that
  shows nothing while it loads, an act whose button is not held, a flag of another name and a sentence built in code pass it
  ([H-2051](../spec/api-and-ui.md#h-2051--the-rule-of-the-spinner-reads-text)).
- **A dialog that can show a failure is at least the shared width** ([dialog-width-rule.mjs](../../web/scripts/dialog-width-rule.mjs),
  run by `check-rules.mjs`, tested in `lint-rules.test.mjs`, R-UI-042,
  [Q-UI-2559](../spec/api-and-ui.md#q-ui-2559--a-dialog-that-can-show-a-failure-takes-at-least-the-shared-width)): a call of
  `QuaderDialog.open` or of a state's `openDialog` with a literal `width` or `maxWidth` below the default of
  [dialog.ts](../../web/src/app/shared/ui/dialog.ts) fails when the dialog's template, or a component's in it at any depth, holds
  `<quader-error-notice>`. It reads text: options in a variable and a width in `vw` pass it.
- **Every time goes through the one formatter** ([time-format-rule.mjs](../../web/scripts/time-format-rule.mjs), run by
  `check-rules.mjs`, tested in `lint-rules.test.mjs`, R-UI-250,
  [Q-UI-1562](../spec/api-and-ui.md#q-ui-1562--one-formatter-and-one-pipe-held-by-a-lint-rule)): no `DatePipe`, `| date`,
  `formatDate`, `Intl.DateTimeFormat`, `toLocaleDateString`, `toLocaleTimeString` or a `Date`'s `toLocaleString` outside
  [time-format.ts](../../web/src/app/shared/time-format.ts). A template writes `{{ at | time }}` (`'date'`, `'time'`, `'zoned'` with a
  zone, `'minutes'` for a chart's axis; [time-pipe.ts](../../web/src/app/shared/time-pipe.ts)), code calls `formatTime(at, { part })`.
  A `stamp` after words gets them, so today's word is cased by the reader's language
  ([Q-UI-2419](../spec/api-and-ui.md#q-ui-2419--todays-word-is-lower-case-after-a-sentences-words-and-keeps-its-capital-after-a-colon)):
  a sentence in code is ``stampSentence(at, (t) => $localize`…${t}:time:`)`` (`stampParts` where the stamp is its own `<time>`), a
  template's words go to the pipe, `{{ at | time: 'stamp' : undefined : words }}`.
  The form in force is the signal `timeFormat`, which `TimeFormatStore` ([time-format-store.ts](../../web/src/app/core/time-format-store.ts))
  sets from the reader's preference over the installation's default (R-UI-251); a test that sets it resets it to `FACTORY_TIME_FORMAT`.
  A spec that expects a time writes the owner's form (`26.11.2026 21:39:22 (Thu.)`) with the hours as `\d\d`, since CI runs in UTC.
- **The views act nowhere** ([views-rule.mjs](../../web/scripts/views-rule.mjs), run by `check-rules.mjs`, tested in
  `lint-rules.test.mjs`, R-UI-223, [Q-UI-1403](../spec/api-and-ui.md#q-ui-1403--the-rule-reads-a-views-imports-and-one-level-of-features-and-shared)):
  a file below `src/app/views/` imports no session, API client, dialog, API service class or act behind a helper
  ([The views of the package screens](#the-views-of-the-package-screens-r-ui-223)).
- **No bare `<details>`** ([check-rules.mjs](../../web/scripts/check-rules.mjs)): a template of `web/src` has no `<details`; every
  fold is `<quader-disclosure>`, a fold inside a section its `inline` form, so the app has one chevron (Q-UI-552).
- **No NgModule, no zone** ([check-rules.mjs](../../web/scripts/check-rules.mjs)): `NgModule(`,
  `provideZoneChangeDetection` and `zone.js` do not occur in `web/src` or `angular.json`
  (R-ARCH-004). Zoneless and `OnPush` are the Angular 22 defaults, so no provider or option names
  them.
- **R-UI-046 lint rules** ([eslint.config.js](../../web/eslint.config.js)): no `.subscribe(`, no
  `NgZone`, no `bypassSecurityTrust*`, no `localStorage`/`sessionStorage` outside
  `src/app/core/storage.ts`.
- **R-UI-001**: no `bypassSecurityTrust` or `addSvgIcon` in `web/src`. Icons are font ligatures
  (`<span class="material-icons" aria-hidden="true">menu</span>`); the one exception is a format's icon, which is
  `<quader-format-icon [format]>`, an `<img>` of its owner's logo under `web/public/formats/` or the neutral ligature (Q-UI-226).
- **R-ARCH-007**: no string literal starting with `/files/` or `/api/<id>/` (other than `/api/vN/`)
  outside `web/src/app/api/`. Content URLs come from `downloadUrl` fields (copy buttons, for clients with a token) and from `contentUrl` fields
  (the Download links, which the session cookie authenticates on `api`, Q-UI-106); the one upload URL is `contentPath` in `api/files-api.ts`.
- **Missing translation fails the build** (`i18nMissingTranslation: error`): every UI text carries an
  `i18n` attribute or `$localize` with an `@@id`; ids are dotted (`shell.nav`). Add the German
  target in the same change and any new product term to the glossary.
- **A count stays with its noun or unit, and with its label** (R-UI-045, Q-UI-2356): `{{ n }}&nbsp;replicas` in a template (an ICU branch too),
  `${n}:count:\u00a0replicas` and `Users:\u00a0${n}:count:` in `$localize`, `` `${n}\u00a0KiB` `` in code, the character U+00A0 in a German target. `npm run lint`
  names a plain space there ([count-space-rule.mjs](../../web/scripts/count-space-rule.mjs)); a placeholder that is a name, not a count,
  goes into `NO_COUNT` of [plural-rule.mjs](../../web/scripts/plural-rule.mjs) with its reason. After a label's colon in a template every
  interpolation is held; a name or a sentence there goes into `NAME_AFTER_LABEL` of count-space-rule.mjs with its reason, an identifier in a
  `translate="no"` needs no entry ([Q-UI-59601](../spec/api-and-ui.md#q-ui-59601--an-interpolation-after-a-templates-label-is-a-count-until-the-template-says-otherwise)). `text()` of `testing/screen.ts` folds the
  no-break space into a space; `textContent`, an attribute and `button()` keep it, so their expectations write `\u00a0`. In a
  journey, Playwright's string matchers fold it (`toHaveText`, `toContainText`, `getByText`, `filter({ hasText })`, a role's name,
  `selectOption`'s label); a regular expression in `toHaveText` or `hasText` and a raw `textContent()` do not, so they write `\s`.
- **Bundle budget** (R-UI-001): `build:embed` fails when the gzip size of the scripts that
  `index.html` loads exceeds 400 kB. Angular's own budget measures raw bytes, so `angular.json`
  keeps a loose raw guard (warning 1 MB, error 1500 kB; [Q-UI-8](../spec/api-and-ui.md#q-ui-8--bundle-budget-csp-nonce-and-inline-code)). What only some pages need stays out of the first page's chunk: a route
  loads lazily, a part of the shell that a click opens is a `@defer` block (the top bar's downloads panel, the legal bar's drawer
  with its text, fetched once the page is idle) or a dynamic `import()` (the session dialog), a part of the shell that shows at once
  but is large is a dynamic `import()` that starts with the application and is rendered through `NgComponentOutlet` (the search
  field, `App.searchField`: the top bar renders only after the first navigation ended, so the field is there in its first paint),
  and a helper the shell needs from a large module of a feature lives in a small module of its own
  (`visibility-icon.ts`, `limit-text.ts`, `leads-with-documentation.ts`): esbuild puts a module that both the first page and a lazy
  page import whole into the first page's chunk. `ng build --configuration production --stats-json` writes the esbuild metafile
  that tells what a chunk holds and why. A stylesheet several components share is emitted once per component, so a page's sections
  share their common rules in one file and keep their own in another (`styleUrls`, Settings › Storage, the tab Downloads), under
  the 4 kB budget of a component's styles.
- **An API service is bound where it is used.** The abstract class of an `api/*-api.ts` names its HTTP implementation itself,
  `@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpAuditApi) })` (`forwardRef`, because the implementation is
  declared after the class it extends), so the service and its implementation lie in the chunk of the pages that inject it and
  the first page holds only those the shell injects (the session and the guards' `LoginApi`, the preferences, the projects, the
  avatars' `IdentityApi`, the search, the banners' and the time format's `SystemApi`, the top bar's downloads button). A spec's
  `provideFakeApis()` replaces the binding as before. `provideApiServices()` of
  [providers.ts](../../web/src/app/api/providers.ts) keeps only what the Bastion's application binds to its own implementation (the
  reads of the views, the legal pages, `ClientSetupReads`, the dates of the scanners' databases): those abstract classes live in
  modules without a client, so that the Bastion's bundle holds none, and their binding in the main installation keeps
  `PackagesApi`, `VulnerabilitiesApi`, `SignaturesApi`, `FilesApi`, `MalwareApi`, `RepositoriesApi` (the formats) and
  `UpstreamApi` (`SystemClients`) in the first page's chunk.

## How a server text reaches the screen (R-UI-214)

A screen says everything in the reader's language. What the server knows about a case, it sends as a code, and the screen writes the
sentence ([Q-UI-1080](../spec/api-and-ui.md#q-ui-1080--a-server-sends-a-code-the-screen-says-it-and-a-raw-text-folds-under-technical-details)):

1. **A closed set of cases is an enum.** The OpenAPI document gives the field its `enum` (`RemoteDownloadPreview.note`,
   `RepositoryWarning.code`, `CiWarning.code`, `MirrorErrors.lastCode`, `ValkeyView.reasonCode`), with the parameters the sentence
   names as fields of their own (`CiWarning.names`). The server may keep an English `detail` beside it for a reader of the API; the
   screen never shows it as its words. A Go test holds the server's codes to the enum
   (`TestR_UI_214_EveryCodeASentenceStandsForIsInTheAPIsEnum` in [server_texts_test.go](../../internal/api/v1/server_texts_test.go)):
   a new code joins the enum, its list in the server (`repository.WarningCodes()`, `mirror.Codes()`, `kv.ReasonCodes()`) and the test.
2. **The screen's function says it**, a `switch` over the generated type with one `$localize` per code, so `tsc` fails where a code
   has no case: `repositoryWarningText` ([repository-warnings.ts](../../web/src/app/features/repositories/repository-warnings.ts)),
   `previewNoteText` ([download-preview-dialog.ts](../../web/src/app/features/repositories/upstream/download-preview-dialog.ts)),
   `ciWarningText` and `ciKeyErrorText` with the line's facts of `ciKeyErrorFacts` ([ci-common.ts](../../web/src/app/features/ci/ci-common.ts),
   Q-UI-1227), `ciFailureText`
   ([claim-tester.ts](../../web/src/app/features/ci/claim-tester.ts)), `jobErrorText`
   ([job-table.ts](../../web/src/app/features/system/job-table.ts)), `mirrorErrorText`
   ([mirror-status.ts](../../web/src/app/features/repositories/mirror-status.ts)), `valkeyReasonText`
   ([system-status-model.ts](../../web/src/app/features/system/system-status-model.ts)), and the download queue's `failureSentence`
   ([download-words.ts](../../web/src/app/features/repositories/downloads/download-words.ts)). A code the API types as a plain string
   (a CI dry run's failure, a key fetch's class) gets a default sentence. The German targets go into `messages.de.xlf` in the same
   change; [server-texts.spec.ts](../../web/src/app/shared/server-texts.spec.ts) says every code in the German build and fails where
   one has no German sentence.
3. **A raw text is folded.** A diagnosis no code covers (an error as a handler or a host returned it, a verifier's note, a format's
   note), or the English sentence beside a code, goes into `<quader-technical-details [text]="…" [code]="…">`
   ([technical-details.ts](../../web/src/app/shared/technical-details.ts)) below the screen's own sentence: closed under
   **Technical details**, `lang="en"`, `translate="no"`, the code after the text as code, so a report carries both. It is the one
   fold of a server's text; a screen does not build its own.
4. **What a person or an upstream wrote** is shown as it is, a name or an upstream's text marked `translate="no"`; a text that is
   English by decision (the text of a format's guide) is marked `lang="en"`; the documentation site is English throughout.

Two checks hold it, neither of which sees everything:

- **The lint rule** ([server-text-rule.mjs](../../web/scripts/server-text-rule.mjs), run by `check-rules.mjs`, tested in
  `lint-rules.test.mjs`) refuses `{{ x.detail }}`, `{{ x.basis }}`, `{{ x.message }}`, `{{ x.lastMessage }}`, `{{ x.lastError }}`,
  `{{ x.discoveryNote }}` and their kin in a template. Its `allowed` list names the few bindings that are the screen's own text in a
  member of such a name, or another package's, each with its reason. It reads names: a server sentence that reaches a template
  through a computed value (the trend's `basis()` did) or a member of another name (Valkey's `reason` did) passes it.
- **The German render pass** (`english` of [layout.ts](../../web/e2e/renders/layout.ts), `UI_RENDERS_LOCALE=de make ui-renders`)
  reports a shown text of six words or more with three English function words in a page whose language is German, outside code and
  outside a text marked `lang="en"` or `translate="no"`. It sees what the lint rule cannot, on the screens the German pass renders
  (those marked `de`), and costs a walk over the page's text nodes per picture (milliseconds). It misses a short English phrase and
  an English sentence wrongly marked `translate="no"`; an upstream's text that is not so marked is a finding.

## Errors in screens (R-UI-216)

Every failed call is shown by one component, `quader-error-notice` ([error-notice.ts](../../web/src/app/shared/error-notice.ts)), with
everything the browser knows of its answer
([R-UI-216](../spec/api-and-ui.md#r-ui-216--a-failure-shows-every-fact-of-its-answer)). A screen hands it an `ApiError` and, for a
read, a way to read again; the rest is the notice's.

| Piece | File | Does |
|---|---|---|
| `ApiError.answer` | [problem.ts](../../web/src/app/api/problem.ts) | The call (`method`, `path` with its query, credentials named without their value), `at`, `contentType`, `headers`, `body` (a non-problem body as text, at most `BODY_LIMIT` = 4,000 characters, `bodyLength` when cut), `unreadable`, `fault` (a failure of the page's own code), `inRow`. `reasonPhrase(status)` for "502 Bad Gateway"; `isRead` for GET and HEAD |
| `apiErrorOf`, `asFailure`, `CallFailures` | [failure.ts](../../web/src/app/core/http/failure.ts) | Makes the `ApiError` of an `HttpErrorResponse` for the interceptor and for the upload's own client (`FilesApi`), reads a Blob's or a buffer's body, redacts (`redactUrl`, `shownHeaders`, [data-and-secret-flow.md](../security/data-and-secret-flow.md#a-failed-answer-in-the-browser)); `asFailure` makes a thrown error a failure of the page, not a lost connection; `CallFailures` counts a call's failures in a row and ends the row at its answer |
| `describeProblem` | [problem-messages.ts](../../web/src/app/core/http/problem-messages.ts) | The sentence: the code's, else the status's (`fallback`); never the bare status |
| `failureReport`, `FAILURE_WORDS` | [failure-report.ts](../../web/src/app/shared/failure-report.ts) | The words of the facts and the plain text of **Copy report** |
| `FailureGroups` | [failure-groups.ts](../../web/src/app/shared/failure-groups.ts) | One cause, one notice: notices of the same status, code and server's sentence in one place; the first shows them all |
| `failureOf(reads, { also })` | [paged-resource.ts](../../web/src/app/shared/paged-resource.ts) | The failure of a view's `resource()` reads (the first in their order) that stays while they read again, so the notice keeps its place and says "Trying again."; its `retry()` reads again what failed, the reads named in `also` included ([Q-UI-1195](../spec/api-and-ui.md#q-ui-1195--a-failed-reads-failure-is-cleared-by-its-answer-in-one-form-and-a-rule-refuses-the-other), [Q-UI-1196](../spec/api-and-ui.md#q-ui-1196--the-pages-retry-reads-its-other-failed-reads-with-it-and-a-read-that-would-show-a-wrong-fact-shows-its-failure)) |
| `PagedResource` | [paged-resource.ts](../../web/src/app/shared/paged-resource.ts) | A list's failure that stays while it starts again or loads more, until a page answers; the data table shows no "Loading." under it |
| `noneOnRefusal`, `failureMayPass` | [none-on-refusal.ts](../../web/src/app/shared/none-on-refusal.ts) | A read the page works without: "none" for a refusal and for `503 unavailable`, a failure that may pass thrown ([Q-UI-1199](../spec/api-and-ui.md#q-ui-1199--a-read-the-page-works-without-lets-a-failure-that-may-pass-through-and-a-store-reads-again-after-one)) |
| `readAgainWhileFailed(...reads)` | [paged-resource.ts](../../web/src/app/shared/paged-resource.ts) | A read beside the page's own (the format names, the server's address, the caller's rights, a filter's choices) is live while it failed with a failure that may pass: `live()` reads it again after 3 s, then twice as long up to 5 minutes, only while the window is seen, and stops at its answer. `failureOf` calls it for every read of `also`; a page whose side reads are in no `also` calls it in its constructor |
| `ReadAgain` | [read-again.ts](../../web/src/app/core/read-again.ts) | A store of the whole app (format names, the switches, the avatar, the preferences, the system repositories) reads again after a failure that may pass, with the notice's back-off, only while the window is seen |
| `FailureToasts` | [failure-dialog.ts](../../web/src/app/shared/failure-dialog.ts) | A failure in a toast with **Details**, which opens the whole notice in a dialog; `details(error)` for a row of a list |
| `ErrorSummary.error` | [field-errors.ts](../../web/src/app/shared/field-errors.ts) | A form's summary folds the answer's report under its field list |

**A refused field** ([R-UI-044](../spec/api-and-ui.md#r-ui-044--accessibility),
[Q-UI-2557](../spec/api-and-ui.md#q-ui-2557--a-refused-field-says-in-the-pages-language-what-to-do),
[Q-UI-2558](../spec/api-and-ui.md#q-ui-2558--the-error-of-a-field-leaves-once-its-value-changes)). The server names the kind and the
figures of a refusal (R-API-009); the screen words it, and the English `detail` stands only in the report under **Technical details**.

| Piece | File | Does |
|---|---|---|
| `fieldMessage` | [field-errors.ts](../../web/src/app/shared/field-errors.ts) | The sentence of a field problem: `fieldWords`, else a code `describeProblem` knows, else "This value is not accepted. Check it and try again." Never the `detail` |
| `fieldWords`, `reasonWords` | [field-words.ts](../../web/src/app/shared/field-words.ts) | `required`, `not_one_of` (lists `allowed` up to six), `out_of_range` (`min`, `max`, `unit`), `duplicate`, `invalid_value` by its `reason`. The reasons' table is typed over the API's `FieldReason`: a reason without words fails `tsc` |
| `ApiError.fieldErrors`, `refusedFields`, `settle` | [problem.ts](../../web/src/app/api/problem.ts) | `fieldErrors` holds the problems no edit has settled and is a signal read; `refusedFields` holds all of them, for a decision about the answer (a notice or not); `settle(pointer)` settles a pointer and everything below it |
| `ErrorSummary` | [field-errors.ts](../../web/src/app/shared/field-errors.ts) | On an `input` or `change` of the document, a line whose control changed leaves and its pointer is settled; the summary goes with its last line. A line leads to its control by `targetId` and names its `pointer`. Of the lines whose control holds the changed one, the innermost leaves: a line that leads to a section leaves on an edit inside it, unless the edited control has a line of its own. A list member (`/includePatterns/3`) leaves only when its line differs from the one sent (`ApiError.sentLists`) |
| `SettlesOnEdit` (`[quaderSettles]`), `settleEdit` | [field-edit.ts](../../web/src/app/shared/field-edit.ts) | A form that draws its own field errors and shows no summary: `[quaderSettles]="failure()"` on the form and `data-pointer="/minSize"` on a field's element; an `input` or `change` inside settles the nearest pointer; an act of a button settles what it changed itself (`grantsEdited` and `setMatch` of the mapping editor, [Q-UI-2588](../spec/api-and-ui.md#q-ui-2588--a-click-that-changes-a-mappings-grants-or-condition-settles-what-the-server-refused-of-them)) |
| `announceEdit` | [field-edit.ts](../../web/src/app/shared/field-edit.ts) | A field whose value a click changes (a chip removed, a name added) sends a bubbling `change` from its host, so every listener above settles as on a typed edit ([Q-UI-2578](../spec/api-and-ui.md#q-ui-2578--a-pickers-click-is-an-edit-and-a-grant-refused-as-a-whole-leaves-on-an-edit-of-either-part)): the CI name picker and the principal field |
| `standingFieldError` (`[refusal]`, `pointer`, `words`) | [field-errors.ts](../../web/src/app/shared/field-errors.ts) | A shared field given the refused answer and its member's pointer shows the problem there while it stands (in the form's `words` where given, a `ProblemWords`), settles it on its own `input` or `change`, and else shows its `error` input, the form's check, as it stands ([Q-UI-2562](../spec/api-and-ui.md#q-ui-2562--a-shared-field-is-given-the-answer-and-its-pointer), [Q-UI-2563](../spec/api-and-ui.md#q-ui-2563--a-forms-own-words-for-a-refused-problem-go-to-the-shared-field), [Q-UI-2564](../spec/api-and-ui.md#q-ui-2564--a-shared-fields-error-is-its-check-as-it-stands-a-refusal-reaches-it-only-with-its-pointer)). The text, select, principal, visibility, size and archive-key fields and the CI name picker take all three |
| `noticeBeside` | [field-errors.ts](../../web/src/app/shared/field-errors.ts) | The answer for a form's notice, or null when every refused member stands at one of the form's fields (by `refusedFields`, so also once they are corrected) |

Every form gives each shared field `[refusal]="error()" pointer="/name"` and passes only its own check as `[error]`, shown as it
stands; a check made at submit is live once the person submitted, or cleared on the field's change. A sentence of the answer that
names no field (a taken name) goes in `[error]` while `settled` of its member is false. A notice that stands only for a refusal no
field shows is `noticeBeside(error, FIELDS)`. A form with a summary may still pass `fieldErrorAt(error, pointer)` to a shared field
whose control a line leads to, and gives each summary line its `pointer`. A form without a summary that draws an error of the answer in its own markup puts `[quaderSettles]` on the form and
`data-pointer` on the field (a refusal of the whole, as `/grants` of **Every job of this issuer**, names its pointer on the form, the
nearest of every control), or settles the pointer in its own handler where the pointer counts rows (the networks of a Bastion keep
the rows a save sent, so a refusal stays at its entry when another one leaves). A new
refusal in Go is made by a constructor of [fields.go](../../internal/errs/fields.go); a new reason is added there, to `FieldReason` of
both OpenAPI files, and to the table of `field-words.ts` with its German unit.

**A session that ended is a state, not an error**
([R-UI-004](../spec/api-and-ui.md#r-ui-004--sign-in-session-and-sign-out)). No screen handles it; three places do:

| Place | File | Does |
|---|---|---|
| `ApiError.signedOut` | [problem.ts](../../web/src/app/api/problem.ts) | A 401 `session_expired` or `unauthenticated`; the interceptor and the upload's client end the session on it (`markEnded`), on no other 401 |
| `SessionEnd` | [session-end.ts](../../web/src/app/core/session-end.ts) | The ended state, held apart from `SessionStore` so that the Bastion's views, which share the two below, load no session |
| the notice and `live()` | [error-notice.ts](../../web/src/app/shared/error-notice.ts), [live-refresh.ts](../../web/src/app/core/live-refresh.ts) | While it is ended, a `signedOut` failure's notice shows nothing, and every live view pauses; it reads at once when the session is back |
| the shell | [app.ts](../../web/src/app/app.ts), [signed-out.ts](../../web/src/app/shared/signed-out.ts), [dialog.ts](../../web/src/app/shared/ui/dialog.ts) | Once the dialog has taken the editors' drafts, every other dialog closes (`QuaderDialog.closeOthers`) and `<quader-signed-out>` replaces the router outlet (the screen is destroyed) and the breadcrumbs, until the session is loaded again; after "Not now" its **Sign in again** has the focus |

**How a screen reads and fails** (the one form, [Q-UI-1195](../spec/api-and-ui.md#q-ui-1195--a-failed-reads-failure-is-cleared-by-its-answer-in-one-form-and-a-rule-refuses-the-other)):
a failed read's failure is cleared by the read's answer, never by its start, so its notice stays in place while it reads again.

1. A read through `resource()`: `protected readonly failure = failureOf(this.loaded, { also: [this.formats, this.baseUrl] });` and
   `<quader-error-notice [error]="f" (retry)="failure.retry()" />`. Several reads of the view are `failureOf([this.info, this.replicas])`
   (the first failure in their order). `also` names the page's other reads that have no notice of their own while this one stands: the
   Retry reads each of them that failed, so the page after the recovery is the page of a fresh load. Never a `computed` of
   `x.error()` through `asApiError`, `asFailure` or `toApiError`, and never `fn(e)` of `@if (x.error(); as e)` in a template: the lint
   rule refuses both ([read-failure-rule.mjs](../../web/scripts/read-failure-rule.mjs), `R-UI-216` in `make web-lint`).
2. A list: `PagedResource` keeps its error until a page answers, and `<quader-data-table [error]="list.error()" (retry)="list.reload()">`
   shows no "Loading." under it; a page's other failed reads go into the table's retry (`retryList()` of the repository list).
3. A read of its own (a `load()` with `await`): set the failure to null **after** the answer, in the `try` after the read, never at the
   start; show the notice instead of "Loading." while the failure stands (`@if (failure(); as f) { notice } @else if (loading()) …`, or
   `[loading]="loading() && !error()"` on a data table). The lint rule refuses a `(retry)` method of a notice or a data table that sets
   the failure to null before its first `await` or `.then(`, itself or in a method it calls first.
4. A read whose absence would say a wrong fact ("not scanned", "none", "no members", "off"): its failure is shown where the fact stands,
   in a notice of its own with `(retry)` (it joins the page's notice when the cause is the same, Q-UI-1185), and it is in the page's
   `also`. A read the page works without uses `noneOnRefusal` (a refusal is "none", a failure that may pass is thrown) and heals by
   itself (`readAgainWhileFailed`, which `also` implies); a store of the whole app uses `ReadAgain` ([Q-UI-1196](../spec/api-and-ui.md#q-ui-1196--the-pages-retry-reads-its-other-failed-reads-with-it-and-a-read-that-would-show-a-wrong-fact-shows-its-failure),
   [Q-UI-1199](../spec/api-and-ui.md#q-ui-1199--a-read-the-page-works-without-lets-a-failure-that-may-pass-through-and-a-store-reads-again-after-one)).
5. Every notice of a read binds `(retry)`: without a binding the notice offers no Retry and reads nothing again (it reads
   `retry.observed` of its decorated `EventEmitter` output). The rule cannot see a missing binding
   ([H-1965](../spec/api-and-ui.md#h-1965--the-rule-of-a-kept-failure-reads-text-not-types)). A refusal of the request as it was
   asked (400, 405, 406, 413, 414, 415, 422, `refusedAsAsked`) gets no Retry whatever the binding: the same request gets the same answer
   ([Q-UI-2409](../spec/api-and-ui.md#q-ui-2409--a-refusal-of-the-request-as-it-was-asked-offers-no-retry)). Its sentence is then all
   the person has: where the screen knows what to change, it passes its own as `[text]` (`[errorText]` of `quader-data-table`)
   ([Q-UI-2410](../spec/api-and-ui.md#q-ui-2410--what-the-explanation-read-and-a-refused-reads-own-sentence)).
6. A write: `<quader-error-notice [error]="saveError()" />`, with `(retry)` only where repeating it is the person's act (the notice offers
   it after no answer or a gateway's, 0, 502, 503, 504, never by itself). A write's failure may be cleared when it starts.
7. A toast of a failed action: `inject(FailureToasts).alert(e)` (or `.alert(e, sentence)` where the screen knows better), never
   `notifier.alert(describeProblem(e).text)`.
8. A cell or a row: the sentence, and a **Details** button calling `FailureToasts.details(error)`.

The notice reads a failed read again by itself after one that may pass (0, 408, 429, 5xx, an unreadable answer), after 3 s, 6 s, 12 s
… up to 5 minutes and never before Retry-After, only while the window is seen (`PageVisibility`), at once when it is seen again
(`passes`, `retryWaitMs`). Measured on instance 3 on 2026-11-25 with the backend stopped: the repository's page answered 502 for the
session and the repository at once, showed one notice naming both calls, read again after 3, 6, 12 and 24 s, and stood again 14 s after
the backend was ready, without a reload. Measured again on instance 3 after Q-UI-1195 with the backend stopped for the time of a
rebuild (about 30 s): the repository's settings, the admin area's **System status** and the profile kept one notice in place for the
whole outage, never "Loading." in its stead, "Trying again." while a read ran (caught by a 250 ms sampling on two of the three),
"Failed in a row" counting 2, 3, 4 and the wait
6, 12, 24 s, and each page came back 45 s after the load with the text of a fresh load. Its states are
[error-notice.states.spec.ts](../../web/src/app/shared/error-notice.states.spec.ts) (`make ui-states`, eight states, about 10 s, among
them `notice-trying`) and the render walk `repository-failures` ([failures.ts](../../web/e2e/renders/failures.ts),
English and German).

## Loads and the spinner (R-UI-217)

Every load of remote content is accompanied by the spinner the owner picked, the mark's three rows of six stones
([R-UI-217](../spec/api-and-ui.md#r-ui-217--every-load-shows-the-spinner-the-owner-picked),
[Q-UI-1229](../spec/api-and-ui.md#q-ui-1229--the-spinner-is-the-mark-three-rows-of-six-stones-lit-clockwise-in-sandstone)). One component
and one mechanism, under [shared/ui/](../../web/src/app/shared/ui/):

| Piece | File | Use |
|---|---|---|
| `<quader-spinner [size]>` | [spinner.ts](../../web/src/app/shared/ui/spinner.ts) | The mark as inline SVG, `aria-hidden`; `line` (16 px, on its text's line), `button` (16 px), `page` (48 px). Rarely used alone: inside a field whose choices load (`class="field-busy quader-spinner-delayed"` in a `.field-busy-wrap`, as `quader-select-field` and the CI name picker do) |
| `<quader-loading [size] [inline] [status]>` | [loading.ts](../../web/src/app/shared/ui/loading.ts) | A sentence of a load with the spinner before it, the place's `role="status"`: `<quader-loading i18n="@@x.loading">Loading the members.</quader-loading>`; `size="page"` for a page, a tab or a large area (48 px above the sentence, centred), `[inline]="true"` inside a line, `[status]="false"` inside a live region of its own (a test's result) |
| `loadingText` of `<quader-data-table>` | [data-table.ts](../../web/src/app/shared/ui/data-table.ts) | What a list loads (`loadingText="Loading the members." i18n-loadingText="@@members.loading"`), shown with the page's spinner in the table's place whenever the table loads and holds no row; **Load more** is a busy button |
| `[quaderBusy]="flag()"` | [busy.ts](../../web/src/app/shared/ui/busy.ts) | A button whose act has a flag: the button names `[disabled]` with it; several buttons of one flag spin only where the person pressed |
| `quaderBusy` (bare) | the same, `busyActInterceptor` in [app.config.ts](../../web/src/app/app.config.ts) | A button whose act has no flag (a delete behind a confirmation, a row's menu trigger): busy while the writes its press started are open, `aria-disabled` and deaf to a second press meanwhile |
| `busy` of `<quader-switch>` | [switch.ts](../../web/src/app/shared/ui/switch.ts) | The spinner in the knob, which turns square, while the answer is open |
| The look, the delay, reduced motion, the first paint | [_spinner.scss](../../web/src/styles/_spinner.scss), [index.html](../../web/src/index.html) | Global, so `index.html` draws the same spinner before the app starts |
| `<quader-skeleton [width] [height]>` | [skeleton.ts](../../web/src/app/shared/ui/skeleton.ts) | The exception: a grey bar in the size of what a popover still reads when it opens, so it opens at its final size; its content is the sentence for a screen reader (`<quader-skeleton i18n="@@x.loading">Loading the command.</quader-skeleton>`), its region `aria-busy`. Only in the files of `SKELETON_PLACES` (busy-rule.mjs): the commands' panel and the badge panel, which read ahead what they can (the page's `CommandReads`, the destinations with the page) |

**The delay is the stylesheet's** ([Q-UI-1230](../spec/api-and-ui.md#q-ui-1230--a-load-shows-after-300-ms-by-the-stylesheet-in-the-place-its-content-will-take)):
`quader-loading` is visible 300 ms after it enters the page (`quader-appear`), and keeps its place from the start; a busy button's spinner
takes room and replaces its icon only then (`quader-busy-in`, `quader-busy-out`). A screen keeps its `@if (loading())` and puts the
component where its sentence stood; no timer. The app's own first screen counts the delay from the page's start, so it follows the
spinner of `index.html` without a blink ([Q-UI-1236](../spec/api-and-ui.md#q-ui-1236--the-first-paint-holds-the-spinner-until-the-first-screen-stands)).

**What shows one and what does not**: a first load, a load after the person's act, a busy act; never a live view's read again
([Q-UI-1238](../spec/api-and-ui.md#q-ui-1238--a-live-views-read-again-shows-no-spinner)): `refresh()`, `refreshResource()` and a
resource's `reload()` while it holds its value set no loading state, so a template that shows its load under
`!x.hasValue() && x.isLoading()` (the dashboard's parts) or `!list.loaded()` stays still. **A new question clears the old answer**
([Q-UI-1234](../spec/api-and-ui.md#q-ui-1234--a-new-question-shows-its-load-never-the-answer-of-the-question-before)): a read of another
search, level, filter or page sets the rows (and a count line) aside before it starts, as `PagedResource.start` does, so the table shows
its load and never the empty sentence of the question before; a read after a write keeps the rows.

**Held by** `busy-rule.mjs` of `make web-lint` (below) and pictured by the render walk `loading-states`
([loading.ts](../../web/e2e/renders/loading.ts)): it holds calls open with `holdCalls` of [routes.ts](../../web/e2e/renders/routes.ts),
which `settle` of the run does not wait for (`isHeld`; a call held by a promise of the walk's own is waited for, 15 s each time), and
whose release sends them on to the server or answers them itself where the server must not change (`upstreamSwitchBusy`), and takes the list's load, the busy **Search**, an opened row's line, the preview
dialog's line and the repository page's first load, at 1,440 and 390 px, light and dark, in English and German. The states
`download-preview-loading` and `limits-rule-profiles-loading` of `make ui-states` hold a fake's answer (`holdCalls` of
[testing/screen.ts](../../web/src/app/testing/screen.ts)); `quiet()` of [testing/states.ts](../../web/src/app/testing/states.ts) does not
wait for an animation without end. A picture shows the spinner standing still, its first stone lit
([H-2053](../spec/api-and-ui.md#h-2053--the-renders-picture-the-spinner-standing-still)).

**Where a load stands** ([R-UI-252](../spec/api-and-ui.md#r-ui-252--the-spinner-sits-in-the-middle-of-what-loads-and-a-page-that-loads-does-not-scroll)):
a `quader-loading size="page"` at the top of a screen's template (or of a view's inside its page) fills what the page leaves below its
title, its tabs and an error that stays, down to the legal line, by one rule of `_spinner.scss`: while it stands, its host (and the host
above, two levels at most) is a growing column (`:has()`), and the load is centred in it. A screen only puts it at the top of its
template, under its header, as before; a load in a section or a wrapper of its own stays a part's. While the first screen loads, `main` carries `booting` (`_shell.scss`) and the first paint fills the window without
the bare column's padding. The render check `loading-place` and `loading-scroll` (`loadingPlace` of
[layout.ts](../../web/e2e/renders/layout.ts)) measures every pictured load, and the walk `page-loads` pictures the first screen, the
Profile page's first load and its load under a 503.

**What every screen shows while its reads are slow** is a measurement, not a check: `UI_RENDERS_SLOW_LOADS=2000 make ui-renders GREP='slow
loads'` ([slow-loads.spec.ts](../../web/e2e/renders/slow-loads.spec.ts)) opens every screen of the render set without a walk as the first
kind of user that reaches it, every GET of the app's API answered 2 s late, and looks at it 1 s after the first screen stood: a line per
screen with the loads it shows, `EMPTY` where the panel shows no load and less than a line of text, and a picture in `.out/ui-slow-loads/`.
Measured on 2026-11-25 on instance 2 (118 screens, 4 workers, 3.2 minutes): before the inventory's repairs six screens were `EMPTY` (a
format's guide three times, a user's page twice, the authentication settings) and the pictures showed more that stood empty under their
header (a repository's page, the settings pages, the profile's account, the list of every project's repositories filtered by System,
which waited for the catalog without a load); after them none is `EMPTY`, and the 13 that show no load show their content at once (a
static page, a form of a new object, the manual, the projects the session read before). The screens with a walk (about 170) are left out:
most open a screen measured here in another state, and their loads are the same components'; the walk `loading-states` pictures the
loads of the tab Upstream, a dialog and a repository's page. The result is
[R-UI-217's inventory](#the-inventory-of-2026-11-25).

### The inventory of 2026-11-25

Found by reading every template and component that reads the server (a `resource`, a `PagedResource`, an awaited call in a constructor,
an effect or a click), by the lint rule over the tree, and by the measurement of slow loads above, which showed what no search did: the
repository's page, the guides of a format, a user's page, the authentication settings and the other settings pages stood empty while
they read. **Before** is what showed between the act and the answer on 2026-11-25; **after** is the form now. The forms: *line*
(`quader-loading`, 16 px), *page* (`size="page"`, 48 px), *table* (`loadingText` in the table's place), *button* (`[quaderBusy]`),
*field* (the spinner inside a held select or field), *switch*, *first paint*.

<details>
<summary>Every load by screen, before and after</summary>

| Screen or dialog | What loads | Before | After |
|---|---|---|---|
| Before the app starts, and until its first screen stands (a cold load, the return from the identity provider, a reload, a change of language) | the scripts, the session, the caller's rights, the screen's code | a white page | *first paint*, "Loading Quader." |
| Sign-in | the sign-in options; the local administrator form's submit; a provider's button | "Loading the sign-in options."; **Sign in** disabled; "Redirecting to the identity provider." | *page*; *button*; *page* "You are being redirected to sign in at UI development users." until the page unloads |
| Top bar | the sign-out | nothing until the page changed | *line* "Signing out." |
| Top bar: search | the suggestions | "Searching…" | *line* in the list |
| Top bar: Downloads panel | the downloads | "Loading the downloads." | *line* |
| Search results | repositories, packages, projects | the table's "Loading." | *table* "Searching." |
| Projects; Repositories of every project | the lists | the table's "Loading." | *table* |
| A project's repositories, packages, members, policies, service accounts, CI identity, usage | the lists | the table's "Loading." (CI issuers: nothing) | *table* each with its sentence |
| A project's settings | the project | nothing | *page* |
| New repository: format chooser, form | the formats, the format's settings; the key's check; **Create** | "Loading."; a hidden status; **Create** disabled | *page*; *line* (for assistive technology, as before); *button* |
| A repository's page (every format, every class) | the repository | nothing | *page* "Loading the repository." |
| Its content: packages, images, files, a folder, an opened item, an item's versions, the ClamAV databases | the lists and the item | the table's "Loading."; "Loading." | *table*; *page* "Loading the item." |
| A file's details and signatures | statistics, signatures | "Loading." | *line* |
| Tab Upstream | the catalogue; a search or a level; an opened package and its versions; a version filter; the requests; the rules dialog; the preview dialog | "Reading what the upstream offers."; the table's "Loading." under the answer of the question before (the owner's 38,655 hits); "Reading the package from the upstream."; the versions of the filter before; "Load more" disabled | *page*; *table* "Searching the upstream for “…”." or "Reading the upstream's packages at this level.", **Search** *button*; *line*; the filter's load; *button* |
| Tab Downloads; kept in sync | the bulks, the queue, a bulk, the syncs; their acts | the table's "Loading."; "Loading the bulk download."; nothing for an act | *table*; *line*; *button* (bare) |
| A repository's settings: every section's save, Move, Disable, Delete; Test connection; the mirror; the Debian keys and index; Ansible imports and tombstones | the writes; the test; the status | **Save changes** disabled; "Testing the connection."; "Loading the status."; nothing for Move, Disable, Delete | *button* each; *button* and *line*; *line* |
| Set up client | the setup, the guide; **Create token** | "Loading."; disabled | *page*; *button* |
| A package; a version; its README, documentation, import log, signatures, vulnerabilities, install command | the package, the version and its parts | "Loading."; "Loading the command." | *page*; *line*; *table* |
| Guides; a format's guide | the formats; the format | "Loading."; nothing | *page* |
| Vulnerabilities (summary, trend, findings), a finding, an advisory, triage | the summary; the trend; the list; the finding; the advisory; the bulk triage | nothing; "Loading the trend."; the table's "Loading."; "Loading." | *line*; *line*; *table*; *page*; *page*; *button* |
| Malware finds, signature findings, refused downloads | the lists; an act | the table's "Loading."; nothing | *table*; *button* (bare) |
| Profile: account, tokens, sessions, usage, avatar | the account; the lists; Revoke all, End a session; the stored picture; **Save** of the crop dialog | nothing; "Loading tokens."; nothing | *line*; *table*; *button*; *line* in the editor's place; *button* |
| Admin dashboard | the instance, the components, the dependencies, the content and access | headings without content | *line* under each heading, only before the first answer |
| Admin: users, a user, groups, a group, service accounts, one, tokens, issued CI tokens, CI issuers, an issuer and its keys, mappings, a mapping | the lists; the object; every act | the table's "Loading."; nothing; **Save** disabled | *table*; *page*; *button* each |
| Admin: permission policies, a policy, its preview and coverage; system roles | the list; the policy; the check | "Loading."; nothing; "Checking the policy." | *table*; *page*; *line* |
| Admin: download limits (rules, profiles, blocks, projects), a profile, the mode's preview, a rule's or a maximum's dialog | the lists; the profiles of a select; the preview | the table's "Loading."; the select's option alone; "Reading the last 24 hours…" | *table*; *field*; *line* |
| Admin: usage | the overview and a subject | the table's "Loading." under the rows of the filter before | *table*, a new filter clears the old rows |
| Admin: upstream registries, one, presets | the lists; a switch; a test; a save | the table's "Loading."; the switch held, no sign; "Testing the connection."; disabled | *table*; *switch*; *button* and *line*; *button* |
| Admin: endpoints, one, a rule's editor | the list; the endpoint; its rules; the repositories of the select | the table's "Loading."; "Loading."; the select's option alone | *table*; *page*; *line*; *field* |
| Admin: Bastions | the list; issue, revoke, disable, remove | "Loading Bastions."; disabled | *page*; *button* |
| Admin: System status, jobs, tasks, backups, storage, audit log | the status, replicas, Valkey, key rings, recent jobs; the lists; Run, Re-encrypt, Check again | "Loading." in two places; nothing at the top; disabled or nothing | *page*; *line*; *table*; *button* |
| Admin: settings (general, authentication, malware, signatures and signing identity, storage) | the settings; every save and test | nothing; disabled | *page* "Loading the settings."; *button* |
| Advisory sources | the sources; Run | the table's "Loading."; disabled | *table*; *button* |

</details>

Left without a spinner, each on purpose: the counts in a repository's tab strip and the top bar's Downloads badge (a number that appears
when known; nothing waits on it); an avatar's image (the robot stands until it loads); the limit text of a technical token (a phrase in a
row that is complete without it); the uploads of a folder (each file shows its own progress, the upload client of R-UI-012 goes past
`HttpClient`, H-2050); a job's progress (`JobProgress` shows its own steps); a live view's read again (Q-UI-1238). The key's check of New
repository stays for assistive technology only, as before.

## Test tiers (R-UI-047)

| Tier | State |
|---|---|
| Unit | In place: Vitest through the Angular builder, specs next to code (`*.spec.ts`), requirement IDs in test names. Covers the interceptors (`HttpTestingController`), the session store, pagination, problem messages, the status model |
| Component | In place with `TestBed` on jsdom; screens run against the fakes of `api/testing/fakes.ts` and `fakes-catalog.ts` through `testing/screen.ts`. A spec that uses fake timers switches back to real timers before it calls axe, which schedules its own. The spec files of a Vitest worker share one window (`isolate: false`): [test-setup.ts](../../web/src/test-setup.ts) draws its animation frames on the host's clock whatever a spec fakes, and fails a spec file that leaves the test's clock on ([Q-ARCH-1115](../spec/architecture.md#q-arch-1115--the-unit-tests-window-draws-its-animation-frames-on-the-hosts-clock-whatever-a-spec-fakes)); a test that loads or clears translations has every component drawn before it built afresh ([templates.ts](../../web/src/app/testing/templates.ts)), since a template keeps the texts of the language it was first built in, and TestBed resets only what a test imports, not a dialog or a route the screen opens. Both tiers fail a test in which Angular warns of a fault: a class DI builds without its own `@Injectable()`, two items of a `@for` with one key (NG0955), a use of an application after its teardown (NG0406), a change by the sanitizer the test does not expect (`allowSanitizerWarnings` of [angular-warnings.ts](../../web/src/app/testing/angular-warnings.ts)), a `cdkFocusInitial` that cannot take the focus, a `$localize` text without German among the loaded translations or with other placeholders, a page load or anything else jsdom does not implement, and an axe rule that errored ([Q-UI-2242](../spec/api-and-ui.md#q-ui-2242--a-unit-test-fails-on-angulars-warnings-of-a-fault-kept-in-one-guard)). On jsdom `test-setup.ts` gives a rendered element one empty box and a canvas a 2D context, so a dialog's initial focus is set and axe's `label-content-name-mismatch` judges, as in a browser; a spec that opens a dialog finds its first field focused. A test in German loads the whole translation file with `loadTranslations(germanTranslations())` of [testing/german.ts](../../web/src/app/testing/german.ts), never units it picked or read itself. In a real browser for the layout of the overlays: the `*.states.spec.ts` run in Vitest's browser mode in headless Chromium against the same fakes (`make ui-states`, [Dialog states](#dialog-states)); `make web-test` leaves them out (the target `test` excludes them) |
| Contract | Partly: the clients are typed against `schema.d.ts` and compile with it, and so are the answers the renders' walks give in the browser (`answer<'Name'>`, `amend<'Name'>` and `problem` of [renders/answer.ts](../../web/e2e/renders/answer.ts), type-checked by `make web-lint`, [Q-ARCH-1108](../spec/architecture.md#q-arch-1108--a-renders-answer-is-type-checked-against-the-apis-schemas)). The component tier's fakes are not checked against the document |
| Accessibility | Two tiers. On jsdom: `axe-core` (pinned in the lockfile) through `src/app/testing/axe.ts`; `app.routes.spec.ts` renders every routed screen and fails on a serious or critical violation (Q-UI-11). axe cannot compute colours on jsdom, so [palette.spec.ts](../../web/src/styles/palette.spec.ts) computes the contrast of the accent, link, container and status pairs from the stylesheets (4.5:1 for text, 3:1 for marks, both schemes). In the browser: `@axe-core/playwright` on every screen a journey visits (`expectAccessible` in [web/e2e/support.ts](../../web/e2e/support.ts)), with `color-contrast` and the document-level rules, in English with the light theme and in German with the dark theme (Q-UI-66). Focus order across a real navigation, reflow at 320 CSS px and the manual pass of R-UI-044 are not automated |
| End-to-end, security | In place: the Playwright journeys in [web/e2e](../../web/e2e) against the chart-installed build in the `scatter` profile, run by `TestE1_11Journeys` ([e2e.md](e2e.md#browser-journeys)). Every page is watched for `securitypolicyviolation`; one fails the test. Chromium only (Firefox and WebKit are not run), and the README XSS corpus is not part of the journeys |
| Internationalization | In place as the production build itself; verified by removing one German unit, which fails the build |

Go side: [webui_test.go](../../internal/webui/webui_test.go) covers nonces, headers, deep links,
caching, 404s, locale redirects, placeholder mode and start-up validation; [shared_test.go](../../internal/webui/shared_test.go)
the hashed pattern and the shared asset store; [notices_test.go](../../internal/webui/notices_test.go) the notices of the bundled
software. Subtest names carry the
requirement ID (`R-ARCH-004`, `R-UI-001`, ...) for the coverage generator.

## Cross-cutting mechanisms

**HTTP layer** ([core/http/interceptors.ts](../../web/src/app/core/http/interceptors.ts)). Interceptors apply to
`/api/v1/` and `/auth/` only. Outermost first:

| Interceptor | Does |
|---|---|
| `problemInterceptor` | Maps a failed answer to `ApiError` (`status`, `problem`, `requestId`, `retryAfterSeconds`, `afterRetry`, and `answer`: the call, the time, the headers, a non-problem body, the failures in a row; `apiErrorOf` of [failure.ts](../../web/src/app/core/http/failure.ts), R-UI-216). A 401 `session_expired` or `unauthenticated` during use (`ApiError.signedOut`) ends the session (`SessionStore.ended`, dialog "Your session has ended", [above](#errors-in-screens-r-ui-216)); a 401 of another code ends nothing; the probes `whoami` and `login-options` are exempt, and the session store reads the `code` of `whoami`'s 401 itself. 401 `reauthentication_required` sets `reauthRequired`. 403 drops the cached permission decisions |
| `resilienceInterceptor` | The one automatic retry of R-UI-042 (rules in Q-UI-12) |
| `conventionsInterceptor` | `Accept`, `Quader-Authz-Min-Epoch` from `AuthzEpoch`, `Idempotency-Key` from the request context; `Quader-Background: true` on a `GET` or `HEAD` while nobody has used the tab for 60 s (`PersonActivity` of [person-activity.ts](../../web/src/app/core/person-activity.ts)), so no poll keeps a session alive (R-AUTH-010); stores `Quader-Authz-Epoch` of an answer |

CSRF is not an interceptor of ours: `withXsrfConfiguration` makes Angular send `X-CSRF-Token` from the cookie
`__Host-qdr_csrf` on unsafe same-origin requests (R-AUTH-012).

**ApiClient** ([api/client.ts](../../web/src/app/api/client.ts)). `get(path)` is typed from the generated document, `getJson<T>(url)`
for endpoints it lacks. `page<T>(url, filters)` returns a `PageFetcher` for `collectAll` (walk to the last page) and `PagedList`
("Load more"). A page may be short or empty while its cursor is set (R-API-010; the list by content of an image's versions stops at its
read budget, Q-API-432): `collectAll` reads while a cursor is set, and `PagedList.loadMore` reads on until its page is whole or the
list ends, each request asking only for the rows still missing, at most `READ_ON_REQUESTS` (8) requests, and adds the rows once. `PagedList` and `PagedResource` take the list's key, the one its template tracks: a row whose sort key changed between two pages comes again (R-API-010), and `mergePage` puts it in its first place with its later values rather than a second time; `appendPage` does the same for a list kept in a signal of its own. `post(url, body, { idempotencyKey })` with `newIdempotencyKey()` generated when the form opens. `put` and `patch` take the
loaded `ETag` as a required argument; there is no wildcard. Answers carry `body`, `etag`, `location`. Reads for lists may also use `httpResource`
on the same URLs; the interceptors apply to it as well.

**Errors in screens.** `<quader-error-notice [error]="apiError" (retry)="...">` renders the sentence of the failure, the facts of its
answer and its folded part ([Errors in screens](#errors-in-screens-r-ui-216)). `ApiError.fieldErrors` maps
`errors[].pointer` to form controls. A 412 goes to `ConflictResolver.resolve({ mine, theirs })` (reload, overwrite, copy). `Notifier`
feeds the two live regions of `<quader-notices>`, drawn as the reference's toast at the window's bottom right
([Q-UI-1063](../spec/api-and-ui.md#q-ui-1063--feedback-outside-forms-is-the-references-toast-at-the-bottom-right-one-confirmation-at-a-time)): `status` is polite, `alert` is immediate; a new confirmation replaces the one still shown, an action or an error keeps its toast until it is closed, and a confirmation's 8 seconds stop while the pointer or the focus is on it. A caller with a confirmation and warnings sends them as one status (`withWarnings` of `upstream-actions.ts`), since a second status would replace the first.

**Session.** `SessionStore` holds `whoami`, `authz/me`, the 60-second check cache (`check()` batches 100 per call), the `ended` and
`reauthRequired` flags. `signOut()` posts `/auth/logout`, goes to the returned `redirectTo` or `/logged-out`, and tells other tabs over a
`BroadcastChannel`. `authGuard` loads the session and sends an unauthenticated caller to `/login?returnTo=<route>` unless
`login-options` reports `publicContent`. A `whoami` that answers `session_expired` is the state `ended`: the browser sent the
cookie of a session that has ended, and that answer left it (Q-AUTH-410); the guard sends it to
`/login?returnTo=<route>&ended=1` with or without public content (Q-UI-710). "Continue without signing in" calls
`goOnWithoutSession()`, and the next load asks `whoami?forgetEnded=true`, whose answer clears the cookie and makes `anonymous`, or
finds a sign-in another tab completed meanwhile. After the dialog of an end during use the next load asks the same (Q-UI-713). The sign-in screen
shows the fixed notice for `ended=1`, takes the parameter out of the address, and, with public content, waives `autoRedirect`
(Q-UI-711, Q-UI-712). `safeReturnTo` keeps only server-relative paths. The sign-in screen builds
`return_to=<base path><route>` from the path of the resolved `document.baseURI` (R-AUTH-009): `/ui/en/…` and `/ui/de/…` in the
builds per locale, `/ui/…` on the dev server (UI-A-49); it appends `purpose=reauth` for a re-authentication.
`has(capability)` asks for a capability; `hasRole(role)` asks for a system role of `authz/me` and is for the operations the server checks as a role, not as a capability (creating and rotating the token of a service account needs the administrator role). A control follows what the handler checks (R-UI-005): never a capability that merely sounds related.

**Secrets** never enter these services (R-UI-043): token values live in component signals only. `core/storage.ts` is for non-secret
convenience data and answers as if empty when the browser blocks storage.

## Live views (R-UI-213)

Nobody reloads a page to see what the server changed ([R-UI-213](../spec/api-and-ui.md#r-ui-213--no-view-needs-a-reload),
[Q-UI-1075](../spec/api-and-ui.md#q-ui-1075--a-view-is-live-by-one-shared-poll-that-reads-in-place-and-only-while-it-is-seen)). A view
whose state a client, a scanner, a job or another replica changes declares itself live in its constructor:

```ts
live({
  reload: () => this.list.refresh(),                                  // reads again in place; throws on failure
  every: () => (this.downloading() ? LIVE_FAST_MS : LIVE_IDLE_MS),     // a signal-read interval; null = no reads
  when: () => !this.refresh.paused(),                                  // optional: a pause, a tab that is not open
});
```

| Piece | File | Does |
|---|---|---|
| `live(options)` | [core/live-refresh.ts](../../web/src/app/core/live-refresh.ts) | Reads every `every()` ms while the window is seen ([page-visibility.ts](../../web/src/app/core/page-visibility.ts)) and `when()` holds; at once when the window is seen again or `when()` turns true; doubles the wait after each failed read up to `LIVE_MAX_BACKOFF_MS` (5 min); never two reads at once; ends with the view. The first read stays the view's own. Returns `now()` (read at once after the person's own act) and `failures` |
| `LIVE_FAST_MS`, `LIVE_SLOW_MS`, `LIVE_IDLE_MS` | the same | 3 s while something on the view runs; 30 s for a list clients change; 60 s for a page or a summary |
| `PagedResource.refresh(next?)` | [shared/paged-resource.ts](../../web/src/app/shared/paged-resource.ts) | Reads the pages shown again from the first, reading on past a short page for the rows its page misses (at most `READ_ON_REQUESTS` requests a page), and swaps the rows at once; **Load more** continues after them (`PagedList.resumed`); a failure keeps rows and error as they are and throws; dropped when `start`, `more`, `replace` or `remove` ran meanwhile. `next` is the same query asked anew (the audit log's range moved to now) |
| `refreshResource(ref, read)` | [core/live-refresh.ts](../../web/src/app/core/live-refresh.ts) | Reads a `resource()`'s value again and `set`s it: no loading state, the value stays on a failure (thrown), an answer is dropped when the resource changed meanwhile |

What keeps a read invisible, checked for every live view:

- **Rows tracked by their key** (`@for (… ; track row.id)`), never by `$index` or the object: the row's element, its open menu and the
  focus inside it survive the swap. Expanded rows live in a `Set` of keys.
- **A child that takes the row as an input keys on its ID.** A new row object is no new item: `computed(() => this.pkg().id)` for the
  child's own reads, and a stamp of what the row says changed (`versionCount`, `latestVersion`, `updatedAt`, the grade) to read the
  child again only then ([repository-item-versions.ts](../../web/src/app/views/repositories/repository-item-versions.ts),
  [version-signatures.ts](../../web/src/app/views/packages/version-signatures.ts),
  [version-findings.ts](../../web/src/app/views/vulnerabilities/version-findings.ts)).
- **A resource's parameters that derive from a value read again compare by value**: `computed(…, { equal })` around the
  parameters, or the resource loads again (a README, an Ansible documentation tree) at every read
  ([package-version.ts](../../web/src/app/features/packages/package-version.ts), [package-detail.ts](../../web/src/app/features/packages/package-detail.ts)).
  The same for an `effect` that resets a choice when "the version" changes ([client-command.ts](../../web/src/app/views/packages/client-command.ts), its expander).
- **Nothing the person typed is written by a read**: a field's draft is its own signal, set only when the address changes.
- **No live region announces a read.** A component with one keeps its own limit (`JobProgress`).
- **A cheap question first** where the full read is expensive: a package's page reads its summary and reads its versions only when the
  summary changed; the ClamAV databases read the list of databases and the versions only when it changed.
- **Forms and editors are not live**: a concurrent change meets the conflict dialog on save.

The views that are live, their intervals and what each costs are the table of R-UI-213. A view's polling of its own (`setInterval`,
a `setTimeout` chain) is not added any more; the top bar's Downloads (R-UI-210, R-UI-211) and `JobProgress` keep theirs, and each of
them reads [page-visibility.ts](../../web/src/app/core/page-visibility.ts) as `live()` does: no read while the window is hidden, one at
once when it is seen again. The tab Downloads moved onto `live()` (Q-UI-1102: 5 s while something waits or runs, 30 s otherwise; its
reads are quiet, `load(…, quiet)`), and the strip's label reads the queue's counts itself on the other tabs (Q-UI-1103,
`RepositoryTabs`). Tests use fake timers (`vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })`) and a fake whose
pages read the data at call time (as `FakePackagesApi.list` and `versions` do), so a read again sees what changed.


### A window on an older build (Q-UI-1370, R-UI-213)

A screen's script is loaded when the screen is first opened, and its name changes with every build. A window that was loaded from an
earlier build asks for names the server may no longer hold: the dev server after a rebuild whose reload the window missed, an
installation whose store of earlier releases' files has no copy. The router's handler of a failed navigation,
`loadGoneScreen` of [gone-script.ts](../../web/src/app/core/gone-script.ts), loads the link's address from the server then, so the click
arrives on the build that is served; every other failed navigation (a guard or a screen that throws) is an alert notice with the error's
text. A lazy route needs nothing for it. A window that was just loaded and misses a script says so and does not load again.

A window also takes a new build whose scripts the server still holds, at its next navigation:

| Step | Where |
|---|---|
| The server names its build: 16 hex characters of the SHA-256 over every file of the embedded web build, read once at start (some 15 ms for 6.7 MiB), empty for a binary without one | `webui.BuildOf` of [build.go](../../internal/webui/build.go), `uiBuild` of [wire_ui_assets.go](../../internal/app/wire_ui_assets.go) |
| Every document carries it: `<meta name="quader-build">` at the head's slot `<!--QUADER_HEAD-->` | `Options.Build` of [webui.go](../../internal/webui/webui.go), [index.html](../../web/src/index.html) |
| Every answer under `/api/v1/` carries it: `Quader-Build` | `apiHeaders` of [ratelimit.go](../../internal/api/v1/ratelimit.go) |
| The window keeps the build the last answer named, a refusal's too | `ServedBuild` of [served-build.ts](../../web/src/app/core/served-build.ts), `conventionsInterceptor` |
| A navigation to another path fails with `ServedBuildChanged` while the two differ; `loadGoneScreen` loads its address from the server | `followServedBuild`, a `canMatch` on every top-level route (`withServedBuild` in [app.config.ts](../../web/src/app/app.config.ts)) |

Nothing happens without a navigation, nor for one that changes only the query or the fragment (a tab, a filter typed into the address),
nor at the window's first navigation. A page without the meta (the dev server's) compares nothing. During a rolling upgrade the last
answer decides: a navigation after an answer of the other release loads from the server, which may serve either release, so a reader may
load once per navigation until the rollout ends; no load happens by itself, so there is no loop. The Bastion's interface reads below
`/ui/data/v1/` and compares nothing. A screen that stays open keeps its build (R-UI-213).

## Shell, design tokens and the list components

Decision [Q-UI-68](../spec/api-and-ui.md#q-ui-68--layout-of-the-application-shell-and-the-list-screens); requirements
[R-UI-002](../spec/api-and-ui.md), [R-UI-005](../spec/api-and-ui.md), [R-UI-044](../spec/api-and-ui.md).

### The shell

| Piece | Where | What it does |
|---|---|---|
| Top bar | [app.html](../../web/src/app/app.html), `header.topbar` | A grid of three columns ([Q-UI-127](../spec/api-and-ui.md#q-ui-127--the-admin-area-has-a-sidebar-of-its-own-behind-an-admin-button-and-the-shell-takes-the-references-frame)): "Open navigation" (only while the sidebar is collapsed or the drawer closed) and the mark with the name ([shared/brand/quader-mark.ts](../../web/src/app/shared/brand/quader-mark.ts), drawn inline from the generated geometry so it follows the theme, 32 px high; below 360 px the name is visually hidden and stays the link's accessible name); the search field in the middle, up to 40 rem (`<quader-search-field>`, [The search](#the-search); every signed-in caller and the anonymous UI, R-UI-095); then `.topbar-actions`: the **Admin** button (a link to `/admin` as `btn-default` at full height, shown when `Navigation.hasAdminArea()`: the admin side bar has an entry for the caller, Q-UI-621; inside the admin area only `aria-current` changes, the look stays), the **Documentation** link (`btn-tertiary` with icon and text; below 768 CSS px both labels, `.topbar-label`, are visually hidden and stay the accessible names; target from `helpFor(url)` of [core/help-topics.ts](../../web/src/app/core/help-topics.ts), opened in a new tab with the `open_in_new` sign, Q-UI-1672), the light and dark toggle (`.scheme-toggle`: `PreferencesStore.toggleScheme` switches the current view and stores nothing; its icon and its name say where it switches to; the saved mode is on Preferences, R-UI-002, R-UI-029) and the user button: a round `.avatar` (the user's generated robot, `<quader-avatar>`, R-UI-002), the name (`.user-name`) in its accessible name and on top of its menu (Settings, the user settings of R-UI-029; Guides, Language with its submenu, Sign out). The menus are `@angular/cdk/menu`; their items are buttons, because a CDK menu item handles Enter itself and a link would not navigate. The CDK opens a submenu on hover and toggles it on click, so the Language item carries `quaderOpenSubmenuOnClick` ([shared/ui/open-submenu-on-click.ts](../../web/src/app/shared/ui/open-submenu-on-click.ts)): a click opens the submenu and never closes it (Q-UI-148). |
| Navigation model | [core/navigation.ts](../../web/src/app/core/navigation.ts) | Three sidebars ([Q-UI-129](../spec/api-and-ui.md#q-ui-129--the-project-is-the-context-of-the-content-chosen-from-your-projects)): `NAV_AREAS` holds the fixed ones. An area is a list of titled blocks (`NavSection`: `id`, the context title `label`, `entries`; R-UI-168, [Q-UI-663](../spec/api-and-ui.md#q-ui-663--a-side-bar-is-a-list-of-titled-blocks)): `home` has the blocks `your-work` ("Your work": Projects, Repositories (of every project, Q-UI-1040), Guides; the shell ends it with the group **Recently opened**, R-UI-167) and `security-audit` ("Security audit": the plain entry **Security dashboard** for `content:metadata-read`, R-UI-158), `admin` the one block "Admin area"; the entries of a block are items and folding groups; `areaEntries` and `areaItems` flatten an area for its readers (the search's places). An item has `route`, `label`, `icon` (a ligature of the icon font, decoration only) and the `capability` that shows it. The project's sidebar is built for a key by `projectEntries(key, session)`: repositories, packages, vulnerabilities, the group **Access** (members; permission policies, service accounts and CI identity for the holder of `policies:read`, `identities:read`, `ci:read` or the Owner of the project) and settings. `Navigation.areas()` drops entries the caller lacks, groups left empty, blocks left empty with their titles and an area left empty, so the admin area is there when the caller may use one of its entries (`hasAdminArea`, Q-UI-621; an Owner without a capability has none, the project's administration is inside the project); `Navigation.areaOf(url)` says which sidebar a route belongs to (`/admin…`, `/projects/<key>…`, else home), `area(id)` gives its blocks, `projectArea` the project's one block, titled by the project switcher. The shell ([app.html](../../web/src/app/app.html)) renders each block as a `role="group"` named by its `<p class="context-title" id="nav-<id>">` inside the navigation |
| Project context | [core/project-context.ts](../../web/src/app/core/project-context.ts) | `ProjectContext`: `key()` is the project of the URL (`/projects/<key>…`), read at `RoutesRecognized` so a screen's constructor already sees the new project, and reset by a cancelled or failed navigation; `projects()` are the projects of `GET /api/v1/projects` (read once, `refresh()` after a create, a change or a delete, `ready()` for the start guard); `recent()` are the five last visited keys of the search's store ([core/frequent-places.ts](../../web/src/app/core/frequent-places.ts), ordered by the last visit), and a project's screen records its visit there. `homeGuard` ([core/auth-guard.ts](../../web/src/app/core/auth-guard.ts)) sends `/` to the only project of the caller, else to `/projects`. [core/project-links.ts](../../web/src/app/core/project-links.ts) builds the links to a repository and its files from a qualified name |
| Search field | [features/search/search-field.ts](../../web/src/app/features/search/search-field.ts), `.html`; styles in [_search.scss](../../web/src/styles/_search.scss) | See [The search](#the-search) |
| Project switcher | [features/projects/project-switcher.ts](../../web/src/app/features/projects/project-switcher.ts) | On top of the project sidebar, instead of the area title: a button with the project's mark (its initial, decoration) and name, and a panel with a search field, the recently visited projects and the matches (at most 20). A disclosure, not a menu, because the panel holds a text field: `aria-expanded`, `aria-controls`, the field takes the focus once the panel is drawn (`afterNextRender`; a microtask ran before the render and left the focus, and the lit project mark, on the button, [Q-UI-2568](../spec/api-and-ui.md#q-ui-2568--the-project-switchers-field-takes-the-focus-once-its-panel-is-drawn)), Escape closes it and returns the focus to the button, a click outside closes it, a choice is a link to `/projects/<key>` (which answers with the packages). Styles in `_shell.scss` (`.project-switcher`, `.switcher-*`) |
| Sidebar | `aside.sidebar` | The area of the current route, block by block: each block a `.nav-section` (`role="group"`) with its `.context-title` and list inside the navigation, a further block 12 px under the one before (a project's one block under the switcher, which stands above the navigation); in the home area the block **Your work** ends with the group **Recently opened** (`.recent-link`: the project's small mark and the key, cut with an ellipsis, the full name as `title` and accessible name; R-UI-167), shown while `RecentRepositories.entries()` holds one. Entries as pills (the current page `aria-current="page"` with a tinted fill, an accent bar and bold text), group headings as buttons with `aria-expanded`. Pinned from 1024 CSS px (`Layout.pinned`); "Collapse sidebar" at its foot removes it and "Open navigation" in the top bar brings it back. Below that width it is a drawer (`.drawer`) over the content: rendered only while open, `cdkTrapFocus`, closed by Escape (a host listener of `App`), the backdrop button "Close navigation" or a link |
| Persisted state | [core/nav-state.ts](../../web/src/app/core/nav-state.ts) | Collapsed or not, the folded group ids (`closed`) and the ids of groups that start folded and were opened (`opened`; `isOpen(id, false)` for **Recently opened**), in `localStorage` through `BrowserStorage` under `quader.nav.<principal name>`; blocked storage means the state lasts for the tab. Non-secret (R-UI-043) |
| Content panel | `.panel` | The page's fill with a hairline and a rounded corner (`--quader-panel-radius`) where it meets the frame; the banner, the breadcrumb bar (`--quader-breadcrumb-height`, 40 px with its hairline, Q-UI-128) and `main`, which scrolls. A bare screen (`data.bare`, Q-UI-125) has the panel without border |
| Breadcrumbs | [core/breadcrumbs.ts](../../web/src/app/core/breadcrumbs.ts) | `collect()` walks the activated route snapshot: a path route with `data.crumbParam` (the `:project` of `/projects/:project`) adds one step with the parameter's value, or with the route's resolved `crumbLabel` where it has one (the format's display name of `/guides/:format`, `formatDisplayName` in [guides.routes.ts](../../web/src/app/features/guides/guides.routes.ts), Q-UI-553), that links to the route itself, which redirects to the packages, so no step links to a route that does not exist (`breadcrumbs.spec.ts` navigates every step); `data.crumbs` of a route (`{ label, link }`, used for the area names and for lazy wrapper routes, see `wrapper()` in [app.routes.ts](../../web/src/app/app.routes.ts)), a string `title`, a `:param` segment (shows the value), and a matcher route without `crumbParam` (a repository's folders and files) adds no step; a deepest route with `data.belowTrail` keeps the last step a link (`belowTrail`), because its page lies below it. A trail of one step is dropped. A new area adds `data: wrapper(<title>)` to its `loadChildren` route, otherwise its detail screens lose the link to the list |
| Styles | [styles/_shell.scss](../../web/src/styles/_shell.scss) | Global and scoped under `quader-root`, because the root component's own stylesheet is held to the component style budget of `angular.json` |

### Design tokens

[styles/_tokens.scss](../../web/src/styles/_tokens.scss) holds the custom properties; components use them and no literal colour or length. There is no
other source of tokens: Angular Material and its `--mat-sys-*` properties are gone (Q-UI-126).

| Group | Properties | Notes |
|---|---|---|
| Spacing | `--quader-space-1` to `-8` | 4, 8, 12, 16, 20, 24, 32 px |
| Type | `--quader-font-sans`, `--quader-font-features`, `--quader-font-mono`, `--quader-text-size`, `--quader-text-line`, `--quader-text-muted-size`, `--quader-heading-1` to `-3`, `--quader-heading-weight`, `--quader-heading-tracking`, `--quader-type-title-large`, `-title-medium`, `-title-small`, `-headline-small`, `-label-large`, `-label-medium`, `-label-small`, `-body-small` (font shorthands: weight, size, line height, family) | The reference's type (Q-UI-128): Inter with `cv05` (its lower-case l), loaded from `@fontsource-variable/inter` in `angular.json`; 14 px on 21 px, small text 12 px, headings 600 in fluid sizes; the body and `h1` set in `main.scss`. `--quader-font-mono` is the system's monospace face, given once to `code`, `kbd`, `pre` and `samp` in `main.scss`; another element in that face names the token, and `check-rules.mjs` refuses a monospace face written by hand ([Q-UI-1211](../spec/api-and-ui.md#q-ui-1211--every-monospace-text-takes-the-tokens-face-set-once-on-code-kbd-pre-and-samp)) |
| Shape and elevation | `--quader-radius-s` (4 px), `-m` (6 px), `-l` (8 px), `-xl` (12 px), `--quader-pill-radius` (6 px), `--quader-pill-outline` (1 px), `--quader-elevation-1`, `-2` | The forms both themes share (R-UI-293, [design-language.md](design-language.md#themes)): controls, segments and menus 6 px, cards 8 px, panels and dialogs 12 px; a pill (badge, chip, counter, the footer) 6 px inside a 1 px outline. Flat: a surface is told apart by its fill; the first shadow is faint in the light scheme and none in the dark one. `--quader-radius-full` is what is round by meaning (an avatar, a switch, a dot), never a pill |
| Page palette | `--quader-surface`, `--quader-on-surface`, `--quader-surface-variant`, `--quader-surface-container`, `--quader-dialog-bg`, `--quader-feedback-strong-bg`, `-fg`, `-link` (the toast's and the tooltip's, Q-UI-1063, Q-UI-1065), `--quader-error`, `-error-container`, `-on-error-container`, `--quader-banner-bg`, `-banner-fg` | The reference's page colours as `light-dark()` pairs; the error and banner pairs keep the values the generated Material palette gave the screens |
| Content | `--quader-border`, `--quader-border-strong`, `--quader-text-muted`, `--quader-heading`, `--quader-accent`, `--quader-link`, `--quader-accent-container`, `--quader-surface-raised`, `--quader-card-bg`, `--quader-table-head-bg`, `--quader-row-hover`, `--quader-focus-ring` | The accent is the reference's blue (Q-UI-128), as text and focus ring one step deeper than the confirm fill: one colour for active and primary states, never for a status. `--quader-link` is the text of a link (`#2f5ca0`, `#9dc7f1`); `--quader-card-bg` the strong fill around a card's content |
| Status | `--quader-status-ok`, `-warn`, `-bad` | Always with an icon and a text. Green is `--quader-status-ok` alone, so it always means a positive status ([palette.spec.ts](../../web/src/styles/palette.spec.ts) checks that no other token is green) |
| Navigation | `--quader-nav-bg` (and `-bg-deep`, `-bg-nested`, the same fill), `-fg`, `-fg-muted`, `-hover`, `-active`, `-active-fg`, `-accent`, `-border`, `--quader-section-label-color`, `-size` (11 px), `-case` (upper case), `-tracking` (0.06 em) of a block's title (R-UI-168), `--quader-nav-width` (240 px), `--quader-topbar-height` (48 px), `--quader-breadcrumb-height` (40 px), `--quader-panel-radius` (12 px), `--quader-panel-gap` (8 px) | The frame of Q-UI-127 in the reference's colours (Q-UI-128), Cold's: `#ececef` / `#28272d`; the current entry tinted in the blue with its text `#0a335c` / `#cae0f7`, which is also Cold's colour of a block's title ([design-language.md](design-language.md#the-two-schemes)) |
| Search field | `--quader-search-bg`, `-fg`, `-muted`, `-border`, `-radius` | The top bar's field on the frame, 10 px round: white (light) or a white veil at 8 % (dark), its outline 3.1:1 against the frame (the reference's hairline is 1.7:1) |
| Controls and menus | `--quader-control-*`, `--quader-accent-fill`, `-hover`, `--quader-on-accent`, `--quader-btn-default-*`, `--quader-btn-selected-*` (the chosen segment, its 1 px outline in both schemes), `--quader-btn-tertiary-bg-hover`, `--quader-danger-fill`, `--quader-on-danger`, `--quader-menu-bg`, `-border`, `-hover`, `--quader-badge-*` with the outlines `--quader-badge-*-border` and `--quader-pill-border` | The controls of [_controls.scss](../../web/src/styles/_controls.scss) and the CDK menus in the reference's colours ([design-language.md](design-language.md#controls)) |
| Mark | `--quader-mark-stone`, `--quader-mark-accent`, `--quader-spinner-stone` | The inline mark's stones (and the lockup's wordmark) and its one coloured stone, `#28272d` / `#ececef` and `#b4690e` / `#e9a13b` ([design-language.md](design-language.md#logo)); the spinner's stones at rest, `#c9c8cd` / `#5c5b62`, its lit stone the mark's sandstone (R-UI-217, Q-UI-1229) |

Two axes ([Q-UI-2421](../spec/api-and-ui.md#q-ui-2421--the-mode-is-the-scheme-the-colours-are-the-theme)). The scheme (the UI's **Mode**) is `color-scheme: light dark`, and `data-scheme` on the root element for an explicit choice ([R-API-021](../spec/api-and-ui.md#r-api-021--current-caller-and-ui-preferences)); `PreferencesStore` sets it. The theme, Cold or Warm, is `data-theme` on the root element ([R-UI-293](../spec/api-and-ui.md#r-ui-293--two-themes-cold-and-warm-are-colours-only-and-every-reader-picks-theirs)): the server writes it into `index.html` before the first paint (`ThemeSlot` of [webui.go](../../internal/webui/webui.go), the reader's own theme else the installation's), and [theme-store.ts](../../web/src/app/core/theme-store.ts) keeps it until it knows the reader's choice, then follows the choice and the installation's theme (read with the banner). Cold's colours and every form are `_tokens.scss`; Warm's colours stand over them in `_theme-warm.scss`, which sets nothing else ([palette.spec.ts](../../web/src/styles/palette.spec.ts)). The values, measured and adjusted for WCAG, are in [design-language.md](design-language.md).

### Controls

The screens use no component library. Buttons, fields, badges and the tab strip are the classes of
[_controls.scss](../../web/src/styles/_controls.scss) (the table is in [design-language.md](design-language.md#controls)); the
composite widgets are the CDK's and `@angular/aria`'s behaviour with Quader's styling, in four small shared pieces:

| Piece | File | What it gives | Used as |
|---|---|---|---|
| Dialog | [shared/ui/dialog.ts](../../web/src/app/shared/ui/dialog.ts), [_dialog.scss](../../web/src/styles/_dialog.scss) | `QuaderDialog.open<Component, Data, Result>(Component, { data, width, maxWidth, disableClose })` returns the CDK's `DialogRef<Result, Component>` (`close(result)`, `closed` as the observable the old `afterClosed()` was); the component injects `DIALOG_DATA` and `DialogRef`. The container is a modal `role="dialog"` with `aria-modal`, the focus trapped and returned to the opener, Escape and a backdrop click closing it unless `disableClose`; `quaderDialogTitle` names it (`aria-labelledby`), `quaderDialogClose` (optionally with a value) closes it. The default `maxWidth` is the shared width, 40 rem; a dialog that can show a failure is never narrower, so its request ID keeps its line (`npm run lint`, [dialog-width-rule.mjs](../../web/scripts/dialog-width-rule.mjs), Q-UI-2559) | `<h2 quaderDialogTitle>`, `<div class="dialog-body">`, `<div class="dialog-actions">` |
| Confirmation | [shared/confirm-dialog.ts](../../web/src/app/shared/confirm-dialog.ts) | `Confirm.ask({ title, lines, confirmLabel, typeToConfirm?, choice? })`, one confirm dialog for every destructive action | `await confirm.ask(…)` |
| Checkbox | [shared/ui/checkbox.ts](../../web/src/app/shared/ui/checkbox.ts) | A native checkbox inside its label; `checked`, `disabled`, `describedBy` (a note's id), `ariaLabel` (a box without a visible label), `(checkedChange)` with the new state | `<quader-checkbox [checked]="x()" (checkedChange)="x.set($event)">Label</quader-checkbox>` |
| Tabs | [shared/ui/tabs.ts](../../web/src/app/shared/ui/tabs.ts) | A tablist from `@angular/aria` over the `.tab-nav` look; only the selected tab's content is in the page, `<ng-template quaderTabContent>` makes it lazy (created on selection, gone when left); `selectedIndex` is a model, an index past the last tab shows the last. Tabs that are routes stay `.tab-nav` links | `<quader-tab-group [(selectedIndex)]="i"><quader-tab label="…">…</quader-tab></quader-tab-group>` |
| Tab strip | [shared/ui/tab-strip.ts](../../web/src/app/shared/ui/tab-strip.ts), `.tab-nav` and `.tab-strip-fade` of [_controls.scss](../../web/src/styles/_controls.scss) | Q-UI-1074. The attribute `quaderTabStrip` on every element of the class `tab-nav` (the web lint refuses a strip without it or without the import, `tab-strip-rule.mjs`): wider than its place, the strip scrolls without a scrollbar, a fade with a chevron stands at each edge beyond which tabs lie and pages the strip by a click, and the current and a focused tab are scrolled clear of the fades. The tabs are fitted again when a web font finishes loading. The fades are `aria-hidden` and out of the tab order, inside the strip and taking no room | `<nav quaderTabStrip class="tab-nav" aria-label="…">` with `imports: [TabStrip]`; `quader-tab-group` brings it |
| Overlay gutters | [shared/ui/overlay-gutters.ts](../../web/src/app/shared/ui/overlay-gutters.ts) | Q-UI-2192. `keepInsideGutters(strategy)` corrects the CDK's fit and push (`_getOverlayFit`, `_pushOverlayOnScreen` of 22.2.5 and 22.3.4 measure the window less its margins from 0 px), so an overlay keeps `OVERLAY_GUTTER`, 16 px, from each edge; its unit test calls the CDK's push as it is and fails once the CDK is corrected | Every connected overlay with a margin: `withViewportMargin(OVERLAY_GUTTER)` on a strategy passed through `keepInsideGutters` (the detail card), or `placePanel` of client-command-menu.ts for a `cdkConnectedOverlay` |
| Tooltip | [shared/ui/tooltip.ts](../../web/src/app/shared/ui/tooltip.ts) | Pointer and focus show a bubble, Escape, blur and leaving hide it; a bubble the keyboard's focus opened stays until the focus leaves or Escape, whatever the pointer does (R-UI-044, WCAG 1.4.13: a press of the pointer makes the focus the pointer's); the element is always described by the text through the CDK's `AriaDescriber`; an empty text is no tooltip, so a list's cell may carry one only where its value needs it (the class **System**, Q-UI-1203); `quaderTooltipPin` makes a click or a tap pin the bubble until the next, a press outside or Escape | `[quaderTooltip]="text"` on a button whose name does not already say it |
| Figure and count | [shared/ui/figure.ts](../../web/src/app/shared/ui/figure.ts) | R-UI-300. `<quader-figure [figure]>`: a number no label explains, `Figure` `{text, tip}`, its sentence the tooltip and the description; a tab stop by itself, none inside a button, a link, a tab or a tree item, whose keyboard focus shows it (`quaderTooltipControl` of the tooltip, Q-UI-2555); `[pill]` draws the count's badge; the room before it is `--quader-figure-gap`. `<quader-count [count]>`: a count beside a title, a heading or a tab's label, `Count` `{value, tip}` (Q-UI-2550), which `<quader-page-header>` (`count`, and `counts` of `NamedCount` for two or more counts with their words, Q-UI-2551), `<quader-disclosure>` and `<quader-tabs>` take. [file-size.ts](../../web/src/app/shared/file-size.ts): `fileSize` for a size beside a file's name, `fileSizeHelp`, `versionSizeHelp` for a column whose rows carry a size under their names (Q-UI-2552). `npm run lint` refuses a bare number in a pill ([bare-number-rule.mjs](../../web/scripts/bare-number-rule.mjs), Q-UI-2554) | `<quader-count [count]="{ value: n, tip: membersSentence(n) }" />` |
| Cut text | [shared/ui/cut.ts](../../web/src/app/shared/ui/cut.ts) | Q-UI-142340. `cutText({ element, text, box })`: a signal that says whether an element with the class `clamped` cuts its text, measured after each layout, at a change of its width and when a font arrives | The description of a list's row, the name in a page's title, a step of the breadcrumb ([breadcrumb-step.ts](../../web/src/app/shared/ui/breadcrumb-step.ts)) |
| Literal text | [shared/ui/literal-text.ts](../../web/src/app/shared/ui/literal-text.ts), [shared/direction-marks.ts](../../web/src/app/shared/direction-marks.ts) | [storage.md](../spec/storage.md#q-stor-80000--a-propertys-value-keeps-its-direction-marks-and-the-screens-show-them) Q-STOR-80000. A free text from elsewhere shown in the order of its characters: each bidirectional control is a small mark with its short name (`RLO`), its tooltip and accessible name saying what it is, each run between two an isolate. `partsOf`, `controlsIn` and `markedText` (`a[RLO]b`, for a choice, which draws plain text) are the pure half; the list of the twelve is the server's `internal/bidi/controls.json` | `<code translate="no"><quader-literal-text [text]="value" /></code>` |
| Help sign | [shared/ui/help.ts](../../web/src/app/shared/ui/help.ts), `.help-sign` and `.help-anchor` of [_controls.scss](../../web/src/styles/_controls.scss) | R-UI-267. The one sign for the sentence that explains a setting, a heading or a column: a button with the `info` icon, named "About {about}" (`column`: "About the column {about}"), described by its sentence, its tooltip pinned by a tap; nothing for an empty text. In running text the name before it carries `help-anchor`, so the sign stays after the name's last word | `<span class="help-anchor">Name</span><quader-help [text]="help" about="Name" />` |
| Setting row | [shared/ui/setting.ts](../../web/src/app/shared/ui/setting.ts) | R-UI-267. One row of a settings card: the name with its help sign in a 16 rem column (`--quader-setting-label`), the control beside it, the name above it below 40 rem of content; `for` makes the name the control's `<label>`, otherwise `labelId` names a control (`aria-labelledby`); `[below]` holds the lines under the control | `<quader-setting #row [label]="name" [help]="help"><quader-switch …/><p below>…</p></quader-setting>` |
| Avatar | [shared/ui/avatar.ts](../../web/src/app/shared/ui/avatar.ts), [shared/ui/robot.ts](../../web/src/app/shared/ui/robot.ts) | `<quader-avatar [seed] [imageUrl]>`: an `<img>` of the uploaded `imageUrl` when there is one, otherwise of the robot DiceBear's Bottts style draws for `seed` (the principal's ID, Q-UI-166), as a data URI (the CSP's `img-src 'self' data:`; no `innerHTML`). `robot.ts` is the only importer of `@dicebear/core` and `@dicebear/styles/bottts.json` and is loaded with a dynamic import, so the library is a lazy chunk (about 246 kB, 43 kB compressed) and not in the initial bundle; the result is memoized per seed. Decorative (`alt=""`); the host sets size and shape (`.avatar` in `_shell.scss`: 32 px round on `--quader-surface-variant`). Nothing is fetched from another host (Q-UI-167). An uploaded picture stands on the white ground of every picture (`.quader-picture`, Q-UI-2615); one that cannot be loaded gives way to the robot. [avatar.spec.ts](../../web/src/app/shared/ui/avatar.spec.ts) holds the contract |
| Principal field | [shared/ui/principal-field.ts](../../web/src/app/shared/ui/principal-field.ts) | The one field that names a user, a group or a service account (R-UI-150, Q-UI-580): a combobox with a listbox, searching from the second character after 250 ms, each match a row of avatar (or the kind's icon), name and `@username` or kind; chips for the choices. Inputs `label`, `kinds`, `multiple`, `project` (the project's lookup when set, else the admin area's suggestions with `kind=user,group,service_account`, Q-UI-581), `accounts` (`instance` or `all`), `exclude`, `readonly`, `width`, `help` (the help sign after the label), `source` (`lookup`, or `members` for a caller who may read the project's members but not call the lookup: the field asks `GET …/members?q=`, Q-UI-1731, Q-UI-43630) and `described` (what the screen knows of the chosen references, for their chips); `value` is a model of references, `picked` emits the match. The kind `ci_mapping` (`ci:<issuer>/<project>/<mapping>`) comes from the project's CI mappings (`CiApi.listMappings`); `choiceFromRef(ref, true)` reads such a reference as a mapping. `choiceFromRef` and `refOf` convert between a reference and the forms the APIs keep. The kind `project` (`project:<key>`, the project's mark, its display name and its key) is no principal: it names a project where one is chosen (a Bastion's **Allow a project**), its matches the admin area's suggestions with `kind=project`. The kind `repository` (`repository:<project>/<key>`, the format's icon and name) is one too, for a filter: its matches the search's suggestions, what the caller may read (the drawer of the tab Files, Q-UI-43610). The active match is the search field's `ActiveOption` ([shared/ui/active-option.ts](../../web/src/app/shared/ui/active-option.ts), Q-UI-700, Q-UI-701), held by the reference. [principal-field.spec.ts](../../web/src/app/shared/ui/principal-field.spec.ts) holds the contract; `choosePrincipal` in [testing/screen.ts](../../web/src/app/testing/screen.ts) and [e2e/support.ts](../../web/e2e/support.ts) drives it in a screen's spec and a journey; the list is `aria-busy` from the search's pause until its answer, which `choosePrincipal` of a spec waits for (`principalSearchAnswered`), never a time | `<quader-principal-field label="Bind to" [kinds]="['user', 'group']" [(value)]="refs" />` |
| Principal line | [shared/ui/principal-line.ts](../../web/src/app/shared/ui/principal-line.ts), [shared/ui/principal-words.ts](../../web/src/app/shared/ui/principal-words.ts) | One principal as a row names it (R-UI-150, Q-UI-1770): a person's avatar (the kind's icon otherwise), the name, the username or the kind under it; `compact` is one line at the text's size (a reservation's owners in a sentence). `principal-words.ts` holds the icon and the two lines, which the principal field's matches and chips use too | `<quader-principal-line [choice]="choiceFromRef('group:team-web')" />` |
| Picture | [shared/picture/](../../web/src/app/shared/picture), [core/avatar-store.ts](../../web/src/app/core/avatar-store.ts) | R-UI-051, R-UI-301. A user's avatar, a project's or a repository's icon: the card, the crop dialog and what they share ([below](#pictures-the-card-and-the-crop-dialog-r-ui-051-r-ui-301)). The profile uses it (`<quader-picture-card>` of [profile.html](../../web/src/app/features/profile/profile.html)); the new address goes to the `AvatarStore`, which the top bar's `<quader-avatar>` shows: the shell's effect in `app.ts` calls `refresh()` (the user record, once per signed-in principal; none for a service account or CI token) and clears it on sign-out. The administrator's removal is on [user-detail](../../web/src/app/features/users/user-detail.html) (`identities:write`, a confirmation, `removeUserAvatar`). Journey: `web/e2e/tests/15-avatar.spec.ts` |
| Menu | the CDK menu, as the user menu in [app.html](../../web/src/app/app.html) | `cdkMenuTriggerFor` with an `ng-template` holding `<div class="menu" cdkMenu>` and `class="menu-item" cdkMenuItem` buttons (`cdkMenuItemRadio` for a choice); the classes are in `_shell.scss` | the sort menu of the browser, the mirror's "more ways to run" |
| Fields | [shared/access/fields.ts](../../web/src/app/shared/access/fields.ts) | `quader-text-field` and `quader-select-field`: the label above (`labelHidden` in a table whose column and row name the field), the native control, a hint and an error as text below joined by `aria-describedby`, `aria-invalid` on an error | the identity, token, permission and CI forms |

A dialog's test opens it through `QuaderDialog` (or the screen's own action) and queries `[role="dialog"]`, its
`.dialog-actions button`s and its title; [dialog.spec.ts](../../web/src/app/shared/ui/dialog.spec.ts) holds the contract.

### The data table

[shared/ui/data-table.ts](../../web/src/app/shared/ui/data-table.ts), `<quader-data-table>`. It owns the frame; the rows stay in the screen.
Its look is the reference's table (Q-UI-128, `_list-screens.scss`): no border around it, 16 px in every cell (12 px each side in a package's table of versions, in every list of packages and in the search's files, Q-UI-1702, Q-UI-1764), the
head in the heading colour at weight 600 between two hairlines, scrolling with the page (R-UI-215, Q-UI-1110), a hairline under every row. It also owns the layout of every
list (Q-UI-308): a column's `width` is its least width, carried by the header cell and capped at the column's widest value
(`capLeast`, R-UI-173; not beside a column that prefers the room, not in a column of times, not in a table that stacks at its declared widths); a column that `prefer`s takes every pixel the
others leave at their natural widths, measured with the stacking (`measure` sets its size in pixels; the others with a `width` keep
it, Q-UI-330, Q-UI-1660); the table's room (`.table-scroll`) never scrolls and keeps no room for a
scrollbar, so the table ends where the lines above it end (Q-UI-427); every cell is aligned to the top with a control centred on the first line (a control stands at the line's top, its margins the line's height); where its columns at their least widths do not fit its room the rows stack (`measure` sets the class `stacked`, measured again when the list's width (a ruler of no height) or its rows change, and when a web font finishes loading, the icons' font of a header among them, whose late load left a column too wide; `[stack]="false"` keeps the table; Q-UI-680; the measurement keeps the closed details of the rows hidden, `asTable` and `standAs`, so nothing moves after it, Q-UI-2545, `data-table.states.spec.ts`), the stacked rows cards side by side in a grid of the body (`repeat(auto-fill, minmax(min(100%, var(--quader-card-least, 20rem)), 1fr))`, the least width set by the input `leastCard`, `20rem` or `28rem`, Q-UI-2310, Q-UI-2311, Q-UI-43620), each the name with its check box and menu on its first line and a field a line under it, the column of names at most two fifths of a card (`cardWidth` reads the grid's resolved column), a card one unit for hover and for a focus seen in it (its `tr` takes the fill and the accent frame, its cells none, Q-UI-2272, Q-UI-2312), a row of one cell across (an expansion, a group's head) the grid's whole line and a closed expansion none (Q-UI-2313), and the head shows only the headers with `aria-sort`, as a row of sort buttons (Q-UI-391), and those with help, their name and sign once above the cards (`th.explains`, Q-UI-2560); the table, its row groups, rows and cells carry their `role` explicitly, set on the projected rows by the labelling pass (Q-UI-2314); `[stackedElsewhere]="true"` is for a screen that shows the stacked rows in a form of its own beside the table: the table keeps its rows only to measure, hides its frame while `stacked` and is measured with the class off, and the screen's stylesheet shows its form by that class (the upstream registries' cards, Q-UI-2271); and after every change of the body the table labels each cell with its column
(`data-label`, unless `stackLabel: false`) and marks a cell without a value (`data-empty`). An empty list shows
`<quader-empty-state>` with the content marked `emptyAction`. **A pair of columns** (`pair: 'split'` on two columns, `pair: 'joined'` on the
one after them that shows both; [Q-UI-1708](../spec/api-and-ui.md#q-ui-1708--a-list-shows-vulnerabilities-and-malware-scan-apart-where-it-has-the-room-and-joined-where-it-has-not-each-line-naming-its-subject)):
before it stacks, `measure` shows the two apart where the table fits with them at their natural widths and every other column at its
least (`splitNeed`), else joined (the host's class `pair-joined`); the rows carry a cell for each of the three, the table marks each with
its form (`data-pair`) and the stylesheet hides the form not shown. A group (R-UI-277) measures both forms of each table and switches
them together (`pairForm` of [table-group.ts](../../web/src/app/shared/ui/table-group.ts)). A cell across its row (`<td data-row-span>`,
the versions opened under a package's row) gets the span of the columns shown from the table; a screen binds no `colspan` for it.

A rule that asks what an element contains (`:has()`) names the element, and never the page's root. Without a name the browser asks every
element of the page again each time a table is measured: ten Bastions at 390 px then cost 3.2 s of style work, and 0.12 s with the names
([Q-UI-125575](../spec/api-and-ui.md#q-ui-125575--a-shared-style-rule-asks-a-named-part-of-the-page-what-it-holds)). So the table says by
classes what a section after it needs to know: `with-more` on itself, and `ends-stacked` on the element it ends (`markEnd`).

```html
<quader-data-table
  [caption]="caption"            <!-- accessible name, rendered as a visually hidden <caption> -->
  [columns]="columns"            <!-- TableColumn[]: id, label, help?, sortable?, numeric?, hideLabel?, wrap?, pair? -->
  [sort]="sort()"                <!-- TableSort | null: { column, direction: 'asc' | 'desc' } -->
  (sortChange)="sortBy($event)"
  [loaded]="list.loaded()" [loading]="list.loading()" [error]="list.error()"
  [empty]="list.items().length === 0" emptyText="No user matches."
  [hasMore]="list.hasMore()" (more)="list.more()" (retry)="list.reload()"
>
  @for (u of list.items(); track u.id) {
    <tr><th scope="row"><a [routerLink]="...">{{ u.username }}</a></th><td>...</td></tr>
  }
</quader-data-table>
```

- **Sorting is a request.** `sortChange` carries the column and direction; the screen restarts its list with `sort: sortValue(sort)` or sorts a complete list itself (endpoints). Its columns are `SortableColumn<SortKey<UserSort>>[]`, typed by the sort of its list, and `tableSortOf` reads a `sort` back: a sortable column whose `id` is no key of the list does not compile, and the lint rule refuses the ways around it ([Q-UI-2611](../spec/api-and-ui.md#q-ui-2611--a-column-that-sorts-by-what-its-list-does-not-take-does-not-compile)). The `<th>` gets `aria-sort`; the header is a `<button>` that toggles ascending and descending. Its label may wrap inside the button in every list (`th.wrap-label`, Q-UI-1666): the last word and the arrow are one piece, and the help sign, the button's next sibling, is placed by the arrow (`anchor-name`) on the last line, so a first line longer than the last does not part it from its word.
- **Help.** A column with `help` gets the help sign (`<quader-help>`, R-UI-267) after its label: a button with the `info` icon, the accessible name "About the column X" and the tooltip whose message is also its `aria-describedby`; the bubble opens on focus and hover, closes with Escape, and a tap pins it.
- **States.** Loading while not loaded, or while it holds no row: `<quader-loading size="page">` with `loadingText` in the table's place (R-UI-217; a new question never shows the empty sentence of the one before). Loaded and `empty`: `emptyText`. `error`: `<quader-error-notice>` with the retry output. Otherwise the table, named by its caption, no tab stop and no region of its own: it grows the page, and the page scrolls (R-UI-215). `hasMore` shows "Load more".
- **Rows.** Columns and cells must agree in number and order; an actions column uses `hideLabel` and `td.actions`; a figure column uses `numeric` and `td.num`. A column that stands at the row's end beside a name that takes the rest (`prefer`) uses `end` and `td.end`. `.secondary` is the muted second line of a cell. A long identifier in a `<code>` wraps.
- The token table ([shared/access/token-table.ts](../../web/src/app/shared/access/token-table.ts)) wraps the data table for the three screens that list tokens and passes `hasMore`, `loading` and `more` through.

### The head of a list and the filter drawer

[shared/ui/list-head.ts](../../web/src/app/shared/ui/list-head.ts), `<quader-list-head>`;
[shared/ui/filter-panel.ts](../../web/src/app/shared/ui/filter-panel.ts), `<quader-filter-panel>`, `<quader-filter-category>` and
`<quader-filter-toggle>`; [shared/ui/drawer.ts](../../web/src/app/shared/ui/drawer.ts), `<quader-drawer>`
(R-UI-100, R-UI-101, [ADR-200](../decisions.md#adr-200--a-lists-filters-open-in-a-drawer-the-apps-one-pattern-for-content-over-the-page)).
The drawer is 24rem wide unless its input `width` names another CSS length; the top bar's downloads panel takes `min(30rem, 100vw)`
([Q-UI-1071](../spec/api-and-ui.md#q-ui-1071--the-downloads-open-in-the-drawer-from-the-right)).

```html
<quader-list-head
  [searchLabel]="searchLabel"            <!-- "Filter users"; no field without it -->
  [search]="applied().q ?? ''" (searchChange)="searchFor($event)"
  [chips]="chips()" (removeChip)="removeChip($event)"
  [(filtersOpen)]="panelOpen" [controls]="panel.panelId"
>
  <button headEnd class="btn btn-confirm" ...>Revoke selected</button>   <!-- the list's own controls, at the row's end -->
</quader-list-head>
<quader-filter-panel #panel [(open)]="panelOpen" [activeCount]="chips().length"
                     (apply)="apply()" (clearAll)="clear()" (dismissed)="restage()">
  <quader-select-field label="Status" [options]="statusOptions" [(value)]="status" />
  <quader-filter-category label="Severity">…checkboxes…</quader-filter-category>
</quader-filter-panel>
<quader-data-table ...>...</quader-data-table>
```

- **The head** is one row: the search field (28 rem; 250 ms after the last key or at once on Enter it emits the trimmed text,
  [Q-UI-421](../spec/api-and-ui.md#q-ui-421--the-search-by-name-is-a-field-above-the-list-outside-the-drawer)), **Filters** with the
  count, and one chip per set filter (`ListChip`: `key`, `label`, `value`). `fit()` measures the row after each change of the chips
  and of its width (`ResizeObserver`): the chips that do not fit are taken out of the flow (`chip-hidden`, still measurable) and
  **+N more** opens the drawer ([Q-UI-422](../spec/api-and-ui.md#q-ui-422--a-set-filter-is-a-chip-beside-filters-and-what-does-not-fit-folds-into-n-more)).
  It also sets `--list-filters-least`, the button with its first chip whole, as the filters' least basis, so the row wraps before it
  squeezes that chip, and `--list-chips-least`, the first chip whole, as the chips' basis, so they take the line below the button
  where the button's line has no room; a chip squeezed alone on its line cuts its value, never its filter's name
  ([Q-UI-2412](../spec/api-and-ui.md#q-ui-2412--a-filter-chips-name-is-never-cut-and-the-renders-find-a-controls-words-cut-by-an-ellipsis)).
  `[filters]="false"` for a list whose only filter is the name; no `searchLabel` for a list whose API has no search by name.
- **The bound of a search text** ([shared/ui/search-text.ts](../../web/src/app/shared/ui/search-text.ts),
  [Q-UI-2626](../spec/api-and-ui.md#q-ui-2626--a-search-field-cuts-a-longer-text-at-the-servers-bound-and-says-so)) is in the head: 256
  characters, `[searchMax]="null"` where the text is a path. A field of its own takes the directive and the hint:

  ```html
  <input #bound="quaderSearchText" [quaderSearchText]="text()" [value]="text()" (input)="onInput($any($event.target).value)" />
  <quader-search-text-hint [of]="bound" />   <!-- under the field, or first in the list open under it -->
  ```

  `quaderSearchText` is the text the screen keeps, so the hint goes with it; `[searchTextMax]` sets another bound (`SHORT_SEARCH_MAX`,
  100; `DOC_SEARCH_MAX`, 512). The directive cuts in the capture phase, before the template's `(input)` hears the text.
- **The drawer** is the CDK dialog at the window's right edge (`Dialog.open` of a template, `panelClass` `quader-drawer`): the
  focus on its heading and trapped, Escape and the backdrop close it through `close()`, so it slides out before the CDK removes it
  (`closing` on the pane), the focus returns to the opener, the page does not scroll. Its content is projected, so the screen's
  bindings reach the fields in the overlay. In a spec, the drawer is in the overlay container, not under the screen's root:
  `openFilters(fixture, root)` returns it, `applyFilters(fixture)` presses **Apply filters**, `filterDrawer()` finds it,
  `chipTexts(root)` reads the chips, `searchList(fixture, root, text)` types into the head's field
  ([testing/screen.ts](../../web/src/app/testing/screen.ts)).
- **The panel holds no values.** The screen keeps the applied filters (in the query parameters, or a signal `applied` set by
  `apply`) and the drawer's staged ones apart; chips come from the applied ones, and `restage()` puts the staged ones back when the
  drawer closes without **Apply filters** (`dismissed`). **Clear all** clears the drawer's filters and keeps the search text.
- The filters stand open ([Q-UI-423](../spec/api-and-ui.md#q-ui-423--the-drawers-filters-stand-open-apply-closes-it-and-closing-without-apply-keeps-what-the-list-shows)):
  a labelled field (`TextField`, `SelectField`, a `.field`) stands alone; a group of checkboxes or a control named only by
  `aria-label` goes into `<quader-filter-category label>`, a fieldset with that legend; its boxes stand 8 px apart, a field 12 px
  above the control under it ([Q-UI-2566](../spec/api-and-ui.md#q-ui-2566--field-apart-holds-the-forms-rhythm-of-12-px)). Only add a
  filter that a request parameter of the API backs.

### Add a list screen

1. Declare the columns (`TableColumn[]` with `$localize` labels; `sortable` only where the API sorts, `help` where a column needs explaining) and bind the states of the list to `<quader-data-table>`.
2. If the API sorts, add `sort` to the filter type in `api/<family>-api.ts`, pass it through the HTTP client (it is part of `cleanQuery(filters)`), and make the fake honour it (`sorted()` in [testing/access-fakes.ts](../../web/src/app/api/testing/access-fakes.ts)).
3. Add the head of the list: the search by name where the API has one, and, if the screen has other filters, the drawer with its
   fields, the applied values, the chips (`ListChip[]`), `removeChip` and `restage`.
4. Specs: a table spec (sort flips `aria-sort` and the order of the rows; help buttons are named), a head spec (the search reaches
   the API or the router; an applied filter is a chip; removing it changes only that filter; "Clear all"; apply reaches the API or
   the router), `openFilters(fixture, root)` from `testing/screen.ts` before a spec types into a filter; the axe check of the open
   drawer. The component specs [data-table.spec.ts](../../web/src/app/shared/ui/data-table.spec.ts) and
   [filter-panel.spec.ts](../../web/src/app/shared/ui/filter-panel.spec.ts) cover the components themselves.
5. Browser journeys: `openFilters(page)` from [web/e2e/support.ts](../../web/e2e/support.ts) returns the drawer, `applyFilters(page)`
   applies it.

<!-- >>> M1 ui-b -->
### The base URL rule

Every address the UI shows or copies as a client address, and the `curl` text of the repository forms, is built from the **server's configured base
URL**, never from `location` (Q-UI-69, Q-UI-75). [ServerAddress](../../web/src/app/core/server-address.ts) answers `baseUrl()` from the `baseUrl` member of
`GET /api/v1/formats` (`RepositoriesApi.baseUrl()`), which every caller that may use the UI can read: no permission, no readable repository and no second
request is needed. The server fills it from the configured base URL of the endpoint the page was served from, and never from a `Host` header;
`null` means that none is configured, and the screen shows no address (the creation form's request a placeholder) instead of a wrong one. A
`null` or a failed read is not remembered.

`baseUrl()` is the page's own host, for the management API: `apiAddress(baseUrl, path)` in
[repository-model.ts](../../web/src/app/features/repositories/repository-model.ts) builds those strings. A client may use another host
([Q-EP-65420](../spec/endpoints.md#q-ep-65420--every-address-an-answer-gives-a-client-names-a-host-that-serves-it-by-the-rule-of-the-client-setup)), so its address is never built from `baseUrl()`:
a repository's come whole from its `addresses` (`isFilesUrl` of [refs.ts](../../web/src/app/api/refs.ts) tells the one for downloads by path), a file's
from its `downloadUrl`, and commands that belong to no repository's page take `clientsUrl(format)`. Each may be missing, and the
screen then shows no address. A CI job's snippet without a host is one sentence (`<quader-no-snippet>`,
[no-snippet.ts](../../web/src/app/features/ci/no-snippet.ts)). A spec that proves the rule renders a screen under
jsdom's own origin and asserts that the shown address carries the fake's configured base URL and not `location.origin`
([server-address.spec.ts](../../web/src/app/core/server-address.spec.ts) also covers a caller with `repositories:write-config` and nothing else).

## Identity, token and permission screens

Built against the real management API with the generated types of `schema.d.ts`. Requirements: R-UI-002 to R-UI-005 (sign-in, sessions),
R-UI-024 to R-UI-027, R-UI-029 to R-UI-031, R-UI-042 to R-UI-045; decisions Q-UI-20 to Q-UI-25 in [api-and-ui.md](../spec/api-and-ui.md).

| Route | Screen (folder under `web/src/app/features/`) | Requirement | Capability that shows the entry |
|---|---|---|---|
| `/login`, `/logged-out` | `login/` (`Login`, `LoggedOut`): screens without the shell (`data.bare`, Q-UI-125); providers from `login-options`, auto-redirect, `?auto_sign_in=false` (no redirect, local administrator form), `returnTo`, `reauth=1` notice, "continue without signing in" | R-UI-004, R-AUTH-009 | none |
| `/cli-login/:publicId`, `/device` | `cli-login/` (`CliLoginPage`, `DeviceCodePage`) over `CliLoginApi` of [cli-login-api.ts](../../web/src/app/api/cli-login-api.ts): the approval page of a command-line login (the record, the warnings, an npm address that names no repository the viewer sees, which offers only **Cancel the login**, the note of a login started over the other address family, **Approve** with `approvalOf` and `lifetimeOptions`, **Deny**, the decided line, read every `CLI_LOGIN_REFRESH_MS` while undecided or waiting for the client) and the device page, whose **Continue** opens the approval page of the verified login (Q-UI-1790); both behind `signedInGuard` (Q-UI-1792); the fake `FakeCliLoginApi`, the render walks `cli-login` and `device` ([e2e/renders/cli-login.ts](../../web/e2e/renders/cli-login.ts)) | R-UI-004, R-AUTH-034, R-AUTH-036 | none (opened from a terminal) |
| `/legal/imprint`, `/legal/privacy` | `legal/` `LegalPage`: the heading and `<quader-legal-text>` of [shared/legal-text.ts](../../web/src/app/shared/legal-text.ts) (the operator's text of `LegalStore` through `<quader-package-readme>`, the note and `lang` of a text in the other language); in the shell for a caller who runs the application, alone with the wordmark for everyone else (the resolved `data.bare`, Q-UI-1421); **Page not found** while no language has a text (`legalPageGuard`). `<quader-legal-footer>` of [shared/legal-footer.ts](../../web/src/app/shared/legal-footer.ts) ends `main` in `app.html` on every screen, the bare ones included (`.content` and `.bare` of `_shell.scss` are columns, so it stands at the panel's end, Q-UI-1422); it holds `<quader-legal-bar>` of [shared/legal-bar.ts](../../web/src/app/shared/legal-bar.ts), the bar of both links (the mixins of `_legal-bar.scss`, which the docs site includes too) whose plain click opens the text in `<quader-drawer>`, and, with `[supportNote]`, the main application's support note left of them (R-UI-226: one line, or the break before the legal links); the Bastion's footer holds the same bar with its "As of" and no note | R-UI-225, R-UI-226 | none |
| `/user-settings` (redirect to `profile`), `/user-settings/profile` | `profile/` `Profile` ([user-settings.routes.ts](../../web/src/app/features/profile/user-settings.routes.ts)): identity, avatar, groups with source, missing-group-claim notice, system roles; every page of the area has `<quader-page-header>` and the area's side bar (`NAV_AREAS` id `user-settings` in [navigation.ts](../../web/src/app/core/navigation.ts)), no tab strip | R-UI-029 | none |
| `/user-settings/tokens` | `profile/` `ProfileTokens` over `tokens/` `TokenManager` (`[createInToolbar]="false"`: **Create token** is the header's action, `openForm()`, `isFormOpen()`): list, create, one-time display, revoke, rotate; the empty text says whether revoked and expired tokens are hidden | R-UI-029 | none |
| `/user-settings/preferences` | `profile/` `Preferences`: **Mode** (Light, Dark, System as `.segmented`), language, time format, shortcuts, saved with `If-Match`; `PreferencesStore.adopt` applies them and ends a toggle of the top bar (`toggleScheme`, which stores nothing) | R-UI-029, R-API-021 | none |
| `/user-settings/sessions` | `profile/` `ProfileSessions`: list, end one, end others (the header's action) | R-UI-029 | none |
| `/admin/users`, `/admin/users/:username` | `users/`: list with filters and paging (`?origin=` sets the origin filter, as for groups, [Q-UI-1803](../spec/api-and-ui.md#q-ui-1803--the-lists-of-users-and-groups-open-filtered-by-the-origin-the-address-names)), **New user** dialog; detail in one column ([Q-UI-223](../spec/api-and-ui.md#q-ui-223--the-user-the-endpoint-and-the-service-account-and-group-lists-follow-the-guide)): name and email in place, Details, identities, groups, roles, tokens, sessions, Advanced; a SCIM user's note, its fields read-only and **Enable** only after an administrator's disable ([Q-UI-1802](../spec/api-and-ui.md#q-ui-1802--a-scim-users-page-says-so-keeps-its-fields-read-only-and-offers-enable-only-after-an-administrators-disable)) | R-UI-024 | `identities:read` |
| `/admin/groups`, `/admin/groups/:name` | `groups/`: list, create dialog; the group (created time included as a read-only field) edited in place in one column (name, origin read-only, description, auto-join, **Save changes**), members with their sources, roles, policies naming the group, **Delete group** under **Advanced** ([Q-UI-222](../spec/api-and-ui.md#q-ui-222--which-settings-pages-are-one-column-now-and-what-a-sections-save-button-is-called)) | R-UI-025 | `identities:read` |
| `/admin/service-accounts`, `/admin/service-accounts/:name`, `/admin/service-accounts/:project/:name` | `service-accounts/`: list, create dialog; detail in one column (description and ID, **Details** with status and the administrator role, roles, the token section, **Advanced**); the token form offers administrator rights for an account of no project that holds the role ([Q-UI-220](../spec/api-and-ui.md#q-ui-220--the-form-of-a-service-account-token-offers-the-administrator-choice-for-an-account-that-holds-the-role)) | R-UI-026 | `identities:read` |
| `/admin/roles` | `roles/` `RoleBindings`: the five roles, holders, bind and unbind, the last administrator's binding too (Q-AUTHZ-360) | R-UI-024 | `roles:read` |
| `/admin/permissions`, `/new`, `/:name`, `/:project/:name` | `permissions/`: `PolicyList` (`<quader-inert-policy-mark>`: **Grants nothing** and why, Q-UI-2602, also in a project's list); `PolicyEditor` (one page for create and edit, validation preview, pattern tester, "Try it", diff before save) | R-UI-027 | `policies:read` |
| `/admin/tokens` | `tokens/` `TokenAdmin`, titled **Tokens** as its menu entry: filters, revoke one or selected, revoke by value | R-UI-030 | `tokens:read` |
| `/admin/settings` (leads to `general`), `/admin/settings/auth` | The sidebar's group **Settings** holds **General** and **Authentication** (`navigation.ts`, Q-UI-326). `settings/` `AuthSettings`: token lifetimes with their ceilings as a section open from the start, `ScimSection` ([scim-section.ts](../../web/src/app/features/settings/scim-section.ts): Off, or the base URL with **Copy**, the token with **Issue token** or **Issue new token** and its one-time value, the login provider and link rule marked **Helm configuration**, the last request, the counts linking to the lists filtered by origin; [Q-UI-1800](../spec/api-and-ui.md#q-ui-1800--scim-provisioning-is-a-section-of-its-own-on-the-authentication-settings-and-its-status-is-live), [Q-UI-1801](../spec/api-and-ui.md#q-ui-1801--the-scim-token-is-issued-on-the-section-and-shown-once-a-declared-one-is-named-and-its-issue-unavailable)), the read-only status as a section; the status read again every minute while seen (`live()`), the fields and the ETag of the load untouched; one ETag, `Save changes` sends the changed members with `If-Match` ([Q-UI-222](../spec/api-and-ui.md#q-ui-222--which-settings-pages-are-one-column-now-and-what-a-sections-save-button-is-called)) | R-UI-031 | `settings:read` |

Services of `api/` (abstract class, HTTP implementation, fake in [api/testing/access-fakes.ts](../../web/src/app/api/testing/access-fakes.ts)); every shape is a
`Schema<'…'>` of the generated document:

| Service | File | Operations |
|---|---|---|
| `SessionApi`, `LoginApi`, `PreferencesApi` | `session-api.ts`, `login-api.ts`, `preferences-api.ts` | `whoami`, `authz/me`, `authz/check`, `login-options`, `users/me/preferences` (generated types since wave 3; `PermissionCheck.action` stays a string) |
| `IdentityApi` | `identity-api.ts` | users, groups and service accounts; reads return `Versioned<T>` (body and `ETag`), merge patches take the loaded tag (`ApiClient.patch`), memberships as plain JSON without a tag (`patchJson`) |
| `TokensApi` | `tokens-api.ts` | list with filters, create (own and for a service account), rotate, revoke, revoke by value, revoke all |
| `SessionsApi` | `sessions-api.ts` | own sessions, `keepCurrent`, sessions of a user |
| `ProjectsApi` | `projects-api.ts` | projects (list, get, create, replace with `If-Match`, delete), members with their roles (`members`, `setMember`, `removeMember`: plain PUT and DELETE), the principal lookup (`lookupPrincipals(key, q, kinds)`, R-API-077), which the principal field calls inside a project; fake in [fakes-projects.ts](../../web/src/app/api/testing/fakes-projects.ts) |
| `AuthSettingsApi` | `auth-settings-api.ts` | `GET`, `PATCH /settings/auth` with `If-Match`; `POST /settings/auth/scim/token` (`issueScimToken`) |
| `PolicyApi`, `RolesApi` | `authz-api.ts` | policies (`PUT` with `If-Match`, `validate-policy`), roles, role bindings (`ApiClient.putBinding`) |
| `PolicyExplainer` | `policy-explainer.ts` | the preview's "why can X do Y" of the draft (`DraftPolicyExplainer`, Q-UI-21); the stored policies are explained by `ExplainApi` |
| `ExplainApi` | `explain-api.ts` | `POST /authz/explain` (R-AUTHZ-024); fake in [fakes-explain.ts](../../web/src/app/api/testing/fakes-explain.ts). The answer is drawn by `<quader-explanation>` and asked inline by `<quader-explain-why>` ([features/permissions/](../../web/src/app/features/permissions/explanation.ts), R-UI-028) |

Building blocks under [shared/access/](../../web/src/app/shared/access/): `TextField` and `SelectField` (label, hint,
error text tied with `aria-describedby`; a `TextField` must name its field `width`, Q-UI-335; a `SelectField` takes the field width
`name` or `full`, or `fit` (as wide as its longest option, for a short choice that stands alone, Q-UI-1793) and, through `loading`, stays the same select while its options load, held, its one option saying so, Q-UI-334), `Needs` (the reason behind a missing write control, R-UI-005),
`TokenForm`, `TokenSecret` (one-time display), `TokenTable`, `PrincipalRoles`, `formatDuration`; the shared pieces they use (`PagedResource`, `Confirm`, `DraftStore`, `fieldErrorAt`) live one level up in `shared/`. [features/tokens/token-manager.ts](../../web/src/app/features/tokens/token-manager.ts)
is the one token list-and-create component used by the profile, the user detail and the service account detail. `TokenTable` marks a token whose `unknownEndpoints` is not empty (its binding names an endpoint that is not configured, R-EP-011) with a warning in the scope cell.

Conventions these screens follow:

- **Writes.** Creates send the `Idempotency-Key` generated when the form or dialog opened. Resources with an `ETag` (users, groups, service accounts, preferences, authentication settings, policies, repositories) are written
  with it; a 412 opens the conflict dialog and "Overwrite" sends the user's version with the tag read at that moment (Q-UI-22, reversed by Q-API-42 and Q-AUTH-50). The detail screens of
  users, groups and service accounts do this through `ConflictResolver.save` ([conflict-dialog.ts](../../web/src/app/shared/conflict-dialog.ts)): the merge patch, the loaded tag and
  a re-read of the record go in, the outcome (`saved`, `reloaded`, `dismissed`) comes out. Membership changes, disable, enable and unlock carry no tag.
- **Own permission changes.** A write of a policy or role binding answers `Quader-Authz-Epoch`; `conventionsInterceptor` keeps the highest one in `AuthzEpoch` and sends it as
  `Quader-Authz-Min-Epoch` on whatever follows, so the screens re-read without extra code ([access-http.spec.ts](../../web/src/app/api/access-http.spec.ts) proves the hand-off for a
  policy `PUT` and a role binding). After such a write the screen also calls `SessionStore.refreshCapabilities()`.
- **Re-authentication and expiry.** An editor that gets 401 `reauthentication_required` stores its non-secret entries with `DraftStore.keep` (session storage, keyed by route);
  after the sign-in returns to the route, `DraftStore.take` fills the form again. A page with several forms names each by a section (`sectionDraft` of [section-draft.ts](../../web/src/app/shared/section-draft.ts), which
  also brings the restored section into view: its component, or the element a page with several sections names), and
  `unsavedChangesGuard` does not ask on the way to that sign-in while the route holds a draft. Editors register their unsaved state with `DraftStore.track`, which is what "Copy draft as JSON"
  in the "Your session has ended" dialog copies. A secret in a form (a password, a private key, a pasted token) is left out of both: the store empties every text that holds a
  private key, `privateKeyFields` names these fields for the form, and `<quader-not-kept>` ([not-kept.ts](../../web/src/app/shared/not-kept.ts)) says under the empty field to fill it in
  again; an address goes through `addressText`, which drops a user and a password in it.
- **Secrets.** A created or rotated token value lives in a signal of the owning component and is passed to `<quader-token-secret>` as an input; it is shown in a password input with a
  reveal toggle and a copy button, and dropped when the panel is dismissed or the component is destroyed. "Revoke by value" clears its field whatever the answer was.
- **Lost token value.** A retried create that answers 409 `token_already_issued` carries the `tokenId`; `TokenManager` revokes it and creates again with a new key (R-UI-042).
- **Permission-driven rendering.** Entries show with `identities:read`, `policies:read` and so on; controls that need a write capability are disabled with `<quader-needs>` next to them
  (list pages) or absent with the same note at the top (detail pages). On a project's screen `<quader-needs [project]>` (through
  `<quader-project-needs>`, which takes the project of the URL) names the project's Owners instead of the capability (Q-UI-318).
  The API decides in any case.
- **Tests.** Component specs use `renderScreen` from [testing/screen.ts](../../web/src/app/testing/screen.ts) against the fakes; each screen's spec runs axe on its states
  (loaded, error, read-only, open dialog), including the one-time token display and the policy editor with validation errors.
<!-- <<< M1 ui-b -->

## Projects and delegated administration

Requirements: [R-UI-041](../spec/api-and-ui.md), [R-AUTHZ-026](../spec/authorization.md), [R-REPO-001, R-REPO-002, R-REPO-060](../spec/repositories-and-proxy.md), Q-AUTHZ-206 to Q-AUTHZ-209; the contract between the work packages is
[projects.md](projects.md). The manual page is [docs/manual/administer/projects.md](../manual/administer/projects.md).

The project is the context of the content screens ([Q-UI-129](../spec/api-and-ui.md#q-ui-129--the-project-is-the-context-of-the-content-chosen-from-your-projects),
[Q-UI-163](../spec/api-and-ui.md#q-ui-163--the-url-is-the-project-what-stays-outside-a-project-and-where-the-packages-of-a-project-come-from)): every screen of a project lives under
`/projects/:project/…` ([project-context.routes.ts](../../web/src/app/features/projects/project-context.routes.ts)). `:project` is a componentless parent, so the router binds `project` as an input of every screen below it
(the same name the screens already used) and the shell reads the key from the URL. A repository belongs to exactly one project and is addressed inside it. The API clients take the **qualified name** `<project>/<key>` as the identity of a repository
(`repoRef`, `refOf`, `splitRef`, `repositoryUrl` in [repositories-api.ts](../../web/src/app/api/repositories-api.ts)); the routes carry the project once, in the parent, and the key below it
(`/projects/:project/repositories/:key`, `/projects/:project/repositories/:key/files/…`); a policy or a service account of a project is addressed with its bare name inside the project
(`/projects/:project/policies/:name`, `/projects/:project/service-accounts/:name`; `policyUrl`, `serviceAccountUrl`). Selectors outside a project (global policies, token scopes, exposure
rules, system CI mappings, filters) are `<project>/<key>` patterns or classes; inside a project (project policies, project CI mappings) they are bare keys.

| Route | Screen (folder `web/src/app/features/projects/`) | Shown to |
|---|---|---|
| `/` | `homeGuard`: the only project of the caller, else `/projects` | every signed-in caller |
| `/projects` | `ProjectsHome`: the list of projects under the one `<h1>` **Projects** (R-UI-166): the caller's projects (display name with the key under it, description, visibility, role, repositories, members); for an anonymous visitor "Public projects" without the role column; the column Size for every reader (`logicalBytes`, the caller's share by Q-STOR-545, R-STOR-049, read again every minute by `live()`); the head of the list with **Filter projects** and **Your projects**, and for `projects:read` **Show Owners**, which adds the column Owners and is kept for the viewer by `DisclosureMemory` under `projects.owners` (Q-UI-1041); "New project" (`projects:write`), the one place a project is created (Q-UI-1040); the sentence under the title for a caller with projects, none without one, the anonymous one; no recently opened repositories (the side bar's, R-UI-167), no address, no package search of its own (the top bar's field is the one search, Q-UI-414) | every caller; the list is `GET /projects` |
| `/projects/:project` | redirects to `packages` | |
| `/projects/:project/members` | `ProjectMembersPage` over `ProjectMembers` | a member, `projects:read` |
| `/projects/:project/settings` | `ProjectSettings`: the facts of the project, with the gross size it is charged (**Size**, `formatSize`, the exact bytes as the tooltip; R-STOR-049); edit (`projects:write` or Owner), delete (`projects:write`) | the same |
| `/projects/:project/policies`, `…/policies/new`, `…/policies/:name` | `ProjectPoliciesPage` over `ProjectPolicies` (in [project-list-pages.ts](../../web/src/app/features/projects/project-list-pages.ts)), and the `PolicyEditor` | the capability or the Owner |
| `/projects/:project/service-accounts`, `…/service-accounts/:name` | `ProjectServiceAccountsPage` over `ProjectServiceAccounts`, and the `ServiceAccountDetail` | the capability or the Owner |
| `/projects/:project/packages…`, `…/repositories…`, `…/vulnerabilities…`, `…/ci…` | the screens of their own folders, mounted in `PROJECT_CONTEXT_ROUTES` | as their sections |
| dialog | `ProjectDialog`: create (key, display name, description, visibility, first Owners in a `<quader-principal-field>` of many, Q-AUTHZ-229); a project is edited in place on its settings (Q-UI-215) | `projects:write` |

How the pieces fit:

- **Members and roles.** `ProjectMembers` ([project-members.ts](../../web/src/app/features/projects/project-members.ts)) lists the members of `GET /projects/{key}/members`, every page of them (Q-UI-43630), with their roles
  in the head and the table of every list (`<quader-list-head>` with **Filter members** and no drawer, `<quader-data-table>` sorted by Account and Role in the browser, R-UI-142), emits `count` for
  the page header's badge (**Members 2**)
  ([project-roles.ts](../../web/src/app/features/projects/project-roles.ts): Reader, Developer, Maintainer, Owner), adds a user or group chosen in the principal field over the project's lookup with a role, changes
  a role with a select and removes a member (`PUT`/`DELETE /projects/{key}/members/{principalRef}`, no `ETag`). The Owner and `projects:write` write; every other member reads. The
  last Owner is changed and removed like every other member (Q-AUTHZ-360); a refused write shows its problem above the list.
- **Navigation rule.** `SessionStore` reads `authz/me` `projects` (`{key, role}`): `isAdministrator()` (any capability; the admin area itself is
  `Navigation.hasAdminArea()`, an entry the caller may use), `projectRole(key)`, `isOwnerOf(key)`, `canWritePolicies(project)` and `canWriteRepositories(project)` (the capability, or the Owner role of the project). The project sidebar lists policies, service accounts and CI
  identity for the capability or the Owner role; the admin sidebar lists **Projects** for `projects:read` and every other entry only with its capability. `/admin` itself runs `adminHomeGuard` ([auth-guard.ts](../../web/src/app/core/auth-guard.ts)).
  The API still decides every call (R-UI-005). There are no switches (`managePolicies`, `manageRepositories` are gone): what an Owner may do is fixed by the role.
- **One component for the project's screen and the admin's list.** The repository list, the format chooser and the creation form, and the policy and service account lists, serve both: the screen reads whether the route carries `:project`
  (`ActivatedRoute.snapshot.paramMap`) and, outside a project, keeps the Project column and the project filter. The repository detail and list use
  `canWriteRepositories(repository.project)`; the policy editor takes `/:project/:name` below the project (name unique within the project, `project` in every body
  including validate and replace, the name in every body but a replace's (the preview of a stored policy validates its name too: without
  it every stored policy's preview said its name was invalid and refused **Review and save**, 2026-11-25), the repositories of the project
  as bare-key selector buttons (a long key cut with an ellipsis, Q-UI-1233), each entry's principal and **Try it** in `<quader-principal-field [project]>` over `GET /projects/{key}/principals`); the service account create dialog
  takes `{project}`; the service account detail and `TokenManager` let an Owner of the account's project disable, enable, delete, revoke and issue, and hide the roles section for a project account;
  the token owner filter of a project account is `sa:<project>/<name>`.
- **Admin lists name the project.** The repository, service account, permission policy and audit lists have a Project column that links to `/projects/<project>`; the repository and policy lists also filter by `project`.
  A row opens the project's own screen (`/projects/<project>/repositories/<key>`, `…/service-accounts/<name>`, `…/policies/<name>`).
- **Create actions.** `createState` and `<quader-project-needs>` ([project-access.ts](../../web/src/app/features/projects/project-access.ts)) tell "needs the permission X" for a caller that is neither
  holder nor Owner.
- **Tokens of a project account.** The token form has no "Never expires" for an Owner and says that the installation caps the lifetime; the cap itself is not known to the UI, so a longer lifetime is
  refused by the server (`ttl_exceeds_maximum`, shown at the field). The form offers no `system` scope for any token.
- **No project filter.** The `ProjectFilter` of the top bar and the `projectFilter` preference are gone, in the UI and in the API (the preference, its column and its OpenAPI member).
- **Saving a project.** `ProjectDialog` sends the project (`POST` with `owners`, or `PUT` with `If-Match`; a 412 opens the conflict dialog of R-UI-042). The display name (required, 1 to 128 characters)
  and the key pattern are checked before the request; the `Idempotency-Key` of the create is replaced after every 4xx refusal except `idempotency_in_progress`, because the server stores a 4xx
  outcome under its key (R-API-014). Repositories are created in the project and moved with `POST …/move` from the repository's settings; the dialog assigns nothing. A change, a create and a delete call
  `ProjectContext.refresh()`, so the switcher and the start page follow.
- **Move (R-REPO-060).** [repository-detail.ts](../../web/src/app/features/repositories/repository-detail.ts) offers a select of the target projects (all projects for a holder of `projects:read`, else the
  projects the caller owns) for `repositories:write-config` or an Owner of the source project; the server answers 409 with the references that block it, and the notice shows its message.
- **Whitespace.** Angular drops whitespace-only text nodes: a label in an `ng-container` followed by an element on the next line needs `&ngsp;` or the words run together on screen.
- **Tests.** [projects.spec.ts](../../web/src/app/features/projects/projects.spec.ts) (list, dialog, settings, the project's lists), [project-dialog.spec.ts](../../web/src/app/features/projects/project-dialog.spec.ts) (keys, validation),
  [project-members.spec.ts](../../web/src/app/features/projects/project-members.spec.ts) (add, change, remove, the last Owner removed), [policy-scope.spec.ts](../../web/src/app/features/permissions/policy-scope.spec.ts),
  [project-screens.spec.ts](../../web/src/app/features/projects/project-screens.spec.ts) (policy editor, service account, the creation form's project, session helpers, messages),
  [app.projects.spec.ts](../../web/src/app/app.projects.spec.ts) (start page, project sidebar, switcher, admin lists),
  [app.recent.spec.ts](../../web/src/app/app.recent.spec.ts) (the side bar's **Recently opened**), [app.routes.spec.ts](../../web/src/app/app.routes.spec.ts) (the route map and the old routes that are gone),
  [app.route-table.spec.ts](../../web/src/app/app.route-table.spec.ts) (the router's routes against the route table of R-UI-003),
  [breadcrumbs.spec.ts](../../web/src/app/core/breadcrumbs.spec.ts). The browser journey is
  [12-projects.spec.ts](../../web/e2e/tests/12-projects.spec.ts) ([e2e.md](e2e.md#browser-journeys)); the journeys create their data in the project `e2e` that `global-setup.ts` creates
  (`e2eProject`, `repositories()`, `repositoryApi()`, `qualified()` in [support.ts](../../web/e2e/support.ts)); they need the deployed backend and are not run by the component tier.
  `web/e2e/tsconfig.json` includes `tests/`, `vuln/`, `bastion/` and `upgrade/`, so `npx tsc -p e2e/tsconfig.json` in `web/` type-checks every journey.

## CI identity

Requirements: [R-UI-035, R-UI-036, R-UI-042](../spec/api-and-ui.md), [R-CI-009 to R-CI-014, R-CI-019, R-CI-020](../spec/ci-federation.md), Q-CI-16, Q-CI-26, Q-UI-99 to Q-UI-103; the contract between the
work packages is [ci-federation.md](ci-federation.md). The manual pages are `docs/manual/administer/ci-systems.md`, which `HELP_TOPICS` names for `/admin/ci`, and
`docs/manual/use/ci-pipelines.md`, which `helpFor` gives the project routes. Folder `web/src/app/features/ci/`; the service is [ci-api.ts](../../web/src/app/api/ci-api.ts), its fake
[fakes-ci.ts](../../web/src/app/api/testing/fakes-ci.ts).

| Route | Screen | Shown to |
|---|---|---|
| `/admin/ci` (`?tab=pipelines`, `repositories`, `issuers`) | `CiView` ([section of ci-federation.md](ci-federation.md#the-ci-view-package-p3)): `PipelineList`, `RepositoryReachList`, and `IssuerList` (name, kind, URL, audiences, availability, mapping count, key status, source) | `ci:read`; edits `ci:write` |
| `/admin/ci/new` | `IssuerCreate` with `IssuerForm` (discovery and key check through `validate`) | `ci:write` |
| `/admin/ci/provisioning` (`?choose=&connect=` back from a connect) | `ProvisioningList` and `ProvisioningDialog` ([TFP-2 of ci-federation.md](ci-federation.md#tfp-2-the-screen-provisioning-pipelines)); the help topic `administer/provisioning-pipelines` | `ci:read`; choose and remove `ci:write` and `roles:write` |
| `/admin/ci/:issuer` | `IssuerDetail`: tabs Settings (`IssuerForm`; read-only with the source named for a configuration issuer), Keys (`IssuerKeys`, "Refresh keys"), Mappings (`MappingList`), Delegations (`DelegationList`), Issuances (`IssuanceList`); `?tab=` | `ci:read` |
| `/admin/ci/:issuer/mappings/new`, `/…/mappings/:mapping` (`?delegation=` for a delegation's tier) | `MappingEditor` | `ci:write` writes, `ci:read` reads |
| `/admin/ci/:issuer/delegations/new`, `/…/delegations/:delegation` | `DelegationForm` ([delegation-form.ts](../../web/src/app/features/ci/delegation-form.ts)) | `ci:write` writes, `ci:read` reads |
| `/ci`, `/ci/mappings/new`, `/ci/mappings/:mapping`, `/ci/test` (`?issuer=&delegation=`) | `DelegateCi` ([delegate-ci.ts](../../web/src/app/features/ci/delegate-ci.ts)), and the same `MappingEditor`, `ClaimTester` with `delegation` and the route data `delegate` | a delegate (`ciDelegations` of `/authz/me`, the side bar's **CI mappings**) |
| `/admin/ci/:issuer/test` (`?mapping=`) | `ClaimTester` | `ci:read` |
| `/admin/ci?tab=issuances` | the CI view's tab Issuances: `IssuancesPage` over `IssuanceList` (filters, bulk revoke) | `tokens:read`; revoke `tokens:revoke` |
| `/projects/:project/ci`, `…/ci/mappings/new?issuer=`, `…/ci/mappings/:mapping?issuer=`, `…/ci/test?issuer=&mapping=` | `ProjectCi`, and the same `MappingEditor`, `ClaimTester` with `project` set | `ci:read` or the role of the project (an Owner writes; a Maintainer writes within its own rights, `ciWriteState`, `SessionStore.writesCiWithinOwnRights`, and its editor reads what it holds from `POST /authz/check`, [own-rights-words.ts](../../web/src/app/features/ci/own-rights-words.ts), Q-CI-98) |

How the pieces fit:

- **One implementation, two scopes.** `MappingList`, `MappingEditor`, `ClaimTester` and `IssuanceList` take the project key (`project` from the route, also an input of the lists). `CiApi` takes the same
  key and picks the system or the project route; `ciRoutes` in [ci-common.ts](../../web/src/app/features/ci/ci-common.ts) builds the links for both. The project bounds are the editor's:
  the name is bare (unique within the project), the repositories offered are `RepositoriesApi.list({project})` plus `@any`, the policies are `PolicyApi.list({project})`, no groups are shown or sent. The
  writability is `createState` (the capability, or the Owner role of the project): otherwise it shows `<quader-project-needs>`. The snippet is offered to `ci:read` and, in a project, to its Owner; `CiApi.snippet` takes the project key and reads
  `GET /api/v1/projects/{key}/ci/issuers/{issuer}/snippets/gitlab-ci` for a project's mapping (`getProjectCiSnippet`), the system route otherwise.
- **The third scope: a delegation** (R-CI-023, Q-UI-1860). `MappingList`, `MappingEditor` and `ClaimTester` take `delegation` (the ID, from
  the query) and `delegate` (route data of `DELEGATE_CI_ROUTES`); `CiApi`'s mapping methods and `evaluate` take the ID last and send
  `?tier=delegation:<id>`; `ciRoutes` takes a `DelegationScope` and builds the delegate's `/ci/…` links or the administrator's
  `/admin/ci/{issuer}/…?delegation=`. In an issuer's list a row whose `delegation` is set opens the administrator's editor of that
  tier. The editor reads the delegation (`getDelegation`) instead of the issuer: `bounds` gives the pins (`delegationPins` of
  [delegation-words.ts](../../web/src/app/features/ci/delegation-words.ts): the profile's repository and tenant claims with the
  delegation's IDs, one click each through `withPin`), the repositories and actions offered and a new mapping's start (`newForm`); it
  shows no policies, groups, picker or snippet, and `outsideDelegationText` says what a `403 outside_delegation` member is outside of. The
  side bar's entry is `feature: 'ci-delegations'` of [navigation.ts](../../web/src/app/core/navigation.ts), from
  `SessionStore.ciDelegations`.
- **The grants that follow the job's subject** (R-CI-024, [Q-UI-1862 to Q-UI-1864](../spec/api-and-ui.md#q-ui-1862--the-grants-that-follow-the-jobs-subject-are-a-closed-disclosure-at-the-end-of-the-grants)).
  The form model carries `serviceAccounts`, `claimGroups` and `triggeringUser` (`MappingForm` of [ci-model.ts](../../web/src/app/features/ci/ci-model.ts));
  `inputFromForm` sends each only when set and never the first two in a project's tier, and `followsSubject` says whether the editor's
  `<quader-disclosure>` (`derivedOpen`) starts open. It also opens when a save's error points under `/grants/serviceAccounts`,
  `/grants/groupsFromClaim` or `/grants/triggeringUser` (`DERIVED_POINTERS`). `claimGroupsDefaults` fills a first tick of the claim groups
  with the issuer's prefix; the login providers are `LoginApi.options()`, the sign-in list, because no list carries a provider's issuer
  (Q-UI-1863): a provider of another server comes back as `login_provider_issuer_mismatch` at the select. `claimGroupReasonText` of
  [ci-common.ts](../../web/src/app/features/ci/ci-common.ts) words the reasons of an ignored claim name for the claim tester and the issuance
  detail; `derivedNotes` of [ci-view-model.ts](../../web/src/app/features/ci/ci-view-model.ts) the CI view's note, and `mappingInputOf` keeps the three
  kinds when the view changes a mapping in place.
- **Failures are the shared error notice.** Every CI call shows `<quader-error-notice>`; `ProjectCi` reads the issuers first and, when that fails (for example `404` for a project the caller is no member of), shows that one
  message instead of three. There is no "not available yet" state any more: every CI operation is built.
- **Saves.** The mapping editor and the issuer form replace the whole record (`PUT`) with the loaded `ETag`. A `412` goes through `ConflictResolver.save`; "Overwrite" calls `send(etag, current)` with the
  record read now, and the CI callers build the body with `overwriteBody` ([ci-common.ts](../../web/src/app/features/ci/ci-common.ts)): the stored record plus only the members the user changed, so another
  administrator's narrowing (a removed `deploy`, a removed audience, `singleUseSubjectTokens`) is kept ([Q-UI-101](../spec/api-and-ui.md#q-ui-101--overwrite-of-a-whole-body-replace-re-sends-the-stored-record-with-only-the-users-changed-members)).
  A write that answers `401 reauthentication_required` keeps the write body in `DraftStore` (`keep`), the editors register it with `track` (so the session dialog offers "Copy draft as JSON"), and the editor
  opened after the sign-in takes it (`take`) and says the entries were restored. The draft is the request body, not the form model, because the node ids of the model restart with the page.
- **The policy and group pickers** ([name-picker.ts](../../web/src/app/features/ci/name-picker.ts)) are one control from the start (Q-UI-334): a text field
  whose `datalist` suggests the names of `collectAll` over the paged list, and **Add**. While the list loads (`loadContext` reads policies, groups or the
  project's repositories and issuers side by side) the field is disabled, `aria-busy` and says "Loading policies…"; a name taken from the suggestions is
  added at once, a typed one with **Add** or Enter; a list that cannot be read leaves the same field for typed names, and the server answers
  `unknown_policy`. The issuer select of a project's editor is held the same way and starts at "Choose an issuer".
- **The condition builder** ([condition-builder.ts](../../web/src/app/features/ci/condition-builder.ts), model in [ci-model.ts](../../web/src/app/features/ci/ci-model.ts)): an immutable tree
  (`CondNode`) edited by path (`editAt`); `all`, `any`, `not` and leaves with claim, operator (`equals`, `in`, `glob`, `regex`, `present`) and `ignoreCase`; claim names are a `datalist`
  of `GITLAB_CLAIMS`; a leaf with `path` (a nested value) is kept and shown read-only; the JSON view edits the same tree and blocks the save while it does not parse. `ref_protected` and
  `environment_protected` literals are written as booleans, every other value as text.
- **Hints mirror the server, the server decides.** `unprotectedWrite`, `pinsProject` (issuer `publicIssuer`), depth four and 64 leaves, and `shared_ownership` are shown before the save; the
  422 reasons come back as `errors[].code` with a pointer and show under the member (`pointerOf` gives a leaf's pointer, `/grants/inline/<i>` groups a grant's problems) and in the error summary;
  the codes' sentences are [problem-messages-ci.ts](../../web/src/app/core/http/problem-messages-ci.ts). The warnings of a save come back in `warnings`: a replace shows them in place, a create carries them
  in the navigation state to the stored mapping's page.
- **The claim tester never keeps a token.** A pasted compact JWT is decoded in the browser (`parseClaimsInput`: header and payload, no signature check) and the text is replaced by the pretty-printed claims in
  the same input event; the request is `{subjectKind, claims}` and nothing else (the unit tests assert the body and that the signature segment appears nowhere). The claims are signals of the component, not in a store or in
  browser storage, and are cleared when the component is destroyed. `exp` in the future shows the warning. Opened from a mapping, the sample is tuned to that mapping's leaves (`claimsSatisfying`).
  A JSON / Form switch offers the form view of R-UI-036: the top-level claims as name and value rows (each value keeps its JSON type, a new row is text), and every change writes the pretty-printed JSON, which stays
  the one source ([Q-UI-103](../spec/api-and-ui.md#q-ui-103--the-claim-testers-form-view-edits-the-top-level-claims-as-rows-and-the-json-text-is-the-one-source)).
- **Issuances.** Filters are the API's (`projectId`, `projectPath`, `pipelineId`, `jobId`, `mapping`, `active`, time range; a project's list: issuer, job, state). The bulk revoke is offered for one issuer plus one narrowing filter,
  counts the active matches first and names the number in the confirmation (Q-UI-100); it is disabled, with the filters named in the note, while a filter the request cannot carry is applied (project path, issued from or
  until, the "expired or revoked" state), and the count and the request use the same members ([Q-UI-102](../spec/api-and-ui.md#q-ui-102--the-bulk-revoke-is-offered-only-for-filters-it-carries-and-the-day-filters-are-the-local-day)).
  The date filters are the bounds of the local day (`to` is the start of the next day, the API's `to` being exclusive).
- **Text answers.** `ApiClient.getText` reads the snippet (`text/plain`); the problem interceptor parses a problem document that arrives as a string.
- **Tests.** [ci-model.spec.ts](../../web/src/app/features/ci/ci-model.spec.ts) (conditions, rules, claim input), [ci-api.spec.ts](../../web/src/app/api/ci-api.spec.ts) (what leaves the browser),
  [ci-issuer-screens.spec.ts](../../web/src/app/features/ci/ci-issuer-screens.spec.ts) (list, issuer, keys, create, issuances), [ci-editor-screens.spec.ts](../../web/src/app/features/ci/ci-editor-screens.spec.ts)
  (editor, tester, project screens), [ci-delegation-screens.spec.ts](../../web/src/app/features/ci/ci-delegation-screens.spec.ts) (the delegations' tab and form, the delegate's
  page, editor and tester), [ci-derived.spec.ts](../../web/src/app/features/ci/ci-derived.spec.ts) (the grants that follow the job's subject:
  the disclosure per tier, the provider select and its refusal, the claim groups' defaults, the tester's rows, the issuance detail and
  marker, the CI view's note), [ci-routes.spec.ts](../../web/src/app/features/ci/ci-routes.spec.ts) (every route navigated with input binding, which catches a parameter named differently in the route and the screen).
  The renders of the delegations are the screens `admin-ci-delegation*` and `delegate-ci*` with the seed and walks of
  [ci-delegations.ts](../../web/e2e/renders/ci-delegations.ts).
  Those of the grants that follow the job's subject are the screens `*-derived*`, walked by [ci-derived.ts](../../web/e2e/renders/ci-derived.ts),
  which answers in the browser what the seed cannot hold (the renders' only login provider is the sign-in server, not a CI system's).
  The browser journey is [13-ci.spec.ts](../../web/e2e/tests/13-ci.spec.ts), against the real backend and the issuer double ([e2e.md](e2e.md#the-ci-tests)).

## The Bastions screen

R-BAS-007 against the operations of R-BAS-004; decisions [Q-BAS-95](../spec/bastion.md#q-bas-95--the-bastions-screen-is-one-page-with-a-card-per-registration) to
[Q-BAS-97](../spec/bastion.md#q-bas-97--the-reported-address-is-matched-against-the-listed-addresses-and-the-setup-needs-no-base-url-of-its-own). The documentation page is
[Set up a Bastion](../manual/bastion/set-up-a-bastion.md), which the screen's **Documentation** link opens.

| Route or place | Component | Services | Notes |
|---|---|---|---|
| `/admin/bastions` | [bastion-list](../../web/src/app/features/bastions/bastion-list.ts) | `BastionsApi`, `DownloadLinksApi`, `SessionStore` | Header with **New Bastion** (`endpoints:write`, with the reason when missing); one page, no paging (at most `bastions.max_registrations` registrations); the list is read again after every change and the cards stay on screen meanwhile, so a card keeps the token it shows once; while a registration's direct reads are on and the viewer holds `settings:read`, the connections' states of `GET /api/v1/download-links/settings` once per load (`loadConnections`), handed to every card |
| (one per registration) | [bastion-card](../../web/src/app/features/bastions/bastion-card.ts) | `BastionsApi`, `Confirm`, `SessionStore` | Status, description, creation; **Issue token**, **Disable** or **Enable**, **Delete** (`endpoints:write`); the direct reads (below); the section **Replicas** (below); the table of the tokens (**Token** with the hint and the creation under the description, **Expires** with the mark, **Last used** with the replicas that use the token while two are valid (`tokenUseText`, `tokenUseLines` of [bastion-state.ts](../../web/src/app/features/bastions/bastion-state.ts)), **Invalidate** with `endpoints:write` or `tokens:revoke`). Each column declares its least width and every time is relative with its date and time as its title, so both tables keep one form at 1440 and 1024 px for every card and stack at 390 px only (Q-UI-959); a name breaks after its hyphens, an address and a URL after their colons, dots and slashes (`breakParts`, `<wbr>`) |
| (on a card with an open sign) | [bastion-signs](../../web/src/app/features/bastions/bastion-signs.ts) | `SessionStore` | **Signs** (R-BAS-9350, Q-UI-94880), first in the card's body: a block per sign with its sentence, how often, what helps, **Acknowledge** and an inline **Details**; under the blocks **Disable…** and **Rotate token** once. The card runs the acts (`acknowledge`, `disable`, `rotate`), so there is one dialog and one place for a refusal; **Add <address>** of the sign `address` is `<quader-bastion-egress part="offer">`, the same act as in **Limits**, which leaves out what `signedAddress` of `egress.ts` names. A sign of the kind `through` links to the Bastion's blocks. `signSentence`, `signRemedy`, `seenText` and `expectedText` are exhaustive over the API's enumeration; `signTone` of `bastion-fold.ts` colours the head and the block alike. The count of a sign with `seen.windowSeconds` is of time windows (`windows`); the figures of `over_limits` and `over_throughput` go through `takenText` and `allowedText`. `firstAt` goes back as the string the API gave, never through a `Date`, which cuts the microseconds |
| (on a card whose web interface is behind) | [bastion-failing](../../web/src/app/features/bastions/bastion-failing.ts) | none | What the builder could not bring up to date (Q-BAS-182335), drawn by `<quader-bastion-switches>` from `catalogue.failing`: the line, and behind an inline fold each unit with `failureStands`, `failureReason`, `failureHelp`, `partName` (exhaustive over the API's enumerations) and `failureLink` |
| (on every card) | [bastion-replicas](../../web/src/app/features/bastions/bastion-replicas.ts) | `SessionStore` | The open **Replicas** (Q-UI-85440): the replicas that run or are silent, those out of step first, 20 rows and **Show all**; the earlier ones behind a closed inline fold with its help, and for `audit:read` the link to their contacts in the audit log |
| (on every card) | [bastion-handover](../../web/src/app/features/bastions/bastion-handover.ts) | `BastionsApi`, `Notifier`, `SessionStore` | **Direct reads from the object store** (R-BAS-071): the heading and the switch for `endpoints:write`, for who may only read the settings pages' sentence "**Direct reads from the object store** are on." in their place (Q-UI-960), one sentence; a refusal under it; while on, a line per connection a Bastion cannot read (`handoverLines`, Q-BAS-295, Q-BAS-296) and, where a plain one is among them, **Public addresses in the storage settings** to `/admin/settings/storage#details` |
| (on every card) and `/admin/bastions/:name/projects` | [bastion-projects](../../web/src/app/features/bastions/bastion-projects.ts) | `BastionsApi`, `Confirm`, `Notifier`, `SessionStore` | **Projects** (R-BAS-134, Q-UI-1637): on the card (`limit` ten, projected before **Details** as `[before-details]`) the closed `<quader-disclosure>` with its `help`, the number of projects (`totals.projects`) and the line of `distributedNote` (`totals.repositories`), or the plain line without a project for a reader; opened, **Allow a project** (`<quader-principal-field [kinds]="['project']">`, PUT) for `endpoints:write`, the table (mark, name and key; **Distributed here**, the first `REPOSITORIES_NAMED` keys and the count of the rest; **Allowed** with the actor; **Remove** after its dialog, DELETE), and "All N projects" to the page while it holds more; `BastionProjectsPage` is the same component without `limit`: header, the filter `q` asked of the server, **Load more** by cursor. Both read again every minute (`live`) |
| (dialogs) | [bastion-dialogs](../../web/src/app/features/bastions/bastion-dialogs.ts) | `BastionsApi`, `DraftStore` | `BastionCreateDialog` (the name rule shown once the field was left or a creation attempted, an idempotency key for the life of the dialog); `BastionTokenDialog` (description and a lifetime in days, empty for the default; the lost-answer retry of R-UI-042; on `401 reauthentication_required` - issuing a token needs a recent sign-in, R-API-007 - the entries are kept as a `BastionTokenDraft` of the route, never the token) |

- *A re-authentication keeps the entries.* The list takes the draft of its route once (`DraftStore.take`) and hands it to the cards; the card of
  the draft's registration reopens the token dialog with it, once, and says so (R-UI-042), as the token screens do.
- *The token is shown once.* The dialog closes with the created token, the card keeps it in a signal and shows it through `quader-token-secret` (the component of the
  token screens), and drops it when the panel is dismissed or the card is destroyed (R-UI-043). The spec scans both storage areas.
- *The mark.* `tokenExpiry` marks a token that expires in less than `BASTION_TOKEN_WARN_DAYS` (30) days with text and an icon, never by colour alone, and an expired token with
  **Expired**; the remaining time is formatted by `Intl` through `formatDuration`, rounded up.
- *Disable and enable* read the registration for its `ETag` (the list carries none) and send the merge patch with it; the UI never sends `If-Match: *`.
  The switch of the direct reads does the same with `{"handover": …}` (`BastionsApi.setHandover`); it shows the state of the server's answer
  (`linkedSignal` of the registration), so a refusal leaves it where it was.
- *Capabilities decide what is shown* (R-UI-005): the entry of the sidebar and the screen need `endpoints:read`; the actions follow the table of R-BAS-004; the API decides in any case.
- Files: [bastions-api.ts](../../web/src/app/api/bastions-api.ts) (`BastionsApi`, `HttpBastionsApi`, the generated types, `BASTION_NAME_PATTERN`),
  [fakes-bastions.ts](../../web/src/app/api/testing/fakes-bastions.ts) (`FakeBastionsApi`: the `ETag` and its 412, the token limit, the secret returned once),
  [problem-messages-bastion.ts](../../web/src/app/core/http/problem-messages-bastion.ts) (`bastion_base_url_unknown`), the route in
  [bastions.routes.ts](../../web/src/app/features/bastions/bastions.routes.ts), the sidebar entry in [navigation.ts](../../web/src/app/core/navigation.ts) and the help topic in
  [help-topics.ts](../../web/src/app/core/help-topics.ts). Specs: [bastions.spec.ts](../../web/src/app/features/bastions/bastions.spec.ts) (the list, the mark and its boundary, create,
  issue and the once-only display, the lost-answer retry, disable and enable with the tag, a stale tag, delete with the typed name, revoke, the capabilities, the states, the entry and
  the help topic, the direct reads of R-BAS-071), `/admin/bastions` in the route map of `app.routes.spec.ts`. The renders' walks `bastionsHandover` (the administrator)
  and `bastionsRead` (the auditor) of [renders/bastions.ts](../../web/e2e/renders/bastions.ts) answer the registrations and the connections' states in the
  browser: the profile has no registration and one plain connection. A refused switch shows an error notice, which fails a screen of the job `ui-layout`,
  so that state is rendered by hand and not by the walk.
- The browser journey is not written yet; see [e2e.md](e2e.md#browser-journeys) when it is. It should create `partners`, issue a token, copy it once, show the last contact after the
  Bastion of the e2e cluster starts, and show the mark for a token that expires in 20 days.

### Set up client for a Bastion

R-BAS-007, R-UI-016, R-UI-120, R-UI-271, Q-UI-1656 and Q-UI-1657. Where a client installs from is the repository's member `bastions`,
which every read of the repository carries: `bastionDestinations` of
[destinations.ts](../../web/src/app/views/packages/destinations.ts) turns it into the deployments offered (every listed address of every
Bastion that is not disabled, in order), and the same file words the options (`mainDestinationLabel`, `destinationLabel`).

- **Set up client** ([client-setup.ts](../../web/src/app/features/setup/client-setup.ts)) has the select **Install from** beside
  **Client** while the repository offers a deployment (`targets`, `showTarget`); a Bastion the query names that is not offered is one more
  option, so the select shows what was asked for. The query keeps `?bastion=<name>&address=<base URL>` and the answer is
  `GET …/client-setup?bastion=<name>&address=<base URL>` (`ClientSetupQuery.bastion`, `.address`), without `address` when the link named
  the Bastion alone (the server takes its first). The header shows the Bastion's address; the help sign of **Install from** says that a
  Bastion is read only; the npm snippet that holds `replace-registry-host=always` carries a sentence that says why (`bastionNote`). A
  `409 bastion_base_url_unknown` and a `409 repository_not_distributed` are worded by `describeBastionProblem`
  ([problem-messages-bastion.ts](../../web/src/app/core/http/problem-messages-bastion.ts)); a `404` is the ordinary not-found notice.
- The explanation below the steps describes this installation (publishing, tags, unpublishing), so with a Bastion chosen the page
  shows none and says how to read it (**This installation** under **Install from**); no guide request is sent.
- **Every command panel** ([client-command-menu.ts](../../web/src/app/views/packages/client-command-menu.ts)) reads its repository's
  destinations through the injection token `DESTINATIONS` once it has opened, and shows **From** beside **Repository** while there is one;
  `<quader-client-command [destination]>` asks for the command on it. The main installation binds the token to
  `RepositoryDestinationReads` ([repository-destinations.ts](../../web/src/app/core/repository-destinations.ts), in `provideViewReads`
  of [providers.ts](../../web/src/app/api/providers.ts)): one `GET` of the repository per repository and page, and the page's choice as a
  signal every panel follows, both forgotten at the first read on another path. The Bastion's application binds nothing; the token's
  default is null, so its panels show no **From** and read no repository.
- Specs: [client-setup-bastion.spec.ts](../../web/src/app/features/setup/client-setup-bastion.spec.ts),
  [client-command-menu-from.spec.ts](../../web/src/app/views/packages/client-command-menu-from.spec.ts).

## The vulnerability screens

R-VULN-022 (the section) and R-VULN-023 (the package page) against the operations of R-VULN-020 and R-VULN-021; decisions
[Q-VULN-52](../spec/vulnerability-scanning.md#q-vuln-52--the-advisory-text-is-the-apis-sanitized-html-which-the-ui-binds) to
[Q-VULN-54](../spec/vulnerability-scanning.md#q-vuln-54--the-mirror-commands-name-the-repository-the-source-item-carries). The manual page is
[user/vulnerabilities.md](../manual/security/vulnerabilities.md), which the "?" of every screen under `/projects/:project/vulnerabilities` opens. The security view is
[security/vulnerability-scanning.md](../security/vulnerability-scanning.md). The section is in the sidebar of every project for every signed-in
user who sees the project; what a caller may read is narrowed by the API, so a caller without a readable repository sees an empty report.

| Route or place | Component | Services | Notes |
|---|---|---|---|
| `/projects/:project/vulnerabilities` | [vulnerability-report](../../web/src/app/features/vulnerabilities/vulnerability-report.ts) | `VulnerabilitiesApi`, `RepositoriesApi`, `SessionStore` | The header ([report-summary](../../web/src/app/features/vulnerabilities/report-summary.ts)), the trend ([report-trend](../../web/src/app/features/vulnerabilities/report-trend.ts)) and the list on the shared data table and head of a list (the search `q`, the drawer's filters, the triager's selection at the head's end). Every filter, the sort and the trend's period are query parameters bound as component inputs; a value the API does not know (a hand-edited URL) is dropped before the request, so the API's 400 is never the answer. Every applied filter is a chip |
| `/projects/:project/vulnerabilities/findings/{id}` | [vulnerability-finding](../../web/src/app/features/vulnerabilities/vulnerability-finding.ts) | `VulnerabilitiesApi`, `SessionStore`, `QuaderDialog` | The block banner with its reason, the facts, the advisory, the history, and the triage actions (`triageActions` per status). The loaded `ETag` goes with every change; the resource is read again after each dialog closes |
| `/projects/:project/vulnerabilities/advisories/{ecosystem}/{id}` | [vulnerability-advisory](../../web/src/app/features/vulnerabilities/vulnerability-advisory.ts) | `VulnerabilitiesApi` | A `UrlMatcher` ([vulnerabilities.routes.ts](../../web/src/app/features/vulnerabilities/vulnerabilities.routes.ts)) so that the breadcrumb has one step for the advisory; the findings of it that the caller can read, and a note when the list is cut at 1,000 |
| `/admin/advisory-sources` | [vulnerability-sources](../../web/src/app/features/vulnerabilities/vulnerability-sources.ts) | `VulnerabilitiesApi`, `JobsApi`, `ServerAddress` | The table of R-VULN-021, "run now" for `settings:write` through `JobsApi.runTask` (`vuln-sync-osv`, `vuln-sync-osv-full`, `vuln-sync-kev`, `vuln-sync-trivy-db`), the line that leads to the image scanning's page (`data-testid="image-scanning-link"`, R-VULN-053), and in mode `repository` the commands of R-VULN-005 (`mirrorCommands`) |
| `/admin/settings/vulnerabilities` | [vulnerability-settings](../../web/src/app/features/settings/vulnerability-settings.ts) | `VulnerabilitiesApi`, `SystemApi`, `JobsApi`, `SessionStore` | The image scanning's page (R-VULN-053, Q-VULN-298), built as the malware scanning's: the blocker at the top (`scanningBlocker`: off, no database, no scanner, every pod loading), **Scanning** from `VulnerabilitiesApi.imageScans()` (the counts, the reasons in words of [scan-codes.ts](../../web/src/app/shared/vulnerability/scan-codes.ts), the last failure) with the summary and `<quader-scanner-replicas kind="trivy">` (`scannerGroup`, `databaseLag`, R-OPS-048, Q-UI-915), **Vulnerability database** from the sources' row `trivy` and today's database (R-VULN-052) with **Import now** (`JobsApi.runTask('vuln-sync-trivy-db')` for `settings:write`). `live()` every 30 s, every 3 s while a scan runs or an import's run is not recorded yet |
| (dialog) | [triage-dialog](../../web/src/app/features/vulnerabilities/triage-dialog.ts) | `VulnerabilitiesApi` | One dialog for a single finding (`PATCH` with the `ETag`) and for the bulk change (`POST …/set-status` with an idempotency key that lives as long as the dialog; one result per row, shown in the dialog). A dismissal asks for the reason; a block says whose clients are refused |
| (parts) | [vuln-parts](../../web/src/app/features/vulnerabilities/vuln-parts.ts), [vuln-labels](../../web/src/app/features/vulnerabilities/vuln-labels.ts), [advisory-view](../../web/src/app/features/vulnerabilities/advisory-view.ts) | none | `quader-severity` (icon, word, score) and `quader-finding-status` (a block shows as **Blocked** with its reason); every label of the screens in one file; the advisory as the finding and the advisory page show it |
| version page | [package-vulnerabilities](../../web/src/app/views/vulnerabilities/package-vulnerabilities.ts), [version-findings](../../web/src/app/views/vulnerabilities/version-findings.ts), additions in [package-version](../../web/src/app/features/packages/package-version.ts) and [package-detail](../../web/src/app/features/packages/package-detail.ts) | `VulnerabilitiesApi` | The tab `?tab=vulnerabilities` of the version page, without a count in its label (Q-UI-454), a `<quader-grade-card>` per repository whose bar sets `?severity=` (Q-UI-379), then `<quader-version-findings>`: the open findings of the version in that repository from `GET /vulnerabilities/findings` (`repository`, `package`, `version`, open statuses, `-severity`, `severity`), 25 per page with **Load more**, their number from the grade's counts; the query is a computed with value equality, because the versions arrive as a new array on every change detection, the column Vulnerabilities of the package page's versions table (`<quader-grade>` of [grade.ts](../../web/src/app/shared/vulnerability/grade.ts): the shield, the total, the fixable), and in the version's facts the same for the version (the worst of its repositories, a link to the tab) and "Blocked in …". Both reads swallow their failure: where the scanning answers nothing the page has no tab, no grade and no banner, and no error |
| the grade pieces | [shared/vulnerability](../../web/src/app/shared/vulnerability/) | none | `<quader-grade-shield>`, `<quader-grade>`, `<quader-severity-bar>` (the report's header uses it with a filter link per segment) and `<quader-grade-card>`; `grade-words.ts` words a grade and orders it (R-UI-090 to R-UI-094, [ui-style-guide.md](ui-style-guide.md#vulnerability-grade)) |
| repository list and form | `repository-list.html`, `repository-detail.html` | none | A **Vulnerabilities** link to `/projects/<project>/vulnerabilities?repository=<project>/<key>` for a local or remote repository of a format other than generic (the per-repository view) |

- *The security dashboard (Q-UI-130, [Q-UI-165](../spec/api-and-ui.md#q-ui-165--the-security-dashboard-is-a-projects-report-mounted-a-second-time-with-its-own-links-and-the-project-as-a-filter), R-UI-158, R-UI-159).*
  `/security` is the same three screens (report, finding, advisory) routed a second time by
  [security.routes.ts](../../web/src/app/features/vulnerabilities/security.routes.ts), a route of the main area in
  [app.routes.ts](../../web/src/app/app.routes.ts) (block `T-9 security dashboard`) behind `capabilityGuard(SECURITY_DASHBOARD_CAPABILITY)`
  ([auth-guard.ts](../../web/src/app/core/auth-guard.ts): without `content:metadata-read` the not-found page at the same address,
  Q-UI-622), with the trail "Security audit / Security dashboard" from its `data.crumbs`. The entry is the plain item of the block
  `security-audit` of the start side bar in [navigation.ts](../../web/src/app/core/navigation.ts), its second context title (R-UI-168); the search offers it as a place and
  a page of the main area (`sectionPlaces` of [search-model.ts](../../web/src/app/features/search/search-model.ts), Q-UI-626). The route
  provides `VULN_CONTEXT` ([vuln-context.ts](../../web/src/app/features/vulnerabilities/vuln-context.ts)): `instanceWide` (false in a
  project, where the screens live at `/projects/:project/vulnerabilities`) switches on the heading *Security dashboard*, the line that
  says what the counts cover (`scopeLine`, Q-UI-625), the project link of each row's repository, the drawer's **Project** (the
  projects of `ProjectContext` as check boxes with their mark, Q-UI-624) without **Advisory**, the search of the list's head
  (`searchFor`: a whole identifier, `advisoryIdOf`, is `advisory` in its canonical spelling, any other text `q`, Q-UI-623; the field
  shows `searchText`, the advisory or `q`, and no chip repeats the advisory), and the note for a reader without
  `vulnerabilities:triage`. A screen that links to another one builds the link with `vulnCommands(ctx, project, …)`; a link to a
  package uses the project of the finding. The advisory sources are the one page `/admin/advisory-sources` in both places, linked for
  `settings:read`. The `project` input of the report is the route parameter in a project and, in the dashboard, the query parameter
  like the others; it is checked against the project-key pattern before it is sent, becomes a chip with the project's name, and
  narrows the list, the counts (`ReportSummary`, whose count links keep it) and the trend (`ReportTrend`) through the `project` filter
  of R-VULN-020 and R-VULN-021. The lint rule [removed-routes-rule.mjs](../../web/scripts/removed-routes-rule.mjs) refuses a link to
  `/admin/security`. A change to the report is a change to both places.
- *Absent controls (R-UI-005).* The selection column, "Select all loaded findings", "Change status" and the finding's actions need `vulnerabilities:triage`; the sources link needs
  `settings:read`, "run now" `settings:write`. They are not rendered without the capability; the API refuses the request in any case.
- *The counts are links.* A count of the header opens the list with its filter (`severity=…` with the three open statuses, `kind=malicious`, `status=needs_triage`, `blocked=true`) and keeps
  `repository` and `format`, so the count and the list name the same findings.
- *The banner* is built from the summary's data ages (stale, never imported) and, for a holder of `settings:read`, the sources' failures (`dataNotices`).
- *The trend* is an SVG drawn by `trendGeometry` (one path per severity, one rectangle per day), with a `<desc>` that states the last day's numbers, a legend with icons and "Show as
  table" (Q-VULN-53). Its colours are the severity bar's ([the severity scale](design-language.md#the-severity-scale), Q-UI-860): each band its
  severity's fill, a second path per series draws the band's edge in the mark tone on every day the severity has a finding, the worst last
  (`edges`, Q-UI-861), Unknown is filled by a hatch pattern whose ID is the chart's own (`hatchId`), and at 365 days, where the columns touch,
  no hairline parts them (`touching`, Q-UI-862). The severity badge colours its icon with the same mark tone (`.sev.sev-<severity>` in
  `_vulnerabilities.scss`). A severity is never colour alone.
- *The advisory text is the API's `detailsHtml`* (Q-VULN-52): the server's sanitized rendering of the Markdown, bound through `quader-package-readme` (the README component: Angular's sanitizer, the Trusted Types policy, its link and image rules); the UI never renders `details` itself. A reference is a link for `http` and `https` only, with `rel="nofollow noopener noreferrer"`.
- *Export.* "Export CSV" calls the export operation with the list's filters and sort, takes the text answer (`ApiClient.getText` with `accept: 'text/csv'`) and hands it to the browser through a Blob URL
  that is revoked at once; a `422 export_too_large` is shown as the problem it is, and nothing is downloaded.
- *Whitespace.* The components that build sentences from text and elements (`preserveWhitespaces: true`) keep their spaces, so that "Set by alice on …" reads as words.
- Files: [vulnerabilities-api.ts](../../web/src/app/api/vulnerabilities-api.ts) (`VulnerabilitiesApi`, `HttpVulnerabilitiesApi`, the generated types, the filter and sort vocabularies),
  [fakes-vulnerabilities.ts](../../web/src/app/api/testing/fakes-vulnerabilities.ts) (`FakeVulnerabilitiesApi`: the filters and sorts of the list, the `ETag` and its 412, the transitions of
  R-VULN-013, the block rule; an unconfigured version report answers 503 like the operation does until the scanning is wired),
  [problem-messages-vulnerability.ts](../../web/src/app/core/http/problem-messages-vulnerability.ts), the styles in [_vulnerabilities.scss](../../web/src/styles/_vulnerabilities.scss), the route in
  [app.routes.ts](../../web/src/app/app.routes.ts), the entry in [navigation.ts](../../web/src/app/core/navigation.ts), the help topic in [help-topics.ts](../../web/src/app/core/help-topics.ts).
  Specs: [vulnerability-report.spec.ts](../../web/src/app/features/vulnerabilities/vulnerability-report.spec.ts) (counts, links, columns, sort, chips, filters, banner, trend, selection,
  bulk, export, navigation), [vulnerability-finding.spec.ts](../../web/src/app/features/vulnerabilities/vulnerability-finding.spec.ts) (the facts, the plain-text advisory, the references,
  block, lift, dismiss, a stale tag, the absent controls), [vulnerability-pages.spec.ts](../../web/src/app/features/vulnerabilities/vulnerability-pages.spec.ts) (advisory, sources, the package
  tab, the badges, the header), [vulnerabilities-api.spec.ts](../../web/src/app/api/vulnerabilities-api.spec.ts) (the requests), and the screens in `app.routes.spec.ts`.
- *Dashboard specs.* [security-dashboard.spec.ts](../../web/src/app/features/vulnerabilities/security-dashboard.spec.ts) (the project link, the
  project filter through the list, the counts and the trend and the line that says what they cover, no form above the list, the search's
  identifier and text, the drawer's projects, links below `/security`, the triage controls with and without the capability, the section
  in the navigation, the Admin button, the guard, the help topic and the routes), [app.spec.ts](../../web/src/app/app.spec.ts) and
  [app.routes.spec.ts](../../web/src/app/app.routes.spec.ts) (the side bar, the trail, the not-found page),
  [admin-home.spec.ts](../../web/src/app/core/admin-home.spec.ts) (where the admin area starts),
  [16-security-dashboard.spec.ts](../../web/e2e/vuln/16-security-dashboard.spec.ts) (two projects, an alias pasted in lower case, the project ticked
  in the drawer, the counts, a finding opened below `/security`, the old address gone, and an auditor who is a member of no project
  reaching it from the side bar and triaging; axe in both schemes). Like journey 15 it needs `QUADER_E2E_VULN=1` and the scatter profile; it has not run
  against a backend yet.
- *Browser journeys.* [15-vulnerabilities.spec.ts](../../web/e2e/vuln/15-vulnerabilities.spec.ts) (own config [playwright.vuln.config.ts](../../web/e2e/playwright.vuln.config.ts), because it needs the
  scanning against the test advisory source) writes the journeys of R-VULN-022 and R-VULN-023; the e2e wave runs them ([e2e.md](e2e.md#browser-journeys)). They have not run against a backend
  yet. The built UI was checked in Chromium against a mocked API with axe (`color-contrast` included) in the light and the dark scheme and in German: no serious or critical violation on the
  report, the table form of the trend, a blocked finding, the triage dialog, the advisory, the sources and the package tab; the page does not scroll sideways at 390 CSS px.

## Upstream registries

The admin area's page of the well-known repositories of the built-in project `upstream` (R-UI-187, R-UI-188) and what the rest of
the app shows of the project (R-UI-189 to R-UI-191, Q-UI-837). The API is `UpstreamApi` ([upstream-api.ts](../../web/src/app/api/upstream-api.ts),
the operations of R-API-083, among them the read of a format's presets for whoever writes a member list (`listForFormat`,
Q-API-364), and the two upstream tests of a repository of the project), its fake `FakeUpstreamApi` with `upstreamFixture()`, the
twelve presets of the fake catalog and `scanner-trivy` as the reconcile stores them (off, at the default level Private;
[fakes-upstream.ts](../../web/src/app/api/testing/fakes-upstream.ts)); the list answers the counts of the listing virtual
repositories with the first three names, every other answer up to 100 names (`listedByNames`, Q-API-363), and what each holds
(`storedFiles`, `storedBytes`), which the column **Status** reads (`upstream-status.ts`).

| File | Responsibility |
|---|---|
| [features/upstream/upstream.routes.ts](../../web/src/app/features/upstream/upstream.routes.ts) | `/admin/upstream` and `/admin/upstream/:key`, the entry **Upstream registries** after **Repositories** of `NAV_AREAS` (`repositories:read-config`, icon `cloud_download`, Q-UI-838) and the manual page `admin/upstream-registries` of `HELP_TOPICS` |
| [registry-presets.ts](../../web/src/app/features/upstream/registry-presets.ts), [registry-preset-dialog.ts](../../web/src/app/features/upstream/registry-preset-dialog.ts) | **Registries of this installation** between the two tables of the list (R-UI-195, Q-UI-906): `UpstreamApi.registryPresets` with its `ETag`, a group row per format in the catalog's order, the address under the name and the further hosts; for `repositories:write-config` **Add registry**, **Edit** and **Remove**, each sending the whole list with `If-Match` (`setRegistryPresets`); the dialog has the format, the name, the URL and the hosts editor and no credential field, shows a field error of `/presets/<index>/…` at its field and stays open; a 412 reads the list again |
| [upstream-registries.ts](../../web/src/app/features/upstream/upstream-registries.ts) | The list: the header with the number of the presets, **Set visibility of all** and **Switch all on** (disabled with "Every registry is on.", or while only registries are off that are switched on in their row alone), the search `?q=` in the browser, one data table with a group row per format (`tr.group-row`, a `th scope="rowgroup"`) in the API's catalog order, a row's switch (`[role="switch"]` named "Switch on <name>"), its level (an inline select named "Visibility of <name>", Q-UI-839) with a refusal under it, **Status**, **Virtual** (the listing virtual repositories' count), **Size** (`storedBytes`, `formatSize`, the exact bytes as its title) and **Details**, every column but the registry at the row's end (`TableColumn.end`); where the table would stack, the cards after it (`.registry-cards`, a `ul role="list"` per format named by its head with `cardsOnCount`, the status in words of `cardStatus`, no **Details**), shown by the table's class `stacked` (`stackedElsewhere`, Q-UI-2271), so a walk finds a control by `:visible`; live every 30 s, a read a write overtook dropped; **System repositories** under it, the unit `repo.system.heading` of the project's page (Q-UI-900). A reader sees words |
| [upstream-registry.ts](../../web/src/app/features/upstream/upstream-registry.ts), `.html`, `.scss` | One registry: the header with the format, `upstream/<key>`, the badge **Upstream registry** and **Open repository**; **State and visibility**, **Address** (the URL, the further hosts, a Debian archive's keys by user ID and created date with the fold **Replace the keys**, `<quader-archive-keys>` of [archive-keys.ts](../../web/src/app/shared/archive-keys.ts), **Differs from Quader's** and the reset), **Account** (with **Test connection**: the saved repository while nothing changed, else the typed values) and the closed **Details**, with **Virtual** (the count in projects, each named virtual repository as a link to its settings and the number of the others), **Size** (`storedBytes`, `formatSize`, the exact bytes as its title) and the repository's document, read for its dates when Details is first opened. The address and the account take the loaded `ETag`. For `clamav` the section **ClamAV definition updates**: freshclam's lines and scripts of [clamav-setup.ts](../../web/src/app/features/upstream/clamav-setup.ts), each a `<quader-client-command class="column" [content]>` as wide as the section, no address field (R-UI-188) |
| [upstream-actions.ts](../../web/src/app/features/upstream/upstream-actions.ts) | The writes of both pages and their questions: switching off a listed registry ("3 virtual repositories in 2 projects list it."), Public (the owner's sentence), an archive of old releases switched on ("Releases that no longer get security updates."), Switch all on with the names it switches on (`switchedOnAlone` is what it leaves off), and the dialog **Set visibility of all** |
| [account-again-dialog.ts](../../web/src/app/features/upstream/account-again-dialog.ts), [upstream-account.ts](../../web/src/app/features/upstream/upstream-account.ts) | The question of a new address that moves the hosts of a stored account (enter it again, or remove it), and `credentialHostsOf` |
| [upstream-status.ts](../../web/src/app/features/upstream/upstream-status.ts) | `<quader-upstream-status>`: the symbols of the column **Status** (the Bastion's tower, `link_off`, `inventory_2`), each a focusable image with its sentence as name and tooltip; on the registry's page without the tower |
| [upstream-words.ts](../../web/src/app/features/upstream/upstream-words.ts) | Every word of a state, a placeholder's sentence (Q-UI-833), the private notes and the cards' status lines, for the pages, the member editor and the repository list |
| [shared/ui/switch.ts](../../web/src/app/shared/ui/switch.ts) | `<quader-switch>` ([the style guide](ui-style-guide.md#forms)) |

What the rest of the app does with the project (recognised by its key, `core/upstream-project.ts`): the lists of projects keep it
first (`upstreamFirst`: the start page, the switcher's matches, the security dashboard's and the usage
overview's project filters, the limits' projects; not **Recently opened**, the switcher's recent ones or the search's results), its
mark is the arrow, its level the en dash with no icon (`<quader-project-level>`, also in the search's **Projects** and the switcher's
head, Q-UI-844), the start page shows **Built-in** with no members and, in the administrator's columns, no Owners; its side bar has no
**Access** and no **Settings** (`projectEntries`); its repository list has no **New repository**, its rows that are off say **Off**
or **No longer offered** (the latter for a caller with `repositories:read-config`, read from `listUpstreamRepositories`), no row of it offers
**Delete**, and its system repositories stand below it in the section **System repositories** (R-UI-192); the content page of a retired registry
says **No longer offered** in place of **Disabled**, with the sentence of its admin page (`retiredSentence` of
[upstream-words.ts](../../web/src/app/features/upstream/upstream-words.ts)) under its header, for the same caller (`getUpstreamRepository`,
read only while the repository is disabled); nothing is created in it or moved into it (the project selects of
the creation form and of a move leave it out). Its description under a title, on the start page and in the search's **Projects** is the UI's localized sentence
(`projectDescription`, Q-UI-895), and each of its repositories' names the UI's words by key wherever a screen shows it
(`repositoryDescription`, `wellKnownName`; the admin item's where `HttpUpstreamApi` reads it, R-UI-272). `scanner-trivy` and `clamav` (`isSystemRepository`): their settings pages state the fixed level in
one sentence; no screen offers **Set up client** for them (`setupCommands` is `null`: their row, their content page, the guides, a
package's install panel, Q-UI-896), and their page `…/setup`, opened by its address, says which of Quader's work reads them and asks
the server for no snippet (`data-testid="setup-system"`). Beyond the project's page (R-UI-193): no address, download or command of one is offered anywhere (the admin list's copy, a file's **Download**, address and curl, a folder's copy, the address of **Details**, an opened row's command, the install panel, a version's **Download**, Q-UI-898), and where one stood a sentence says why (`systemClientSentence`, Q-UI-899); they are left out of the guides, the exposure rule editor's select, the security dashboard's repository filters and the suggestions of **Explain for a repository**, a set filter or rule keeping its own (Q-UI-901); the admin list, the top bar's suggestions and the search's results mark them **System** (`systemBadge`, Q-UI-902); **Recently opened** lists them as any visit. The form of a new remote says under the presets that the chosen registry is offered
(`data-testid="upstream-central"`, R-UI-191), with a link to the creation form at `?class=virtual` (Q-UI-843).

*Tests.* [upstream-registries.spec.ts](../../web/src/app/features/upstream/upstream-registries.spec.ts) (R-UI-187),
[registry-presets.spec.ts](../../web/src/app/features/upstream/registry-presets.spec.ts) (R-UI-195),
[upstream-registry.spec.ts](../../web/src/app/features/upstream/upstream-registry.spec.ts) (R-UI-188),
[upstream-project.spec.ts](../../web/src/app/features/upstream/upstream-project.spec.ts) (R-UI-190, R-UI-191, Q-UI-837), the R-UI-189
block of [virtual-members.spec.ts](../../web/src/app/features/repositories/virtual-members.spec.ts),
[switch.spec.ts](../../web/src/app/shared/ui/switch.spec.ts) and [upstream-project.spec.ts](../../web/src/app/core/upstream-project.spec.ts)
(also `systemRepositoryNames`, `projectDescription` and `setupCommands` of a system repository), about 2 s together;
[system-repositories.spec.ts](../../web/src/app/features/repositories/system-repositories.spec.ts) (R-UI-192, Q-UI-891 to Q-UI-894: the
project's page through the router, with its query; R-UI-190: a retired registry's badge for an administrator and for a reader) and the R-UI-192
and R-UI-190 cases of [repository-content.spec.ts](../../web/src/app/features/repositories/content/repository-content.spec.ts) (Q-UI-896; a
retired registry's badge and sentence), about 0.7 s; the R-UI-193 cases of
those two, of `core/upstream-project.spec.ts`, `version-command.spec.ts`, `package-version.spec.ts`, `guides.spec.ts`, `endpoints.spec.ts`,
`security-dashboard.spec.ts`, `malware-finds.spec.ts`, `usage.spec.ts`, `search-field.spec.ts` and `search-results.spec.ts`, about 1 s together. No
browser journey: every criterion is shown in the component tier. The renders ([screens.ts](../../web/e2e/renders/screens.ts)) take the
admin area's list of the registries, a Debian archive's page and `scanner-trivy`'s page (`admin-upstream…`), and the project's page Repositories as the
administrator, closed, opened and with a search for `trivy` (`repositories-upstream`), and as the plain user, who reads the registries
that are on and no system repository (`repositories-upstream-plain`); for R-UI-193 the list of every project's repositories filtered to
`upstream` with its menu open (`all-repositories-upstream`), the page of a file of `clamav` (`files-system`: the profile scans nothing, so the walk routes the
item's answer in the browser), the search's results for `upstream` (`search-system`) and the suggestions for `scanner`
(`search-field-system`), each as the administrator; the seed switches four registries on for them
(`switchedOnRegistries` of [seed.ts](../../web/e2e/renders/seed.ts)).

## The malware screens

The settings page of the malware scanning in the admin area (R-MAL-023), the page **Malware** under Security audit (`/security/malware`, Q-UI-1005) with the release
(R-MAL-025), the fact of a file and the banner of a version (R-MAL-024) and a repository's section **Malware scan** (R-MAL-020). The
files, the decisions and the tests are on [malware.md](malware.md#the-screens-package-4). Two things the rest of the app does with
them: the side bar's entry and the repository's section read `getMalwareSwitch` once per page load through `MalwareSwitchStore` and
are hidden until it answers that the scanning is on (Q-UI-874), and the malware finds are a page of their own under the side bar's
**Security audit**, beside the security dashboard and the signatures (Q-UI-1005). The settings page reads the scan controller through
`MalwareApi.controller()` and shows it with `<quader-malware-controller>` ([malware-controller.ts](../../web/src/app/features/settings/malware-controller.ts):
the line, the paused and resting replicas, `replicaAdvice`, the lanes and the folded queue, R-UI-257), reads the scanner replicas through
`SystemApi.scanners()` and shows the rows of `malware-scanner-clamav` with the shared `<quader-scanner-replicas kind="clamav">` under it,
whose **Working on** names a call by the queue's file through `callItems`, else "A file" with its SHA-256 behind the button ([shared/scanner](../../web/src/app/shared/scanner/scanner-replicas.ts),
R-OPS-048, Q-UI-897, Q-UI-1527); both are read again every 15 s while the controller runs (`CONTROLLER_RUNNING_MS`), every 30 s otherwise.
The rescan settings are `<quader-malware-rescans>` ([malware-rescans.ts](../../web/src/app/features/settings/malware-rescans.ts): fields of
days, `daysToHours`, a merge patch of the changed members with `If-Match`, Q-UI-1530). The page **Malware** puts
`<quader-malware-coverage>` ([malware-coverage.ts](../../web/src/app/features/vulnerabilities/malware-coverage.ts), `MalwareApi.coverage()`,
Q-UI-1531, Q-UI-1532) above the finds. The renders answer the controller and the coverage in the browser from
[malware-controller.ts](../../web/e2e/renders/malware-controller.ts) of the renders: the profile runs no scanner, so its controller never runs.

## The download links screens

The section **Download links** of **Admin area › Settings › Storage** (R-UI-200, [download-links-section.ts](../../web/src/app/features/settings/storage/download-links-section.ts))
and a repository's section **Download links** (R-UI-201, [repository-download-links.ts](../../web/src/app/features/repositories/repository-download-links.ts));
the files, the decisions and the tests are on [download-links.md](download-links.md#package-3-as-built). The page names the formats its
switch reaches from the `routes` of its answer and their display names from `GET /api/v1/formats`, so a format that declares later needs no
change of the page. The section reads `getDownloadLinkSwitch` once per page load through `DownloadLinksSwitchStore` and stands on every
repository but a system one, usable while the installation's switch is off and disabled with its reason only where not every client of
the format checks a digest (Q-UI-956). Every connection, an encrypted one too, has its public address and its test link under **Details**: an
encrypted connection's is where a Bastion's direct reads go (Q-UI-958); the fragment `details`, which the Bastions screen links with, opens
**Details**. The renders'
walks (`storageSettings`, `downloadLinksSection` of [screens.ts](../../web/e2e/renders/screens.ts)) change the answers in the browser for the
states the profile's one connection cannot hold: several connections, an encrypted one and its test link, a failed link check, none that can serve.

## The signatures screens

Stage 1 of [signatures.md](../spec/signatures.md) (R-SIG-035 to R-SIG-038, R-SIG-040; decisions Q-SIG-124 to Q-SIG-130) and the screens of
stage 3's gate (R-SIG-074; Q-SIG-223 to Q-SIG-232, [developer/signatures.md](signatures.md#stage-3-package-3-the-screens-built)). The API is
`SignaturesApi` ([signatures-api.ts](../../web/src/app/api/signatures-api.ts)), its fake [fakes-signatures.ts](../../web/src/app/api/testing/fakes-signatures.ts).

| What | Where |
|---|---|
| The words of every state, role, scheme, reason, anchor and origin, one place for every screen | [shared/signatures/signature-words.ts](../../web/src/app/views/signatures/signature-words.ts) |
| A publisher statement in words (R-SIG-083): **Published from** with its repository's link, the sentence of each verdict, the state of a publisher not compared | [publisher-words.ts](../../web/src/app/views/signatures/publisher-words.ts) |
| The badge `<quader-signature-badge [state] [reason] [stale]>`: draws the four states of R-SIG-009 (green only for the verified ones), an untrusted one with its reason, a required input (Q-SIG-8370), nothing for the other four, which the details say in words (Q-SIG-36110) | [signature-badge.ts](../../web/src/app/views/signatures/signature-badge.ts) |
| The details `<quader-signature-report [report] [format] [level]>` of a version's repository or a file: the state's sentence, the origin, each signature with **Published from** where a publisher statement holds it and a fold **Technical details**, Debian's covering releases, an image's **Attestations and SBOMs**, and what this installation signed itself (stage 2: its npm signature, its receipt as a block under **Attestations**); the kinds a format knows come from `signatureKinds` of the format descriptor | [signature-report.ts](../../web/src/app/views/signatures/signature-report.ts), `.html`, `.scss` |
| The version list's badge (the row's member `signatures`; an image's row in both lists by content, `<quader-image-tags>`), the version page's header badge, its column **Signature** of Files (PyPI's table of files too, R-PYPI-030) and its tab **Signatures** | [package-detail-view.html](../../web/src/app/views/packages/package-detail-view.html), [package-version.ts](../../web/src/app/features/packages/package-version.ts), [version-signatures.ts](../../web/src/app/views/packages/version-signatures.ts) |
| A file's fact **Signature**, its section **Signatures** read on opening, a generic signature file's **Signature of** | [repository-file.ts](../../web/src/app/features/repositories/content/repository-file.ts) |
| **Admin area › Settings › Signatures**, the anchors' table and the dialogs **Add trust anchor** and **Block signer** | [signature-settings.ts](../../web/src/app/features/settings/signature-settings.ts), [anchor-table.ts](../../web/src/app/shared/signatures/anchor-table.ts), [anchor-dialog.ts](../../web/src/app/shared/signatures/anchor-dialog.ts), [block-dialog.ts](../../web/src/app/shared/signatures/block-dialog.ts) |
| The section **Signing identity** of that page (stage 2, R-SIG-056): its states, the dialogs of the key request, the certificate and the import, and the words of R-SIG-045's checks; its API is `SigningApi` ([signing-api.ts](../../web/src/app/api/signing-api.ts)) | [signing-identity.ts](../../web/src/app/features/settings/signing-identity.ts), [signing-dialogs.ts](../../web/src/app/features/settings/signing-dialogs.ts), [signing-words.ts](../../web/src/app/shared/signatures/signing-words.ts); [developer/signatures.md](signatures.md#package-4-the-section-signing-identity-built) |
| A project's section **Trust anchors** | [project-signature-anchors.ts](../../web/src/app/features/projects/project-signature-anchors.ts) |
| The page **Signatures** under Security audit (`/security/signatures`, Q-UI-1005) | [signature-findings.ts](../../web/src/app/features/vulnerabilities/signature-findings.ts) |
| A repository's section **Signatures**: the gate (`signatures.onlyVerified`, `signatures.anchors`) with its preview and its question, and a remote's fetch (`signatures.fetch`) | [repository-signatures.ts](../../web/src/app/features/repositories/repository-signatures.ts), [signature-gate-order.ts](../../web/src/app/features/repositories/signature-gate-order.ts) |
| The gate's block above a repository's signatures, the banner of a refused version, "Refused here", **Release for this repository** and **Withdraw release** | [signature-gate.ts](../../web/src/app/views/signatures/signature-gate.ts), [gate-release-dialog.ts](../../web/src/app/shared/signatures/gate-release-dialog.ts), [gate-releases.ts](../../web/src/app/shared/signatures/gate-releases.ts), [gate-words.ts](../../web/src/app/views/signatures/gate-words.ts) |
| The dashboard's **Refused downloads** and **Releases** | [signature-refusals.ts](../../web/src/app/features/vulnerabilities/signature-refusals.ts), [signature-releases.ts](../../web/src/app/features/vulnerabilities/signature-releases.ts) |
| The refusals of the operations (`secret_material`, `anchor_exists`, `anchor_limit_reached`, `anchor_managed`, `project_anchors_disabled`, `block_exists`, and the signing identity's eight of R-SIG-055) | [problem-messages-signatures.ts](../../web/src/app/core/http/problem-messages-signatures.ts) |

**Renders.** No signing key exists in the profile, so the seed ([renders/signatures.ts](../../web/e2e/renders/signatures.ts)) adds the
anchors (material made once and committed as public data, [signature-material.ts](../../web/e2e/renders/signature-material.ts)), the switch
and a block through the API, uploads a generic file with three signature files, and writes the signatures with their verdicts and trust
rows under the current anchor epoch into the database, after the advisories' sync, so that the worker's jobs have nothing left to do with
them. The screens: `package-version-signatures` (every state of `chart-render-kit`), `package-version-signatures-oci`, `files-signatures`,
`admin-settings-signatures` (each form, the switch off, a failed refresh of the root, the signatures off), `project-settings-anchors`,
`security-signatures`, `repository-settings-signatures` and `-docker-hub` (as saved, and with the gate on and the fetch off, unsaved); the
lists that gained the badge render it from the same seed.
`admin-settings-signing` renders the section **Signing identity** as the administrator (the form of the key request with its More options)
and as the auditor: a key request shown, an upload that expires in 12 days with two previous identities, the Helm values' identity, and
the Helm values with a refused pair. The profile has no identity, so these states are its real answer changed in the browser
([renders/signing.ts](../../web/e2e/renders/signing.ts), Q-SIG-175), and the seed writes no row of `signing_identities`. The gate (R-SIG-074):
`repository-settings-signature-gate` (the gate off as the profile answers it, the question before switching on with a preview of thousands,
any anchor, chosen anchors with a removed one, the checks off; as the Owner and the administrator), `setup-signature-gate`,
`package-version-signature-refused` (the banner, the tab, the release's dialog and a released version for the administrator),
`package-version-signature-gate-oci`, `files-signature-refused`, `security-signature-refusals` and the states `impact` and `block-impact` of
`admin-settings-signatures`; the profile gates no repository, so every state but the first is its answer changed in the browser, and no row
is written by SQL. A Debian repository's section is in `repository-settings-deb`, and every screen that opens a repository's sections shows
the gate off with the profile's real preview. They add 31 states, 186 pictures, to the layout job: about 270 s of a browser (measured on 2026-11-22 on a shared machine), about 90 s
at its three workers. Quader's own signatures at an artifact (stage 2, R-SIG-056's second half, Q-SIG-237): the profile signs nothing, so
[renders/receipts.ts](../../web/e2e/renders/receipts.ts) changes the real signatures answers in the browser: the state `issued` of
`package-version-signatures` (the local npm version with npmjs's signature replaced by Quader's and its receipt beside the provenance, the
receipt's fold opened), the state `receipt` of `package-version-signatures-oci` (a referrer), its state `untrusted` (the image with an older
cosign signature, whose receipt is served through the API with the reason), and the state `details` of `files-signatures` (the receipt beside
the three signature files); the section's backlog line is in the states `upload` (busy) and `helm` (idle) of `admin-settings-signing`. Two
states, 12 pictures, more.
Why a signature is not verified (Q-SIG-8370) stands on the seed's own rows, not on a changed answer: `portal/web` 1.3.1 is past the end
date its signer set and 1.3.0 is signed by the blocked identity, in the rows of `package-oci` and `repository-oci-signed`; the state
`expired` of `package-version-signatures-oci` is 1.3.1's page, that of `bastion-files-file-signatures` a public file's, and
`package-version-signatures-untrusted-files` is a blocked version's files.

**Tests** (Vitest, about 2.5 s for the four spec files of stage 1 together, about 0.3 s for the section's and about 0.4 s for the gate's, data
of the fakes): [repository-signature-gate.spec.ts](../../web/src/app/features/repositories/repository-signature-gate.spec.ts), [signatures.spec.ts](../../web/src/app/shared/signatures/signatures.spec.ts),
[signature-settings.spec.ts](../../web/src/app/features/settings/signature-settings.spec.ts),
[signing-identity.spec.ts](../../web/src/app/features/settings/signing-identity.spec.ts),
[version-signatures.spec.ts](../../web/src/app/features/packages/version-signatures.spec.ts),
[repository-signatures.spec.ts](../../web/src/app/features/repositories/repository-signatures.spec.ts).

## The usage and download limits screens

`features/limits/` (the admin area's **Download limits**, the rule table of every place, the profile editor, the sections of a
project's and a repository's settings) and `features/usage/` (the usage overview, a caller's page, the profile's tab **Usage**) read
the API through `LimitsApi` (R-UI-177 to R-UI-186). The files, the hand-written shapes and the component placed later on the service
account's page are on [usage-and-limits.md](usage-and-limits.md#the-screens). A download link that a limit may refuse carries
`quaderDownload` ([download-link.ts](../../web/src/app/shared/download-link.ts)).

## The cleanup screens

The cleanup rules of [cleanup.md](cleanup.md) (api-and-ui.md R-UI-282) in [features/cleanup/](../../web/src/app/features/cleanup/):

| File | Responsibility |
|---|---|
| `cleanup-model.ts` | Pure: the conditions a format offers (`capsOf`), a rule and a run in words, why a run kept a version (`keptReasonText`) and the name of a commit, an image's commit tag in the words of the image's screens (`itemVersion`), the editor's draft and the input it sends, the draft's own problems |
| `repository-cleanup.ts` | The tab **Cleanup** of a repository (`…/cleanup`, a tab of [repository-content](../../web/src/app/features/repositories/content/repository-content.ts)) |
| `cleanup-rule-page.ts` / `.html` | A rule's page, of a repository and of the instance: preview, run, a run's details with what it kept (`readDetail`, Q-UI-2136), the scheduled versions, runs, a person's exceptions |
| `cleanup-rule-editor.ts` / `.html` | The editor; a Conan rule's revisions stand in **Advanced settings** (`caps().revisions`, `REVISION_FORMATS`; Q-CONAN-10510); **Preview** asks the engine's preview of an unsaved rule, nothing stored (Q-UI-1703, Q-STOR-554) |
| `cleanup-admin.ts` | **Admin area › Settings › Cleanup rules** (`/admin/cleanup`, the role `admin`, the nav entry's `role`) |
| `cleanup-tables.ts` | The tables of rules, runs (with **Details**), scheduled versions and exceptions every page shares, and a run's kept versions with why (`CleanupKept`) |
| `cleanup-remote-note.ts` | The note of a remote's cache the tab, a rule's page and the editor share, with a mirror's next pass and its link to `#mirror` (`CleanupRemoteNote`) |
| `cleanup-acts.ts` | The questions with numbers before a deletion, and a preview an act waits for |
| `cleanup.states.spec.ts` | The state `cleanup-run-kept`: a preview's kept versions, one of every reason kind |

The badge **Deletion scheduled** is a view ([views/packages/cleanup-badge.ts](../../web/src/app/views/packages/cleanup-badge.ts)) on a version's
list, its page and each of its repositories there, a Conan version's recipe revision on its tab **Revisions**, a file's page and its folder's
rows, a package's file with a link to its version (Q-UI-2143); its **Keep** and the rule's link are the place `CLEANUP_MARK_ACTS` of `views/acts.ts`
([cleanup-mark-acts.ts](../../web/src/app/features/packages/cleanup-mark-acts.ts), decided in the mark's `repository`, Q-UI-2153), which the
package pages and a repository's page provide. The API is
[cleanup-api.ts](../../web/src/app/api/cleanup-api.ts), its fake `api/testing/fakes-cleanup.ts`; the render seed's rules and runs are
[e2e/renders/cleanup.ts](../../web/e2e/renders/cleanup.ts), a Conan rule's
[conan-cleanup.ts](../../web/e2e/renders/conan-cleanup.ts). A setting whose empty value follows the installation (a local OCI repository's
retention of untagged images) is drawn by [inherited-setting.ts](../../web/src/app/features/repositories/inherited-setting.ts) (Q-UI-1705).

## The storage quotas

The storage quotas of [quota.md](quota.md) (storage.md R-STOR-029) on the screens:

| File | Responsibility |
|---|---|
| [shared/quota/](../../web/src/app/shared/quota/) | The figures in words and tones (warning from 80 %, danger at 100 %), the size field with its unit, the list cell with its meter |
| [project-storage-quota.ts](../../web/src/app/features/projects/project-storage-quota.ts) | Project settings: Size against the quota, the reached line with the cached bytes of the project's remotes, the closed section **Storage quota** for `limits:write` |
| [repository-storage-quota.ts](../../web/src/app/features/repositories/repository-storage-quota.ts) | A local repository's settings: the closed section **Storage quota** (writes `storage.quota`) |
| [repository-quota-notice.ts](../../web/src/app/features/repositories/content/repository-quota-notice.ts) | The repository page's line from 80 % of the repository's or (for members) the project's quota, with the bytes its scheduled deletions free and the link to **Cleanup** |

The API is [storage-quota-api.ts](../../web/src/app/api/storage-quota-api.ts), its fake `api/testing/fakes-storage-quota.ts`; the
refusal's sentence of an upload dialog is `quota_exceeded` in [problem-messages.ts](../../web/src/app/core/http/problem-messages.ts).
The render seed [e2e/renders/quotas.ts](../../web/e2e/renders/quotas.ts) clears every quota before the seed's uploads and sets them last
against the sizes of `sizes.ts`: web-frontend 85 %, platform 27 %, customer-portal-release-delivery over its quota through its remote
`npm-cache` (23.8 GiB cached), npm-internal its own quota at 89 %; its screens are `project-settings-quota`,
`project-settings-quota-reached`, `repository-settings-quota`, `repository-quota-notice` (with its states near, scheduled and
reached), `repository-quota-notice-project` and `files-upload-quota`.

## The storage page

**Admin area › Settings › Storage** (R-UI-262 to R-UI-265, [ADR-316](../decisions.md#adr-316--one-page-for-the-stored-content-the-tab-storage-of-system-status-goes))
lives in [features/settings/storage/](../../web/src/app/features/settings/storage/); the tab Storage of System status it replaced is gone.

| File | Responsibility |
|---|---|
| [storage-page.ts](../../web/src/app/features/settings/storage/storage-page.ts), `.html`, `.scss` | The page: the header's period (the address's `period`, `periodOf`, Q-UI-1602) and its line of the figures with **Count now**, the summary, the five sections, the section Download links; the reads (overview and history of the period, connections, damaged blobs, the root key's ring, and the two lists' own) and their cadence (`live()`, 30 s, 3 s while a run it started runs, Q-UI-1583); the runs of `storage-summary`, `storage-reconcile` and `scrub` (per connection) and their jobs |
| [storage-summary.ts](../../web/src/app/features/settings/storage/storage-summary.ts), `.scss` | `<quader-storage-summary>`: the six tiles from `StorageOverview`, full on the page and `compact` on the dashboard's card (R-UI-266); a tile with a section is a link with the section as the fragment |
| [storage-model.ts](../../web/src/app/features/settings/storage/storage-model.ts) | Pure helpers: a state's word and tone (B.14, `tileWord`, `tileTone`), a connection's state, role, use against its capacity, share in Quader's format and keys, the server-side encryption applied against the configured (`appliedSse`, Q-UI-1610), the backlog's age, and the list "What Quader encrypts" (Q-UI-1588, H-2432). It picks the words of the server's states and derives no state of its own (Q-STOR-505) |
| [storage-history.ts](../../web/src/app/features/settings/storage/storage-history.ts) | Pure helpers of the history (R-UI-265): a period's words, a duration, a problem's kind, a finding's source, reason and state, a period's sums per connection, and a cell's and a strip's summary (Q-UI-1600, Q-UI-1601) |
| [connections-section.ts](../../web/src/app/features/settings/storage/connections-section.ts), `.html` | **Connections**: the table and a row's fold with every key's name (Q-UI-1585) |
| [availability-section.ts](../../web/src/app/features/settings/storage/availability-section.ts), `.html` | **Availability**: the target, the bar of copies per blob, the loss line, the table per connection, **Run the reconciliation now** |
| [damaged-blobs.ts](../../web/src/app/features/settings/storage/damaged-blobs.ts) | The blobs no connection holds whole, a closed section of Availability while there is one, with **Check again** |
| [encryption-section.ts](../../web/src/app/features/settings/storage/encryption-section.ts), `.html` | **Encryption**: Quader against the object store per connection (configured and applied, Q-UI-1584, Q-UI-1610), the storage keys, what Quader encrypts, the root key |
| [integrity-section.ts](../../web/src/app/features/settings/storage/integrity-section.ts), `.html` | **Integrity** (R-UI-265): the checks as marks (`checkMarks`, Q-UI-1611), the scrub's coverage with **Scrub now**, the damaged copies of the period, and the list of findings |
| [findings-list.ts](../../web/src/app/features/settings/storage/findings-list.ts) | `<quader-storage-findings>`: the findings of the period (`PagedResource`, Open \| All, Q-UI-1603) with the row menu **Check again** and **Acknowledge** (Q-UI-1606) |
| [acknowledge-dialog.ts](../../web/src/app/features/settings/storage/acknowledge-dialog.ts) | The acknowledge dialog with its optional note (Q-UI-1607) |
| [deletions-section.ts](../../web/src/app/features/settings/storage/deletions-section.ts) | `<quader-storage-deletions>`: the deletion pause's notice `#deletions` above the figures while it is set (since, why through `pauseReason`, what waits through `pauseWaiting`), **Resume deletions** for an instance administrator (Q-UI-1830, Q-BAK-130) |
| [resume-deletions-dialog.ts](../../web/src/app/features/settings/storage/resume-deletions-dialog.ts) | The confirmation of **Resume deletions**: the pause's facts, the condition, the request with the spinner, a refusal kept in the dialog |
| [problems-section.ts](../../web/src/app/features/settings/storage/problems-section.ts), `.html` | **Problems** (R-UI-265): a strip per connection, the axis of the period, and the list of problems (`PagedResource`, Q-UI-1605) |
| [timeline.ts](../../web/src/app/features/settings/storage/timeline.ts) | `<quader-storage-timeline>`: a connection's cells, each a button with its summary (Q-UI-1600), or `compact`, one image of tones (the Connections table, Q-UI-1601) |
| [storage-meter.ts](../../web/src/app/features/settings/storage/storage-meter.ts) | `<quader-storage-meter>`, the bar of a share (Q-UI-1592) |
| [download-links-section.ts](../../web/src/app/features/settings/storage/download-links-section.ts), `.html` | R-UI-200's section Download links, moved unchanged (Q-UI-1590); it hands its settings to the page for the connections' marks Links and Bastion |
| [storage-sections.scss](../../web/src/app/features/settings/storage/storage-sections.scss) | The sections' shared styles |

- **The client** is [storage-api.ts](../../web/src/app/api/storage-api.ts) (`overview(period)`, `connections`, `history`, `problems` and
  `findings` (page fetchers), `acknowledge`, `damagedBlobs`, `recheck`) with its fake
  [fakes-storage.ts](../../web/src/app/api/testing/fakes-storage.ts) (`sampleOverview`, `sampleConnection`, `sampleHistory`, `sampleProblem`,
  `sampleFinding`); the runs go through `JobsApi`.
- **The period** is the address's `period` (none for 30 d); the overview and the history are `resource`s keyed by it, the two lists
  restart their traversal when it changes, so every section shows its load for a new period (R-UI-217).
- **The dashboard** ([dashboard.ts](../../web/src/app/features/system/dashboard.ts)) reads the overview once per refresh for a holder of
  `settings:read` and shows `<quader-storage-summary compact>` in its card Storage; `storageAlarm` words the instance bar from the
  overview's state of the connections (R-UI-266).
- **Tests**: [storage-page.spec.ts](../../web/src/app/features/settings/storage/storage-page.spec.ts),
  [storage-model.spec.ts](../../web/src/app/features/settings/storage/storage-model.spec.ts),
  [integrity-section.spec.ts](../../web/src/app/features/settings/storage/integrity-section.spec.ts),
  [problems-section.spec.ts](../../web/src/app/features/settings/storage/problems-section.spec.ts),
  [timeline.spec.ts](../../web/src/app/features/settings/storage/timeline.spec.ts),
  [storage-summary.spec.ts](../../web/src/app/features/settings/storage/storage-summary.spec.ts),
  [download-links-section.spec.ts](../../web/src/app/features/settings/storage/download-links-section.spec.ts) and the dashboard's spec.
- **Renders**: the profile runs one connection, so the walk `storagePage` of [screens.ts](../../web/e2e/renders/screens.ts) answers the
  overview, the list, the history and the two lists of the period in the browser with the fixtures of
  [storage.ts](../../web/e2e/renders/storage.ts): as the profile answers; one connection with a quiet period (`one`); the plan's two (one
  encrypted, one nearly full, one filling and unreachable on a replica) with the folds open, an outage a week ago and three repaired copies
  (`two`); six in every state with a detached one, the damaged blobs open, an open damaged copy no other copy held and refused uploads
  (`several-detached`); the acknowledge dialog (`acknowledge`); the period of 24 hours (`period-24h`). The history's fixtures keep the
  real answer's period and times (`historyFor`); `dashboardStorage` answers the card with the two. The screen
  `admin-settings-storage-links` walks the section Download links, `admin-settings-storage-read` is the auditor's page; the first two and
  the auditor's are rendered in German too.

## How to add a feature area

1. Create `web/src/app/features/<area>/` with a standalone component per screen (`Component` with
   `selector: 'quader-…'`, no NgModule).
2. Replace the placeholder in `<area>.routes.ts` with a `loadComponent` and keep the `$localize` title with its `@@route.<area>….title` id. A new area gets a
   `<area>.routes.ts` and one `loadChildren` entry in [app.routes.ts](../../web/src/app/app.routes.ts), behind `authGuard` unless it must work without a session.
3. Read server data through the service of `api/` (add `api/<family>-api.ts`: abstract class, DTO, HTTP implementation; the abstract
   class names its implementation in `@Injectable({ providedIn: 'root', useClass: forwardRef(() => Http…) })`, not `providers.ts`;
   add a fake to `api/testing/fakes.ts`, with an `@Injectable()` of its own: the unit tests fail on a class DI builds without one). Use the generated type when `schema.d.ts` has the operation. Shared state goes in an injectable store
   exposing read-only signals.
4. Create forms with an idempotency key from `newIdempotencyKey()` for creates and the loaded `ETag` for edits; show failures with `<quader-error-notice>`
   and field errors from `ApiError.fieldErrors` (`ErrorSummary` and `problemsAt` of `shared/field-errors.ts`). Forms use signals and native controls (Q-UI-14);
   read a resource's value with `valueOf(resource)` wherever the error state is shown next to it, because `resource.value()` throws in that state.
5. Add the navigation entry to `NAV_AREAS` in [core/navigation.ts](../../web/src/app/core/navigation.ts) with its icon and the capability that shows it, and `data: wrapper(<title>)` to the `loadChildren` route in `app.routes.ts` so that the breadcrumbs link the list from the detail screens.
6. Mark every text with `i18n`/`$localize`, run `make web-i18n`, add the German `<target>`s it names as missing to `messages.de.xlf`, extend the
   glossary, and run `make web-i18n-check` until it passes.
7. Write specs next to the code with the requirement ID in the test name, never a decision's number (a `Q-…` or an `ADR-…`; `npm run lint` refuses one), add the route to `SCREENS` in `app.routes.spec.ts` (heading, title and the axe check come with it),
   run `npm run lint` and `npm test`.
8. Every new route is a row of the route table of R-UI-003 in the same change: [app.route-table.spec.ts](../../web/src/app/app.route-table.spec.ts)
   loads every lazy area of the router, reads the table from `docs/spec/api-and-ui.md` (the builder's `text` loader) and fails for a route
   without a row, a row that is no route, and a row that says "not built" of a route the router has. A route of a new `UrlMatcher` is
   written in the test's `MATCHERS` as the table writes the segments it captures.

## What is not done yet

- The catalog services, `system/encryption`, `whoami`, `login-options`, `authz/me`, `authz/check` and `users/me/preferences` use the generated types (Q-UI-12).
- What the API lacks for the catalog screens, and the UI works around (Q-UI-15, Q-UI-18, Q-UI-19): the values of `ui.browser.page_size` and
  `ui.deploy.max_upload_bytes`; a creation time and a sort by creation on the repository summary view; a flag for
  formats with tags in the descriptor.
- The tree does not label the members of a virtual repository ("resolves from") or the cache of a remote one: the generic format has neither class (npm has both). Copy, move, properties and the trash can are P1.
- The repository settings forms cover the generic members and the format member rendered from the format's schema
  ([above](#the-repository-settings-form-rendered-from-the-formats-schema)). The creation form and the settings page have fields for the upstream of a remote repository (the presets, the URL, the authentication, the further hosts, the two cache periods, the offline switch on the settings page, "Test connection"; the limits, the integrity members and the source network are set through the API) and for the members and the deployment target of a virtual repository. A schema construct outside the rendered subset is shown, not edited.
- The session expiry warning of R-UI-002 (WCAG 2.2.1) is not built: it needs the session deadlines in an answer the UI can read (`whoami` shows `type: session` without an
  expiry; the timeouts are in `settings/auth`, which needs `settings:read`). The `reauthentication_required` dialog leads to `/login?...&reauth=1`; the identity, token,
  settings and policy editors and the catalog editors keep and restore their non-secret drafts (see above).
- The top bar has the search field (R-UI-095 to R-UI-099), the help link and the theme menu. A search over files is a P1 entry of R-UI-015 (the project is the context of the screens instead of a filter, see [Projects and delegated administration](#projects-and-delegated-administration)); the packages list and details (R-UI-006 to R-UI-009) are built against the contract and reuse the data table and the filter panel. The sidebar shows no version or footer text, because no API the browser may read carries the version.
- The jobs list of the system area (`/admin/system/jobs`) and the older tables of the detail screens (role bindings, group members, exposure rules, job table) still use their own `table.data` markup; they move to the data table when their screens are next touched.
- Forms: the identity, token, settings and policy forms use plain signals with `TextField` and `SelectField` (Q-UI-20), the catalog forms plain signals with native controls (Q-UI-14); in both the server's field errors by JSON pointer carry the validation, and the client checks only what saves a round trip. Signal Forms with validators derived from the OpenAPI constraints are not used.
- Browser-mode component tests and contract mocks. Of the Playwright tier, reflow at 320 CSS px, focus order across navigations, Firefox and WebKit, the client-setup journey with real `npm` and `dotnet` commands and the claim tester arrive with the screens and formats they need; the journeys of the M1 subset exist ([e2e.md](e2e.md#browser-journeys)).
- Local runs on a Node.js other than `web/.nvmrc` work only while the version satisfies `engines`; `make versions-check` names a mismatch.
- No package runs a script at its install ([web/.npmrc](../../web/.npmrc), `ignore-scripts`). `esbuild`, `lmdb`, `msgpackr-extract`,
  `@parcel/watcher` and, on macOS, `fsevents` have one; build, test and lint use the finished binaries their platform packages bring. A tool
  that needs its script fails the build and is then allowed by name
  ([Q-ARCH-140640](../spec/architecture.md#q-arch-140640--no-package-of-the-web-workspace-runs-a-script-while-it-is-installed)).
- Packages and client setup: the Owners and Builds tabs of the package page (P1), the native-exchange GitLab variant (R-NPM-022 is built, its variant in the dialog is not) and the Playwright journey with a real `npm install` (R-UI-016) are not built. The version combobox is a native input with a `datalist`, not an ARIA combobox.

## NuGet in the UI

R-UI-007, R-UI-018 and R-UI-019 need no NuGet screen (Q-UI-93 to Q-UI-95). What the format adds:

| Where | What |
|---|---|
| [clients.ts](../../web/src/app/features/setup/clients.ts) | The `nuget` entry of `FORMAT_CLIENTS` (`dotnet`, `nuget`, `visual-studio`) and the explanations by snippet id (`dotnet.configure.shell`, `dotnet.configure.powershell`, `<client>.configure.nugetconfig`, `nuget.configure.cmd`, `nuget.configure.powershell`, `dotnet.install`, `nuget.install`, `visual-studio.install.packagereference`, `dotnet.publish.shell`, `dotnet.publish.powershell`, `nuget.publish.cmd`, `nuget.publish.powershell`; pinned by `snippet-ids.fixture.ts`). An id the server sends that is not listed shows the snippet without a sentence |
| [version-metadata.ts](../../web/src/app/views/packages/version-metadata.ts) | The Details tab of the version page reads the NuGet members of `metadata`: `dependencyGroups` (`nugetDependencies`, a group per target framework), `authors` (string or list), `homepage`, `licenseUrl` (the licence's link on the facts line), `repositoryUrl`, `listed`, and the facts of `nugetFacts`. `listed: false` shows the banner |
| [fakes-packages.ts](../../web/src/app/api/testing/fakes-packages.ts) | `NUGET_REPOSITORIES`, the `Contoso.Logging` versions (one listed with a README and three frameworks, one unlisted) and `nugetSetup`, modelled on R-NUGET-026; it is not the output of the Go templates, so a change to the templates' ids or text is a change here and in `clients.ts` |
| [fakes-catalog.ts](../../web/src/app/api/testing/fakes-catalog.ts) | `NUGET_SETTINGS_SCHEMA`, a copy of [settings.schema.json](../../internal/formats/nuget/settings.schema.json), and `NUGET_FORMAT` |
| [formats/nuget/repository.spec.ts](../../web/e2e/formats/nuget/repository.spec.ts) | The browser journey, in the leg `nuget` ([e2e.md](e2e.md#a-formats-browser-journeys)) |

The settings form of the creation form and of the settings page render the NuGet schema without NuGet code (`format-settings.spec.ts` shows `deleteMode` on a local repository and `forwardSearch` on a remote one).

## The member editor, the general settings and the banner

| File | Responsibility |
|---|---|
| [member-picker.ts](../../web/src/app/features/repositories/member-picker.ts), [well-known-members.ts](../../web/src/app/features/repositories/well-known-members.ts) | The picker of both screens; `memberCandidates` decides what it offers (the own format, or every format where the format's protocol is `/files/`; a virtual repository only of the own format and only when `containingVirtuals`, a walk over the full documents of `RepositoriesApi.virtualDocuments`, does not reach this one, Q-UI-2101), each candidate with its class (`memberClassText`); its lists grow the page, and side by side its buttons stick between them (R-UI-215, Q-UI-2020); its input `wellKnown` is the format's well-known repositories of the project `upstream` (`WellKnownMembers.of`: `listUpstreamRepositories` for a holder of `repositories:read-config`, `listFormatUpstreamRepositories` for whoever may write the member list (Q-API-364), else the format's presets and what the repository list answers, Q-UI-840), shown as a third listbox **Upstream registries** (`data-testid="vm-upstream"`, R-UI-189); a member that takes no part keeps its place with its badge and sentence (`memberState`, `data-testid="vm-placeholder"`); `memberInactiveText` words the save's warning `member_inactive` |
| [virtual-members.ts](../../web/src/app/features/repositories/virtual-members.ts), `.html`, `.scss` | `<quader-virtual-members [repo] [canWrite] [saving] [failure] (save) (reload)>`, the tab "Members" of a virtual repository; the head counts the members that take no part (`data-testid="vm-skipped"`) and the effective order marks them **Skipped** (R-UI-022, [Q-UI-210](../spec/api-and-ui.md#q-ui-210--the-member-editor-is-a-tab-with-its-own-save-offers-what-the-api-accepts-and-explains-the-saved-order)): two `@angular/aria` listboxes (the available repositories, multi-select; the members in order), the buttons Add, Remove, Move up, Move down and Move to top, Alt+arrow and Alt+Home on the member list, a live region, the deployment target among the local members, the effective order (`virtual.effectiveMembers`, an entry reached through virtual members tagged **through** with its chain, `data-testid="vm-chain"`) and the explanation of a path (`RepositoriesApi.resolution`, its hint's example from `EXPLAIN_EXAMPLES`, one row per format with the class `virtual`; a placeholder's decision in the words of its badge from `upstreamState`, `placeholderDecisionText`, R-UI-189; under a member's decision the claim or pin rule of its own, `data-testid="vm-own-rule"`, Q-OCI-37920). The screen owns the `ETag` and the patch: `RepositoryDetail.saveMembers` sends `{virtual: {members, deployTarget}}` and keeps the other unsaved edits |
| [general-settings.ts](../../web/src/app/features/settings/general-settings.ts), `.html` | `/admin/settings/general` (R-UI-033, [Q-UI-211](../spec/api-and-ui.md#q-ui-211--general-settings-save-the-banner-and-the-mode-separately-ask-before-read-only-and-the-shell-reads-both-every-30-seconds)): the base URL as a read-only field with its source from `SystemApi.info`, then the banner section (form with a preview), the check for newer versions (R-OPS-1080, read-only while the configuration declares it) and the maintenance-mode section (a confirmation before it is switched on; it opens by itself while the mode is on), each with its own `Save changes (…)` ([Q-UI-222](../spec/api-and-ui.md#q-ui-222--which-settings-pages-are-one-column-now-and-what-a-sections-save-button-is-called)) |
| [core/banner-store.ts](../../web/src/app/core/banner-store.ts) | `BannerStore`: `GET /system/banner` for everyone and `GET /system/maintenance` for a signed-in caller, read on `watch` and every `BANNER_POLL_MS` (30 s), and with them the legal pages of `LegalStore` (R-UI-226, Q-UI-1424); `notices` (the maintenance notice first); `adopt` after a save |
| [shared/banner.ts](../../web/src/app/shared/banner.ts), [banner-text.ts](../../web/src/app/shared/banner-text.ts) | `<quader-banner>` in the shell and on the sign-in page; `parseBannerText` splits a message into text and `https` links, everything else stays text |

Specs: [virtual-members.spec.ts](../../web/src/app/features/repositories/virtual-members.spec.ts), [general-settings.spec.ts](../../web/src/app/features/settings/general-settings.spec.ts), [banner-store.spec.ts](../../web/src/app/core/banner-store.spec.ts), [banner.spec.ts](../../web/src/app/shared/banner.spec.ts), [banner-text.spec.ts](../../web/src/app/shared/banner-text.spec.ts). The journeys `18-virtual-members.spec.ts` and `19-general-settings.spec.ts` run in CI on the kind cluster ([e2e.md](e2e.md#browser-journeys)); they were not run locally.

## Visibility levels and the external flag (R-UI-053 to R-UI-057, R-UI-140, R-UI-141)

| File | Responsibility |
|---|---|
| [shared/ui/visibility-level.ts](../../web/src/app/shared/ui/visibility-level.ts) | `<quader-visibility-level>` (the radio group with its sentences, reasons and `notes`), `<quader-restricted-levels>` (the checkboxes of the restricted levels, laid out as the level options), `<quader-visibility-icon>` (the level's icon, its tooltip `levelMeaning` by `subject`), `levelName`, `lowerLevel`, `isMoreOpen`, `aboveProjectReasons` (the options a repository cannot take in its project), `publicUnavailableReason`, and for R-UI-141 `installationReasons` (Public unavailable, a restricted level the caller may not choose, the kept level exempt), `restrictedNotes` and `firstReasons` (the order of R-AUTHZ-038) |
| [shared/ui/distribution-mark.ts](../../web/src/app/shared/ui/distribution-mark.ts) | `<quader-distribution-mark [bastions]>` (R-UI-271): the tower `fort` after a repository's key or name, its sentence (each Bastion with its hosts, "(disabled now)") its accessible name and its tooltip pinned by a tap; `[badge]="true"` the badge **Bastion** of a repository's head; nothing for none. `distributingBastions` reads the member as the screens use it, `bastionHosts` the hosts of a Bastion's base URLs |
| [api/visibility-api.ts](../../web/src/app/api/visibility-api.ts) | `VisibilityApi`: `GET`, `PATCH /api/v1/settings/visibility` with `If-Match` (an administrator's), and `choices()`, `GET /api/v1/visibility-choices` (every signed-in caller); `ProjectsApi.setVisibility` is `PUT /api/v1/projects/{key}/visibility`; fakes `FakeVisibilityApi` (`mayChooseRestricted` sets the caller) and `FakeProjectsApi` in [fakes-projects.ts](../../web/src/app/api/testing/fakes-projects.ts) |
| [general-settings.ts](../../web/src/app/features/settings/general-settings.ts) | The section Visibility, open when the page opens (`visibilityOpen`): **Default project visibility**, `Public` disabled while `publicAvailable` is false and a restricted level disabled as the default; **Restricted visibility levels**, the default's checkbox disabled; one save that patches the changed members; what is public now with links; read-only for a caller without `security-settings:write` |
| [project-settings.ts](../../web/src/app/features/projects/project-settings.ts), [project-dialog.ts](../../web/src/app/features/projects/project-dialog.ts) | The section Visibility of a project with its own save (an administrator only); lowering lists the repositories above the new level from the project's repository list and asks through `Confirm` (`items`), the answer's `lowered` is counted in the message; the create dialog presets the group to the default; both read `choices()` for the reasons and notes of R-UI-141 |
| [repository-visibility.ts](../../web/src/app/features/repositories/repository-visibility.ts) | The open section Visibility of a repository's settings page (R-UI-055): the one group **Visibility level** (the artifacts' level) and, for a format with `wiki: true`, the fold **Wiki visibility** (`<quader-disclosure [inline]="true">`) with the wiki's group, whose legend is hidden (`labelHidden`). The fold's state is a `linkedSignal` over "the wiki differs from the level, or the server refused it": it opens when that becomes true and the person may close it. The wiki's level is derived: the level while it follows (stored equal, none chosen in this edit: `wikiFollows`), else the lower of its own and the level. Options above the project or the level are disabled with the reason; a field problem at `/visibility/artifacts` or `/visibility/wiki` goes to its group's `error`, any other refusal to the block's notice; the patch names the changed parts only and the levels are not part of `RepositoryForm`, so other unsaved edits stay; the creation form holds the artifacts group with `VisibilityLevelControl`, preset to the `visibility` of `getRepositoryDefaults` and left out when the defaults cannot be read; the block and the form read `choices()` and add the installation's reasons after the project's, the stored level of a part exempt (R-UI-141) |
| [repository-bastions.ts](../../web/src/app/features/repositories/repository-bastions.ts) | The group **Bastions** of the section Visibility (R-UI-271): a box per Bastion of `GET /api/v1/projects/{p}/bastions` (`offered`) with its hosts, the lines under a checked one (a Public remote's while the Bastion's web interface is on; a virtual's members the Bastion does not distribute, `missingMembers` of `repository-detail.ts`), the server's answer at `/bastions/<i>`; nothing without an offer, the sentence "Distributed through …" for a caller who does not choose. `repository-visibility.ts` holds the chosen names and sends them as `bastions` with its Save changes (`VisibilityChange`); `levelsShown: false` is the group alone, for `upstream/clamav` |
| [user-detail.ts](../../web/src/app/features/users/user-detail.ts), [user-list.ts](../../web/src/app/features/users/user-list.ts), [user-create-dialog.ts](../../web/src/app/features/users/user-create-dialog.ts) | The checkbox External user with its own save and, under it, the groups that mark the user external; the badge with its reason as tooltip (`externalReason` of [user-labels.ts](../../web/src/app/features/users/user-labels.ts)) and the filter; the create dialog's box, unticked; the group page's **Members are external** with its own save ([group-detail.ts](../../web/src/app/features/groups/group-detail.ts)), R-AUTH-044 |
| [projects-home.ts](../../web/src/app/features/projects/projects-home.ts), [core/project-context.ts](../../web/src/app/core/project-context.ts) | The start page lists the memberships first, then the other projects the level admits, with the filter "Your projects" (`membership=true`); the context also loads for the anonymous subject |

The package page asks for no README unless `hasReadme` is true for the caller, and shows a format's documentation tabs only when `metadata.docs` is present (R-UI-057). Specs: [visibility-level.spec.ts](../../web/src/app/shared/ui/visibility-level.spec.ts), [visibility-settings.spec.ts](../../web/src/app/features/settings/visibility-settings.spec.ts), [project-visibility.spec.ts](../../web/src/app/features/projects/project-visibility.spec.ts), [repository-visibility.spec.ts](../../web/src/app/features/repositories/repository-visibility.spec.ts), [user-external.spec.ts](../../web/src/app/features/users/user-external.spec.ts). The journey `21-visibility.spec.ts` runs in the set `access-long` on the kind cluster ([e2e.md](e2e.md#browser-journeys)). The renders `admin-settings-general` (the open section, then Public ticked as restricted), `new-npm-restricted`, `admin-new-npm-restricted` and `repository-settings-restricted` show the restricted levels; the last three answer `GET /api/v1/visibility-choices` in the browser with Internal restricted, so the seed's settings stay as they are.

## Pictures: the card and the crop dialog (R-UI-051, R-UI-301)

[shared/picture/](../../web/src/app/shared/picture) sets the picture of a user, a project or a repository: on the profile, in
`project-settings.ts` and in `repository-detail.html`.

```mermaid
flowchart LR
  card["quader-picture-card<br/>Choose image…"] --> check["choosePicture<br/>check, turn, reduce, encode"]
  check -->|refused| card
  check -->|canvas and file| dialog["quader-picture-dialog<br/>loaded when opened"]
  card2["quader-picture-card<br/>Change…"] -->|record, then source| dialog
  dialog -->|"a new picture: PUT, with the cut"| api[("R-API-055")]
  dialog -->|"a new cut alone: PATCH, If-Match"| api
```

| File | What it does |
|---|---|
| [crop.ts](../../web/src/app/shared/picture/crop.ts) | The cut as pure functions: `place`, the server's formula, held to it by [cut-cases.json](../../internal/avatar/testdata/cut-cases.json), which both tests read; `move` for a drag, the wheel and a key, `pinch` for two fingers. A gesture's cut is not rounded, so slow drags add up; `place` rounds what is previewed and sent |
| [picture-file.ts](../../web/src/app/shared/picture/picture-file.ts) | `choosePicture`: the refusals before sending, then the reduction to at most 1,048,576 pixels and 1 MiB. What stands on the canvas is what is sent. The decoder and the canvas are `PICTURE_TOOLS`, which a unit test replaces (`fakeTools` of `testing.ts`) |
| [picture-messages.ts](../../web/src/app/shared/picture/picture-messages.ts) | A sentence per refusal, the browser's own and the server's; `docs_codes_test.go` holds the server's codes. Any other answer is the general error notice |
| [picture-subject.ts](../../web/src/app/shared/picture/picture-subject.ts) | The three kinds: their words, the places of the previews, of each kind |
| [picture-input.ts](../../web/src/app/shared/picture/picture-input.ts) | The browser's file picker without a look of its own |
| [crop-editor.ts](../../web/src/app/shared/picture/crop-editor.ts) | The picture under the frame, **Zoom** and **Fit**. The canvas is an element of the page and only its box changes, so nothing is drawn while it moves. The wheel is taken by a listener that is not passive, the pointer is captured |
| [picture-dialog.ts](../../web/src/app/shared/picture/picture-dialog.ts) | The dialog. It gives the editor its height (`--crop-height`), closes itself on Escape and never on a click beside it |
| [picture-card.ts](../../web/src/app/shared/picture/picture-card.ts) | The card; the page projects the picture as it is now and writes the heading |
| [pictures-api.ts](../../web/src/app/api/pictures-api.ts) | `PictureAccess`, the five calls a page gives the card; `PicturesApi` makes them for a project and a repository, `profile.ts` for the user |

**Where an icon is shown** (R-UI-102, R-UI-020, Q-UI-2620). Each mark takes the address as an input and asks no one for it, so the Bastion's
bundle uses the same marks without it.

| Mark | Without a picture | The address comes from |
|---|---|---|
| `<quader-project-mark [imageUrl]>` ([project-mark.ts](../../web/src/app/shared/ui/project-mark.ts)) | The letter | `ProjectContext.pictureOf(key)`, wherever the row is not the project itself |
| `<quader-format-mark [imageUrl]>` ([format-icon.ts](../../web/src/app/shared/format-icon.ts)), the format's icon as its badge | The format's icon alone | `avatarUrl` of the repository's summary |
| `<quader-own-picture [url] size>` ([own-picture.ts](../../web/src/app/shared/ui/own-picture.ts)): 40 px in a page's head, 64 px on the card | What is projected into it, else no room taken | `avatarUrl` of the repository |

- `shownPicture` (`own-picture.ts`) is the one rule for a broken picture: it gives way until another address comes. The avatar uses it too.
- After a save the project's settings call `ProjectContext.setPicture`, and every mark of the project follows. A repository's lists
  read the new address when they open. The loaded `ETag` of the settings stays valid, because a picture is no new version
  ([Q-API-623](../spec/api-and-ui.md#q-api-623--a-repositorys-tag-follows-its-picture-its-revision-does-not)).
- **What a list loads.** The icon of a photo is about 105 KB (estimated), at most about 262 KB. A page of 50 repositories with photos
  loads about 5 MB on the first visit and nothing for a year after; marks load lazily, so a row far below the view asks for nothing.

Tests: `crop.spec.ts`, `picture-file.spec.ts`, `picture-card.spec.ts` (the profile with its dialog), `icon-cards.spec.ts` (both settings
pages), `own-picture.spec.ts` (the marks), and `picture-dialog.states.spec.ts` in a browser. The render seed gives the project
`web-frontend` and its repository `npm-internal` an icon ([icons.ts](../../web/e2e/renders/icons.ts)).

## The Ansible documentation screens

R-UI-060 to R-UI-064 against the three operations of R-ANS-036 ([ansible-docs.md](ansible-docs.md)); the component specs run against the generated types
and the fakes of [fakes-ansible-docs.ts](../../web/src/app/api/testing/fakes-ansible-docs.ts) (`commonFixture`: a README, one more file, eight modules of which one
nests its parameters three levels deep and carries a hostile name, eight filters and sixteen `module_utils` files; `docTree` builds the tree the way the server does,
with the counts before the search). `ansibleDocsFixture` in [fakes-packages.ts](../../web/src/app/api/testing/fakes-packages.ts) gives `acme.tools@1.2.0` that documentation
and announces it in `metadata.docs`; the fake records each call in `docCalls`.

| File | Responsibility |
|---|---|
| [package-version.ts](../../web/src/app/features/packages/package-version.ts) | Chooses the tabs of an `ansible` version from `metadata.docs` and `hasReadme` (`announcedTabs`): Documentation and Contents when the state is not `none` or there is a README, no README tab, Import log when a local repository holds the version. Reads the tree once per version when one of the two tabs is open (`wantsDocs`, `docsAsked`); a 404 or 403 removes both tabs (`docsGone`). Reads which of its dependencies the repositories that hold the version hold, in one read of the package list by `name` (`heldDependencies`), for their links. The inputs `doc` and `q` are the query parameters; another version is another address, whose links carry neither |
| [ansible-docs.ts](../../web/src/app/views/packages/ansible-docs.ts), `.html`, `.scss` | The Documentation tab: the file browser's two panes (`.browse` of [_browse.scss](../../web/src/styles/_browse.scss)), the search field (300 ms, from 2 characters, live region, Escape), the tree as `@angular/aria`'s navigation tree, the page resource (`getPackageVersionDocEntry` or `…DocFile`, read from the repository the tree names, the changelog from its own, `changelogRepository`, Q-UI-51480), the states, the source line; the changelog's page (`file/changelog`, R-ANS-053) with its head, its source and a note of its own when cut (`asReadme` hands the README component `truncated` false for it) |
| [ansible-doc-entry.ts](../../web/src/app/views/packages/ansible-doc-entry.ts), `.html`, `.scss` | One entry page: the head and the sections in the order of ansible-doc, the parameters and return values as the shared data table with rows flattened by depth; a role's entry points (R-ANS-052) as sections of their own with the same tables, then its README; the attributes and the see-also lists are the templates `attributeList` and `seeAlsoList`, shared by an entry and an entry point |
| [doc-prose.ts](../../web/src/app/views/packages/doc-prose.ts) | The paragraphs of HTML in an entry, each bound through `<quader-package-readme>` |
| [docs-model.ts](../../web/src/app/views/packages/docs-model.ts) | Pure functions: the address of a page (`parseDoc`), the nodes of the tree (`docNodes`, the changelog the last file of Documentation), the first page, the groups of a page (`parameterGroups`: a role's entry points are groups with an `anchorPrefix` `<entry point>--`), the rows of the tables (`optionRows`, `returnRows`, `visibleRows`), the text of a typed value |
| [ansible-contents.ts](../../web/src/app/views/packages/ansible-contents.ts) | The Contents tab over the tree's answer: type filter, pages of 100 |
| [ansible-import-log.ts](../../web/src/app/features/packages/ansible-import-log.ts) | The Import log tab: `AnsibleApi.importTasks(repository, { package, version })` |
| [tabs.ts](../../web/src/app/shared/ui/tabs.ts) | `<quader-tab [count]>` draws the neutral badge of the Contents tab, a `Count` with its sentence ("12 entries in this version", R-UI-300) |

Rules the screens follow:

- *HTML is bound once, the way the README is.* The arrays of prose are bound through `<quader-package-readme>` (`[innerHTML]`, Angular's sanitizer and Trusted Types on, the finishing pass for links and images); a file page is the README component's output. Every other value of an entry, a name, a default, a choice, a sample, an author, is a text binding. `bypassSecurityTrust*` stays forbidden by `check-rules.mjs`. Threat: [ansible-documentation.md](../security/ansible-documentation.md).
- *No request for a tab that is not there.* Without `metadata.docs` (the caller may not read the wiki, R-ANS-037) the page shows neither tab and calls none of the operations; the README operation is not used for the format.
- *Whitespace between inline elements.* Angular drops a text node that holds only whitespace; two inline elements that must be one word apart need `{{ ' ' }}` between them (the entry template does).
- The tree is a `role="tree"` of links; the library prints a console notice per tab of the tab group that has no panel, which is not this tree's.
- The panes narrow by the container query `content` of `_browse.scss`, as the file browser did before ADR-203. Beside the install panel (from 60 rem of content) the tab would be too narrow for the parameter table, so the package page is one column (`.pkg-layout.stacked`, the panel above the tabs) while Documentation or Contents is open (Q-UI-257). jsdom has no layout: the widths of 390 and 1440 px are checked by the browser journey [ansible/docs.spec.ts](../../web/e2e/formats/ansible/docs.spec.ts), run by `TestAnsibleDocsJourney`.

## The search

The one search of the UI (R-UI-095 to R-UI-099, the owner's task T-22): the top bar's field for every signed-in caller and the
anonymous UI, with suggestions before and while typing, and never a way into the admin area but an instance administrator's choice
of a marked suggestion.

| File | Responsibility |
|---|---|
| [features/search/search-field.ts](../../web/src/app/features/search/search-field.ts), `.html` | The field: an APG combobox written on its own ([Q-UI-410](../spec/api-and-ui.md#q-ui-410--the-field-is-an-aria-combobox-with-a-grouped-listbox) (b)); the focus stays in the input, `aria-activedescendant` names the active option, Down enters the list and crosses groups, Up from the first option returns to the text, nothing wraps, Escape closes and then empties, Alt+Down opens, Tab closes; the active option is an `ActiveOption` of [shared/ui/active-option.ts](../../web/src/app/shared/ui/active-option.ts), held by the entry's `id` across a new list and gone with it ([Q-UI-700](../spec/api-and-ui.md#q-ui-700--the-active-entry-follows-its-identity-when-the-list-changes)), taken by the pointer only when it moves, a held Enter acting once ([Q-UI-701](../spec/api-and-ui.md#q-ui-701--the-pointer-activates-an-entry-only-when-it-moves-and-a-held-enter-acts-once)), each option's DOM id derived from the entry's `id` (`optionDomId`); the filter (a CDK menu of radio items) and its chip; the requests (250 ms and two characters, an anonymous caller 500 ms, three characters and four requests in 4 s; a superseded request aborted; the last ten answers kept 30 s while the list is open; a `429` waits for `Retry-After`); the polite live region; below 36 rem (`SearchLayout.narrow`) a button and a sheet (`role="dialog"`, `cdkTrapFocus`); `focus()` for the keys of `App.shortcut` |
| [features/search/search-model.ts](../../web/src/app/features/search/search-model.ts) | The entries and groups, the places and pages, the admin shortcuts from `Navigation`'s admin area, the client's page matching (the project rule of R-API-062), `liveGroups` (the order of Q-UI-407), and `gate`: the one function that decides whether a target opens. A route under `/admin` opens only for an entry of the area `admin`, chosen by a click or by Enter on it, by a caller whose `SessionStore.isInstanceAdmin()` is true at that moment |
| [features/search/highlight.ts](../../web/src/app/features/search/highlight.ts) | The bold terms of Q-UI-409: every occurrence of each term, case-insensitive, marks merged |
| [core/frequent-places.ts](../../web/src/app/core/frequent-places.ts) | The browser store of Q-UI-405, `quader.frequent.<principal ID>`: repositories by qualified name and projects by key, with visits and the last visit, 20 per kind, one visit per 15 minutes, nothing under `/admin`; ordered by visits halved every 14 days (`byFrequency`) or by the last visit (`byRecency`). A screen records a repository's visit once the server answered with it and not while it is being deleted, and calls `forgetRepository` when it learns that the repository is gone: the settings page and the list when a deletion is accepted, the settings page after a move, the content page and the settings page on a 404 ([Q-UI-769](../spec/api-and-ui.md#q-ui-769--a-repository-that-is-gone-is-removed-from-the-browsers-store-by-the-screen-that-learns-it)). A new screen that deletes, moves or opens a repository does the same |
| [core/recent-repositories.ts](../../web/src/app/core/recent-repositories.ts) | The side bar's **Recently opened** (R-UI-167, Q-UI-662): the newest five of the store by the last visit, each shown after one `GET /repositories?name=…` returned it; the answers kept per principal and authorization epoch, so `unconfirmed` holds only the names the session has not asked; the shell's effect calls `confirm` while the home side bar is shown. It reads the store, so a repository removed from it (`forgetRepository`) leaves the group without a request, and the stored one that moves up into the five is asked alone |

- **What the empty list shows.** Places, the frequently visited repositories (shown only after one `GET /repositories?name=…` returned
  them, Q-UI-406; asked again when the stored names, the authorization epoch or the principal change), **View all my projects**, the
  frequently visited projects (those `ProjectContext.projects()` holds), and for an instance administrator the **Admin area** group.
- **The ways out.** `SearchField.go` builds the target, asks `gate`, and navigates; every entry, the **All … for** lines and Enter
  without an active entry (`/search?q=&kind=`, with the first group's kind as navigation state) go through it. Under the Users or
  Groups filter, Enter without an active entry opens nothing and the live region says to choose. `search-gate.spec.ts` drives every
  way out as `ada`, `priya`, `sam` and a holder of `security-admin`.
- **Spoken names.** An entry's and a group's names are written out as `aria-label` (`optionName`, `groupName`: "Users, Admin
  area", "users-bot · users-bot, Disabled, Admin area"); the visible mark and badge are `aria-hidden`. Hidden words in a span of
  their own made Chrome say "Users , Admin area": a visually hidden span is positioned, so the browser's name puts a space
  around it, which axe's name in the component tests does not. Journey 23 reads the names in Chrome. A project's letter mark is
  drawn by the stylesheet (`data-letter`, `::before`), so no visible letter is missing from the entry's name.
- **No automatic retry.** The suggestions are read with `ReadOptions.noRetry` ([client.ts](../../web/src/app/api/client.ts),
  `NO_AUTO_RETRY`), so a `429` reaches the field at once instead of after the one retry of R-UI-042.
- **The keys.** `App.shortcut` (a `document:keydown` host listener): Ctrl+K and ⌘K always; `/` while `SearchField.slashOn()` (a
  signed-in caller whose `PreferencesStore.keyboardShortcuts()` is on) and the focus is not in a text field, a text area, a select or
  an editable element.
- **Renders.** The walk `searchField` of [screens.ts](../../web/e2e/renders/screens.ts) types against the seed's server; only the
  `429` notice is routed ([suggestions.ts](../../web/e2e/renders/suggestions.ts), `page.route`).
- **The filter and the results page.** The results page's `kind` chooses its tab; it does not set the field's filter. The chip
  shows only a kind the user picked in the filter menu, which Enter then carries to the page as its `kind`.

