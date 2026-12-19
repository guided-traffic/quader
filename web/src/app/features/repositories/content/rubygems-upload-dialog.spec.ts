import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { ApiError } from '../../../api/problem';
import { RubygemsApi } from '../../../api/rubygems-api';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeRubygemsApi } from '../../../api/testing/fakes-rubygems';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { RubygemsUploadData, RubygemsUploadDialog } from './rubygems-upload-dialog';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakeRubygemsApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [RubygemsUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'payments/gems-local' } satisfies RubygemsUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(RubygemsApi) as FakeRubygemsApi;
  setup?.(api);
  const fixture = TestBed.createComponent(RubygemsUploadDialog);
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

describe('Upload gem of a RubyGems repository (R-GEMS-011)', () => {
  it('R-GEMS-011 sends the chosen .gem and links the version it published, with the platform of a native build', async () => {
    const d = await open((api) => (api.published = { name: 'nokogiri', version: '1.18.3', platform: 'x86_64-linux-gnu' }));
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.choose('nokogiri-1.18.3-x86_64-linux-gnu.gem');
    await d.upload();
    expect(d.api.calls).toEqual([{ ref: 'payments/gems-local', gem: 'nokogiri-1.18.3-x86_64-linux-gnu.gem' }]);
    expect(text(d.root.querySelector('[data-testid="rubygems-upload-outcome"]')!)).toBe('The gem is published: nokogiri 1.18.3 (x86_64-linux-gnu)');
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(link.getAttribute('href')).toBe('/projects/payments/packages/rubygems/nokogiri@1.18.3');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    await expectAccessible(d.root);
  });

  it('R-UI-216 a refused upload keeps the .gem and says why', async () => {
    const refusal = new ApiError(409, { code: 'rubygems_version_exists', status: 409, detail: 'acme-billing 2.4.0 is published.' }, 'r-1');
    const d = await open((api) => (api.published = refusal));
    await d.choose('acme-billing-2.4.0.gem');
    await d.upload();
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('acme-billing 2.4.0 is published');
    expect(text(d.root.querySelector('.name')!)).toBe('acme-billing-2.4.0.gem');
    await expectAccessible(d.root);
  });
});
