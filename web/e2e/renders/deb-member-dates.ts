import { Page, Route, expect } from '@playwright/test';
import { ui } from '../texts';
import { Schema, Schemas, answer, read } from './answer';
import { managePanels } from './manage-panels';
import { locale } from './paths';
import { longDebKey, otherProject } from './seed';

/** The remote member of the walk that the seed does not hold: the one frozen on a release two weeks old. */
const frozenKey = 'debian-security';

const HOUR = 3_600_000;

/** The settings of the virtual repository: the suites and components merged from the remote members, and the defaults. */
const mergedSuites: Schema<'DebSettings'> = {
  architectures: ['amd64', 'arm64'],
  compression: [],
  origin: 'quader',
  suites: ['stable', 'testing', 'oldstable'],
  components: ['main', 'contrib'],
  upstreamKeys: null,
  acceptExpiredKeys: false,
  acceptExpiredReleases: false,
};

/** A time `hours` before `now`, as the API writes it (RFC 3339, seconds). */
function before(now: number, hours: number): string {
  return new Date(now - hours * HOUR).toISOString().replace(/\.\d{3}Z$/, 'Z');
}

/** The real answer of a GET, fetched without the browser's validator so that it has a body to change. */
export async function changeReal<K extends keyof Schemas = never>(route: Route, change: (body: Schema<NoInfer<K>>) => Schema<NoInfer<K>>): Promise<void> {
  if (route.request().method() !== 'GET') return route.fallback();
  const headers = { ...route.request().headers() };
  delete headers['if-none-match'];
  const res = await route.fetch({ headers });
  await answer<K>(route, change(await read<K>(res)), { response: res, headers: { etag: '' } });
}

/**
 * The member list of the virtual Debian repository apt (R-DEB-030, H-727): its local member without a release date, the remote debian
 * whose last merged releases are three hours and two days old, and debian-security, frozen on a release two weeks old. The members, the
 * candidate debian-security, its settings and its stored suite, which the page reads for the suites it offers (Q-UI-128540), and the index
 * state are answered in the browser, since the profile's remotes reach no archive; whether the caller may read the configuration stays the
 * server's. Then its index with a suite that waits for the local member's after a restore
 * (member_withheld, Q-ARCH-1534), one that waits for a newer release of the remote's upstream (member_rollback, Q-DEB-37510) and one that
 * stops at a member whose index does not read (member_invalid, R-DEB-026).
 */
export async function* debMemberDates(page: Page): AsyncGenerator<string> {
  const now = Date.now();
  const repositories = `/api/v1/projects/${otherProject}/repositories`;
  const base = `${repositories}/apt`;
  const repo = (url: URL): boolean => url.pathname === base;
  const index = (url: URL): boolean => url.pathname === `${base}/index`;
  const frozen = (url: URL): boolean => url.pathname === `${repositories}/${frozenKey}`;
  const frozenIndex = (url: URL): boolean => url.pathname === `${repositories}/${frozenKey}/index`;
  const list = (url: URL): boolean => url.pathname === '/api/v1/repositories';
  const members = [longDebKey, 'debian', frozenKey];
  await page.route(repo, (route) =>
    changeReal<'Repository'>(route, (body) => ({
      ...body,
      virtual: {
        ...body.virtual,
        deployTarget: body.virtual?.deployTarget ?? null,
        members,
        effectiveMembers: members.map((key) => ({ key, chain: [] })),
      },
      // The suites merged from the remote members are named, or the page says that nothing of them is served.
      deb: mergedSuites,
    })),
  );
  await page.route(list, (route) =>
    changeReal<'RepositoryList'>(route, (body) => {
      const items = body.items;
      const debian = items.find((r) => r.project === otherProject && r.key === 'debian');
      return debian ? { ...body, items: [...items, { ...debian, key: frozenKey, description: 'security.debian.org, cached.' }] } : body;
    }),
  );
  // The remote debian's own settings under the frozen one's key.
  await page.route(frozen, async (route) => {
    const headers = { ...route.request().headers() };
    delete headers['if-none-match'];
    const res = await route.fetch({ url: route.request().url().replace(`/${frozenKey}`, '/debian'), headers });
    await answer<'Repository'>(route, { ...(await read<'Repository'>(res)), key: frozenKey }, { response: res, headers: { etag: '' } });
  });
  await page.route(frozenIndex, (route) => answer<'IndexState'>(route, { units: [], upstream: [{ unit: 'stable', storedAt: before(now, 14 * 24) }] }));
  const suite = (unit: string, generation: number, members: readonly [string, number][]): Schema<'IndexUnit'> => ({
    unit,
    changeSeq: 2 * generation,
    publishedSeq: 2 * generation,
    generation,
    publishedAt: before(now, 1),
    state: 'current',
    signedBy: ['3F2A0000000000000000000000000000000090C0'],
    deb: { components: ['main', 'contrib'], memberReleases: members.map(([member, hours]) => ({ member, date: before(now, hours) })) },
  });
  const state = {
    units: [
      suite('stable', 41, [
        ['debian', 3],
        [frozenKey, 14 * 24],
      ]),
      suite('testing', 17, [['debian', 2 * 24]]),
      { ...suite('internal', 6, []), changeSeq: 13, publishedSeq: 12, publishedAt: before(now, 9), state: 'failed' as const, reason: `member_withheld: ${longDebKey}` },
      { ...suite('oldstable', 23, []), changeSeq: 47, publishedAt: before(now, 30), state: 'failed' as const, reason: 'member_rollback: debian' },
      { ...suite('experimental', 3, []), changeSeq: 7, publishedAt: before(now, 2), state: 'failed' as const, reason: 'member_invalid: debian' },
    ],
  };
  await page.route(index, (route) => answer<'IndexState'>(route, state));
  const answered = page.waitForResponse((res) => index(new URL(res.url())));
  await page.reload();
  await answered;
  await expect(page.locator('[data-testid="vm-release"]')).toHaveCount(3);
  await expect(page.locator('[data-testid="scope-unnamed"]')).toHaveCount(0);
  yield '';
  const toggle = page.locator('main quader-disclosure button.toggle').filter({ hasText: ui('repo.settings.index-state', locale) });
  await toggle.click();
  await expect(toggle.locator('xpath=ancestor::quader-disclosure[1]').locator('[data-testid="index-state-table"] tbody tr')).toHaveCount(5);
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'index';
  await page.unroute(repo);
  await page.unroute(list);
  await page.unroute(frozen);
  await page.unroute(frozenIndex);
  await page.unroute(index);
}

/**
 * The same repository's index for a holder of `manage` who does not read the configuration (R-API-090): every suite that stops at a member
 * gives its reason without the member's name, one row for each of the six. The index state is answered in the browser.
 */
export async function* debMemberUnnamed(page: Page): AsyncGenerator<string> {
  const now = Date.now();
  const index = (url: URL): boolean => url.pathname === `/api/v1/projects/${otherProject}/repositories/apt/index`;
  const reasons = ['withheld', 'unavailable', 'invalid', 'unverified', 'expired', 'rollback'];
  const units = reasons.map((reason, i): Schema<'IndexUnit'> => ({
    unit: ['stable', 'testing', 'oldstable', 'internal', 'experimental', 'trixie-backports'][i]!,
    changeSeq: 13 + i,
    publishedSeq: 12,
    generation: 6,
    publishedAt: before(now, 9 + i),
    state: 'failed',
    reason: `member_${reason}`,
    signedBy: ['3F2A0000000000000000000000000000000090C0'],
  }));
  await page.route(index, (route) => answer<'IndexState'>(route, { units }));
  yield* managePanels(`${otherProject}/apt`)(page);
  await page.unroute(index);
}
