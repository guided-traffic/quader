import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { CranApi } from '../../../api/cran-api';
import { ApiError } from '../../../api/problem';
import { cranTarGz, description } from '../../../api/testing/cran-files';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeCranApi } from '../../../api/testing/fakes-cran';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { CranUploadData, CranUploadDialog } from './cran-upload-dialog';

/** Opens the dialog for a local CRAN repository, as the repository's page opens it. */
async function open() {
  TestBed.resetTestingModule();
  await TestBed.configureTestingModule({
    imports: [CranUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'web/cran-local' } satisfies CranUploadData },
      { provide: DialogRef, useValue: { close: vi.fn() } },
    ],
  }).compileComponents();
  const api = TestBed.inject(CranApi) as FakeCranApi;
  const fixture = TestBed.createComponent(CranUploadDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const input = (id: string) => root.querySelector<HTMLInputElement>(`#cran-upload-${id}`);
  const button = (label: string) => [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => text(b) === label)!;
  const path = () => text(root.querySelector('[data-testid="cran-upload-path"]')!);
  const choose = async (file: File) => {
    const chooser = root.querySelector<HTMLInputElement>('input[type="file"]')!;
    Object.defineProperty(chooser, 'files', { value: [file], configurable: true });
    chooser.dispatchEvent(new Event('change'));
    // The read of the DESCRIPTION runs on the browser's streams: settle until it answered. The spinner stands only once a change
    // detection ran, and the read can take a second in a loaded suite.
    await settle(fixture);
    for (let i = 0; i < 200 && root.querySelector('quader-loading'); i++) {
      await new Promise((r) => setTimeout(r, 5));
      await settle(fixture);
    }
    await settle(fixture);
  };
  const type = async (id: string, value: string) => {
    input(id)!.value = value;
    input(id)!.dispatchEvent(new Event('input'));
    await settle(fixture);
  };
  return { fixture, root, api, input, button, path, choose, type };
}

describe('Upload R package of a CRAN repository (R-CRAN-013)', () => {
  it('R-CRAN-013 reads a source package, proposes src/contrib and uploads it there', async () => {
    const d = await open();
    await d.choose(await cranTarGz('acmehello_1.0.0.tar.gz', description('acmehello', '1.0.0')));
    expect(text(d.root.querySelector('[data-testid="cran-upload-package"]')!)).toContain('acmehello 1.0.0 · source package');
    expect(d.path()).toContain('src/contrib/acmehello_1.0.0.tar.gz');
    expect(d.input('minor')).toBeNull();
    d.button('Upload').click();
    await settle(d.fixture);
    expect(d.api.uploads).toEqual([{ ref: 'web/cran-local', file: 'acmehello_1.0.0.tar.gz', path: 'src/contrib/acmehello_1.0.0.tar.gz' }]);
    expect(text(d.root.querySelector('[data-testid="cran-upload-outcome"]')!)).toContain('acmehello 1.0.0 at src/contrib/acmehello_1.0.0.tar.gz');
    expect(d.root.querySelector('a.btn-confirm')?.getAttribute('href')).toBe('/projects/web/packages/cran/acmehello@1.0.0');
    await expectAccessible(d.root);
  });

  it('R-CRAN-013 a macOS binary goes below a build of its Built\'s R version, the first R uses, which may be changed', async () => {
    const d = await open();
    const built = 'R 4.6.2; aarch64-apple-darwin20; 2026-12-20 10:11:19 UTC; unix';
    await d.choose(await cranTarGz('acmehello_1.0.0.tgz', description('acmehello', '1.0.0', built)));
    expect(d.input('minor')).toBeNull();
    expect(d.input('build')!.value).toBe('sonoma-arm64');
    expect([...d.root.querySelectorAll<HTMLOptionElement>('#cran-upload-builds option')].map((o) => o.value)).toEqual(['sonoma-arm64', 'big-sur-arm64']);
    expect(d.path()).toContain('bin/macosx/sonoma-arm64/contrib/4.6/acmehello_1.0.0.tgz');
    await d.type('build', 'big-sur-arm64');
    expect(d.path()).toContain('bin/macosx/big-sur-arm64/contrib/4.6/acmehello_1.0.0.tgz');
    await expectAccessible(d.root);
  });

  it('R-CRAN-013 H-4543 an R 4.6 binary the browser does not read asks the R version, the system and the build', async () => {
    const d = await open();
    await d.choose(new File([new Uint8Array(128)], 'acmehello_1.0.0_R_x86_64-pc-linux-gnu.tar.xz'));
    expect(d.input('minor')!.value).toBe('4.6');
    expect(d.input('system')!.value).toBe('linux');
    expect(d.input('build')!.value).toBe('');
    expect(d.button('Upload').disabled).toBe(true);
    await d.type('build', 'noble-x86_64');
    expect(d.path()).toContain('bin/linux/noble-x86_64/contrib/4.6/acmehello_1.0.0_R_x86_64-pc-linux-gnu.tar.xz');
    await d.type('system', 'windows');
    expect(d.button('Upload').disabled).toBe(true);
    expect(d.input('system')!.getAttribute('aria-invalid')).toBe('true');
    await expectAccessible(d.root);
  });

  it('R-CRAN-013 a file that is no package file is refused before it is sent; a refusal of the upload stands', async () => {
    const d = await open();
    await d.choose(new File(['x'], 'notes.txt'));
    expect(d.root.querySelector('[data-testid="cran-upload-not-a-package"]')).not.toBeNull();
    expect(d.button('Upload').disabled).toBe(true);
    await d.choose(await cranTarGz('acmehello_1.0.0.tar.gz', description('acmehello', '1.0.0')));
    d.api.refusal = new ApiError(409, { code: 'cran_version_exists', status: 409, detail: 'acmehello 1.0.0 is already in cran-local with other content; upload a new version.' }, 'req-1', null);
    d.button('Upload').click();
    await settle(d.fixture);
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('upload a new version');
    expect(d.api.uploads.length).toBe(1);
  });
});
