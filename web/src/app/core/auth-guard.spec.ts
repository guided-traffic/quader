import { provideHttpClient } from '@angular/common/http';
import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { App } from '../app';
import { routes } from '../app.routes';
import { LoginApi } from '../api/login-api';
import { ApiError } from '../api/problem';
import { SessionApi } from '../api/session-api';
import { FakeLoginApi, FakeSessionApi, provideFakeApis } from '../api/testing/fakes';
import { BrowserNavigation } from './browser-navigation';
import { Layout } from './layout';
import { SessionStore } from './session-store';
import { BrowserStorage } from './storage';
import { settle, waitUntil } from '../testing/screen';
import { QuaderDialog } from '../shared/ui/dialog';

/** A dialog of the screen that shows data of the session. */
@Component({ selector: 'quader-spec-dialog', template: '<p>The members of web.</p>' })
class ScreenDialog {}

/**
 * The browser of these specs holds the cookie of a session that has ended. The server answers it with `401 session_expired`,
 * and `whoami` clears it with that answer (Q-AUTH-410): the first `whoami` is `session_expired`, every later one carries no
 * cookie and is `unauthenticated`.
 */
function endedCookie(api: FakeSessionApi): void {
  let cleared = false;
  vi.spyOn(api, 'whoami').mockImplementation(async () => {
    const code = cleared ? 'unauthenticated' : 'session_expired';
    cleared = true;
    throw new ApiError(401, { code }, null);
  });
}

async function render(url: string, publicContent: boolean, session: (api: FakeSessionApi) => void) {
  new BrowserStorage().clear('local');
  await TestBed.configureTestingModule({
    imports: [App],
    providers: [
      provideRouter(routes, withComponentInputBinding()),
      provideHttpClient(),
      ...provideFakeApis(),
      { provide: Layout, useValue: { pinned: signal(true) } },
    ],
  }).compileComponents();
  const login = TestBed.inject(LoginApi) as FakeLoginApi;
  login.optionsResult = { ...login.optionsResult, publicContent };
  session(TestBed.inject(SessionApi) as FakeSessionApi);
  vi.spyOn(TestBed.inject(BrowserNavigation), 'assign').mockImplementation(() => undefined);
  const fixture = TestBed.createComponent(App);
  await TestBed.inject(Router).navigateByUrl(url);
  await settle(fixture);
  return { fixture, root: fixture.nativeElement as HTMLElement, router: TestBed.inject(Router) };
}

describe('authGuard and an ended session (R-UI-004)', () => {
  it('R-UI-004 an ended session lands on the sign-in screen with the notice, also while there is public content', async () => {
    const { root, router } = await render('/projects/web/repositories', true, endedCookie);
    expect(router.url).toBe('/login?returnTo=%2Fprojects%2Fweb%2Frepositories');
    expect(root.querySelector('main h1')?.textContent?.trim()).toBe('Sign in');
    expect(root.querySelector('main p.ended')?.textContent).toContain('Your session has ended.');
    expect(root.querySelector('header.topbar')).toBeNull();
    expect(TestBed.inject(SessionStore).state()).toBe('ended');
  });

  it('R-UI-057 "Continue without signing in" then leads into a working visitor session', async () => {
    const { fixture, root, router } = await render('/projects/web/repositories', true, endedCookie);
    const link = [...root.querySelectorAll<HTMLAnchorElement>('main a')].find((a) => a.textContent?.includes('Continue without signing in'));
    expect(link).toBeTruthy();
    link?.click();
    await settle(fixture);
    expect(router.url).toBe('/projects/web/repositories');
    expect(TestBed.inject(SessionStore).state()).toBe('anonymous');
    expect(root.querySelector('header.topbar')?.textContent).toContain('Sign in');
    expect(root.textContent).not.toContain('Your session has ended');
  });

  it('R-UI-004 without public content an ended session lands on the sign-in screen with the notice too', async () => {
    const { root, router } = await render('/admin/users', false, endedCookie);
    expect(router.url).toBe('/login?returnTo=%2Fadmin%2Fusers');
    expect(root.querySelector('main p.ended')).toBeTruthy();
    expect(root.textContent).not.toContain('Continue without signing in');
  });

  it('R-UI-057 a browser without a session cookie still runs as a visitor while there is public content, without the notice', async () => {
    const { root, router } = await render('/projects/web/repositories', true, (api) => {
      api.whoamiResult = new ApiError(401, { code: 'unauthenticated' }, null);
    });
    expect(router.url).toBe('/projects/web/repositories');
    expect(TestBed.inject(SessionStore).state()).toBe('anonymous');
    expect(root.textContent).not.toContain('Your session has ended');
  });

  it('R-UI-004 after the dialog of a session that ended during use, "Continue without signing in" is a visitor at once, not the sign-in screen again', async () => {
    const { fixture, root, router } = await render('/projects/web/repositories', true, () => undefined);
    const store = TestBed.inject(SessionStore);
    expect(store.state()).toBe('authenticated');
    endedCookie(TestBed.inject(SessionApi) as FakeSessionApi);
    store.markEnded();
    // The dialog loads when a session first needs it (a dynamic import, not the first page's chunk).
    const signInAgain = (): HTMLButtonElement | undefined =>
      [...document.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Sign in again');
    await waitUntil(fixture, () => signInAgain() !== undefined, 'the dialog of the ended session');
    // The dialog's "Sign in again" opens the sign-in screen without the notice: the dialog has said it.
    const signIn = signInAgain();
    expect(signIn).toBeTruthy();
    signIn?.click();
    await settle(fixture);
    expect(router.url).toBe('/login?returnTo=%2Fprojects%2Fweb%2Frepositories');
    expect(root.querySelector('main p.ended')).toBeNull();
    const link = [...root.querySelectorAll<HTMLAnchorElement>('main a')].find((a) => a.textContent?.includes('Continue without signing in'));
    link?.click();
    await settle(fixture);
    expect(router.url).toBe('/projects/web/repositories');
    expect(store.state()).toBe('anonymous');
  });

  it('R-UI-004 a session that ends during use leaves an empty page behind the dialog, and, without public content, one calm line, focused, after "Not now"', async () => {
    const { fixture, root, router } = await render('/projects/web/repositories', false, () => undefined);
    expect(root.querySelector('main router-outlet')).toBeTruthy();
    expect(root.querySelector('main quader-signed-out')).toBeNull();
    TestBed.inject(QuaderDialog).open(ScreenDialog);
    await settle(fixture);
    expect(document.querySelector('quader-spec-dialog')).toBeTruthy();
    endedCookie(TestBed.inject(SessionApi) as FakeSessionApi);
    TestBed.inject(SessionStore).markEnded();
    const button = (scope: ParentNode, text: string): HTMLButtonElement | undefined =>
      [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === text);
    await waitUntil(fixture, () => button(document, 'Not now') !== undefined, 'the dialog of the ended session');
    // Behind the dialog the screen is gone with its data, and nothing stands in its place: neither a technical failure nor the calm
    // line, which would say what the dialog says (the owner, 2026-12-02).
    const calm = (): HTMLElement | null => root.querySelector('main quader-signed-out');
    expect(calm()).toBeNull();
    expect(root.querySelector('main [data-testid="error-notice"]')).toBeNull();
    expect(root.querySelector('main router-outlet')).toBeNull();
    // The screen's dialog closed with the screen; the session's dialog is the one left.
    expect(document.querySelector('quader-spec-dialog')).toBeNull();
    expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1);
    button(document, 'Not now')!.click();
    await settle(fixture);
    expect(document.querySelector('quader-session-dialog')).toBeNull();
    expect(calm()?.textContent).toContain('You are signed out.');
    // What had the focus went with the screen: it is on the line's Sign in again.
    expect(document.activeElement).toBe(button(calm()!, 'Sign in again'));
    // Its "Sign in again" is the dialog's: the sign-in screen, and from there back to this address.
    button(calm()!, 'Sign in again')!.click();
    await settle(fixture);
    expect(router.url).toBe('/login?returnTo=%2Fprojects%2Fweb%2Frepositories');
    expect(calm()).toBeNull();
    expect(root.querySelector('main h1')?.textContent).toContain('Sign in');
  });
  it('R-UI-004 with public content the dialog of a session that ended during use continues without signing in, on the same screen as a visitor', async () => {
    const { fixture, root, router } = await render('/projects/web/repositories', true, () => undefined);
    endedCookie(TestBed.inject(SessionApi) as FakeSessionApi);
    TestBed.inject(SessionStore).markEnded();
    const button = (text: string): HTMLButtonElement | undefined =>
      [...document.querySelectorAll<HTMLButtonElement>('quader-session-dialog button')].find((b) => b.textContent?.trim() === text);
    await waitUntil(fixture, () => button('Continue without signing in') !== undefined, 'the dialog of the ended session');
    expect(button('Not now')).toBeUndefined();
    expect(root.querySelector('main quader-signed-out')).toBeNull();
    expect(root.querySelector('main router-outlet')).toBeNull();
    button('Continue without signing in')!.click();
    await settle(fixture);
    expect(document.querySelector('quader-session-dialog')).toBeNull();
    expect(TestBed.inject(SessionStore).state()).toBe('anonymous');
    expect(router.url).toBe('/projects/web/repositories');
    expect(root.querySelector('main router-outlet')).toBeTruthy();
    expect(root.querySelector('main quader-signed-out')).toBeNull();
    expect(root.querySelector('header.topbar')?.textContent).toContain('Sign in');
    // What had the focus went with the screen: it is on the main region.
    expect(document.activeElement).toBe(root.querySelector('main'));
  });

  it('R-UI-004 with public content a screen only a signed-in caller has gives way to the start page of the visitor', async () => {
    const { fixture, router } = await render('/admin/users', true, () => undefined);
    endedCookie(TestBed.inject(SessionApi) as FakeSessionApi);
    TestBed.inject(SessionStore).markEnded();
    const button = (): HTMLButtonElement | undefined =>
      [...document.querySelectorAll<HTMLButtonElement>('quader-session-dialog button')].find(
        (b) => b.textContent?.trim() === 'Continue without signing in',
      );
    await waitUntil(fixture, () => button() !== undefined, 'the dialog of the ended session');
    button()!.click();
    await settle(fixture);
    expect(TestBed.inject(SessionStore).state()).toBe('anonymous');
    expect(router.url).toBe('/projects');
  });
});

describe('signedInGuard and a visitor (R-UI-004)', () => {
  const visitor = (api: FakeSessionApi): void => {
    api.whoamiResult = new ApiError(401, { code: 'unauthenticated' }, null);
  };

  it("R-UI-004 with public content a visitor who opens npm's approval page signs in first and returns to it", async () => {
    const { router } = await render('/cli-login/pub-npm-1', true, visitor);
    expect(router.url).toBe('/login?returnTo=%2Fcli-login%2Fpub-npm-1');
  });

  it('R-UI-004 the device page keeps its code through the sign-in', async () => {
    const { router } = await render('/device?code=WDJB-MJHT', true, visitor);
    expect(router.url).toBe('/login?returnTo=%2Fdevice%3Fcode%3DWDJB-MJHT');
  });

  it('R-UI-004 a signed-in person opens the approval page', async () => {
    const { root, router } = await render('/cli-login/pub-npm-1', true, () => undefined);
    expect(router.url).toBe('/cli-login/pub-npm-1');
    expect(root.querySelector('main h1')?.textContent?.trim()).toBe('Approve npm login');
  });
});
