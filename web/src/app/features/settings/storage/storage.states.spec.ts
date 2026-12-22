import { describe, it } from 'vitest';
import { StorageApi } from '../../../api/storage-api';
import { DeletionsApi } from '../../../api/system-api';
import { samplePause } from '../../../api/testing/fakes';
import { sampleFinding } from '../../../api/testing/fakes-storage';
import { LONG_TEXT, click, expectState, failNext, fill, openDialog, openInPage, serverFailure, submit } from '../../../testing/states';
import { AcknowledgeDialog } from './acknowledge-dialog';
import { DeletionsSection } from './deletions-section';
import { ResumeDeletionsDialog } from './resume-deletions-dialog';

/**
 * The acknowledge dialog of a damaged copy (api-and-ui.md R-UI-265, Q-UI-1607), as the findings' row menu opens it (findings-list.ts,
 * width 40 rem): an open copy no other copy held with a long note, a note longer than 500 characters under its field, and the server's
 * refusal with its request ID.
 */
const open = sampleFinding({
  id: 4190,
  connection: 'aws-frankfurt-backup-copy',
  status: 'missing',
  source: 'download',
  reason: 'not_found',
  unavailable: true,
  resolution: null,
  resolvedAt: null,
});

describe('the acknowledge dialog of a damaged copy in a browser (R-UI-265, R-UI-173, R-UI-175)', () => {
  it('an open copy with a long note', async () => {
    await expectState('storage-acknowledge', async () => {
      const { panel } = await openDialog(AcknowledgeDialog, { width: '40rem', data: open });
      await fill(panel, 'Note', Array(3).fill(LONG_TEXT).join(' '));
    });
  });

  it('a note longer than 500 characters, said under its field', async () => {
    await expectState('storage-acknowledge-long', async () => {
      const { panel } = await openDialog(AcknowledgeDialog, { width: '40rem', data: open });
      await fill(panel, 'Note', Array(5).fill(LONG_TEXT).join(' ').slice(0, 520));
      await submit(panel);
    });
  });

  it('failed: the error notice with its request ID', async () => {
    await expectState('storage-acknowledge-failed', async () => {
      const { panel, get } = await openDialog(AcknowledgeDialog, { width: '40rem', data: open });
      failNext(get(StorageApi), 'acknowledge', serverFailure());
      await submit(panel);
    });
  });
});

/**
 * **Resume deletions** (api-and-ui.md R-UI-262, Q-UI-1830; backup-and-restore.md Q-BAK-130), as the notice opens it (deletions-section.ts,
 * width 40 rem): a restore's pause with its backup and orphans, an operator's long reason as written, and the server's refusal.
 */
describe('the confirmation of Resume deletions in a browser (R-UI-262, R-UI-173, R-UI-175)', () => {
  it('a restore\'s pause: since, the backup, the orphans and the condition', async () => {
    await expectState('storage-resume-deletions', async () => {
      await openDialog(ResumeDeletionsDialog, { width: '40rem', data: samplePause() });
    });
  });

  it('a pause set by hand with a long reason, as written', async () => {
    await expectState('storage-resume-deletions-reason', async () => {
      await openDialog(ResumeDeletionsDialog, { width: '40rem', data: { paused: true, since: '2026-12-07T09:12:40Z', reason: LONG_TEXT } });
    });
  });

  it('failed: the error notice with its request ID', async () => {
    await expectState('storage-resume-deletions-failed', async () => {
      const { panel, get } = await openDialog(ResumeDeletionsDialog, { width: '40rem', data: samplePause() });
      failNext(get(DeletionsApi), 'resume', serverFailure());
      await click(panel.querySelector('.dialog-actions')!, 'Resume deletions');
    });
  });
});

/**
 * The notice of the deletion pause while an installation the restore replaced still signals (backup-and-restore.md Q-BAK-135,
 * deletions-section.ts): the last signal with its connection, and no **Resume deletions**.
 */
describe('the deletion pause beside a replaced installation that still runs, in a browser (R-UI-262, R-BAK-025)', () => {
  it('the last signal of the replaced installation, and no resume', async () => {
    await expectState('storage-deletions-predecessor', async () => {
      await openInPage(DeletionsSection, {
        canResume: true,
        pause: {
          ...samplePause(),
          predecessors: [{ connection: 'aws-frankfurt-backup-copy', incarnation: '0192f0a1-7c2e-7d4b-9a51-3e8f6b2d1c40', seenAt: '2026-12-14T10:02:00Z' }],
        },
      });
    });
  });
});
