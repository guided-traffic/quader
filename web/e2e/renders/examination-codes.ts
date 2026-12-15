import { Page, Route, expect } from '@playwright/test';
import { Schema, amend, answer } from './answer';
import { gradedPackage } from './advisories';
import { answerNpm, npmCaps, open, tab } from './upstream';

/*
 * What a request's examination tells, and to whom (remote-curation.md R-CUR-015, Q-CUR-283, Q-CUR-284):
 * - the deciders' requests with each code of a refused examination, which the screen says in the reader's language;
 * - the findings list and a version's tab Vulnerabilities as a decider reads them, with the finding of a version a request's examination
 *   stored in the remote npmjs, and as a reader who decides nothing, to whom the server answers neither the finding nor the version.
 * The render database holds no request, so the answers are given in the browser, each as the server answers that caller.
 */

/** The time `minutes` from now, RFC 3339. */
function at(minutes: number): string {
  return new Date(Date.now() + minutes * 60_000).toISOString();
}

const requestsUrl = (url: URL): boolean => /^\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/delivery-requests$/.test(url.pathname);

function entry(id: string, name: string, examinationRefused: Schema<'DeliveryRequest'>['examinationRefused']): Schema<'DeliveryRequest'> {
  return {
    id,
    name,
    version: null,
    state: 'open',
    askers: [{ id: null, name: 'Sam Example', note: null, askedAt: at(-60 * 3) }],
    askerCount: 1,
    refusals: 0,
    firstAt: at(-60 * 26),
    lastAt: at(-60 * 3),
    examination: null,
    examined: [],
    examinationRefused,
    decidedBy: null,
    decidedAt: null,
    declineReason: null,
  };
}

/** The deciders' requests: one entry per code of a refused examination. */
export async function* refusalCodesWalk(p: Page): AsyncGenerator<string> {
  await answerNpm(p, { caps: (r) => answer<'UpstreamCatalogue'>(r, npmCaps({ openRequests: 5 })) });
  await p.route(requestsUrl, (r) => {
    if (r.request().method() !== 'GET') return r.fallback();
    return answer<'DeliveryRequestPage'>(r, {
      items: [
        entry('req-g', '@acme-internal/release-notes-generator', 'guarded'),
        entry('req-b', '@gitbeaker/rest', 'budget'),
        entry('req-u', 'date-fns', 'upstreamLimit'),
        entry('req-k', 'left-pad', 'blocked'),
        entry('req-q', 'moment', 'queueFull'),
      ],
      nextCursor: null,
    });
  });
  await open(p, '');
  await expect(p.locator(`${tab} [data-testid="request-refused"]`)).toHaveCount(5);
  yield 'refusals';
}

/** The examined version: stored by a request's examination in the remote npmjs and not delivered. */
const examined = { name: '@gitbeaker/rest', version: '43.8.0' } as const;

/**
 * The findings list as a decider reads it, with the finding of the examined version, then as a reader who decides nothing, whose list the
 * server answers without it.
 */
export async function* examinedFindingsWalk(p: Page): AsyncGenerator<string> {
  const list = (url: URL): boolean => url.pathname === '/api/v1/vulnerabilities/findings';
  const decider = (r: Route): Promise<void> =>
    amend<'VulnerabilityFindingList'>(r, (b) => {
      const first = b.items[0];
      if (!first) return b;
      const finding: Schema<'VulnerabilityFinding'> = {
        ...first,
        id: '01933b2a-7c1e-7d10-9a4b-3f0e2c1d0a99',
        repository: `${first.project}/npmjs`,
        format: 'npm',
        ecosystem: 'npm',
        package: examined.name,
        version: examined.version,
        advisory: 'GHSA-4w2v-vmj7-klvd',
        aliases: ['CVE-2026-31337'],
        summary: 'Server-side request forgery through a crafted project path',
        severity: 'critical',
        status: 'needs_triage',
      };
      return { ...b, items: [finding, ...b.items] };
    });
  // The decider's counts include the examined version's critical finding, which needs triage.
  const summary = (url: URL): boolean => url.pathname === '/api/v1/vulnerabilities/summary';
  const counted = (r: Route): Promise<void> =>
    amend<'VulnerabilitySummary'>(r, (b) => ({
      ...b,
      bySeverity: { ...b.bySeverity, critical: b.bySeverity.critical + 1 },
      byKind: { ...b.byKind, vulnerability: b.byKind.vulnerability + 1 },
      needsTriage: b.needsTriage + 1,
      fixAvailable: b.fixAvailable + 1,
    }));
  await p.route(list, decider);
  await p.route(summary, counted);
  await p.reload();
  await expect(p.locator('main quader-vulnerability-report', { hasText: examined.name }).first()).toBeVisible();
  yield 'decider';
  await p.unroute(list, decider);
  await p.unroute(summary, counted);
  await p.reload();
  await expect(p.locator('main quader-vulnerability-report quader-data-table')).toBeVisible();
  yield 'reader';
}

/**
 * A version's tab Vulnerabilities as a decider reads it, with the remote npmjs among its holders, where a request's examination stored it
 * (the seed's version, held in the render database by another repository), then as a reader who decides nothing: where the examination is
 * the only holder, the server answers the version 404, as the package view does.
 */
export async function* examinedVersionWalk(p: Page): AsyncGenerator<string> {
  const report = (url: URL): boolean => url.pathname.endsWith(`/versions/${gradedPackage.version}/vulnerabilities`);
  const version = (url: URL): boolean => url.pathname.endsWith(`/versions/${gradedPackage.version}`);
  // The holder the examination's copy repeats: npmjs stored the same version, so its findings are the first holder's.
  let source = '';
  await p.route(report, (r) =>
    amend<'VulnerabilityVersionReport'>(r, (b) => {
      const first = b.repositories[0];
      if (!first) return b;
      source = first.repository;
      const npmjs = `${first.repository.split('/')[0]}/npmjs`;
      return { ...b, repositories: [...b.repositories, { ...first, repository: npmjs, grade: { ...first.grade, repository: npmjs } }] };
    }),
  );
  const npmjsFindings = (url: URL): boolean =>
    url.pathname === '/api/v1/vulnerabilities/findings' && (url.searchParams.get('repository') ?? '').endsWith('/npmjs');
  await p.route(npmjsFindings, async (r) => {
    const url = new URL(r.request().url());
    const npmjs = url.searchParams.get('repository') ?? '';
    url.searchParams.set('repository', source);
    const response = await r.fetch({ url: url.toString() });
    const body = (await response.json()) as Schema<'VulnerabilityFindingList'>;
    return answer<'VulnerabilityFindingList'>(r, { ...body, items: body.items.map((f) => ({ ...f, repository: npmjs })) });
  });
  await p.reload();
  await expect(p.locator('main quader-package-vulnerabilities')).toBeVisible();
  yield 'decider';
  await p.unroute(report);
  await p.unroute(npmjsFindings);
  const missing = (r: Route): Promise<void> =>
    answer<'Problem'>(r, { type: 'about:blank', title: 'Not Found', status: 404, code: 'not_found', detail: 'The package does not exist.' }, { status: 404 });
  await p.route(version, missing);
  await p.route(report, missing);
  await p.reload();
  yield 'reader';
  await p.unroute(version);
  await p.unroute(report);
}

/** The reader's answers of the version walk: the examined version is answered 404 to who decides nothing. */
export const examinedVersionMissing = [
  { match: /^GET \/api\/v1\/packages\/[^ ]+\/versions\/[^ /]+(\/vulnerabilities)?\S* answered 404$/, why: 'a reader who decides nothing is answered the examined version 404 (Q-CUR-283)' },
];
