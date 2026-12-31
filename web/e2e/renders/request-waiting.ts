import { Page, expect } from '@playwright/test';
import { Schema, answer } from './answer';
import { answerNpm, open, tab } from './upstream';

/*
 * The requests of the tab Upstream as each kind of caller sees their examination (remote-curation.md R-CUR-015, Q-CUR-283,
 * api-and-ui.md Q-UI-2152): those who decide see each entry's examination (stored with its verdicts, running, failed because the
 * upstream lacks the name); an asker sees "Waiting for a decision" for an open entry and nothing of its examination, and a
 * decided one with its state and a decline's reason. The answers are the API's for each caller: the asker's carry no examination.
 */

/** The time `minutes` from now, RFC 3339: the answers' times stay relative to the run. */
function at(minutes: number): string {
  return new Date(Date.now() + minutes * 60_000).toISOString();
}

const requestsUrl = (url: URL): boolean => /^\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/delivery-requests$/.test(url.pathname);

function row(over: Partial<Schema<'RemoteDownload'>>): Schema<'RemoteDownload'> {
  return {
    id: 'dl-1',
    name: '',
    version: '',
    index: false,
    origin: 'request',
    state: 'done',
    outcome: 'completed',
    attempts: 1,
    maxAttempts: 5,
    nextAttemptAt: null,
    startedBy: null,
    bulk: null,
    request: null,
    files: 1,
    stored: 1,
    present: 0,
    refused: 0,
    bytes: 48_211,
    occurrences: 1,
    failure: null,
    createdAt: at(-60 * 3),
    startedAt: at(-60 * 3),
    finishedAt: at(-60 * 3 + 1),
    delivery: 'notAllowed',
    progress: null,
    mayAct: false,
    ...over,
  };
}

function entry(over: Partial<Schema<'DeliveryRequest'>>): Schema<'DeliveryRequest'> {
  return {
    id: 'req-x',
    name: '',
    version: null,
    state: 'open',
    askers: [],
    askerCount: 1,
    refusals: 0,
    firstAt: at(-60 * 26),
    lastAt: at(-60 * 3),
    examination: null,
    examined: [],
    examinationRefused: null,
    decidedBy: null,
    decidedAt: null,
    declineReason: null,
    ...over,
  };
}

const sam = { id: null, name: 'Sam Example', note: 'For the release tooling.', askedAt: at(-60 * 3) };

/** What those who decide read: an examination stored, running and failed. */
function decidersEntries(): Schema<'DeliveryRequest'>[] {
  return [
    entry({
      id: 'req-1',
      name: '@gitbeaker/rest',
      askers: [sam],
      examined: [{ version: '43.8.0', fetchedAt: at(-60 * 3), files: 1 }],
      examination: row({ name: '@gitbeaker/rest', version: '43.8.0' }),
    }),
    entry({
      id: 'req-2',
      name: 'date-fns',
      version: '4.1.0',
      askers: [{ ...sam, note: null }],
      examination: row({ name: 'date-fns', version: '4.1.0', state: 'running', outcome: null, stored: 0, bytes: 0, finishedAt: null }),
    }),
    entry({
      id: 'req-3',
      name: '@acme-internal/release-notes-generator',
      askers: [{ ...sam, note: null }],
      examination: row({
        name: '@acme-internal/release-notes-generator',
        version: '',
        state: 'failed',
        outcome: null,
        stored: 0,
        bytes: 0,
        failure: {
          class: 'upstream_not_found',
          side: 'upstream',
          step: 'status',
          code: 'not_found',
          retry: null,
          bound: null,
          received: null,
          expected: null,
          trace: null,
          job: null,
          status: 404,
          upstreamWithheld: false,
          addressWithheld: false,
          continuedFrom: null,
          restarted: null,
          upstreamName: null,
          detail: 'The upstream has no package of this name.',
          attempt: 1,
          at: at(-60 * 2),
        },
      }),
    }),
  ];
}

/** What the asker reads of the same entries and two decided ones: the API answers no examination to them. */
function askersEntries(): Schema<'DeliveryRequest'>[] {
  const me = { id: null, name: null, note: null, askedAt: at(-60 * 3) };
  return [
    entry({ id: 'req-1', name: '@gitbeaker/rest', askers: [{ ...me, note: 'For the release tooling.' }] }),
    entry({ id: 'req-2', name: 'date-fns', version: '4.1.0', askers: [me] }),
    entry({ id: 'req-3', name: '@acme-internal/release-notes-generator', askers: [me] }),
    entry({ id: 'req-5', name: 'axios', version: '1.7.9', state: 'allowed', askers: [me], decidedBy: { id: null, name: 'Priya Example' }, decidedAt: at(-60) }),
    entry({
      id: 'req-6',
      name: 'moment',
      state: 'declined',
      askers: [me],
      decidedBy: { id: null, name: 'Priya Example' },
      decidedAt: at(-30),
      declineReason: 'Use date-fns instead; moment is in maintenance mode.',
    }),
  ];
}

/** The tab with the requests answered for the caller: the deciders' examinations, or the asker's entries without them. */
export async function* requestWaitingWalk(p: Page): AsyncGenerator<string> {
  await answerNpm(p);
  await p.route(requestsUrl, (r) => {
    if (r.request().method() !== 'GET') return r.fallback();
    const mine = new URL(r.request().url()).searchParams.get('mine') === 'true';
    return answer<'DeliveryRequestPage'>(r, { items: mine ? askersEntries() : decidersEntries(), nextCursor: null });
  });
  await open(p, '');
  await expect(p.locator(`${tab} [data-testid="upstream-requests"] li`).first()).toBeVisible();
  yield 'requests';
}
