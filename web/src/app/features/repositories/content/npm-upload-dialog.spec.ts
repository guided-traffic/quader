import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { NpmApi } from '../../../api/npm-api';
import { ApiError } from '../../../api/problem';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeNpmApi } from '../../../api/testing/fakes-npm';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { NpmUploadData, NpmUploadDialog } from './npm-upload-dialog';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakeNpmApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [NpmUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'web/npm-local' } satisfies NpmUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(NpmApi) as FakeNpmApi;
  setup?.(api);
  const fixture = TestBed.createComponent(NpmUploadDialog);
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

describe('Upload package of an npm repository (R-NPM-036)', () => {
  it('R-NPM-036 sends the chosen tarball and links the version it published', async () => {
    const d = await open();
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.choose('acme-ui-kit-4.3.0.tgz');
    await d.upload();
    expect(d.api.calls).toEqual([{ ref: 'web/npm-local', tarball: 1024 }]);
    expect(text(d.root.querySelector('[data-testid="npm-upload-outcome"]')!)).toBe('The package is published: @acme/ui-kit 4.3.0');
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(link.getAttribute('href')).toBe('/projects/web/packages/npm/@acme/ui-kit@4.3.0');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    expect(d.root.querySelector('[data-testid="npm-upload-notice"]')).toBeNull();
    await expectAccessible(d.root);
  });

  it("R-NPM-036 the result shows the server's npm-notice: latest kept back by the latest guard", async () => {
    const notice = 'latest stays at 5.0.0; move it with npm dist-tag add';
    const d = await open((api) => (api.published = { name: '@acme/ui-kit', version: '4.3.0', notice }));
    await d.choose('acme-ui-kit-4.3.0.tgz');
    await d.upload();
    expect(text(d.root.querySelector('[data-testid="npm-upload-notice"]')!)).toBe(`The server notes: ${notice}`);
    expect(text(d.root.querySelector('[role="status"]')!)).toBe(`@acme/ui-kit 4.3.0 is published. ${notice}`);
    await expectAccessible(d.root);
  });

  it('R-UI-216 a refused upload keeps the file and says why', async () => {
    const refusal = new ApiError(409, { code: 'npm_version_exists', status: 409, detail: '@acme/ui-kit@4.3.0 is stored with other bytes.' }, 'r-1');
    const d = await open((api) => (api.published = refusal));
    await d.choose('acme-ui-kit-4.3.0.tgz');
    await d.upload();
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('stored with other bytes');
    expect(text(d.root)).toContain('acme-ui-kit-4.3.0.tgz');
    expect(buttonOf(d.root, 'Upload').disabled).toBe(false);
  });
});
