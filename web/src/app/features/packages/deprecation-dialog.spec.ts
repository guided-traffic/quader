import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { PackagesApi } from '../../api/packages-api';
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
