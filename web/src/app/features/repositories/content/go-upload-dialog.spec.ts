import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { GoApi } from '../../../api/go-api';
import { ApiError } from '../../../api/problem';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeGoApi } from '../../../api/testing/fakes-go';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { GoUploadData, GoUploadDialog } from './go-upload-dialog';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakeGoApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [GoUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'payments/go-local' } satisfies GoUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(GoApi) as FakeGoApi;
  setup?.(api);
  const fixture = TestBed.createComponent(GoUploadDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const choose = async (name: string): Promise<void> => {
    const input = root.querySelector<HTMLInputElement>('input[type="file"]')!;
    Object.defineProperty(input, 'files', { value: [new File([new Uint8Array(2048)], name)], configurable: true });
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

describe('Upload module of a Go repository (R-GO-006)', () => {
  it('R-GO-006 sends the chosen zip and links the version it published', async () => {
    const d = await open();
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.choose('ledger-v1.4.0.zip');
    await d.upload();
    expect(d.api.calls).toEqual([{ ref: 'payments/go-local', zip: 2048 }]);
    expect(text(d.root.querySelector('[data-testid="go-upload-outcome"]')!)).toBe(
      'The module version is published: git.corp.example/payments/ledger v1.4.0',
    );
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(link.getAttribute('href')).toBe('/projects/payments/packages/go/git.corp.example/payments/ledger@v1.4.0');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    await expectAccessible(d.root);
  });

  it('R-UI-216 a refused upload keeps the zip and says why', async () => {
    const refusal = new ApiError(409, { code: 'go_version_exists', status: 409, detail: 'v1.4.0 of the module is published.' }, 'r-1');
    const d = await open((api) => (api.published = refusal));
    await d.choose('ledger-v1.4.0.zip');
    await d.upload();
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('v1.4.0 of the module is published');
    expect(text(d.root.querySelector('.name')!)).toBe('ledger-v1.4.0.zip');
    await expectAccessible(d.root);
  });
});
