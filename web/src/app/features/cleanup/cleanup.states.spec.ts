import { describe, it } from 'vitest';
import { CleanupApi } from '../../api/cleanup-api';
import { FakeCleanupApi, cleanupRule, cleanupRun, cleanupRunItem } from '../../api/testing/fakes-cleanup';
import { Get, expectState, openInPage, stable, until } from '../../testing/states';
import { CleanupRulePage } from './cleanup-rule-page';

/**
 * A preview's detail on an instance-wide rule's page (storage.md R-STOR-042, Q-UI-2136) with **Matched but kept** open: one kept version
 * per kind of reason, from an npm, a Debian and a Hugging Face repository with long names; the latest also named by its dist-tag, a kept
 * mark that lost its scheduled deletion, and a Hugging Face commit named by its ref (R-UI-283).
 */
const NPM = 'customer-portal-release-engineering/npm-internal-release-candidates';
const DEB = 'platform-infrastructure/debian-bookworm-agents';
const HF = 'machine-learning-research/huggingface-models';

function seed(get: Get): void {
  const api = get(CleanupApi) as FakeCleanupApi;
  api.stored = [cleanupRule({ scope: 'instance', repository: null, spec: { conditions: { notDownloadedForDays: 365 }, formats: ['npm', 'deb', 'huggingface'] } as never })];
  api.runList = [cleanupRun({ kind: 'preview', scope: 'instance', repository: null, selected: 1, marked: 0, kept: 6 })];
  const kept = (seq: number, repository: string, pkg: string, version: string, reasons: { kind: string; detail: string }[], message: string | null = null) =>
    cleanupRunItem({ seq, repository, package: pkg, version, status: 'kept', reasons: reasons as never, message });
  api.items = [
    cleanupRunItem({ repository: NPM, package: '@customer-portal/generated-openapi-client-for-the-billing-service', version: '3.0.0-rc.1' }),
    kept(2, NPM, '@customer-portal/generated-openapi-client-for-the-billing-service', '4.2.0', [
      { kind: 'latest', detail: '' },
      { kind: 'dist-tag', detail: 'latest' },
    ]),
    kept(3, NPM, '@customer-portal/generated-openapi-client-for-the-billing-service', '5.0.0-beta.2', [{ kind: 'dist-tag', detail: 'next' }]),
    kept(4, NPM, '@customer-portal/build-helpers', '1.0.0', [{ kind: 'exception', detail: '' }], 'Its scheduled deletion was removed.'),
    kept(5, NPM, '@customer-portal/build-helpers', '0.9.0', [{ kind: 'withheld', detail: '' }]),
    kept(6, DEB, 'quader-agent-with-a-long-package-name', '1:2.4.1-3+deb12u2', [{ kind: 'suite-newest', detail: 'bookworm-security/main/arm64' }]),
    kept(7, HF, 'research/multilingual-sentence-embeddings-large', 'ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12', [
      { kind: 'ref', detail: 'main' },
      { kind: 'ref', detail: 'v2.0-release-candidate' },
    ]),
  ];
}

async function keptOpen(): Promise<void> {
  const fixture = await openInPage(CleanupRulePage, { rule: 'stale-versions' }, { setup: seed });
  await stable(fixture);
  const fold = (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('[data-testid="cleanup-kept"] button');
  if (!fold) throw new Error('the fold Matched but kept did not show');
  fold.click();
  await stable(fixture);
  // The picture shows the fold's rows: the page scrolls to them as a reader would.
  fold.scrollIntoView({ block: 'start' });
  await stable(fixture);
}

/**
 * A run that judged two of its repositories not at all, because a Bastion that distributes them had not reported its downloads (R-BAS-140),
 * above the runs that ended otherwise than whole: stopped by the deletion pause, at a limit, with errors, and failed.
 */
function seedSkipped(get: Get): void {
  const api = get(CleanupApi) as FakeCleanupApi;
  seed(get);
  const run = (id: string, over: Parameters<typeof cleanupRun>[0]) => cleanupRun({ id: `0193f000-0000-7000-8000-0000000000${id}`, scope: 'instance', repository: null, ...over });
  api.runList = [
    run('a1', { kind: 'preview', selected: 1, marked: 0, kept: 0 }),
    run('a2', { status: 'stopped', error: { code: 'deletions_paused', message: 'The deletions are paused.' } as never }),
    run('a3', { status: 'stopped-limit', marked: 100_000 }),
    run('a4', { status: 'completed-with-errors', failed: 12 }),
    run('a5', { status: 'failed', marked: 0, selected: 0, error: { code: 'internal', message: 'The run failed.' } as never }),
  ];
  const skipped = (seq: number, repository: string) =>
    cleanupRunItem({ seq, repository, package: '', version: '', status: 'skipped', message: 'A Bastion that distributes the repository has not reported its downloads.' });
  api.items = [
    cleanupRunItem({ repository: DEB, package: 'quader-agent-with-a-long-package-name', version: '1:2.3.0-1+deb12u1' }),
    skipped(2, NPM),
    skipped(3, HF),
  ];
}

describe("a cleanup run's kept versions in a browser (R-STOR-042, R-UI-173, R-UI-175, R-UI-215, R-UI-283)", () => {
  it('one kept version per kind of reason, the fold open', async () => {
    await expectState('cleanup-run-kept', keptOpen);
  });

  it('R-BAS-140 the repositories a run did not judge, above the runs that ended otherwise than whole', async () => {
    await expectState('cleanup-run-skipped', async () => {
      const fixture = await openInPage(CleanupRulePage, { rule: 'stale-versions' }, { setup: seedSkipped });
      await until(() => !!(fixture.nativeElement as HTMLElement).querySelector('[data-testid="cleanup-skipped"]'), 'the repositories not judged');
    });
  });
});
