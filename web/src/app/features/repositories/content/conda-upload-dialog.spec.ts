import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { CondaApi, condaFileName, validSubdir } from '../../../api/conda-api';
import { ApiError } from '../../../api/problem';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeCondaApi } from '../../../api/testing/fakes-conda';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { CondaUploadData, CondaUploadDialog } from './conda-upload-dialog';

/** Opens the dialog for a local Conda repository, as the repository's page opens it. */
async function open() {
  TestBed.resetTestingModule();
  await TestBed.configureTestingModule({
    imports: [CondaUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'web/conda-local' } satisfies CondaUploadData },
      { provide: DialogRef, useValue: { close: vi.fn() } },
    ],
  }).compileComponents();
  const api = TestBed.inject(CondaApi) as FakeCondaApi;
  const fixture = TestBed.createComponent(CondaUploadDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const field = () => root.querySelector<HTMLInputElement>('#conda-upload-subdir')!;
  const button = (label: string) => [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => text(b) === label)!;
  const choose = async (name: string) => {
    const chooser = root.querySelector<HTMLInputElement>('input[type="file"]')!;
    Object.defineProperty(chooser, 'files', { value: [new File([new Uint8Array(512)], name)], configurable: true });
    chooser.dispatchEvent(new Event('change'));
    await settle(fixture);
  };
  const type = async (value: string) => {
    field().value = value;
    field().dispatchEvent(new Event('input'));
    await settle(fixture);
  };
  return { fixture, root, api, field, button, choose, type };
}

describe('Upload package of a Conda repository (R-CONDA-022)', () => {
  it('R-CONDA-022 R-CONDA-008 asks the subdir, offers the common ones and uploads the file into it', async () => {
    const d = await open();
    expect(d.field().value).toBe('');
    expect([...d.root.querySelectorAll<HTMLOptionElement>('#conda-upload-subdirs option')].map((o) => o.value).slice(0, 3)).toEqual([
      'noarch',
      'linux-64',
      'linux-aarch64',
    ]);
    await d.choose('acme-lib-1.2.0-py312_0.conda');
    expect(d.button('Upload').disabled).toBe(true);
    await d.type('linux-64');
    d.button('Upload').click();
    await settle(d.fixture);
    expect(d.api.uploads).toEqual([{ ref: 'web/conda-local', file: 'acme-lib-1.2.0-py312_0.conda', subdir: 'linux-64' }]);
    expect(text(d.root.querySelector('[data-testid="conda-upload-outcome"]')!)).toContain('acme-lib 1.2.0 (py312_0) in linux-64');
    expect(d.root.querySelector('a.btn-confirm')?.getAttribute('href')).toBe('/projects/web/packages/conda/acme-lib@1.2.0');
    await expectAccessible(d.root);
  });

  it('R-CONDA-022 a subdir or a file name conda does not allow is refused before the file is sent; a refusal of the publish stands', async () => {
    const d = await open();
    await d.choose('acme-lib.conda');
    await d.type('noarch');
    expect(d.button('Upload').disabled).toBe(true);
    expect(text(d.root)).toContain('<name>-<version>-<build>.conda');
    await d.choose('acme-lib-1.2.0-py_0.tar.bz2');
    await d.type('Linux_64');
    expect(d.button('Upload').disabled).toBe(true);
    expect(text(d.root.querySelector('#conda-upload-subdir-hint')!)).toContain('joined by a dash');
    expect(d.api.uploads).toEqual([]);
    await d.type('noarch');
    d.api.published = new ApiError(400, { code: 'conda_invalid_package', status: 400, detail: 'The file is not a conda package Quader reads: info/index.json names the subdir "linux-64", the path "noarch".' }, 'req-1', null);
    d.button('Upload').click();
    await settle(d.fixture);
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('names the subdir');
  });

  it('R-CONDA-003 a file name is cut into name, version and build, and a subdir held to CEP-26, as the server does', () => {
    expect(condaFileName('r-base-4.5.2-h0_0.conda')).toEqual({ name: 'r-base', version: '4.5.2', build: 'h0_0' });
    expect(condaFileName('acme-lib-1.0.0-py_0.tar.bz2')).toEqual({ name: 'acme-lib', version: '1.0.0', build: 'py_0' });
    expect(condaFileName('acme.conda')).toBeNull();
    expect(['noarch', 'linux-64', 'emscripten-wasm32'].every(validSubdir)).toBe(true);
    expect(['linux', 'linux-64-x', 'Linux-64', '-64', 'linux-'].some(validSubdir)).toBe(false);
  });
});
