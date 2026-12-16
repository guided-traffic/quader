import { onTestFinished, vi } from 'vitest';
import { DebApi, DebIndexState } from '../../api/deb-api';
import { ApiError } from '../../api/problem';
import { FakeDebApi } from '../../api/testing/fakes-deb';
import { LIVE_SLOW_MS } from '../../core/live-refresh';
import { buttonByText, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { DEB_INDEX_POLL_INTERVAL_MS, DebIndexStatePanel, behindBy, failureReasonText, suiteStateText } from './deb-index-state';

const JOB = { id: '0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10', kind: 'reindex', state: 'queued' as const, href: '/api/v1/system/jobs/x' };

async function render(index?: DebIndexState, options: { canManage?: boolean; intervalMs?: number } = {}) {
  const r = await renderScreen(DebIndexStatePanel, {
    inputs: { key: 'web/deb-local', canManage: options.canManage ?? true, intervalMs: options.intervalMs ?? 60_000 },
    setup: (get) => {
      const fake = get(DebApi) as FakeDebApi;
      if (index) fake.index = index;
    },
  });
  return { r, fake: r.get(DebApi) as FakeDebApi, body: r.root.ownerDocument.body };
}

const rows = (root: Element) => [...root.querySelectorAll('tbody tr')];

describe('Debian index state panel', () => {
  it('R-DEB-014 shows for each suite its state in words, the change and published numbers, the generation, the release date and the signing key', async () => {
    const { r } = await render();
    const [stable, testing] = rows(r.root);
    expect(text(stable!)).toContain('stable');
    expect(text(stable!)).toContain('Current');
    expect(stable!.querySelector('.badge')?.classList.contains('ok')).toBe(true);
    expect(stable!.querySelectorAll('td')[2]!.textContent).toContain('42');
    // The keys that signed by their count, their fingerprints behind the button (R-UI-283).
    expect(text(stable!.querySelector('[data-testid="deb-index-signed"]')!).replace('fingerprint', '').trim()).toBe('1 key');
    expect(stable!.querySelector('[data-testid="deb-index-signed"] quader-hash-details button')?.getAttribute('aria-label')).toBe('Fingerprints of the keys that signed stable');
    expect(text(r.root.querySelector('tbody')!)).not.toMatch(/[0-9A-F]{12}/);
    expect(text(testing!)).toContain('Waiting for a build');
    expect(text(testing!)).toContain('behind by 1');
    expect(testing!.querySelector('.badge .material-icons')?.getAttribute('aria-hidden')).toBe('true');
    await expectAccessible(r.root);
  });

  it('R-DEB-014 a failed suite names the reason in words, the member codes of a virtual repository included', async () => {
    const { r } = await render({
      suites: [
        { distribution: 'stable', components: [], changeSeq: 3, publishedSeq: 2, generation: 1, state: 'failed', reason: 'no_signing_key' },
        { distribution: 'testing', components: [], changeSeq: 3, publishedSeq: 2, generation: 1, state: 'failed', reason: 'member_unverified: web/deb-remote' },
        { distribution: 'old', components: [], changeSeq: 3, publishedSeq: 2, generation: 1, state: 'failed', reason: 'something_new' },
      ],
    });
    const reasons = [...r.root.querySelectorAll('[data-testid="deb-index-reason"]')].map((e) => text(e));
    expect(reasons[0]).toContain('no primary signing key');
    expect(reasons[1]).toContain('could not be verified against its upstream keys: web/deb-remote.');
    expect(reasons[2]).toBe('something_new');
    expect(rows(r.root)[0]!.querySelector('.badge')?.classList.contains('bad')).toBe(true);
  });

  it('R-DEB-014 the member reasons of R-DEB-029 have a sentence each', () => {
    expect(failureReasonText('member_expired: m')).toContain('has expired: m.');
    expect(failureReasonText('member_rollback: m')).toContain('Take the member out and add it back');
    expect(failureReasonText('deb_members_unreadable: m')).toContain('cannot be read with your permissions: m.');
    expect(failureReasonText('plain')).toBe('plain');
    expect(suiteStateText('failed')).toBe('Failed');
    expect(behindBy({ distribution: 's', components: [], changeSeq: 5, publishedSeq: 9, generation: 1, state: 'current' })).toBe(0);
  });

  it('R-DEB-014 R-VULN-056 a suite names the release its codename names with the verdict in the words of a runtime, a dash for an own name', async () => {
    const suite = { components: ['main'], changeSeq: 1, publishedSeq: 1, generation: 1, state: 'current' as const };
    const { r } = await render({
      suites: [
        { ...suite, distribution: 'bookworm', release: { product: 'debian', name: 'Debian 12', declared: 'bookworm', state: 'supported', since: null } },
        {
          ...suite,
          distribution: 'bullseye-security',
          release: { product: 'debian', name: 'Debian 11', declared: 'bullseye-security', state: 'end_of_life', since: '2026-08-31' },
        },
        { ...suite, distribution: 'internal' },
      ],
    });
    const cells = [...r.root.querySelectorAll('[data-testid="deb-index-release"]')];
    expect(text(cells[0]!)).toBe('Debian 12: supported');
    expect(text(cells[1]!)).toBe('Debian 11: end of life since 31.08.2026 (Mon.)');
    expect(cells[1]!.querySelector('.ended')).not.toBeNull();
    expect(cells[0]!.querySelector('.ended')).toBeNull();
    expect(text(cells[2]!)).toBe('–');
    const help = [...r.root.querySelectorAll('thead th')].map((h) => h.textContent ?? '').join(' ');
    expect(help).toContain('End of life');
  });

  it('R-DEB-014 a repository without suites says so', async () => {
    const { r } = await render({ suites: [] });
    expect(text(r.root)).toContain('No suite has packages yet');
  });

  it('R-DEB-014 R-UI-213 while a suite waits for its build the state is read again, and the reads slow to every 30 s once every suite is current', async () => {
    // The waits are what is tested, on the test's clock from the render on, which starts the first: each read comes neither a
    // millisecond early nor late.
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    onTestFinished(() => void vi.useRealTimers());
    const { r, fake } = await render(undefined, { intervalMs: DEB_INDEX_POLL_INTERVAL_MS });
    const step = async (ms: number): Promise<void> => {
      await vi.advanceTimersByTimeAsync(ms);
      await settle(r.fixture);
    };
    const reads = () => fake.calls.filter((c) => c === 'indexState').length;
    const first = reads();
    expect(first).toBe(1);
    await step(DEB_INDEX_POLL_INTERVAL_MS - 1);
    expect(reads()).toBe(first);
    await step(1);
    expect(reads()).toBe(first + 1);
    fake.index = { suites: fake.index.suites.map((s) => ({ ...s, publishedSeq: s.changeSeq, state: 'current' as const })) };
    await step(DEB_INDEX_POLL_INTERVAL_MS);
    expect(reads()).toBe(first + 2);
    expect(text(r.root)).not.toContain('Waiting for a build');
    await step(LIVE_SLOW_MS - 1);
    expect(reads()).toBe(first + 2);
    await step(1);
    expect(reads()).toBe(first + 3);
  });

  it('R-DEB-014 a failed read shows the error with a retry', async () => {
    const r = await renderScreen(DebIndexStatePanel, {
      inputs: { key: 'web/deb-local', canManage: true },
      setup: (get) => {
        (get(DebApi) as FakeDebApi).failure = new ApiError(503, { code: 'unavailable', detail: 'down' }, null);
      },
    });
    expect(r.root.querySelector('[role="alert"]')).not.toBeNull();
    buttonByText(r.root, 'Retry').click();
    await settle(r.fixture);
    expect(rows(r.root).length).toBe(2);
  });

  it('R-DEB-014 the rebuild is offered to those who manage, asks first, and links the queued job', async () => {
    const { r, fake, body } = await render();
    fake.reindexJob = JOB;
    buttonByText(r.root, 'Rebuild all indexes').click();
    await settle(r.fixture);
    expect(fake.calls).not.toContain('reindex');
    const confirm = [...body.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Rebuild')!;
    confirm.click();
    await settle(r.fixture);
    expect(fake.calls).toContain('reindex');
    const notice = text(r.root.querySelector('[data-testid="deb-index-notice"]')!);
    expect(notice).toContain('The rebuild is queued.');
    expect(notice).toContain(JOB.id);
  });

  it('R-DEB-014 a rebuild that meets a queued or running one says so instead of failing', async () => {
    const { r, fake, body } = await render();
    fake.reindexJob = null;
    buttonByText(r.root, 'Rebuild all indexes').click();
    await settle(r.fixture);
    [...body.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Rebuild')!.click();
    await settle(r.fixture);
    expect(text(r.root.querySelector('[data-testid="deb-index-notice"]')!)).toContain('already queued or running');
    expect(r.root.querySelector('[role="alert"]')).toBeNull();
  });

  it('R-DEB-014 without manage there is no rebuild', async () => {
    const { r } = await render(undefined, { canManage: false });
    expect(r.root.querySelector('[data-testid="deb-reindex"]')).toBeNull();
    expect(rows(r.root).length).toBe(2);
  });
});
