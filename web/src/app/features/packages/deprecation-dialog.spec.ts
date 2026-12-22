import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { PackagesApi } from '../../api/packages-api';
import { ApiError } from '../../api/problem';
import { provideFakeApis } from '../../api/testing/fakes';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { DIALOG_DATA, DialogRef } from '../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../testing/screen';
import { DeprecationDialog, DeprecationDialogData } from './deprecation-dialog';

describe('Deprecate a Helm chart version (R-HELM-012)', () => {
  it('R-HELM-012 the dialog of a Helm chart has no message field and sends the flag alone', async () => {
    const close = vi.fn();
    await TestBed.configureTestingModule({
      imports: [DeprecationDialog],
      providers: [
        provideRouter([{ path: '**', children: [] }]),
        ...provideFakeApis(),
        {
          provide: DIALOG_DATA,
          useValue: { format: 'helm', name: 'gateway', version: '1.3.0', repositories: ['web/charts'], current: null } satisfies DeprecationDialogData,
        },
        { provide: DialogRef, useValue: { close } },
      ],
    }).compileComponents();
    const api = TestBed.inject(PackagesApi) as FakePackagesApi;
    const sent = vi.spyOn(api, 'setDeprecation');
    const fixture = TestBed.createComponent(DeprecationDialog);
    await settle(fixture);
    const root = fixture.nativeElement as HTMLElement;
    expect(text(root)).toContain("The repository's index marks the version deprecated");
    expect(root.querySelector('textarea')).toBeNull();
    const confirm = [...root.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Deprecate')!;
    expect(confirm.disabled).toBe(false);
    confirm.click();
    await settle(fixture);
    expect(sent).toHaveBeenCalledWith('web/charts', 'gateway', { version: '1.3.0' });
    expect(close).toHaveBeenCalled();
    await expectAccessible(root);
  });
});

describe('A refused member of the deprecation (R-UI-044)', () => {
  it('R-API-085 R-UI-044 the replacement the server refuses is said at its field; a member without a field stays in the notice', async () => {
    await TestBed.configureTestingModule({
      imports: [DeprecationDialog],
      providers: [
        provideRouter([{ path: '**', children: [] }]),
        ...provideFakeApis(),
        {
          provide: DIALOG_DATA,
          useValue: { format: 'composer', name: 'acme/billing', version: '1.3.0', repositories: ['web/php'], current: null } satisfies DeprecationDialogData,
        },
        { provide: DialogRef, useValue: { close: vi.fn() } },
      ],
    }).compileComponents();
    const api = TestBed.inject(PackagesApi) as FakePackagesApi;
    const fixture = TestBed.createComponent(DeprecationDialog);
    await settle(fixture);
    const root = fixture.nativeElement as HTMLElement;
    const refuse = async (pointer: string, reason: 'itself' | 'not_for_kind'): Promise<void> => {
      api.deprecationFailure = new ApiError(422, { code: 'validation_failed', errors: [{ pointer, code: 'invalid_value', reason, detail: 'x' }] }, 'req-1');
      [...root.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].at(-1)!.click();
      await settle(fixture);
    };
    await refuse('/alternatePackage/name', 'itself');
    expect(text(root.querySelector('quader-text-field .field-error')!)).toContain('Choose another one: this is the one you are changing.');
    expect(root.querySelector('quader-error-notice')).toBeNull();
    await refuse('/message', 'not_for_kind');
    expect(root.querySelector('quader-text-field .field-error')).toBeNull();
    expect(root.querySelector('quader-error-notice')).not.toBeNull();
  });
});

/** The two formats that mark a package as a whole with its replacement, each in its own words. */
const REPLACED = [
  { id: 'R-COMPOSER-025', format: 'composer', name: 'acme/billing', by: 'acme/invoicing', title: 'Abandon acme/billing', act: 'Mark as abandoned' },
  { id: 'R-PUB-026', format: 'pub', name: 'acme_billing', by: 'acme_invoicing', title: 'Discontinue acme_billing', act: 'Mark as discontinued' },
];

describe('Mark a Composer package as abandoned, a pub package as discontinued (R-COMPOSER-012, R-PUB-012)', () => {
  it.each(REPLACED)('$id the dialog of $format marks the package, not the version, with the package to use instead and no message', async (c) => {
    TestBed.resetTestingModule();
    const close = vi.fn();
    await TestBed.configureTestingModule({
      imports: [DeprecationDialog],
      providers: [
        provideRouter([{ path: '**', children: [] }]),
        ...provideFakeApis(),
        {
          provide: DIALOG_DATA,
          useValue: { format: c.format, name: c.name, version: '1.3.0', repositories: ['web/php'], current: null } satisfies DeprecationDialogData,
        },
        { provide: DialogRef, useValue: { close } },
      ],
    }).compileComponents();
    const api = TestBed.inject(PackagesApi) as FakePackagesApi;
    const sent = vi.spyOn(api, 'setDeprecation');
    const fixture = TestBed.createComponent(DeprecationDialog);
    await settle(fixture);
    const root = fixture.nativeElement as HTMLElement;
    expect(text(root.querySelector('h2')!)).toBe(c.title);
    expect(root.querySelector('textarea')).toBeNull();
    const field = root.querySelector<HTMLInputElement>('input[name="alternate"]')!;
    field.value = c.by;
    field.dispatchEvent(new Event('input'));
    await settle(fixture);
    [...root.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === c.act)!.click();
    await settle(fixture);
    expect(sent).toHaveBeenCalledWith('web/php', c.name, { alternatePackage: { name: c.by } });
    expect(close).toHaveBeenCalled();
    await expectAccessible(root);
  });
});
