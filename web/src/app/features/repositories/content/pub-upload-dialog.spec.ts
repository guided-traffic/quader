import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { ApiError } from '../../../api/problem';
import { PubApi } from '../../../api/pub-api';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakePubApi } from '../../../api/testing/fakes-pub';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { PubUploadData, PubUploadDialog } from './pub-upload-dialog';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakePubApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [PubUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'payments/dart-local' } satisfies PubUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(PubApi) as FakePubApi;
  setup?.(api);
  const fixture = TestBed.createComponent(PubUploadDialog);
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

describe('Upload package of a Dart and Flutter repository (R-PUB-011)', () => {
  it('R-PUB-025 sends the chosen archive and links the version it published', async () => {
    const d = await open();
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.choose('acme_core-1.4.0.tar.gz');
    await d.upload();
    expect(d.api.calls).toEqual([{ ref: 'payments/dart-local', archive: 'acme_core-1.4.0.tar.gz' }]);
    expect(text(d.root.querySelector('[data-testid="pub-upload-outcome"]')!)).toBe('The package is published: acme_core 1.4.0');
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(link.getAttribute('href')).toBe('/projects/payments/packages/pub/acme_core@1.4.0');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    await expectAccessible(d.root);
  });

  it('R-UI-216 a refused upload keeps the archive and says why', async () => {
    const refusal = new ApiError(409, { code: 'pub_version_exists', status: 409, detail: 'acme_core 1.4.0 is published.' }, 'r-1');
    const d = await open((api) => (api.published = refusal));
    await d.choose('acme_core-1.4.0.tar.gz');
    await d.upload();
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('acme_core 1.4.0 is published');
    expect(text(d.root.querySelector('.name')!)).toBe('acme_core-1.4.0.tar.gz');
    await expectAccessible(d.root);
  });
});
