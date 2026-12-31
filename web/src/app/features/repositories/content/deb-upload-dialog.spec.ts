import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { DebApi, DebPublished } from '../../../api/deb-api';
import { IndexStateApi, IndexUnit } from '../../../api/index-state-api';
import { ApiError } from '../../../api/problem';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeDebApi } from '../../../api/testing/fakes-deb';
import { FakeIndexStateApi } from '../../../api/testing/fakes-index-state';
import { describeProblem } from '../../../core/http/problem-messages';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { DebUploadData, DebUploadDialog, latestSuite } from './deb-upload-dialog';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakeDebApi, index: FakeIndexStateApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [DebUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'web/deb-local' } satisfies DebUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(DebApi) as FakeDebApi;
  setup?.(api, TestBed.inject(IndexStateApi) as FakeIndexStateApi);
  const fixture = TestBed.createComponent(DebUploadDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const choose = async (name: string): Promise<void> => {
    const input = root.querySelector<HTMLInputElement>('input[type="file"]')!;
    Object.defineProperty(input, 'files', { value: [new File([new Uint8Array(1024)], name)], configurable: true });
    input.dispatchEvent(new Event('change'));
    await settle(fixture);
  };
  const field = (id: string): HTMLInputElement => root.querySelector<HTMLInputElement>(`#deb-upload-${id}`)!;
  const type = async (id: string, value: string): Promise<void> => {
    field(id).value = value;
    field(id).dispatchEvent(new Event('input'));
    await settle(fixture);
  };
  const offered = (id: string): string[] => [...root.querySelectorAll<HTMLOptionElement>(`#deb-upload-${id} option`)].map((o) => o.value);
  const upload = async (): Promise<void> => {
    buttonOf(root, 'Upload').click();
    await settle(fixture);
  };
  return { fixture, root, api, close, choose, field, type, offered, upload };
}

function buttonOf(root: ParentNode, label: string): HTMLButtonElement {
  const b = [...root.querySelectorAll<HTMLButtonElement>('button')].find((x) => text(x) === label);
  if (!b) throw new Error(`no button ${label}`);
  return b;
}

describe('Upload package of a Debian repository (R-DEB-006)', () => {
  it('R-DEB-006 holds the suite published last and main, offers the repository own names, and uploads the file there', async () => {
    const d = await open();
    expect(d.field('distribution').value).toBe('stable');
    expect(d.field('component').value).toBe('main');
    expect(d.offered('distributions')).toEqual(['stable', 'testing']);
    expect(d.offered('components')).toEqual(['contrib', 'main']);
    await d.type('distribution', 'testing');
    expect(d.offered('components')).toEqual(['main']);
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.choose('hello_2.10-3_amd64.deb');
    await d.type('component', 'contrib');
    await d.upload();
    expect(d.api.uploads).toEqual([{ ref: 'web/deb-local', file: 'hello_2.10-3_amd64.deb', at: { distribution: 'testing', component: 'contrib' } }]);
    expect(text(d.root.querySelector('[data-testid="deb-upload-outcome"]')!)).toBe('The package is stored: hello 2.10-3 (amd64)');
    expect(text(d.root)).toContain('Listed in stable/main.');
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(link.getAttribute('href')).toBe('/projects/web/packages/deb/hello@2.10-3');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    await expectAccessible(d.root);
  });

  it('R-DEB-006 several suites and components separated by commas go in one upload, each listed', async () => {
    const d = await open((api) => {
      api.published = {
        ...(api.published as DebPublished),
        coordinates: [
          { distribution: 'stable', component: 'main' },
          { distribution: 'stable', component: 'contrib' },
          { distribution: 'testing', component: 'main' },
          { distribution: 'testing', component: 'contrib' },
        ],
      };
    });
    await d.type('distribution', 'stable, testing,');
    // The components either suite lists, each once.
    expect(d.offered('components')).toEqual(['contrib', 'main']);
    await d.type('component', ' main ,contrib');
    await d.choose('hello_2.10-3_amd64.deb');
    await d.upload();
    expect(d.api.uploads.map((u) => u.at)).toEqual([{ distribution: 'stable,testing', component: 'main,contrib' }]);
    expect(text(d.root)).toContain('Listed in stable/main, stable/contrib, testing/main, testing/contrib.');
    // A field of commas alone names nothing: no upload.
    const none = await open();
    await none.choose('hello_2.10-3_amd64.deb');
    await none.type('distribution', ' , ');
    expect(buttonOf(none.root, 'Upload').disabled).toBe(true);
  });

  it('R-DEB-006 holds stable and main in an empty repository, and in one whose suites could not be read', async () => {
    const empty = await open((_api, index) => (index.index = { units: [] }));
    expect(empty.field('distribution').value).toBe('stable');
    expect(empty.offered('components')).toEqual(['main']);
    const failed = await open((_api, index) => (index.failure = new ApiError(503, { code: 'unavailable', status: 503, detail: 'down' }, 'r-0')));
    expect(failed.field('distribution').value).toBe('stable');
    expect(failed.offered('distributions')).toEqual([]);
  });

  it('R-UI-216 a refused upload keeps the file and the fields and says why', async () => {
    const refusal = new ApiError(409, { code: 'deb_version_exists', status: 409, detail: 'hello 2.10-3 amd64 is stored with other bytes.' }, 'r-1');
    const d = await open((api) => (api.published = refusal));
    await d.choose('hello_2.10-3_amd64.deb');
    await d.upload();
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('stored with other bytes');
    expect(text(d.root)).toContain('hello_2.10-3_amd64.deb');
    expect(d.field('distribution').value).toBe('stable');
    expect(buttonOf(d.root, 'Upload').disabled).toBe(false);
  });

  it('R-DEB-009 an upload into a full index says which index is full, whose the limit is and what helps', async () => {
    const full = { code: 'deb_index_full', status: 409, detail: 'x', suite: 'stable', component: 'main', architecture: 'amd64' };
    const d = await open((api) => (api.published = new ApiError(409, { ...full, bound: 'paragraphs', limit: 500_000 }, 'r-1')));
    await d.choose('hello_2.10-3_amd64.deb');
    await d.upload();
    const said = text(d.root.querySelector('quader-error-notice [role="alert"]')!);
    expect(said).toContain('The index of the suite stable, component main, architecture amd64 is full: it holds at most 500,000 packages.');
    expect(said).toContain("The limit is Quader's own; no setting raises it.");
    expect(said).toContain('Remove packages from the suite for good');
    const bytes = describeProblem(new ApiError(409, { ...full, bound: 'bytes', limit: 2 ** 30 }, 'r-1'));
    expect(bytes.text).toContain('it holds at most 1.0\u00a0GiB of package data.');
    expect(describeProblem(new ApiError(409, { code: 'deb_index_full', status: 409 }, 'r-1')).known).toBe(false);
  });

  it('R-DEB-007 an upload whose control data is past a bound says so, whose the limit is, and points to the bound', async () => {
    const refusal = new ApiError(413, { code: 'deb_control_too_large', status: 413, detail: 'The control file is larger than 1 MiB.' }, 'r-1');
    const d = await open((api) => (api.published = refusal));
    await d.choose('hello_2.10-3_amd64.deb');
    await d.upload();
    const said = text(d.root.querySelector('quader-error-notice [role="alert"]')!);
    expect(said).toContain("The package's control data has more fields, or is larger, than a repository's index can list.");
    expect(said).toContain("The limit is Quader's own; no setting raises it. Nothing was stored.");
  });

  it('R-DEB-006 the suite a new dialog holds is the one published last, stable without one', () => {
    const suite = (unit: string, publishedAt: string | null): IndexUnit => ({
      unit,
      publishedAt,
      changeSeq: 1,
      publishedSeq: 1,
      generation: 1,
      state: 'current',
      deb: { components: [] },
    });
    expect(latestSuite([suite('stable', '2026-11-08T10:00:00Z'), suite('testing', '2026-11-09T10:00:00Z'), suite('new', null)])).toBe('testing');
    expect(latestSuite([suite('new', null)])).toBe('stable');
    expect(latestSuite([])).toBe('stable');
  });
});
