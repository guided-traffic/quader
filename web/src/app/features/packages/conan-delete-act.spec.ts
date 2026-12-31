import { Router } from '@angular/router';
import { vi } from 'vitest';
import { CleanupApi } from '../../api/cleanup-api';
import { FilesApi } from '../../api/files-api';
import { PackageFile, PackageSummary, PackageVersion, PackagesApi } from '../../api/packages-api';
import { SessionApi } from '../../api/session-api';
import { SignaturesApi } from '../../api/signatures-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeFilesApi } from '../../api/testing/fakes-catalog';
import { FakeCleanupApi } from '../../api/testing/fakes-cleanup';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { FakeSignaturesApi, repositoryReport, sigstoreEntry } from '../../api/testing/fakes-signatures';
import { expectAccessible, inProject, renderScreen, settle, text } from '../../testing/screen';
import { formatTime } from '../../shared/time-format';
import { conanDeleteQuestion } from './conan-delete-act';
import { PackageVersionPage } from './package-version';

/*
 * Delete of a Conan recipe revision or binary and the mark of a signed revision on a version's tab Revisions (formats/conan.md R-CONAN-015,
 * R-CONAN-029, Q-CONAN-76, Q-CONAN-77), and the badge of a revision a cleanup rule scheduled (R-STOR-041): the page against the fakes, a version of two recipe revisions and one binary, metadata of a few
 * hundred bytes.
 */

const NEW = 'ab'.repeat(16);
const OLD = '34'.repeat(16);
const PKG = 'cd'.repeat(20);
const PREV = 'ef'.repeat(16);
const BASE = 'acme-zip/1.3.1/_/_';
const NEW_AT = '2026-12-19T11:37:00Z';
const OLD_AT = '2026-12-01T08:00:00Z';
const GONE_AT = '2026-12-21T10:00:00Z';

const SUMMARY: PackageSummary = {
  id: 'pkg_conan_zip',
  format: 'conan',
  name: 'acme-zip',
  description: 'A zip library.',
  latestVersion: '1.3.1',
  keywords: [],
  repositories: ['web/cpp'],
  createdAt: OLD_AT,
  updatedAt: NEW_AT,
  versionCount: 2,
  downloadCount: 0,
};

function file(path: string, state: 'none' | 'unsupported' = 'none'): PackageFile {
  return {
    path,
    sizeBytes: 64,
    storedAt: NEW_AT,
    sha256: '0'.repeat(64),
    sha1: '0'.repeat(40),
    downloadUrl: `https://quader.example/api/conan/web/cpp/${path}`,
    contentUrl: `/api/v1/projects/web/repositories/cpp/content/${path}`,
    signatures: { state, stale: false },
  } as PackageFile;
}

/**
 * The version's metadata and files as view.go sends them: the newest recipe revision with one binary, an older one without. gone is a
 * remote's version whose upstream no longer lists the older revision and the binary's newest package revision (R-REPO-079).
 */
function version(revisions: readonly string[], signed: boolean, pending: readonly object[] = [], gone = false): PackageVersion {
  const binary = {
    configuration: ['Linux', 'x86_64', 'gcc 13', 'Release'],
    settings: [{ name: 'os', value: 'Linux' }],
    options: [],
    packageId: PKG,
    revision: PREV,
    time: NEW_AT,
    revisions: 2,
    size: 2048,
    ...(gone ? { upstreamGone: { at: GONE_AT } } : {}),
  };
  const rows = [
    { revision: NEW, time: NEW_AT, binaries: [binary], binariesTotal: 1 },
    { revision: OLD, time: OLD_AT, binaries: [], binariesTotal: 0, ...(gone ? { upstreamGone: { at: GONE_AT } } : {}) },
  ].filter((r) => revisions.includes(r.revision));
  const files = rows.flatMap((r) => [
    file(`${BASE}/${r.revision}/export/conanfile.py`),
    file(`${BASE}/${r.revision}/export/conanmanifest.txt`, signed && r.revision === NEW ? 'unsupported' : 'none'),
    ...r.binaries.map((b) => file(`${BASE}/${r.revision}/package/${b.packageId}/${b.revision}/conanmanifest.txt`)),
  ]);
  return {
    packageId: SUMMARY.id,
    format: 'conan',
    name: 'acme-zip',
    version: '1.3.1',
    prerelease: false,
    publishedAt: NEW_AT,
    arrivedBy: 'upload',
    licenses: [],
    keywords: [],
    sizeBytes: 4096,
    sizePartial: false,
    downloadCount: 0,
    lastDownloadedAt: null,
    hasReadme: false,
    metadata: {
      kind: 'conan-recipe',
      recipe: { name: 'acme-zip', version: '1.3.1' },
      revision: { revision: rows[0]?.revision ?? '', time: rows[0]?.time ?? '', count: rows.length },
      revisions: rows,
      pending,
      upstream: gone,
    },
    repositories: [{ key: 'web/cpp', class: gone ? 'remote' : 'local', publishedAt: NEW_AT, arrivedBy: gone ? 'fetch' : 'upload', available: true, badge: false }],
    files,
  } as unknown as PackageVersion;
}

async function open(options: { allow?: boolean; signed?: boolean; revisions?: readonly string[]; pending?: readonly object[]; gone?: boolean; scheduled?: readonly object[] } = {}) {
  const r = await renderScreen(
    PackageVersionPage,
    inProject({
      inputs: { format: 'conan', name: 'acme-zip', version: '1.3.1', tab: 'files' },
      setup: (get) => {
        const fake = get(PackagesApi) as FakePackagesApi;
        fake.packages.push(structuredClone(SUMMARY));
        fake.versionList.push({ ...version(options.revisions ?? [NEW, OLD], options.signed ?? false, options.pending, options.gone), ...(options.scheduled ? { revisionCleanup: options.scheduled } : {}), readme: null } as never);
        (get(SessionApi) as FakeSessionApi).allow = (c) => (options.allow ?? true) && c.action === 'delete' && c.repository === 'web/cpp';
        (get(SignaturesApi) as FakeSignaturesApi).versionReport = {
          packageId: SUMMARY.id,
          version: '1.3.1',
          repositories: [
            repositoryReport({
              repository: 'web/cpp',
              state: 'unsupported',
              signatures: [
                sigstoreEntry({ role: 'publisher', scheme: 'unknown', state: 'unsupported', reason: 'scheme_unknown', schemeName: 'openssl-dgst (acme)', path: `${BASE}/${NEW}/export/conanmanifest.txt` }),
              ],
            }),
          ],
        };
        // The repository's files as the fake's tree: a delete of a folder below it succeeds.
        (get(FilesApi) as FakeFilesApi).tree.set('web/cpp', []);
        vi.spyOn(get(Router), 'navigate').mockResolvedValue(true);
      },
    }),
  );
  return { ...r, fake: r.get(PackagesApi) as FakePackagesApi, files: r.get(FilesApi) as FakeFilesApi, router: r.get(Router) };
}

type Opened = Awaited<ReturnType<typeof open>>;

const revisionRows = (r: Opened) => [...r.root.querySelectorAll<HTMLTableRowElement>('[data-testid="conan-revisions"] tbody tr')];
const binaryRows = (r: Opened) => [...r.root.querySelectorAll<HTMLTableRowElement>('[data-testid="conan-binaries"] tbody tr')];
const deleteOf = (row: Element) => row.querySelector<HTMLButtonElement>('[data-testid="conan-delete"]');
const dialog = () => document.querySelector<HTMLElement>('.quader-dialog')!;
const confirm = () => [...dialog().querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Delete')!;

describe('Delete of a Conan recipe revision or binary', () => {
  it('R-CONAN-015 the question names the part by its time or configuration, says what goes with it and where it goes', () => {
    const trash = { enabled: true, retentionDays: 14 };
    const part = { version: 'acme-zip 1.3.1', time: NEW_AT, configuration: '', with: 3, latest: true, only: false } as const;
    const at = formatTime(NEW_AT);
    expect(conanDeleteQuestion({ ...part, part: 'recipe' }, trash)).toEqual({
      title: `Delete the recipe revision of ${at}?`,
      lines: [
        'It is the latest recipe revision of acme-zip 1.3.1: an install without a lockfile then takes the next older one.',
        'Its 3\u00a0binaries go with it.',
        'It goes to the trash can and can be restored for 14\u00a0days.',
      ],
    });
    expect(conanDeleteQuestion({ ...part, part: 'recipe', with: 0, only: true }, null).lines).toEqual([
      'It is the only recipe revision of acme-zip 1.3.1: the version goes with it.',
      'It is deleted for good.',
    ]);
    expect(conanDeleteQuestion({ ...part, part: 'recipe', with: 1, latest: false }, null).lines.slice(0, 2)).toEqual([
      'It is an older recipe revision of acme-zip 1.3.1.',
      'Its binary goes with it.',
    ]);
    expect(conanDeleteQuestion({ ...part, part: 'binary', configuration: 'Linux · x86_64', with: 2 }, trash)).toEqual({
      title: 'Delete the binary Linux · x86_64?',
      lines: [
        `It is a binary of the recipe revision of ${at} of acme-zip 1.3.1.`,
        'Its 2\u00a0package revisions go with it.',
        'It goes to the trash can and can be restored for 14\u00a0days.',
      ],
    });
  });

  it('R-CONAN-015 R-UI-213 a holder of delete deletes a recipe revision after the question; its folder goes and the list reads again', async () => {
    const r = await open();
    expect(revisionRows(r).map((row) => deleteOf(row)?.getAttribute('aria-label'))).toEqual([
      `Delete the recipe revision of ${formatTime(NEW_AT)}`,
      `Delete the recipe revision of ${formatTime(OLD_AT)}`,
    ]);
    // The server removes the revision: the next read of the version lists the newer one alone.
    r.files.deleteItem = async (repository, path) => {
      r.files.deleted.push(`${repository}/${path}`);
      const v = r.fake.versionList.find((x) => x.packageId === SUMMARY.id)!;
      Object.assign(v, version([NEW], false));
      return { done: true };
    };
    deleteOf(revisionRows(r)[1]!)!.click();
    await settle(r.fixture);
    expect(text(dialog())).toContain(`Delete the recipe revision of ${formatTime(OLD_AT)}?`);
    expect(text(dialog())).toContain('It is an older recipe revision of acme-zip 1.3.1.');
    await expectAccessible(dialog());
    confirm().click();
    await settle(r.fixture);
    expect(r.files.deleted).toEqual([`web/cpp/${BASE}/${OLD}`]);
    expect(revisionRows(r)).toHaveLength(1);
    expect(r.router.navigate).not.toHaveBeenCalled();
  });

  it('R-CONAN-015 Cancel deletes nothing; a binary\'s Delete takes its folder with every package revision', async () => {
    const r = await open();
    deleteOf(binaryRows(r)[0]!)!.click();
    await settle(r.fixture);
    expect(text(dialog())).toContain('Delete the binary Linux · x86_64 · gcc 13 · Release?');
    expect(text(dialog())).toContain('Its 2 package revisions go with it.');
    [...dialog().querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Cancel')!.click();
    await settle(r.fixture);
    expect(r.files.deleted).toEqual([]);
    deleteOf(binaryRows(r)[0]!)!.click();
    await settle(r.fixture);
    confirm().click();
    await settle(r.fixture);
    expect(r.files.deleted).toEqual([`web/cpp/${BASE}/${NEW}/package/${PKG}`]);
  });

  it('R-CONAN-015 the only recipe revision takes the version: the page goes to the package', async () => {
    const r = await open({ revisions: [NEW] });
    deleteOf(revisionRows(r)[0]!)!.click();
    await settle(r.fixture);
    expect(text(dialog())).toContain('It is the only recipe revision of acme-zip 1.3.1: the version goes with it.');
    confirm().click();
    await settle(r.fixture);
    expect(r.files.deleted).toEqual([`web/cpp/${BASE}/${NEW}`]);
    expect(r.router.navigate).toHaveBeenCalledWith(['/projects', 'web', 'packages', 'conan', 'acme-zip']);
  });

  it('R-CONAN-015 a reader who may not delete sees no Delete and no column for it', async () => {
    const r = await open({ allow: false });
    expect(r.root.querySelector('[data-testid="conan-delete"]')).toBeNull();
    expect(binaryRows(r)[0]!.querySelectorAll('td.actions')).toHaveLength(0);
    expect(revisionRows(r)).toHaveLength(2);
  });
});

describe('The signature of a Conan revision', () => {
  it('R-CONAN-029 a revision a plugin signed reads Scheme not supported with the plugin\'s method and provider; an unsigned one nothing', async () => {
    const r = await open({ signed: true, allow: false });
    const heads = [...r.root.querySelectorAll('[data-testid="conan-revisions"] thead th')].map((th) => text(th));
    expect(heads).toContain('Signature');
    const [signed, unsigned] = revisionRows(r);
    expect(text(signed!.querySelector('[data-testid="conan-signature"]')!)).toBe('Scheme not supported');
    expect(text(signed!)).toContain('openssl-dgst (acme)');
    expect(unsigned!.querySelector('[data-testid="conan-signature"]')).toBeNull();
    // The binary's manifest carries no signature: its column stays away.
    expect([...r.root.querySelectorAll('[data-testid="conan-binaries"] thead th')].map((th) => text(th))).not.toContain('Signature');
    await expectAccessible(r.root);
  });

  it('R-CONAN-029 no revision signed: no column Signature and no read of the signatures', async () => {
    const r = await open({ allow: false });
    expect([...r.root.querySelectorAll('[data-testid="conan-revisions"] thead th')].map((th) => text(th))).not.toContain('Signature');
    expect((r.get(SignaturesApi) as FakeSignaturesApi).calls.filter((c) => c.op === 'version')).toEqual([]);
  });
});

describe('An unfinished Conan upload', () => {
  it('R-CONAN-014 its folder link names the holder once: the key the server sends is already qualified', async () => {
    const r = await open({ allow: false, pending: [{ revision: OLD, packageId: '', time: OLD_AT, files: 1 }] });
    const link = r.root.querySelector<HTMLAnchorElement>('[data-testid="conan-pending"] a[href]')!;
    expect(link.getAttribute('href')).toBe(`/projects/web/repositories/cpp/files/${BASE}/${OLD}/export`);
  });
});

describe('A Conan revision its upstream no longer lists', () => {
  it('R-REPO-079 the revision and the binary carry the version\'s mark No longer upstream, titled with the revision; the others none', async () => {
    const r = await open({ gone: true, allow: false });
    const marks = (row: Element) => [...row.querySelectorAll('[data-testid="upstream-gone-mark"]')];
    const [newest, older] = revisionRows(r);
    expect(marks(newest!)).toHaveLength(0);
    expect(marks(older!).map((m) => text(m).replace('cloud_off', ''))).toEqual(['No longer upstream']);
    expect(marks(older!)[0]!.getAttribute('title')).toContain('no longer offers this revision');
    expect(marks(binaryRows(r)[0]!).map((m) => text(m).replace('cloud_off', ''))).toEqual(['No longer upstream']);
    // The version's own mark stays away: its upstream still lists the newest revision.
    expect(r.root.querySelector('[data-testid="upstream-gone-note"]')).toBeNull();
    await expectAccessible(r.root);
  });
});

describe('A Conan revision a cleanup rule scheduled', () => {
  const cleanup = { markId: 'm1', rule: 'newest-revision', scope: 'repository', repository: 'web/cpp', markedAt: NEW_AT, executeAt: '2027-12-19T10:30:00Z' };
  const badge = (row: Element) => row.querySelector('[data-testid="cleanup-badge"]');
  const keep = (row: Element) => row.querySelector<HTMLButtonElement>('[data-testid="cleanup-keep"]');

  it('R-CONAN-026 R-STOR-041 its row alone carries the badge; Keep reads the version again and the badge goes', async () => {
    const r = await open({ scheduled: [{ revision: OLD, cleanup }] });
    const [newest, older] = revisionRows(r);
    expect(badge(newest!)).toBeNull();
    expect(text(badge(older!)!)).toMatch(/^auto_deleteDeletion 19\.12\.2027 /);
    expect(r.root.querySelector('quader-page-header [data-testid="cleanup-badge"]')).toBeNull();
    await expectAccessible(r.root);
    // The server drops the mark: the next read of the version names no scheduled revision.
    const v = r.fake.versionList.find((x) => x.packageId === SUMMARY.id)!;
    delete (v as { revisionCleanup?: unknown }).revisionCleanup;
    keep(older!)!.click();
    await settle(r.fixture);
    expect((r.get(CleanupApi) as FakeCleanupApi).calls).toEqual([{ op: 'keep', body: 'm1' }]);
    expect(revisionRows(r).map((row) => badge(row))).toEqual([null, null]);
  });

  it('R-CONAN-026 R-STOR-041 a reader who may not delete sees the badge without Keep', async () => {
    const r = await open({ allow: false, scheduled: [{ revision: OLD, cleanup }] });
    expect(revisionRows(r).map((row) => !!badge(row))).toEqual([false, true]);
    expect(r.root.querySelector('[data-testid="cleanup-keep"]')).toBeNull();
  });
});
