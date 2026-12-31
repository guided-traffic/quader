import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { IndexStateApi } from '../../../api/index-state-api';
import { ApiError } from '../../../api/problem';
import { RepositoriesApi } from '../../../api/repositories-api';
import { RpmApi, rpmRefusal } from '../../../api/rpm-api';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeRepositoriesApi } from '../../../api/testing/fakes-catalog';
import { FakeIndexStateApi } from '../../../api/testing/fakes-index-state';
import { FakeRpmApi } from '../../../api/testing/fakes-rpm';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { RpmUploadData, RpmUploadDialog, folderProblem } from './rpm-upload-dialog';

/**
 * Opens the dialog for a local repository of folder depth 2 with two folders, as the repository's page opens it; `consumer` reads the
 * repository's consumer view, without its settings, as a caller who may deploy but not manage it does.
 */
async function open(depth = 2, consumer = false, folders = true) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [RpmUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'web/rpm-local' } satisfies RpmUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const repos = TestBed.inject(RepositoriesApi) as FakeRepositoriesApi;
  repos.repositories = [
    ...repos.repositories,
    (consumer
      ? { key: 'rpm-local', project: 'web', class: 'local', format: 'rpm', addresses: ['https://quader.example.com/api/rpm/web/rpm-local/'], signatureGate: false }
      : { key: 'rpm-local', project: 'web', class: 'local', format: 'rpm', rpm: { depth } }) as never,
  ];
  const unit = (u: string, at: string) => ({
    unit: u,
    changeSeq: 1,
    publishedSeq: 1,
    generation: 1,
    publishedAt: at,
    state: 'current' as const,
  });
  (TestBed.inject(IndexStateApi) as FakeIndexStateApi).index = {
    units: folders ? [unit('el9/x86_64', '2026-12-01T10:00:00Z'), unit('el10/x86_64', '2026-12-10T10:00:00Z')] : [],
  };
  const api = TestBed.inject(RpmApi) as FakeRpmApi;
  const fixture = TestBed.createComponent(RpmUploadDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const field = () => root.querySelector<HTMLInputElement>('#rpm-upload-folder')!;
  const button = (label: string) =>
    [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => text(b) === label)!;
  const choose = async (name: string) => {
    const input = root.querySelector<HTMLInputElement>('input[type="file"]')!;
    Object.defineProperty(input, 'files', {
      value: [new File([new Uint8Array(512)], name)],
      configurable: true,
    });
    input.dispatchEvent(new Event('change'));
    await settle(fixture);
  };
  const type = async (value: string) => {
    field().value = value;
    field().dispatchEvent(new Event('input'));
    await settle(fixture);
  };
  return { fixture, root, api, field, button, choose, type };
}

describe('Upload package of an RPM repository (R-RPM-026)', () => {
  it("R-RPM-026 holds the folder published last, offers the repository's folders, says the depth and uploads into the folder", async () => {
    const d = await open();
    expect(d.field().value).toBe('el10/x86_64');
    expect(
      [...d.root.querySelectorAll<HTMLOptionElement>('#rpm-upload-folders option')].map(
        (o) => o.value,
      ),
    ).toEqual(['el10/x86_64', 'el9/x86_64']);
    expect(text(d.root.querySelector('#rpm-upload-depth')!)).toContain('folder depth of 2');
    await d.choose('hello-1.0-1.el10.x86_64.rpm');
    d.button('Upload').click();
    await settle(d.fixture);
    expect(d.api.uploads).toEqual([
      { ref: 'web/rpm-local', file: 'hello-1.0-1.el10.x86_64.rpm', folder: 'el10/x86_64' },
    ]);
    expect(text(d.root.querySelector('[data-testid="rpm-upload-outcome"]')!)).toContain(
      'hello 1.0-1.el10 (x86_64)',
    );
    await expectAccessible(d.root);
  });

  it('R-RPM-026 a folder above the depth, or of a name no folder has, is refused before the file is sent', async () => {
    const d = await open();
    await d.choose('hello-1.0-1.el10.x86_64.rpm');
    await d.type('el10');
    expect(d.button('Upload').disabled).toBe(true);
    expect(text(d.root.querySelector('#rpm-upload-depth')!)).toContain('a package goes into a folder at that depth');
    await d.type('el10/x86_64/extra');
    expect(d.button('Upload').disabled).toBe(false);
    expect(folderProblem('el10/repodata', 2)).toBe('shape');
    expect(folderProblem('el10/$basearch', 2)).toBe('shape');
    expect(folderProblem('', 0)).toBeNull();
    expect(d.api.uploads).toEqual([]);
  });

  it('R-RPM-026 a caller who reads the consumer view takes the depth from the index, and is told nothing of it without a folder', async () => {
    const d = await open(2, true);
    expect(d.field().value).toBe('el10/x86_64');
    expect(text(d.root.querySelector('#rpm-upload-depth')!)).toContain('folder depth of 2');
    const e = await open(2, true, false);
    expect(e.field().value).toBe('');
    expect(text(e.root.querySelector('#rpm-upload-depth')!)).toContain("The repository's folder depth decides");
  });

  it("R-RPM-014 the publish route's one-line refusal becomes a problem with its code and message", () => {
    const raw = new ApiError(409, null, 'req-1', null, {
      body: 'rpm_nevra_exists: hello-0:1.0-1.el10.x86_64 is already in el10/x86_64',
    });
    const e = rpmRefusal(raw) as ApiError;
    expect(e.problem).toEqual({
      code: 'rpm_nevra_exists',
      status: 409,
      detail: 'hello-0:1.0-1.el10.x86_64 is already in el10/x86_64',
    });
    expect(e.requestId).toBe('req-1');
    expect(rpmRefusal(new ApiError(502, null, null, null, { body: '<html>' }))).toBeInstanceOf(
      ApiError,
    );
  });
});
