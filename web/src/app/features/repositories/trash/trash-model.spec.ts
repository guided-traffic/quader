import { restoreResult, trashOperation } from '../../../api/testing/fakes-trash';
import { causeText, daysLeft, deleteFate, deletionName, keptText, restoreOutcome, trashApplies } from './trash-model';

// The pure part of the trash screens (api-and-ui.md R-UI-014, Q-UI-2076): a deletion's name, the days it is kept, a restore's outcome and
// the delete dialog's sentence. Plain functions, milliseconds.

const NOW = Date.parse('2026-12-14T10:00:00Z');
const DIGEST = 'sha256:' + 'ab'.repeat(32);

describe('The trash model', () => {
  it('R-UI-014 R-UI-283 a deletion is named by its version, else its package, else its path, and never by a digest', () => {
    expect(deletionName(trashOperation({ package: 'lib', version: '4.3', path: 'lib/-/lib-4.3.tgz' }))).toBe('lib 4.3');
    // An image's manifest deleted with its tag is named by the image and the tag (Q-API-540).
    expect(deletionName(trashOperation({ package: 'portal/api', version: '1.4.0', path: `portal/api/_manifests/${DIGEST}` }))).toBe('portal/api 1.4.0');
    expect(deletionName(trashOperation({ package: 'portal/api', version: null, path: `portal/api/_manifests/${DIGEST}` }))).toBe('portal/api');
    expect(deletionName(trashOperation({ path: 'installers/1.4/QuaderSetup.msi' }))).toBe('installers/1.4/QuaderSetup.msi');
    expect(deletionName(trashOperation({ path: `portal/api/_manifests/${DIGEST}` }))).toBe('Manifest of image portal/api');
  });

  it('R-UI-014 the time until purge counts whole days, and a passed time waits for the next cleanup', () => {
    expect(daysLeft('2026-12-28T09:12:44Z', NOW)).toBe(14);
    expect(daysLeft('2026-12-14T11:00:00Z', NOW)).toBe(1);
    expect(daysLeft('2026-12-14T09:00:00Z', NOW)).toBe(0);
    expect([14, 1, 0].map(keptText)).toEqual(['14\u00a0more days', '1\u00a0more day', 'Until the next cleanup']);
  });

  it('R-UI-014 the column Deleted says who deleted, who replaced, or that a cleanup rule removed it', () => {
    const person = (ref: string | null) => ref?.split(':')[1] ?? 'someone';
    expect(causeText(trashOperation(), person)).toBe('Deleted by anna');
    expect(causeText(trashOperation({ cause: 'overwrite' }), person)).toBe('Replaced by anna');
    expect(causeText(trashOperation({ cause: 'cleanup', trashedBy: null }), person)).toBe('Removed by a cleanup rule');
  });

  it('R-UI-014 a restore that left a file behind at a taken path offers Restore and replace; another reason does not', () => {
    const taken = restoreOutcome(
      restoreResult({
        restored: 0,
        skipped: 2,
        messages: [
          { level: 'error', path: 'a.bin', code: 'exists', text: 'Another file holds the path and overwrite is false.' },
          { level: 'error', path: 'b.bin', code: 'exists', text: 'Another file holds the path and overwrite is false.' },
        ],
      }),
    );
    expect(taken.taken).toBe(true);
    expect(taken.reasons).toEqual([{ code: 'exists', text: 'Another file holds the path and overwrite is false.', paths: ['a.bin', 'b.bin'] }]);
    const quota = restoreOutcome(restoreResult({ restored: 0, skipped: 1, messages: [{ level: 'error', path: 'a.bin', code: 'quota_exceeded', text: 'Quota.' }] }));
    expect(quota.taken).toBe(false);
  });

  it('R-UI-014 the delete dialog says the trash can and its days where it applies, and "for good" where it does not', () => {
    const on = { enabled: true, retentionDays: 14 };
    expect(trashApplies(on, 'local')).toBe(true);
    expect(trashApplies(on, 'remote')).toBe(false);
    expect(trashApplies({ enabled: false, retentionDays: 14 }, 'local')).toBe(false);
    expect(deleteFate('file', on)).toBe('The file goes to the trash can and can be restored for 14\u00a0days.');
    expect(deleteFate('item', { enabled: true, retentionDays: 1 })).toBe('It goes to the trash can and can be restored for 1\u00a0day.');
    expect(deleteFate('items', { enabled: true, retentionDays: 0 })).toBe('They go to the trash can until the next cleanup.');
    expect(deleteFate('file', null)).toBe('The file is deleted for good.');
    expect(deleteFate('items', null)).toBe('They are deleted for good.');
  });
});
