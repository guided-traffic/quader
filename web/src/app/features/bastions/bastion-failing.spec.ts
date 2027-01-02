import { clearTranslations, loadTranslations } from '@angular/localize';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Bastion, BastionsApi } from '../../api/bastions-api';
import { FakeBastionsApi, sampleBastion, sampleBastionContact } from '../../api/testing/fakes-bastions';
import { seriousViolations } from '../../testing/axe';
import { germanTranslations } from '../../testing/german';
import { browserStorage, renderScreen, settle, text } from '../../testing/screen';
import { failureHelp, failureLink, failureReason, failureStands } from './bastion-failing';
import { headWarnings } from './bastion-fold';
import { BastionList } from './bastion-list';
import { CatalogueFailing, CatalogueFailure } from './bastion-state';

// What a Bastion's card says of the packages its web interface does not show up to date (R-UI-240, bastion.md Q-BAS-182335). The times are
// those of one day in the browser's zone, as the card writes them, and the clock stands at 14:10 of that day: the fake stamps each read
// with it, and the card judges the next attempt by that stamp. Answers of a few hundred bytes; milliseconds.

const clock = (time: string): string => {
  const [h, m] = time.split(':').map(Number);
  return new Date(2026, 11, 2, h, m).toISOString();
};
const NOW = Date.parse(clock('14:10'));

const failure = (over: Partial<CatalogueFailure> = {}): CatalogueFailure => ({
  subject: { kind: 'package', format: 'npm', name: '@acme/sdk', key: '@acme/sdk', version: null, repository: 'acme/npm-local', part: null },
  state: 'kept',
  since: clock('14:05'),
  until: clock('15:05'),
  reason: 'database_timeout',
  triedAt: clock('14:06'),
  nextAt: clock('14:20'),
  attempts: 2,
  target: '/api/v1/packages/pkg_1/versions?limit=100',
  status: 503,
  code: 'database_timeout',
  ...over,
});
/** A part of the web pages that belongs to no package, as `over` scopes it. */
const partOf = (part: CatalogueFailure['subject']['part'], over: Partial<CatalogueFailure['subject']> = {}): CatalogueFailure =>
  failure({ subject: { kind: 'part', format: null, name: null, key: null, version: null, repository: null, part, ...over }, until: null, target: '/api/v1/packages?limit=100' });
const withFailing = (failing: CatalogueFailing | null, over: Partial<Bastion> = {}): Bastion =>
  sampleBastion({
    asOf: new Date(NOW).toISOString(),
    contacts: [sampleBastionContact({ contactAt: clock('14:09') })],
    switches: { handover: false, gui: true, docs: false, hideRepositories: false },
    catalogue: { outcome: 'built', reason: null, checkedAt: clock('14:09'), builtAt: clock('14:09'), failing },
    ...over,
  });

describe("What a Bastion's web interface does not show up to date (R-UI-240)", () => {
  beforeEach(() => void vi.useFakeTimers({ toFake: ['Date'], now: NOW }));
  afterEach(() => {
    vi.useRealTimers();
    clearTranslations();
  });

  it('R-UI-240 each state, each reason and the next attempt is one sentence, in English and in German', () => {
    const grades = failure({ state: 'reduced', until: null, target: '/api/v1/packages/pkg_1/vulnerabilities' });
    const findings = failure({ state: 'reduced', until: null, target: '/api/v1/packages/pkg_1/versions/1.0.0/vulnerabilities' });
    const words = (): string[] => [
      ...[grades, findings, failure(), failure({ until: null }), failure({ state: 'withheld', until: null })].map((f) => failureStands(f, NOW)),
      ...[failure(), failure({ reason: 'answer_failed', status: 500 }), failure({ reason: 'answer_failed', status: null }), failure({ reason: 'answer_unreadable' }), failure({ reason: 'store_failed' }), failure({ reason: 'worker_ended' })].map(failureReason),
      ...[failure(), failure({ subject: { ...failure().subject, kind: 'files' } }), failure({ reason: 'worker_ended' }), failure({ nextAt: clock('14:09') })].map((f) => failureHelp(f, NOW)),
    ];
    expect(words()).toEqual([
      'Shown without its vulnerability grades since 14:05.',
      'Shown without the vulnerabilities of some versions since 14:05.',
      "Shown as it was at 14:05; taken off the Bastion's pages at 15:05 if it still fails.",
      'Shown as it was at 14:05; only the times of its checks are behind.',
      'Not shown on the Bastion since 14:05.',
      "Quader's database took longer than its limit to answer.",
      "Quader's own answer failed (500).",
      "Quader's own answer failed.",
      "The builder could not read Quader's answer.",
      'The catalogue could not be read or written.',
      "Quader's worker ended before this one was built.",
      'Quader tries again at 14:20 and when the package changes.',
      'Quader tries again at 14:20 and when a file changes.',
      'Quader tries again at 14:20.',
      'Quader is about to try again.',
    ]);
    loadTranslations(germanTranslations());
    expect(words().slice(0, 6)).toEqual([
      'Seit 14:05 ohne die Schwachstellen-Bewertungen angezeigt.',
      'Seit 14:05 ohne die Schwachstellen einiger Versionen angezeigt.',
      'Angezeigt, wie es um 14:05 war; wird um 15:05 von den Seiten der Bastion genommen, falls es weiter fehlschlägt.',
      'Angezeigt, wie es um 14:05 war; nur die Zeiten der Prüfungen sind nicht aktuell.',
      'Seit 14:05 nicht auf der Bastion angezeigt.',
      'Die Datenbank von Quader brauchte für die Antwort länger als erlaubt.',
    ]);
  });

  it('R-UI-240 a name leads to the page of the package, of the version whose documentation it is, or of the repository', () => {
    const s = failure().subject;
    expect(failureLink(s)).toEqual(['/projects', 'acme', 'packages', 'npm', '@acme', 'sdk']);
    expect(failureLink({ ...s, kind: 'documentation', format: 'terraform', key: 'acme/net', version: '1.2.0' })).toEqual(['/projects', 'acme', 'packages', 'terraform', 'acme', 'net@1.2.0']);
    expect(failureLink({ ...s, kind: 'files', format: 'generic', name: null, key: null, repository: 'acme/files' })).toEqual(['/projects', 'acme', 'repositories', 'files']);
    expect(failureLink({ ...s, repository: null })).toBeNull();
  });

  it('R-UI-240 the card says how many packages are behind and since when, names each on demand, and a folded head warns', async () => {
    browserStorage.clear('local');
    const bastion = withFailing({
      count: 23,
      since: clock('14:05'),
      units: [failure(), failure({ subject: { ...failure().subject, name: 'left-pad', key: 'left-pad' }, state: 'withheld', until: null, attempts: 5 })],
    });
    const { root, fixture } = await renderScreen(BastionList, { setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [bastion]) });
    expect(text(root.querySelector('[data-testid="bastion-head-warning"]')!)).toBe('warningWeb interface not up to date');
    root.querySelector<HTMLButtonElement>('.head h2 button.fold')!.click();
    await settle(fixture);
    expect(text(root.querySelector('[data-testid="bastion-failing"]')!)).toBe(
      'warning23 packages are not up to date on this Bastion, the first since 14:05. Downloads are not affected.',
    );
    const toggle = root.querySelector<HTMLButtonElement>('quader-bastion-failing quader-disclosure button[aria-expanded]')!;
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    toggle.click();
    await settle(fixture);
    const units = [...root.querySelectorAll<HTMLElement>('[data-testid="bastion-failing-unit"]')];
    expect(units.map((u) => u.querySelector('a')!.getAttribute('href'))).toEqual(['/projects/acme/packages/npm/@acme/sdk', '/projects/acme/packages/npm/left-pad']);
    expect(text(units[1]!)).toContain('Not shown on the Bastion since 14:05.');
    expect(text(units[0]!.querySelector('dl')!)).toMatch(/^RequestGET \/api\/v1\/packages\/pkg_1\/versions\?limit=100Answer503 database_timeoutAttempts2Last attempt/);
    expect(text(root.querySelector('[data-testid="bastion-failing-more"]')!)).toBe('And 21 more, which failed later.');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-240 one package, a repository of files and both are named as what they are; nothing is said while the web interface is off', async () => {
    const files = failure({ subject: { kind: 'files', format: 'generic', name: null, key: null, version: null, repository: 'acme/files', part: null } });
    const line = async (b: Bastion): Promise<string | null> => {
      browserStorage.clear('local');
      const { root } = await renderScreen(BastionList, { setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [b]) });
      const el = root.querySelector('[data-testid="bastion-failing"]');
      return el && text(el).replace(/^warning/, '').replace(' Downloads are not affected.', '');
    };
    const since = clock('14:05');
    expect(await line(withFailing({ count: 1, since, units: [failure()] }))).toBe('1 package is not up to date on this Bastion since 14:05.');
    expect(await line(withFailing({ count: 1, since, units: [files] }))).toBe('The files of a repository are not up to date on this Bastion since 14:05.');
    expect(await line(withFailing({ count: 2, since, units: [failure(), files] }))).toBe('2 packages and repositories are not up to date on this Bastion, the first since 14:05.');
    expect(await line(withFailing(null))).toBeNull();
    const off = withFailing({ count: 1, since, units: [failure()] }, { switches: { handover: false, gui: false, docs: false, hideRepositories: false } });
    expect(await line(off)).toBeNull();
    expect(headWarnings(off, NOW, null, 'en').map((w) => w.kind)).not.toContain('catalogue-failing');
  });

  it('R-UI-240 a part of the web pages that belongs to no package is named in plain words, with how it stands, in English and in German', async () => {
    const parts = [
      partOf('formats'),
      partOf('repositories'),
      partOf('packages'),
      partOf('packages', { name: 'acme' }),
      partOf('packages', { format: 'npm', repository: 'acme/npm-local' }),
      partOf('setup', { format: 'npm', repository: 'acme/npm-local' }),
      partOf('signatures'),
      partOf('anchors'),
      partOf('scanning'),
    ];
    const withheld = (f: CatalogueFailure): string => failureStands({ ...f, state: 'withheld' }, NOW);
    const since = clock('14:05');
    const shown = async (over: Partial<Bastion> = {}): Promise<{ line: string; names: string[]; stands: string[]; help: string; root: HTMLElement }> => {
      browserStorage.clear('local');
      const bastion = withFailing({ count: parts.length, since, units: parts }, over);
      const { root, fixture } = await renderScreen(BastionList, { setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [bastion]) });
      root.querySelector<HTMLButtonElement>('.head h2 button.fold')?.click();
      await settle(fixture);
      root.querySelector<HTMLButtonElement>('quader-bastion-failing quader-disclosure button[aria-expanded="false"]')!.click();
      await settle(fixture);
      const units = [...root.querySelectorAll<HTMLElement>('[data-testid="bastion-failing-unit"]')];
      return {
        line: text(root.querySelector('[data-testid="bastion-failing"]')!).replace(/^warning/, ''),
        names: units.map((u) => text(u.querySelector('.name')!)),
        stands: units.map((u) => text(u.querySelectorAll('p')[1]!)),
        help: text(units[0]!.querySelectorAll('p')[2]!),
        root,
      };
    };
    const en = await shown();
    expect(en.line).toBe('9 parts of the web interface are not up to date on this Bastion, the first since 14:05. Downloads are not affected.');
    expect(en.names).toEqual([
      'The list of formats',
      'The list of projects and repositories',
      'The list of packages',
      'acmeList of packages',
      'acme/npm-localList of packages',
      'acme/npm-localClient setup',
      'The signature files',
      'The keys that verify signatures offline',
      'The dates of the malware signatures and the vulnerability data',
    ]);
    const all = 'Every page is shown as it was at 14:05.';
    const one = 'Shown as it was at 14:05.';
    expect(en.stands).toEqual([all, all, all, one, one, one, one, one, one]);
    expect([parts[1]!, parts[4]!].map(withheld)).toEqual(['No page is shown on the Bastion until it can be read.', 'Not shown on the Bastion since 14:05.']);
    expect(en.help).toBe("Quader's database took longer than its limit to answer. Quader tries again at 14:20.");
    expect([...en.root.querySelectorAll('[data-testid="bastion-failing-unit"] .name a')].map((a) => a.getAttribute('href'))).toEqual([
      '/projects/acme',
      '/projects/acme/repositories/npm-local',
      '/projects/acme/repositories/npm-local',
    ]);
    expect(await seriousViolations(en.root)).toEqual([]);

    // Before the first build is done the card names it too; one part alone is one part.
    const first = withFailing({ count: 1, since, units: [parts[1]!] }, { catalogue: { outcome: 'pending', reason: null, checkedAt: null, builtAt: null, failing: { count: 1, since, units: [parts[1]!] } } });
    browserStorage.clear('local');
    const { root } = await renderScreen(BastionList, { setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [first]) });
    expect(text(root.querySelector('[data-testid="bastion-failing"]')!)).toBe('warningA part of the web interface is not up to date on this Bastion since 14:05. Downloads are not affected.');

    loadTranslations(germanTranslations());
    const de = await shown();
    expect(de.line).toBe('9 Teile der Weboberfläche sind auf dieser Bastion nicht aktuell, der erste seit 14:05. Downloads sind nicht betroffen.');
    expect(de.names.slice(0, 6)).toEqual([
      'Die Liste der Formate',
      'Die Liste der Projekte und Repositories',
      'Die Liste der Pakete',
      'acmeListe der Pakete',
      'acme/npm-localListe der Pakete',
      'acme/npm-localClient-Einrichtung',
    ]);
    expect(de.stands.slice(0, 4)).toEqual(Array(3).fill('Jede Seite wird angezeigt, wie sie um 14:05 war.').concat('Angezeigt, wie es um 14:05 war.'));
  });
});
