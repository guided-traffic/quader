import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { apkFileName } from '../../../api/apk-api';
import { IndexStateApi } from '../../../api/index-state-api';
import { ApiError } from '../../../api/problem';
import { RepositoriesApi } from '../../../api/repositories-api';
import { ApkApi } from '../../../api/apk-api';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeApkApi } from '../../../api/testing/fakes-apk';
import { FakeRepositoriesApi } from '../../../api/testing/fakes-catalog';
import { FakeIndexStateApi } from '../../../api/testing/fakes-index-state';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { ApkUploadData, ApkUploadDialog, apkProblem } from './apk-upload-dialog';

/** Opens the dialog for a local apk repository with two architecture directories, as the repository's page opens it; `empty` holds none. */
async function open(empty = false) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [ApkUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'web/alpine-local' } satisfies ApkUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const repos = TestBed.inject(RepositoriesApi) as FakeRepositoriesApi;
  repos.repositories = [...repos.repositories, { key: 'alpine-local', project: 'web', class: 'local', format: 'apk' } as never];
  const unit = (u: string, at: string) => ({ unit: u, changeSeq: 1, publishedSeq: 1, generation: 1, publishedAt: at, state: 'current' as const });
  (TestBed.inject(IndexStateApi) as FakeIndexStateApi).index = {
    units: empty ? [] : [unit('v3.25/main/aarch64', '2026-12-01T10:00:00Z'), unit('v3.25/main/x86_64', '2026-12-10T10:00:00Z')],
  };
  const api = TestBed.inject(ApkApi) as FakeApkApi;
  const fixture = TestBed.createComponent(ApkUploadDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const input = (id: string) => root.querySelector<HTMLInputElement>(id)!;
  const button = (label: string) => [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => text(b) === label)!;
  const choose = async (name: string) => {
    const chooser = root.querySelector<HTMLInputElement>('input[type="file"]')!;
    Object.defineProperty(chooser, 'files', { value: [new File([new Uint8Array(512)], name)], configurable: true });
    chooser.dispatchEvent(new Event('change'));
    await settle(fixture);
  };
  const type = async (id: string, value: string) => {
    input(id).value = value;
    input(id).dispatchEvent(new Event('input'));
    await settle(fixture);
  };
  return { fixture, root, api, input, button, choose, type };
}

describe('Upload package of an apk repository (R-APK-022)', () => {
  it('R-APK-022 R-APK-013 holds the directory published last, offers the others and uploads the file into directory and architecture', async () => {
    const d = await open();
    expect(d.input('#apk-upload-directory').value).toBe('v3.25/main');
    expect(d.input('#apk-upload-arch').value).toBe('x86_64');
    const arches = [...d.root.querySelectorAll<HTMLOptionElement>('#apk-upload-arches option')].map((o) => o.value);
    expect(arches.slice(0, 2)).toEqual(['x86_64', 'aarch64']);
    expect(arches).toContain('riscv64');
    await d.choose('acme-agent-1.4.3-r0.apk');
    d.button('Upload').click();
    await settle(d.fixture);
    expect(d.api.uploads).toEqual([{ ref: 'web/alpine-local', file: 'acme-agent-1.4.3-r0.apk', directory: 'v3.25/main', arch: 'x86_64' }]);
    expect(text(d.root.querySelector('[data-testid="apk-upload-outcome"]')!)).toContain('acme-agent 1.4.3-r0 in v3.25/main/x86_64');
    expect(d.root.querySelector('a.btn-confirm')?.getAttribute('href')).toBe('/projects/web/packages/apk/acme-agent@1.4.3-r0');
    await expectAccessible(d.root);
  });

  it('R-APK-022 an empty repository starts at x86_64, says where a package without a directory goes, and refuses noarch and a bad name before sending', async () => {
    const d = await open(true);
    expect(d.input('#apk-upload-directory').value).toBe('');
    expect(d.input('#apk-upload-arch').value).toBe('x86_64');
    expect(text(d.root.querySelector('#apk-upload-directory-hint')!)).toContain("repository's top");
    await d.choose('acme-config.apk');
    expect(d.button('Upload').disabled).toBe(true);
    expect(text(d.root)).toContain('<name>-<version>.apk');
    await d.choose('acme-config-2.1.0-r0.apk');
    await d.type('#apk-upload-arch', 'noarch');
    expect(d.button('Upload').disabled).toBe(true);
    expect(text(d.root.querySelector('#apk-upload-arch-hint')!)).toContain('into each one');
    await d.type('#apk-upload-arch', 'x86_64');
    await d.type('#apk-upload-directory', 'v3.25/../main');
    expect(d.button('Upload').disabled).toBe(true);
    await d.type('#apk-upload-directory', 'v3.25/community');
    expect(d.button('Upload').disabled).toBe(false);
    expect(d.api.uploads).toEqual([]);
  });

  it("R-APK-013 a refusal of the publish stands in the dialog and the file stays chosen", async () => {
    const d = await open();
    d.api.published = new ApiError(422, { code: 'apk_arch_mismatch', status: 422, detail: 'The package is built for aarch64; it goes into a directory aarch64, not into x86_64.' }, 'req-1', null);
    await d.choose('acme-agent-1.4.3-r0.apk');
    d.button('Upload').click();
    await settle(d.fixture);
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('built for aarch64');
    expect(text(d.root.querySelector('.file .name')!)).toBe('acme-agent-1.4.3-r0.apk');
  });

  it('R-APK-005 a file name is cut into the name and the version as the server cuts it', () => {
    expect(apkFileName('acme-agent-1.4.2-r0.apk')).toEqual({ name: 'acme-agent', version: '1.4.2-r0' });
    expect(apkFileName('py3-2fa-1.0_rc1-r3.apk')).toEqual({ name: 'py3-2fa', version: '1.0_rc1-r3' });
    expect(apkFileName('464xlat-13.apk')).toEqual({ name: '464xlat', version: '13' });
    expect(apkFileName('hello.apk')).toBeNull();
    expect(apkProblem('a/b/c/d/e/f/g', 'x86_64', null)).toBe('directory');
    expect(apkProblem('', 'x86 64', null)).toBe('arch');
    expect(apkProblem('v3.25/main', 'x86_64', 'hello-1.0-r0.apk')).toBeNull();
  });
});
