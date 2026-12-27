import { onTestFinished, vi } from 'vitest';
import { IndexState, IndexStateApi } from '../../api/index-state-api';
import { ApiError } from '../../api/problem';
import { DEB_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeIndexStateApi } from '../../api/testing/fakes-index-state';
import { LIVE_SLOW_MS } from '../../core/live-refresh';
import { buttonByText, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { RepositoryUpstreamIndex, upstreamWords } from './repository-upstream-index';

const HELD: IndexState = {
  units: [],
  upstream: [
    {
      unit: 'bookworm',
      publishedAt: '2026-12-12T09:31:00Z',
      storedAt: '2026-12-27T06:10:00Z',
      release: { product: 'debian', name: 'Debian 12', declared: 'bookworm', state: 'supported', since: null },
    },
    {
      unit: 'bullseye',
      publishedAt: '2026-08-31T10:00:00Z',
      storedAt: '2026-12-27T06:11:00Z',
      release: { product: 'debian', name: 'Debian 11', declared: 'bullseye', state: 'end_of_life', since: '2026-08-31' },
    },
    { unit: '', storedAt: '2026-12-27T06:12:00Z' },
  ],
};

async function render(index: IndexState, failure: ApiError | null = null) {
  const r = await renderScreen(RepositoryUpstreamIndex, {
    inputs: { key: 'web/deb-remote', format: DEB_FORMAT },
    setup: (get) => {
      const fake = get(IndexStateApi) as FakeIndexStateApi;
      fake.index = index;
      fake.failure = failure;
    },
  });
  return { r, fake: r.get(IndexStateApi) as FakeIndexStateApi };
}

describe('Suites a remote repository holds', () => {
  it('R-UI-291 R-DEB-014 names each suite with its release and the end of life, the upstream\'s date and when it was stored', async () => {
    const { r } = await render(HELD);
    expect([...r.root.querySelectorAll('thead th')].map((h) => text(h).replace(/info$/, ''))).toEqual(['Suite', 'End of life', 'Published', 'Stored']);
    expect([...r.root.querySelectorAll('tbody th')].map((h) => text(h))).toEqual(['bookworm', 'bullseye', 'Top level']);
    const cells = [...r.root.querySelectorAll('[data-testid="upstream-index-release"]')];
    expect(cells.map((c) => text(c))).toEqual(['Debian 12: supported', 'Debian 11: end of life since 31.08.2026 (Mon.)', '–']);
    expect(cells.map((c) => c.querySelector('.ended') !== null)).toEqual([false, true, false]);
    expect([...r.root.querySelectorAll('tbody time')].map((t) => t.getAttribute('datetime'))).toEqual([
      '2026-12-12T09:31:00Z',
      '2026-12-27T06:10:00Z',
      '2026-08-31T10:00:00Z',
      '2026-12-27T06:11:00Z',
      '2026-12-27T06:12:00Z',
    ]);
    await expectAccessible(r.root);
  });

  it('R-UI-291 a remote that has fetched nothing says so, and a failed read is told and read again', async () => {
    const { r } = await render({ units: [], upstream: [] });
    expect(text(r.root)).toContain('No suite has been fetched yet');
    r.fixture.destroy();
    const failed = await render(HELD, new ApiError(503, { code: 'unavailable', detail: 'database' }, null));
    expect(failed.r.root.querySelector('table')).toBeNull();
    buttonByText(failed.r.root, 'Retry').click();
    await settle(failed.r.fixture);
    expect(failed.r.root.querySelectorAll('tbody tr')).toHaveLength(3);
  });

  it('R-UI-213 R-UI-291 a suite fetched while the page is open shows without a reload', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    onTestFinished(() => void vi.useRealTimers());
    const { r, fake } = await render({ units: [], upstream: [] });
    fake.index = HELD;
    await vi.advanceTimersByTimeAsync(LIVE_SLOW_MS);
    await settle(r.fixture);
    expect(r.root.querySelectorAll('tbody tr')).toHaveLength(3);
  });

  it('R-UI-291 only a format whose remotes name what they hold has words for it', () => {
    expect(upstreamWords('deb')).not.toBeNull();
    expect(upstreamWords('rpm')).toBeNull();
    expect(upstreamWords(undefined)).toBeNull();
  });
});
