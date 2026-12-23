import { Page, expect } from '@playwright/test';
import { Schema, answer as respond } from './answer';

/*
 * The audit log's search and strip (api-and-ui.md R-UI-037, the owner's review of 2026-12-04), answered in the browser: a month of a
 * steady user, a user with a burst, a CI identity's token, an address and a /24, so that each of the owner's questions is one step and
 * its strip shows what he asked to see. The log, its counts, the search's matches, a token's description and the format of a
 * repository are answered here; the rest of the page is the profile's own.
 */

type Event = Schema<'AuditEvent'>;

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/** The rows a question is answered with (`answer`): the app asks for 100, the pictures need each kind of row, not their number. */
const ROWS = 20;

const TOKEN_CI ='0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0b31';
const TOKEN_PRIYA = '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0b11';
const TOKEN_SAM = '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0b21';
const priya = { type: 'user', id: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0a11', name: 'priya', tokenId: TOKEN_PRIYA, authMethod: 'bearer' } satisfies Schema<'AuditActor'>;
const sam = { type: 'user', id: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0a21', name: 'sam', tokenId: TOKEN_SAM, authMethod: 'bearer' } satisfies Schema<'AuditActor'>;
const ci = { type: 'ci', id: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0a31', name: 'ci:gitlab-internal/platform-release', tokenId: TOKEN_CI, authMethod: 'bearer' } satisfies Schema<'AuditActor'>;

/** The bits of an IPv4 or IPv6 address, most significant first; null for anything else. */
function bits(address: string): string | null {
  if (/^\d+\.\d+\.\d+\.\d+$/.test(address)) return address.split('.').map((b) => Number(b).toString(2).padStart(8, '0')).join('');
  if (!address.includes(':')) return null;
  const [head = '', tail = ''] = address.split('::');
  const h = head ? head.split(':') : [];
  const t = address.includes('::') ? (tail ? tail.split(':') : []) : [];
  const groups = [...h, ...Array<string>(8 - h.length - t.length).fill('0'), ...t];
  return groups.map((g) => parseInt(g, 16).toString(2).padStart(16, '0')).join('');
}

/** Whether an address lies in an address or a network, as the server's `<<=` reads it. */
function within(address: string | null, network: string): boolean {
  if (!address) return false;
  const [host = '', len] = network.split('/');
  const a = bits(address);
  const n = bits(host);
  if (!a || !n || a.length !== n.length) return false;
  const l = len === undefined ? n.length : Number(len);
  return a.slice(0, l) === n.slice(0, l);
}

let seq = 0;
function event(at: number, action: string, actor: Schema<'AuditActor'>, ip: string, over: Partial<Event> = {}): Event {
  seq++;
  return {
    // A UUID's shape, so that the docs shot's fingerprint masks it as an ID; the last group counts the events.
    id: `01a21b00-0000-7000-8000-${String(seq).padStart(12, '0')}`,
    occurredAt: new Date(at).toISOString(),
    action,
    category: action.startsWith('authz.') ? 'authz' : action.startsWith('auth.') ? 'auth' : action.startsWith('token.') ? 'token' : 'content',
    outcome: 'success',
    actor,
    source: { ip, userAgent: 'docker/27.3.1 go/go1.22.7 os/linux arch/amd64' },
    traceId: null,
    replica: 'quader-api-7f6d9c8b5-x2k4q',
    endpoint: 'default',
    resource: { type: 'repository', id: null, name: null },
    repository: null,
    path: null,
    reason: null,
    details: {},
    ...over,
  };
}

/**
 * The month's events: priya publishes and reads a little every working day from her desk; sam pulled 300 files in two hours nine days
 * ago from a build host of 10.40.0.0/24 and little else; the CI identity pulls the release tools every hour from 10.40.0.12 with its
 * token; a few sign-ins come from IPv6.
 */
function month(now: number): Event[] {
  seq = 0;
  const out: Event[] = [];
  for (let d = 0; d < 30; d++) {
    const day = now - d * DAY;
    if (new Date(day).getUTCDay() % 6 === 0) continue;
    for (let i = 0; i < 6; i++) {
      const at = day - (8 + i * 1.5) * HOUR + (d % 3) * 7 * MINUTE;
      if (i % 3 === 0) {
        out.push(
          event(at, 'package.published', priya, '10.12.4.7', {
            repository: 'web/npm-local',
            resource: { type: 'package', id: `web/npm-local/@web/ui-kit@2.${d}.${i}`, name: 'web/npm-local/@web/ui-kit' },
            details: { package: '@web/ui-kit', version: `2.${d}.${i}` },
          }),
        );
      } else if (i % 3 === 1) {
        out.push(event(at, 'repository.updated', priya, '10.12.4.7', { repository: 'web/npm-local', resource: { type: 'repository', id: '17', name: 'web/npm-local' } }));
      } else {
        out.push(event(at, 'token.created', priya, '10.12.4.7', { resource: { type: 'token', id: TOKEN_PRIYA, name: 'qdr_pat_7Hq2' } }));
      }
    }
  }
  // The burst: 300 files in two hours, nine days ago.
  const burst = now - 9 * DAY - 3 * HOUR;
  for (let i = 0; i < 300; i++) {
    out.push(
      event(burst + i * 24_000, 'artifact.downloaded', sam, `10.40.0.${27 + (i % 3)}`, {
        repository: 'web-frontend/images',
        path: `platform/release-tools/_blobs/sha256:${String(i).padStart(64, 'a')}`,
      }),
    );
  }
  out.push(event(now - 2 * DAY, 'auth.login.succeeded', sam, '2001:db8:4:7::21', { category: 'auth', resource: { type: 'user', id: sam.id, name: 'sam' } }));
  out.push(event(now - 20 * DAY, 'auth.login.succeeded', sam, '2001:db8:4:7::21', { category: 'auth', resource: { type: 'user', id: sam.id, name: 'sam' } }));
  // The CI identity's pull of the release tools, every hour of the last two days and every six hours before.
  for (let h = 0; h < 30 * 24; h += h < 48 ? 1 : 6) {
    out.push(
      event(now - h * HOUR - 17 * MINUTE, 'artifact.downloaded', ci, '10.40.0.12', {
        repository: 'web-frontend/images',
        path: 'platform/release-tools/_manifests/2026.11.26',
      }),
    );
  }
  return out.sort((a, b) => b.occurredAt.localeCompare(a.occurredAt));
}

/** The CI identity's last pull as the server groups it: one row of six items, as in the owner's screenshot. */
function ciPull(now: number): Schema<'AuditRow'> {
  const at = now - 25 * 1000;
  const e = event(at, 'artifact.downloaded', ci, '10.40.0.12', {
    repository: 'web-frontend/images',
    path: 'platform/release-tools/_manifests/2026.11.26',
    details: { package: 'platform/release-tools', version: '2026.11.26', unit: 'platform/release-tools', size: 1574 },
  });
  return {
    event: e,
    group: {
      act: 'download',
      unit: 'platform/release-tools',
      package: 'platform/release-tools',
      version: '2026.11.26',
      versions: 1,
      units: 1,
      job: null,
      items: 6,
      more: false,
      size: 86_016,
      lastAt: new Date(at + 10_000).toISOString(),
      first: [],
    },
  };
}

/** The events of a question: the filters of the address that the walk sets. */
function chosen(events: readonly Event[], q: URLSearchParams): Event[] {
  const from = q.get('from') ?? '';
  const to = q.get('to') ?? '￿';
  const actor = q.get('actor');
  const token = q.get('token');
  const address = q.get('address');
  return events.filter((e) => {
    const a = e.actor;
    const at = e.occurredAt;
    return (
      at >= from &&
      at < to &&
      (!actor || a.name === actor || a.id === actor) &&
      (!token || a.tokenId === token) &&
      (!address || within(e.source.ip ?? '', address))
    );
  });
}

/** The counts of a question in the server's cells: the shortest of the ladder that cuts the range into at most 52, counted back from `to`. */
function timeline(events: readonly Event[], q: URLSearchParams): Schema<'AuditTimeline'> {
  const to = Date.parse(q.get('to') ?? new Date().toISOString());
  const from = Date.parse(q.get('from') ?? new Date(to - DAY).toISOString());
  const ladder = [60, 300, 900, 3_600, 21_600, 86_400, 259_200, 604_800, 2_592_000];
  const span = (to - from) / 1000;
  const cell = ladder.find((c) => Math.ceil(span / c) <= 52) ?? 2_592_000;
  const n = Math.max(1, Math.ceil(span / cell));
  const first = to - n * cell * 1000;
  const cells = Array.from({ length: n }, (_, i) => ({ start: new Date(first + i * cell * 1000).toISOString(), events: 0 }));
  for (const e of chosen(events, q)) {
    const i = Math.floor((Date.parse(e.occurredAt) - first) / (cell * 1000));
    if (i >= 0 && i < n) cells[i]!.events++;
  }
  return { from: new Date(from).toISOString(), to: new Date(to).toISOString(), cellSeconds: cell, cells };
}

/** The tokens of the walk as the search finds them. */
const TOKENS: readonly Schema<'TokenSuggestion'>[] = [
  { id: TOKEN_PRIYA, type: 'pat', description: 'publish from laptop', hint: 'qdr_pat_7Hq2', owner: { kind: 'user', name: 'priya' }, technicalToken: null, state: 'active' },
  { id: TOKEN_SAM, type: 'pat', description: 'release pipeline (old)', hint: 'qdr_pat_k9Pz', owner: { kind: 'user', name: 'sam' }, technicalToken: null, state: 'revoked' },
  { id: TOKEN_CI, type: 'sat', description: 'release pipeline', hint: 'qdr_sat_3mQx', owner: { kind: 'service_account', name: 'platform/release-bot' }, technicalToken: 'pull', state: 'active' },
];

/** The search's matches: two people, a service account, the tokens of the walk. */
function suggestions(q: string): Schema<'SearchSuggestions'> {
  const t = q.toLowerCase();
  const has = (...texts: string[]): boolean => texts.some((s) => s.toLowerCase().includes(t));
  const users: Schema<'UserSuggestion'>[] = [
    { id: priya.id, username: 'priya', displayName: 'Priya Raman', disabled: false, avatarUrl: null, origin: 'jit' },
    { id: sam.id, username: 'sam', displayName: 'Sam Okafor', disabled: false, avatarUrl: null, origin: 'jit' },
  ];
  const accounts: Schema<'ServiceAccountSuggestion'>[] = [{ name: 'platform/release-bot', description: 'Pulls the release tools', project: 'platform' }];
  return {
    users: { items: users.filter((u) => has(u.username, u.displayName ?? '')), more: false },
    serviceAccounts: { items: accounts.filter((a) => has(a.name)), more: false },
    tokens: { items: TOKENS.filter((k) => has(k.description, k.hint, k.owner.name)), more: false },
  };
}

/** A repository of the list the screen reads its packages' formats from. */
function listed(project: string, key: string, format: string): Schema<'RepositorySummary'> {
  return {
    project,
    key,
    class: 'local',
    format,
    description: '',
    avatarUrl: null,
    visibility: { artifacts: 'private', wiki: 'private' },
    bastions: [],
    addresses: [],
    disabled: false,
    lastActivityAt: null,
    logicalBytes: 0,
  };
}

/** Answers the log's reads for the walk; returns what undoes it. */
async function answer(page: Page): Promise<() => Promise<void>> {
  const now = Date.now();
  const events = month(now);
  const pull = ciPull(now);
  const rows = (url: URL): boolean => url.pathname === '/api/v1/audit/rows';
  const counts = (url: URL): boolean => url.pathname === '/api/v1/audit/timeline';
  const suggest = (url: URL): boolean => url.pathname === '/api/v1/search/suggestions';
  const token = (url: URL): boolean => /^\/api\/v1\/tokens\/[0-9a-f-]{36}$/.test(url.pathname);
  const repository = (url: URL): boolean => url.pathname === '/api/v1/repositories';
  // The newest ROWS rows of a question, and the list ends there (no cursor: the app reads a short page with one on, R-API-010); the
  // strip counts the whole month. A page of 100 stood about 23,900 px high at 390 px, past the 16,000 px a picture keeps, and the
  // layout checks of each such picture took 6 s (the timeout of run 47509819494).
  await page.route(rows, (route) => {
    const q = new URL(route.request().url()).searchParams;
    const list: Schema<'AuditRow'>[] = chosen(events, q).slice(0, ROWS).map((event) => ({ event, group: null }));
    const withPull = chosen([pull.event], q).length > 0 ? [pull, ...list] : list;
    return respond<'AuditRowList'>(route, { items: withPull, nextCursor: null });
  });
  await page.route(counts, (route) => respond<'AuditTimeline'>(route, timeline(events, new URL(route.request().url()).searchParams)));
  await page.route(suggest, (route) => respond<'SearchSuggestions'>(route, suggestions(new URL(route.request().url()).searchParams.get('q') ?? '')));
  // A token the row names, as its page reads it: the members a suggestion does not carry are those of a token never used.
  await page.route(token, (route) => {
    const id = new URL(route.request().url()).pathname.split('/').at(-1);
    const { technicalToken, ...found } = TOKENS.find((k) => k.id === id) ?? TOKENS[0]!;
    return respond<'Token'>(route, {
      ...found,
      scope: { inherit: true, admin: false, repositories: [], system: [] },
      unknownEndpoints: [],
      createdAt: new Date(now - 90 * DAY).toISOString(),
      createdBy: null,
      createdVia: 'api',
      expiresAt: null,
      lastUsedAt: null,
      lastUsedAddr: null,
      revokedAt: null,
      revokedBy: null,
      revocationReason: null,
      rotatedFrom: null,
      selfRotatable: false,
      ciContext: null,
      technicalToken: technicalToken === null ? null : { id: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0c31', name: technicalToken },
    });
  });
  // The repositories the screen reads its packages' formats from, in one list.
  await page.route(repository, (route) =>
    respond<'RepositoryList'>(route, { items: [listed('web-frontend', 'images', 'oci'), listed('web', 'npm-local', 'npm')], nextCursor: null }),
  );
  return async () => {
    for (const r of [rows, counts, suggest, token, repository]) await page.unroute(r);
  };
}

/** Types into the search, waits for its matches and takes the one that holds `pick`. */
async function choose(page: Page, typed: string, pick: string): Promise<void> {
  const field = page.locator('main quader-audit-search input[role="combobox"]');
  await field.fill(typed);
  const option = page.locator('quader-audit-search [role="option"]', { hasText: pick }).first();
  await expect(option).toBeVisible();
  await option.click();
  await settled(page);
}

/** The log and its strip read for the address now set. */
async function settled(page: Page): Promise<void> {
  await page.waitForLoadState('networkidle');
  await expect(page.locator('main quader-audit-strip .cell').first()).toBeVisible();
}

async function clear(page: Page): Promise<void> {
  const chips = page.locator('main quader-audit-search .chip');
  for (let n = await chips.count(); n > 0; n--) {
    await page.locator('main quader-audit-search .chip-remove').first().click();
    await expect(chips).toHaveCount(n - 1);
    await page.waitForLoadState('networkidle');
  }
}

/** The log read again with the walk's answers, at 24 hours; returns what undoes them. */
async function opened(page: Page): Promise<() => Promise<void>> {
  const undo = await answer(page);
  await page.reload();
  await settled(page);
  return undo;
}

/** A button of the time range by its place: 0 is 24 hours, 2 is 30 days. */
const horizon = (page: Page, i: number) => page.locator('main .horizon button').nth(i);

/*
 * The walk of the owner's four questions (R-UI-037), in two screens that the parts of the renders (paths.ts) take apart: a state is three
 * widths, two schemes and their settles, and the nine in one screen ran out of a test's five minutes on a runner (run 47509819494). The
 * controls by their place, not their words, so the German pass walks them too.
 */

/**
 * The log and a person: the log of the day without a search, the month; the search open with its matches; a steady user's month and a
 * user's burst.
 */
export async function* auditSearch(page: Page): AsyncGenerator<string> {
  const undo = await opened(page);
  yield 'day';
  await horizon(page, 2).click();
  await settled(page);
  yield 'month';
  await page.locator('main quader-audit-search input[role="combobox"]').fill('pri');
  await expect(page.locator('quader-audit-search [role="option"]').first()).toBeVisible();
  await expect(page.locator('quader-audit-search [aria-busy="true"]')).toHaveCount(0);
  yield 'search-open';
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await choose(page, 'pri', '@priya');
  yield 'steady';
  await clear(page);
  await choose(page, 'sam', '@sam');
  yield 'burst';
  await undo();
}

/** A token and an address at 30 days: a token; an address; a person and a /24 set together; the token and the /24 at 24 hours. */
export async function* auditSearchChips(page: Page): AsyncGenerator<string> {
  const undo = await opened(page);
  await horizon(page, 2).click();
  await settled(page);
  await choose(page, 'release pipeline', 'qdr_sat_3mQx');
  yield 'token';
  await clear(page);
  await choose(page, '10.40.0.12', '10.40.0.12');
  yield 'address';
  await clear(page);
  await choose(page, 'sam', '@sam');
  await choose(page, '10.40.0.0/24', '10.40.0.0/24');
  yield 'chips';
  // The day of the CI identity's token in its network: a pull every hour.
  await horizon(page, 0).click();
  await settled(page);
  await clear(page);
  await choose(page, 'release pipeline', 'qdr_sat_3mQx');
  await choose(page, '10.40.0.0/24', '10.40.0.0/24');
  yield 'chips-day';
  await undo();
}
