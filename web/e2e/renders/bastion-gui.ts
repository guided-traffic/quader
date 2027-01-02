import { Page, Route, expect, request } from '@playwright/test';
import type { BastionProject, BastionState, PublicRepository } from '../../src/bastion/data/answers';
import { Schema, amendAs, answer, answerAs, problem, read } from './answer';
import { publicGradedPackage, publicMalwarePackage, publicReadmePackage, runtimePublicPackage } from './advisories';
import { markedNewest, markedVersion } from './malware-marks';
import { bastionGradeDetails } from './grade-details';
import { docsDeb, openScripts } from './debdocs';
import { factsNugetReadme } from './facts';
import { bastionEdge, locale } from './paths';
import { legalDrawers } from './states';
import { fileCommands } from './file-commands';
import { descriptionOpened, repositoryItems } from './descriptions';
import { expandHoldsColumns } from './expand-holds';
import { badgeHead, rowCommandFromList } from './version-heads';
import { Api, ansiblePackage, expectStatus, nugetPackage, otherProject, publicDownloads, remoteImage, remoteSource, terraformModule, terraformProvider } from './seed';
import { model } from './models';
import { pypiRepos } from './pypi';
import { cargoRepos } from './cargo';
import { composerRepos } from './composer';
import { rubygemsRepos } from './rubygems';
import { expiredDownload } from './signatures';
import type { Screen } from './screens';

/**
 * The pages of the Bastion's web interface (R-UI-230) against the UI development profile's Bastion (deploy/ui-dev/bastion.sh): registered
 * at the instance as ui-dev with its interface and its documentation on, serving the public catalogue the instance builds from the render
 * seed. A visitor of a Bastion is anonymous (W-35's B.1), so every page is the kind `anonymous`, at the Bastion's own origin, in the
 * language of the run (the Bastion serves both builds, `/ui/en/…` and `/ui/de/…`), and in the German pass too.
 */

const B = `${bastionEdge}/ui/${locale}`;
const P = `${B}/projects/${otherProject}`;
const pkg = (p: { readonly format: string; readonly name: string }): string => `${P}/packages/${p.format}/${p.name}`;
const ver = (p: { readonly format: string; readonly name: string }, version: string): string => `${pkg(p)}@${version}`;
const collection = { format: 'ansible', name: `${ansiblePackage.namespace}.${ansiblePackage.name}` } as const;
const image = { format: 'oci', name: `${remoteSource.prefix}/${remoteImage.name}` } as const;
/** The platform team's public generic repository (seed.ts publicDownloads): its root, a nested folder and a file. */
const downloads = `${P}/repositories/${publicDownloads.repo}`;

/** The Hugging Face model of the public remote hf-models (models.ts): five commits, three of them named by a branch or a tag. */
const hfModel = { format: 'huggingface', name: model.id } as const;

/** A Debian package of the platform team's public repository, with its contents, changelog and copyright (docs on). */
const debian = { format: 'deb', name: 'acme-agent', version: '1.3.0-1' } as const;

/**
 * A page's normal answers that are no failure: the package a Debian package's documentation directory names, which the catalogue does
 * not hold, answers its lookup 404 and stays text (R-DEB-039), as at the main installation. A version's dependencies are one search,
 * which answers 200 (R-UI-221).
 */
const lookups = [{ match: /^GET \/ui\/data\/v1\/packages\/lookup\?format=deb&name=[^&\s]+ answered 404$/, why: 'a package the catalogue does not hold stays text' }];

/** The search of a project's packages: the list as it opens, then a search by a word of one package's name. */
async function* search(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-package-table tbody tr').first()).toBeVisible();
  yield '';
  await page.locator('main quader-list-head input[type=search]').fill(publicGradedPackage.name.split('-')[0] ?? publicGradedPackage.name);
  await expect(page).toHaveURL(/[?&]q=/);
  await expect(page.locator('main quader-package-table tbody tr').first()).toBeVisible();
  yield 'search';
}

/**
 * A project's search that finds documentation (R-UI-232, bastion.md R-BAS-125): a word of a module of the project's collection, the
 * section Documentation below the packages, one entry opening its page.
 */
async function* searchDocumentation(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-package-table')).toBeVisible();
  await page.locator('main quader-list-head input[type=search]').fill('mount');
  await expect(page).toHaveURL(/[?&]q=mount/);
  await expect(page.locator('main [data-testid="documentation-hits"] tbody tr').first()).toBeVisible();
  yield '';
}

/** The search inside a version's documentation (R-ANS-036 at the Bastion, R-BAS-124): the narrowed tree with its count of matches. */
async function* searchVersion(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-ansible-docs .pane-tree a').first()).toBeVisible();
  yield '';
}

/**
 * A package's scripts at the Bastion, each opened, the first of which named an address of the main installation (bastion.md R-BAS-107): the
 * mark in its text and the sentence above it, answered in the browser, since no seeded package names the address of its instance. The
 * version has two package files, so the one they are of is named. Then the scripts left out at the bound of a document (R-BAS-106).
 */
async function* markedScripts(page: Page): AsyncGenerator<string> {
  await page.route('**/ui/data/v1/packages/*/versions/*/contents', (route: Route) =>
    amendAs<{ readonly scripts?: Schema<'PackageVersionScripts'> }>(route, (held) => {
      const [first, ...rest] = held.scripts?.items ?? [];
      if (!held.scripts || !first) throw new Error('the catalogue holds no script of the package');
      const text = (first.text ?? '').replace('\n', '\n# Settings: [internal address]/generic/settings/agent.yaml\n');
      return { ...held, scripts: { ...held.scripts, items: [{ ...first, text, lines: (first.lines ?? 0) + 1, masked: 1 }, ...rest] } };
    }),
  );
  await page.reload();
  await expect(page.locator('main quader-package-scripts quader-disclosure').first()).toBeVisible();
  await openScripts(page);
  await expect(page.locator('main quader-package-scripts pre').first()).toContainText('[internal address]');
  yield '';
  await page.unroute('**/ui/data/v1/packages/*/versions/*/contents');
  await page.route('**/ui/data/v1/packages/*/versions/*/contents', (route: Route) =>
    amendAs<{ readonly scripts?: unknown }>(route, ({ scripts: _, ...held }) => held),
  );
  await page.route('**/ui/data/v1/packages/*/versions/*/state', (route: Route) => amendAs<object>(route, (held) => ({ ...held, omitted: ['scripts'] })));
  await page.reload();
  await expect(page.locator('main quader-package-scripts .note')).toBeVisible();
  yield 'left-out';
}

/**
 * The lists a Bastion's catalogue left out at the bound of a document (bastion.md R-BAS-104), answered 404 in the browser, since no seeded
 * list is that long: a package's versions, an image's images, a folder's entries, and the versions of a package opened in its repository.
 */
async function* listsLeftOut(page: Page): AsyncGenerator<string> {
  const gone = { type: 'about:blank', title: 'Not Found', status: 404, code: 'not_found', detail: 'Nothing is offered at this address.' };
  const lists = /\/ui\/data\/v1\/(?:packages\/[^/]+\/(?:versions|images)|files\/[^/]+\/[^/]+\/folder\/agent\/1\.9\.0)(?:\?|$)/;
  await page.route(lists, (route: Route) => problem(route, gone));
  const shown = async (within = 'main'): Promise<void> => {
    await expect(page.locator(`${within} quader-empty-state`).first()).toBeVisible();
    await page.waitForLoadState('networkidle');
  };
  await page.reload();
  await shown();
  yield '';
  await page.goto(pkg(image));
  await shown();
  yield 'images';
  await page.goto(`${downloads}/files/${publicDownloads.nested}`);
  await shown();
  yield 'folder';
  await page.goto(`${P}/repositories/npm-open-source`);
  await page.locator('main quader-repository-items .name-cell button[aria-controls^="versions-"][aria-expanded="false"]').first().click();
  await shown('main .collapse-region.open');
  yield 'opened';
}

const leftOutAnswers = [
  { match: /^GET \/ui\/data\/v1\/(?:packages\/[^/]+\/(?:versions|images)|files\/\S+\/folder\/\S+)(?:\?\S*)? answered 404$/, why: 'the walk answers the lists as a catalogue that left them out does' },
  // The page asks after such a 404 whether the package is withheld; of one that stands whole the catalogue holds no state (Q-BAS-182335).
  { match: /^GET \/ui\/data\/v1\/packages\/[^/]+\/state answered 404$/, why: 'nothing of these packages is lacking for now, so the catalogue has no state of them' },
];

/**
 * What a Bastion's catalogue lacks of a package for now (bastion.md Q-BAS-182335), answered in the browser: the grades of its versions
 * (the versions' table, then the package's own page), a version's findings in their tab, and the whole package.
 */
async function* packageFailing(page: Page): AsyncGenerator<string> {
  const gone = { type: 'about:blank', title: 'Not Found', status: 404, code: 'not_found', detail: 'Nothing is offered at this address.' };
  // The catalogue's document of a package's state (bastion.md R-BAS-103).
  type PackageState = { readonly unread?: readonly string[]; readonly withheld?: boolean };
  const says = (body: PackageState) => (route: Route) => answerAs<PackageState>(route, body);
  const notice = async (): Promise<void> => {
    await expect(page.locator('main quader-error-notice').first()).toBeVisible();
    await page.waitForLoadState('networkidle');
  };
  const [state, grades] = [/\/ui\/data\/v1\/packages\/[^/]+\/state$/, /\/ui\/data\/v1\/packages\/[^/]+\/vulnerabilities$/];
  await page.route(state, says({ unread: ['packageVulnerabilities'] }));
  await page.route(grades, (route: Route) => problem(route, gone));
  await page.reload();
  await notice();
  yield '';
  await page.unroute(state);
  await page.unroute(grades);
  const [times, findings] = [/\/ui\/data\/v1\/packages\/[^/]+\/versions\/[^/]+\/state$/, /\/ui\/data\/v1\/packages\/[^/]+\/versions\/[^/]+\/vulnerabilities$/];
  await page.route(times, (route: Route) => amendAs<object>(route, (held) => ({ ...held, unread: ['vulnerabilities'] })));
  await page.route(findings, (route: Route) => problem(route, gone));
  await page.goto(`${pkg(publicGradedPackage)}?tab=vulnerabilities`);
  await notice();
  yield 'version';
  await page.unroute(times);
  await page.unroute(findings);
  const all = /\/ui\/data\/v1\/packages\/pkg_[^/]+(?:\/|$)/;
  await page.route(all, (route: Route) => (state.test(new URL(route.request().url()).pathname) ? says({ withheld: true })(route) : problem(route, gone)));
  await page.goto(pkg(publicGradedPackage));
  await notice();
  yield 'withheld';
  await page.goto(`${pkg(publicGradedPackage)}/-/versions`);
  await notice();
  yield 'withheld-versions';
  await page.unroute(all);
}

const failingNotices = [
  { match: /The vulnerability grades cannot be shown at the moment\.|Die Schwachstellen-Bewertungen können im Moment nicht angezeigt werden\./, why: 'the walk answers a package without its grades' },
  { match: /This version's vulnerabilities cannot be shown at the moment\.|Die Schwachstellen dieser Version können im Moment nicht angezeigt werden\./, why: 'the walk answers a version without its findings' },
  { match: /This package's page is not available at the moment\.|Die Seite dieses Pakets ist im Moment nicht verfügbar\./, why: 'the walk answers a withheld package' },
];
const failingAnswers = [{ match: /^GET \/ui\/data\/v1\/packages\/\S+ answered 404$/, why: 'the walk answers what the catalogue lacks for now as the Bastion does' }];

/**
 * The files of a Debian package at the Bastion (bastion.md Q-BAS-151330): the list with the line that names its architecture, filtered, and
 * continued past its first page, all in the document the catalogue holds.
 */
async function* debFiles(page: Page): AsyncGenerator<string> {
  const files = page.locator('main quader-deb-files');
  const filter = async (text: string, count: RegExp): Promise<void> => {
    await files.locator('input[type=search]').fill(text);
    await expect(files.locator('.deb-files-count')).toContainText(count);
  };
  await expect(files.getByTestId('deb-files-one-architecture')).toContainText(/amd64.*arm64/);
  yield '';
  await filter('/relays/', /\b74\b/);
  await expect(files.locator('tbody tr')).toHaveCount(74);
  yield 'filtered';
  await filter('module-', /\b296\b/);
  await files.locator('.deb-files-more button').click();
  await expect(files.locator('tbody tr')).toHaveCount(296);
  yield 'continued';
}

/** The state answered as the Bastion answers it, with the fields a walk sets: a band above an old page. */
async function* stale(page: Page): AsyncGenerator<string> {
  const at = new Date(Date.now() - 3 * 3_600_000).toISOString();
  await page.route('**/ui/data/v1/state', (route: Route) => amendAs<BastionState>(route, { confirmedAt: at, stale: true }));
  await page.reload();
  await expect(page.locator('.stale-band')).toBeVisible();
  yield '';
}

/** A replica without a catalogue: the state answers 503 not_ready, as the Bastion's own problem (R-BAS-117), and the page says so. */
async function* notReady(page: Page): AsyncGenerator<string> {
  await page.route('**/ui/data/v1/state', (route: Route) =>
    problem(route, {
      type: 'about:blank',
      title: 'Service Unavailable',
      status: 503,
      detail: 'This page is not available right now. Try again in a few minutes.',
      code: 'not_ready',
    }, { headers: { 'Retry-After': '30' } }),
  );
  await page.reload();
  await expect(page.locator('main .not-ready')).toBeVisible();
  yield '';
}

/**
 * The installation's default form of a time as the Bastion's state names it (bastion.md R-BAS-128): ISO 8601 in place of the factory
 * form, with an old state so that the band writes an absolute time in it. The change itself travels as the configuration's display, which
 * the profile shows with Admin › Settings › General; the walk answers the state as a Bastion does after that change.
 */
async function* isoTime(page: Page): AsyncGenerator<string> {
  const at = new Date(Date.now() - 3 * 3_600_000).toISOString();
  await page.route('**/ui/data/v1/state', (route: Route) => amendAs<BastionState>(route, { confirmedAt: at, stale: true, timeFormat: 'iso' }));
  await page.reload();
  await expect(page.locator('.stale-band')).toContainText(/\d{4}-\d{2}-\d{2}/);
  yield '';
}

/** Set up client of a public repository (bastion.md R-BAS-129): the snippets of the chosen client, read from the catalogue. */
async function* setupSteps(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-setup-steps quader-code-window').first()).toBeVisible();
  yield '';
}

/** Set up client of a NuGet repository at the Bastion with Chocolatey chosen, then PowerShell from the select. */
async function* v2Clients(page: Page): AsyncGenerator<string> {
  const steps = page.locator('main quader-setup-steps quader-code-window');
  await expect(steps.first()).toContainText('choco');
  yield '';
  await page.locator('#setup-client').selectOption('powershell');
  await expect(steps.first()).toContainText('PSResource');
  yield 'powershell';
}

/** Set up client of an image repository at the Bastion: its eight clients in the select, then ORAS chosen from it. */
async function* ociClients(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-setup-steps quader-code-window').first()).toBeVisible();
  await expect(page.locator('#setup-client option')).toHaveCount(8);
  yield '';
  await page.locator('#setup-client').selectOption('oras');
  await expect(page.locator('main quader-setup-steps quader-code-window').first()).toContainText('oras');
  yield 'oras';
}

const notReadyAnswer = [{ match: /^GET \/ui\/data\/v1\/state answered 503$/, why: 'the walk answers the state as a replica without a catalogue does' }];

/** A Bastion that shows no project yet (W-41: every Bastion serves nothing until its projects are allowed): the start says so. */
async function* emptyStart(page: Page): AsyncGenerator<string> {
  await page.route('**/ui/data/v1/projects', (route: Route) =>
    answerAs<{ items: BastionProject[] }>(route, { items: [] }),
  );
  await page.reload();
  await expect(page.locator('main quader-data-table quader-empty-state')).toBeVisible();
  yield '';
}

/** A project's repositories (R-UI-273): the list as it opens, then a filter that leaves none. */
async function* filterRepositories(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-data-table tbody tr').first()).toBeVisible();
  yield '';
  await page.locator('main quader-list-head input[type=search]').fill('no-repository-is-called-so');
  await expect(page).toHaveURL(/[?&]q=/);
  await expect(page.locator('main quader-data-table quader-empty-state')).toBeVisible();
  yield 'none';
}

/**
 * A repository's list (R-UI-273): as it opens, its first item opened with its newest versions, then the first version's panel of
 * commands. The controls are found by their place: the German pass walks it too.
 */
async function* repositoryOpened(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-repository-items tbody tr').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
  await page.locator('main quader-repository-items .name-cell button[aria-controls^="versions-"][aria-expanded="false"]').first().click();
  const opened = page.locator('main .collapse-region.open quader-repository-item-versions');
  await expect(opened.locator('tbody tr').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield 'opened';
  await opened.locator('quader-client-command-menu button').first().click();
  const panel = page.locator('.client-command-panel');
  await expect(panel.locator('quader-address-field input, quader-code-window, .command-note').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield 'version-menu';
  await page.keyboard.press('Escape');
}

/**
 * An image of the Bastion's repository with two newer builds only their commits name, opened: the image a name names stands first
 * (Q-UI-115200). The two are put into the document's answer in the browser, since the profile's public image carries versions alone.
 */
async function* commitBuildsLast(page: Page): AsyncGenerator<string> {
  await page.route('**/ui/data/v1/packages/*/images', async (route) => {
    const response = await route.fetch();
    const body = await read<'PackageVersionList'>(response);
    const newest = body.items[0]!;
    const builds = ['e7a9c1b3d5f7091b2d4f6a8c0e2b4d6f8a0c2e4b', '3c5e7a9b1d3f5a7c9e1b3d5f7a9c1e3b5d7f9a1c'].map((version, i) => ({
      ...newest,
      version,
      digest: `sha256:${String(i + 1).repeat(64)}`,
      aliases: [],
    }));
    return answer<'PackageVersionList'>(route, { ...body, items: [...builds, ...body.items] }, { response });
  });
  await page.locator('main quader-repository-items .name-cell button[aria-controls^="versions-"][aria-expanded="false"]').first().click();
  await expect(page.locator('main .collapse-region.open quader-repository-item-versions tbody tr').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/** The ClamAV definitions' databases (R-UI-194 at the Bastion): the list with the version in use. */
/**
 * A signed generic file's section Signatures opened (bastion.md R-BAS-103): the signer, the anchor that knows it, what proves
 * its time and where the file came from, as the catalogue keeps the report. The section is the first of the file's, found by its place:
 * the German pass walks it.
 */
async function* fileSignatures(page: Page): AsyncGenerator<string> {
  await openSignatures(page);
  yield '';
  // The Bastion's own badge says why a signature is not verified, in the main installation's words (R-SIG-079, Q-SIG-8370).
  await page.goto(`${downloads}/files/${expiredDownload}`);
  await openSignatures(page);
  yield 'expired';
}

async function openSignatures(page: Page): Promise<void> {
  await expect(page.locator('main [data-testid="signature-fact"] [data-testid="signature-badge"]')).toBeVisible();
  const toggle = page.locator('main quader-file-view quader-disclosure').first().locator('.toggle');
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(page.locator('main [data-testid="signature-entry"]').first()).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

async function* clamavDatabases(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-clamav-databases quader-data-table')).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
}

/**
 * The switch Hide repositories on (R-UI-274), answered in the browser as the Bastion answers after the switch (bastion.md R-BAS-118,
 * R-BAS-131): the state with it, a single repository's name and format alone; the page read again, then `next` walks it, or the page
 * as it stands.
 */
function hidden(next?: (page: Page) => AsyncGenerator<string>): (page: Page) => AsyncGenerator<string> {
  return async function* (page: Page): AsyncGenerator<string> {
    await page.route('**/ui/data/v1/state', (route: Route) => amendAs<BastionState>(route, { hideRepositories: true }));
    await page.route(/\/ui\/data\/v1\/repositories\/[^/]+\/[^/?]+$/, (route: Route) =>
      amendAs<PublicRepository>(route, (body) => ({ name: body.name, format: body.format })),
    );
    await page.reload();
    await expect(page.locator('main h1').first()).toBeVisible();
    if (next) {
      yield* next(page);
      return;
    }
    await page.waitForLoadState('networkidle');
    yield '';
  };
}

/** The public package whose versions carry every malware state (malware.ts, R-UI-258). */
const checksums = { format: publicMalwarePackage.format, name: publicMalwarePackage.name } as const;

const markDetails = (page: Page) => page.locator('.cdk-overlay-container [data-testid="malware-details"]');

/**
 * A package's versions at the Bastion with their marks (R-UI-258): the table as it opens, then the details of a version checked under
 * today's signatures (green, when and under which set: its row carries its check, Q-MAL-133 as revised), of an overdue one (amber), of the
 * infected one and of the released one, each opened by its tap.
 */
async function* markedVersions(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="malware-mark"]:visible').first()).toBeVisible();
  yield '';
  for (const [name, filter] of [
    ['checked', '[data-state="checked"][data-age="current"]'],
    ['overdue', '[data-state="checked"][data-age="overdue"]'],
    ['malware', '[data-state="malware"]'],
    ['released', '[data-state="released"]'],
  ] as const) {
    await page.locator(`main [data-testid="malware-mark"]${filter}:visible`).first().click();
    await expect(markDetails(page)).toBeVisible();
    yield name;
    await page.keyboard.press('Escape');
    await expect(markDetails(page)).toBeHidden();
  }
}

/** A version's header at the Bastion with its mark, then its details opened by a tap: the class computed from the dates (Q-UI-1540). */
async function* markedHead(page: Page): AsyncGenerator<string> {
  const head = page.locator('main .facts-malware [data-testid="malware-mark"]:visible');
  await expect(head).toBeVisible();
  yield '';
  await head.click();
  await expect(markDetails(page)).toBeVisible();
  yield 'details';
}

/** Every page of the Bastion's web interface the renders hold (R-UI-230), each as the anonymous visitor, in the German pass too. */
export const bastionScreens: readonly Screen[] = [
  { id: 'bastion-start', path: `${B}/`, kinds: ['anonymous'], de: true },
  { id: 'bastion-start-empty', path: `${B}/`, kinds: ['anonymous'], walk: emptyStart, de: true },
  // A project's view (R-UI-273): its repositories, a repository of images, of npm packages, the ClamAV definitions; the files above.
  { id: 'bastion-project-repositories', path: `${P}/repositories`, kinds: ['anonymous'], walk: filterRepositories, de: true, tables: 'quader-data-table' },
  // The list of images and npm's are tables from 1,024 px, in German too (the owner's "Paketliste bei 1024 px: Option e").
  { id: 'bastion-repository-images', path: `${P}/repositories/${remoteSource.key}`, kinds: ['anonymous'], walk: repositoryOpened, de: true, tables: repositoryItems },
  { id: 'bastion-repository-commit-tags', path: `${P}/repositories/${remoteSource.key}`, kinds: ['anonymous'], walk: commitBuildsLast, de: true },
  // A row opened on a page that starts to scroll by it (R-UI-215, the owner's list of 2026-12-02): no column of the list moves.
  { id: 'bastion-repository-images-expand', path: `${P}/repositories/${remoteSource.key}`, kinds: ['anonymous'], walk: expandHoldsColumns('quader-repository-items'), only: [1440, 390] },
  {
    id: 'bastion-repository-npm',
    path: `${P}/repositories/npm-open-source`,
    kinds: ['anonymous'],
    walk: repositoryOpened,
    de: true,
    tables: repositoryItems,
  },
  { id: 'bastion-repository-clamav', path: `${B}/projects/upstream/repositories/clamav`, kinds: ['anonymous'], walk: clamavDatabases, de: true },
  // The switch Hide repositories on (R-UI-274): the project's packages alone, Set up client without the repository, an image's tags
  // and a tag's panel without the select Repository.
  { id: 'bastion-hidden-packages', path: `${P}/packages`, kinds: ['anonymous'], walk: hidden(), de: true },
  { id: 'bastion-hidden-setup', path: `${P}/repositories/${remoteSource.key}/setup?client=docker`, kinds: ['anonymous'], walk: hidden(setupSteps), de: true },
  { id: 'bastion-hidden-image', path: pkg(image), kinds: ['anonymous'], walk: hidden(rowCommandFromList), de: true },
  { id: 'bastion-packages', path: `${P}/packages`, kinds: ['anonymous'], walk: search, tables: 'quader-package-table', de: true },
  { id: 'bastion-packages-malware-mark', path: `${P}/packages`, kinds: ['anonymous'], walk: markedNewest, de: true },
  // The versions of a package with open findings in some of them, and a version with its findings, signatures and files.
  { id: 'bastion-package', path: pkg(publicGradedPackage), kinds: ['anonymous'], de: true },
  // The lists the catalogue left out, each with its sentence in the place of its rows.
  { id: 'bastion-lists-left-out', path: `${pkg(publicGradedPackage)}/-/versions`, kinds: ['anonymous'], walk: listsLeftOut, only: [1440, 390], expected: leftOutAnswers, de: true },
  // What the catalogue lacks for now: the grades, a version's findings, the whole package.
  { id: 'bastion-package-failing', path: `${pkg(publicGradedPackage)}/-/versions`, kinds: ['anonymous'], walk: packageFailing, only: [1440, 390], expected: failingAnswers, notices: failingNotices, de: true },
  // Its table of versions: the column Security, the size under the version and the row's command as an icon, a table from 1,024 px.
  { id: 'bastion-package-versions', path: `${pkg(publicGradedPackage)}/-/versions`, kinds: ['anonymous'], de: true, tables: 'quader-data-table.versions-table' },
  {
    id: 'bastion-version-findings',
    path: `${ver(publicGradedPackage, publicGradedPackage.version)}?tab=vulnerabilities`,
    kinds: ['anonymous'],
    expected: lookups,
    de: true,
  },
  // A NuGet package with its signatures (seeded by signatures.ts) and its dependency groups.
  { id: 'bastion-version-nuget', path: ver(nugetPackage, nugetPackage.versions[1]), kinds: ['anonymous'], expected: lookups, de: true },
  // The panel Badge at the Bastion (R-API-087): the pictures its own catalogue draws, the snippet on its own host.
  { id: 'bastion-version-nuget-badge', path: ver(nugetPackage, nugetPackage.versions[1]), kinds: ['anonymous'], walk: badgeHead, expected: lookups, de: true },
  { id: 'bastion-version-deb', path: ver(debian, debian.version), kinds: ['anonymous'], expected: lookups, de: true },
  // An image of the public remote: its tags, then a tag with its platforms and layers.
  { id: 'bastion-image', path: pkg(image), kinds: ['anonymous'], de: true, tables: 'quader-data-table.versions-table' },
  // A row's Pull or Install of the flat list and of an image's tags, its panel open (R-UI-269): how a visitor pulls a public image.
  { id: 'bastion-packages-menu', path: `${P}/packages`, kinds: ['anonymous'], walk: rowCommandFromList, de: true },
  { id: 'bastion-image-menu', path: pkg(image), kinds: ['anonymous'], walk: rowCommandFromList, de: true },
  { id: 'bastion-image-version', path: ver(image, remoteImage.single), kinds: ['anonymous'], de: true },
  // An Ansible collection opens on its documentation (docs on), its package's own address on its newest version (R-UI-218); a module's
  // page with its tables; the search inside the version with a hit; a project's search that finds a module (R-UI-232).
  { id: 'bastion-collection', path: ver(collection, ansiblePackage.versions[1]), kinds: ['anonymous'], expected: lookups, de: true },
  // A public generic repository's folders and files (R-UI-229): its root with a folder and a file, a nested folder of files, and a file
  // with the panel of its Download, each client's set-up command.
  { id: 'bastion-files', path: downloads, kinds: ['anonymous'], tables: 'quader-folder-view quader-data-table', de: true },
  { id: 'bastion-files-folder', path: `${downloads}/files/${publicDownloads.nested}`, kinds: ['anonymous'], tables: 'quader-folder-view quader-data-table', de: true },
  { id: 'bastion-files-file', path: `${downloads}/files/${publicDownloads.file}`, kinds: ['anonymous'], walk: fileCommands, de: true },
  // The signed file's section Signatures opened (R-BAS-103): the catalogue's report of it, the main installation's words, read-only.
  { id: 'bastion-files-file-signatures', path: `${downloads}/files/${publicDownloads.file}`, kinds: ['anonymous'], walk: fileSignatures, de: true },
  { id: 'bastion-collection-latest', path: pkg(collection), kinds: ['anonymous'], expected: lookups },
  {
    id: 'bastion-collection-entry',
    path: `${ver(collection, ansiblePackage.versions[1])}?doc=module/mount_volume`,
    kinds: ['anonymous'],
    expected: lookups,
    tables: 'quader-ansible-doc-entry quader-data-table',
    de: true,
  },
  {
    id: 'bastion-collection-search',
    path: `${ver(collection, ansiblePackage.versions[1])}?q=mount`,
    kinds: ['anonymous'],
    expected: lookups,
    walk: searchVersion,
    de: true,
  },
  { id: 'bastion-packages-docs', path: `${P}/packages`, kinds: ['anonymous'], walk: searchDocumentation, de: true },
  // The README of an npm and of a NuGet package, which their addresses open on (R-UI-218), and a Debian package's changelog and copyright.
  { id: 'bastion-version-npm', path: pkg(publicReadmePackage), kinds: ['anonymous'], expected: lookups, de: true },
  { id: 'bastion-version-nuget-readme', path: pkg(factsNugetReadme), kinds: ['anonymous'], expected: lookups, de: true },
  // The Debian package of debdocs.ts, whose file holds a changelog of thirty entries and a copyright.
  { id: 'bastion-version-deb-changelog', path: `${ver(docsDeb, docsDeb.version)}?tab=changelog`, kinds: ['anonymous'], expected: lookups, de: true },
  // Its files, of its first architecture alone (Q-BAS-151330, Q-BAS-151331).
  { id: 'bastion-version-deb-files', path: `${ver(docsDeb, docsDeb.version)}?tab=files`, kinds: ['anonymous'], walk: debFiles, only: [1440, 390], expected: lookups, de: true },
  // Its scripts as the package carries them, with the mark in place of the main installation's address (R-BAS-107).
  { id: 'bastion-version-deb-scripts', path: `${ver(docsDeb, docsDeb.version)}?tab=details`, kinds: ['anonymous'], walk: markedScripts, only: [1440, 390], expected: lookups, de: true },
  // A Terraform version's documentation as the catalogue keeps it (Q-BAS-584, Q-BAS-586): the provider's index and one resource's page,
  // and a module's example, each read from the catalogue alone.
  { id: 'bastion-terraform-provider-docs', path: `${ver(terraformProvider, terraformProvider.version)}?tab=documentation`, kinds: ['anonymous'], de: true },
  {
    id: 'bastion-terraform-provider-doc-page',
    path: `${ver(terraformProvider, terraformProvider.version)}?tab=documentation&doc=resources%2Fitem`,
    kinds: ['anonymous'],
    de: true,
  },
  {
    id: 'bastion-terraform-module-example',
    path: `${ver(terraformModule, terraformModule.versions[1])}?tab=examples&doc=examples%2Fbasic`,
    kinds: ['anonymous'],
    de: true,
  },
  { id: 'bastion-imprint', path: `${B}/legal/imprint`, kinds: ['anonymous'], de: true },
  { id: 'bastion-privacy', path: `${B}/legal/privacy`, kinds: ['anonymous'], de: true },
  // The legal bar with "As of" and its drawer (R-UI-226, R-UI-227), each page opened in it.
  { id: 'bastion-legal-drawer', path: `${B}/`, kinds: ['anonymous'], walk: legalDrawers, only: [1440, 390], de: true },
  { id: 'bastion-stale', path: `${P}/packages`, kinds: ['anonymous'], walk: stale, de: true },
  // What a visitor met without (bastion.md R-BAS-128, R-BAS-129): the grade column of a package's versions (one version with open
  // findings, one clean), Set up client of an npm, an OCI and a generic repository (whose configure step defines the function a file's
  // command calls), and the installation's form of a time.
  { id: 'bastion-versions-graded', path: `${pkg(publicGradedPackage)}/-/versions`, kinds: ['anonymous'], de: true },
  // A model's commits (formats/huggingface.md R-HF-014): each named by its branches and tags and dated, newest first by its date, the
  // hash in the commit's details only (R-UI-283), as the main installation's package-huggingface-versions.
  // Its card's image of the commit is the file at the Bastion's package route (bastion.md Q-BAS-568).
  {
    id: 'bastion-model-versions',
    path: pkg(hfModel),
    kinds: ['anonymous'],
    de: true,
    tables: 'quader-data-table.versions-table',
  },
  // A public package whose Node.js has ended (R-VULN-038): its D stands, and its card names the runtime's end of life, at a Bastion too.
  { id: 'bastion-version-runtime', path: `${ver(runtimePublicPackage, runtimePublicPackage.version)}?tab=vulnerabilities`, kinds: ['anonymous'], expected: lookups, de: true },
  { id: 'bastion-setup-npm', path: `${P}/repositories/npm-open-source/setup?client=npm`, kinds: ['anonymous'], walk: setupSteps, de: true },
  { id: 'bastion-setup-oci', path: `${P}/repositories/${remoteSource.key}/setup?client=docker`, kinds: ['anonymous'], walk: setupSteps, de: true },
  // The owner's screen of 2026-11-28: an image's long description in the list of a public repository, closed and opened (R-UI-275).
  { id: 'bastion-repository-oci-description', path: `${P}/repositories/${remoteSource.key}`, kinds: ['anonymous'], walk: descriptionOpened, de: true },
  { id: 'bastion-setup-generic', path: `${downloads}/setup?client=curl`, kinds: ['anonymous'], walk: setupSteps, de: true },
  // NuGet's v2 clients at a Bastion (formats/nuget.md R-NUGET-048): Chocolatey as a Chocolatey package's link opens it, then PowerShell.
  { id: 'bastion-setup-nuget', path: `${P}/repositories/${nugetPackage.repo}/setup?client=chocolatey`, kinds: ['anonymous'], walk: v2Clients, de: true },
  // The clients are the catalogue's document of the formats (bastion.md Q-BAS-590): PyPI's, Cargo's and Composer's, which the Bastion's
  // own table had none of, OCI's eight with ORAS chosen, and a format whose descriptor names no client, which says so and ends its load.
  { id: 'bastion-setup-pypi', path: `${P}/repositories/${pypiRepos.local}/setup`, kinds: ['anonymous'], walk: setupSteps, de: true },
  { id: 'bastion-setup-cargo', path: `${P}/repositories/${cargoRepos.local}/setup`, kinds: ['anonymous'], walk: setupSteps, de: true },
  { id: 'bastion-setup-composer', path: `${P}/repositories/${composerRepos.local}/setup`, kinds: ['anonymous'], walk: setupSteps, de: true },
  { id: 'bastion-setup-oci-clients', path: `${P}/repositories/${remoteSource.key}/setup?client=docker`, kinds: ['anonymous'], walk: ociClients, de: true },
  { id: 'bastion-setup-rubygems', path: `${P}/repositories/${rubygemsRepos.local}/setup`, kinds: ['anonymous'], de: true },
  { id: 'bastion-time-iso', path: `${P}/packages`, kinds: ['anonymous'], walk: isoTime, de: true },
  { id: 'bastion-not-ready', path: `${B}/`, kinds: ['anonymous'], walk: notReady, expected: notReadyAnswer, de: true },
  { id: 'bastion-not-found', path: `${B}/projects/${otherProject}/nothing-here`, kinds: ['anonymous'], de: true },
  // The malware mark at the Bastion (R-UI-258): a package's versions with their marks and their details; the newest version's header,
  // details and Files tab under today's signatures; a version under older signatures, an overdue one, an infected and a released one; and
  // an image's tag of two platforms with its parts. The image is image-source's, both platforms stored: the Bastion shows public
  // repositories, and the remote image-cache, whose tag has a platform it never fetched (malware-marks-image-partial), is private.
  { id: 'bastion-malware-versions', path: `${pkg(checksums)}/-/versions`, kinds: ['anonymous'], walk: markedVersions, de: true },
  { id: 'bastion-malware-current', path: ver(checksums, '1.4.0'), kinds: ['anonymous'], expected: lookups, walk: markedVersion, de: true },
  { id: 'bastion-malware-older', path: ver(checksums, '1.3.0'), kinds: ['anonymous'], expected: lookups, walk: markedHead, de: true },
  { id: 'bastion-malware-overdue', path: ver(checksums, '1.2.0'), kinds: ['anonymous'], expected: lookups, walk: markedHead, de: true },
  { id: 'bastion-malware-infected', path: ver(checksums, '1.1.0'), kinds: ['anonymous'], expected: lookups, walk: markedHead, de: true },
  { id: 'bastion-malware-released', path: ver(checksums, '1.0.0'), kinds: ['anonymous'], expected: lookups, walk: markedHead, de: true },
  { id: 'bastion-malware-image', path: ver(image, remoteImage.partial), kinds: ['anonymous'], walk: markedVersion, de: true },
  // An image's grade at the Bastion (R-UI-258, R-VULN-052): scanned under a database six days older than today's, its details opened.
  { id: 'bastion-grade-details-image', path: ver(image, remoteImage.single), kinds: ['anonymous'], walk: bastionGradeDetails, de: true },
];

/** The state a job ended in, after at most five minutes. */
async function jobEnd(admin: Api, id: string): Promise<string> {
  for (let i = 0; i < 300; i++) {
    const read = await admin.get(`/api/v1/system/jobs/${id}`);
    await expectStatus(read, [200], 'the run of the public catalogue');
    const state = ((await read.json()) as { state: string }).state;
    if (!['queued', 'running', 'cancelling'].includes(state)) return state;
    await new Promise((r) => setTimeout(r, 1000));
  }
  return 'not ended within five minutes';
}

/** The packages the Bastion's screens open: the setup waits until the Bastion's catalogue holds each. */
const shown: readonly { readonly format: string; readonly name: string }[] = [
  publicGradedPackage,
  publicReadmePackage,
  nugetPackage,
  factsNugetReadme,
  debian,
  docsDeb,
  image,
  collection,
  { format: publicMalwarePackage.format, name: publicMalwarePackage.name },
  hfModel,
];

/**
 * After the seed: the public catalogue's builder runs once more (the seed's writes through the database send no signal), and the setup
 * waits until the profile's Bastion has mirrored what that run built and holds every package its screens open. Nothing when no Bastion
 * answers (UI_BASTION=0): its screens fail then.
 */
export async function awaitBastionCatalogue(admin: Api): Promise<void> {
  const bastion = await request.newContext({ baseURL: bastionEdge, ignoreHTTPSErrors: true });
  try {
    const first = await bastion.get('/ui/data/v1/state').catch(() => null);
    if (first === null) {
      console.log(`setup: no Bastion answers at ${bastionEdge}; the Bastion's screens will fail`);
      return;
    }
    // A run that is queued already (a trigger of the seed's publishes) reads everything when it starts and is waited for; one that
    // runs already may have started before the seed's last writes, so another follows it.
    for (let attempt = 0; ; attempt++) {
      const run = await admin.post('/api/v1/system/tasks/bastion-catalogue/run', {});
      await expectStatus(run, [202, 409], 'a run of the public catalogue');
      const job = ((await run.json()) as { job: { id: string; state: string } }).job;
      const ended = await jobEnd(admin, job.id);
      if (ended !== 'succeeded') throw new Error(`the run of the public catalogue ended ${ended}`);
      if (run.status() === 202 || job.state === 'queued') break;
      if (attempt === 3) throw new Error('the public catalogue was running at every one of four starts');
    }
    const built = Date.now();
    for (let i = 0; i < 120; i++) {
      const state = await bastion.get('/ui/data/v1/state');
      const confirmed = state.ok() ? Date.parse(((await state.json()) as { confirmedAt: string }).confirmedAt) : 0;
      if (confirmed > built) {
        const missing: string[] = [];
        for (const p of shown) {
          const found = await bastion.get(`/ui/data/v1/packages/lookup?format=${p.format}&name=${encodeURIComponent(p.name)}`);
          if (!found.ok()) missing.push(`${p.format} ${p.name}`);
        }
        const files = await bastion.get('/ui/data/v1/files');
        const held = files.ok() ? ((await files.json()) as { items: string[] }).items : [];
        if (!held.includes(`${otherProject}/${publicDownloads.repo}`)) missing.push(`the files of ${otherProject}/${publicDownloads.repo}`);
        if (missing.length === 0) return;
        throw new Error(`the Bastion's catalogue lacks ${missing.join(', ')} after the builder's run`);
      }
      await new Promise((r) => setTimeout(r, 1000));
    }
    throw new Error(`the Bastion at ${bastionEdge} did not confirm its catalogue within two minutes of the builder's run`);
  } finally {
    await bastion.dispose();
  }
}
