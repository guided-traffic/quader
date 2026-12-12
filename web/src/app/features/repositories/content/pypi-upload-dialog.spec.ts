import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { ApiError } from '../../../api/problem';
import { PypiApi } from '../../../api/pypi-api';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakePypiApi } from '../../../api/testing/fakes-pypi';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { PypiUploadData, PypiUploadDialog } from './pypi-upload-dialog';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakePypiApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [PypiUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'web/pypi-local' } satisfies PypiUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(PypiApi) as FakePypiApi;
  setup?.(api);
  const fixture = TestBed.createComponent(PypiUploadDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const choose = async (name: string): Promise<void> => {
    const input = root.querySelector<HTMLInputElement>('input[type="file"]')!;
    Object.defineProperty(input, 'files', { value: [new File([new Uint8Array(1024)], name)], configurable: true });
    input.dispatchEvent(new Event('change'));
    await settle(fixture);
  };
  const upload = async (): Promise<void> => {
    buttonOf(root, 'Upload').click();
    await settle(fixture);
  };
  return { fixture, root, api, close, choose, upload };
}

function buttonOf(root: ParentNode, label: string): HTMLButtonElement {
  const b = [...root.querySelectorAll<HTMLButtonElement>('button')].find((x) => text(x) === label);
  if (!b) throw new Error(`no button ${label}`);
  return b;
}

describe('Upload package of a PyPI repository (R-PYPI-011)', () => {
  it('R-PYPI-011 takes a wheel or an sdist, sends it and links the project that lists it', async () => {
    const d = await open();
    expect(d.root.querySelector('input[type="file"]')!.getAttribute('accept')).toBe('.whl,.tar.gz,.zip');
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.choose('acme_client-2.1.0-py3-none-any.whl');
    await d.upload();
    expect(d.api.calls).toEqual([{ ref: 'web/pypi-local', file: 'acme_client-2.1.0-py3-none-any.whl', size: 1024 }]);
    expect(text(d.root.querySelector('[data-testid="pypi-upload-outcome"]')!)).toBe('The file is uploaded: acme_client-2.1.0-py3-none-any.whl');
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(text(link)).toBe('Open package');
    expect(link.getAttribute('href')).toBe('/projects/web/packages/pypi/acme-client');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    await expectAccessible(d.root);
  });

  it('R-UI-216 a refused upload keeps the file and says why', async () => {
    const refusal = new ApiError(409, { code: 'pypi_file_exists', status: 409, detail: 'acme_client-2.1.0.tar.gz is stored with other bytes.' }, 'r-1');
    const d = await open((api) => (api.published = refusal));
    await d.choose('acme_client-2.1.0.tar.gz');
    await d.upload();
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('stored with other bytes');
    expect(text(d.root.querySelector('.drop .name')!)).toBe('acme_client-2.1.0.tar.gz');
    buttonOf(d.root, 'Cancel').click();
    expect(d.close).toHaveBeenCalledWith(false);
  });
});
