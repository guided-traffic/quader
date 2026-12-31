import { Locator, Page, Route, expect } from '@playwright/test';
import { Schema, amend, answer, problem } from './answer';
import { leaveRoutes, replaceRoutes } from './routes';

/**
 * The tab Upstream of a remote repository (remote-curation.md R-CUR-018) and its states. No render reaches an upstream of the
 * internet (Q-UI-2149: `make ui-renders` fails a pass whose server asked one), so the walks answer the catalogue, the requests, the
 * rules and the preview in the browser with what an npm, a Debian and an OCI remote answer: a search with every state of a hit, a
 * package with thousands of versions, the requests of several people and of clients, the upstream assumed offline, the budget used up,
 * a document too large, a reader in mode `onlyAllowed` with hits withheld, an OCI upstream that offers only the lookup by name, and a
 * Debian remote's suites with its index search. Nothing is changed on the server: a write the walk does not make stays unmade.
 */

/** The time `minutes` from now, RFC 3339: the answers' times stay relative to the run. */
function at(minutes: number): string {
  return new Date(Date.now() + minutes * 60_000).toISOString();
}

type Decision = Schema<'DeliveryDecision'>;
type Kind = NonNullable<Decision['decidedBy']['kind']>;

const notAllowed: Decision = { delivered: false, reason: 'notAllowed', decidedBy: { mode: 'onlyAllowed' } };
const allExceptBlocked: Decision = { delivered: true, decidedBy: { mode: 'allExceptBlocked' } };
const allowedBy = (subject: string, kind: Kind = 'package'): Decision => ({ delivered: true, decidedBy: { kind, subject, effect: 'allow' } });
const blockedBy = (subject: string, kind: Kind = 'package'): Decision => ({ delivered: false, reason: 'blocked', decidedBy: { kind, subject, effect: 'block' } });

/** A refusal of the catalogue as the server writes one, with the seconds of its Retry-After. */
function refuse(route: Route, status: number, code: string, detail: string, retryAfter?: number): Promise<void> {
  return problem(route, { type: `/api/v1/problems/${code}`, code, title: code, status, detail }, { headers: retryAfter ? { 'Retry-After': String(retryAfter) } : {} });
}

const apiOf = (suffix: string) => (url: URL): boolean => new RegExp(`^/api/v1/projects/[^/]+/repositories/[^/]+/${suffix}$`).test(url.pathname);
export const capsUrl = apiOf('upstream');
export const searchUrl = apiOf('upstream/search');
export const levelsUrl = apiOf('upstream/levels');
export const packageUrl = apiOf('upstream/package');
export const verdictsUrl = apiOf('upstream/vulnerabilities');
export const requestsUrl = apiOf('delivery-requests');
const rulesUrl = apiOf('delivery-rules');
export const previewUrl = apiOf('downloads/preview');

// ---- npm ----

export function npmCaps(over: Partial<Schema<'UpstreamCatalogue'>> = {}): Schema<'UpstreamCatalogue'> {
  return {
    search: 'upstream',
    searchWindow: 5250,
    searchHint: 'npmRegistry',
    guide: 'npm',
    sites: [],
    levels: ['scope'],
    levelsReason: null,
    sizes: 'unknown',
    hosts: ['replicate.npmjs.com'],
    mode: 'onlyAllowed',
    rules: 42,
    openRequests: 3,
    queue: { waiting: 12, running: 4, failed: 2, done: 230 },
    maySetRules: true,
    ...over,
  };
}

/** A hit as the API answers it to whoever may set rules: its package level, what it inherits and its version rules (R-CUR-024). */
function hit(name: string, over: Partial<Schema<'UpstreamHit'>> = {}): Schema<'UpstreamHit'> {
  const delivery = over.delivery ?? notAllowed;
  return {
    name, description: '', latest: '1.0.0', updated: at(-60 * 24 * 3), flags: [], delivery, stored: 'none', request: null,
    level: delivery, inherited: notAllowed, versionRules: { allow: 0, block: 0 }, ...over,
  };
}

/** The hits of "gitlab" on the npm registry: every state of a hit, a long name and a long description. */
function npmHits(): Schema<'UpstreamHit'>[] {
  return [
    hit('@gitlab/ui', { description: 'GitLab UI Components', latest: '124.0.3', delivery: allowedBy('@gitlab/*', 'section'), stored: 'partial' }),
    hit('gitlab-ai-provider', { description: 'An AI SDK provider for GitLab Duo and the GitLab language server', latest: '4.98.1', stored: 'partial', versionRules: { allow: 1, block: 1 } }),
    hit('@gitbeaker/rest', { description: 'Cross Platform implementation of the GitLab API', latest: '43.8.0', request: { id: 'req-1', askers: 2, refusals: 14 } }),
    hit('gitlab', { description: 'GitLab API Nodejs library.', latest: '14.2.2', flags: ['deprecated'], delivery: blockedBy('gitlab') }),
    hit('@customer-portal-release-engineering/gitlab-merge-request-pipeline-status-reporter-for-the-frontend-monorepo', {
      description:
        'Reports the state of every merge request pipeline of the frontend monorepo to the release engineering dashboard, with the jobs that failed, their logs, the reviewers who still have to approve and the environments a deployment would touch.',
      latest: '12.0.0-rc.3',
      flags: ['prerelease'],
    }),
    hit('python-gitlab-compat', { description: 'Helpers that read the configuration file of python-gitlab', latest: '0.3.1' }),
  ];
}

/**
 * 3,893 versions, the newest 24 on the first page, with every state a version can have. The API answers 100 a page; the walk answers
 * fewer, since the screen's paging reads the same with 24 rows and a page of 100 stacked at 390 px is a picture of 20,000 px.
 */
function npmVersions(name: string, level: Decision = notAllowed): Schema<'UpstreamVersion'>[] {
  const out: Schema<'UpstreamVersion'>[] = [];
  for (let i = 0; i < 24; i++) {
    const minor = 99 - i;
    const version = i === 0 ? '5.0.0-beta.2' : i === 8 ? '4.91.0-canary.bfb9accdc' : `4.${minor}.${i % 3}`;
    let delivery = level;
    let stored: Schema<'UpstreamVersion'>['stored'] = 'none';
    let queued: Schema<'UpstreamQueued'> = null;
    let request: Schema<'UpstreamRequestState'> = null;
    const flags: string[] = i === 0 || i === 8 ? ['prerelease'] : [];
    if (i === 1) delivery = allowedBy(`${name}@${version}`, 'version');
    if (i === 1) stored = 'whole';
    if (i === 2) stored = 'whole'; // examined: stored, not delivered
    if (i === 3) queued = { id: 'q-1', state: 'running', origin: 'person', attempts: 1, maxAttempts: 5, nextAttemptAt: null };
    if (i === 4) queued = { id: 'q-2', state: 'waiting', origin: 'request', attempts: 0, maxAttempts: 5, nextAttemptAt: null };
    if (i === 5) request = { id: 'req-3', askers: 1, refusals: 0 };
    if (i === 6) delivery = blockedBy(`${name}@${version}`, 'version');
    if (i === 7) flags.push('deprecated');
    out.push({
      version,
      published: at(-60 * 24 * (i * 4 + 1)),
      size: i % 4 === 0 ? 2_412_448 + i * 1024 : null,
      unpackedSize: i % 4 === 0 ? null : 182_331 + i * 512,
      flags,
      platforms: [],
      digest: null,
      delivery,
      stored,
      queued,
      request,
      inherited: level,
    });
  }
  return out;
}

function npmPackage(name: string, over: Partial<Schema<'UpstreamPackage'>> = {}): Schema<'UpstreamPackage'> {
  return {
    mayDownload: true, askedVersion: null, partial: false, commitTags: 0, displayName: null,
    name,
    description: 'An AI SDK provider for GitLab Duo and the GitLab language server',
    // Eight npm tags (Q-UI-1190, Q-UI-1191): five on the pre-release, one of them long, so its row shows three and "+2 more"; `latest`
    // on the row the hit's column Latest names; one on a version past the 24 rows the walk answers, which only the filter reaches.
    tags: {
      latest: '4.98.1',
      next: '5.0.0-beta.2',
      beta: '5.0.0-beta.2',
      canary: '5.0.0-beta.2',
      'eap-ai-hybridinference-experimental': '5.0.0-beta.2',
      rc: '5.0.0-beta.2',
      'v4-lts': '4.97.2',
      'legacy-node16': '3.12.4',
    },
    delivery: notAllowed,
    stored: 'partial',
    request: null,
    level: notAllowed,
    inherited: notAllowed,
    versionRules: { allow: 1, block: 1 },
    versions: npmVersions(name),
    total: 3893,
    nextCursor: 'bW9yZQ',
    done: false,
    note: null,
    ...over,
  };
}

function verdicts(body: { name: string; versions: string[] }): Schema<'UpstreamVulnerabilities'> {
  return {
    notCovered: false,
    versions: body.versions.map((version, i) =>
      i === 5
        ? { version, stored: false, verdict: 'blocked', reason: 'malicious', advisoryId: 'MAL-2026-1184', enforced: true }
        : { version, stored: false, verdict: 'none', reason: null, advisoryId: null, enforced: true },
    ),
  };
}

function download(over: Partial<Schema<'RemoteDownload'>>): Schema<'RemoteDownload'> {
  return {
    id: 'dl-1',
    name: '',
    version: '',
    index: false,
    origin: 'request',
    state: 'running',
    outcome: null,
    attempts: 1,
    maxAttempts: 5,
    nextAttemptAt: null,
    startedBy: null,
    bulk: null,
    request: null,
    files: 1,
    stored: 0,
    present: 0,
    refused: 0,
    bytes: 0,
    occurrences: 1,
    failure: null,
    createdAt: at(-5),
    startedAt: at(-1),
    finishedAt: null,
    delivery: 'notAllowed',
    progress: null,
    mayAct: false,
    ...over,
  };
}

function request(over: Partial<Schema<'DeliveryRequest'>>): Schema<'DeliveryRequest'> {
  return {
    id: 'req-x',
    name: '',
    version: null,
    state: 'open',
    askers: [],
    askerCount: 0,
    refusals: 0,
    firstAt: at(-60 * 26),
    lastAt: at(-12),
    examination: null,
    examined: [],
    examinationRefused: null,
    decidedBy: null,
    decidedAt: null,
    declineReason: null,
    ...over,
  };
}

/** The open entries those who decide see: people's asks with notes, clients' refusals, an examination running. */
function openRequests(): Schema<'DeliveryRequest'>[] {
  return [
    request({
      id: 'req-1',
      name: '@gitbeaker/rest',
      askers: [
        { id: null, name: 'Sam Example', note: 'We need it for the release tooling that opens merge requests.', askedAt: at(-60 * 20) },
        { id: null, name: 'Priya Example', note: null, askedAt: at(-60 * 5) },
      ],
      askerCount: 2,
      refusals: 14,
      examined: [{ version: '43.8.0', fetchedAt: at(-60 * 19), files: 1 }],
      examination: download({ name: '@gitbeaker/rest', version: '43.8.0', state: 'done', outcome: 'completed', stored: 1 }),
    }),
    request({ id: 'req-2', name: 'axios', version: '0.21.1', refusals: 3, lastAt: at(-40) }),
    request({
      id: 'req-3',
      name: '@customer-portal-release-engineering/gitlab-merge-request-pipeline-status-reporter-for-the-frontend-monorepo',
      version: '12.0.0-rc.3',
      askers: [{ id: null, name: 'Sam Example', note: null, askedAt: at(-30) }],
      askerCount: 1,
      examination: download({ name: 'x', version: '12.0.0-rc.3', state: 'running' }),
    }),
  ];
}

/** A reader's own entries: one open, one declined with its reason. */
function myRequests(): Schema<'DeliveryRequest'>[] {
  return [
    request({ id: 'req-2', name: 'axios', version: '0.21.1', askers: [{ id: null, name: null, note: 'For the legacy portal build.', askedAt: at(-50) }], askerCount: 1 }),
    request({
      id: 'req-9',
      name: 'left-pad',
      state: 'declined',
      askers: [{ id: null, name: null, note: null, askedAt: at(-60 * 48) }],
      askerCount: 1,
      declineReason: 'Use String.prototype.padStart instead; the package is unmaintained.',
      decidedAt: at(-60 * 30),
    }),
  ];
}

function rules(): Schema<'DeliveryRule'>[] {
  const by = { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e0a11', name: 'Priya Example' };
  return [
    { id: 'r1', kind: 'section', subject: '@gitlab/*', pattern: '@gitlab/*', effect: 'allow', note: 'Everything GitLab publishes under its scope.', requestId: null, createdBy: by, createdAt: at(-60 * 24 * 2) },
    { id: 'r2', kind: 'package', subject: 'gitlab', name: 'gitlab', effect: 'block', note: '', requestId: null, createdBy: by, createdAt: at(-60 * 24 * 3) },
    {
      id: 'r3',
      kind: 'version',
      subject: 'gitlab-ai-provider@4.98.1',
      name: 'gitlab-ai-provider',
      version: '4.98.1',
      effect: 'allow',
      note: 'Allowed after the examination of 2026-11-20: no malware, no finding.',
      requestId: 'req-0',
      createdBy: by,
      createdAt: at(-60 * 24 * 4),
    },
    {
      id: 'r4',
      kind: 'section',
      subject: '@customer-portal-release-engineering-internal-tools/*',
      pattern: '@customer-portal-release-engineering-internal-tools/*',
      effect: 'block',
      note: '',
      requestId: null,
      createdBy: null,
      createdAt: at(-60 * 24 * 9),
    },
  ];
}

const preview: Schema<'RemoteDownloadPreview'> = {
  versions: 212,
  packages: null,
  bytes: null,
  sizeUnknown: 212,
  stored: 2,
  notDelivered: 210,
  notVersions: 0,
  prereleases: 48,
  bounds: { maxVersions: 10000, maxBytes: 107374182400, includePrereleases: false, fromVersion: null, toVersion: null, toInclusive: true },
  note: 'sizes_unannounced',
  // What keeping the package in sync would do (R-CUR-027): the two delivered versions it has not stored.
  sync: { versions: 2, delivered: true, intervalSeconds: 3600, paused: false, existing: null, listedAtLookup: false },
};

/** The preview of what the dialog asks: a range of versions (Q-CUR-190) counts the 37 versions between its bounds and keeps them. */
function previewOf(
  body: { readonly fromVersion?: string | null; readonly toVersion?: string | null; readonly toInclusive?: boolean; readonly includePrereleases?: boolean } | null,
): Schema<'RemoteDownloadPreview'> {
  const from = body?.fromVersion ?? null;
  const to = body?.toVersion ?? null;
  // The pre-releases the default leaves out are said under the box that takes them in (Q-CUR-304).
  if (body?.includePrereleases) return { ...preview, versions: 260, sizeUnknown: 260, prereleases: 0, bounds: { ...preview.bounds, includePrereleases: true } };
  if (!from && !to) return preview;
  return {
    ...preview,
    versions: 37,
    prereleases: 6,
    sizeUnknown: 37,
    stored: 2,
    notDelivered: 35,
    bounds: { ...preview.bounds, fromVersion: from, toVersion: to, toInclusive: body?.toInclusive !== false },
  };
}

/** Every call of the tab answered as an npm remote in mode `onlyAllowed` answers it; `over` changes one call's answer. */
export async function answerNpm(p: Page, over: { caps?: (r: Route) => Promise<void>; search?: (r: Route) => Promise<void>; pkg?: (r: Route) => Promise<void> } = {}): Promise<void> {
  // The new answers in place of the old ones with no moment between (Q-UI-2176): a read of the tab in that moment went to npmjs.org.
  await replaceRoutes(p, async () => {
    await p.route(capsUrl, over.caps ?? ((r) => answer<'UpstreamCatalogue'>(r, npmCaps())));
    await p.route(searchUrl, over.search ?? ((r) => {
      const q = new URL(r.request().url()).searchParams.get('q') ?? '';
      if (q === 'zzqx') return answer<'UpstreamSearchPage'>(r, { hits: [], total: 0, nextCursor: null, done: true, truncated: false, note: null, withheld: null });
      return answer<'UpstreamSearchPage'>(r, { hits: npmHits(), total: 11235, nextCursor: 'bW9yZQ', done: false, truncated: true, note: null, withheld: null });
    }));
    await p.route(levelsUrl, (r) => answer<'UpstreamLevelPage'>(r, { levels: [], unread: [], packages: [], total: null, nextCursor: null, done: true, note: null, withheld: null, unknown: null }));
    await p.route(packageUrl, over.pkg ?? ((r) => answer<'UpstreamPackage'>(r, packageOf(new URL(r.request().url()).searchParams.get('name') ?? 'gitlab-ai-provider'))));
    await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, verdicts(r.request().postDataJSON())));
    await p.route(requestsUrl, (r) => {
      if (r.request().method() !== 'GET') return r.fallback();
      const mine = new URL(r.request().url()).searchParams.get('mine') === 'true';
      return answer<'DeliveryRequestPage'>(r, { items: mine ? myRequests() : openRequests(), nextCursor: null });
    });
    await p.route(rulesUrl, (r) => (r.request().method() === 'GET' ? answer<'DeliveryRulePage'>(r, { items: rules(), nextCursor: null }) : r.fallback()));
    await p.route(previewUrl, (r) => answer<'RemoteDownloadPreview'>(r, previewOf(r.request().postDataJSON())));
  });
}

/**
 * The package a lookup answers: `axios` allowed by its package rule with one version blocked (R-CUR-024's mixed switches), every other
 * name the not allowed `gitlab-ai-provider` of the search.
 */
function packageOf(name: string): Schema<'UpstreamPackage'> {
  if (name !== 'axios') return npmPackage(name);
  const level = allowedBy('axios');
  return npmPackage(name, { delivery: level, level, inherited: notAllowed, versionRules: { allow: 1, block: 1 }, versions: npmVersions(name, level) });
}

/** The package and the hits of a repository in mode `allExceptBlocked` without a rule: every switch on, the cache's Download. */
function deliveredByMode(name: string): Schema<'UpstreamPackage'> {
  const all = allExceptBlocked;
  const versions = npmVersions(name, all).map((v, i): Schema<'UpstreamVersion'> => ({ ...v, delivery: all, inherited: all, stored: i === 1 ? 'whole' : 'none', request: null }));
  return npmPackage(name, { delivery: all, level: all, inherited: all, versionRules: { allow: 0, block: 0 }, versions });
}

/**
 * A package allowed with a range of versions in mode `allExceptBlocked` (R-CUR-026): from 4.80.1 below 5.0.0, so the newest
 * pre-release lies above it and the oldest versions below it, each with the badge Outside the allowed versions; one version outside the
 * range switched on by its own allow.
 */
function rangedPackage(name: string): Schema<'UpstreamPackage'> {
  const range = { fromVersion: '4.80.1', toVersion: '5.0.0', toInclusive: false };
  const all = allExceptBlocked;
  const level: Decision = { delivered: true, decidedBy: { kind: 'package', subject: name, effect: 'allow', range } };
  const outside: Decision = { delivered: false, reason: 'outsideRange', decidedBy: { kind: 'package', subject: name, effect: 'allow', range } };
  const inside = (v: string): boolean => {
    if (v.startsWith('5.')) return false;
    const minor = Number(v.split('.')[1]);
    return minor > 80 || (minor === 80 && !v.endsWith('.0'));
  };
  const versions = npmVersions(name, level).map((v, i) => {
    const version = v.version;
    const own = i === 1 ? allowedBy(`${name}@${version}`, 'version') : null;
    return { ...v, delivery: own ?? (inside(version) ? level : outside), inherited: inside(version) ? level : outside, queued: null, request: null };
  });
  return npmPackage(name, { delivery: level, level, inherited: all, versionRules: { allow: 1, block: 0 }, versions });
}

/** A query of the tab's address, the page reloaded with the answers in place. */
export async function open(p: Page, query: string): Promise<void> {
  const url = new URL(p.url());
  url.search = query;
  await p.goto(url.toString());
}

/**
 * A query of the tab's address taken in place, as the browser's Back and Forward hand one to the app's router: the tab searches or looks
 * up again and keeps the capabilities it read at its load (`capsRead` of remote-upstream.ts), so a state whose answers change only the
 * search or the package needs no reload of the page (`open`).
 */
async function requery(p: Page, query: string): Promise<void> {
  await p.evaluate((search) => {
    const url = new URL(location.href);
    url.search = search;
    history.pushState(null, '', url);
    dispatchEvent(new PopStateEvent('popstate', { state: null }));
  }, query);
}

export const tab = 'main quader-remote-upstream';

/**
 * The tab as it opens (the server's answers: an npm remote asks its upstream nothing until a search or a lookup), then answered as an
 * npm remote: a search with every state of a hit and the requests set apart (a reader sees its own), a package opened to its versions,
 * the rule list and the preview of a bulk for those who decide, a lookup by name, a package every version of which is delivered, a
 * package's range and a search without a hit. What the upstream, the reader's mode or the guard refuses is the next screen's walk
 * ({@link upstreamRefusedWalk}): one walk of both took 56 pictures in the light scheme, the most of any screen, and ran into the five
 * minutes of a test on a loaded runner (Q-UI-2380). The controls by their place, never their words: the German pass walks the tab too
 * (UI_RENDERS_LOCALE=de).
 */
export async function* upstreamTabWalk(p: Page): AsyncGenerator<string> {
  await expect(p.locator(`${tab} [data-testid="upstream-state"], ${tab} form.search`).first()).toBeVisible();
  yield '';
  await answerNpm(p);
  await open(p, '?q=gitlab');
  await expect(p.locator(`${tab} tbody tr:not(.expansion)`)).toHaveCount(6);
  await expect(p.locator(`${tab} [data-testid="upstream-requests"]`)).toBeVisible();
  yield 'search';
  await p.locator(`${tab} button[aria-controls="up-gitlab-ai-provider"]`).click();
  await expect(p.locator(`${tab} quader-upstream-package tbody tr`).first()).toBeVisible();
  yield 'package';
  const rulesButton = p.locator(`${tab} [data-testid="upstream-rules"]`);
  if ((await rulesButton.count()) > 0) {
    await rulesButton.click();
    await expect(p.locator('quader-delivery-rules-dialog tbody tr').first()).toBeVisible();
    yield 'rules';
    await p.keyboard.press('Escape');
    await expect(p.locator('quader-delivery-rules-dialog')).toBeHidden();
  }
  const every = p.locator(`${tab} [data-testid="upstream-download-every"]`).first();
  if ((await every.count()) > 0) {
    await every.click();
    await expect(p.locator('quader-download-preview-dialog [data-testid="download-preview"]')).toBeVisible();
    yield 'preview';
    // A range of versions (Q-CUR-190, Q-CUR-194): from a version the package lists, below one typed; the preview counts it again.
    await p.locator('#preview-from-version').fill('4.80.1');
    await p.locator('#preview-from-version').press('Tab');
    await p.locator('#preview-to-version').fill('5.0.0');
    await p.locator('#preview-to-version').press('Tab');
    await p.locator('quader-download-preview-dialog select.to-inclusive').selectOption('below');
    await expect(p.locator('quader-download-preview-dialog [data-testid="download-preview"] dd').first()).toHaveText('37');
    yield 'preview-range';
    await p.keyboard.press('Escape');
    await expect(p.locator('quader-download-preview-dialog')).toBeHidden();
  }
  await requery(p, '?name=axios');
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first()).toBeVisible();
  yield 'lookup';
  // Mode allExceptBlocked without a rule: the package's switch and every version's on, the cache's Download (R-CUR-024).
  await answerNpm(p, {
    caps: (r) => answer<'UpstreamCatalogue'>(r, npmCaps({ mode: 'allExceptBlocked', rules: 0, openRequests: 0 })),
    search: (r) => answer<'UpstreamSearchPage'>(r, { hits: npmHits().map((h) => ({ ...h, delivery: allExceptBlocked, level: allExceptBlocked })), total: 11235, nextCursor: null, done: true, truncated: true, note: null, withheld: null }),
    pkg: (r) => answer<'UpstreamPackage'>(r, deliveredByMode(new URL(r.request().url()).searchParams.get('name') ?? 'gitlab-ai-provider')),
  });
  await open(p, '?q=gitlab');
  await p.locator(`${tab} button[aria-controls="up-gitlab-ai-provider"]`).click();
  await expect(p.locator(`${tab} quader-upstream-package tbody tr`).first()).toBeVisible();
  yield 'package-delivered';
  // A range of the package's allow (R-CUR-026): the line under the switch with Limit versions…, the versions outside it with their
  // badge and the package's range as their rule. The dialog is rendered in the image's walk (upstreamLookupWalk).
  await answerNpm(p, {
    caps: (r) => answer<'UpstreamCatalogue'>(r, npmCaps({ mode: 'allExceptBlocked', rules: 2, openRequests: 0 })),
    pkg: (r) => answer<'UpstreamPackage'>(r, rangedPackage(new URL(r.request().url()).searchParams.get('name') ?? 'gitlab-ai-provider')),
  });
  await open(p, '?name=gitlab-ai-provider');
  await expect(p.locator(`${tab} [data-testid="upstream-package-range"]`)).toBeVisible();
  yield 'package-range';
  await answerNpm(p);
  await open(p, '?q=zzqx');
  await expect(p.locator(`${tab} quader-data-table`)).toBeVisible();
  yield 'no-hit';
  await leaveRoutes(p);
}

/**
 * The tab of the npm remote when it shows less than was asked: the budget used up, a document too large, the upstream assumed offline,
 * a reader in mode `onlyAllowed` with hits withheld and a lookup of a package not allowed, and a search, a level and a lookup the guard
 * kept from the upstream.
 */
export async function* upstreamRefusedWalk(p: Page): AsyncGenerator<string> {
  await answerNpm(p, { search: (r) => refuse(r, 429, 'catalogue_budget_exhausted', 'The upstream catalogue budget of web-frontend/npmjs is used up.', 40) });
  await open(p, '?q=gitlab');
  await expect(p.locator(`${tab} [data-testid="upstream-list-state"]`)).toBeVisible();
  yield 'budget';
  await answerNpm(p, { pkg: (r) => refuse(r, 502, 'catalogue_answer_too_large', 'The document is larger than 64 MiB.') });
  await requery(p, '?name=typescript');
  await expect(p.locator(`${tab} [data-testid="upstream-package-state"]`)).toBeVisible();
  yield 'too-large';
  await answerNpm(p, { caps: (r) => refuse(r, 503, 'upstream_assumed_offline', 'The upstream of web-frontend/npmjs is assumed to be offline.', 600) });
  await open(p, '');
  await expect(p.locator(`${tab} [data-testid="upstream-state"]`)).toBeVisible();
  yield 'offline';
  // A reader in mode onlyAllowed: the hits that are not delivered are withheld, with the sentence that says how to ask for one.
  await answerNpm(p, {
    caps: (r) => answer<'UpstreamCatalogue'>(r, npmCaps({ openRequests: null, maySetRules: false })),
    search: (r) =>
      answer<'UpstreamSearchPage'>(r, { hits: npmHits().filter((h) => h.delivery.delivered), total: 11235, nextCursor: null, done: true, truncated: true, note: null, withheld: 14 }),
  });
  await open(p, '?q=gitlab');
  await expect(p.locator(`${tab} [data-testid="upstream-withheld"]`)).toBeVisible();
  yield 'withheld';
  // The same reader looks up a package that is not allowed: its name and the way to ask, no versions (Q-CUR-280).
  await answerNpm(p, {
    caps: (r) => answer<'UpstreamCatalogue'>(r, npmCaps({ openRequests: null, maySetRules: false })),
    pkg: (r) => answer<'UpstreamPackage'>(r, hiddenPackage(new URL(r.request().url()).searchParams.get('name') ?? 'gitlab-ai-provider')),
  });
  await open(p, '?name=gitlab-ai-provider');
  await expect(p.locator(`${tab} [data-testid="upstream-package-note"]`)).toBeVisible();
  yield 'not-allowed';
  // What the guard keeps from the upstream (R-CUR-008, Q-UI-2142): a search naming the blocked scope @acme, the level @acme answered
  // from the two packages the repository holds, and a lookup of a blocked name answered by its one stored version.
  await answerNpm(p, {
    search: (r) => answer<'UpstreamSearchPage'>(r, { hits: [], total: 0, nextCursor: null, done: true, truncated: false, note: 'guarded', withheld: null }),
    pkg: (r) => answer<'UpstreamPackage'>(r, guardedPackage(new URL(r.request().url()).searchParams.get('name') ?? '@acme/billing-client')),
  });
  await p.route(levelsUrl, (r) => answer<'UpstreamLevelPage'>(r, guardedLevel()));
  await open(p, '?q=acme+billing');
  await expect(p.locator(`${tab} [data-testid="upstream-guarded"]`)).toBeVisible();
  yield 'guarded-search';
  await open(p, '?level=%40acme');
  await expect(p.locator(`${tab} [data-testid="upstream-guarded"]`)).toBeVisible();
  yield 'guarded-level';
  await open(p, '?name=%40acme%2Fbilling-client');
  await expect(p.locator(`${tab} [data-testid="upstream-package-note"]`)).toBeVisible();
  yield 'guarded-lookup';
  // The same of a name whose version list the repository holds in part, the pages a client read before the block (Q-NUGET-42900).
  await answerNpm(p, {
    pkg: (r) => answer<'UpstreamPackage'>(r, { ...guardedPackage(new URL(r.request().url()).searchParams.get('name') ?? '@acme/billing-client'), note: 'guardedPart' }),
  });
  await open(p, '?name=%40acme%2Fbilling-client');
  await expect(p.locator(`${tab} [data-testid="upstream-package-note"]`)).toBeVisible();
  yield 'guarded-part';
  await leaveRoutes(p);
}

/**
 * A package as the auditor reads it, who may read the metadata and download nothing: a version that is delivered and not stored, one held
 * back and one blocked stand in the list, and no act beside them (Q-CUR-46530).
 */
export async function* upstreamAuditorWalk(p: Page): AsyncGenerator<string> {
  await answerNpm(p, {
    caps: (r) => answer<'UpstreamCatalogue'>(r, npmCaps({ openRequests: null, maySetRules: false })),
    pkg: (r) => {
      const name = new URL(r.request().url()).searchParams.get('name') ?? 'gitlab-ai-provider';
      const versions = npmVersions(name).slice(0, 8);
      versions[7] = { ...versions[7]!, delivery: allowedBy(`${name}@${versions[7]!.version}`, 'version') };
      return answer<'UpstreamPackage'>(r, npmPackage(name, { versions, total: 8, nextCursor: null, done: true, mayDownload: false }));
    },
  });
  await open(p, '?name=gitlab-ai-provider');
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`)).toHaveCount(8);
  await expect(p.locator(`${tab} quader-upstream-package tbody button`)).toHaveCount(0);
  yield 'package';
  await leaveRoutes(p);
}

/** A reader's lookup of a package mode onlyAllowed does not deliver: its name and state, no version, nothing asked of the upstream. */
function hiddenPackage(name: string): Schema<'UpstreamPackage'> {
  return {
    mayDownload: true, askedVersion: null, partial: false, commitTags: 0, displayName: null,
    name, description: '', tags: {}, delivery: notAllowed, stored: 'none', request: null, versions: [], total: null, nextCursor: null,
    done: true, about: null, readme: false, note: 'notAllowed',
  };
}

/** A blocked name answered from the repository: the one version a client fetched before the block, stored whole. */
function guardedPackage(name: string): Schema<'UpstreamPackage'> {
  const blocked: Decision = { delivered: false, reason: 'blocked', decidedBy: { kind: 'section', subject: '@acme/*', effect: 'block' } };
  const version: Schema<'UpstreamVersion'> = {
    version: '2.14.0', published: at(-60 * 24 * 40), size: 48213, unpackedSize: null, flags: [], platforms: [], digest: null, delivery: blocked, stored: 'whole', queued: null, request: null,
  };
  return {
    mayDownload: true, askedVersion: null, partial: false, commitTags: 0, displayName: null,
    name, description: 'The billing service client of the customer portal', tags: { latest: '2.14.0' }, delivery: blocked, stored: 'partial',
    request: null, versions: [version], total: 1, nextCursor: null, done: true, about: null, readme: false, note: 'guarded',
  };
}

/** The level @acme a block covers whole, answered from the two packages the repository holds of it. */
function guardedLevel(): Schema<'UpstreamLevelPage'> {
  const blocked: Decision = { delivered: false, reason: 'blocked', decidedBy: { kind: 'section', subject: '@acme/*', effect: 'block' } };
  return {
    levels: [], unread: [], total: 2, nextCursor: null, done: true, note: 'guarded', withheld: null, unknown: null,
    packages: [
      hit('@acme/billing-client', { description: 'The billing service client of the customer portal', latest: '2.14.0', delivery: blocked, level: blocked, stored: 'partial' }),
      hit('@acme/design-tokens', { description: 'Colours, spacing and type of the Acme design system', latest: '0.9.3', delivery: blocked, level: blocked, stored: 'partial' }),
    ],
  };
}

/**
 * The list of a package's versions, which keeps the form of a table from 1,024 px on (Q-CUR-157): with seven columns it stood as
 * blocks of five lines per version at 1,024 px (2026-11-24).
 */
export const upstreamVersions = 'quader-upstream-package quader-data-table';

/** The answers of the npm walk that are its states, not failures. */
export const upstreamExpected = [
  { match: /^GET \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/upstream(\/package|\/search)?(\?\S*)? answered (409|429|502|503)$/, why: 'the walk answers the budget, the size bound and the circuit to render their states' },
];

// ---- OCI: an upstream that offers only the lookup by name ----

const ghcrCaps: Schema<'UpstreamCatalogue'> = {
  search: 'none',
  searchWindow: null,
  searchHint: 'ghcr',
  guide: 'ghcr',
  sites: [{ kind: 'packages', url: 'https://github.com/search?type=registrypackages', query: 'q' }],
  levels: [],
  levelsReason: 'ghcr.io lists no namespaces.',
  sizes: 'perVersion',
  hosts: [],
  mode: 'allExceptBlocked',
  rules: 0,
  openRequests: 0,
  queue: { waiting: 0, running: 0, failed: 0, done: 3 },
  maySetRules: true,
};

/**
 * The tags of an image: the newest and latest, one index, with a signature, an attestation and an SBOM attached, the one before with its
 * signature alone; the tags named by their digests stand as those flags and no row of their own (formats/oci.md Q-OCI-353).
 */
function ociTags(): Schema<'UpstreamVersion'>[] {
  const attached: Record<string, string[]> = { 'v2.4.0': ['signature', 'attestation', 'sbom'], 'v2.3.1': ['signature'], latest: ['signature', 'attestation', 'sbom'] };
  return ['v2.4.0', 'v2.3.1', 'v2.3.0', 'v2.2.3', 'latest'].map((version, i) => ({
    version,
    published: null,
    size: i === 4 ? null : 21_495_808 + i * 4096,
    unpackedSize: null,
    flags: attached[version] ?? [],
    platforms: ['linux/amd64', 'linux/arm64', 'linux/arm/v7'],
    digest: `sha256:${'4f3c2a1b'.repeat(8)}`,
    delivery: allExceptBlocked,
    stored: i === 1 ? 'whole' : 'none',
    queued: null,
    request: null,
  }));
}

/**
 * The newest versions of the part of sigstore/cosign/cosign's tags a first lookup read before the budget stopped it (30 of 38 pages of
 * ghcr.io's tags list, 3,021 versions, measured on 2026-12-19): ghcr.io lists in the order of the pushes, so the newest releases are not
 * in it yet.
 */
function cosignPart(): Schema<'UpstreamVersion'>[] {
  const versions = ['v3.0.4', 'v3.0.3', 'v3.0.2', 'v3.0.1', 'v3.0.0', 'v2.6.1', 'v2.6.0'].flatMap((v) => [v, `${v}-dev`]);
  return versions.map((version) => ({
    version, published: null, size: null, unpackedSize: null, flags: version.endsWith('-dev') ? ['prerelease'] : [], platforms: [],
    digest: null, delivery: allExceptBlocked, stored: 'none', queued: null, request: null,
  }));
}

/**
 * sigstore/cosign/cosign's newest versions and five of its commit tags (formats/oci.md Q-OCI-356): the server flags a tag that is a hash
 * `commit` and lists it after every other tag, and the screen shows those under **Commit tags**, never as a version's name (R-UI-283).
 */
function cosignTags(): Schema<'UpstreamVersion'>[] {
  const named = ['v3.1.7', 'v3.1.6', 'v3.1.5', 'latest'];
  const commits = ['076e1794aa2de8bde4445d532c7910cebb94ab6a', 'c2c3a1d992c79775d7f18400e39678e1fbaf98ae', '5d866c373cfc983c2ec4455f36bc6388f64e9aaa', '5a337316c145c553847662d19cbb92f94d336a6b', 'sha-645ebf0'];
  return [...named, ...commits].map((version) => ({
    version, published: null, size: null, unpackedSize: null, flags: commits.includes(version) ? ['commit'] : [], platforms: [],
    digest: null, delivery: allExceptBlocked, stored: 'none', queued: null, request: null,
  }));
}

/**
 * An OCI remote of ghcr.io: no search and no listing, so the field is **Look up by name** with the sentence that says why; an image
 * looked up with its tags and their platforms; an image whose tags are read in part and read on; then the upstream assumed offline at
 * the lookup.
 */
export async function* upstreamLookupWalk(p: Page): AsyncGenerator<string> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, ghcrCaps));
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(packageUrl, (r) =>
    answer<'UpstreamPackage'>(r, { mayDownload: true, askedVersion: null, partial: false, commitTags: 0, displayName: null, name: 'fluxcd/flux-cli', description: '', tags: {}, delivery: allExceptBlocked, stored: 'partial', request: null, versions: ociTags(), total: 5, nextCursor: null, done: true, note: null }),
  );
  await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, { notCovered: true, versions: [] }));
  await p.reload();
  await expect(p.locator(`${tab} form.search`)).toBeVisible();
  yield '';
  await open(p, '?name=fluxcd%2Fflux-cli');
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first()).toBeVisible();
  yield 'lookup';
  // An image allowed from v2.3.0 (R-CUR-026): latest is no version of the tag order and lies outside it, with its own switch off, and
  // the head says that docker pull without a tag asks for it (Q-CUR-223).
  const range = { fromVersion: 'v2.3.0', toVersion: null, toInclusive: true };
  const level: Decision = { delivered: true, decidedBy: { kind: 'package', subject: 'fluxcd/flux-cli', effect: 'allow', range } };
  const outside: Decision = { delivered: false, reason: 'outsideRange', decidedBy: { kind: 'package', subject: 'fluxcd/flux-cli', effect: 'allow', range } };
  const ranged = ociTags().map((t) => {
    const inside = ['v2.4.0', 'v2.3.1', 'v2.3.0'].includes(t.version);
    return { ...t, delivery: inside ? level : outside, inherited: inside ? level : outside };
  });
  await p.unroute(packageUrl);
  await p.route(packageUrl, (r) =>
    answer<'UpstreamPackage'>(r, {
      mayDownload: true, askedVersion: null, partial: false, commitTags: 0, displayName: null,
      name: 'fluxcd/flux-cli', description: '', tags: {}, delivery: level, level, inherited: allExceptBlocked,
      versionRules: { allow: 0, block: 0 }, stored: 'partial', request: null, versions: ranged, total: 5, nextCursor: null, done: true, note: null,
    }),
  );
  await p.reload();
  await expect(p.locator(`${tab} [data-testid="upstream-package-range"]`)).toBeVisible();
  yield 'image-range';
  // Limit versions… of the image: the dialog as it opens on the range, which says that latest lies outside every range.
  const limit = p.locator(`${tab} [data-testid="upstream-limit-versions"]`);
  if ((await limit.count()) > 0) {
    await limit.click();
    await expect(p.locator('quader-version-range-dialog #range-from-version')).toBeVisible();
    yield 'range-dialog';
    await p.keyboard.press('Escape');
    await expect(p.locator('quader-version-range-dialog')).toBeHidden();
  }
  // An image with thousands of tags whose read the budget stopped (remote-curation.md Q-CUR-299, Q-UI-2392): the part read so far, and
  // the line with the spinner that says that the list is read on.
  await p.unroute(packageUrl);
  await p.route(packageUrl, (r) =>
    answer<'UpstreamPackage'>(r, {
      mayDownload: true, askedVersion: null, partial: true, commitTags: 0, displayName: null,
      name: 'sigstore/cosign/cosign', description: '', tags: {}, delivery: allExceptBlocked, stored: 'none', request: null,
      versions: cosignPart(), total: 3021, nextCursor: 'MTU', done: false, note: null,
    }),
  );
  await open(p, '?name=sigstore%2Fcosign%2Fcosign');
  await expect(p.locator(`${tab} [data-testid="upstream-reading-on"]`)).toBeVisible();
  yield 'reading-on';
  // An image whose pipeline tags each build with its commit (Q-OCI-356): its versions by name, its commit tags under Commit tags, then
  // opened, each "Commit tag" with its hash behind the button after its size.
  await p.unroute(packageUrl);
  await p.route(packageUrl, (r) =>
    answer<'UpstreamPackage'>(r, {
      mayDownload: true, askedVersion: null, partial: false, commitTags: 5, displayName: null,
      name: 'sigstore/cosign/cosign', description: '', tags: {}, delivery: allExceptBlocked, stored: 'none', request: null,
      versions: cosignTags(), total: 9, nextCursor: null, done: true, note: null,
    }),
  );
  await open(p, '?name=sigstore%2Fcosign%2Fcosign');
  const commitTags = p.locator(`${tab} [data-testid="upstream-commit-tags"]`);
  await expect(commitTags).toBeVisible();
  yield 'commit-tags';
  await commitTags.locator('button[aria-expanded]').first().click();
  await expect(commitTags.locator('tbody tr')).toHaveCount(5);
  yield 'commit-tags-open';
  await p.unroute(packageUrl);
  await p.route(packageUrl, (r) => refuse(r, 503, 'upstream_assumed_offline', 'The upstream is assumed to be offline after repeated failures.', 1320));
  await p.reload();
  await expect(p.locator(`${tab} [data-testid="upstream-package-state"]`)).toBeVisible();
  yield 'offline';
  await leaveRoutes(p);
}

// ---- Ollama: the tags ollama.com lists of a model (formats/ollama.md R-OLL-016, Q-OLL-65, Q-OLL-66) ----

export const ollamaCaps: Schema<'UpstreamCatalogue'> = {
  ...ghcrCaps,
  searchHint: 'noSearch',
  guide: 'ollama',
  sites: [{ kind: 'packages', url: 'https://ollama.com/search', query: 'q' }],
  levelsReason: 'A name names its namespace and its model at once.',
  hosts: ['ollama.com'],
};

/** A tag as the lookup answers it: a size only where the lookup read its manifest, the flag cloud of a cloud model. */
function ollamaTag(version: string, over: Partial<Schema<'UpstreamVersion'>> = {}): Schema<'UpstreamVersion'> {
  return {
    version, published: null, size: null, unpackedSize: null, flags: [], platforms: [], digest: null, delivery: allExceptBlocked,
    stored: 'none', queued: null, request: null, ...over,
  };
}

/** llama3.2's first tags as ollama.com lists them: latest read for its size, the others named only, one the remote holds. */
function llamaTags(): Schema<'UpstreamVersion'>[] {
  const named = ['3b', '3b-text-q8_0', '3b-instruct-q4_K_M', '3b-instruct-fp16', '1b', '1b-text-q8_0', '1b-instruct-q4_K_M', '1b-instruct-fp16'];
  return [
    ollamaTag('latest', { size: 2_019_393_798, digest: `sha256:${'a80c4f17'.repeat(8)}` }),
    ...named.map((t) => ollamaTag(t.toLowerCase(), t === '1b' ? { size: 1_321_098_329, stored: 'whole', digest: `sha256:${'baf6a787'.repeat(8)}` } : {})),
  ];
}

/**
 * muse-glimmer-1.5's tags (Q-OLL-73, Q-OLL-74, Q-CUR-305, Q-CUR-306): a list with a GGUF and an MLX model, stored or only looked up, the
 * page's rounded sizes, a tag that says nothing of its format, a download that runs and one that failed, a cloud tag.
 */
function museTags(): Schema<'UpstreamVersion'>[] {
  const [gguf, mlx] = [18_556_700_761, 19_542_400_873];
  // The version row answers its last download's failure in the queue's list form (Q-CUR-331), the sentence the tab Downloads says.
  const rateLimited: Schema<'RemoteDownloadFailure'> = {
    class: 'upstream_rate_limited', side: 'upstream', step: 'status', code: 'upstream_rate_limited', retry: null, bound: null, received: null,
    expected: null, trace: null, job: null, file: null, address: 'https://registry.ollama.ai/v2/library/muse-glimmer-1.5/manifests/30b-mlx-bf16',
    target: null, status: 429, excerpt: null, retryAfter: 120, upstreamWithheld: false, addressWithheld: false, upstreamName: null, continuedFrom: null, restarted: null,
    detail: 'The upstream registry.ollama.ai limits the requests (status 429); Quader asks again after 120 seconds.', attempt: 1, at: at(-8),
  };
  const facts = { contextWindow: '128K', inputs: ['text', 'image'] };
  const both = { size: gguf + mlx, builds: [{ format: 'gguf', size: gguf }, { format: 'mlx', size: mlx }] };
  return [
    ollamaTag('latest', { ...facts, ...both, stored: 'whole', digest: `sha256:${'5b1e0c42'.repeat(8)}` }),
    ollamaTag('30b', { ...facts, ...both }),
    ollamaTag('30b-q4_k_m', { ...facts, size: gguf, builds: [{ format: 'gguf', size: gguf }] }),
    ollamaTag('30b-nvfp4', { ...facts, size: mlx, builds: [{ format: 'mlx', size: mlx }], queued: { id: 'q-1', state: 'running', origin: 'person', attempts: 1, maxAttempts: 5, nextAttemptAt: null } }),
    ollamaTag('30b-mlx-bf16', { ...facts, sizeApprox: 63_000_000_000, builds: [{ format: 'mlx' }], failed: { id: 'f-1', at: at(-8), failure: rateLimited } }),
    ollamaTag('30b-q8_0', { ...facts, sizeApprox: 32_000_000_000 }),
    ollamaTag('30b-thinking', { ...facts }),
    ollamaTag('cloud', { ...facts, flags: ['cloud'] }),
  ];
}

/**
 * An Ollama remote of registry.ollama.ai: the lookup of a cloud model, glm-5.4, whose one tag ollama.com lists runs at ollama.com and has
 * nothing to download; then llama3.2, whose tags the page lists, latest with its size and the others without one; then a model with
 * GGUF and MLX builds in every state of the list.
 */
export async function* upstreamOllamaLookupWalk(p: Page): AsyncGenerator<string> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, ollamaCaps));
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, { notCovered: true, versions: [] }));
  await p.route(packageUrl, (r) => {
    const name = new URL(r.request().url()).searchParams.get('name') ?? '';
    const llama = name.endsWith('llama3.2');
    const muse = name.endsWith('muse-glimmer-1.5');
    const versions = muse ? museTags() : llama ? llamaTags() : [ollamaTag('cloud', { flags: ['cloud'], digest: `sha256:${'8699a086'.repeat(8)}` })];
    return answer<'UpstreamPackage'>(r, {
      mayDownload: true, askedVersion: null, partial: false, commitTags: 0, displayName: null, name: muse ? 'library/muse-glimmer-1.5' : llama ? 'library/llama3.2' : 'library/glm-5.4', description: '', tags: {}, delivery: allExceptBlocked, stored: llama || muse ? 'partial' : 'none',
      request: null, versions, total: versions.length, nextCursor: null, done: true, note: null,
    });
  });
  await open(p, '?name=glm-5.4');
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first()).toBeVisible();
  yield 'cloud';
  await open(p, '?name=llama3.2');
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).nth(4)).toBeVisible();
  yield 'many-tags';
  await open(p, '?name=muse-glimmer-1.5');
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).nth(7)).toBeVisible();
  yield 'formats';
  // A sync of a model whose tags only a lookup lists says that new tags come with the next lookup (formats/ollama.md Q-OLL-75, Q-UI-2428):
  // the permission check answers manage, as it does for a Maintainer, and the preview is answered in the browser.
  await p.route('**/api/v1/authz/check', (r) => {
    const { checks } = r.request().postDataJSON() as { checks: { action: string }[] };
    return amend<'PermissionCheckResponse'>(r, (body) => ({ ...body, results: body.results.map((x, n) => (checks[n]?.action === 'manage' ? { ...x, allowed: true } : x)) }));
  });
  await p.route(previewUrl, (r) => answer<'RemoteDownloadPreview'>(r, {
    ...preview, versions: 8, sizeUnknown: 0, stored: 2, notDelivered: 0, bytes: 41_875_931_136, note: null,
    sync: { versions: 6, delivered: true, intervalSeconds: 3600, paused: false, existing: null, listedAtLookup: true },
  }));
  await open(p, '?name=muse-glimmer-1.5');
  await p.locator(`${tab} [data-testid="upstream-download-every"]`).first().click();
  await p.locator('quader-download-preview-dialog input[name="download-mode"][value="sync"]').check();
  await expect(p.locator('quader-download-preview-dialog [data-testid="download-sync-note"]')).toContainText(/looks the model up|Modell nachschlägt/);
  yield 'sync';
  await p.keyboard.press('Escape');
  await expect(p.locator('quader-download-preview-dialog')).toBeHidden();
  await leaveRoutes(p);
}

// ---- OCI: a namespace Docker Hub does not have ----

export const hubCaps: Schema<'UpstreamCatalogue'> = {
  ...ghcrCaps,
  search: 'upstream',
  searchHint: 'dockerHub',
  guide: 'dockerHub',
  sites: [],
  levels: ['namespace'],
  levelsReason: null,
  sizes: 'known',
  hosts: ['hub.docker.com'],
};

export const emptyLevel: Schema<'UpstreamLevelPage'> = { levels: [], unread: [], packages: [], total: 0, nextCursor: null, done: true, note: null, withheld: null, unknown: null };

const hubLevels: Record<string, Schema<'UpstreamLevelPage'>> = {
  '': emptyLevel,
  // The owner's namespace typed with the hyphen of his domain (2026-11-24): no Docker Hub namespace holds one (Q-CUR-165).
  'guided-traffic': { ...emptyLevel, unknown: { upstream: 'Docker Hub', rule: 'lowercaseDigits', forbidden: '-', suggestion: 'guidedtraffic' } },
  guidedtraffik: { ...emptyLevel, unknown: { upstream: 'Docker Hub', rule: null, forbidden: null, suggestion: null } },
};

/**
 * An OCI remote of Docker Hub at a namespace entered by name that Docker Hub does not have: with a hyphen, which no namespace holds,
 * the rule and the namespace it may have meant; then a name that keeps the rule and that Docker Hub does not know (Q-CUR-165).
 */
export async function* upstreamUnknownLevelWalk(p: Page): AsyncGenerator<string> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, hubCaps));
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(levelsUrl, (r) => answer<'UpstreamLevelPage'>(r, hubLevels[decodeURIComponent(new URL(r.request().url()).searchParams.get('level') ?? '')] ?? emptyLevel));
  await open(p, '?level=guided-traffic');
  await expect(p.locator(`${tab} [data-testid="upstream-suggestion"]`)).toBeVisible();
  yield 'rule';
  await open(p, '?level=guidedtraffik');
  await expect(p.locator(`${tab} quader-empty-state`)).toBeVisible();
  yield 'unknown';
  await leaveRoutes(p);
}

/**
 * An OCI remote of Docker Hub, a pull command pasted into the lookup (Q-CUR-286, Q-UI-2390): the server reads it as library/nginx and
 * the version 1.27 it names, the address names the stored name and the filter's field holds the version.
 */
export async function* upstreamCopiedWalk(p: Page): AsyncGenerator<string> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, hubCaps));
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(levelsUrl, (r) => answer<'UpstreamLevelPage'>(r, emptyLevel));
  await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, { notCovered: true, versions: [] }));
  const tags = ['1.27.5', '1.27.5-alpine', '1.27.4', '1.27.4-alpine', '1.27'].map((version, i) => ({
    ...ociTags()[0]!,
    version,
    size: 72_405_000 + i * 8192,
    stored: i === 0 ? ('whole' as const) : ('none' as const),
  }));
  await p.route(packageUrl, (r) => {
    const name = new URL(r.request().url()).searchParams.get('name') ?? '';
    return answer<'UpstreamPackage'>(r, {
      name: 'library/nginx',
      mayDownload: true, askedVersion: name === 'library/nginx' ? null : '1.27', partial: false, commitTags: 0, displayName: null,
      description: 'Official build of Nginx.',
      tags: {},
      delivery: allExceptBlocked,
      stored: 'partial',
      request: null,
      versions: tags,
      total: tags.length,
      nextCursor: null,
      done: true,
      note: null,
    });
  });
  await open(p, `?name=${encodeURIComponent('docker pull nginx:1.27')}`);
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first()).toBeVisible();
  await expect.poll(() => new URL(p.url()).searchParams.get('name')).toBe('library/nginx');
  yield '';
  await leaveRoutes(p);
}

// ---- Debian: suites and the index search ----

const debCaps: Schema<'UpstreamCatalogue'> = {
  search: 'index',
  searchWindow: null,
  searchHint: 'aptIndex',
  guide: null,
  sites: [],
  levels: ['suite', 'component', 'architecture'],
  levelsReason: null,
  sizes: 'known',
  hosts: [],
  mode: 'allExceptBlocked',
  rules: 1,
  openRequests: 0,
  queue: { waiting: 0, running: 0, failed: 0, done: 0 },
  maySetRules: true,
};

const debLevels: Record<string, Schema<'UpstreamLevelPage'>> = {
  '': { levels: ['trixie', 'trixie-updates', 'trixie-security', 'bookworm'], unread: [], packages: [], total: 4, nextCursor: null, done: true, note: null, withheld: null, unknown: null },
  // main is read; the other components the release names are not yet (Q-CUR-272).
  trixie: { levels: ['contrib', 'main', 'non-free', 'non-free-firmware'], unread: ['contrib', 'non-free', 'non-free-firmware'], packages: [], total: 4, nextCursor: null, done: true, note: null, withheld: null, unknown: null },
};

function debHits(): Schema<'UpstreamHit'>[] {
  const d = allExceptBlocked;
  return [
    { name: 'libssl3t64', description: 'Secure Sockets Layer toolkit - shared libraries', latest: '3.5.1-1+deb13u1', updated: null, flags: [], delivery: d, stored: 'none', request: null },
    { name: 'libssl-dev', description: 'Secure Sockets Layer toolkit - development files', latest: '3.5.1-1+deb13u1', updated: null, flags: [], delivery: d, stored: 'none', request: null },
    { name: 'libssl-doc', description: 'Secure Sockets Layer toolkit - development documentation', latest: '3.5.1-1+deb13u1', updated: null, flags: [], delivery: blockedBy('libssl-doc'), stored: 'none', request: null },
  ];
}

/** A Debian remote: its suites and a suite's components, then the index searched by name only and a package opened. */
export async function* upstreamDebWalk(p: Page): AsyncGenerator<string> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, debCaps));
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(levelsUrl, (r) => answer<'UpstreamLevelPage'>(r, debLevels[decodeURIComponent(new URL(r.request().url()).searchParams.get('level') ?? '')] ?? debLevels['']!));
  await p.route(searchUrl, (r) => answer<'UpstreamSearchPage'>(r, { hits: debHits(), total: 3, nextCursor: null, done: true, truncated: false, note: null, withheld: null }));
  await p.route(packageUrl, (r) =>
    answer<'UpstreamPackage'>(r, {
      mayDownload: true, askedVersion: null, partial: false, commitTags: 0, displayName: null,
      name: 'libssl3t64',
      note: null,
      description: 'Secure Sockets Layer toolkit - shared libraries',
      tags: {},
      delivery: allExceptBlocked,
      stored: 'none',
      request: null,
      versions: ['3.5.1-1+deb13u1', '3.5.1-1', '3.5.0-2'].map((version) => ({
        version,
        published: null,
        size: 2_412_448,
        unpackedSize: null,
        flags: [],
        platforms: ['amd64', 'arm64'],
        digest: null,
        delivery: allExceptBlocked,
        stored: 'none',
        queued: null,
        request: null,
      })),
      total: 3,
      nextCursor: null,
      done: true,
    }),
  );
  await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, { notCovered: true, versions: [] }));
  await p.reload();
  await expect(p.locator(`${tab} [data-testid="upstream-levels"] li a`).first()).toBeVisible();
  yield '';
  await open(p, '?level=trixie');
  await expect(p.locator(`${tab} [data-testid="upstream-levels"] .level-children li`).first()).toBeVisible();
  yield 'suite';
  // Read the index of the suite (R-DEB-036, Q-CUR-270): the row followed in place while it runs, its end, and a read that failed.
  let read = debIndexRow({ state: 'running', attempts: 1, startedAt: at(0) });
  let started = 0;
  await p.route(downloadRowUrl, (r) => answer<'RemoteDownload'>(r, { ...read, id: new URL(r.request().url()).pathname.split('/').at(-1)! }));
  await p.route(downloadsUrl, (r) =>
    r.request().method() === 'POST'
      ? answer<'RemoteDownloadStarted'>(r, { download: debIndexRow({ id: `0193a1b2-0000-7000-8000-0000000000e${++started}` }) }, { status: 202 })
      : r.fallback(),
  );
  const status = p.locator(`${tab} [data-testid="upstream-index-read"]`);
  await p.locator(`${tab} [data-testid="upstream-read-index"]`).click();
  await expect(status.locator('quader-loading')).toBeVisible();
  yield 'index-reading';
  read = debIndexRow({ state: 'done', outcome: 'completed', attempts: 1, files: 3, stored: 3, bytes: 20_699_584, startedAt: at(-1), finishedAt: at(0) });
  await expect(status.locator('.index-read-line')).toBeVisible({ timeout: 15_000 });
  yield 'index-read';
  read = debIndexRow({
    state: 'failed',
    attempts: 1,
    startedAt: at(0),
    finishedAt: at(0),
    failure: {
      class: 'integrity', side: 'upstream', step: 'verify', code: 'deb_upstream_signature_invalid', retry: null, bound: null, received: null,
      expected: null, trace: null, job: null, file: null, address: null, target: null, status: null, excerpt: null, retryAfter: null,
      upstreamWithheld: false, addressWithheld: false, upstreamName: null, continuedFrom: null, restarted: null, detail: 'No key of deb.upstreamKeys verifies the release of dists/trixie; Quader reads no index of it.',
      attempt: 1, at: at(0),
    },
  });
  await p.locator(`${tab} [data-testid="upstream-read-index"]`).click();
  await expect(status.locator('.banner-warning')).toBeVisible({ timeout: 15_000 });
  yield 'index-failed';
  // A remote nothing has read yet: its root lists no suite, and a suite is entered by its name to open it or to read its index.
  await p.route(levelsUrl, (r) => answer<'UpstreamLevelPage'>(r, { levels: [], unread: [], packages: [], total: 0, nextCursor: null, done: true, note: null, withheld: null, unknown: null }));
  await open(p, '');
  await expect(p.locator(`${tab} [data-testid="upstream-read-index-root"]`)).toBeVisible();
  yield 'unread';
  await open(p, '?q=libssl&namesOnly=true');
  await expect(p.locator(`${tab} tbody tr:not(.expansion)`)).toHaveCount(3);
  await p.locator(`${tab} button[aria-controls="up-libssl3t64"]`).click();
  await expect(p.locator(`${tab} quader-upstream-package tbody tr`).first()).toBeVisible();
  yield 'search';
  await leaveRoutes(p);
}

const downloadsUrl = apiOf('downloads');
const downloadRowUrl = apiOf('downloads/[0-9a-f-]{36}');

/** A row of the queue that reads the upstream's index of the suite trixie (Read the index, Q-CUR-270), as the API answers it. */
export function debIndexRow(over: Partial<Schema<'RemoteDownload'>>): Schema<'RemoteDownload'> {
  return {
    id: '0193a1b2-0000-7000-8000-0000000000e1',
    name: 'trixie',
    version: '',
    origin: 'person',
    state: 'waiting',
    outcome: null,
    attempts: 0,
    maxAttempts: 5,
    nextAttemptAt: null,
    startedBy: null,
    bulk: null,
    request: null,
    files: 0,
    stored: 0,
    present: 0,
    refused: 0,
    bytes: 0,
    occurrences: 1,
    failure: null,
    createdAt: at(0),
    startedAt: null,
    finishedAt: null,
    delivery: 'delivered',
    progress: null,
    mayAct: true,
    index: true,
    ...over,
  };
}

/**
 * The OCI remote whose upstream is this installation (seed.ts, W-24), with the server's own answers: the image `tools/agent` looked
 * up by its name, with the tags its upstream lists and the ones the cache holds. Nothing is answered in the browser.
 */
export async function* upstreamOwnWalk(p: Page): AsyncGenerator<string> {
  await expect(p.locator(`${tab} form.search`)).toBeVisible();
  yield '';
  await open(p, '?name=tools%2Fagent');
  await expect(
    p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package :is(tbody tr, [data-testid="upstream-package-state"], quader-error-notice)`).first(),
  ).toBeVisible();
  yield 'lookup';
}

// ---- An upstream without a search: the provider's own search and the guide (R-CUR-029) ----

/** The caps of a remote whose upstream answers no search, with its guide and its site's searches. */
function guideCaps(guide: Schema<'UpstreamCatalogue'>['guide'], sites: Schema<'UpstreamSiteSearch'>[]): Schema<'UpstreamCatalogue'> {
  return { ...ghcrCaps, searchHint: 'noSearch', guide, sites, levelsReason: 'A name names its namespace at once.', sizes: 'unknown', queue: { waiting: 0, running: 0, failed: 0, done: 0 } };
}

const terraformCaps = guideCaps('terraform', [
  { kind: 'providers', url: 'https://registry.terraform.io/search/providers', query: 'q' },
  { kind: 'modules', url: 'https://registry.terraform.io/search/modules', query: 'q' },
]);

/** The answers of the walks below that are their states: a name of no shape and a name the upstream does not have. */
export const upstreamGuideExpected = [
  ...upstreamExpected,
  {
    match: /^GET \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/upstream\/package\?\S* answered (404|422)$/,
    why: 'the walk answers a name of no shape and a name the upstream does not have to render their sentences',
  },
];

/** A name of no shape, as the server answers it: 422 validation_failed on /name with the shapes in the detail (Q-CUR-276). */
function shapeRefusal(route: Route, detail: string): Promise<void> {
  return problem(route, {
    type: '/api/v1/problems/validation_failed',
    code: 'validation_failed',
    title: 'Validation failed',
    status: 422,
    detail,
    errors: [{ pointer: '/name', code: 'invalid_value', reason: 'package_name', detail }],
  });
}

function providerVersions(): Schema<'UpstreamVersion'>[] {
  return ['18.6.1', '18.6.0', '18.5.1', '18.5.0', '18.4.2', '18.4.1', '18.4.0'].map((version, i) => ({
    version,
    published: null,
    size: null,
    unpackedSize: null,
    flags: [],
    platforms: ['darwin_amd64', 'darwin_arm64', 'linux_amd64', 'linux_arm64', 'windows_amd64'],
    digest: null,
    delivery: allExceptBlocked,
    stored: i === 2 ? 'whole' : 'none',
    queued: null,
    request: null,
  }));
}

/** Opens the disclosure "How to find a package's name" under the field. */
async function openGuide(p: Page): Promise<void> {
  await p.locator(`${tab} quader-disclosure.name-guide button`).first().click();
  await expect(p.locator(`${tab} quader-upstream-name-guide`)).toBeVisible();
}

/**
 * A Terraform remote of registry.terraform.io (the seed's, answered in the browser): the links to the registry's searches of
 * providers and of modules beside the sentence; the guide opened; a name the registry does not have, with the links again; a name of no
 * shape with the shapes the lookup takes; and the provider looked up by the name its page shows, which the address names as stored.
 */
export async function* upstreamTerraformGuideWalk(p: Page): AsyncGenerator<string> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, terraformCaps));
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, { notCovered: true, versions: [] }));
  await p.route(packageUrl, (r) => {
    const name = new URL(r.request().url()).searchParams.get('name') ?? '';
    if (name === 'hashicorp') {
      return shapeRefusal(
        r,
        'A Terraform lookup takes a provider as <namespace>/<type>, for example gitlabhq/gitlab, its origin address registry.terraform.io/gitlabhq/gitlab, or a module as <namespace>/<name>/<system>, for example terraform-aws-modules/vpc/aws.',
      );
    }
    if (name === 'gitlabhq/gitlab' || name === 'registry.terraform.io/gitlabhq/gitlab') {
      const versions = providerVersions();
      return answer<'UpstreamPackage'>(r, {
        mayDownload: true, askedVersion: null, partial: false, commitTags: 0, displayName: null,
        name: 'registry.terraform.io/gitlabhq/gitlab',
        note: null,
        description: '',
        tags: {},
        delivery: allExceptBlocked,
        stored: 'partial',
        request: null,
        versions,
        total: versions.length,
        nextCursor: null,
        done: true,
      });
    }
    return refuse(r, 404, 'catalogue_not_found', `The upstream of platform/terraform-registry does not have a package named ${name}.`);
  });
  await p.reload();
  await expect(p.locator(`${tab} [data-testid="upstream-search-hint"] quader-upstream-site-links a`).first()).toBeVisible();
  yield '';
  await openGuide(p);
  yield 'guide';
  await open(p, '?name=gitlabhq%2Fgitlabb');
  await expect(p.locator(`${tab} [data-testid="upstream-not-found"]`)).toBeVisible();
  yield 'not-found';
  await open(p, '?name=hashicorp');
  await expect(p.locator(`${tab} [data-testid="upstream-name-shape"]`)).toBeVisible();
  yield 'shape';
  await open(p, '?name=gitlabhq%2Fgitlab');
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first()).toBeVisible();
  await expect.poll(() => new URL(p.url()).searchParams.get('name')).toBe('registry.terraform.io/gitlabhq/gitlab');
  yield 'lookup';
  await leaveRoutes(p);
}

// ---- RubyGems: a gem's name as rubygems.org shows it (formats/rubygems.md R-GEMS-018) ----

/** rails' newest versions as the lookup answers them: as RubyGems writes them, a prerelease flagged, without a size (info tells none). */
function railsVersions(): Schema<'UpstreamVersion'>[] {
  return ['8.1.1', '8.1.0', '8.1.0.rc1', '8.0.4', '8.0.3', '7.2.3', '7.1.6'].map((version, i) => ({
    version,
    published: at(-60 * 24 * (i * 30 + 6)),
    size: null,
    unpackedSize: null,
    flags: version.includes('rc') ? ['prerelease'] : [],
    platforms: [],
    digest: null,
    delivery: allExceptBlocked,
    stored: i === 3 ? 'whole' : 'none',
    queued: null,
    request: null,
  }));
}

/** A RubyGems remote of rubygems.org: the search API on the source's own host, its first page of 30 gems (Q-GEMS-50). */
const rubygemsCaps: Schema<'UpstreamCatalogue'> = {
  ...npmCaps({ searchWindow: 30, searchHint: 'rubygemsSearch', guide: 'rubygems', levels: [], levelsReason: "A gem's name has no levels.", hosts: [] }),
  mode: 'allExceptBlocked', rules: 0, openRequests: 0, queue: { waiting: 0, running: 0, failed: 0, done: 0 },
};

/** The first hits of "nokogiri" on rubygems.org's search API [V-live 2026-12-19], with their summaries and downloads; a full page of 30. */
function nokogiriHits(): Schema<'UpstreamHit'>[] {
  const d = allExceptBlocked;
  const hit = (name: string, latest: string, downloads: number, description: string, stored: 'none' | 'partial' = 'none'): Schema<'UpstreamHit'> =>
    ({ name, description, latest, updated: null, flags: [], downloads, delivery: d, stored, request: null });
  return [
    hit('nokogiri', '1.19.7', 1_325_935_191, 'Nokogiri (鋸) makes it easy and painless to work with XML and HTML from Ruby. It provides a sensible, easy-to-understand API for reading, writing, modifying, and querying documents.', 'partial'),
    hit('nokogiri-happymapper', '0.10.1', 8_493_778, "Object to XML Mapping Library, using Nokogiri (fork from John Nunemaker's Happymapper)"),
    hit('nokogiri-diff', '0.3.0', 2_549_934, 'Nokogiri::Diff adds the ability to calculate the differences (added or removed nodes) between two XML/HTML documents.'),
    hit('nokogiri-styles', '0.1.2', 1_682_289, 'NokgiriStyles lets you decompose inline CSS styling (the style attribute) in HTML elements so you don’t have to bother with regexes and such.'),
    hit('nokogiri-xmlsec-instructure', '0.12.0', 1_022_931, 'Adds support to Ruby for encrypting, decrypting, signing and validating the signatures of XML documents.'),
    hit('nokogiri-pretty', '0.1.0', 852_885, 'Pretty-prints the contents of a Nokogiri document (as opposed to the object itself). Great to use in irb.'),
    hit('nokogiri-plist', '0.5.0', 764_864, 'Allows Nokogiri objects to be converted to PLists'),
  ];
}

/** The capabilities of the seed's rubygems.org remote, answered before the screen's first load so that its server asks no registry. */
export async function answerRubyGems(p: Page): Promise<void> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, rubygemsCaps));
}

/**
 * A RubyGems remote of rubygems.org (the seed's, answered in the browser as the server answers): the field with rubygems.org's search and
 * its hint; a search for nokogiri with its hits, the gem of that exact name first; gem install pasted, read as rails, its versions as
 * RubyGems writes them; and a gem rubygems.org does not have.
 */
export async function* upstreamRubyGemsWalk(p: Page): AsyncGenerator<string> {
  await answerRubyGems(p);
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, { notCovered: true, versions: [] }));
  await p.route(searchUrl, (r) => answer<'UpstreamSearchPage'>(r, { hits: nokogiriHits(), total: null, nextCursor: 'bW9yZQ', done: false, truncated: false, note: null, withheld: null }));
  await p.route(packageUrl, (r) => {
    const name = new URL(r.request().url()).searchParams.get('name') ?? '';
    if (name.includes('rails')) {
      const versions = railsVersions();
      return answer<'UpstreamPackage'>(r, {
        mayDownload: true, askedVersion: null, partial: false, commitTags: 0, name: 'rails', displayName: null, note: null, description: '', tags: {},
        delivery: allExceptBlocked, stored: 'partial', request: null, versions, total: 488, nextCursor: 'bW9yZQ', done: false,
      });
    }
    return refuse(r, 404, 'catalogue_not_found', `The upstream of platform/rubygems does not have a package named ${name}.`);
  });
  await p.reload();
  await expect(p.locator(`${tab} form.search`)).toBeVisible();
  yield '';
  await open(p, '?q=nokogiri');
  await expect(p.locator(`${tab} quader-data-table tbody tr`).first()).toBeVisible();
  yield 'search';
  await open(p, `?name=${encodeURIComponent('gem install rails -v 8.1.1')}`);
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first()).toBeVisible();
  await expect.poll(() => new URL(p.url()).searchParams.get('name')).toBe('rails');
  yield 'found';
  await open(p, '?name=nokogiri-unknown');
  await expect(p.locator(`${tab} [data-testid="upstream-not-found"]`)).toBeVisible();
  yield 'not-found';
  await leaveRoutes(p);
}

// ---- Composer: Packagist's search and what Packagist and Drupal.org offer to copy (formats/composer.md R-COMPOSER-018) ----

/** monolog/monolog's newest versions as the lookup answers them: as Packagist shows them (Q-COMPOSER-41), dated, without a size. */
function monologVersions(): Schema<'UpstreamVersion'>[] {
  return ['3.14.0', '3.13.0', '3.12.0', '3.11.0', '3.10.0', '3.9.0', '3.8.1', '2.x-dev'].map((version, i) => ({
    version,
    published: at(-60 * 24 * (i * 35 + 9)),
    size: null,
    unpackedSize: null,
    flags: version.endsWith('-dev') ? ['prerelease'] : [],
    platforms: [],
    digest: null,
    delivery: allExceptBlocked,
    stored: i === 6 ? 'whole' : 'none',
    queued: null,
    request: null,
  }));
}

/** A Composer remote of Packagist: the search its packages.json names, on packagist.org (Q-COMPOSER-40). */
const composerCaps: Schema<'UpstreamCatalogue'> = {
  ...npmCaps({ searchWindow: 100, searchHint: 'composerSearch', guide: 'composer', levels: [], levelsReason: "A package's name has no levels Composer lists.", hosts: ['packagist.org'] }),
  mode: 'allExceptBlocked', rules: 0, openRequests: 0, queue: { waiting: 0, running: 0, failed: 0, done: 0 },
};

/** The hits of "monolog" on Packagist [V-live 2026-12-19], the first of its 1,225, one of them abandoned. */
function monologHits(): Schema<'UpstreamHit'>[] {
  const d = allExceptBlocked;
  return [
    { name: 'monolog/monolog', description: 'Sends your logs to files, sockets, inboxes, databases and various web services', latest: null, updated: null, flags: [], delivery: d, stored: 'partial', request: null },
    { name: 'symfony/monolog-bundle', description: 'Symfony MonologBundle', latest: null, updated: null, flags: [], delivery: d, stored: 'none', request: null },
    { name: 'symfony/monolog-bridge', description: 'Provides integration for Monolog with various Symfony components', latest: null, updated: null, flags: [], delivery: d, stored: 'none', request: null },
    { name: 'easycorp/easy-log-handler', description: 'A handler for Monolog that optimizes log messages to be processed by humans instead of software. Improve your productivity with logs that are easy to understand.', latest: null, updated: null, flags: ['deprecated'], delivery: d, stored: 'none', request: null },
    { name: 'graylog2/gelf-php', description: 'A php implementation to send log-messages to a GELF compatible backend like Graylog2.', latest: null, updated: null, flags: [], delivery: d, stored: 'none', request: null },
  ];
}

/** The capabilities of the seed's Packagist remote, answered before the screen's first load so that its server asks no registry. */
export async function answerComposer(p: Page): Promise<void> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, composerCaps));
}

/**
 * A Composer remote of Packagist (the seed's, answered in the browser as the server answers): the field with Packagist's search and its
 * hint; a search for monolog with its hits; Packagist's composer require pasted, read as monolog/monolog, which the address names, its
 * versions as Packagist shows them; and a package Packagist does not have.
 */
export async function* upstreamComposerWalk(p: Page): AsyncGenerator<string> {
  await answerComposer(p);
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, { notCovered: true, versions: [] }));
  await p.route(searchUrl, (r) => answer<'UpstreamSearchPage'>(r, { hits: monologHits(), total: 1225, nextCursor: 'bW9yZQ', done: false, truncated: true, note: null, withheld: null }));
  await p.route(packageUrl, (r) => {
    const name = new URL(r.request().url()).searchParams.get('name') ?? '';
    if (name.includes('monolog/monolog')) {
      const versions = monologVersions();
      return answer<'UpstreamPackage'>(r, {
        mayDownload: true, askedVersion: null, partial: false, commitTags: 0, name: 'monolog/monolog', displayName: null, note: null, description: '',
        tags: {}, delivery: allExceptBlocked, stored: 'partial', request: null, versions, total: 112, nextCursor: 'bW9yZQ', done: false,
      });
    }
    return refuse(r, 404, 'catalogue_not_found', `The upstream of platform/packagist does not have a package named ${name}.`);
  });
  await p.reload();
  await expect(p.locator(`${tab} form.search`)).toBeVisible();
  yield '';
  await open(p, '?q=monolog');
  await expect(p.locator(`${tab} quader-data-table tbody tr`).first()).toBeVisible();
  yield 'search';
  await open(p, `?name=${encodeURIComponent('composer require monolog/monolog')}`);
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first()).toBeVisible();
  await expect.poll(() => new URL(p.url()).searchParams.get('name')).toBe('monolog/monolog');
  yield 'found';
  await open(p, '?name=acme%2Fmonolog-bridge');
  await expect(p.locator(`${tab} [data-testid="upstream-not-found"]`)).toBeVisible();
  yield 'not-found';
  await leaveRoutes(p);
}

/**
 * A Debian remote whose upstream looks no name up (Q-CUR-287, Q-UI-2389): a name looked up before any index was read, then one none
 * of the indexes read lists; each says what Quader read and how an index is read, and never that the upstream lacks the package. Then
 * a first lookup that names the suite a first read takes (Q-CUR-297, Q-UI-2391): opened from an address it offers the read, the read
 * loads in place, the lookup answers when the index is in, and a read that failed says why beside the lookup.
 */
export async function* upstreamNotIndexedWalk(p: Page): AsyncGenerator<string> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, debCaps));
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(levelsUrl, (r) => answer<'UpstreamLevelPage'>(r, debLevels['']!));
  let read = false;
  await p.route(packageUrl, (r) =>
    problem(r, {
      type: '/api/v1/problems/catalogue_not_indexed',
      code: 'catalogue_not_indexed',
      title: 'Not in the indexes read',
      status: 404,
      detail: 'x',
      indexesRead: read,
    }),
  );
  await open(p, '?name=curl');
  await expect(p.locator(`${tab} [data-testid="upstream-not-indexed"]`)).toBeVisible();
  yield 'none';
  read = true;
  await open(p, '?name=htop');
  await expect(p.locator(`${tab} [data-testid="upstream-not-indexed"]`)).toContainText('htop');
  yield 'read';
  let row = debIndexRow({ name: 'stable', state: 'running', attempts: 1, startedAt: at(0) });
  let found = false;
  await p.route(downloadRowUrl, (r) => answer<'RemoteDownload'>(r, row));
  let started = false;
  await p.route(downloadsUrl, (r) => {
    if (r.request().method() !== 'POST') return r.fallback();
    started = true;
    return answer<'RemoteDownloadStarted'>(r, { download: row }, { status: 202 });
  });
  await p.unroute(packageUrl);
  await p.route(packageUrl, (r) =>
    found
      ? answer<'UpstreamPackage'>(r, curlPackage())
      : missedLevels(r, false, started && row.state === 'failed' ? null : 'stable', started && row.state === 'failed' ? [row] : []),
  );
  await open(p, '?name=curl');
  const offer = p.locator(`${tab} [data-testid="upstream-first-read-start"]`);
  await expect(offer).toBeVisible();
  yield 'first-offer';
  await offer.click();
  await expect(p.locator(`${tab} quader-loading[data-testid="upstream-first-read"]`)).toBeVisible();
  yield 'first-reading';
  found = true;
  row = { ...row, state: 'done', outcome: 'completed', files: 4, stored: 4, bytes: 9_812_402, finishedAt: at(0) };
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first()).toBeVisible({ timeout: 15_000 });
  yield 'first-found';
  found = false;
  started = false;
  row = debIndexRow({
    id: '0193a1b2-0000-7000-8000-0000000000f1',
    name: 'stable',
    state: 'failed',
    attempts: 1,
    startedAt: at(0),
    finishedAt: at(0),
    failure: {
      class: 'integrity', side: 'upstream', step: 'verify', code: 'deb_upstream_signature_invalid', retry: null, bound: null, received: null,
      expected: null, trace: null, job: null, file: null, address: null, target: null, status: null, excerpt: null, retryAfter: null,
      upstreamWithheld: false, addressWithheld: false, upstreamName: null, continuedFrom: null, restarted: null, detail: 'No key of deb.upstreamKeys verifies the release of dists/stable; Quader reads no index of it.',
      attempt: 1, at: at(0),
    },
  });
  await open(p, '?name=wget');
  await offer.click();
  await expect(p.locator(`${tab} [data-testid="upstream-first-read-failed"]`)).toBeVisible();
  yield 'first-failed';
  await leaveRoutes(p);
}

/** A lookup's miss: whether an index was read, the next level to read, and the levels left out because their read failed (Q-CUR-9860). */
function missedLevels(r: Route, indexesRead: boolean, next: string | null, failed: readonly Schema<'RemoteDownload'>[]): Promise<void> {
  return problem(r, {
    type: '/api/v1/problems/catalogue_not_indexed',
    code: 'catalogue_not_indexed',
    title: 'Not in the indexes read',
    status: 404,
    detail: 'x',
    indexesRead,
    ...(next !== null && { index: next }),
    ...(failed.length > 0 && { failedIndexes: failed.map((d) => ({ level: d.name, retryAt: at(40), id: d.id, at: d.finishedAt, failure: d.failure })) }),
  });
}

/** curl as a lookup finds it once the index of stable is read: its versions of the suite. */
function curlPackage(): Schema<'UpstreamPackage'> {
  return {
    mayDownload: true, askedVersion: null, partial: false, commitTags: 0, displayName: null,
    name: 'curl',
    note: null,
    description: 'command line tool for transferring data with URL syntax',
    tags: {},
    delivery: allExceptBlocked,
    stored: 'none',
    request: null,
    versions: ['8.14.1-2', '8.14.1-1'].map((version) => ({
      version,
      published: null,
      size: 269_872,
      unpackedSize: null,
      flags: [],
      platforms: ['amd64'],
      digest: null,
      delivery: allExceptBlocked,
      stored: 'none',
      queued: null,
      request: null,
    })),
    total: 2,
    nextCursor: null,
    done: true,
  };
}

/** A remote of another format without a search: the site's link beside the sentence, then the guide opened. */
function guideWalk(caps: Schema<'UpstreamCatalogue'>): (p: Page) => AsyncGenerator<string> {
  return async function* walk(p: Page): AsyncGenerator<string> {
    await p.unrouteAll({ behavior: 'ignoreErrors' });
    await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, caps));
    await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
    await p.reload();
    await expect(p.locator(`${tab} [data-testid="upstream-search-hint"] quader-upstream-site-links a`).first()).toBeVisible();
    yield '';
    await openGuide(p);
    yield 'guide';
    await leaveRoutes(p);
  };
}

/** Go's module mirror: pkg.go.dev's search and the guide of a module path. */
export const upstreamGoGuideWalk = guideWalk(guideCaps('goModule', [{ kind: 'packages', url: 'https://pkg.go.dev/search', query: 'q' }]));

/** Maven Central: its site's search and the guide of groupId:artifactId. */
export const upstreamMavenGuideWalk = guideWalk(guideCaps('maven', [{ kind: 'packages', url: 'https://central.sonatype.com/search', query: 'q' }]));

// ---- pub: pub.dev's search and a package's name as pub.dev shows it (formats/pub.md R-PUB-017, Q-PUB-23, Q-PUB-42) ----

/** A pub remote of pub.dev: the search on the repository's own host, the ten names of its first page, and the guide pub. */
const pubCaps: Schema<'UpstreamCatalogue'> = {
  ...npmCaps({ searchWindow: 10, searchHint: 'pubSearch', guide: 'pub', levels: [], levelsReason: 'A package name has no levels.', hosts: [] }),
  mode: 'allExceptBlocked', rules: 0, openRequests: 0, queue: { waiting: 0, running: 0, failed: 0, done: 0 },
};

/** The hits of "http": ten names of packages on pub.dev, the exact name first; pub.dev's page names neither a version nor a description. */
function httpHits(): Schema<'UpstreamHit'>[] {
  return ['http', 'dio', 'http_parser', 'http_interceptor', 'cronet_http', 'cupertino_http', 'shelf', 'http_multi_server', 'web_socket_channel', 'http_mock_adapter'].map(
    (name, i) => ({ name, description: '', latest: null, updated: null, flags: [], delivery: allExceptBlocked, stored: i < 1 ? 'partial' : 'none', request: null }),
  );
}

/** http's newest versions as the lookup answers them: as pub writes them, a pre-release and a retracted one flagged, without a size. */
function httpVersions(): Schema<'UpstreamVersion'>[] {
  const flags: Record<string, string[]> = { '1.5.0-beta.2': ['prerelease'], '1.2.1': ['yanked'] };
  return ['1.5.0', '1.5.0-beta.2', '1.4.0', '1.3.0', '1.2.2', '1.2.1', '1.2.0'].map((version, i) => ({
    version,
    published: at(-60 * 24 * (i * 40 + 9)),
    size: null,
    unpackedSize: null,
    flags: flags[version] ?? [],
    platforms: [],
    digest: null,
    delivery: allExceptBlocked,
    stored: i === 2 ? 'whole' : 'none',
    queued: null,
    request: null,
  }));
}

/** The capabilities of the seed's pub.dev remote, answered before the screen's first load so that its server asks no repository. */
export async function answerPub(p: Page): Promise<void> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, pubCaps));
}

/**
 * A pub remote of pub.dev (the seed's, answered in the browser as the server answers): the field with pub.dev's search and its hint; a
 * search for http with its hits, the package of that exact name first and the sentence of a list cut at ten names (R-PUB-017, Q-UI-2429); a dart pub add line pasted,
 * read as http, its versions as pub writes them, a retracted one marked, each covered by the advisories of OSV's ecosystem Pub and none
 * blocked; and a package pub.dev does not have.
 */
export async function* upstreamPubWalk(p: Page): AsyncGenerator<string> {
  await answerPub(p);
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(verdictsUrl, (r) => {
    const asked = r.request().postDataJSON() as Schema<'UpstreamVulnerabilitiesRequest'>;
    return answer<'UpstreamVulnerabilities'>(r, {
      notCovered: false,
      versions: asked.versions.map((version) => {
        const stored = httpVersions().some((v) => v.version === version && v.stored !== 'none');
        return { version, stored, verdict: stored ? 'stored' : 'none', reason: null, advisoryId: null, enforced: false };
      }),
    });
  });
  await p.route(searchUrl, (r) => answer<'UpstreamSearchPage'>(r, { hits: httpHits(), total: null, nextCursor: null, done: true, truncated: true, note: null, withheld: null }));
  await p.route(packageUrl, (r) => {
    const name = new URL(r.request().url()).searchParams.get('name') ?? '';
    if (name.includes('unknown')) return refuse(r, 404, 'catalogue_not_found', `The upstream of platform/pub-dev does not have a package named ${name}.`);
    const versions = httpVersions();
    return answer<'UpstreamPackage'>(r, {
      mayDownload: true, askedVersion: null, partial: false, commitTags: 0, displayName: null, name: 'http', note: null,
      description: 'A composable, multi-platform, Future-based API for HTTP requests.', tags: {}, delivery: allExceptBlocked,
      stored: 'partial', request: null, versions, total: versions.length, nextCursor: null, done: true,
    });
  });
  await p.reload();
  await expect(p.locator(`${tab} form.search`)).toBeVisible();
  yield '';
  await open(p, '?q=http');
  await expect(p.locator(`${tab} quader-data-table tbody tr`).first()).toBeVisible();
  await expect(p.locator(`${tab} .list-facts`)).toBeVisible();
  yield 'search';
  await open(p, `?name=${encodeURIComponent('dart pub add http')}`);
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first()).toBeVisible();
  await expect.poll(() => new URL(p.url()).searchParams.get('name')).toBe('http');
  yield 'lookup';
  await open(p, '?name=http_unknown');
  await expect(p.locator(`${tab} [data-testid="upstream-not-found"]`)).toBeVisible();
  yield 'not-found';
  await leaveRoutes(p);
}

// ---- Conan: ConanCenter's recipe search and what conan.io offers to copy (formats/conan.md R-CONAN-020) ----

/** The repository of the seed: a remote of ConanCenter, which fetches nothing in the profile. */
export const conanCenterRepos = { remote: 'conancenter' } as const;

/** A Conan remote of ConanCenter: its recipe search on its own host, the names of the first 100, no levels, no sizes (Q-CONAN-59). */
const conanCaps: Schema<'UpstreamCatalogue'> = {
  ...npmCaps({ searchWindow: 100, searchHint: 'conanSearch', guide: 'conan', levels: [], levelsReason: 'a Conan package name has no levels', hosts: [] }),
  mode: 'allExceptBlocked', rules: 0, openRequests: 0, queue: { waiting: 0, running: 0, failed: 0, done: 0 },
};

/**
 * The hits of "ssl" on ConanCenter [V-live 2026-12-20]: 111 references of six names, each name once with its newest version by Conan's
 * order; the recipe search names no description and no date.
 */
function sslHits(): Schema<'UpstreamHit'>[] {
  const latest: Record<string, string> = {
    boringssl: '0.20260508.0', libressl: '3.9.1', 'oatpp-libressl': '1.3.0', 'oatpp-openssl': '1.3.0.latest', openssl: '4.1.1', wolfssl: '5.9.4',
  };
  return Object.entries(latest).map(([name, v]) => ({
    name, description: '', latest: v, updated: null, flags: [], delivery: allExceptBlocked, stored: name === 'openssl' ? 'partial' : 'none', request: null,
  }));
}

/** zlib's versions on ConanCenter [V-live 2026-12-20], newest first by Conan's order, without a date or a size: the search names neither. */
function zlibVersions(): Schema<'UpstreamVersion'>[] {
  return ['1.4', '1.3.2', '1.3.1', '1.3', '1.2.13', '1.2.12', '1.2.11'].map((version) => ({
    version,
    published: null,
    size: null,
    unpackedSize: null,
    flags: [],
    platforms: [],
    digest: null,
    delivery: allExceptBlocked,
    stored: version === '1.3.1' ? 'whole' : 'none',
    queued: null,
    request: null,
  }));
}

/** The capabilities of the seed's ConanCenter remote, answered before the screen's first load so that its server asks no remote. */
export async function answerConan(p: Page): Promise<void> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, conanCaps));
}

/**
 * A Conan remote of ConanCenter (the seed's, answered in the browser as the server answers): the field with the recipe search and its
 * hint; a search for ssl with its six names; a recipe's page on conan.io pasted, read as zlib, its versions newest first; and a name
 * ConanCenter does not have.
 */
export async function* upstreamConanWalk(p: Page): AsyncGenerator<string> {
  await answerConan(p);
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, { notCovered: true, versions: [] }));
  await p.route(searchUrl, (r) => answer<'UpstreamSearchPage'>(r, { hits: sslHits(), total: 6, nextCursor: null, done: true, truncated: false, note: null, withheld: null }));
  await p.route(packageUrl, (r) => {
    const name = new URL(r.request().url()).searchParams.get('name') ?? '';
    // The server reads the pasted page as zlib (catalogue_read.go); the mock takes the text as it is sent.
    if (name === 'zlib' || name.endsWith('/recipes/zlib')) {
      const versions = zlibVersions();
      return answer<'UpstreamPackage'>(r, {
        mayDownload: true, askedVersion: null, partial: false, commitTags: 0, name: 'zlib', displayName: null, note: null, description: '', tags: {},
        delivery: allExceptBlocked, stored: 'partial', request: null, versions, total: versions.length, nextCursor: null, done: true,
      });
    }
    return refuse(r, 404, 'catalogue_not_found', `The upstream of platform/${conanCenterRepos.remote} does not have a package named ${name}.`);
  });
  await p.reload();
  await expect(p.locator(`${tab} form.search`)).toBeVisible();
  yield '';
  await open(p, '?q=ssl');
  await expect(p.locator(`${tab} quader-data-table tbody tr`).first()).toBeVisible();
  yield 'search';
  await open(p, `?name=${encodeURIComponent('https://conan.io/center/recipes/zlib')}`);
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first()).toBeVisible();
  await expect.poll(() => new URL(p.url()).searchParams.get('name')).toBe('zlib');
  yield 'found';
  await open(p, '?name=acme-zlib');
  await expect(p.locator(`${tab} [data-testid="upstream-not-found"]`)).toBeVisible();
  yield 'not-found';
  await leaveRoutes(p);
}

// ---- CRAN: one source index, searched by a part of a name (formats/cran.md R-CRAN-015, R-CRAN-016) ----

/** The seed's remote of the CRAN cloud mirror, which fetches nothing in the profile: its tab Upstream is answered in the browser. */
export const cranCloudRepos = { remote: 'cran-cloud' } as const;

/** A CRAN remote of the cloud mirror as the server answers it [V-live 2026-12-21]: the source index searched, no level above a package. */
const cranCaps: Schema<'UpstreamCatalogue'> = {
  ...npmCaps({
    search: 'index',
    searchWindow: null,
    searchHint: 'cranIndex',
    guide: null,
    levels: [],
    levelsReason: 'a repository root lists every package in one source index: there is no level above a package',
    hosts: [],
  }),
  mode: 'allExceptBlocked', rules: 0, openRequests: 0, queue: { waiting: 0, running: 0, failed: 0, done: 0 },
};

/** The 13 hits of "ggplot" in the cloud mirror's source index [V-live 2026-12-21], in the server's order; the index names no description. */
function ggplotHits(): Schema<'UpstreamHit'>[] {
  const latest: [string, string][] = [
    ['RcmdrPlugin.KMggplot2', '0.2-7'], ['add2ggplot', '0.3.0'], ['blockr.ggplot', '0.1.0'], ['ggplot.multistats', '1.0.1'], ['ggplot2', '4.0.5'],
    ['ggplot2.utils', '0.3.3'], ['ggplot2movies', '0.0.1'], ['ggplotAssist', '0.1.3'], ['ggplotgui', '1.0.0'], ['ggplotify', '0.1.4'],
    ['ggplotplus', '0.5.7'], ['loon.ggplot', '1.3.5'], ['qtl2ggplot', '1.2.6'],
  ];
  return latest.map(([name, v]) => ({
    name, description: '', latest: v, updated: null, flags: [], delivery: allExceptBlocked, stored: name === 'ggplot2' ? 'partial' : 'none', request: null,
  }));
}

/**
 * ggplot2's 57 versions [V-live 2026-12-21]: the index's current one and the archive's, newest first, without a date or a size (neither
 * file names them); one stored, so the screen shows the mark.
 */
function ggplot2Versions(): Schema<'UpstreamVersion'>[] {
  const all = (
    '4.0.5 4.0.4 4.0.3 4.0.2 4.0.1 4.0.0 3.5.2 3.5.1 3.5.0 3.4.4 3.4.3 3.4.2 3.4.1 3.4.0 3.3.6 3.3.5 3.3.4 3.3.3 3.3.2 3.3.1 3.3.0 3.2.1 3.2.0 ' +
    '3.1.1 3.1.0 3.0.0 2.2.1 2.2.0 2.1.0 2.0.0 1.0.1 1.0.0 0.9.3.1 0.9.3 0.9.2.1 0.9.2 0.9.1 0.9.0 0.8.9 0.8.8 0.8.7 0.8.6 0.8.5 0.8.4 0.8.3 ' +
    '0.8.2 0.8.1 0.8 0.7 0.6 0.5.7 0.5.6 0.5.5 0.5.4 0.5.2 0.5.1 0.5'
  ).split(' ');
  return all.map((version) => ({
    version,
    published: null,
    size: null,
    unpackedSize: null,
    flags: [],
    platforms: [],
    digest: null,
    delivery: allExceptBlocked,
    stored: version === '3.5.2' ? 'whole' : 'none',
    queued: null,
    request: null,
  }));
}

/** The capabilities of the seed's CRAN remote, answered before the screen's first load so that its server asks no mirror. */
export async function answerCran(p: Page): Promise<void> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, cranCaps));
}

/**
 * A CRAN remote of the cloud mirror (the seed's, answered in the browser as the server answers): the field with the source index's
 * search and its hint; a search for ggplot with its 13 names; ggplot2 looked up, its versions newest first, the archive's included; and a
 * name the mirror does not have.
 */
export async function* upstreamCranWalk(p: Page): AsyncGenerator<string> {
  await answerCran(p);
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, { notCovered: true, versions: [] }));
  await p.route(searchUrl, (r) => answer<'UpstreamSearchPage'>(r, { hits: ggplotHits(), total: 13, nextCursor: null, done: true, truncated: false, note: null, withheld: null }));
  await p.route(packageUrl, (r) => {
    const name = new URL(r.request().url()).searchParams.get('name') ?? '';
    if (name === 'ggplot2') {
      const versions = ggplot2Versions();
      return answer<'UpstreamPackage'>(r, {
        mayDownload: true, askedVersion: null, partial: false, commitTags: 0, name, displayName: null, note: null, description: '', tags: {},
        delivery: allExceptBlocked, stored: 'partial', request: null, versions, total: versions.length, nextCursor: null, done: true,
      });
    }
    return refuse(r, 404, 'catalogue_not_found', `The upstream of platform/${cranCloudRepos.remote} does not have a package named ${name}.`);
  });
  await p.reload();
  await expect(p.locator(`${tab} form.search`)).toBeVisible();
  yield '';
  await open(p, '?q=ggplot');
  await expect(p.locator(`${tab} quader-data-table tbody tr`).first()).toBeVisible();
  yield 'search';
  await open(p, '?name=ggplot2');
  await expect(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first()).toBeVisible();
  yield 'found';
  await open(p, '?name=ggplot3');
  await expect(p.locator(`${tab} [data-testid="upstream-not-found"]`)).toBeVisible();
  yield 'not-found';
  await leaveRoutes(p);
}

// ---- RPM and apk: the levels a lookup reads one after the other (Q-CUR-301, Q-UI-2394) ----

/** What an RPM and an apk remote answer of their levels: the kind, the levels in the remote's order, and a package of a later level. */
interface IndexLevels {
  readonly caps: Schema<'UpstreamCatalogue'>;
  readonly levels: readonly string[];
  readonly name: string;
  readonly version: string;
  readonly size: number;
  readonly description: string;
  /** The name looked up that no level lists, while the read of one failed within the hour. */
  readonly held: string;
  /** The level whose read fails: the lookup goes on to the one after it, where there is one (Q-CUR-9860). */
  readonly fails: string;
  /** The level entered by its path, which the tab does not list (Q-UI-20610). */
  readonly other: string;
  /** The failure of that read: its class, code, upstream status and detail. */
  readonly failure: Pick<Schema<'RemoteDownloadFailure'>, 'class' | 'step' | 'code' | 'status' | 'detail'>;
}

const levelsCaps = (searchHint: Schema<'UpstreamCatalogue'>['searchHint'], kind: string): Schema<'UpstreamCatalogue'> => ({
  ...debCaps,
  searchHint,
  levels: [kind],
  sizes: 'perVersion',
  rules: 0,
});

const rpmLevels: IndexLevels = {
  caps: levelsCaps('rpmIndex', 'root'),
  levels: ['10/BaseOS/x86_64/os', '10/AppStream/x86_64/os', '10/CRB/x86_64/os', '10/extras/x86_64/os'],
  name: 'ninja-build',
  version: '1.11.1-8.el10',
  size: 161_402,
  description: 'Small build system with a focus on speed',
  held: 'nginx',
  fails: '10/AppStream/x86_64/os',
  other: '10/HighAvailability/x86_64/os',
  failure: {
    class: 'integrity', step: 'verify', code: 'rpm_upstream_signature_invalid', status: null,
    detail: 'No key of rpm.upstreamKeys verifies repodata/repomd.xml of 10/AppStream/x86_64/os; Quader reads no index of it.',
  },
};

const apkLevels: IndexLevels = {
  caps: levelsCaps('apkIndex', 'directory'),
  levels: ['latest-stable/main/x86_64', 'latest-stable/community/x86_64'],
  name: 'neovim',
  version: '0.11.1-r0',
  size: 5_312_420,
  description: 'Vim-fork focused on extensibility and agility',
  held: 'curl',
  fails: 'latest-stable/main/x86_64',
  other: 'edge/testing/x86_64',
  failure: {
    class: 'upstream_not_found', step: 'status', code: 'not_found', status: 404,
    detail: 'The upstream has no APKINDEX.tar.gz, Packages.adb or packages.adb in latest-stable/main/x86_64.',
  },
};

/**
 * An RPM or apk remote: its roots or directories listed with which are read, the field of one it does not list, a lookup asked in the
 * field that reads one level after the other until the package is found and passes over the one whose read fails, and a lookup no level
 * read answers while that one is left out (Q-CUR-301, Q-CUR-9860, Q-UI-2394, Q-UI-20610).
 */
function indexLevelsWalk(f: IndexLevels): (p: Page) => AsyncGenerator<string> {
  return async function* (p: Page): AsyncGenerator<string> {
    await p.unrouteAll({ behavior: 'ignoreErrors' });
    let read = new Set<string>([f.levels[0]!]);
    let found = false;
    const rows = new Map<string, Schema<'RemoteDownload'>>();
    await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, f.caps));
    await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
    await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, { notCovered: true, versions: [] }));
    await p.route(levelsUrl, (r) =>
      answer<'UpstreamLevelPage'>(r, {
        levels: [...f.levels],
        unread: f.levels.filter((l) => !read.has(l)),
        packages: [],
        total: f.levels.length,
        nextCursor: null,
        done: true,
        note: null,
        withheld: null,
        unknown: null,
      }),
    );
    await p.route(packageUrl, (r) => {
      const name = new URL(r.request().url()).searchParams.get('name') ?? '';
      if (found && name === f.name) return answer<'UpstreamPackage'>(r, levelPackage(f));
      const failed = [...rows.values()].filter((d) => d.state === 'failed');
      const next = f.levels.find((l) => !read.has(l) && !failed.some((d) => d.name === l)) ?? null;
      return missedLevels(r, read.size > 0, next, failed);
    });
    await p.route(downloadRowUrl, (r) => answer<'RemoteDownload'>(r, rows.get(new URL(r.request().url()).pathname.split('/').at(-1)!)!));
    await p.route(downloadsUrl, (r) => {
      if (r.request().method() !== 'POST') return r.fallback();
      const section = decodeURIComponent((r.request().postDataJSON() as { section: string }).section);
      const row = debIndexRow({ id: `0193a1b2-0000-7000-8000-0000000001${String(rows.size).padStart(2, '0')}`, name: section, state: 'running', attempts: 1, startedAt: at(0) });
      rows.set(row.id, row);
      return answer<'RemoteDownloadStarted'>(r, { download: row }, { status: 202 });
    });
    const finish = (): void => {
      for (const [id, row] of rows) {
        if (row.state !== 'running') continue;
        if (row.name === f.fails) {
          rows.set(id, { ...row, state: 'failed', finishedAt: at(-20), failure: levelFailure(f) });
        } else {
          rows.set(id, { ...row, state: 'done', outcome: 'completed', files: 1, stored: 1, finishedAt: at(0) });
          read.add(row.name);
        }
      }
    };
    /** Ends each read of the lookup as it starts, until `until` is shown. */
    const finishUntil = async (until: Locator): Promise<void> => {
      await expect(async () => {
        finish();
        await expect(until).toBeVisible({ timeout: 500 });
      }).toPass({ timeout: 60_000 });
    };
    await p.reload();
    await expect(p.locator(`${tab} [data-testid="upstream-levels"] .level-children li`).first()).toBeVisible();
    yield '';
    // A level the tab does not list, read by its path.
    const other = p.locator(`${tab} [data-testid="upstream-other-level"]`);
    await other.locator('button[aria-expanded]').click();
    await other.locator('#upstream-other-level').fill(f.other);
    yield 'other-level';
    // Nothing read: the lookup asked in the field reads the levels one after the other and passes over the one whose read fails.
    read = new Set();
    await open(p, '');
    await p.locator(`${tab} #upstream-text`).fill(f.name);
    await p.locator(`${tab} form.search button.btn-default`).click();
    const loading = p.locator(`${tab} quader-loading[data-testid="upstream-first-read"]`);
    const failed = p.locator(`${tab} [data-testid="upstream-first-read-failed"]`);
    await expect(loading).toBeVisible();
    await finishUntil(failed);
    await expect(loading).toBeVisible();
    yield 'chain-reading';
    found = true;
    await finishUntil(p.locator(`${tab} [data-testid="upstream-lookup"] quader-upstream-package tbody tr`).first());
    await expect(failed).toBeVisible();
    await expect(loading).toBeHidden();
    yield 'chain-found';
    // No level read lists the name, and the one whose read failed is left out: the miss names it with its failure and Try again.
    read = new Set(f.levels.filter((l) => l !== f.fails));
    await open(p, '');
    await p.locator(`${tab} #upstream-text`).fill(f.held);
    await p.locator(`${tab} form.search button.btn-default`).click();
    await expect(p.locator(`${tab} [data-testid="upstream-first-read-held"]`)).toBeVisible({ timeout: 15_000 });
    await expect(p.locator(`${tab} [data-testid="upstream-not-indexed"]`)).toBeVisible();
    yield 'held';
    await leaveRoutes(p);
  };
}

/** The failure of the level a walk's upstream does not serve as it should, 20 minutes ago. */
function levelFailure(f: IndexLevels): Schema<'RemoteDownloadFailure'> {
  return {
    ...f.failure, side: 'upstream', retry: null, bound: null, received: null, expected: null, trace: null, job: null, file: null, address: null,
    target: null, excerpt: null, retryAfter: null, upstreamWithheld: false, addressWithheld: false, upstreamName: null, continuedFrom: null, restarted: null, attempt: 1, at: at(-20),
  };
}

/** The package of a later level, as a lookup finds it once that level's index is read. */
function levelPackage(f: IndexLevels): Schema<'UpstreamPackage'> {
  return {
    mayDownload: true, askedVersion: null,
    partial: false,
    commitTags: 0,
    name: f.name,
    displayName: null,
    note: null,
    description: f.description,
    tags: {},
    delivery: allExceptBlocked,
    stored: 'none',
    request: null,
    versions: [
      {
        version: f.version,
        published: null,
        size: f.size,
        unpackedSize: null,
        flags: [],
        platforms: ['x86_64'],
        digest: null,
        delivery: allExceptBlocked,
        stored: 'none',
        queued: null,
        request: null,
      },
    ],
    total: 1,
    nextCursor: null,
    done: true,
  };
}

export const upstreamRpmRootsWalk = indexLevelsWalk(rpmLevels);
export const upstreamApkDirectoriesWalk = indexLevelsWalk(apkLevels);
