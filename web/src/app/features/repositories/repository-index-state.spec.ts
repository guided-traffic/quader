import { onTestFinished, vi } from 'vitest';
import { IndexState, IndexStateApi, IndexUnit } from '../../api/index-state-api';
import { ApiError } from '../../api/problem';
import { DEB_FORMAT, GENERIC_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeIndexStateApi } from '../../api/testing/fakes-index-state';
import { LIVE_SLOW_MS } from '../../core/live-refresh';
import { buttonByText, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { INDEX_POLL_INTERVAL_MS, RepositoryIndexState, behindBy, failureReasonText, unitName, unitStateText } from './repository-index-state';

const JOB = { id: '0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10', kind: 'reindex', state: 'queued' as const, href: '/api/v1/system/jobs/x' };

async function render(
  index?: IndexState,
  options: { canManage?: boolean; intervalMs?: number; format?: typeof DEB_FORMAT; reindexRefusal?: ApiError } = {},
) {
  const r = await renderScreen(RepositoryIndexState, {
    inputs: { key: 'web/deb-local', format: options.format ?? DEB_FORMAT, canManage: options.canManage ?? true, intervalMs: options.intervalMs ?? 60_000 },
    setup: (get) => {
      const fake = get(IndexStateApi) as FakeIndexStateApi;
      if (index) fake.index = index;
      fake.reindexRefusal = options.reindexRefusal ?? null;
    },
  });
  return { r, fake: r.get(IndexStateApi) as FakeIndexStateApi, body: r.root.ownerDocument.body };
}

/** A unit with the numbers of a failed or current build; Debian's member when components are given. */
function unit(name: string, over: Partial<IndexUnit> = {}): IndexUnit {
  return { unit: name, changeSeq: 3, publishedSeq: 2, generation: 1, state: 'failed', ...over };
}

const rows = (root: Element) => [...root.querySelectorAll('tbody tr')];

describe('Repository index state panel', () => {
  it('R-UI-291 shows for each unit its state in words, the change and published numbers, the generation, when it was published and the signing key', async () => {
    const { r } = await render();
    const [stable, testing] = rows(r.root);
    expect(text(stable!)).toContain('stable');
    expect(text(stable!)).toContain('Current');
    expect(stable!.querySelector('.badge')?.classList.contains('ok')).toBe(true);
    expect(stable!.querySelectorAll('td')[2]!.textContent).toContain('42');
    expect(text(r.root.querySelector('caption')!)).toContain('Suites of this repository');
    // The keys that signed by their count, their fingerprints behind the button (R-UI-283).
    expect(text(stable!.querySelector('[data-testid="index-state-signed"]')!).replace('fingerprint', '').trim()).toBe('1 key');
    expect(stable!.querySelector('[data-testid="index-state-signed"] quader-hash-details button')?.getAttribute('aria-label')).toBe('Fingerprints of the keys that signed stable');
    expect(text(r.root.querySelector('tbody')!)).not.toMatch(/[0-9A-F]{12}/);
    expect(text(testing!)).toContain('Waiting for a build');
    expect(text(testing!)).toContain('behind by 1');
    expect(testing!.querySelector('.badge .material-icons')?.getAttribute('aria-hidden')).toBe('true');
    await expectAccessible(r.root);
  });

  it('R-UI-291 R-DEB-014 a failed unit names the reason in words, the member codes of a virtual repository included', async () => {
    const { r } = await render({
      units: [
        unit('stable', { reason: 'no_signing_key' }),
        unit('testing', { reason: 'member_unverified: web/deb-remote' }),
        unit('old', { reason: 'something_new' }),
      ],
    });
    const reasons = [...r.root.querySelectorAll('[data-testid="index-state-reason"]')].map((e) => text(e));
    expect(reasons[0]).toContain('no primary signing key');
    expect(reasons[1]).toContain('could not be verified against its upstream keys: web/deb-remote.');
    expect(reasons[2]).toBe('something_new');
    expect(rows(r.root)[0]!.querySelector('.badge')?.classList.contains('bad')).toBe(true);
  });

  it('R-UI-291 R-DEB-014 R-RPM-021 the member reasons of R-DEB-029 and R-RPM-021 have a sentence each', () => {
    expect(failureReasonText('member_expired: m')).toContain('has expired: m.');
    expect(failureReasonText('member_rollback: m')).toContain('Take the member out and add it back');
    expect(failureReasonText('deb_members_unreadable: m')).toContain('cannot be read with your permissions: m.');
    expect(failureReasonText('member_unavailable')).toContain('The next build tries again.');
    expect(failureReasonText('key_too_young')).toContain("this server's clock");
    expect(failureReasonText('plain')).toBe('plain');
    expect(unitStateText('failed')).toBe('Failed');
    expect(behindBy(unit('s', { changeSeq: 5, publishedSeq: 9, state: 'current' }))).toBe(0);
  });

  it('R-UI-291 R-VULN-056 a suite names the release its codename names with the verdict in the words of a runtime, a dash for an own name', async () => {
    const current = { changeSeq: 1, publishedSeq: 1, generation: 1, state: 'current' as const };
    const { r } = await render({
      units: [
        unit('bookworm', {
          ...current,
          deb: { components: ['main'], release: { product: 'debian', name: 'Debian 12', declared: 'bookworm', state: 'supported', since: null } },
        }),
        unit('bullseye-security', {
          ...current,
          deb: {
            components: ['main'],
            release: { product: 'debian', name: 'Debian 11', declared: 'bullseye-security', state: 'end_of_life', since: '2026-08-31' },
          },
        }),
        unit('internal', { ...current, deb: { components: ['main'] } }),
      ],
    });
    const cells = [...r.root.querySelectorAll('[data-testid="index-state-release"]')];
    expect(text(cells[0]!)).toBe('Debian 12: supported');
    expect(text(cells[1]!)).toBe('Debian 11: end of life since 31.08.2026 (Mon.)');
    expect(cells[1]!.querySelector('.ended')).not.toBeNull();
    expect(cells[0]!.querySelector('.ended')).toBeNull();
    expect(text(cells[2]!)).toBe('–');
    const help = [...r.root.querySelectorAll('thead th')].map((h) => h.textContent ?? '').join(' ');
    expect(help).toContain('End of life');
  });

  it('R-UI-291 a repository without units says so in the words of its format', async () => {
    const { r } = await render({ units: [] });
    expect(text(r.root)).toContain('No suite has packages yet');
  });

  it('R-UI-291 R-APK-022 an apk repository names its units architecture directories with their package counts, in its words also when it has none', async () => {
    const apk = { ...GENERIC_FORMAT, name: 'apk' };
    const { r } = await render(
      { units: [unit('v3.25/main/aarch64', { state: 'current', changeSeq: 2, apk: { packages: 3 } }), unit('v3.25/main/x86_64', { state: 'current', changeSeq: 2, apk: { packages: 12 } })] },
      { format: apk },
    );
    expect(text(r.root.querySelector('caption')!)).toContain('Architecture directories of this repository');
    expect([...r.root.querySelectorAll('thead th')].slice(0, 3).map((th) => text(th))).toEqual(['Directory', 'State', 'Packages']);
    expect(rows(r.root).map((tr) => text(tr.querySelector('th')!))).toEqual(['v3.25/main/aarch64', 'v3.25/main/x86_64']);
    // Each directory with the packages its index lists (R-APK-022).
    expect([...r.root.querySelectorAll('[data-testid="index-state-packages"]')].map((td) => text(td))).toEqual(['3', '12']);
    await expectAccessible(r.root);
    r.fixture.destroy();
    const empty = await render({ units: [] }, { format: apk });
    expect(text(empty.r.root)).toContain('No directory has packages yet');
  });

  it('R-UI-291 a format other than Debian names its units indexes, shows no column of Debian, and names a root without a name the top level', async () => {
    const { r } = await render({ units: [unit('', { state: 'pending' }), unit('el10/x86_64', { state: 'current', changeSeq: 2 })] }, { format: GENERIC_FORMAT });
    expect(text(r.root.querySelector('caption')!)).toContain('Indexes of this repository');
    expect(r.root.querySelector('[data-testid="index-state-release"]')).toBeNull();
    expect(r.root.querySelector('[data-testid="index-state-packages"]')).toBeNull();
    expect([...r.root.querySelectorAll('thead th')].map((h) => h.textContent ?? '').join(' ')).not.toContain('End of life');
    const [top, root] = rows(r.root);
    expect(text(top!.querySelector('th')!)).toBe('Top level');
    expect(top!.querySelector('th')!.getAttribute('translate')).toBeNull();
    expect(root!.querySelector('th')!.getAttribute('translate')).toBe('no');
    expect(unitName(unit('el9'))).toBe('el9');
    await expectAccessible(r.root);
  });

  it('R-UI-291 R-UI-213 while a unit waits for its build the state is read again, and the reads slow to every 30 s once every unit is current', async () => {
    // The waits are what is tested, on the test's clock from the render on, which starts the first: each read comes neither a
    // millisecond early nor late.
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    onTestFinished(() => void vi.useRealTimers());
    const { r, fake } = await render(undefined, { intervalMs: INDEX_POLL_INTERVAL_MS });
    const step = async (ms: number): Promise<void> => {
      await vi.advanceTimersByTimeAsync(ms);
      await settle(r.fixture);
    };
    const reads = () => fake.calls.filter((c) => c === 'state').length;
    const first = reads();
    expect(first).toBe(1);
    await step(INDEX_POLL_INTERVAL_MS - 1);
    expect(reads()).toBe(first);
    await step(1);
    expect(reads()).toBe(first + 1);
    fake.index = { units: fake.index.units.map((u) => ({ ...u, publishedSeq: u.changeSeq, state: 'current' as const })) };
    await step(INDEX_POLL_INTERVAL_MS);
    expect(reads()).toBe(first + 2);
    expect(text(r.root)).not.toContain('Waiting for a build');
    await step(LIVE_SLOW_MS - 1);
    expect(reads()).toBe(first + 2);
    await step(1);
    expect(reads()).toBe(first + 3);
  });

  it('R-UI-291 a failed read shows the error with a retry', async () => {
    const r = await renderScreen(RepositoryIndexState, {
      inputs: { key: 'web/deb-local', format: DEB_FORMAT, canManage: true },
      setup: (get) => {
        (get(IndexStateApi) as FakeIndexStateApi).failure = new ApiError(503, { code: 'unavailable', detail: 'down' }, null);
      },
    });
    expect(r.root.querySelector('[role="alert"]')).not.toBeNull();
    buttonByText(r.root, 'Retry').click();
    await settle(r.fixture);
    expect(rows(r.root).length).toBe(2);
  });

  it('R-UI-291 the rebuild is offered to those who manage, asks first, and links the queued job', async () => {
    const { r, fake, body } = await render();
    fake.reindexJob = JOB;
    buttonByText(r.root, 'Rebuild all indexes').click();
    await settle(r.fixture);
    expect(fake.calls).not.toContain('reindex');
    const confirm = [...body.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Rebuild')!;
    confirm.click();
    await settle(r.fixture);
    expect(fake.calls).toContain('reindex');
    const notice = text(r.root.querySelector('[data-testid="index-state-notice"]')!);
    expect(notice).toContain('The rebuild is queued.');
    expect(notice).toContain(JOB.id);
  });

  it('R-UI-291 a rebuild that meets a queued or running one says so instead of failing', async () => {
    const { r, fake, body } = await render();
    fake.reindexJob = null;
    buttonByText(r.root, 'Rebuild all indexes').click();
    await settle(r.fixture);
    [...body.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Rebuild')!.click();
    await settle(r.fixture);
    expect(text(r.root.querySelector('[data-testid="index-state-notice"]')!)).toContain('already queued or running');
    expect(r.root.querySelector('[role="alert"]')).toBeNull();
  });

  it('R-UI-291 without manage there is no rebuild, and the server is not asked whether it rebuilds', async () => {
    const { r, fake } = await render(undefined, { canManage: false });
    expect(r.root.querySelector('[data-testid="index-state-reindex"]')).toBeNull();
    expect(rows(r.root).length).toBe(2);
    expect(fake.calls).not.toContain('latestReindex');
  });

  it('R-UI-291 R-REPO-016 the rebuild is offered only where the server rebuilds the index: an apk virtual repository has none', async () => {
    const apk = { ...GENERIC_FORMAT, name: 'apk' };
    const refusal = new ApiError(400, { code: 'not_applicable', detail: 'it merges its members at each request' }, null);
    const { r, fake } = await render({ units: [] }, { format: apk, reindexRefusal: refusal });
    expect(fake.calls).toContain('latestReindex');
    expect(r.root.querySelector('[data-testid="index-state-reindex"]')).toBeNull();
    expect(text(r.root)).not.toContain('Rebuilds every index');
    // The refusal is the answer, not an error of the panel.
    expect(r.root.querySelector('[role="alert"]')).toBeNull();
    r.fixture.destroy();
    const offered = await render({ units: [] }, { format: apk });
    expect(offered.r.root.querySelector('[data-testid="index-state-reindex"]')).not.toBeNull();
  });
});
