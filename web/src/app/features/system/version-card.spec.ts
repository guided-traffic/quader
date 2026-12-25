import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { sampleInfo, sampleReleaseCheck } from '../../api/testing/fakes';
import { ReleaseCheck, SystemInfo } from '../../api/system-api';
import { seriousViolations } from '../../testing/axe';
import { VersionCard } from './version-card';

const NEWEST = { version: 'v0.400.0', releasedAt: '2026-12-25T07:42:26Z', notesUrl: 'https://github.com/guided-traffic/quader/releases/tag/v0.400.0' };
const RUNNING = { version: 'v0.399.10', builtAt: '2026-12-24T18:02:11Z', revision: '4f1c2a9e0d7b4f1c2a9e0d7b4f1c2a9e0d7b4f1c' };

async function render(check: Partial<ReleaseCheck> | undefined, info: Partial<SystemInfo> = {}, loading = false) {
  await TestBed.configureTestingModule({ imports: [VersionCard], providers: [provideRouter([])] }).compileComponents();
  const fixture = TestBed.createComponent(VersionCard);
  fixture.componentRef.setInput('info', sampleInfo(info));
  fixture.componentRef.setInput('check', check && sampleReleaseCheck({ running: RUNNING, newest: NEWEST, ...check }));
  fixture.componentRef.setInput('loading', loading);
  await fixture.whenStable();
  const root = fixture.nativeElement as HTMLElement;
  const text = (el: Element | null): string => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();
  return { root, text, verdict: () => text(root.querySelector('[data-testid="version-verdict"] p')) };
}

describe('The card Version of the dashboard (R-OPS-1080)', () => {
  it('R-OPS-1080 names the running and the newest version with their days, a link to the release notes, and no hash', async () => {
    const { root, text, verdict } = await render({ state: 'update_available' });
    expect(text(root.querySelector('[data-testid="version-running"]'))).toBe('v0.399.10');
    expect(text(root.querySelector('[data-testid="version-newest"]'))).toBe('v0.400.0');
    expect([...root.querySelectorAll('time')].map((t) => t.getAttribute('datetime'))).toEqual([RUNNING.builtAt, NEWEST.releasedAt, '2026-11-02T04:38:04Z']);
    expect(verdict()).toBe('A newer version is available.');
    const notes = root.querySelector<HTMLAnchorElement>('a.external-link')!;
    expect(notes.getAttribute('href')).toBe(NEWEST.notesUrl);
    expect(notes.rel).toContain('noopener');
    expect(text(notes)).toContain('(opens another site)');
    // The revision is behind its button (R-UI-283).
    expect(text(root)).not.toContain('4f1c2a9e');
    expect(root.querySelector('quader-hash-details button')?.getAttribute('aria-label')).toBe('Revision of Quader v0.399.10');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it.each<[Partial<ReleaseCheck>, string]>([
    [{ state: 'newest' }, 'This is the newest version.'],
    [{ state: 'ahead' }, 'This version is newer than the newest one the chart repository listed.'],
    [{ state: 'development' }, 'This build is no release, so it cannot be compared with the newest one.'],
    [{ state: 'pending', newest: null, checkedAt: null }, 'Quader has not checked for a newer version yet.'],
    [{ state: 'failed', reason: 'timeout' }, 'The newest version could not be checked: No answer in time.'],
    [{ state: 'failed', reason: 'http_status', httpStatus: 502 }, 'The newest version could not be checked: The chart repository answered with the error 502.'],
    [{ state: 'failed', reason: 'too_large' }, "The newest version could not be checked: The chart repository's index is larger than Quader reads."],
    [{ state: 'failed', reason: 'unreadable' }, 'The newest version could not be checked: The answer lists no released version of Quader.'],
  ])('R-OPS-1080 says one plain sentence: %o', async (check, sentence) => {
    const { verdict } = await render(check);
    expect(verdict()).toBe(sentence);
  });

  it('R-OPS-1080 a check that is off says so, leads to its switch and shows neither a newest version nor a time', async () => {
    const { root, verdict } = await render({ enabled: false, state: 'off', newest: null, checkedAt: null });
    expect(verdict()).toBe('The check for newer versions is turned off. General settings');
    expect(root.querySelector('[data-testid="version-verdict"] a')?.getAttribute('href')).toBe('/admin/settings/general');
    expect(root.querySelector('[data-testid="version-newest"]')).toBeNull();
    expect(root.querySelector('.checked')).toBeNull();
  });

  it('R-OPS-1080 without an answer it shows the running version alone, and the spinner while it loads', async () => {
    const { root, text } = await render(undefined, {}, true);
    expect(text(root.querySelector('[data-testid="version-running"]'))).toBe(sampleInfo().version.version);
    expect(root.querySelector('quader-loading')).not.toBeNull();
    expect(root.querySelector('[data-testid="version-verdict"]')).toBeNull();
  });

  it('R-OPS-1080 one sentence says which versions run while the replicas run different ones', async () => {
    const replicas = sampleInfo().replicas;
    const mixed = await render({}, { replicas: { ...replicas, versions: { 'v0.399.10': 1, 'v0.399.9': 2 } } });
    expect(mixed.text(mixed.root.querySelector('[data-testid="version-mixed"]'))).toBe(
      'The replicas run different versions: v0.399.9 on 2 replicas, v0.399.10 on 1 replica.',
    );
  });
});
