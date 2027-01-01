import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { CopyApi, CopyFetchFailure } from '../../../api/copy-api';
import { JobsApi } from '../../../api/jobs-api';
import { ApiError } from '../../../api/problem';
import { RepositoriesApi } from '../../../api/repositories-api';
import { SessionApi } from '../../../api/session-api';
import { provideFakeApis, FakeSessionApi } from '../../../api/testing/fakes';
import { FakeFilesApi, FakeJobsApi, FakeRepositoriesApi, GENERIC_FORMAT, OCI_FORMAT, PACKAGE_FORMAT } from '../../../api/testing/fakes-catalog';
import { FakeCopyApi, copyResult } from '../../../api/testing/fakes-copy';
import { FilesApi } from '../../../api/files-api';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { CopyDialog, CopyDialogData, CopyDialogResult } from './copy-dialog';
import { targetCandidates } from './copy-model';

// The copy and move dialog (api-and-ui.md R-UI-013, Q-UI-515, Q-UI-2077; storage.md R-STOR-119) over the fake APIs: the targets it offers,
// the folder browse and the preview of a generic target, the version's form of a format with package names, the report by version and by
// file, Advanced for a format that renames (a stub of the format list, the API's contract), the job of a large copy and a refusal of the
// whole request. The component in jsdom, about a second for the file.

const SOURCE_FILE: CopyDialogData = { source: { kind: 'path', repository: 'web/generic-local', format: 'generic', path: 'releases/1.0/app.zip' } };

async function open(data: CopyDialogData, setup: (f: { repos: FakeRepositoriesApi; session: FakeSessionApi; copy: FakeCopyApi; files: FakeFilesApi; jobs: FakeJobsApi }) => void = () => undefined) {
  TestBed.resetTestingModule();
  const closed: (CopyDialogResult | undefined)[] = [];
  await TestBed.configureTestingModule({
    imports: [CopyDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: data },
      { provide: DialogRef, useValue: { close: (v?: CopyDialogResult) => closed.push(v) } },
    ],
  });
  const repos = TestBed.inject(RepositoriesApi) as FakeRepositoriesApi;
  repos.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, OCI_FORMAT];
  repos.repositories.push(
    { key: 'generic-release', project: 'web', class: 'local', format: 'generic' },
    // A virtual repository writes into its deployment target, which the list names to whoever may deploy through it (Q-API-550).
    { key: 'generic-all', project: 'web', class: 'virtual', format: 'generic', virtual: { members: ['generic-local'], deployTarget: 'generic-local' } },
    { key: 'archive', project: 'ops', class: 'local', format: 'generic' },
    { key: 'generic-remote', project: 'web', class: 'remote', format: 'generic' },
    { key: 'npm-local', project: 'web', class: 'local', format: 'npm' },
    { key: 'npm-release', project: 'web', class: 'local', format: 'npm' },
    { key: 'npm-all', project: 'web', class: 'virtual', format: 'npm', virtual: { members: ['npm-local', 'npm-release'], deployTarget: 'npm-local' } },
  );
  const fakes = {
    repos,
    session: TestBed.inject(SessionApi) as FakeSessionApi,
    copy: TestBed.inject(CopyApi) as FakeCopyApi,
    files: TestBed.inject(FilesApi) as FakeFilesApi,
    jobs: TestBed.inject(JobsApi) as FakeJobsApi,
  };
  // The caller may deploy everywhere but the virtual repository, and replace nothing.
  fakes.session.allow = (c) => c.action === 'deploy' && c.repository !== 'web/npm-all';
  setup(fakes);
  const fixture = TestBed.createComponent(CopyDialog);
  await settle(fixture);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const button = (id: string) => root.querySelector<HTMLButtonElement>(`[data-testid="${id}"]`)!;
  const press = async (id: string) => {
    button(id).click();
    await settle(fixture);
    await settle(fixture);
  };
  const choose = async (selector: string, value: string) => {
    const select = root.querySelector<HTMLSelectElement>(selector)!;
    select.value = value;
    select.dispatchEvent(new Event('change'));
    await settle(fixture);
    await settle(fixture);
  };
  return { fixture, root, button, press, choose, closed, ...fakes };
}

describe('The copy and move dialog (R-UI-013)', () => {
  it('R-UI-283 a file its upstream names by a content address is named by its label in the title and in where it lands', async () => {
    const d = await open({ source: { kind: 'path', repository: 'web/gems', format: 'rubygems', path: 'gems/acme-1.0-a6fa4896.gem', label: 'arm64-darwin, Ruby 4.0' } });
    expect(text(d.root.querySelector('h2')!)).toBe('Copy acme-1.0.gem, arm64-darwin, Ruby 4.0');
    expect(text(d.button('copy-preview'))).toContain('/gems/acme-1.0.gem, arm64-darwin, Ruby 4.0');
  });

  it('R-UI-283 a folder of a Conan recipe or package is named by the recipe and its version in the title, its hash only in where it lands', async () => {
    const recipe = `acme/1.0.0/_/_/${'5b'.repeat(16)}`;
    for (const [path, title] of [
      [recipe, 'Copy acme/1.0.0'],
      [`${recipe}/package/${'8f'.repeat(20)}`, 'Copy Package of acme/1.0.0'],
    ] as const) {
      const d = await open({ source: { kind: 'path', repository: 'web/generic-local', format: 'conan', path } });
      expect(text(d.root.querySelector('h2')!)).toBe(title);
      expect(text(d.button('copy-preview'))).toContain(path.slice(path.lastIndexOf('/') + 1));
    }
  });

  it('R-UI-013 offers the repositories the caller may deploy to, the source first, grouped by project, and lands a file at the folder browsed', async () => {
    const d = await open(SOURCE_FILE);
    expect(text(d.root.querySelector('h2')!)).toBe('Copy app.zip');
    const groups = [...d.root.querySelectorAll('#copy-target optgroup')].map((g) => [
      g.getAttribute('label'),
      ...[...g.querySelectorAll('option')].map((o) => o.value),
    ]);
    // Generic targets only (a file takes no npm target): no remote, no disabled repository; the source's project first.
    expect(groups).toEqual([
      ['web', 'web/generic-local', 'web/generic-all', 'web/generic-release'],
      ['ops', 'ops/archive'],
    ]);
    // A default is a value in the field: the source's own folder, and the preview of the full path.
    expect(d.root.querySelector<HTMLInputElement>('#copy-folder')!.value).toBe('releases/1.0');
    // The default target is the first local one that does not write into the source, where the default folder would land it on itself:
    // not the virtual one before it, whose deployment target is the source (Q-API-550).
    expect(d.root.querySelector<HTMLSelectElement>('#copy-target')!.value).toBe('web/generic-release');
    expect(text(d.button('copy-preview'))).toContain('web/generic-release/releases/1.0/app.zip');
    await d.choose('#copy-target', 'web/generic-local');
    expect(text(d.button('copy-onto-itself'))).toBe('This is where it is now: choose another folder.');
    expect(d.button('copy-run').disabled).toBe(true);
    // Through the virtual repository the file would land on itself as well, before any dry run.
    await d.choose('#copy-target', 'web/generic-all');
    expect(text(d.button('copy-onto-itself'))).toBe('This is where it is now: choose another folder.');
    expect(d.button('copy-dry-run').disabled).toBe(true);
    // A target of files is asked deploy anywhere in it (Q-API-549): the folder is chosen later.
    expect(d.session.checkCalls.flat().filter((c) => c.action === 'deploy' && c.repository === 'ops/archive')).toEqual([{ repository: 'ops/archive', action: 'deploy' }]);
    await d.choose('#copy-target', 'web/generic-release');
    // The browse reads the chosen repository's folder; a folder it does not hold yet is created by the copy.
    expect(text(d.button('copy-browse'))).toContain('This folder does not exist yet');
    d.files.tree.set('web/generic-release', [
      { path: 'tools', kind: 'folder' },
      { path: 'tools/2.3', kind: 'folder' },
      { path: 'notes.txt', kind: 'file', size: 3 },
    ]);
    const up = () => d.root.querySelector<HTMLButtonElement>('.browse-up')!;
    up().click();
    await settle(d.fixture);
    up().click();
    await settle(d.fixture);
    await settle(d.fixture);
    const folders = () => [...d.root.querySelectorAll<HTMLButtonElement>('.browse-folder')];
    expect(folders().map(text)).toEqual(['foldertools']);
    // The browse reads a level's folders alone (files=false, Q-STOR-780): eight at most, never a page of files.
    expect(d.files.folderCalls.at(-1)).toEqual({ repository: 'web/generic-release', path: '', limit: 8 });
    expect(d.files.childCalls).toEqual([]);
    folders()[0]!.click();
    await settle(d.fixture);
    await settle(d.fixture);
    expect(d.root.querySelector<HTMLInputElement>('#copy-folder')!.value).toBe('tools');
    expect(text(d.button('copy-preview'))).toContain('web/generic-release/tools/app.zip');
    expect(d.root.querySelector('quader-disclosure')).toBeNull();

    await d.press('copy-run');
    expect(d.copy.calls.map((c) => [c.op, c.input])).toEqual([
      [
        'copy',
        {
          source: { repository: 'web/generic-local', path: 'releases/1.0/app.zip' },
          target: { repository: 'web/generic-release', path: 'tools/app.zip' },
          dryRun: false,
          overwrite: false,
          stopOnError: false,
          copyProperties: true,
        },
      ],
    ]);
    expect(d.closed).toEqual([{ changed: true, pending: false, reported: false, target: 'web/generic-release', targetPath: 'tools/app.zip' }]);
    await expectAccessible(d.root);
  });

  it('R-UI-013 a dry run reports by file, with what is refused, and a change of the target asks again', async () => {
    const d = await open({ ...SOURCE_FILE, move: true }, (f) => {
      f.session.allow = (c) => c.action === 'deploy' || (c.action === 'overwrite' && c.repository === 'ops/archive');
      f.copy.answer = () => ({
        done: true,
        result: copyResult({
          files: 2,
          unchanged: 1,
          bytes: 4096,
          messages: [{ level: 'error', path: 'releases/1.0/app.zip.sha256', code: 'exists', text: 'The target exists with other content and overwrite is false.' }],
        }),
      });
    });
    expect(text(d.root.querySelector('h2')!)).toBe('Move app.zip');
    await d.press('copy-dry-run');
    expect(d.copy.calls[0]!.op).toBe('move');
    expect(d.copy.calls[0]!.input.dryRun).toBe(true);
    const report = text(d.button('copy-report'));
    expect(report).toContain('What the dry run found');
    expect(report).toContain('To move2 files, 4.0 KiB');
    expect(report).toContain('There already1 file');
    expect(report).toContain('Refused1 file');
    // One line per reason, the files it refused by their name below the source (R-UI-215).
    // The code in the reader's words; the server's own text only under Technical details (R-UI-214).
    expect(report).toContain('The target holds other content here.app.zip.sha256');
    expect(d.root.querySelector('[data-testid="copy-report"] quader-technical-details')).not.toBeNull();
    expect(d.closed).toEqual([]);
    // Advanced and its overwrite stand only for a holder of overwrite on the target.
    await d.choose('#copy-target', 'ops/archive');
    expect(d.root.querySelector('[data-testid="copy-report"]')).toBeNull();
    expect(text(d.root.querySelector('quader-disclosure')!)).toContain('Replace what the target holds with other content');
  });

  it('R-UI-013 a dry run that refused all of it leaves Copy off and says why, until a choice changes', async () => {
    const d = await open(SOURCE_FILE, (f) => {
      f.copy.answer = () => ({
        done: true,
        result: copyResult({
          files: 0,
          bytes: 0,
          messages: [{ level: 'error', path: 'releases/1.0/app.zip', code: 'exists', text: 'The target exists with other content and overwrite is false.' }],
        }),
      });
    });
    expect(d.button('copy-run').disabled).toBe(false);
    await d.press('copy-dry-run');
    expect(d.button('copy-run').disabled).toBe(true);
    expect(text(d.button('copy-nothing'))).toBe('Nothing can be copied with these choices: the dry run refused all of it.');
    expect(d.button('copy-dry-run').disabled).toBe(false);
    await expectAccessible(d.root);
    // Another target drops the report, and Copy is offered again.
    await d.choose('#copy-target', 'ops/archive');
    expect(d.root.querySelector('[data-testid="copy-nothing"]')).toBeNull();
    expect(d.button('copy-run').disabled).toBe(false);

    // A version refused by a dry run: the same, in the version's form.
    const v = await open(
      { source: { kind: 'version', repositories: ['web/npm-local'], format: 'npm', name: '@team-a/ui', version: '1.4.0', versionName: '1.4.0' } },
      (f) => {
        f.session.allow = (c) => c.action === 'deploy';
        f.copy.answer = () => ({
          done: true,
          result: copyResult({
            files: 0,
            bytes: 0,
            messages: [{ level: 'error', path: '@team-a/ui/-/ui-1.4.0.tgz', code: 'exists', text: 'The target holds 1.4.0 with other bytes.' }],
            versions: [{ package: '@team-a/ui', version: '1.4.0', targetPackage: '@team-a/ui', targetVersion: '1.4.0', outcome: 'refused', code: 'exists', text: 'The target holds 1.4.0 with other bytes.', files: 1 }],
          }),
        });
      },
    );
    await v.press('copy-dry-run');
    expect(v.button('copy-run').disabled).toBe(true);
    expect(text(v.button('copy-nothing'))).toBe('Nothing can be copied with these choices: the dry run refused all of it.');
  });

  it('R-UI-013 a version the remote has not described yet is said plainly, leaves Copy on and offers Copy again, which sends the same copy', async () => {
    const text1 = 'lib@1.0.0 is not described in the source yet: a copy stores what the remote reads of the cached tarball. Copy it again in a moment.';
    let described = false;
    const d = await open({ source: { kind: 'version', repositories: ['web/npmjs'], format: 'npm', name: 'lib', version: '1.0.0', versionName: '1.0.0' } }, (f) => {
      f.repos.repositories.push({ key: 'npmjs', project: 'web', class: 'remote', format: 'npm' });
      f.session.allow = (c) => c.action === 'deploy';
      f.copy.answer = (c) =>
        described && !c.input.dryRun
          ? { done: true, result: copyResult({ files: 1, versions: [{ package: 'lib', version: '1.0.0', targetPackage: 'lib', targetVersion: '1.0.0', outcome: 'done', files: 1 }] }) }
          : {
              done: true,
              result: copyResult({
                files: 0,
                bytes: 0,
                messages: [{ level: 'error', path: 'lib/-/lib-1.0.0.tgz', code: 'not_described_yet', text: text1 }],
                versions: [{ package: 'lib', version: '1.0.0', targetPackage: 'lib', targetVersion: '1.0.0', outcome: 'refused', code: 'not_described_yet', text: text1, files: 1 }],
              }),
            };
    });
    await d.choose('#copy-target', 'web/npm-release');
    await d.press('copy-dry-run');
    // Its line says "not yet" in the text's colour, not the error's "refused" (Q-UI-2415).
    const line = d.root.querySelector('[data-testid="copy-report"] li')!;
    expect(line.classList).toContain('not-yet');
    expect(line.classList).not.toContain('refused');
    expect(text(line)).toMatch(
      /^lib 1\.0\.0not yetQuader is still reading this version in the source; try again in a moment\.chevron_rightTechnical details.* not_described_yet$/,
    );
    // The dry run's refusal passes in a moment: Copy stays on, and nothing says the copy would only refuse again.
    expect(d.root.querySelector('[data-testid="copy-nothing"]')).toBeNull();
    expect(d.button('copy-run').disabled).toBe(false);
    await d.press('copy-run');
    expect(text(d.button('copy-report'))).toContain('What was done');
    expect(text(d.root.querySelector('[data-testid="copy-report"] li.not-yet')!)).toMatch(/^lib 1\.0\.0not yetQuader is still reading/);
    const actions = [...d.root.querySelectorAll<HTMLButtonElement>('.dialog-actions button')];
    expect(actions.map(text)).toEqual(['Close', 'Copy again']);
    expect(actions[0]!.classList).toContain('btn-tertiary');
    expect(actions[1]!.classList).toContain('btn-confirm');
    await expectAccessible(d.root);
    // Copy again sends the same copy, the dry run off; once the remote has read the version it passes and the dialog closes.
    described = true;
    await d.press('copy-again');
    expect(d.copy.calls.map((c) => [c.repository, c.input.target, c.input.dryRun])).toEqual([
      ['web/npmjs', 'web/npm-release', true],
      ['web/npmjs', 'web/npm-release', false],
      ['web/npmjs', 'web/npm-release', false],
    ]);
    expect(d.closed).toEqual([{ changed: true, pending: false, reported: false, target: 'web/npm-release', targetPath: '' }]);
  });

  it('R-UI-013 a path in a format with package names takes whole versions at their paths, and a run that refused one shows it and closes with Close', async () => {
    const d = await open(
      { source: { kind: 'path', repository: 'web/npm-local', format: 'npm', path: '@team-a/ui/-/ui-1.4.0.tgz' } },
      (f) => {
        f.copy.answer = (c) => ({
          done: true,
          result: copyResult({
            files: c.input.dryRun ? 1 : 1,
            messages: [{ level: 'error', path: '@team-a/ui/-/ui-1.5.0.tgz', code: 'exists', text: 'The target holds 1.5.0 with other bytes.' }],
            versions: [
              { package: '@team-a/ui', version: '1.4.0', targetPackage: '@team-a/ui', targetVersion: '1.4.0', outcome: 'done', files: 1 },
              { package: '@team-a/ui', version: '1.5.0', targetPackage: '@team-a/ui', targetVersion: '1.5.0', outcome: 'refused', code: 'exists', text: 'The target holds 1.5.0 with other bytes.', files: 1 },
            ],
          }),
        });
      },
    );
    // The npm repositories but the source and the virtual one the caller may not deploy to, and the generic ones for the raw file.
    expect([...d.root.querySelectorAll<HTMLOptionElement>('#copy-target option')].map((o) => o.value)).toEqual([
      'web/generic-all',
      'web/generic-local',
      'web/generic-release',
      'web/npm-release',
      'ops/archive',
    ]);
    await d.choose('#copy-target', 'web/npm-release');
    expect(d.root.querySelector('#copy-folder')).toBeNull();
    expect(text(d.root)).toContain('a version keeps its paths');
    // The acceptance of R-UI-013: the preview names where the file ends up.
    expect(text(d.button('copy-preview'))).toContain('web/npm-release/@team-a/ui/-/ui-1.4.0.tgz');
    await d.press('copy-dry-run');
    const lines = [...d.root.querySelectorAll('[data-testid="copy-report"] li')].map(text);
    expect(lines[0]).toBe('@team-a/ui 1.4.0will be copied');
    expect(d.root.querySelectorAll('[data-testid="copy-report"] li')[1]!.classList).toContain('refused');
    expect(lines[1]).toMatch(/^@team-a\/ui 1\.5\.0refusedThe target holds other content here\.chevron_rightTechnical detailsThe target holds 1\.5\.0 with other bytes\. exists$/);
    await d.press('copy-run');
    expect(text(d.button('copy-report'))).toContain('What was done');
    expect([...d.root.querySelectorAll('[data-testid="copy-report"] li')].map(text)[0]).toBe('@team-a/ui 1.4.0copied');
    expect(d.closed).toEqual([]);
    const close = d.root.querySelector<HTMLButtonElement>('.dialog-actions button')!;
    expect(text(close)).toBe('Close');
    close.click();
    expect(d.closed).toEqual([{ changed: true, pending: false, reported: true, target: 'web/npm-release', targetPath: '@team-a/ui/-/ui-1.4.0.tgz' }]);
  });

  it('R-UI-013 R-GO-009 a version taken with a note says it under its line, in the dry run and after the copy, and is neither refused nor left out', async () => {
    const note = { code: 'go_copied_unverified', text: 'No checksum database has verified git.example.com/acme/lib v1.0.0.' } as const;
    const mod = (version: string) => ({ package: 'git.example.com/acme/lib', version, targetPackage: 'git.example.com/acme/lib', targetVersion: version, outcome: 'done' as const, files: 2 });
    const d = await open({ source: { kind: 'path', repository: 'web/npm-local', format: 'npm', path: 'git.example.com/acme/lib' } }, (f) => {
      f.copy.answer = () => ({ done: true, result: copyResult({ files: 4, versions: [{ ...mod('v1.0.0'), notes: [note] }, mod('v1.1.0')] }) });
    });
    await d.choose('#copy-target', 'web/npm-release');
    const lines = () => [...d.root.querySelectorAll('[data-testid="copy-report"] li')];
    await d.press('copy-dry-run');
    expect(text(lines()[0]!)).toMatch(/^git\.example\.com\/acme\/lib v1\.0\.0will be copiedNo checksum database has verified it, .* go_copied_unverified$/);
    expect(text(lines()[1]!)).toBe('git.example.com/acme/lib v1.1.0will be copied');
    expect(d.root.querySelectorAll('.refused, .not-yet').length).toBe(0);
    expect(text(d.button('copy-report'))).not.toContain('left out');
    // The run stays open to say it, and is not offered again: nothing was refused.
    await d.press('copy-run');
    expect(d.closed).toEqual([]);
    expect(text(lines()[0]!)).toMatch(/^git\.example\.com\/acme\/lib v1\.0\.0copiedNo checksum database has verified it, /);
    expect(d.button('copy-again')).toBeNull();
  });

  it("R-REPO-048 a version that comes in front of a remote repository's package says where and how to undo it, beside what the format says, in the dry run and after the copy", async () => {
    const inFront = { repository: 'web/npm-release', claimed: true, pairs: [{ virtual: 'web/npm-all', remote: 'web/npm-remote' }], more: false };
    const notes = [
      { code: 'go_copied_unverified' as const, text: 'x' },
      { code: 'shadows_remote' as const, text: 'With this version …', inFront },
    ];
    const d = await open({ source: { kind: 'version', repositories: ['web/npm-local'], format: 'npm', name: 'lib', version: '1.0.0', versionName: '1.0.0' } }, (f) => {
      f.copy.answer = () => ({
        done: true,
        result: copyResult({ versions: [{ package: 'lib', version: '1.0.0', targetPackage: 'lib', targetVersion: '1.0.0', outcome: 'done', files: 1, notes }] }),
      });
    });
    const said = () => [...d.root.querySelectorAll('[data-testid="copy-note"]')].map((n) => text(n));
    const want =
      "With this version the package comes from web/npm-release in web/npm-all, no longer from web/npm-remote. To undo it, delete the version and remove the claim of its name in the repository's settings, under Names.";
    await d.press('copy-dry-run');
    expect(said()).toEqual([expect.stringMatching(/^No checksum database/), want]);
    await expectAccessible(d.root);
    await d.press('copy-run');
    expect(d.closed).toEqual([]);
    // The claim exists now: its link leads to where it is removed.
    expect(said()[1]).toBe(`${want} Open Names`);
    expect(d.root.querySelector('[data-testid="in-front-names"]')!.getAttribute('href')).toBe('/projects/web/repositories/npm-release/settings#names');
  });

  it('R-STOR-119 a version is copied to a repository of its format, its name and version under Advanced only where the format renames', async () => {
    const version: CopyDialogData = {
      source: { kind: 'version', repositories: ['web/npm-local'], format: 'npm', name: '@team-a/ui', version: '1.4.0', versionName: '1.4.0' },
    };
    // The caller may deploy through the virtual repository too, which writes into the version's source: it is left out (Q-API-550).
    const d = await open(version, (f) => {
      f.session.allow = (c) => c.action === 'deploy';
    });
    expect(text(d.root.querySelector('h2')!)).toBe('Copy @team-a/ui 1.4.0');
    expect([...d.root.querySelectorAll<HTMLOptionElement>('#copy-target option')].map((o) => o.value)).toEqual(['web/npm-release']);
    expect(d.root.querySelector('quader-disclosure')).toBeNull();
    expect(d.root.querySelector('[data-testid="copy-preview"]')).toBeNull();
    // The batched check asks for the version's package in each target (R-UI-005).
    expect(d.session.checkCalls.flat().filter((c) => c.action === 'deploy')).toContainEqual({ repository: 'web/npm-release', action: 'deploy', package: '@team-a/ui' });
    await d.press('copy-run');
    expect(d.copy.calls.map((c) => [c.op, c.repository, c.name, c.version, c.input])).toEqual([
      ['version', 'web/npm-local', '@team-a/ui', '1.4.0', { target: 'web/npm-release', dryRun: false, overwrite: false, copyProperties: true }],
    ]);

    // A stub of the format list where npm renames, as OCI will (the API's `renames`): Advanced holds the name and the version, each a
    // value in its field, and only a changed one is sent.
    const renaming = await open(version, (f) => {
      f.repos.formatsResult = [GENERIC_FORMAT, { ...PACKAGE_FORMAT, renames: true }];
    });
    const disclosure = renaming.root.querySelector('quader-disclosure')!;
    expect(text(disclosure)).toContain('Advanced');
    expect(renaming.root.querySelector<HTMLInputElement>('#copy-package')!.value).toBe('@team-a/ui');
    const ver = renaming.root.querySelector<HTMLInputElement>('#copy-version')!;
    expect(ver.value).toBe('1.4.0');
    ver.value = '1.4.0-promoted';
    ver.dispatchEvent(new Event('input'));
    await settle(renaming.fixture);
    await renaming.press('copy-run');
    expect(renaming.copy.calls[0]!.input).toEqual({ target: 'web/npm-release', dryRun: false, overwrite: false, copyProperties: true, version: '1.4.0-promoted' });
  });

  it("R-UI-283 an image's commit tag is named in the title and the dry run's line as its page names it, its hash behind the line's button", async () => {
    const commit = '076e1794aa2de8bde4445d532c7910cebb94ab6a';
    const d = await open(
      {
        source: {
          kind: 'version', repositories: ['ops/base-images'], format: 'oci', name: 'signing/cosign', version: commit, versionName: 'Commit tag from 19.12.2026 10:00',
        },
      },
      (f) => {
        // OCI's copier, which renames (R-STOR-119): the tag in the target stands under Advanced, a value in its field.
        f.repos.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, { ...OCI_FORMAT, copies: true, renames: true }];
        f.repos.repositories.push(
          { key: 'base-images', project: 'ops', class: 'local', format: 'oci' },
          { key: 'image-source', project: 'ops', class: 'local', format: 'oci' },
        );
        f.session.allow = (c) => c.action === 'deploy';
        f.copy.answer = () => ({
          done: true,
          result: copyResult({
            files: 3,
            versions: [{ package: 'signing/cosign', version: commit, targetPackage: 'signing/cosign', targetVersion: commit, outcome: 'done', files: 3 }],
          }),
        });
      },
    );
    expect(text(d.root.querySelector('h2')!)).toBe('Copy signing/cosign Commit tag from 19.12.2026 10:00');
    await d.press('copy-dry-run');
    // The request names the tag as the API needs it; the screen names it as a person reads it (R-UI-283).
    expect(d.copy.calls.map((c) => [c.name, c.version])).toEqual([['signing/cosign', commit]]);
    const line = d.root.querySelector('[data-testid="copy-report"] li')!;
    expect(text(line)).toBe('signing/cosign Commit tag from 19.12.2026 10:00fingerprintwill be copied');
    expect(text(d.root.querySelector('.dialog-body')!)).not.toContain(commit);
    const button = line.querySelector<HTMLButtonElement>('quader-hash-details button')!;
    expect(button.getAttribute('aria-label')).toBe('Commit tags of signing/cosign');
    button.click();
    await settle(d.fixture);
    expect([...document.querySelectorAll('.hash-facts dd code')].map(text)).toEqual([commit]);
    await expectAccessible(d.root);
  });

  it('R-UI-299 a version whose source could not fetch a file says why and whether copying helps, and the cause and the trace ID stand under Technical details, of a request and of its job', async () => {
    const text1 = 'Whether the chart is signed could not be learned: the remote holds no lib-1.0.0.tgz.prov and could not fetch it. web/npm-local is offline.';
    const fetch: CopyFetchFailure = {
      class: 'circuit_open', side: 'quader', step: 'request', code: 'not_cached_offline', trace: '7f3c9a2e5b8d4f1a6c0e9b3d7a5f2c8e',
      retry: { decision: 'none', reason: 'repeats', at: null },
    };
    const result = copyResult({
      files: 0,
      messages: [{ level: 'error', path: 'charts/lib/lib-1.0.0.tgz', code: 'helm_provenance_unavailable', text: text1, fetch }],
      versions: [
        {
          package: 'lib', version: '1.0.0', targetPackage: 'lib', targetVersion: '1.0.0', outcome: 'refused', code: 'helm_provenance_unavailable', text: text1, files: 1,
          fetch,
        },
      ],
    });
    for (const job of [false, true]) {
      const d = await open({ source: { kind: 'version', repositories: ['web/npm-local'], format: 'npm', name: 'lib', version: '1.0.0', versionName: '1.0.0' } }, (f) => {
        f.copy.answer = () =>
          job ? { done: false, job: { id: 'j1', kind: 'items-copy', state: 'queued', href: '/api/v1/system/jobs/j1' } } : { done: true, result };
        f.jobs.jobList = [
          {
            id: 'j1', kind: 'items-copy', state: 'succeeded', enqueuedAt: '2026-12-13T10:00:00Z', attempt: 1, maxAttempts: 3,
            progress: { done: 1, total: 1, unit: 'items' }, result: result as unknown as Record<string, unknown>, error: null, target: null,
            href: '/api/v1/system/jobs/j1',
          } as never,
        ];
      });
      await d.press('copy-run');
      await settle(d.fixture);
      await settle(d.fixture);
      const line = d.root.querySelector('[data-testid="copy-report"] li')!;
      expect(text(line.querySelector('.report-why')!)).toBe(
        'Whether this chart is signed is not known: the source could not fetch its provenance file. The repository is offline and the file is not in its cache, so Quader sent no request. Copying it again ends the same until that is changed.',
      );
      const details = line.querySelector('quader-technical-details')!;
      expect(text(details.querySelector('dl')!)).toMatch(/^Causenot_cached_offlineWhose failureQuader.*Trace ID7f3c9a2e5b8d4f1a6c0e9b3d7a5f2c8e/);
      expect(details.querySelector('[data-testid="copy-fetch-trace"] button')!.getAttribute('aria-label')).toBe('Copy trace ID');
      expect(text(details.querySelector('.raw')!)).toBe(`${text1} helm_provenance_unavailable`);
      // Nothing passes in a moment: the copy is not offered again.
      expect(d.button('copy-again')).toBeNull();
      await expectAccessible(d.root);
    }
  });

  it("R-UI-299 a fetch the upstream or the connection failed leads to its download in the remote's tab Downloads and closes the dialog, one Quader refused or a remote the reader does not see leads nowhere", async () => {
    const version: CopyDialogData = {
      source: { kind: 'version', repositories: ['web/npm-remote'], format: 'npm', name: '@team-a/ui', version: '1.0.0', versionName: '1.0.0' },
    };
    const show = async (side: CopyFetchFailure['side'], seen = true) => {
      const d = await open(version, (f) => {
        f.repos.repositories = f.repos.repositories.filter((r) => r.key !== 'npm-remote');
        if (seen) f.repos.repositories.push({ key: 'npm-remote', project: 'web', class: 'remote', format: 'npm' });
        const fetch: CopyFetchFailure = {
          class: 'upstream_error', side, step: 'status', code: 'upstream_error', status: 503, retry: { decision: 'none', reason: 'may_pass', at: null },
        };
        f.copy.answer = () => ({
          done: true,
          result: copyResult({
            files: 0,
            versions: [
              { package: '@team-a/ui', version: '1.0.0', targetPackage: '@team-a/ui', targetVersion: '1.0.0', outcome: 'refused', code: 'conan_not_cached', text: '', files: 1, fetch },
            ],
          }),
        });
      });
      await d.press('copy-dry-run');
      return { ...d, link: d.root.querySelector<HTMLAnchorElement>('[data-testid="copy-fetch-downloads"]') };
    };
    for (const side of ['upstream', 'connection'] as const) {
      const d = await show(side);
      expect(text(d.link!)).toBe('Show this download in Downloads of web/npm-remote');
      expect(d.link!.getAttribute('href')).toBe('/projects/web/repositories/npm-remote/downloads?name=@team-a%2Fui');
      await expectAccessible(d.root);
      d.link!.click();
      expect(d.closed).toEqual([{ changed: false, pending: false, reported: false, target: 'web/npm-local', targetPath: '' }]);
    }
    expect((await show('quader')).link).toBeNull();
    expect((await show('upstream', false)).link).toBeNull();
  });

  it('R-UI-013 a copy above the synchronous bound runs as a job, which the dialog follows and whose result it shows', async () => {
    const d = await open(SOURCE_FILE, (f) => {
      f.copy.answer = () => ({ done: false, job: { id: 'job-copy-1', kind: 'items-copy', state: 'queued', href: '/api/v1/system/jobs/job-copy-1' } });
      f.jobs.jobList = [
        {
          id: 'job-copy-1',
          kind: 'items-copy',
          state: 'succeeded',
          replica: 'r1',
          enqueuedAt: '2026-12-13T10:00:00Z',
          startedAt: '2026-12-13T10:00:01Z',
          finishedAt: '2026-12-13T10:00:09Z',
          attempt: 1,
          maxAttempts: 3,
          progress: { done: 1200, total: 1200, unit: 'items' },
          result: copyResult({
            files: 1199,
            messages: [{ level: 'error', path: 'releases/1.0/app.zip', code: 'quota_exceeded', text: 'The quota of the target is reached.' }],
          }) as unknown as Record<string, unknown>,
          error: null,
          triggeredBy: 'user:alice',
          target: null,
          href: '/api/v1/system/jobs/job-copy-1',
        },
      ];
    });
    await d.press('copy-run');
    await settle(d.fixture);
    await settle(d.fixture);
    expect(text(d.button('copy-report'))).toContain('Copied1,199 files');
    expect(text(d.button('copy-report'))).toContain("The target's storage quota would be exceeded.");
  });

  it('R-UI-013 a refusal of the whole request stands in the dialog, and without a target the dialog says so', async () => {
    const d = await open(SOURCE_FILE, (f) => {
      f.copy.failure = new ApiError(422, { code: 'not_a_package', status: 422, detail: 'A repository of the format npm takes no copy from a generic repository.' }, null);
    });
    await d.press('copy-dry-run');
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('takes no copy from a generic repository');

    const none = await open(SOURCE_FILE, (f) => {
      f.session.allow = () => false;
    });
    expect(text(none.button('copy-no-target'))).toBe('There is no repository you may copy this to.');
    expect(none.button('copy-run').disabled).toBe(true);
  });

  it('R-UI-013 where every repository the caller may write to holds the version, the dialog says so, asked with the same check', async () => {
    const held = { kind: 'version', repositories: ['web/npm-local', 'web/npm-release'], format: 'npm', name: 'lib', version: '1.0.0', versionName: '1.0.0' } as const;
    const d = await open({ source: held });
    expect(text(d.button('copy-no-target'))).toBe('Every repository you may copy this to already holds it.');
    expect(d.button('copy-run').disabled).toBe(true);
    expect(d.session.checkCalls).toEqual([
      ['web/npm-all', 'web/npm-local', 'web/npm-release'].map((repository) => ({ repository, action: 'deploy', package: 'lib' })),
    ]);
    // A target that lacks it is offered as ever, and a holder the caller may not write to is none to speak of.
    const other = await open({ source: { ...held, repositories: ['web/npm-local'] } });
    expect(other.button('copy-no-target')).toBeNull();
    const reader = await open({ source: held }, (f) => {
      f.session.allow = () => false;
    });
    expect(text(reader.button('copy-no-target'))).toBe('There is no repository you may copy this to.');
    const move = await open({ source: { kind: 'path', repository: 'web/npm-local', format: 'npm', path: 'lib/-/lib-1.0.0.tgz' }, move: true }, (f) => {
      f.session.allow = (c) => c.repository === 'web/npm-local';
    });
    expect(text(move.button('copy-no-target'))).toBe('Every repository you may move this to already holds it.');
  });

  it('R-UI-013 a level of many files shows its folders, eight of nine with the hint that more are there', async () => {
    const d = await open(SOURCE_FILE, (f) => {
      // Many files before the folders in the byte order of the paths: the browse asks the folders alone, nine tiny rows.
      const files = Array.from({ length: 1000 }, (_, i) => ({ path: `a-${String(i).padStart(4, '0')}.txt`, kind: 'file' as const, size: 1 }));
      const folders = Array.from({ length: 9 }, (_, i) => ({ path: `z-folder-${i}`, kind: 'folder' as const }));
      f.files.tree.set('web/generic-release', [...files, ...folders]);
    });
    const up = () => d.root.querySelector<HTMLButtonElement>('.browse-up')!;
    up().click();
    await settle(d.fixture);
    up().click();
    await settle(d.fixture);
    await settle(d.fixture);
    expect([...d.root.querySelectorAll('.browse-folder')].map(text)).toEqual(Array.from({ length: 8 }, (_, i) => `folderz-folder-${i}`));
    expect(text(d.button('copy-browse'))).toContain('This folder holds more than is shown; type a path to reach the rest.');
  });
});

describe('The targets of a copy (R-UI-013)', () => {
  it('R-UI-013 a version goes only to another repository of its format, and never to a holder of it', () => {
    const all = [
      { key: 'npm-local', project: 'web', class: 'local', format: 'npm' },
      { key: 'npm-release', project: 'web', class: 'local', format: 'npm' },
      { key: 'npm-staging', project: 'web', class: 'local', format: 'npm' },
      { key: 'generic-local', project: 'web', class: 'local', format: 'generic' },
    ].map((r) => ({ description: '', addresses: [], disabled: false, lastActivityAt: null, visibility: { artifacts: 'private', wiki: 'private' }, bastions: [], logicalBytes: 0, ...r }) as const);
    const got = targetCandidates(all as never, [GENERIC_FORMAT, PACKAGE_FORMAT], {
      kind: 'version',
      repositories: ['web/npm-local', 'web/npm-staging'],
      format: 'npm',
      name: '@team-a/ui',
      version: '1.4.0',
      versionName: '1.4.0',
    });
    expect(got.targets.map((t) => t.ref)).toEqual(['web/npm-release']);
    expect(got.held.map((t) => t.ref)).toEqual(['web/npm-local', 'web/npm-staging']);
    // A format without a copier offers no target of its own format.
    expect(
      targetCandidates(all as never, [GENERIC_FORMAT, { ...PACKAGE_FORMAT, copies: false }], {
        kind: 'path',
        repository: 'web/npm-local',
        format: 'npm',
        path: '@team-a/ui',
      }),
    ).toMatchObject({ targets: [{ ref: 'web/generic-local' }], held: [] });
  });
});
