import { vi } from 'vitest';
import { UpstreamDownloadsApi } from '../../api/upstream-downloads-api';
import { FakeUpstreamDownloadsApi, finishedDownload, runningDownload, waitingQueue } from '../../api/testing/fakes-upstream-downloads';
import { BrowserStorage } from '../../core/storage';
import { expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { DOWNLOADS_CAPABILITY, UpstreamDownloadsButton } from './upstream-downloads-button';
import { HIDDEN_BEFORE_KEY } from './upstream-downloads-panel';
import { subjectOf, subjectTitle, versionWords } from './download-subject';
import { downloadFailure } from '../../api/testing/fakes-remote-downloads';
import { failureSentence } from '../../features/repositories/downloads/download-words';
import { formatTime } from '../time-format';
import { plainText } from '../value-list';

const DIGEST = 'sha256:1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b';

/** Five running downloads, one of each kind a row words differently; each is a unit, an image with all its files one row. */
function running(fake: FakeUpstreamDownloadsApi): void {
  fake.running = [
    runningDownload({ id: 'r-npm', bytes: 150_000_000, total: 300_000_000, bytesPerSecond: 12_897_484, elapsedSeconds: 42.3 }),
    runningDownload({
      id: 'r-deb',
      repository: { project: 'ops', key: 'debian', format: 'deb' },
      name: 'linux-image-amd64',
      version: '6.12.9-1',
      path: 'pool/main/l/linux/linux-image-amd64_6.12.9-1_amd64.deb',
      total: null,
      bytes: 4_194_304,
      bytesPerSecond: null,
      origin: 'mirror',
      by: null,
    }),
    runningDownload({
      id: 'r-blob',
      repository: { project: 'upstream', key: 'docker-hub', format: 'oci' },
      name: 'library/ubuntu',
      version: DIGEST,
      path: `library/ubuntu/_manifests/${DIGEST}`,
      parts: 31,
      total: null,
      origin: 'queue',
      queueOrigin: 'person',
      queueRow: '01937d4d-0000-7000-8000-000000000001',
      by: { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10', name: 'priya' },
    }),
    runningDownload({ id: 'r-bulk', name: '@acme/build-helpers', origin: 'queue', queueOrigin: 'bulk', by: null }),
    runningDownload({
      id: 'r-db',
      repository: { project: 'upstream', key: 'scanner-trivy', format: 'oci' },
      name: 'aquasecurity/trivy-db',
      version: '2',
      origin: 'scanner_database',
      by: null,
    }),
  ];
}

async function open(options: { setup?: (fake: FakeUpstreamDownloadsApi) => void; storage?: BrowserStorage } = {}) {
  const r = await renderScreen(UpstreamDownloadsButton, {
    capabilities: [DOWNLOADS_CAPABILITY],
    providers: options.storage ? [{ provide: BrowserStorage, useValue: options.storage }] : [],
    setup: (get) => {
      get(BrowserStorage).remove('local', HIDDEN_BEFORE_KEY);
      (options.setup ?? running)(get(UpstreamDownloadsApi) as FakeUpstreamDownloadsApi);
    },
  });
  r.root.querySelector<HTMLButtonElement>('button.downloads-button')!.click();
  await settle(r.fixture);
  return { ...r, fake: r.get(UpstreamDownloadsApi) as FakeUpstreamDownloadsApi };
}

const drawer = (): HTMLElement | null => document.querySelector<HTMLElement>('.quader-drawer');
const section = (which: 'running' | 'finished'): HTMLElement => drawer()!.querySelector<HTMLElement>(`[data-testid="upstream-downloads-${which}"]`)!;
const rows = (which: 'running' | 'finished'): HTMLElement[] => [...section(which).querySelectorAll<HTMLElement>('li.dl-row')];
/** The first five rows of a section, for a case that names each. */
const five = (which: 'running' | 'finished'): [HTMLElement, HTMLElement, HTMLElement, HTMLElement, HTMLElement] => {
  const r = rows(which);
  expect(r.length).toBeGreaterThanOrEqual(5);
  return r.slice(0, 5) as [HTMLElement, HTMLElement, HTMLElement, HTMLElement, HTMLElement];
};
const heading = (which: 'running' | 'finished'): string => text(section(which).querySelector('h3')!);
/** The parts of a row's first line of figures, as the dots between them separate them on the screen. */
const figures = (row: HTMLElement): string[] => [...row.querySelectorAll('.dl-facts .figure')].map((c) => text(c));
/** What a figure or a bar says it is: its accessible description, the text of its tooltip (R-UI-300). */
const described = (el: Element): string =>
  (el.getAttribute('aria-describedby') ?? '')
    .split(' ')
    .filter((id) => id !== '')
    .map((id) => text(document.getElementById(id)!))
    .join(' ');
const tips = (row: HTMLElement): string[] => [...row.querySelectorAll('.dl-facts .figure')].map((c) => described(c));
const buttonIn = (root: ParentNode, label: string): HTMLButtonElement | undefined =>
  [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => text(b) === label);

describe('The Downloads panel: what runs', () => {
  it('R-UI-211 R-UI-283 R-UI-300 a running download with a total shows its bar and "of", one without a total an indeterminate bar and its bytes alone, each figure says what it is, an image by digest "by digest" with its digest behind the button', async () => {
    const { root } = await open();
    expect(root.querySelector('button.downloads-button')!.getAttribute('aria-expanded')).toBe('true');
    expect(drawer()!.getAttribute('role') ?? drawer()!.querySelector('[role="dialog"]')?.getAttribute('role')).toBeTruthy();
    expect(heading('running')).toBe('Running (5)');
    const [npm, deb, blob] = five('running');
    const bar = npm.querySelector('progress')!;
    expect(bar.getAttribute('aria-label')).toBe('Progress of left-pad 1.3.0');
    expect(bar.max).toBe(300_000_000);
    expect(bar.getAttribute('aria-valuetext')).toBe('50% of 286.1\u00a0MiB');
    expect(described(bar)).toBe('50% of 286.1 MiB');
    expect(figures(npm)).toEqual(['143.1 MiB of 286.1 MiB', '12.3 MiB/s', '42 s', 'about 12 s left']);
    expect(tips(npm)).toEqual([
      'Downloaded so far: 143.1 MiB of 286.1 MiB',
      'Current speed: 12.3 MiB/s',
      'Running for 42 s',
      'About 12 s left at the current speed',
    ]);
    // Without a total: the bar runs without a value, and nothing says a time left.
    const open2 = deb.querySelector('progress')!;
    expect(open2.hasAttribute('value')).toBe(false);
    expect(described(open2)).toBe('4.0 MiB so far; the whole size is not known yet');
    expect(figures(deb)).toEqual(['4.0 MiB', '–', '2 s']);
    expect(tips(deb)).toEqual(['Downloaded so far: 4.0 MiB. The whole size is not known yet.', 'Current speed: not measured yet', 'Running for 2 s']);
    // The button's glyph is the icon font's word, hidden from assistive technology.
    expect(text(blob.querySelector('.dl-subject')!).replace('fingerprint', '').trim()).toBe('library/ubuntu by digest');
    expect(blob.querySelector('.dl-subject')!.getAttribute('title')).toBe('library/ubuntu by digest');
    expect(blob.querySelector('quader-hash-details button')!.getAttribute('aria-label')).toBe('Checksums of library/ubuntu');
    expect(blob.textContent).not.toContain('sha256:');
    expect(blob.querySelector('progress')!.hasAttribute('value')).toBe(false);
    expect(drawer()!.textContent).not.toContain('_blobs');
    await expectAccessible(drawer()!);
  });

  it('R-UI-211 each origin reads in words, and a queued row links its queue filtered by its name', async () => {
    await open();
    const [npm, deb, blob, bulk, db] = five('running');
    expect(text(npm)).toContain('Client · sam');
    expect(text(deb)).toContain('Mirror pass');
    expect(text(blob)).toContain('priya');
    expect(text(bulk)).toContain('Bulk');
    expect(text(db)).toContain('Vulnerability database');
    const queue = [...blob.querySelectorAll('a')].find((a) => text(a) === 'Show in queue')!;
    expect(queue.getAttribute('href')).toBe('/projects/upstream/repositories/docker-hub/downloads?name=library%2Fubuntu');
    expect([...blob.querySelectorAll('a')].find((a) => text(a) === 'upstream/docker-hub')?.getAttribute('href')).toBe('/projects/upstream/repositories/docker-hub');
    expect([...npm.querySelectorAll('a')].some((a) => text(a) === 'Show in queue')).toBe(false);
  });

  it("R-UI-299 R-REPO-3270 a running download that waits for its turn under the remote's pace says so, before its first file too", async () => {
    await open({
      setup: (f) => {
        f.running = [
          runningDownload({ id: 'r-first', path: '', parts: 0, bytes: 0, total: null, bytesPerSecond: null, origin: 'queue', queueOrigin: 'person', waitsForTurnUntil: '2026-11-24T08:41:00Z' }),
          runningDownload({ id: 'r-reads', name: 'right-pad', resumedBytes: 256 }),
        ];
      },
    });
    const [first, reads] = rows('running') as [HTMLElement, HTMLElement];
    expect(text(first.querySelector('[data-testid="upstream-downloads-turn"]')!)).toBe(
      "Waits for its turn: the repository's settings limit how many requests a minute it sends its upstream.",
    );
    expect(first.querySelector('progress')!.hasAttribute('value')).toBe(false);
    expect(reads.querySelector('[data-testid="upstream-downloads-turn"]')).toBeNull();
    expect(text(reads.querySelector('[data-testid="upstream-downloads-resume"]')!)).toBe('Continues at 256 B');
    await expectAccessible(drawer()!);
  });

  it('R-UI-211 the filter narrows both sections and their headings say how many of how many', async () => {
    const { fixture } = await open({
      setup: (f) => {
        running(f);
        f.finished = [finishedDownload({ id: 'f-1' }), finishedDownload({ id: 'f-2', name: 'react', version: '19.0.0', path: 'react/-/react-19.0.0.tgz' })];
      },
    });
    const field = drawer()!.querySelector<HTMLInputElement>('input[type="search"]')!;
    field.value = 'UBUNTU';
    field.dispatchEvent(new Event('input'));
    await settle(fixture);
    expect(heading('running')).toBe('Running (1 of 5)');
    expect(rows('running')).toHaveLength(1);
    expect(heading('finished')).toBe('Finished (0 of 2)');
    expect(text(section('finished'))).toContain('No download matches the filter.');
    field.value = 'react';
    field.dispatchEvent(new Event('input'));
    await settle(fixture);
    expect(heading('finished')).toBe('Finished (1 of 2)');
  });

  it('R-UI-211 more running than listed says how many more; nothing running says so', async () => {
    const { fixture, fake } = await open({
      setup: (f) => {
        running(f);
        f.runningCount = 145;
      },
    });
    expect(heading('running')).toBe('Running (145)');
    expect(text(section('running'))).toContain('and 140 more running');
    fake.running = [];
    fake.runningCount = null;
    drawer()!.querySelector<HTMLButtonElement>('.drawer-close')!.click();
    await settle(fixture);
    fixture.nativeElement.querySelector('button.downloads-button').click();
    await settle(fixture);
    expect(text(section('running'))).toContain('No download from an upstream is running.');
  });

  // The owner's panel of 2026-11-25 said "No download from an upstream is running" while 206 rows waited for Docker Hub's limit: a queue
  // an upstream's rate limit holds is said above Running, with the upstream, the time and the way to the queue (R-CUR-011, Q-UI-1101).
  it("R-CUR-011 R-UI-211 a queue an upstream's rate limit holds is said above what runs, and leads to its queue", async () => {
    await open({
      setup: (f) => {
        f.waiting = [
          waitingQueue(),
          waitingQueue({ repository: { project: 'web', key: 'npmjs', format: 'npm' }, waiting: 1, upstream: 'registry.npmjs.org', hinted: true }),
          // Q-CUR-325: the host of an upstream that is no preset is withheld from this reader; the line says "the upstream".
          waitingQueue({ repository: { project: 'web', key: 'internal', format: 'npm' }, waiting: 3, upstream: null, hinted: true }),
        ];
      },
    });
    const held = drawer()!.querySelector<HTMLElement>('[data-testid="upstream-downloads-waiting"]')!;
    expect(text(held.querySelector('h3')!)).toBe('Waiting for an upstream (3)');
    const [hub, npm, internal] = [...held.querySelectorAll<HTMLElement>('li.dl-row')];
    expect(text(internal!.querySelector('.dl-wait')!)).toMatch(/3 downloads of web\/internal wait: the upstream limits requests until .+\.$/);
    expect(text(hub!.querySelector('.dl-wait')!)).toMatch(
      /206 downloads of upstream\/docker-hub wait: Docker Hub limits requests; Quader asks again at .+\.$/,
    );
    expect(text(npm!.querySelector('.dl-wait')!)).toMatch(/1 download of web\/npmjs waits: registry\.npmjs\.org limits requests until .+\.$/);
    const queue = [...hub!.querySelectorAll('a')].find((a) => text(a) === 'Show in queue')!;
    expect(queue.getAttribute('href')).toBe('/projects/upstream/repositories/docker-hub/downloads');
    expect(text(section('running'))).toContain('No download from an upstream is running.');
    await expectAccessible(drawer()!);
  });

  it('R-UI-211 the open panel reads the list every pollSeconds and stops when it closes; a failed read keeps the rows and says so', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, fake } = await open();
      const calls = fake.listCalls;
      vi.advanceTimersByTime(2_000);
      await settle(fixture);
      expect(fake.listCalls).toBe(calls + 1);
      fake.failWith = 503;
      vi.advanceTimersByTime(2_000);
      await settle(fixture);
      expect(drawer()!.querySelector('[data-testid="upstream-downloads-refresh-failed"]')?.textContent).toContain(
        'The list could not be refreshed; Quader tries again.',
      );
      expect(rows('running')).toHaveLength(5);
      root.querySelector<HTMLButtonElement>('button.downloads-button')!.click();
      await settle(fixture);
      const closed = fake.listCalls;
      vi.advanceTimersByTime(10_000);
      await settle(fixture);
      expect(fake.listCalls).toBe(closed);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('The Downloads panel: what finished, and Hide all', () => {
  const finished = (f: FakeUpstreamDownloadsApi): void => {
    f.finished = [
      finishedDownload({ id: 'f-ok', finishedAt: '2026-11-24T08:38:05Z', durationSeconds: 72, bytes: 300_000_000, bytesPerSecond: 4_194_304 }),
      finishedDownload({
        id: 'f-net',
        finishedAt: '2026-11-24T08:38:04Z',
        outcome: 'failed',
        // The list answers the queue's reader line (Q-CUR-331): to this reader the host is withheld, so the sentence says "the upstream".
        failure: downloadFailure({
          class: 'network',
          side: 'connection',
          step: 'connect',
          code: 'connection_reset',
          file: `library/ubuntu/_blobs/${DIGEST}`,
          address: null,
          addressWithheld: true,
          status: null,
          excerpt: null,
        }),
      }),
      finishedDownload({
        id: 'f-int',
        finishedAt: '2026-11-24T08:38:03Z',
        outcome: 'failed',
        origin: 'queue',
        queueOrigin: 'person',
        queueRow: '0193a1b2-0000-7000-8000-000000000f03',
        failure: downloadFailure({ class: 'integrity', side: 'upstream', step: 'verify', code: 'digest_mismatch', file: null, status: 200, excerpt: null }),
      }),
      finishedDownload({ id: 'f-can', finishedAt: '2026-11-24T08:38:02Z', outcome: 'cancelled' }),
      finishedDownload({ id: 'f-irr', finishedAt: '2026-11-24T08:38:01Z', outcome: 'interrupted', durationSeconds: 0.4, bytesPerSecond: 7_864_320 }),
    ];
  };

  it('R-UI-212 R-UI-299 each outcome has its badge and words, a failure its sentence, and a duration below one second reads "< 1 s" without an average', async () => {
    const { fake: f } = await open({ setup: finished });
    expect(heading('finished')).toBe('Finished (5)');
    const [ok, net, int, can, irr] = five('finished');
    expect(ok.querySelector('.badge')).toBeNull();
    expect(figures(ok)).toEqual(['286.1 MiB', '1 min 12 s', '4.0 MiB/s']);
    expect(tips(ok)).toEqual(['Downloaded: 286.1 MiB', 'Took 1 min 12 s', 'Average speed: 4.0 MiB/s']);
    expect(text(net.querySelector('.badge.bad')!)).toBe('errorFailed');
    expect(text(net.querySelector('[data-testid="upstream-downloads-why"]')!)).toBe(
      "Quader could not reach the upstream. Check the upstream's address in the repository's settings; an administrator checks the network and the proxy.",
    );
    expect(ok.querySelector('[data-testid="upstream-downloads-why"]')).toBeNull();
    expect(net.querySelector('.badge')!.getAttribute('title')).toBe(`connection_reset at the file library/ubuntu/_blobs/${DIGEST}`);
    expect(int.querySelector('.badge')!.getAttribute('title')).toBe('digest_mismatch');
    expect(text(int.querySelector('[data-testid="upstream-downloads-why"]')!)).toContain('integrity check');
    // One sentence everywhere (Q-CUR-331): the panel says what the tab Downloads says of the same failure.
    for (const [row, d] of [
      [net, f.finished[1]!],
      [int, f.finished[2]!],
    ] as const) {
      const failure = 'failure' in d ? d.failure : null;
      expect(text(row.querySelector('[data-testid="upstream-downloads-why"]')!)).toBe(plainText(failureSentence(failure!)));
    }
    // Show in queue opens the failed run's row on the tab Downloads (R-UI-299).
    const queue = [...int.querySelectorAll('a')].find((a) => text(a) === 'Show in queue')!;
    expect(queue.getAttribute('href')).toContain('&row=0193a1b2-0000-7000-8000-000000000f03');
    expect(text(can.querySelector('.badge')!)).toBe('Cancelled');
    const interrupted = irr.querySelector('.badge.warn')!;
    expect(text(interrupted)).toContain('Interrupted');
    expect(interrupted.getAttribute('title')).toBe('A replica stopped while this download ran.');
    expect(figures(irr)).toEqual(['3.0 MiB', '< 1 s']);
    expect(irr.querySelector('time')).not.toBeNull();
    await expectAccessible(drawer()!);
  });

  it('R-UI-212 Hide all keeps the newest end on this device and hides those rows, a later download shows, Show again brings them back', async () => {
    const { fixture, fake, get } = await open({ setup: finished });
    buttonIn(section('finished'), 'Hide all')!.click();
    await settle(fixture);
    expect(get(BrowserStorage).get('local', HIDDEN_BEFORE_KEY)).toBe('2026-11-24T08:38:05Z');
    expect(rows('finished')).toHaveLength(0);
    expect(text(section('finished'))).toContain('Hidden on this device: 5.');
    expect(text(section('finished'))).not.toContain('No download has finished yet.');
    expect(buttonIn(section('finished'), 'Hide all')).toBeUndefined();

    fake.finished = [finishedDownload({ id: 'f-new', name: 'react', finishedAt: '2026-11-24T08:41:00Z' }), ...fake.finished];
    drawer()!.querySelector<HTMLButtonElement>('.drawer-close')!.click();
    await settle(fixture);
    fixture.nativeElement.querySelector('button.downloads-button').click();
    await settle(fixture);
    expect(rows('finished').map((r) => text(r.querySelector('.dl-name')!))).toEqual(['react']);

    buttonIn(section('finished'), 'Show again')!.click();
    await settle(fixture);
    expect(get(BrowserStorage).get('local', HIDDEN_BEFORE_KEY)).toBeNull();
    expect(rows('finished')).toHaveLength(6);
  });

  it('R-UI-212 without local storage there is no Hide all', async () => {
    const blocked = { available: () => false, get: () => null, set: () => false, remove: () => undefined, entries: () => [] } as unknown as BrowserStorage;
    await open({ setup: finished, storage: blocked });
    expect(rows('finished')).toHaveLength(5);
    expect(buttonIn(section('finished'), 'Hide all')).toBeUndefined();
  });

  it('R-UI-212 empty sections say that nothing runs and nothing has finished, and the foot links the manual', async () => {
    await open({ setup: () => undefined });
    expect(text(section('running'))).toContain('No download from an upstream is running.');
    expect(text(section('finished'))).toContain('No download has finished yet.');
    const about = [...drawer()!.querySelectorAll('a')].find((a) => text(a) === 'About this list')!;
    expect(about.getAttribute('href')).toBe('/docs/operate/monitor#downloads-from-upstreams');
  });
});

describe('The Downloads panel: what a row names', () => {
  const of = (format: string, d: { name: string; version: string; path: string }) => ({ ...d, repository: { format } });
  const COMMIT = '4c5d'.repeat(10);

  it('R-UI-211 R-UI-283 a row is named by its package and version, an image by digest "by digest", a file of no package by the image it is part of; a hash never', () => {
    expect(subjectOf(of('npm', { name: 'left-pad', version: '1.3.0', path: 'left-pad/-/left-pad-1.3.0.tgz' }))).toEqual({ name: 'left-pad', detail: '1.3.0', hash: null });
    const image = subjectOf(of('oci', { name: 'library/ubuntu', version: DIGEST, path: `library/ubuntu/_manifests/${DIGEST}` }));
    expect(image).toMatchObject({ name: 'library/ubuntu', detail: 'by digest', hash: { value: DIGEST } });
    const blob = of('oci', { name: '', version: '', path: `library/redis/_blobs/${DIGEST}` });
    expect(subjectOf(blob)).toMatchObject({ name: 'Part of image library/redis', detail: '', hash: { value: DIGEST } });
    expect(subjectTitle(blob)).toBe('Part of image library/redis');
    // A file of no package with a name of its own keeps it, and its path is the title.
    const file = of('deb', { name: '', version: '', path: 'pool/main/o/openssl/openssl_3.5.4-1_amd64.deb' });
    expect(subjectOf(file)).toEqual({ name: 'openssl_3.5.4-1_amd64.deb', detail: '', hash: null });
    expect(subjectTitle(file)).toBe(file.path);
  });

  it('R-UI-211 R-UI-283 a version that is a commit reads by what names it, with the hash apart; the same digits of another format are its version', () => {
    const date = '2026-12-03T10:00:00Z';
    const cases: readonly [format: string, facts: Omit<Parameters<typeof versionWords>[1], 'version'>, text: string][] = [
      ['huggingface', { refs: [{ name: 'main', kind: 'branch' }, { name: 'v1.0', kind: 'tag' }], committedAt: date }, 'main, v1.0'],
      ['huggingface', { refs: [{ name: 'main', kind: 'former' }], committedAt: date }, 'formerly main'],
      ['huggingface', { committedAt: date }, `Commit from ${formatTime(date, { part: 'stamp' })}`],
      ['huggingface', {}, 'Commit'],
      ['oci', {}, 'Commit tag'],
    ];
    for (const [format, facts, words] of cases) {
      expect(versionWords(format, { version: COMMIT, ...facts }), `${format} ${words}`).toMatchObject({ text: words, hash: { value: COMMIT } });
    }
    expect(versionWords('npm', { version: COMMIT })).toEqual({ text: COMMIT, hash: null });
    expect(versionWords('huggingface', { version: 'main' })).toEqual({ text: 'main', hash: null });
    expect(subjectTitle({ ...of('huggingface', { name: 'acme/support-chat', version: COMMIT, path: '' }), refs: [{ name: 'main', kind: 'branch' }] })).toBe('acme/support-chat main');
  });
});
