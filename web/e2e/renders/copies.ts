import { Page, expect } from '@playwright/test';
import { Schema, amend, answer } from './answer';
import { cachedNpm } from './cached';
import { goPrefix, goRepos } from './go';
import { helmChart, helmRepos } from './helm';
import { pypiProject, pypiRepos } from './pypi';
import { cachedSources, mainProject, otherProject, remoteSource } from './seed';

/*
 * The copy and move dialog (R-UI-013, Q-UI-515, Q-UI-2077): a folder's menu with Copy to… and Move to…, the dialog with its target
 * repository, the folders of the target and the path the copy lands at, and the dry run's report the server gives for the seed; a
 * version's Copy to… in its menu, the dialog and the dry run's report by version; an image's, whose format renames, with Advanced open.
 * The dry runs change nothing, so the seed stays as the other screens expect it. The controls are found by their place, never by their
 * words: the German pass walks these too.
 */

const dialog = (page: Page) => page.locator('.quader-dialog');

/** The dialog with its targets read: the select of the target repository stands, the spinner is gone. */
async function dialogReady(page: Page): Promise<void> {
  await expect(dialog(page).locator('#copy-target')).toBeVisible();
  await page.waitForLoadState('networkidle');
}

/** The dry run of the dialog as it stands, and its report. */
async function dryRun(page: Page): Promise<void> {
  await dialog(page).locator('[data-testid="copy-dry-run"]').click();
  await expect(dialog(page).locator('[data-testid="copy-report"]')).toBeVisible();
  await page.waitForLoadState('networkidle');
}

/** A folder's menu with Copy to… and Move to…, the dialog with the target's folders and the path, the dry run's report. */
export async function* folderCopy(page: Page): AsyncGenerator<string> {
  const acts = page.locator('main [data-testid="folder-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await expect(page.locator('.cdk-overlay-container [data-testid="folder-copy"]')).toBeVisible();
  yield 'menu';
  await page.locator('.cdk-overlay-container [data-testid="folder-copy"]').click();
  await dialogReady(page);
  await expect(dialog(page).locator('[data-testid="copy-preview"]')).toBeVisible();
  yield 'dialog';
  await dryRun(page);
  yield 'report';
  await page.keyboard.press('Escape');
}

/** A file's Move to… behind the menu beside its Delete, and the dialog of the move. */
export async function* fileMove(page: Page): AsyncGenerator<string> {
  const acts = page.locator('main [data-testid="file-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await expect(page.locator('.cdk-overlay-container [data-testid="file-move"]')).toBeVisible();
  yield 'menu';
  await page.locator('.cdk-overlay-container [data-testid="file-move"]').click();
  await dialogReady(page);
  yield 'dialog';
  await page.keyboard.press('Escape');
}

/** A version's menu with Copy to… first, the dialog and the dry run's report by version. */
export async function* versionCopy(page: Page): AsyncGenerator<string> {
  const acts = page.locator('main [data-testid="version-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await expect(page.locator('.cdk-overlay-container [data-testid="version-copy"]')).toBeVisible();
  yield 'acts';
  await page.locator('.cdk-overlay-container [data-testid="version-copy"]').click();
  await dialogReady(page);
  yield 'dialog';
  await dryRun(page);
  yield 'report';
  await page.keyboard.press('Escape');
}

/**
 * An image's Copy to…, whose format renames (OCI's copier): Advanced opened with the name and the tag in the target, and the dry run. The
 * target is `image-source`, which no virtual repository shares with a remote: the first one offered, `base-images`, shares `containers`
 * with the Docker Hub remote, so the dry run asked Docker Hub whether it serves the name (R-REPO-048) and showed its refusal (Q-UI-2149).
 */
export async function* imageCopy(page: Page): AsyncGenerator<string> {
  const acts = page.locator('main [data-testid="version-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await page.locator('.cdk-overlay-container [data-testid="version-copy"]').click();
  await dialogReady(page);
  await dialog(page).locator('#copy-target').selectOption(`${otherProject}/${remoteSource.key}`);
  await dialog(page).locator('quader-disclosure.advanced button').first().click();
  await expect(dialog(page).locator('#copy-version')).toBeVisible();
  yield 'advanced';
  await dryRun(page);
  yield 'report';
  await page.keyboard.press('Escape');
}

/**
 * An image whose tag is a hash (formats/oci.md Q-OCI-356), a build named by its commit alone: its Copy to… names it Commit tag and its
 * time in the title, the dry run's line the same, and the hash stands behind the line's checksums button (R-UI-283). The target is
 * `image-source`, as for imageCopy, which no virtual repository shares with a remote.
 */
export async function* commitTagCopy(page: Page): AsyncGenerator<string> {
  const acts = page.locator('main [data-testid="version-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await page.locator('.cdk-overlay-container [data-testid="version-copy"]').click();
  await dialogReady(page);
  await dialog(page).locator('#copy-target').selectOption(`${otherProject}/${remoteSource.key}`);
  yield 'dialog';
  await dryRun(page);
  yield 'report';
  await page.keyboard.press('Escape');
}

/**
 * A release copied out of the PyPI remote while its page is past its period and the remote is offline (formats/pypi.md Q-PYPI-64,
 * Q-PYPI-7170), as a power user meets it: the version's Copy to… into the platform team's local repository, and the dry run's report, which
 * refuses the version with `pypi_page_stale` and says why in the reader's language. The seed's remote renews its page from an upstream that
 * answers, so the dry run's answer is the server's own with the version refused as the copy refuses it then: each distribution file with
 * the code, the server's sentence and the failure, nothing linked (`staleClosure` of internal/formats/pypi/copy.go).
 */
export async function* pypiStaleCopy(page: Page): AsyncGenerator<string> {
  const text =
    `The remote's stored page of ${pypiProject.name} is past its period and could not be renewed, so whether ${pypiProject.version} was ` +
    `yanked since is not known. ${mainProject}/${pypiRepos.cache} is offline. No request was sent. Copying it again ends the same until that is changed.`;
  const fetch: Schema<'CopyFetchFailure'> = {
    class: 'circuit_open',
    side: 'quader',
    step: 'request',
    code: 'not_cached_offline',
    retry: { decision: 'none', reason: 'repeats', at: null },
    trace: '7c1e0f5a92b84d36a1f4e8027bd95c63',
  };
  // A version is copied through its own operation (R-STOR-119), which answers as the copy of content does.
  const copy = `**/api/v1/projects/*/repositories/${pypiRepos.cache}/packages/${pypiProject.name}/versions/${pypiProject.version}/copy`;
  await page.route(copy, (r) =>
    r.request().method() !== 'POST'
      ? r.fallback()
      : amend<'CopyResult'>(r, (b) => ({
          ...b,
          files: 0,
          folders: 0,
          unchanged: 0,
          bytes: 0,
          versions: b.versions.map((v) => ({
            ...v,
            outcome: 'refused' as const,
            code: 'pypi_page_stale' as const,
            text,
            fetch,
          })),
          messages: [
            {
              level: 'error',
              path: `packages/${pypiProject.name}/acme_client-${pypiProject.version}.tar.gz`,
              code: 'pypi_page_stale',
              text,
              fetch,
            },
          ],
        })),
  );
  // The seed's remote fetches from the local repository, which holds every version first: the version is read as one only the remote holds,
  // whose release the platform team takes into its local repository.
  const detail = `**/api/v1/packages/*/versions/${pypiProject.version}`;
  await page.route(detail, (r) =>
    amend<'PackageVersion'>(r, (b) => ({
      ...b,
      repositories: b.repositories.filter((h) => h.class === 'remote'),
    })),
  );
  await page.reload();
  const acts = page.locator('main [data-testid="version-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await page.locator('.cdk-overlay-container [data-testid="version-copy"]').click();
  await dialogReady(page);
  await dialog(page).locator('#copy-target').selectOption(`${otherProject}/${pypiRepos.local}`);
  await dryRun(page);
  await expect(dialog(page).locator('[data-testid="copy-report"] li.refused')).toHaveCount(1);
  yield 'refused';
  await page.keyboard.press('Escape');
  await page.unroute(detail);
  await page.unroute(copy);
}

/**
 * A version copied out of the npm remote before the remote has read it (formats/npm.md R-NPM-050, Q-NPM-133; Q-UI-2414), as a power user
 * meets it: the version's Copy to… into the web team's local repository. The dry run refuses it with `not_described_yet`, its line
 * "not yet" in the text's colour (Q-UI-2415) with the reason in the reader's words, and leaves Copy on; the copy refuses it again and
 * offers Copy again beside a quiet Close. The seed's remote described its
 * version while the seed ran, so both answers are given in the browser and no copy runs: the seed stays as the other screens expect it.
 */
export async function* notDescribedCopy(page: Page): AsyncGenerator<string> {
  const { name, version } = cachedNpm;
  const text =
    `${name}@${version} is not described in the source yet: a copy stores what the remote reads of the cached tarball (its package.json ` +
    'and README) in the background. Copy it again in a moment.';
  const copy = `**/api/v1/projects/*/repositories/${cachedSources.npmCache}/packages/${name}/versions/${version}/copy`;
  await page.route(copy, (r) =>
    r.request().method() !== 'POST'
      ? r.fallback()
      : answer<'CopyResult'>(r, {
          files: 0,
          folders: 0,
          unchanged: 0,
          bytes: 0,
          messages: [{ level: 'error', path: `${name}/-/${name}-${version}.tgz`, code: 'not_described_yet', text }],
          versions: [
            { package: name, version, targetPackage: name, targetVersion: version, outcome: 'refused', code: 'not_described_yet', text, files: 1 },
          ],
          unreadable: 0,
        }),
  );
  const acts = page.locator('main [data-testid="version-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await page.locator('.cdk-overlay-container [data-testid="version-copy"]').click();
  await dialogReady(page);
  await dialog(page).locator('#copy-target').selectOption(`${mainProject}/npm-internal`);
  await dryRun(page);
  await expect(dialog(page).locator('[data-testid="copy-report"] li.not-yet')).toHaveCount(1);
  await expect(dialog(page).locator('[data-testid="copy-run"]')).toBeEnabled();
  yield 'dry-run';
  await dialog(page).locator('[data-testid="copy-run"]').click();
  await expect(dialog(page).locator('[data-testid="copy-again"]')).toBeEnabled();
  yield 'not-yet';
  await page.keyboard.press('Escape');
  await page.unroute(copy);
}

/**
 * Module versions copied out of the Go remote, one of which no checksum database verified (formats/go.md Q-GO-16940), as a power user meets
 * it: the folder's Copy to… into the local repository, the dry run's note under the version, and the report of the copy, which stays open to
 * say it again. The note is the server's own of the version the seed's remote holds, whose module its private paths name; the target holds that
 * version already, so its line is given in the browser as a first copy's. A second version joins it there, and a third the target holds,
 * whose verification an owner of the module brings (Q-GO-23372); the copy's answer is the dry run's, so no copy runs and the seed stays as
 * the other screens expect it.
 */
export async function* goUnverifiedCopy(page: Page): AsyncGenerator<string> {
  let copied: Schema<'CopyResult'> | undefined;
  const copy = '**/api/v1/content/copy';
  await page.route(copy, (r) => {
    if (copied !== undefined && r.request().postDataJSON().dryRun !== true) return answer<'CopyResult'>(r, copied);
    return amend<'CopyResult'>(r, (b) => {
      const money = `${goPrefix}/money`;
      copied = {
        ...b,
        files: 4,
        unchanged: 0,
        bytes: 5_120,
        versions: [
          ...b.versions.map((v) => ({ ...v, outcome: 'done' as const })),
          { package: money, version: 'v0.9.0', targetPackage: money, targetVersion: 'v0.9.0', outcome: 'done', files: 2 },
          {
            package: money,
            version: 'v0.8.0',
            targetPackage: money,
            targetVersion: 'v0.8.0',
            outcome: 'unchanged',
            files: 2,
            notes: [{ code: 'go_copied_unverified_not_owner', text: `No checksum database has verified ${money} v0.8.0.` }],
          },
        ],
      };
      return copied;
    });
  });
  const acts = page.locator('main [data-testid="folder-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await page.locator('.cdk-overlay-container [data-testid="folder-copy"]').click();
  await dialogReady(page);
  await dialog(page).locator('#copy-target').selectOption(`${otherProject}/${goRepos.local}`);
  await dryRun(page);
  await expect(dialog(page).locator('[data-testid="copy-report"] li')).toHaveCount(3);
  await expect(dialog(page).locator('[data-testid="copy-note"]')).toHaveCount(2);
  yield 'dry-run';
  await dialog(page).locator('[data-testid="copy-run"]').click();
  await expect(dialog(page).locator('[data-testid="copy-note"]')).toHaveCount(2);
  yield 'report';
  await page.keyboard.press('Escape');
  await page.unroute(copy);
}

/**
 * A chart version copied out of the Helm remote whose upstream no longer lists it, without a provenance file (formats/helm.md
 * Q-HELM-15280), as a power user meets it: the version's Copy to… into the payments team's local repository, the dry run's note under the
 * version, and the report of the copy, which stays open to say it again. The seed's remote reads an index that lists every chart, so the
 * version is read as one the remote alone holds and both answers are given in the browser: no copy runs, the seed stays as the other
 * screens expect it.
 */
export async function* helmProvenanceCopy(page: Page): AsyncGenerator<string> {
  const { name, version } = helmChart;
  const source = `${mainProject}/${helmRepos.cache}`;
  const detail = `**/api/v1/packages/*/versions/${version}`;
  await page.route(detail, (r) =>
    amend<'PackageVersion'>(r, (b) => ({
      ...b,
      repositories: b.repositories.slice(0, 1).map((h) => ({ ...h, key: source, class: 'remote' as const, arrivedBy: 'fetch' as const })),
    })),
  );
  const copy = `**/api/v1/projects/*/repositories/${helmRepos.cache}/packages/${name}/versions/${version}/copy`;
  await page.route(copy, (r) =>
    r.request().method() !== 'POST'
      ? r.fallback()
      : answer<'CopyResult'>(r, {
          files: 1,
          folders: 0,
          unchanged: 0,
          bytes: 1_204,
          messages: [],
          versions: [
            {
              package: name,
              version,
              targetPackage: name,
              targetVersion: version,
              outcome: 'done',
              files: 1,
              notes: [
                {
                  code: 'helm_provenance_unknown',
                  text:
                    `The upstream of ${source} no longer lists ${name} ${version}, and ${source} got no provenance file of it: whether the ` +
                    'chart was signed is not known.',
                },
              ],
            },
          ],
          unreadable: 0,
        }),
  );
  await page.reload();
  const acts = page.locator('main [data-testid="version-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await page.locator('.cdk-overlay-container [data-testid="version-copy"]').click();
  await dialogReady(page);
  await dialog(page).locator('#copy-target').selectOption(`${otherProject}/${helmRepos.local}`);
  await dryRun(page);
  await expect(dialog(page).locator('[data-testid="copy-note"]')).toHaveCount(1);
  yield 'dry-run';
  await dialog(page).locator('[data-testid="copy-run"]').click();
  await expect(dialog(page).locator('[data-testid="copy-note"]')).toHaveCount(1);
  yield 'report';
  await page.keyboard.press('Escape');
  await page.unroute(detail);
  await page.unroute(copy);
}
