import { Page, expect } from '@playwright/test';
import { Schema, amend, answer, read } from './answer';
import { at, bulk, bulkUrl, bulksUrl, failure, listUrl, listed, noRange, readBy, row, rowUrl, rowsOfTab, whoReads, whole } from './downloads';
import { model, modelCommits } from './models';

/**
 * A model its upstream has under another name now (formats/huggingface.md R-HF-014, remote-curation.md R-CUR-011). The seed's stub of the
 * Hub renames nothing: the current name and the queue's rows are answered in the browser as the server answers them. Nothing is changed
 * on the server.
 */

type Row = Schema<'RemoteDownload'>;

const former = 'acme/support-chat-small';
const current = 'acme-assist/support-chat-small';
const BULK = '0193a1b2-0000-7000-8000-0000000000d0';
const id = (n: number): string => `0193a1b2-0000-7000-8000-000000000d${String(n).padStart(2, '0')}`;
const priya = { id: '0193a1b2-0000-7000-8000-0000000000aa', name: 'Priya Raman' };
/** The branches and tags the rows are told by. */
const names = ['main', 'v1.1', 'v1.0', 'quantized'];
const commit = '8f1c2a94d07be35861c4f09a7d2e6b518c3f4a70';

const renamed = failure({
  class: 'upstream_unexpected',
  code: 'upstream_package_renamed',
  retry: { decision: 'none', reason: 'repeats', at: null },
  address: `https://huggingface.co/api/models/${former}/revision/${commit}`,
  status: 200,
  trace: '5b8aa5a2d2c872e8321cf37308d69df2',
  job: '0193a1b2-0000-7000-8000-00000000d001',
  exchanges: [
    { role: 'plan', method: 'GET', address: `https://huggingface.co/api/models/${former}/revision/${commit}`, status: 200, contentType: 'application/json', received: 0, expected: null, ms: 214, answeredHost: null },
  ],
  detail: `The upstream moved the model "${former}" to the name "${current}"; ask for it by that name. Another attempt ends the same.`,
  at: at(-6),
});

/**
 * One row says that the model has another name, its three others were not tried, and another model's downloads went on: of a commit that
 * branches and tags name, of one a branch named before, and of one nothing names, which reads by its date (R-UI-283).
 */
function rows(): Row[] {
  const held = { name: 'acme/ticket-embeddings', origin: 'client', state: 'done', outcome: 'completed', attempts: 1, files: 6, stored: 6, bytes: 438_304_768 } as const;
  const hash = (four: string): string => four.repeat(10);
  const of = { name: former, origin: 'bulk', bulk: BULK, createdAt: at(-7), finishedAt: at(-6) } as const;
  return [
    row({ id: id(5), name: 'acme/ticket-embeddings', version: names[3]!, origin: 'person', startedBy: priya, state: 'running', attempts: 1, startedAt: at(-2) }),
    row({ ...of, id: id(1), version: names[0]!, state: 'failed', attempts: 1, failure: renamed }),
    ...names.slice(1).map((version, i) =>
      row({ ...of, id: id(i + 2), version, state: 'done', outcome: 'skipped', failure: { ...renamed, attempt: 0, file: null } }),
    ),
    row({ id: id(6), name: 'acme/ticket-embeddings', version: names[2]!, origin: 'person', startedBy: priya, state: 'done', outcome: 'completed', attempts: 1, files: 6, stored: 6, bytes: 438_304_768, finishedAt: at(-9) }),
    row({ ...held, id: id(7), version: hash('1b2c'), refs: [{ name: 'main', kind: 'branch' }, { name: 'v1.2', kind: 'tag' }], committedAt: at(-60 * 24), finishedAt: at(-10) }),
    row({ ...held, id: id(8), version: hash('2c3d'), refs: [{ name: 'main', kind: 'former' }], committedAt: at(-60 * 24 * 9), finishedAt: at(-11) }),
    row({ ...held, id: id(9), version: hash('3d4e'), committedAt: at(-60 * 24 * 20), finishedAt: at(-12) }),
  ];
}

const run: Schema<'RemoteDownloadBulk'> = {
  ...bulk,
  id: BULK,
  subject: former,
  state: 'done',
  bounds: noRange,
  versionsFound: 4,
  versionsQueued: 4,
  failure: renamed,
  createdAt: at(-7),
  finishedAt: at(-6),
  rows: { failed: 1, done: 3 },
};

/** The tab Downloads after such a run, then the run's own rows under its line. */
export async function* downloadsRenamedWalk(p: Page): AsyncGenerator<string> {
  await expect(p.locator('main quader-remote-downloads [data-testid="download-rows"]')).toBeVisible();
  const who = await whoReads(p, 'Hugging Face');
  const all = rows();
  await p.route(listUrl, (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const only = new URL(route.request().url()).searchParams.get('bulk');
    const items = all.filter((r) => only === null || r.bulk === only);
    const count = (s: Row['state']): number => items.filter((r) => r.state === s).length;
    return answer<'RemoteDownloadPage'>(route, {
      items: items.map(listed).map((r) => readBy(r, who)),
      nextCursor: null,
      counts: { waiting: 0, running: count('running'), failed: count('failed'), done: count('done') },
      limit: null,
    });
  });
  await p.route(rowUrl, (route) => {
    const r = all.find((x) => x.id === new URL(route.request().url()).pathname.split('/').at(-1));
    return r && route.request().method() === 'GET' ? answer<'RemoteDownload'>(route, readBy(whole(r), who)) : route.fallback();
  });
  await p.route(bulkUrl, (route) => answer<'RemoteDownloadBulk'>(route, readBy(run, who)));
  await p.route(bulksUrl, (route) => answer<'RemoteDownloadBulkPage'>(route, { items: [readBy(run, who)], nextCursor: null }));
  await p.reload();
  await expect(p.locator(rowsOfTab)).toHaveCount(all.length);
  yield '';
  await p.goto(`${new URL(p.url()).pathname}?bulk=${BULK}`);
  await expect(p.locator('main [data-testid="download-bulk"] h2')).toBeVisible();
  await expect(p.locator(rowsOfTab)).toHaveCount(names.length);
  yield 'bulk';
  await p.unrouteAll({ behavior: 'ignoreErrors' });
}

/** A renamed model's page names the current name under **Package details**: as text, then as a link where its remote holds that model. */
export async function* modelRenamed(page: Page): AsyncGenerator<string> {
  const moved = 'acme-assist/support-chat-1b';
  await page.route(`**/api/v1/packages/*/versions/${modelCommits.former}`, (route) =>
    amend<'PackageVersion'>(route, (body) => ({ ...body, metadata: { ...body.metadata, movedTo: moved } })),
  );
  await page.reload();
  const fact = page.locator('main [data-testid="model-moved"]');
  await expect(fact).toContainText(moved);
  yield '';
  await page.route(
    (url) => url.pathname === '/api/v1/packages' && url.searchParams.getAll('name').includes(moved),
    async (route) => {
      const url = new URL(route.request().url());
      url.searchParams.set('name', model.id);
      const held = await read<'PackageList'>(await route.fetch({ url: url.href }));
      await answer<'PackageList'>(route, { ...held, items: held.items.map((i) => ({ ...i, name: moved, key: moved })) });
    },
  );
  await page.reload();
  await expect(fact.locator('a')).toHaveText(moved);
  yield 'held';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}
