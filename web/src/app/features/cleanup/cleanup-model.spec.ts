import { clearTranslations, loadTranslations } from '@angular/localize';
import { describe, expect, it } from 'vitest';
import { formatTime } from '../../shared/time-format';
import { germanTranslations } from '../../testing/german';
import { commitTagName } from '../../shared/commit-tag';
import { CleanupRun } from '../../api/cleanup-api';
import { cleanupRule, cleanupRun } from '../../api/testing/fakes-cleanup';
import {
  CleanupUnit,
  capsOf,
  capsOfAll,
  capsOfRepository,
  conditionTexts,
  deletionFinalText,
  draftOf,
  draftProblems,
  executeCheckText,
  executeNowText,
  executeText,
  fieldOfPointer,
  firstMarksText,
  inputOf,
  itemVersion,
  keptBoundedText,
  keptReasonText,
  newDraft,
  packageColumn,
  ruleSentence,
  runOutcome,
  scheduleOf,
  scheduleText,
  skippedRepositories,
  unitOf,
  versionColumn,
  whenText,
  withoutConflict,
} from './cleanup-model';

const repo = { kind: 'repository', repository: 'web/npm-internal' } as const;
const instance = { kind: 'instance' } as const;

describe('The cleanup rules in words and as a form (R-STOR-037, R-STOR-038)', () => {
  it('R-STOR-038 offers the order conditions only where the format reads a release line, and versions only where it has them', () => {
    expect(capsOf('npm')).toEqual({ versioned: true, lines: true, prereleases: true });
    expect(capsOf('oci')).toEqual({ versioned: true, lines: true, prereleases: true });
    // The owner's answer "a" to O3 of W-82: Debian has no release line, and no pre-releases.
    expect(capsOf('deb')).toEqual({ versioned: true, lines: false, prereleases: false });
    expect(capsOf('generic')).toEqual({ versioned: false, lines: false, prereleases: false });
    // R-GENERIC-012: a generic repository in the Maven 2 layout offers its modules' versions as a Maven repository does.
    expect(capsOfRepository('generic', 'maven')).toEqual(capsOf('maven'));
    // Maven reads a release line, as the server accepts (formats/maven.md R-MVN-004), and so does the generic Maven 2 layout.
    expect(capsOf('maven')).toEqual({ versioned: true, lines: true, prereleases: true });
    expect(capsOfRepository('generic', 'maven').lines).toBe(true);
    expect(capsOfRepository('generic', 'none')).toEqual(capsOf('generic'));
    expect(capsOfRepository('npm', 'maven')).toEqual(capsOf('npm'));
    // A format the table does not know is offered no order condition.
    expect(capsOf('cocoapods').lines).toBe(false);
    expect(capsOfAll(['npm', 'deb'])).toEqual({ versioned: true, lines: false, prereleases: false });
    expect(unitOf(['oci'])).toBe('tag');
    expect(unitOf(['generic'])).toBe('file');
    expect(unitOf(['npm', 'nuget'])).toBe('version');
  });

  it('R-STOR-038 says a rule as one sentence, with the singular for one', () => {
    const rule = cleanupRule({ spec: { conditions: { notDownloadedForDays: 180, keepNewest: 5, prereleasesOnly: true } } });
    expect(ruleSentence(rule, 'version')).toBe(
      'Schedules for deletion: not downloaded for 180\u00a0days, all but the newest 5\u00a0versions of each package, pre-releases only',
    );
    expect(conditionTexts({ olderThanDays: 1, keepNewest: 1 }, 'tag')).toEqual(['older than 1\u00a0day', 'all but the newest tag of each image']);
    // An Ollama model is named by its tags, as its screens name it (formats/ollama.md R-OLL-018, api-and-ui.md Q-UI-2151).
    expect(unitOf(['ollama'])).toBe('model-tag');
    expect(conditionTexts({ keepNewest: 1 }, 'model-tag')).toEqual(['all but the newest tag of each model']);
    expect(conditionTexts({ keepNewest: 3 }, 'model-tag')).toEqual(['all but the newest 3\u00a0tags of each model']);
    expect([packageColumn('model-tag'), versionColumn('model-tag')]).toEqual(['Model', 'Tag']);
    expect([packageColumn('tag'), packageColumn('file'), packageColumn('version'), versionColumn('version')]).toEqual(['Image', 'File', 'Package', 'Version']);
    expect(keptReasonText({ kind: 'latest', detail: '' }, 'model-tag')).toBe('The newest tag of its model');
    expect(ruleSentence(cleanupRule({ action: 'delete', spec: { conditions: { notInCurrentMajor: true } } }), 'version')).toBe(
      'Deletes: not in the current major version',
    );
  });

  it('R-STOR-038 a rule keeps the newest revisions of each Conan version, in the words of revisions, and excludes the conditions that rank versions', () => {
    expect([capsOf('conan').revisions, capsOf('npm').revisions, capsOfAll(['conan']).revisions, capsOfAll(['conan', 'npm']).revisions]).toEqual([true, undefined, true, undefined]);
    expect(unitOf(['conan'])).toBe('version');
    expect(unitOf(['conan'], { keepNewestRevisions: 3 })).toBe('revision');
    expect(conditionTexts({ keepNewestRevisions: 1 }, 'revision')).toEqual(['all but the newest revision of each version']);
    expect(conditionTexts({ keepNewestRevisions: 3 }, 'revision')).toEqual(['all but the newest 3\u00a0revisions of each version']);

    const start = { ...newDraft(repo, 'conan'), key: 'x', notInCurrentMajor: true };
    expect(start.keepNewestRevisions).toBe(false);
    const ticked = withoutConflict({ ...start, keepNewestRevisions: true }, 'keepNewestRevisions');
    expect(inputOf(ticked, repo, capsOf('conan')).spec.conditions).toEqual({ notDownloadedForDays: 180, keepNewestRevisions: 3 });
    expect(withoutConflict({ ...ticked, keepNewest: true }, 'keepNewest').keepNewestRevisions).toBe(false);
    expect(withoutConflict({ ...ticked, olderThan: true }, 'olderThan').keepNewestRevisions).toBe(true);
    // A draft of a rule over several formats sends the condition only where each format has revisions.
    expect(inputOf(ticked, repo, capsOf('npm')).spec.conditions).toEqual({ notDownloadedForDays: 180 });
    expect(draftProblems({ ...ticked, keepNewestRevisionsCount: '0' }, repo, capsOf('conan'), true).has('keepNewestRevisions')).toBe(true);
    expect(fieldOfPointer('/spec/conditions/keepNewestRevisions')).toBe('keepNewestRevisions');

    // A revision is named by its version and its time (R-UI-283), and a run counts in the unit of the rule as it ran.
    const at = '2026-12-19T10:30:00Z';
    expect(itemVersion({ version: '1.3.1', createdAt: null, revisedAt: at }, 'revision')).toBe(`1.3.1, revision of ${formatTime(at)}`);
    const ran = { action: 'schedule', spec: { conditions: { keepNewestRevisions: 3 } } } as unknown as CleanupRun['rule'];
    expect(runOutcome(cleanupRun({ kind: 'apply', marked: 2, unmarked: 0, kept: 0, rule: ran }), 'version')).toBe('2\u00a0revisions scheduled for deletion');
  });

  it('R-STOR-040 reads a schedule of every day or every Sunday as words and any other as its expression', () => {
    expect(scheduleText('30 2 * * *')).toBe('Every day at 02:30\u00a0UTC');
    expect(scheduleText('0 3 * * 0')).toBe('Every Sunday at 03:00\u00a0UTC');
    expect(scheduleText('0 */6 * * *')).toBe('On the schedule 0 */6 * * * (UTC)');
    expect(scheduleOf({ cadence: 'daily', time: '04:05', cron: '' })).toBe('5 4 * * *');
    expect(scheduleOf({ cadence: 'weekly', time: '23:00', cron: '' })).toBe('0 23 * * 0');
    expect(scheduleOf({ cadence: 'custom', time: '', cron: ' 0 */6 * * * ' })).toBe('0 */6 * * *');
  });

  it('R-STOR-037 starts a new rule from values in its fields: permanent, every day at 02:30, scheduled, 180 days, the newest 5', () => {
    const input = inputOf({ ...newDraft(repo, 'npm'), key: 'stale' }, repo, capsOf('npm'));
    expect(input).toEqual({
      key: 'stale',
      description: '',
      enabled: true,
      lifetime: 'permanent',
      action: 'schedule',
      schedule: '30 2 * * *',
      execute: { mode: 'button' },
      spec: { conditions: { notDownloadedForDays: 180, keepNewest: 5 } },
    });
    // A format without versions starts without Keep the newest.
    expect(newDraft(repo, 'generic').keepNewest).toBe(false);
    expect(newDraft(repo, 'generic', 'maven').keepNewest).toBe(true);
  });

  it('R-STOR-038 sends only the conditions the format offers, and paths for a format of files', () => {
    const d = { ...newDraft(repo, 'deb'), key: 'x', notInCurrentMajor: true, olderPatchOfOlderMinor: true, prereleasesOnly: true };
    expect(inputOf(d, repo, capsOf('deb')).spec.conditions).toEqual({ notDownloadedForDays: 180, keepNewest: 5 });
    const g = { ...newDraft(repo, 'generic'), key: 'x', keepNewest: true, pathsInclude: 'builds/*\n\n', packagesInclude: 'a' };
    const spec = inputOf(g, repo, capsOf('generic')).spec;
    expect(spec.conditions).toEqual({ notDownloadedForDays: 180 });
    expect(spec.paths).toEqual({ include: ['builds/*'] });
    expect(spec.packages).toBeUndefined();
  });

  it('R-STOR-041 sends the time of a one-time rule and when its marks are deleted', () => {
    const once = { ...newDraft(repo, 'npm'), key: 'x', lifetime: 'once' as const, onceWhen: 'at' as const, runAt: '2027-01-15T03:00', execute: 'later' as const, executeAt: '2027-01-29T03:00' };
    const input = inputOf(once, repo, capsOf('npm'));
    expect(input.runAt).toBe(new Date('2027-01-15T03:00').toISOString());
    expect(input.execute).toEqual({ mode: 'at', at: new Date('2027-01-29T03:00').toISOString() });
    expect(input.schedule).toBeUndefined();
    const later = inputOf({ ...newDraft(repo, 'npm'), key: 'x', execute: 'later' }, repo, capsOf('npm'));
    expect(later.execute).toEqual({ mode: 'afterDays', afterDays: 14 });
    // A rule that deletes at once has no execution.
    expect(inputOf({ ...newDraft(repo, 'npm'), key: 'x', action: 'delete' }, repo, capsOf('npm')).execute).toBeUndefined();
  });

  it('R-STOR-037 sends an instance-wide rule with its formats and repository selectors', () => {
    const d = { ...newDraft(instance, null), key: 'all', formats: ['npm', 'nuget'], repositoriesInclude: '@any-local\n', repositoriesExclude: 'web/npm-internal' };
    const spec = inputOf(d, instance, capsOfAll(d.formats)).spec;
    expect(spec.formats).toEqual(['npm', 'nuget']);
    expect(spec.repositories).toEqual({ include: ['@any-local'], exclude: ['web/npm-internal'] });
  });

  it('R-STOR-037 reads a stored rule back into the form it was written with', () => {
    const rule = cleanupRule({
      schedule: '0 3 * * 0',
      execute: { mode: 'afterDays', afterDays: 30 },
      spec: { conditions: { olderThanDays: 400 }, packages: { exclude: ['@acme/keep-*'] } },
    });
    const d = draftOf(rule, repo);
    expect(d).toMatchObject({ cadence: 'weekly', time: '03:00', olderThan: true, olderThanDays: '400', notDownloaded: false, execute: 'later', afterDays: '30', packagesExclude: '@acme/keep-*' });
    expect(inputOf(d, repo, capsOf('npm'))).toMatchObject({ schedule: '0 3 * * 0', execute: { mode: 'afterDays', afterDays: 30 }, spec: rule.spec });
  });

  it('R-STOR-038 refuses a rule without a condition, a wrong name and a figure out of range before anything is sent', () => {
    const none = { ...newDraft(repo, 'npm'), key: 'a b', notDownloaded: false, keepNewest: false };
    const problems = draftProblems(none, repo, capsOf('npm'), true);
    expect([...problems.keys()]).toEqual(['key', 'conditions']);
    const range = draftProblems({ ...newDraft(repo, 'npm'), key: 'ok-key', notDownloadedDays: '0' }, repo, capsOf('npm'), true);
    expect(range.get('notDownloaded')).toBe('Enter a whole number from 1 to 36,500.');
    // A condition the format does not offer does not count as the one required.
    const deb = { ...newDraft(repo, 'deb'), key: 'ok-key', notDownloaded: false, keepNewest: false, notInCurrentMajor: true };
    expect(draftProblems(deb, repo, capsOf('deb'), true).has('conditions')).toBe(true);
  });

  it('R-STOR-042 says a run in counts: what a preview selected, what a run scheduled, what an execution deleted', () => {
    expect(runOutcome(cleanupRun({ kind: 'preview', selected: 3, bytes: 3_145_728, bytesFreed: 2_097_152 }), 'version')).toBe(
      '3\u00a0versions selected · 3.0\u00a0MiB, 2.0\u00a0MiB freed',
    );
    expect(runOutcome(cleanupRun({ kind: 'apply', marked: 1, unmarked: 2 }), 'tag')).toBe('1\u00a0tag scheduled for deletion · 2\u00a0tags no longer scheduled');
    expect(runOutcome(cleanupRun({ kind: 'execute', removed: 4, unmatched: 1, bytesFreed: 1024 }), 'version')).toBe(
      '4\u00a0versions deleted · 1.0\u00a0KiB freed · 1\u00a0version no longer matching',
    );
  });

  it('R-STOR-042 counts what a run kept beside what it did, and says why per reason, the detail of the format\'s in its words', () => {
    expect(runOutcome(cleanupRun({ kind: 'preview', selected: 0, kept: 2 }), 'version')).toBe('0\u00a0versions selected · 2\u00a0versions kept');
    expect(runOutcome(cleanupRun({ kind: 'apply', marked: 1, kept: 1 }), 'tag')).toBe('1\u00a0tag scheduled for deletion · 1\u00a0tag kept');
    expect(runOutcome(cleanupRun({ kind: 'execute', removed: 0, kept: 0 }), 'version')).toBe('0\u00a0versions deleted');
    const reasons: [Parameters<typeof keptReasonText>[0], string][] = [
      [{ kind: 'latest', detail: '' }, 'The latest version of its package'],
      [{ kind: 'exception', detail: '' }, 'Kept against this rule by a person'],
      [{ kind: 'withheld', detail: '' }, 'Withheld since a restore, for an administrator to decide'],
      [{ kind: 'dist-tag', detail: 'next' }, 'Named by the npm tag next'],
      [{ kind: 'suite-newest', detail: 'bookworm/main/amd64' }, 'The newest version in bookworm/main/amd64'],
      [{ kind: 'ref', detail: 'main' }, 'Named by the branch or tag main'],
      [{ kind: 'ref', detail: 'release\u202e-v1' }, 'Named by the branch or tag release-v1'],
    ];
    for (const [r, want] of reasons) expect(keptReasonText(r, 'version')).toBe(want);
    expect(keptReasonText({ kind: 'latest', detail: '' }, 'tag')).toBe('The newest tag of its image');
    expect(keptReasonText({ kind: 'latest', detail: '' }, 'file')).toBe('The latest version of its module');
    // R-UI-283: a commit is named by the refs that keep it, else by when it was stored; any other version as it is.
    const hash = '0123456789abcdef0123456789abcdef01234567';
    expect(itemVersion({ version: hash, createdAt: null, reasons: [{ kind: 'ref', detail: 'main' }, { kind: 'ref', detail: 'v1.0' }] }, 'version')).toBe('main, v1.0');
    expect(itemVersion({ version: hash, createdAt: null, reasons: [] }, 'version')).toBe('Commit');
    expect(itemVersion({ version: '1.2.3', createdAt: null }, 'version')).toBe('1.2.3');
    // An image's commit tag too, short or long, sha- before it or not (formats/oci.md Q-OCI-356); a name that holds a hash stays.
    for (const tag of ['076e179', 'sha-076e179', hash]) expect(itemVersion({ version: tag, createdAt: null }, 'tag')).toBe('Commit tag');
    expect(itemVersion({ version: 'main-076e179', createdAt: null }, 'tag')).toBe('main-076e179');
  });

  it("R-UI-283 names an image's commit tag by the words of the image's screens and a model's commit by its own, in English and German", () => {
    const at = '2031-03-14T09:30:00Z';
    const named = (unit: CleanupUnit): string => itemVersion({ version: '076e179', createdAt: at }, unit);
    const lang = $localize as { locale?: string };
    const before = lang.locale;
    const read = (): string[] => [named('tag'), named('model-tag'), named('version')];
    const stamp = (): string => formatTime(at, { part: 'stamp', inSentence: true });
    expect(named('tag')).toBe(commitTagName(at));
    expect(read()).toEqual([`Commit tag from ${stamp()}`, `Commit stored ${stamp()}`, `Commit stored ${stamp()}`]);
    loadTranslations(germanTranslations());
    lang.locale = 'de';
    try {
      expect(named('tag')).toBe(commitTagName(at));
      expect(read()).toEqual([`Commit-Tag vom ${stamp()}`, `Commit gespeichert ${stamp()}`, `Commit gespeichert ${stamp()}`]);
    } finally {
      clearTranslations();
      lang.locale = before;
    }
  });

  it('R-STOR-042 says under the kept fold how many kept units the report lists with why and how many are only counted', () => {
    expect(keptBoundedText(20, { kept: 12_500, keptUnlisted: 2_500 })).toBe(
      'The first 20 of them; the report lists 10,000 with why, the other 2,500 are only counted.',
    );
  });

  it("R-STOR-037 a one-time rule's run and a deletion at a time read as a sentence on the reader's today, in English and German", () => {
    // The words before the time decide its case (api-and-ui.md Q-UI-2419); German "am 19.12.2026" but "heute", so today has its own unit.
    const today = new Date().toISOString();
    const day = '2031-03-14T09:30:00Z';
    const stamp = (at: string, inSentence: boolean): string => formatTime(at, { part: 'stamp', inSentence });
    const once = (at: string): string => whenText({ lifetime: 'once', schedule: '', runAt: at });
    const deletion = (at: string): string | null => executeText({ action: 'schedule', execute: { mode: 'at', at } }, 'version');
    expect([once(today), once(day)]).toEqual([`Once, ${stamp(today, true)}`, `Once, at ${stamp(day, true)}`]);
    expect([deletion(today), deletion(day)]).toEqual([`Deletion ${stamp(today, true)}`, `Deletion on ${stamp(day, true)}`]);
    expect(stamp(today, true)).toMatch(/^today /);
    // German: "Löschung am 14.03.2031" but "Löschung heute"; after the colon of "Einmal:" the time keeps its capital (the build's words).
    const lang = $localize as { locale?: string };
    const before = lang.locale;
    loadTranslations(germanTranslations());
    lang.locale = 'de';
    try {
      expect(once(today)).toMatch(/^Einmal: Heute \d{1,2}:\d\d\u00a0Uhr$/);
      expect(deletion(today)).toMatch(/^Löschung heute \d{1,2}:\d\d\u00a0Uhr$/);
      expect([once(day), deletion(day)]).toEqual([`Einmal: ${stamp(day, false)}`, `Löschung am ${stamp(day, true)}`]);
    } finally {
      lang.locale = before;
      clearTranslations();
    }
  });

  it("R-UI-282 names the button that deletes what a rule scheduled, its line and its question by the rule's unit", () => {
    const button = { version: 'Delete scheduled versions now', tag: 'Delete scheduled tags now', 'model-tag': 'Delete scheduled tags now', file: 'Delete scheduled files now' } as const;
    for (const [unit, label] of Object.entries(button) as [keyof typeof button, string][]) {
      expect(executeNowText(unit)).toBe(label);
      expect(executeText({ action: 'schedule', execute: { mode: 'button' } }, unit)).toBe(`Deleted when someone presses ${label}`);
    }
    expect(executeText({ action: 'delete', execute: { mode: 'button' } }, 'tag')).toBeNull();
    expect(firstMarksText('tag')).toBe('The first 100\u00a0scheduled tags, those scheduled longest ago first.');
    expect(firstMarksText('file')).toBe('The first 100\u00a0scheduled files, those scheduled longest ago first.');
    expect(deletionFinalText('version')).toBe('A deleted version cannot be brought back from here. The newest version of every package stays.');
    expect(deletionFinalText('tag')).toBe('A deleted tag cannot be brought back from here. The newest tag of every image stays.');
    expect(deletionFinalText('model-tag')).toBe('A deleted tag cannot be brought back from here. The newest tag of every model stays.');
    expect(deletionFinalText('file')).toBe('A deleted file cannot be brought back from here.');
    expect(executeCheckText('stale', '2\u00a0tags', 'model-tag')).toBe(
      'The rule stale scheduled 2\u00a0tags for deletion. Each is checked again: one downloaded since it was scheduled, or now the newest of its model, stays.',
    );
    expect(executeCheckText('stale', '2\u00a0files', 'file')).toBe(
      'The rule stale scheduled 2\u00a0files for deletion. Each is checked again: one downloaded since it was scheduled stays.',
    );
  });

  it('R-STOR-038 names the repositories a preview did not judge while a Bastion has not reported its downloads (R-BAS-140)', () => {
    expect(skippedRepositories([{ status: 'selected', repository: 'web/npm' }, { status: 'skipped', repository: 'web/images' }])).toEqual(['web/images']);
  });
});
