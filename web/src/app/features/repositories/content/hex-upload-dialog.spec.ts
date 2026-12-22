import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { HexApi } from '../../../api/hex-api';
import { ApiError } from '../../../api/problem';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeHexApi } from '../../../api/testing/fakes-hex';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { HexUploadData, HexUploadDialog } from './hex-upload-dialog';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakeHexApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [HexUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'payments/hex-local' } satisfies HexUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(HexApi) as FakeHexApi;
  setup?.(api);
  const fixture = TestBed.createComponent(HexUploadDialog);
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

describe('Upload package of a Hex repository (R-HEX-011, R-HEX-023)', () => {
  it('R-HEX-023 sends the chosen .tar and links the release it published', async () => {
    const d = await open();
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.choose('acme_hello-1.2.0.tar');
    await d.upload();
    expect(d.api.calls).toEqual([{ ref: 'payments/hex-local', tarball: 'acme_hello-1.2.0.tar' }]);
    expect(text(d.root.querySelector('[data-testid="hex-upload-outcome"]')!)).toBe('The release is published: acme_hello 1.2.0');
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(link.getAttribute('href')).toBe('/projects/payments/packages/hex/acme_hello@1.2.0');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    await expectAccessible(d.root);
  });

  it('R-UI-216 a refused upload keeps the .tar and says why', async () => {
    const refusal = new ApiError(422, { code: 'hex_version_exists', status: 422, detail: 'acme_hello 1.2.0 is published; a published version is never replaced.' }, 'r-1');
    const d = await open((api) => (api.published = refusal));
    await d.choose('acme_hello-1.2.0.tar');
    await d.upload();
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('acme_hello 1.2.0 is published');
    expect(text(d.root.querySelector('.name')!)).toBe('acme_hello-1.2.0.tar');
    await expectAccessible(d.root);
  });
});
