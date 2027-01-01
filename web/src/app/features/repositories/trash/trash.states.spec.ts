import { describe, expect, it } from 'vitest';
import { JobsApi } from '../../../api/jobs-api';
import { TrashApi } from '../../../api/trash-api';
import { FakeJobsApi, sampleJob } from '../../../api/testing/fakes-catalog';
import { FakeTrashApi, restoreResult, trashOperation } from '../../../api/testing/fakes-trash';
import { Get, expectState, openInPage, until } from '../../../testing/states';
import { RepositoryTrash } from './repository-trash';

/**
 * A repository's trash can in a browser (R-UI-014), its rows named by the deep paths a build leaves: a folder whose restore ran as a job
 * and left files behind, each reason once with the files it names; and an upload nobody finished, which was removed by itself.
 */
const PROJECT = 'platform-engineering';
const KEY = 'generic-build-outputs-of-the-customer-portal-release-train';
const REPOSITORY = `${PROJECT}/${KEY}`;
const FOLDER = 'customer-portal/2026.12.0-rc.4/windows-x64';
const JOB = 'job-restore';
/** A time `days` from now: the rows say how long ago and how many more days, whatever the date of the run. */
const at = (days: number): string => new Date(Date.now() + days * 86_400_000).toISOString();
const deleted = { trashedAt: at(-2), expiresAt: at(11.5) };

/** What the restore's job answers: a taken path, the most frequent reason, and one that names a rule and one that names a bound. */
const leftBehind = restoreResult({
  restored: 19,
  skipped: 5,
  messages: [
    ...[1, 2, 3].map((n) => ({
      level: 'error' as const,
      path: `${FOLDER}/customer-portal-installer-2026.12.0-rc.4-windows-x64-part-${n}.cab`,
      code: 'exists',
      text: 'A live file is at this path and overwrite is false.',
    })),
    { level: 'error', path: `${FOLDER}/signing/customer-portal-installer.cat`, code: 'not_admitted', text: 'The exclude pattern **/signing/** matches the path.' },
    { level: 'error', path: `${FOLDER}/customer-portal-symbols.zip`, code: 'quota_exceeded', text: 'The repository would hold more than its storage quota.' },
  ],
});

function seed(get: Get): void {
  const trash = get(TrashApi) as FakeTrashApi;
  trash.deletions = [
    trashOperation({ id: 'op-folder', repository: REPOSITORY, path: FOLDER, items: 24, bytes: 734_003_200, ...deleted }),
    trashOperation({
      id: 'op-unfinished',
      repository: REPOSITORY,
      path: 'customer-portal/2026.12.0-rc.3/linux-arm64/customer-portal-installer-2026.12.0-rc.3-linux-arm64.tar.zst',
      cause: 'unfinished',
      ...deleted,
    }),
  ];
  trash.restoreAnswer = () => ({ done: false, job: { id: JOB, kind: 'trash-restore', state: 'queued', href: `/api/v1/system/jobs/${JOB}` } });
  (get(JobsApi) as FakeJobsApi).jobList.push(sampleJob({ id: JOB, kind: 'trash-restore', state: 'succeeded', result: { ...leftBehind } }));
}

describe('the trash can in a browser (R-UI-014, R-UI-173, R-UI-175, R-UI-215)', () => {
  it('R-UI-014 a restore whose job left files behind, each reason once, above an unfinished upload', async () => {
    await expectState('trash-restore-left-behind', async () => {
      const page = (await openInPage(RepositoryTrash, { project: PROJECT, key: KEY }, { setup: seed })).nativeElement as HTMLElement;
      await until(() => !!page.querySelector('[data-testid="trash-restore"]'), 'the rows');
      page.querySelector<HTMLButtonElement>('[data-testid="trash-restore"]')!.click();
      await until(() => !!page.querySelector('[data-testid="trash-replace"]'), "the job's answer");
      for (const reason of page.querySelectorAll('.reason')) {
        const [sentence, files] = [...reason.children].map((c) => c.getBoundingClientRect());
        expect(files!.top, 'the files stand below their sentence').toBeGreaterThanOrEqual(sentence!.bottom);
      }
    });
  });
});
