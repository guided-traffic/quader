import { describe, expect, it } from 'vitest';
import { CopyApi, CopyCode, CopyVersionResult } from '../../../api/copy-api';
import { FilesApi } from '../../../api/files-api';
import { RepositoriesApi } from '../../../api/repositories-api';
import { FakeFilesApi, FakeRepositoriesApi, GENERIC_FORMAT, PACKAGE_FORMAT } from '../../../api/testing/fakes-catalog';
import { FakeCopyApi, copyResult } from '../../../api/testing/fakes-copy';
import { AgentForms } from '../../../shared/agent-fill';
import { Get, click, expectState, openDialog, serverFailure, until } from '../../../testing/states';
import { CopyDialog, CopyDialogData } from './copy-dialog';

/**
 * The copy and move dialog (R-UI-013, R-STOR-119), as the pages open it (width 40 rem): a deep file of a long-named generic repository
 * copied to a folder with many subfolders, with the dry run's report of refused files; a long-named npm version's dry run by version with a
 * renaming format's Advanced open; a chart, a Conan recipe and a Conda file, each refused or noted in its format's words; and a refusal of
 * the whole request.
 */
const longProject = 'platform-engineering';
const longRepo = 'generic-build-outputs-of-the-customer-portal-release-train';

function fill(get: Get, renames = false): void {
  const repos = get(RepositoriesApi) as FakeRepositoriesApi;
  repos.formatsResult = [GENERIC_FORMAT, { ...PACKAGE_FORMAT, renames }];
  repos.repositories.push(
    { key: longRepo, project: longProject, class: 'local', format: 'generic' } as never,
    { key: 'generic-release-candidates-for-the-quarterly-customer-drop', project: longProject, class: 'local', format: 'generic' } as never,
    { key: 'archive', project: 'ops', class: 'local', format: 'generic' } as never,
    { key: 'npm-internal-release-candidates', project: longProject, class: 'local', format: 'npm' } as never,
    { key: 'npm-internal', project: longProject, class: 'local', format: 'npm' } as never,
  );
  (get(FilesApi) as FakeFilesApi).tree.set(
    `${longProject}/generic-release-candidates-for-the-quarterly-customer-drop`,
    [
      { path: 'customer-portal', kind: 'folder' as const },
      { path: 'customer-portal/2026.12.0-rc.4', kind: 'folder' as const },
      { path: 'customer-portal/2026.12.0-rc.4/windows-x64', kind: 'folder' as const },
      ...Array.from({ length: 26 }, (_, i) => ({
        path: `customer-portal/2026.12.0-rc.4/windows-x64/installer-build-${String(i + 1).padStart(3, '0')}-signed-and-notarized`,
        kind: 'folder' as const,
      })),
    ],
  );
}

const file: CopyDialogData = {
  source: {
    kind: 'path',
    repository: `${longProject}/${longRepo}`,
    format: 'generic',
    path: 'customer-portal/2026.12.0-rc.4/windows-x64/customer-portal-installer-2026.12.0-rc.4-windows-x64.msi',
  },
};

const version: CopyDialogData = {
  source: {
    kind: 'version',
    repositories: [`${longProject}/npm-internal-release-candidates`],
    format: 'npm',
    name: '@platform-engineering/customer-portal-api-client-generated',
    version: '2026.12.0-rc.4.build.20261213',
    versionName: '2026.12.0-rc.4.build.20261213',
  },
};

/** A version of a format, or a path of a repository that keeps its versions' paths, and what the dry run answers of its one version. */
interface FormatCase {
  readonly format: string;
  readonly path?: string;
  readonly name: string;
  readonly version: string;
  readonly answer: Partial<CopyVersionResult>;
}

const formatCases: Readonly<Record<string, FormatCase>> = {
  'copy-dialog-helm-refused': {
    format: 'helm',
    name: 'customer-portal-platform-services-umbrella',
    version: '2026.12.0-rc.4',
    answer: {
      outcome: 'refused',
      code: 'helm_version_exists',
      text: 'customer-portal-platform-services-umbrella 2026.12.0-rc.4 is published; a published chart version is never replaced. Publish a new version.',
    },
  },
  'copy-dialog-conan-refused': {
    format: 'conan',
    path: 'customer-portal-crypto/2026.12.0-rc.4/platform/stable/5b1c0f7e2d9a4c386f0b7e1d2c3a4b59/package/8f0f3a7c1d2e4b5a69788796a5b4c3d2e1f00f1e',
    name: 'customer-portal-crypto',
    version: '2026.12.0-rc.4@platform/stable',
    answer: {
      outcome: 'refused',
      code: 'conan_recipe_missing',
      text:
        'The target does not hold the recipe revision 5b1c0f7e2d9a4c386f0b7e1d2c3a4b59 of this binary; copy the folder of the recipe revision ' +
        'with its binaries.',
    },
  },
  'copy-dialog-conan-metadata': {
    format: 'conan',
    name: 'customer-portal-crypto',
    version: '2026.12.0-rc.4@platform/stable',
    answer: {
      outcome: 'done',
      files: 9,
      notes: [
        {
          code: 'conan_metadata_missing',
          text:
            'Whether the upstream of platform-engineering/conan-internal-release-candidates has files below metadata/ of ' +
            'customer-portal-crypto/2026.12.0-rc.4@platform/stable could not be learned; a copy made again later asks for them again.',
        },
      ],
    },
  },
  'copy-dialog-conda-refused': {
    format: 'conda',
    path: 'linux-64/customer-portal-inference-runtime-2026.12.0rc4-py313h7c1a2b3_cuda126.conda',
    name: 'customer-portal-inference-runtime',
    version: '2026.12.0rc4',
    answer: {
      outcome: 'refused',
      code: 'conda_name_full',
      text:
        'customer-portal-inference-runtime in linux-64 of this repository is full: its shard would pass what Quader reads of one shard (64 MiB). ' +
        "The limit is Quader's own; no setting raises it. Nothing was stored. Delete builds of the package that are no longer needed, for " +
        'example by a cleanup rule.',
    },
  },
};

describe('the copy and move dialog in a browser (R-UI-013, R-UI-173, R-UI-175, R-UI-215)', () => {
  it('a deep file to a folder of many subfolders, and the dry run\'s refused files', async () => {
    await expectState('copy-dialog-file-report', async () => {
      const { panel, get } = await openDialog(CopyDialog, { width: '40rem', data: file, setup: (g) => fill(g) });
      await until(() => !!panel.querySelector('.browse'), 'the browse');
      (get(CopyApi) as FakeCopyApi).answer = () => ({
        done: true,
        result: copyResult({
          files: 3,
          unchanged: 1,
          bytes: 734_003_200,
          messages: Array.from({ length: 12 }, (_, i) => ({
            level: 'error' as const,
            path: `customer-portal/2026.12.0-rc.4/windows-x64/customer-portal-installer-2026.12.0-rc.4-windows-x64-part-${i + 1}.cab`,
            code: 'exists',
            text: 'The target exists with other content and overwrite is false.',
          })),
        }),
      });
      await click(panel, 'Dry run');
      await until(() => !!panel.querySelector('[data-testid="copy-report"]'), 'the report');
    });
  });

  it('R-STOR-019 what the source holds back or the reader may not read, by reason, beside what is copied', async () => {
    await expectState('copy-dialog-held-report', async () => {
      const { panel, get } = await openDialog(CopyDialog, { width: '40rem', data: file, setup: (g) => fill(g) });
      await until(() => !!panel.querySelector('.browse'), 'the browse');
      const held = (name: string, code: CopyCode) => ({
        level: 'error' as const,
        path: `customer-portal/2026.12.0-rc.4/windows-x64/${name}`,
        code,
        text: 'The source does not serve you this file now, so it is not copied.',
      });
      (get(CopyApi) as FakeCopyApi).answer = () => ({
        done: true,
        result: copyResult({
          files: 3,
          bytes: 734_003_200,
          unreadable: 4,
          messages: [
            held('customer-portal-setup-helper.exe', 'malware_found'),
            held('customer-portal-installer-2026.12.0-rc.4-windows-x64.msi', 'malware_check_pending'),
            held('customer-portal-symbols.zip', 'vulnerability_blocked'),
            held('customer-portal-debug-image.iso', 'payload_too_large'),
          ],
        }),
      });
      await click(panel, 'Dry run');
      await until(() => !!panel.querySelector('[data-testid="copy-unreadable"]'), 'the report');
    });
  });

  it('a long-named version by version, Advanced open where the format renames', async () => {
    await expectState('copy-dialog-version-report', async () => {
      const { panel, get } = await openDialog(CopyDialog, { width: '40rem', data: version, setup: (g) => fill(g, true) });
      await until(() => !!panel.querySelector('quader-disclosure'), 'Advanced');
      panel.querySelector<HTMLButtonElement>('quader-disclosure button[aria-expanded]')!.click();
      const v = version.source.kind === 'version' ? version.source : null;
      (get(CopyApi) as FakeCopyApi).answer = () => ({
        done: true,
        result: copyResult({
          versions: [
            {
              package: v!.name,
              version: v!.version,
              targetPackage: v!.name,
              targetVersion: v!.version,
              outcome: 'refused',
              code: 'shadows_remote_package',
              text: 'A remote repository of a virtual repository that contains the target serves this package name; a holder of manage on it may copy it.',
              files: 1,
            },
          ],
        }),
      });
      await click(panel, 'Dry run');
      await until(() => !!panel.querySelector('[data-testid="copy-report"]'), 'the report');
    });
  });

  it('R-REPO-048 a version whose package comes from the target from now on', async () => {
    await expectState('copy-dialog-in-front', async () => {
      const { panel, get } = await openDialog(CopyDialog, { width: '40rem', data: version, setup: (g) => fill(g) });
      await until(() => panel.querySelector<HTMLButtonElement>('[data-testid="copy-dry-run"]')?.disabled === false, 'the target');
      const v = version.source.kind === 'version' ? version.source : null;
      (get(CopyApi) as FakeCopyApi).answer = () => ({
        done: true,
        result: copyResult({
          versions: [
            {
              package: v!.name,
              version: v!.version,
              targetPackage: v!.name,
              targetVersion: v!.version,
              outcome: 'done',
              files: 1,
              notes: [
                {
                  code: 'shadows_remote',
                  text: 'not shown',
                  inFront: {
                    repository: `${longProject}/npm-internal`,
                    claimed: false,
                    pairs: [{ virtual: `${longProject}/npm`, remote: `${longProject}/npm-registry-of-the-customer-portal-vendors` }],
                    more: false,
                  },
                },
              ],
            },
          ],
        }),
      });
      await click(panel, 'Dry run');
      await until(() => !!panel.querySelector('[data-testid="copy-report"]'), 'the report');
    });
  });

  it('R-UI-013 a version that every repository the caller may write to holds', async () => {
    await expectState('copy-dialog-all-held', async () => {
      const source = { ...version.source, repositories: [`${longProject}/npm-internal-release-candidates`, `${longProject}/npm-internal`] } as CopyDialogData['source'];
      const { panel } = await openDialog(CopyDialog, {
        width: '40rem',
        data: { source },
        setup: (g) => {
          fill(g);
          const repos = g(RepositoriesApi) as FakeRepositoriesApi;
          repos.repositories = repos.repositories.filter((r) => r.format !== 'npm' || r.project === longProject);
        },
      });
      await until(() => !!panel.querySelector('[data-testid="copy-no-target"]'), 'the sentence');
    });
  });

  it('R-UI-299 a version whose source could not fetch a file: why, and the cause with its trace ID under Technical details', async () => {
    await expectState('copy-dialog-fetch-failed', async () => {
      const remote = { ...version.source, repositories: [`${longProject}/npm-registry-of-the-customer-portal-vendors`] } as CopyDialogData['source'];
      const { panel, get } = await openDialog(CopyDialog, {
        width: '40rem',
        data: { source: remote },
        setup: (g) => {
          fill(g);
          (g(RepositoriesApi) as FakeRepositoriesApi).repositories.push({
            key: 'npm-registry-of-the-customer-portal-vendors',
            project: longProject,
            class: 'remote',
            format: 'npm',
          } as never);
        },
      });
      await until(() => panel.querySelector<HTMLButtonElement>('[data-testid="copy-dry-run"]')?.disabled === false, 'the target');
      const v = version.source.kind === 'version' ? version.source : null;
      (get(CopyApi) as FakeCopyApi).answer = () => ({
        done: true,
        result: copyResult({
          files: 0,
          versions: [
            {
              package: v!.name,
              version: v!.version,
              targetPackage: v!.name,
              targetVersion: v!.version,
              outcome: 'refused',
              code: 'conan_not_cached',
              text: 'The remote does not hold a file of the revision and could not fetch it. The upstream answered 503. Copy it again later.',
              files: 1,
              fetch: {
                class: 'upstream_error',
                side: 'upstream',
                step: 'status',
                code: 'upstream_error',
                status: 503,
                retry: { decision: 'none', reason: 'may_pass', at: null },
                trace: '7f3c9a2e5b8d4f1a6c0e9b3d7a5f2c8e',
              },
            },
          ],
        }),
      });
      await click(panel, 'Dry run');
      await until(() => !!panel.querySelector('quader-technical-details button'), 'the report');
      panel.querySelector<HTMLButtonElement>('quader-technical-details button')!.click();
    });
  });

  for (const [name, c] of Object.entries(formatCases)) {
    it(`R-STOR-119 ${name}: the dry run's answer in the format's words, its technical details open`, async () => {
      await expectState(name, async () => {
        const repository = `${longProject}/${c.format}-internal-release-candidates`;
        const source: CopyDialogData['source'] = c.path
          ? { kind: 'path', repository, format: c.format, path: c.path }
          : { kind: 'version', repositories: [repository], format: c.format, name: c.name, version: c.version, versionName: c.version };
        const { panel, get } = await openDialog(CopyDialog, {
          width: '40rem',
          data: { source },
          setup: (g) => {
            const repos = g(RepositoriesApi) as FakeRepositoriesApi;
            repos.formatsResult = [{ ...PACKAGE_FORMAT, name: c.format }];
            repos.repositories.push({ key: `${c.format}-internal`, project: longProject, class: 'local', format: c.format } as never);
          },
        });
        await until(() => panel.querySelector<HTMLButtonElement>('[data-testid="copy-dry-run"]')?.disabled === false, 'the target');
        (get(CopyApi) as FakeCopyApi).answer = () => ({
          done: true,
          result: copyResult({
            versions: [{ package: c.name, version: c.version, targetPackage: c.name, targetVersion: c.version, outcome: 'done', files: 1, ...c.answer }],
          }),
        });
        await click(panel, 'Dry run');
        await until(() => !!panel.querySelector('quader-technical-details button'), 'the report');
        panel.querySelector<HTMLButtonElement>('quader-technical-details button')!.click();
      });
    });
  }

  it('R-AGENT-014 the replacement the assistant filled: the bar at the checkbox\'s row and its line, not over Advanced', async () => {
    await expectState('copy-dialog-overwrite-filled', async () => {
      const { panel, get } = await openDialog(CopyDialog, { width: '40rem', data: file, setup: (g) => fill(g) });
      await until(() => !!panel.querySelector('quader-disclosure button[aria-expanded]'), 'Advanced');
      panel.querySelector<HTMLButtonElement>('quader-disclosure button[aria-expanded]')!.click();
      await until(() => !!panel.querySelector('.check-row'), 'the replacement');
      expect(get(AgentForms).current()!.fill({ overwrite: true }).set).toEqual(['overwrite']);
      await until(() => !!panel.querySelector('quader-agent-mark.on .agent-mark-line'), 'the mark');
      const row = panel.querySelector<HTMLElement>('.check-row')!;
      const mark = panel.querySelector<HTMLElement>('quader-agent-mark.on')!;
      // The row and the mark carry the bar, the disclosure's content does not; the bar joins the row exactly, also where it is short.
      expect(getComputedStyle(row).borderInlineStartWidth).toBe('3px');
      expect(getComputedStyle(row.parentElement!).borderInlineStartWidth).toBe('0px');
      await until(() => mark.style.getPropertyValue('--agent-mark-reach') !== '', 'the reach');
      const reach = mark.getBoundingClientRect().top - row.getBoundingClientRect().bottom;
      expect(parseFloat(getComputedStyle(mark, '::before').height)).toBeCloseTo(reach, 0);
    });
  });

  it('its refusal by the server, whole', async () => {
    await expectState('copy-dialog-refused', async () => {
      const { panel, get } = await openDialog(CopyDialog, { width: '40rem', data: file, setup: (g) => fill(g) });
      await until(() => !!panel.querySelector('#copy-target'), 'the targets');
      (get(CopyApi) as FakeCopyApi).failure = serverFailure();
      await click(panel, 'Copy');
      await until(() => !!panel.querySelector('quader-error-notice'), 'the notice');
    });
  });
});
