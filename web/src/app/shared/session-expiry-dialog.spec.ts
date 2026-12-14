import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { settle } from '../testing/screen';
import { seriousViolations } from '../testing/axe';
import { SessionExpiryDialog } from './session-expiry-dialog';

describe('Session expiry warning (R-UI-002, WCAG 2.2.1)', () => {
  it('R-UI-002 is a non-modal dialog that takes no focus, says when the session ends and leads to the sign-in', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([{ path: '**', children: [] }])] });
    const fixture = TestBed.createComponent(SessionExpiryDialog);
    fixture.componentRef.setInput('endsAt', new Date('2026-12-14T14:32:00Z'));
    const dismissed = vi.spyOn(fixture.componentInstance.dismissed, 'emit');
    document.body.append(fixture.nativeElement);
    await settle(fixture);
    const root = fixture.nativeElement as HTMLElement;
    const dialog = root.querySelector('[role="dialog"]')!;
    expect(dialog.getAttribute('aria-modal')).toBe('false');
    expect(dialog.textContent).toContain('Your session ends soon');
    expect(dialog.contains(document.activeElement)).toBe(false);
    // The sentence is announced by a region that was there before its text.
    expect(root.querySelector('[role="alert"]')?.textContent).toContain('Your session ends soon');
    expect(await seriousViolations(root)).toEqual([]);

    root.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(dismissed).toHaveBeenCalledTimes(1);
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    [...root.querySelectorAll('button')].find((b) => b.textContent?.includes('Sign in again'))!.click();
    expect(navigate).toHaveBeenCalledWith(['/login'], { queryParams: { returnTo: '/' } });
    fixture.nativeElement.remove();
  });
});
