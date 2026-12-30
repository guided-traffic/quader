import { onTestFinished, vi } from 'vitest';
import { IndexState, IndexStateApi } from '../../api/index-state-api';
import { ApiError } from '../../api/problem';
import { DEB_FORMAT, RPM_FORMAT } from '../../api/testing/fakes-catalog';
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

const FINGERPRINT = '6A3F0C1E9B2D4F8A7C5E1D3B9F0A2C4E6B8D0F12';
const ROOTS: IndexState = {
  units: [],
  upstream: [
    {
      unit: '10/AppStream/x86_64/os',
      publishedAt: '2026-12-20T04:10:00Z',
      storedAt: '2026-12-20T05:00:00Z',
      rpm: {
        revision: '1797739800',
        refusal: {
          since: '2026-12-27T06:10:00Z',
          code: 'rpm_upstream_signature_invalid',
          detail: `No key verifies it; the signature names the key ${FINGERPRINT}.`,
          keys: [FINGERPRINT, '6B8D0F126A3F0C1E'],
        },
      },
    },
    { unit: '10/BaseOS/x86_64/os', storedAt: '2026-12-27T06:11:00Z', rpm: { revision: '10-stream' } },
    {
      unit: '',
      storedAt: '2026-12-27T06:12:00Z',
      rpm: { revision: '', refusal: { since: '2026-12-27T07:00:00Z', code: 'upstream_error', detail: 'repomd.xml is not XML.', keys: [] } },
    },
  ],
};

async function render(index: IndexState, failure: ApiError | null = null, format = DEB_FORMAT) {
  const r = await renderScreen(RepositoryUpstreamIndex, {
    inputs: { key: 'web/remote', format },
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

  it('R-UI-291 R-RPM-017 names each folder of an RPM remote with its revision, its last change and why newer metadata was refused', async () => {
    const { r } = await render(ROOTS, null, RPM_FORMAT);
    expect([...r.root.querySelectorAll('thead th')].map((h) => text(h).replace(/info$/, ''))).toEqual(['Folder', 'Revision', 'Last change', 'State']);
    expect([...r.root.querySelectorAll('tbody th')].map((h) => text(h))).toEqual(['10/AppStream/x86_64/os', '10/BaseOS/x86_64/os', 'Top level']);
    const cells = (n: number) => [...r.root.querySelectorAll(`tbody tr td:nth-of-type(${n})`)];
    expect(cells(1).map((c) => c.querySelector('time')?.getAttribute('datetime') ?? text(c))).toEqual(['2026-12-20T04:10:00Z', '10-stream', '–']);
    const [refused, accepted, unusable] = cells(3) as [Element, Element, Element];
    expect(text(accepted)).toContain('Accepted');
    expect(text(refused)).toContain('Update refused');
    expect(text(refused)).toContain('add it to the upstream keys');
    expect(refused.querySelector('time')!.getAttribute('datetime')).toBe('2026-12-27T06:10:00Z');
    expect(text(unusable)).toContain('cannot be used');
    expect(unusable.querySelector('quader-hash-details')).toBeNull();
    // The keys are a detail (R-UI-283): behind the button, a key ID named as one.
    expect(text(refused.querySelector('.reason')!)).not.toContain(FINGERPRINT);
    refused.querySelector<HTMLElement>('quader-hash-details button')!.click();
    await settle(r.fixture);
    expect([...document.querySelectorAll('.hash-facts dt')].map((t) => text(t))).toEqual(['Fingerprint', 'Key ID']);
    expect(text(document.querySelector('.hash-facts')!)).toContain(FINGERPRINT);
    await expectAccessible(r.root);
  });

  it('R-UI-291 R-RPM-017 names a folder whose upstream went back to an older state, after a refusal where both stand', async () => {
    const wentBack = { since: '2026-12-26T18:00:00Z', newest: '2026-12-25T04:10:00Z' };
    const [refused, plain] = ROOTS.upstream!;
    const index = { units: [], upstream: [plain!, refused!].map((u) => ({ ...u, rpm: { ...u.rpm!, wentBack } })) };
    const { r } = await render(index, null, RPM_FORMAT);
    const [back, both] = [...r.root.querySelectorAll('[data-testid="upstream-index-state"]')] as [Element, Element];
    expect([...back.querySelectorAll('.badge')].map((b) => text(b))).toEqual(['historyOlder than before']);
    expect(text(back)).toContain('went back to an older state, which clients get now');
    expect([...back.querySelectorAll('time')].map((t) => t.getAttribute('datetime'))).toEqual([wentBack.since, wentBack.newest]);
    expect([...both.querySelectorAll('.badge')].map((b) => text(b))).toEqual(['errorUpdate refused', 'historyOlder than before']);
    expect(text(r.root)).not.toContain('Accepted');
    await expectAccessible(r.root);
  });

  it('R-UI-291 only a format whose remotes name what they hold has words for it', () => {
    expect(upstreamWords('deb')).not.toBeNull();
    expect(upstreamWords('rpm')).not.toBeNull();
    expect(upstreamWords('apk')).toBeNull();
    expect(upstreamWords(undefined)).toBeNull();
  });
});
