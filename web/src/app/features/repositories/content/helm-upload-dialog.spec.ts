import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Subject } from 'rxjs';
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
  const keys = new Subject<KeyboardEvent>();
  await TestBed.configureTestingModule({
    imports: [HelmUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'web/charts' } satisfies HelmUploadData },
      { provide: DialogRef, useValue: { close, backdropClick: new Subject<MouseEvent>(), keydownEvents: keys } },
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
  const escape = async (): Promise<void> => {
    keys.next(new KeyboardEvent('keydown', { key: 'Escape' }));
    await settle(fixture);
  };
  return { fixture, root, api, close, choose, upload, escape };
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

  it('R-HELM-011 a chart stored without its refused provenance file is named as published with the reason, takes another .prov alone, and closes as published', async () => {
    const refusal = new ApiError(400, { code: 'invalid_provenance', status: 400, detail: 'The provenance file names another archive.' }, 'r-2');
    const d = await open((api) => (api.provenanceRefused = refusal));
    await d.choose('gateway-1.4.0.tgz', 'other-1.0.0.tgz.prov');
    await d.upload();
    const outcome = (): string => text(d.root.querySelector('[data-testid="helm-upload-outcome"]')!);
    expect(outcome()).toBe('The chart is published without its provenance file: gateway 1.4.0');
    expect(d.root.querySelector('quader-error-notice')).not.toBeNull();
    expect(text(d.root.querySelector('.name')!)).toBe('other-1.0.0.tgz.prov');
    await expectAccessible(d.root);

    // An archive is not taken again; the chosen .prov goes alone, and its refusal stands as the first one did.
    await d.choose('gateway-1.4.0.tgz');
    expect(text(d.root.querySelector('.name')!)).toBe('other-1.0.0.tgz.prov');
    buttonOf(d.root, 'Upload provenance file').click();
    await settle(d.fixture);
    expect(d.root.querySelector('quader-error-notice')).not.toBeNull();
    await d.escape();
    expect(d.close).toHaveBeenLastCalledWith(true);

    d.api.provenanceRefused = null;
    await d.choose('gateway-1.4.0.tgz.prov');
    expect(d.root.querySelector('quader-error-notice')).toBeNull();
    buttonOf(d.root, 'Upload provenance file').click();
    await settle(d.fixture);
    expect(d.api.calls).toHaveLength(1);
    expect(d.api.provenanceCalls).toEqual([
      { ref: 'web/charts', chart: 'gateway 1.4.0', file: 512 },
      { ref: 'web/charts', chart: 'gateway 1.4.0', file: 1024 },
    ]);
    expect(outcome()).toBe('The chart is published with its provenance file: gateway 1.4.0');
    expect(d.root.querySelector('a.btn-confirm')?.getAttribute('href')).toBe('/projects/web/packages/helm/gateway@1.4.0');
    buttonOf(d.root, 'Close').click();
    expect(d.close).toHaveBeenLastCalledWith(true);
  });
});
