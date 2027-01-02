import { onTestFinished, vi } from 'vitest';
import { IndexState, IndexStateApi, IndexUnit } from '../../api/index-state-api';
import { ApiError } from '../../api/problem';
import { DEB_FORMAT, GENERIC_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeIndexStateApi } from '../../api/testing/fakes-index-state';
import { LIVE_SLOW_MS } from '../../core/live-refresh';
import { buttonByText, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { INDEX_POLL_INTERVAL_MS, RepositoryIndexState, behindBy, failureReasonText, unitName, unitStateText } from './repository-index-state';

async function render(index?: IndexState, options: { intervalMs?: number; format?: typeof DEB_FORMAT } = {}) {
  const r = await renderScreen(RepositoryIndexState, {
    inputs: { key: 'web/deb-local', format: options.format ?? DEB_FORMAT, intervalMs: options.intervalMs ?? 60_000 },
    setup: (get) => {
      const fake = get(IndexStateApi) as FakeIndexStateApi;
      if (index) fake.index = index;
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
    expect(failureReasonText('member_expired: m')).toContain('is past its Valid-Until: m. If its upstream is an archive');
    expect(failureReasonText('member_rollback: m')).toContain('The upstream of the member m serves a release older than one Quader already took from it. The build goes on once');
    expect(failureReasonText('member_rollback: m')).toContain('take the member out and add it back; if the build fails again, use a new remote repository');
    // The codes alone, as a caller who does not read the configuration gets them.
    expect(failureReasonText('member_unverified')).toBe("A member's release could not be verified against its upstream keys.");
    expect(failureReasonText('member_expired')).toContain("A member's release is past its Valid-Until. The build goes on once");
    expect(failureReasonText('member_rollback')).toContain('The upstream of a member serves a release older than one Quader already took from it.');
    expect(failureReasonText('deb_members_unreadable: m')).toContain('cannot be read with your permissions: m.');
    expect(failureReasonText('member_unavailable')).toContain('A remote member could not be asked');
    expect(failureReasonText('member_unavailable: m')).toContain('The member m could not be asked');
    expect(failureReasonText('member_invalid')).toContain("A member's index could not be read");
    expect(failureReasonText('member_invalid: upstream/debian')).toContain('An index of the member upstream/debian could not be read. If it is a local member, rebuild its indexes');
    expect(failureReasonText('key_too_young')).toContain("this server's clock");
    expect(failureReasonText('member_withheld: m')).toContain('the index of the member m is built again first');
    expect(failureReasonText('member_withheld')).toContain("a member's index is built again first");
    expect(failureReasonText('plain')).toBe('plain');
    expect(unitStateText('failed')).toBe('Failed');
    expect(behindBy(unit('s', { changeSeq: 5, publishedSeq: 9, state: 'current' }))).toBe(0);
  });

  it('R-UI-291 R-RPM-021 a folder whose members are too large together names them with what each adds and says what helps', () => {
    const sentence = (reason: string) => failureReasonText(reason).replaceAll('\u00a0', ' ');
    expect(sentence('members_too_large: rows 268435456, team-a 125829120, shared/team-b 94371840, +3')).toBe(
      'The members of this folder list more together than one folder holds (package entries of 256.0 MiB). Largest first: team-a 120.0 MiB, shared/team-b 90.0 MiB, 3 more. Take a member out of this repository, give the members different folders, or delete packages a member no longer needs.',
    );
    expect(sentence('members_too_large: filelists 4294705152, team-a 4294705153')).toContain('(4.0 GiB for one list of the index). Largest first: team-a 4.0 GiB. Take');
    // The code alone, as a caller who does not read the configuration gets it, and details that read otherwise.
    const unnamed = failureReasonText('members_too_large');
    expect(unnamed).toContain('list more together than one folder holds. Take a member out');
    for (const detail of ['rows', 'rows 1, team-a', 'rows 1, +2', 'team-a 5 MiB']) {
      expect(failureReasonText(`members_too_large: ${detail}`)).toBe(`${unnamed} (${detail})`);
    }
  });

  it('R-UI-291 R-REPO-081 a build without temporary room says whether waiting or the operator helps', () => {
    expect(failureReasonText('spool_busy')).toContain('rebuild the index when fewer uploads run');
    expect(failureReasonText('spool_busy')).toContain('give it more (storage.spool.max_bytes and the volume behind it)');
    expect(failureReasonText('spool_too_small')).toContain('so it cannot be built. An operator has to raise storage.spool.max_bytes');
  });

  it('R-UI-291 R-REPO-081 a build the object store is at fault for says that it follows by itself', () => {
    expect(failureReasonText('store_full')).toBe('The object store is full, so the index cannot be written. It is built by itself once there is room.');
    expect(failureReasonText('store_unavailable')).toBe('The object store does not answer. The index is built by itself once it does.');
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
      inputs: { key: 'web/deb-local', format: DEB_FORMAT },
      setup: (get) => {
        (get(IndexStateApi) as FakeIndexStateApi).failure = new ApiError(503, { code: 'unavailable', detail: 'down' }, null);
      },
    });
    expect(r.root.querySelector('[role="alert"]')).not.toBeNull();
    buttonByText(r.root, 'Retry').click();
    await settle(r.fixture);
    expect(rows(r.root).length).toBe(2);
  });
});
