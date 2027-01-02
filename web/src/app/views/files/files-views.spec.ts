import { vi } from 'vitest';
import { signal } from '@angular/core';
import { CleanupApi } from '../../api/cleanup-api';
import { FileReads } from '../../api/file-reads';
import { FilesApi, Item } from '../../api/files-api';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeCleanupApi } from '../../api/testing/fakes-cleanup';
import { FakeFilesApi } from '../../api/testing/fakes-catalog';
import { Notifier } from '../../core/notifier';
import { CleanupMarkActs } from '../../features/packages/cleanup-mark-acts';
import { formatTime } from '../../shared/time-format';
import { answerOf, renderScreen, text } from '../../testing/screen';
import { CLEANUP_MARK_ACTS } from '../acts';
import { FileView } from './file-view';
import { FilesHead } from './files-head';
import { FolderView } from './folder-view';

// The views of a repository's folders and files (R-UI-223), composed without a page's acts, with the main installation's binding of
// their reads (FileReads to FilesApi, provideViewReads) and its fakes. Fixtures of a few entries; the file runs in about a second.

const file = (over: Partial<Item> = {}): Item => ({
  repository: 'web/generic-local',
  path: 'releases/1.0/app.zip',
  kind: 'file',
  size: 2048,
  mediaType: 'application/zip',
  digests: { sha256: 'a'.repeat(64), md5: 'd'.repeat(32) },
  contentStatus: 'ok',
  downloadUrl: 'https://quader.example.net/files/web/generic-local/releases/1.0/app.zip',
  contentUrl: '/api/v1/projects/web/repositories/generic-local/content/releases/1.0/app.zip',
  created: { at: '2026-11-21T08:00:00Z', by: 'user:priya' },
  modified: { at: '2026-11-21T08:00:00Z', by: 'user:priya' },
  updatedAt: '2026-11-21T08:00:00Z',
  package: null,
  upstreamUrl: null,
  signatures: { state: 'none', stale: false },
  itemUrl: 'https://quader.example.net/api/v1/projects/web/repositories/generic-local/items?path=releases/1.0/app.zip',
  ...over,
});

describe('The views of a repository\'s files (R-UI-223)', () => {
  it("R-UI-223 the folder's view reads through FileReads, which the main installation binds to its FilesApi, and draws no act of its own", async () => {
    const { root, get } = await renderScreen(FolderView, {
      inputs: { repository: 'web/generic-local', path: 'releases/1.0', generic: true, filesAddress: 'https://quader.example.net/files/web/generic-local' },
    });
    expect(get(FileReads)).toBe(get(FilesApi));
    expect((get(FilesApi) as FakeFilesApi).childCalls.map((c) => c.path)).toEqual(['releases/1.0']);
    expect([...root.querySelectorAll('tbody .entry-name')].map((e) => text(e))).toEqual(['app.zip', 'app.zip.sha256']);
    // A row's Download is a read: the panel of the address and the clients' commands stays; the folder's operations are the page's.
    expect(root.querySelectorAll('tbody quader-client-command-menu')).toHaveLength(2);
    expect(root.querySelector('.files-actions')).toBeNull();
    expect(root.textContent).not.toContain('Upload files');
  });

  it('R-GENERIC-031 a generic virtual repository\'s merged folder names each entry\'s member under its name, linked to the member\'s folder', async () => {
    const { root } = await renderScreen(FolderView, {
      inputs: { repository: 'web/generic-all', path: 'tools', generic: true },
      setup: (get) =>
        (get(FilesApi) as FakeFilesApi).tree.set('web/generic-all', [
          { path: 'tools', kind: 'folder' },
          { path: 'tools/cli.tar.gz', kind: 'file', size: 512, resolvedFrom: 'generic-local' },
          { path: 'tools/node', kind: 'folder', resolvedFrom: 'upstream/github' },
        ]),
    });
    const lines = [...root.querySelectorAll<HTMLElement>('[data-testid="from-member"]')];
    expect(lines.map((l) => text(l))).toEqual(['from generic-local', 'from upstream/github']);
    expect(lines.map((l) => l.querySelector('a')!.getAttribute('href'))).toEqual([
      '/projects/web/repositories/generic-local/files/tools',
      '/projects/upstream/repositories/github/files/tools',
    ]);
    // The name stays the row's label: the member line stands outside the entry's link.
    expect(root.querySelector('a.entry [data-testid="from-member"]')).toBeNull();
  });

  it('R-UI-283 a folder and a file page name a file its upstream names by a content address by its label, and the real name is a detail', async () => {
    const path = 'gems/acme-1.0-a6fa4896.gem';
    const label = 'arm64-darwin, Ruby 4.0';
    const { root } = await renderScreen(FolderView, {
      inputs: { repository: 'web/gems', path: 'gems', filesAddress: 'https://quader.example.net/files/web/gems' },
      setup: (get) => (get(FilesApi) as FakeFilesApi).tree.set('web/gems', [{ path, kind: 'file', size: 512, label }, { path: 'gems/acme-1.0.gem', kind: 'file', size: 512 }]),
    });
    expect([...root.querySelectorAll('tbody .entry-name')].map((e) => text(e))).toEqual(['acme-1.0.gem, arm64-darwin, Ruby 4.0', 'acme-1.0.gem']);
    expect([...root.querySelectorAll('quader-hash-details button')].map((b) => b.getAttribute('aria-label'))).toEqual(['File name and checksums of acme-1.0.gem, arm64-darwin, Ruby 4.0']);
    expect(root.querySelector('tbody')!.innerHTML.replace(/ (?:href|ng-reflect-[a-z-]+)="[^"]*"/g, '')).not.toContain('a6fa4896');
    const it = file({ repository: 'web/gems', path, label });
    const { root: page } = await renderScreen(FileView, { inputs: { item: it, format: 'rubygems', signatures: false } });
    const details = page.querySelector('quader-disclosure')!;
    expect(text(details)).toContain('File nameacme-1.0-a6fa4896.gem');
    expect([...details.querySelectorAll('quader-copy-button button')][0]!.getAttribute('aria-label')).toBe('Copy file name');
    const { root: head } = await renderScreen(FilesHead, { inputs: { repository: 'web/gems', path, root: ['/x'], verb: 'Download', file: it } });
    expect(text(head.querySelector('.here-name')!)).toContain('acme-1.0.gem, arm64-darwin, Ruby 4.0');
    expect(head.querySelector('.files-trail')!.textContent).not.toContain('a6fa4896');
  });

  it("R-UI-283 a Conan repository's folders are named by a revision's time and a package's settings in the rows and in the path, each hash a detail, and the addresses keep them", async () => {
    const [rrev, pkg, prev] = ['5b'.repeat(16), '8f'.repeat(20), 'c3'.repeat(16)];
    const at = '2026-12-30T09:00:00Z';
    const revision = `acme/1.0.0/_/_/${rrev}`;
    const binary = `${revision}/package/${pkg}`;
    const label = 'Linux · x86_64 · gcc 13 · Release';
    const shown = (root: HTMLElement): string[] => [...root.querySelectorAll('tbody .entry-name')].map((e) => text(e));
    const folder = (path: string) =>
      renderScreen(FolderView, {
        inputs: { repository: 'web/conan', path, format: 'conan' },
        setup: (get) =>
          (get(FilesApi) as FakeFilesApi).tree.set('web/conan', [
            { path: revision, kind: 'folder', revisedAt: at },
            { path: `acme/1.0.0/_/_/${'6c'.repeat(16)}`, kind: 'folder' },
            { path: binary, kind: 'folder', label, revisedAt: at },
            { path: `${binary}/${prev}`, kind: 'folder', revisedAt: at },
          ]),
      });
    const { root } = await folder('acme/1.0.0/_/_');
    expect(shown(root)).toEqual([`Recipe revision of ${formatTime(at)}`, 'Recipe revision, not complete']);
    expect(root.querySelector('tbody')!.innerHTML.replace(/ (?:href|ng-reflect-[a-z-]+)="[^"]*"/g, '')).not.toContain(rrev);
    expect(root.querySelector('tbody a.entry')!.getAttribute('href')).toBe(`/projects/web/repositories/conan/files/${revision}`);
    const details = root.querySelector<HTMLButtonElement>('tbody quader-hash-details button')!;
    expect(details.getAttribute('aria-label')).toBe(`Checksums of Recipe revision of ${formatTime(at)}`);
    details.click();
    await vi.waitFor(() => expect(document.querySelector('.hash-facts')?.textContent).toContain(rrev));
    expect(shown((await folder(`${revision}/package`)).root)).toEqual([label]);
    expect(shown((await folder(binary)).root)).toEqual([`Package revision of ${formatTime(at)}`]);

    const inputs = { repository: 'web/conan', path: `${binary}/${prev}`, root: ['/x'], verb: 'Download', format: 'conan' };
    const trail = (root: HTMLElement): string[] => [...root.querySelectorAll('.seg > a, .here-name')].map((e) => text(e));
    const { root: head } = await renderScreen(FilesHead, {
      inputs: { ...inputs, named: true, pathNames: [{ path: revision, revisedAt: at }, { path: binary, label }, { path: `${binary}/${prev}`, revisedAt: at }] },
    });
    expect(trail(head)).toEqual(['Files', 'acme', '1.0.0', '_', '_', `Recipe revision of ${formatTime(at)}`, 'package', label, `Package revision of ${formatTime(at)}`]);
    expect(head.querySelectorAll('quader-hash-details')).toHaveLength(1);
    const { root: loading } = await renderScreen(FilesHead, { inputs });
    expect(trail(loading).slice(5)).toEqual(['Recipe revision', 'package', 'Package', 'Package revision']);
  });

  it("R-UI-283 a commit's folder and an image's manifest and parts are named by what a person knows in the rows and in the path, and the address and the copied path keep the hash", async () => {
    const at = '2026-12-03T10:00:00Z';
    const [commit, older, manifest, child, layer] = ['9a'.repeat(20), '1b'.repeat(20), ...['3f', '4e', '5d'].map((h) => `sha256:${h.repeat(32)}`)] as [string, string, string, string, string];
    const refs: Item['pathNames'] = [{ path: `models/acme/tiny/${commit}`, refs: [{ name: 'main', kind: 'branch' }, { name: 'v1.0', kind: 'tag' }], committedAt: at }];
    const folder = (path: string, format: string) =>
      renderScreen(FolderView, {
        inputs: { repository: 'web/files', path, format, filesAddress: 'https://quader.example.net/files/web/files' },
        setup: (get) =>
          (get(FilesApi) as FakeFilesApi).tree.set('web/files', [
            { ...refs[0]!, kind: 'folder' },
            { path: `models/acme/tiny/${older}`, kind: 'folder', committedAt: at },
            { path: `web/app/_manifests/${manifest}`, kind: 'file', size: 900, label: '1.4.0, latest' },
            { path: `web/app/_manifests/${child}`, kind: 'file', size: 700 },
            { path: `web/app/_blobs/${layer}`, kind: 'file', size: 2048 },
            { path: `web/app/_blobs/${manifest}`, kind: 'file', size: 4096 },
          ]),
      });
    const buttons = (root: HTMLElement): (string | null)[] => [...root.querySelectorAll('tbody quader-hash-details button')].map((b) => b.getAttribute('aria-label'));
    const dated = `Commit from ${formatTime(at, { part: 'stamp' })}`;
    for (const [path, format, names, labels] of [
      ['models/acme/tiny', 'huggingface', ['main, v1.0', dated], ['main, v1.0', dated]],
      ['models/acme/tiny', 'generic', ['main, v1.0', dated], ['main, v1.0', dated]],
      ['web/app/_manifests', 'oci', ['Manifest of 1.4.0, latest', 'Manifest of image web/app'], ['Manifest of 1.4.0, latest', 'Manifest of image web/app']],
      ['web/app/_blobs', 'ollama', ['Part of image web/app', 'Part of image web/app'], ['Part of image web/app, 2.0\u00a0KiB', 'Part of image web/app, 4.0\u00a0KiB']],
    ] as const) {
      const { root } = await folder(path, format);
      expect([...root.querySelectorAll('tbody .entry-name')].map((e) => text(e)), path).toEqual(names);
      expect(buttons(root), path).toEqual(labels.map((l) => `Checksums of ${l}`));
      expect(root.querySelector('tbody')!.textContent, path).not.toMatch(/[0-9a-f]{12}/);
      expect(root.querySelector('tbody a.entry')!.getAttribute('href'), path).toMatch(/(?:[0-9a-f]{40}|sha256:[0-9a-f]{64})$/);
    }

    const head = async (path: string, over: Record<string, unknown>): Promise<HTMLElement> =>
      (await renderScreen(FilesHead, { inputs: { repository: 'web/files', path, root: ['/x'], verb: 'Download', named: true, ...over } })).root;
    const inCommit = await head(`models/acme/tiny/${commit}/onnx`, { format: 'huggingface', pathNames: refs });
    expect([...inCommit.querySelectorAll('.seg > a, .here-name')].map((e) => text(e))).toEqual(['Files', 'models', 'acme', 'tiny', 'main, v1.0', 'onnx']);
    const path = `web/app/_manifests/${manifest}`;
    const ofManifest = await head(path, { format: 'oci', file: file({ repository: 'web/files', path, label: '1.4.0, latest' }) });
    expect(text(ofManifest.querySelector('.here-name')!)).toContain('Manifest of 1.4.0, latest');
    expect(ofManifest.querySelector('.files-trail')!.textContent).not.toContain(manifest);
    ofManifest.querySelector<HTMLButtonElement>('quader-hash-details button')!.click();
    await vi.waitFor(() => expect(document.querySelector('.hash-facts')?.textContent).toContain(manifest));
  });

  it('R-GENERIC-018 an unlisted repository whose listing is refused says what it is in a calm sentence, without an error or a filter; a refusal elsewhere stays an error', async () => {
    const refused = (unlisted: boolean) =>
      renderScreen(FolderView, {
        inputs: { repository: 'web/hidden', unlisted, generic: true },
        setup: (get) => (get(FilesApi) as FakeFilesApi).childrenRefused.add('web/hidden'),
      });
    const { root } = await refused(true);
    expect(text(root)).toContain('This repository lists no files. A file opens by its address, which its publisher shares.');
    expect(root.querySelector('quader-error-notice')).toBeNull();
    expect(root.querySelector<HTMLElement>('.files-toolbar')!.hidden).toBe(true);
    const { root: other } = await refused(false);
    expect(text(other)).not.toContain('This repository lists no files.');
    expect(other.querySelector('quader-error-notice')).not.toBeNull();
  });

  it("R-UI-223 the file's view has its facts and its checksums, the section Signatures only where the application reads a file's report", async () => {
    const { root } = await renderScreen(FileView, { inputs: { item: file(), signatures: false } });
    const facts = [...root.querySelectorAll('dl.file-facts dt')].map((dt) => text(dt));
    expect(facts).toEqual(['Size', 'Media type', 'Created', 'Last changed', 'Signature']);
    const sections = [...root.querySelectorAll('quader-disclosure')];
    expect(sections).toHaveLength(1);
    expect(text(sections[0]!)).toContain('Every checksum of the file.');
    expect(text(sections[0]!)).toContain('MD5');
    expect(text(sections[0]!)).not.toContain('The file as the API describes it');
    const { root: main } = await renderScreen(FileView, { inputs: { item: file() } });
    // The sections of the view, not a disclosure inside one: a file without a badge reads its report at once (Q-UI-2582).
    const top = [...main.querySelectorAll('quader-disclosure')].filter((d) => !d.parentElement!.closest('quader-disclosure'));
    expect(top.map((d) => text(d.querySelector('.heading, button')!).replace('chevron_right', ''))).toEqual(['Signatures', 'Details']);
  });

  it('R-STOR-041 a generic file a cleanup rule scheduled has the badge of a version as its fact Cleanup, and Keep says the file is kept', async () => {
    const mark: Item['cleanup'] = { scheduled: true, markId: 'f1', rule: 'old-builds', scope: 'repository', repository: 'web/generic-local', markedAt: '2026-12-01T02:30:00Z', executeAt: '2027-12-15T02:30:00Z' };
    const { root, fixture, get } = await renderScreen(FileView, {
      providers: [{ provide: CLEANUP_MARK_ACTS, useValue: { component: CleanupMarkActs, offered: signal(true) } }],
      inputs: { item: file({ cleanup: mark }), signatures: false },
    });
    const changed = vi.spyOn(fixture.componentInstance.changed, 'emit');
    const facts = [...root.querySelectorAll('dl.file-facts dt')].map((dt) => text(dt));
    expect(facts).toEqual(['Size', 'Media type', 'Created', 'Last changed', 'Signature', 'Cleanup']);
    expect(text(root.querySelector('[data-testid="cleanup-fact"] [data-testid="cleanup-badge"]')!)).toMatch(/^auto_deleteDeletion scheduled for 15\.12\.2027 \d\d:30$/);
    await answerOf(fixture, () => root.querySelector<HTMLButtonElement>('[data-testid="cleanup-keep"]')!.click());
    expect((get(CleanupApi) as FakeCleanupApi).calls).toEqual([{ op: 'keep', body: 'f1' }]);
    expect(get(Notifier).notices().map((n) => n.text)).toContain('The file is kept: the rule no longer schedules it for deletion.');
    expect(changed).toHaveBeenCalledTimes(1);
    // A file without a mark has no such fact.
    const { root: plain } = await renderScreen(FileView, { inputs: { item: file(), signatures: false } });
    expect(plain.querySelector('[data-testid="cleanup-fact"]')).toBeNull();
    // An npm tarball carries its version's mark (Q-STOR-803): the same fact, its badge the link to the version.
    const version = { format: 'npm', key: '@acme/w', name: '@acme/w', version: '1.0.0' };
    const tarball = file({
      repository: 'web/npm-internal',
      path: '@acme/w/-/w-1.0.0.tgz',
      package: { id: 'pkg-w', key: '@acme/w', name: '@acme/w', version: '1.0.0' },
      cleanup: { ...mark!, markId: 'v1', repository: 'web/npm-internal', version },
    });
    const { root: npm } = await renderScreen(FileView, { inputs: { item: tarball, format: 'npm', signatures: false } });
    expect(npm.querySelector('[data-testid="cleanup-fact"] a[data-testid="cleanup-badge"]')?.getAttribute('href')).toBe('/projects/web/packages/npm/@acme/w@1.0.0');
  });

  it("R-STOR-041 a folder's marked file has the badge beside its name, Keep decided in the member a merged entry comes from", async () => {
    const mark: Item['cleanup'] = { scheduled: true, markId: 'f2', rule: 'old-builds', scope: 'repository', repository: 'web/generic-local', markedAt: '2026-12-01T02:30:00Z', executeAt: '2027-12-15T02:30:00Z' };
    const { root, get } = await renderScreen(FolderView, {
      providers: [{ provide: CLEANUP_MARK_ACTS, useValue: { component: CleanupMarkActs, offered: signal(true) } }],
      inputs: { repository: 'web/generic-all', path: 'tools', generic: true },
      setup: (g) =>
        (g(FilesApi) as FakeFilesApi).tree.set('web/generic-all', [
          { path: 'tools', kind: 'folder' },
          { path: 'tools/cli.tar.gz', kind: 'file', size: 512, resolvedFrom: 'generic-local', cleanup: mark },
          { path: 'tools/cli.tar.gz.sha256', kind: 'file', size: 64, resolvedFrom: 'generic-local' },
        ]),
    });
    const rows = [...root.querySelectorAll('tbody tr')];
    expect(rows.map((r) => !!r.querySelector('th [data-testid="cleanup-badge"]'))).toEqual([true, false]);
    // The row's badge names the day alone, as a version list's row does; its time is the tooltip's.
    expect(text(rows[0]!.querySelector('[data-testid="cleanup-badge"]')!)).toMatch(/^auto_deleteDeletion 15\.12\.2027/);
    expect(rows[0]!.querySelector('[data-testid="cleanup-keep"]')).not.toBeNull();
    expect((get(SessionApi) as FakeSessionApi).checkCalls.flat()).toContainEqual({ repository: 'web/generic-local', action: 'delete' });
  });

  it("R-UI-223 the path names each folder, and a file's Download stands at its end without the page's Delete", async () => {
    const { root } = await renderScreen(FilesHead, {
      inputs: {
        repository: 'web/generic-local',
        path: 'releases/1.0/app.zip',
        root: ['/projects', 'web', 'repositories', 'generic-local'],
        file: file(),
        generic: true,
        verb: 'Download',
      },
    });
    const links = [...root.querySelectorAll('.files-trail .seg:not(.collapsed) a')].map((a) => a.getAttribute('href'));
    expect(links).toEqual([
      '/projects/web/repositories/generic-local',
      '/projects/web/repositories/generic-local/files/releases',
      '/projects/web/repositories/generic-local/files/releases/1.0',
    ]);
    expect(root.querySelector('.file-actions a[download]')?.getAttribute('href')).toBe(file().contentUrl);
    expect([...root.querySelectorAll('.file-actions button')].some((b) => text(b) === 'Delete')).toBe(false);
    // A refused file offers no Download (Q-UI-882).
    const { root: refused } = await renderScreen(FilesHead, {
      inputs: {
        repository: 'web/generic-local',
        path: 'releases/1.0/app.zip',
        root: ['/projects', 'web', 'repositories', 'generic-local'],
        file: file({ signatures: { state: 'none', stale: false, refused: true, refusedReason: 'missing' } as Item['signatures'] }),
        verb: 'Download',
      },
    });
    expect(refused.querySelector('.file-actions a[download]')).toBeNull();
  });
});
