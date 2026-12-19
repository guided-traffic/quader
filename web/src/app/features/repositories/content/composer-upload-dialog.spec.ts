import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { ComposerApi } from '../../../api/composer-api';
import { ApiError } from '../../../api/problem';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeComposerApi } from '../../../api/testing/fakes-composer';
import { zipOf } from '../../../api/testing/zip';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { ComposerUploadData, ComposerUploadDialog } from './composer-upload-dialog';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakeComposerApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [ComposerUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'platform/php-local' } satisfies ComposerUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(ComposerApi) as FakeComposerApi;
  setup?.(api);
  const fixture = TestBed.createComponent(ComposerUploadDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const choose = async (doc: Record<string, unknown>): Promise<void> => {
    const zip = await zipOf([{ name: 'composer.json', text: JSON.stringify(doc) }]);
    const input = root.querySelector<HTMLInputElement>('input[type="file"]')!;
    Object.defineProperty(input, 'files', { value: [new File([zip], 'acme-billing-1.3.0.zip')], configurable: true });
    input.dispatchEvent(new Event('change'));
    // The archive's composer.json is read as the browser reads a file: a few turns of the event loop.
    for (let i = 0; i < 5; i++) await settle(fixture);
  };
  const upload = buttonOf.bind(null, root, 'Upload');
  return { fixture, root, api, close, choose, upload };
}

function buttonOf(root: ParentNode, label: string): HTMLButtonElement {
  const b = [...root.querySelectorAll<HTMLButtonElement>('button')].find((x) => text(x) === label);
  if (!b) throw new Error(`no button ${label}`);
  return b;
}

describe('Upload package of a Composer repository (R-COMPOSER-025)', () => {
  it('R-COMPOSER-025 an archive whose composer.json names its version is sent at that path, and the version page is linked', async () => {
    const d = await open();
    expect(d.upload().disabled).toBe(true);
    await d.choose({ name: 'acme/billing', version: '1.3.0' });
    expect(text(d.root.querySelector('[data-testid="composer-upload-package"] .target')!)).toBe('acme/billing 1.3.0');
    expect(d.root.querySelector('input[name="version"]')).toBeNull();
    d.upload().click();
    await settle(d.fixture);
    expect(d.api.calls).toEqual([{ ref: 'platform/php-local', zip: expect.any(Number), target: { name: 'acme/billing', version: '1.3.0' } }]);
    expect(text(d.root.querySelector('[data-testid="composer-upload-outcome"]')!)).toBe('The version is uploaded: acme/billing 1.3.0');
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(link.getAttribute('href')).toBe('/projects/platform/packages/composer/acme/billing@1.3.0');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    await expectAccessible(d.root);
  });

  it('R-COMPOSER-025 an archive whose composer.json names no version asks for it before it is sent', async () => {
    const d = await open();
    await d.choose({ name: 'acme/billing' });
    const field = d.root.querySelector<HTMLInputElement>('input[name="version"]')!;
    expect(field).not.toBeNull();
    expect(d.upload().disabled).toBe(true);
    field.value = 'v1.3.0';
    field.dispatchEvent(new Event('input'));
    await settle(d.fixture);
    expect(d.upload().disabled).toBe(false);
    d.upload().click();
    await settle(d.fixture);
    expect(d.api.calls[0]?.target).toEqual({ name: 'acme/billing', version: 'v1.3.0' });
    await expectAccessible(d.root);
  });

  it('R-UI-216 a refused upload keeps the archive and says why', async () => {
    const refusal = new ApiError(409, { code: 'composer_version_exists', status: 409, detail: 'acme/billing 1.3.0 is uploaded with another archive.' }, 'r-1');
    const d = await open((api) => (api.published = refusal));
    await d.choose({ name: 'acme/billing', version: '1.3.0' });
    d.upload().click();
    await settle(d.fixture);
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('acme/billing 1.3.0 is uploaded with another archive');
    expect(text(d.root.querySelector('.name')!)).toBe('acme-billing-1.3.0.zip');
    await expectAccessible(d.root);
  });
});
