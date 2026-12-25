import { TestBed } from '@angular/core/testing';
import { ActivatedRouteSnapshot, RouterStateSnapshot } from '@angular/router';
import { BrowserStorage } from '../core/storage';
import { Confirm } from './confirm-dialog';
import { unsavedChangesGuard } from './unsaved-guard';

describe('unsavedChangesGuard', () => {
  it('R-UI-021 R-UI-042 asks before unsaved changes are left, but not for the recent sign-in whose draft waits', async () => {
    const asked: string[] = [];
    TestBed.configureTestingModule({
      providers: [{ provide: Confirm, useValue: { ask: async (d: { title: string }) => (asked.push(d.title), null) } }],
    });
    const storage = TestBed.inject(BrowserStorage);
    storage.clear('session');
    const state = (url: string) => ({ url }) as RouterStateSnapshot;
    const leave = (from: string, to: string) =>
      TestBed.runInInjectionContext(() => unsavedChangesGuard({ hasUnsavedChanges: () => true }, {} as ActivatedRouteSnapshot, state(from), state(to)));
    const signIn = '/login?returnTo=%2Fadmin%2Fx&reauth=1';

    expect(await leave('/admin/x?tab=1', signIn)).toBe(false);
    storage.set('session', 'quader.draft:/admin/x#anchor', '{}');
    expect(await leave('/admin/x?tab=1', signIn)).toBe(true);
    expect(await leave('/admin/x', '/admin/y')).toBe(false);
    expect(await leave('/admin/xy', signIn)).toBe(false);
    expect(asked).toHaveLength(3);
  });
});
