import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { HelmApi } from '../../../api/helm-api';
import { ApiError } from '../../../api/problem';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeHelmApi } from '../../../api/testing/fakes-helm';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { HelmUploadData, HelmUploadDialog } from './helm-upload-dialog';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakeHelmApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [HelmUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'web/charts' } satisfies HelmUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(HelmApi) as FakeHelmApi;
  setup?.(api);
  const fixture = TestBed.createComponent(HelmUploadDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const choose = async (...names: string[]): Promise<void> => {
    const input = root.querySelector<HTMLInputElement>('input[type="file"]')!;
    const files = names.map((n, i) => new File([new Uint8Array(i === 0 ? 1024 : 512)], n));
    Object.defineProperty(input, 'files', { value: files, configurable: true });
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

describe('Upload chart of a Helm repository (R-HELM-011)', () => {
  it('R-HELM-011 sends the chosen archive with its provenance file and links the version it published', async () => {
    const d = await open();
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.choose('gateway-1.4.0.tgz.prov', 'gateway-1.4.0.tgz');
    await d.upload();
    expect(d.api.calls).toEqual([{ ref: 'web/charts', archive: 512, provenance: 1024 }]);
    expect(text(d.root.querySelector('[data-testid="helm-upload-outcome"]')!)).toBe('The chart is published with its provenance file: gateway 1.4.0');
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(link.getAttribute('href')).toBe('/projects/web/packages/helm/gateway@1.4.0');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    await expectAccessible(d.root);
  });

  it('R-UI-216 a refused upload keeps the file and says why', async () => {
    const refusal = new ApiError(409, { code: 'helm_version_exists', status: 409, detail: 'gateway 1.4.0 is published.' }, 'r-1');
    const d = await open((api) => (api.published = refusal));
    await d.choose('gateway-1.4.0.tgz');
    await d.upload();
    expect(d.api.calls).toEqual([{ ref: 'web/charts', archive: 1024, provenance: null }]);
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('gateway 1.4.0 is published');
    expect(text(d.root.querySelector('.name')!)).toBe('gateway-1.4.0.tgz');
    await expectAccessible(d.root);
  });
});
