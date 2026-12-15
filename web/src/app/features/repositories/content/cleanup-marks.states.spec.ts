import { Router } from '@angular/router';
import { describe, it } from 'vitest';
import { FilesApi, Item } from '../../../api/files-api';
import { PackagesApi } from '../../../api/packages-api';
import { RepositoriesApi } from '../../../api/repositories-api';
import { SessionApi } from '../../../api/session-api';
import { FakeSessionApi } from '../../../api/testing/fakes';
import { FakeFilesApi, FakeRepositoriesApi, GENERIC_FORMAT, PACKAGE_FORMAT } from '../../../api/testing/fakes-catalog';
import { FakePackagesApi } from '../../../api/testing/fakes-packages';
import { Get, expectState, openInPage, stable } from '../../../testing/states';
import { PackageVersionPage } from '../../packages/package-version';
import { RepositoryContent } from './repository-content';

/**
 * A cleanup rule's scheduled deletions outside a version list (storage.md R-STOR-041, Q-STOR-798, Q-UI-2143): a generic file's page with
 * its fact Cleanup and Keep, as a reader who may delete it sees it; a folder whose marked files carry the badge beside their long names, as
 * a reader who may not delete sees it (no Keep); and a version held in three repositories whose remote cache alone is marked, in Details ›
 * Repositories. Names as long as real ones; the marks one with a date, one waiting for the rule's button.
 */
const PROJECT = 'customer-portal';
const KEY = 'release-artifacts-of-the-billing-service';
const FOLDER = 'builds/2026-12/nightly';

const timed: Item['cleanup'] = {
  scheduled: true,
  markId: '0193f000-0000-7000-8000-0000000000c1',
  rule: 'nightly-builds-older-than-30-days',
  scope: 'repository',
  repository: `${PROJECT}/${KEY}`,
  markedAt: '2026-12-01T02:30:00Z',
  executeAt: '2026-12-15T02:30:00Z',
};
const byButton: Item['cleanup'] = { ...timed, markId: '0193f000-0000-7000-8000-0000000000c2', rule: 'stale-everywhere', scope: 'instance', executeAt: null };

function seed(get: Get, deleter: boolean): void {
  const repos = get(RepositoriesApi) as FakeRepositoriesApi;
  repos.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT];
  repos.repositories.push({ key: KEY, project: PROJECT, class: 'local', format: 'generic', disabled: false } as never);
  (get(FilesApi) as FakeFilesApi).tree.set(`${PROJECT}/${KEY}`, [
    { path: 'builds', kind: 'folder' },
    { path: 'builds/2026-12', kind: 'folder' },
    { path: FOLDER, kind: 'folder' },
    { path: `${FOLDER}/billing-service-2026.12.01-nightly-linux-amd64.tar.gz`, kind: 'file', size: 48_211_532, mediaType: 'application/gzip', cleanup: timed },
    { path: `${FOLDER}/billing-service-2026.12.01-nightly-linux-amd64.tar.gz.sha256`, kind: 'file', size: 64, cleanup: timed },
    { path: `${FOLDER}/billing-service-2026.12.02-nightly-linux-arm64.tar.gz`, kind: 'file', size: 47_903_117, mediaType: 'application/gzip', cleanup: byButton },
    { path: `${FOLDER}/billing-service-2026.12.14-nightly-linux-amd64.tar.gz`, kind: 'file', size: 48_377_020, mediaType: 'application/gzip' },
    { path: `${FOLDER}/README.txt`, kind: 'file', size: 312, mediaType: 'text/plain' },
  ]);
  (get(SessionApi) as FakeSessionApi).allow = (c) => deleter || c.action !== 'delete';
}

async function filePage(): Promise<void> {
  await openInPage(
    RepositoryContent,
    { project: PROJECT, key: KEY, filePath: `${FOLDER}/billing-service-2026.12.01-nightly-linux-amd64.tar.gz` },
    { setup: (get) => seed(get, true) },
  );
}

async function folder(): Promise<void> {
  await openInPage(RepositoryContent, { project: PROJECT, key: KEY, filePath: FOLDER }, { setup: (get) => seed(get, false) });
}

async function versionRepositories(): Promise<void> {
  const fixture = await openInPage(
    PackageVersionPage,
    { project: 'web', format: 'npm', name: '@team-a/ui', version: '1.4.0', tab: 'details' },
    {
      setup: async (get) => {
        await get(Router).navigateByUrl('/projects/web/packages');
        const fake = get(PackagesApi) as FakePackagesApi;
        fake.versionList = fake.versionList.map((v) =>
          v.version !== '1.4.0'
            ? v
            : {
                ...v,
                repositories: [
                  { key: 'web/npm-internal-release-candidates', class: 'local', publishedAt: '2026-11-01T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false },
                  {
                    key: 'web/npm-registry-cache-with-a-long-name',
                    class: 'remote',
                    publishedAt: '2026-11-02T00:00:00.000Z',
                    arrivedBy: 'fetch',
                    available: true,
                    badge: false,
                    cleanup: { ...timed, repository: 'web/npm-registry-cache-with-a-long-name' },
                  },
                  { key: 'web/npm', class: 'virtual', publishedAt: '2026-11-01T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false },
                ] as never,
              },
        );
      },
    },
  );
  const root = fixture.nativeElement as HTMLElement;
  const table = [...root.querySelectorAll('.version-tabs table')].find((t) => t.querySelector('[data-testid="cleanup-badge"]'));
  if (!table) throw new Error("the remote's mark did not show in Details › Repositories");
  // The picture shows the table's rows: the page scrolls to them as a reader would.
  table.scrollIntoView({ block: 'start' });
  await stable(fixture);
}

describe('scheduled deletions of generic files and of a version in several repositories in a browser (R-STOR-041, R-UI-282)', () => {
  it("a generic file's page: the fact Cleanup with the badge and Keep", async () => {
    await expectState('cleanup-file', filePage);
  });
  it('a folder of long names, two marks of which one waits for the button, as a reader without delete', async () => {
    await expectState('cleanup-folder', folder);
  });
  it("a version in three repositories: the remote cache's mark beside it in Details", async () => {
    await expectState('cleanup-version-repositories', versionRepositories);
  });
});
