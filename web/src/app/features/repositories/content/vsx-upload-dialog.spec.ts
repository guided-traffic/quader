import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { ApiError } from '../../../api/problem';
import { VsxApi } from '../../../api/vsx-api';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeVsxApi } from '../../../api/testing/fakes-vsx';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { VsxUploadData, VsxUploadDialog } from './vsx-upload-dialog';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakeVsxApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [VsxUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'payments/vsx-own' } satisfies VsxUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(VsxApi) as FakeVsxApi;
  setup?.(api);
  const fixture = TestBed.createComponent(VsxUploadDialog);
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

describe('Upload extension of a VS Code extension repository (R-VSX-029)', () => {
  it('R-VSX-034 sends the chosen .vsix and links the version it published, its platform named where it is for one', async () => {
    const d = await open((api) => (api.published = { id: 'Acme.deploy-hints', version: '1.3.0', platform: 'linux-x64' }));
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.choose('deploy-hints-linux-x64-1.3.0.vsix');
    await d.upload();
    expect(d.api.calls).toEqual([{ ref: 'payments/vsx-own', vsix: 'deploy-hints-linux-x64-1.3.0.vsix' }]);
    expect(text(d.root.querySelector('[data-testid="vsx-upload-outcome"]')!)).toBe('The extension is published: Acme.deploy-hints 1.3.0 (linux-x64)');
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(link.getAttribute('href')).toBe('/projects/payments/packages/vsx/acme.deploy-hints@1.3.0');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    await expectAccessible(d.root);
  });

  it('R-VSX-034 a refused upload keeps the file and says in words what to do; the server names what was refused', async () => {
    const cases: readonly [number, string, string, string][] = [
      [409, 'vsx_version_exists', 'Extension acme.deploy-hints 1.2.0 is already published.', 'raise the version in package.json'],
      [400, 'vsx_invalid_package', 'The body is no .vsix Quader reads: its archive does not read.', 'package the extension again'],
      [405, 'no_deploy_target', 'payments/vsx-own has no deployment target; publish to a local repository.', 'Upload to a local repository'],
      [413, 'payload_too_large', 'The .vsix is larger than 268435456 bytes.', "The server's message names the limit"],
    ];
    const d = await open();
    await d.choose('deploy-hints-1.2.0.vsix');
    for (const [status, code, detail, says] of cases) {
      d.api.published = new ApiError(status, { code, status, detail }, 'r-1');
      await d.upload();
      const notice = text(d.root.querySelector('quader-error-notice')!);
      expect(notice).toContain(says);
      expect(notice).toContain(detail);
      expect(text(d.root.querySelector('.name')!)).toBe('deploy-hints-1.2.0.vsix');
    }
    await expectAccessible(d.root);
  });
});
