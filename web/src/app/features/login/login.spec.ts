import { provideHttpClient } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { LoginApi } from '../../api/login-api';
import { ApiError } from '../../api/problem';
import { seriousViolations } from '../../testing/axe';
import { FakeLoginApi, provideFakeApis } from '../../api/testing/fakes';
import { BrowserNavigation } from '../../core/browser-navigation';
import { SecurityKeys } from '../../core/security-key';
import { routes } from '../../app.routes';
import { App } from '../../app';

async function open(url: string, setup?: (api: FakeLoginApi) => void) {
  await TestBed.configureTestingModule({
    imports: [App],
    providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), ...provideFakeApis()],
  }).compileComponents();
  setup?.(TestBed.inject(LoginApi) as FakeLoginApi);
  const assign = vi.spyOn(TestBed.inject(BrowserNavigation), 'assign').mockImplementation(() => undefined);
  const fixture = TestBed.createComponent(App);
  await TestBed.inject(Router).navigateByUrl(url);
  await fixture.whenStable();
  await fixture.whenStable();
  return { root: fixture.nativeElement as HTMLElement, assign, fixture };
}

describe('Sign-in screen', () => {
  it('R-UI-004 renders one button per provider from login-options and no password form', async () => {
    const { root } = await open('/login', (api) => {
      api.optionsResult = {
        ...api.optionsResult,
        providers: [
          { id: 'corp', displayName: 'Corporate SSO', startUrl: '/auth/oidc/corp/start', available: true },
          { id: 'ext', displayName: 'Partner', startUrl: '/auth/oidc/ext/start', available: false },
        ],
      };
    });
    const buttons = [...root.querySelectorAll('main button')];
    expect(buttons.map((b) => b.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
      'Sign in with Corporate SSO',
      'Sign in with Partner',
    ]);
    expect((buttons[1] as HTMLButtonElement).disabled).toBe(true);
    expect(root.querySelector('input[type="password"]')).toBeNull();
  });

  /** The `<base href>` the build writes: `/ui/en/` per locale, `/ui/` on the development server. */
  function withBase(href: string): () => void {
    const base = document.createElement('base');
    base.href = href;
    document.head.prepend(base);
    return () => base.remove();
  }

  it('R-UI-004 a click navigates to the provider start URL with return_to under the base href of the build, /ui/{locale}/', async () => {
    const done = withBase('/ui/en/');
    try {
      const { root, assign } = await open('/login?returnTo=%2Fadmin%2Fusers');
      (root.querySelector('main button') as HTMLButtonElement).click();
      expect(assign).toHaveBeenCalledTimes(1);
      const target = new URL(assign.mock.calls[0]?.[0] ?? '', 'https://quader.test');
      expect(target.pathname).toBe('/auth/oidc/corp/start');
      expect(target.searchParams.get('return_to')).toBe('/ui/en/admin/users');
    } finally {
      done();
    }
  });

  it('R-UI-217 the redirect is the whole screen: the page spinner and where it leads, by the provider\'s name', async () => {
    const { root, fixture } = await open('/login');
    (root.querySelector('main button') as HTMLButtonElement).click();
    fixture.detectChanges();
    const load = root.querySelector('main quader-loading');
    expect(load?.classList).toContain('quader-loading-page');
    expect(load?.textContent?.trim()).toBe('You are being redirected to sign in at Corporate SSO.');
  });

  it('R-UI-004 on the development server, whose base is /ui/, return_to is under /ui/ and not under a locale it does not serve', async () => {
    const done = withBase('/ui/');
    try {
      const { root, assign } = await open('/login?returnTo=%2Fadmin%2Fusers');
      (root.querySelector('main button') as HTMLButtonElement).click();
      const target = new URL(assign.mock.calls[0]?.[0] ?? '', 'https://quader.test');
      expect(target.searchParams.get('return_to')).toBe('/ui/admin/users');
    } finally {
      done();
    }
  });

  it('R-UI-004 the German build keeps return_to under /ui/de/, also with a base written relative to the page', async () => {
    for (const href of ['/ui/de/', 'ui/de/']) {
      TestBed.resetTestingModule();
      const done = withBase(href);
      try {
        // The browser resolves the base against the page (here the test's document at the origin's root).
        expect(new URL(document.baseURI).pathname).toBe('/ui/de/');
        const { root, assign } = await open('/login?returnTo=%2Fadmin%2Fusers');
        (root.querySelector('main button') as HTMLButtonElement).click();
        const target = new URL(assign.mock.calls[0]?.[0] ?? '', 'https://quader.test');
        expect(target.searchParams.get('return_to'), href).toBe('/ui/de/admin/users');
      } finally {
        done();
      }
    }
  });

  it('R-UI-004 a foreign returnTo is replaced by the start page', async () => {
    const done = withBase('/ui/en/');
    try {
      const { root, assign } = await open('/login?returnTo=https%3A%2F%2Fevil.test%2F');
      (root.querySelector('main button') as HTMLButtonElement).click();
      const target = new URL(assign.mock.calls[0]?.[0] ?? '', 'https://quader.test');
      expect(target.searchParams.get('return_to')).toBe('/ui/en/');
    } finally {
      done();
    }
  });

  it('R-UI-004 autoRedirect navigates at once, unless ?auto_sign_in=false waives it and shows the break-glass form', async () => {
    const auto = await open('/login', (api) => (api.optionsResult = { ...api.optionsResult, autoRedirect: 'corp' }));
    expect(auto.assign).toHaveBeenCalledTimes(1);
    TestBed.resetTestingModule();

    const waived = await open('/login?auto_sign_in=false', (api) => (api.optionsResult = { ...api.optionsResult, autoRedirect: 'corp' }));
    expect(waived.assign).not.toHaveBeenCalled();
    expect(waived.root.querySelector('input[type="password"]')).toBeTruthy();
    TestBed.resetTestingModule();

    // Only the value false waives it, as on the sign-in pages this parameter comes from.
    const other = await open('/login?auto_sign_in=true', (api) => (api.optionsResult = { ...api.optionsResult, autoRedirect: 'corp' }));
    expect(other.assign).toHaveBeenCalledTimes(1);
  });

  it('R-UI-004 R-AUTH-009 with the break-glass form the providers follow below "or sign in with", the form first', async () => {
    const { root } = await open('/login?auto_sign_in=false', (api) => (api.optionsResult = { ...api.optionsResult, autoRedirect: 'corp' }));
    const order = [...root.querySelectorAll('form.local, .divider, .providers')].map((e) => e.className.split(' ')[0]);
    expect(order).toEqual(['local', 'divider', 'providers']);
    expect(root.querySelector('.divider')?.textContent?.trim()).toBe('or sign in with');
    expect(root.querySelector('.providers button')?.textContent?.trim()).toBe('Corporate SSO');
    expect(root.querySelector('form.local')?.getAttribute('aria-label')).toBe('Local administrator');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-004 the break-glass form shows when localLogin is true', async () => {
    const { root } = await open('/login', (api) => (api.optionsResult = { ...api.optionsResult, localLogin: true }));
    expect(root.querySelector('form.local')).toBeTruthy();
  });

  it('R-UI-004 purpose=reauth is passed on when the screen was opened for re-authentication', async () => {
    const { root, assign } = await open('/login?returnTo=%2Fprofile%2Ftokens&reauth=1');
    (root.querySelector('main button') as HTMLButtonElement).click();
    const target = new URL(assign.mock.calls[0]?.[0] ?? '', 'https://quader.test');
    expect(target.searchParams.get('purpose')).toBe('reauth');
  });

  it('R-AUTH-011 a re-authentication explains why and offers no way around it', async () => {
    const { root } = await open('/login?returnTo=%2Fprofile%2Ftokens&reauth=1', (api) => {
      api.optionsResult = { ...api.optionsResult, publicContent: true };
    });
    expect(root.querySelector('p[role="status"].reauth')?.textContent).toContain('needs a recent sign-in');
    expect(root.textContent).not.toContain('Continue without signing in');
  });

  it('R-UI-057 with public content on the screen offers to continue without signing in', async () => {
    const { root } = await open('/login?returnTo=%2Fbrowse', (api) => {
      api.optionsResult = { ...api.optionsResult, publicContent: true };
    });
    const link = [...root.querySelectorAll('a')].find((a) => a.textContent?.includes('Continue without signing in'));
    expect(link?.getAttribute('href')).toBe('/browse');
  });

  it('R-UI-004 ?ended=1 says that the session has ended, then leaves the address so a reload does not say it again', async () => {
    const { root } = await open('/login?returnTo=%2Fprojects%2Fweb&ended=1', (api) => {
      api.optionsResult = { ...api.optionsResult, publicContent: true };
    });
    const notice = root.querySelector('main p[role="status"].ended');
    expect(notice?.textContent?.trim()).toBe('Your session has ended. Sign in again to continue where you left off.');
    expect(TestBed.inject(Router).url).toBe('/login?returnTo=%2Fprojects%2Fweb');
    const link = [...root.querySelectorAll('a')].find((a) => a.textContent?.includes('Continue without signing in'));
    expect(link?.getAttribute('href')).toBe('/projects/web');
    expect(root.querySelector('main button')?.textContent?.trim()).toBe('Sign in with Corporate SSO');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-004 the notice is the fixed sentence for the value 1 only, and absent without the parameter', async () => {
    for (const url of ['/login?returnTo=%2Fprojects', '/login?ended=yes', '/login?ended=Your%20account%20was%20deleted']) {
      TestBed.resetTestingModule();
      const { root } = await open(url);
      expect(root.querySelector('main p[role="status"]'), url).toBeNull();
      expect(root.textContent, url).not.toContain('Your session has ended');
      expect(root.textContent, url).not.toContain('account was deleted');
    }
  });

  it('R-UI-004 without public content the screen with the notice offers no way around signing in', async () => {
    const { root } = await open('/login?returnTo=%2Fprojects&ended=1');
    expect(root.querySelector('main p.ended')).toBeTruthy();
    expect(root.textContent).not.toContain('Continue without signing in');
  });

  it('R-UI-004 an ended session waives autoRedirect while there is public content, and only then', async () => {
    const choice = await open('/login?returnTo=%2Fprojects&ended=1', (api) => {
      api.optionsResult = { ...api.optionsResult, autoRedirect: 'corp', publicContent: true };
    });
    expect(choice.assign).not.toHaveBeenCalled();
    expect(choice.root.textContent).toContain('Continue without signing in');
    TestBed.resetTestingModule();

    const noChoice = await open('/login?returnTo=%2Fprojects&ended=1', (api) => {
      api.optionsResult = { ...api.optionsResult, autoRedirect: 'corp', publicContent: false };
    });
    expect(noChoice.assign).toHaveBeenCalledTimes(1);
  });

  it('R-UI-004 a refused break-glass sign-in shows the translated reason and no password stays in the field', async () => {
    const { root, fixture } = await open('/login?auto_sign_in=false', (api) => {
      api.localLogin = async () => {
        throw new ApiError(401, { code: 'invalid_credentials' }, null);
      };
    });
    const form = root.querySelector('form.local') as HTMLFormElement;
    const password = form.querySelector('input[type="password"]') as HTMLInputElement;
    expect(password.getAttribute('autocomplete')).toBe('current-password');
    password.value = 'wrong';
    password.dispatchEvent(new Event('input'));
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r, 0));
    fixture.detectChanges();
    expect(root.querySelector('.local-error')?.textContent).toContain('wrong');
    expect(await seriousViolations(root)).toEqual([]);
  });

  /** The browser's security-key step, answered by the test: an assertion, or the DOMException the browser throws. */
  function fakeKey(answer: () => Promise<unknown>): void {
    const keys = TestBed.inject(SecurityKeys);
    vi.spyOn(keys, 'assert').mockImplementation(answer as SecurityKeys['assert']);
  }
  const assertion = { credentialId: 'Xk3vQ2bN8sWm1pLr7tYc0A', clientDataJSON: 'e30', authenticatorData: 'AAAA', signature: 'MEUC' };

  async function submit(root: HTMLElement, fixture: { whenStable(): Promise<unknown>; detectChanges(): void }): Promise<void> {
    const form = root.querySelector('form.local') as HTMLFormElement;
    const password = form.querySelector('input[type="password"]') as HTMLInputElement;
    password.value = 'correct horse battery staple';
    password.dispatchEvent(new Event('input'));
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r, 0));
    fixture.detectChanges();
  }

  it('R-AUTH-048 with a key declared the sign-in draws a challenge and sends the key\'s assertion beside the password', async () => {
    const { root, fixture } = await open('/login?auto_sign_in=false', (api) => {
      api.optionsResult = { ...api.optionsResult, localLogin: true, localLoginSecurityKey: true };
    });
    fakeKey(async () => assertion);
    expect(root.querySelector('form.local .key-note')?.textContent?.trim()).toBe('The browser then asks for your security key or passkey.');
    await submit(root, fixture);
    const api = TestBed.inject(LoginApi) as FakeLoginApi;
    expect(api.challenges).toBe(1);
    expect(api.localLogins).toEqual([{ username: '', password: 'correct horse battery staple', securityKey: assertion }]);
    expect(TestBed.inject(SecurityKeys).assert).toHaveBeenCalledWith(api.challengeResult);
  });

  it('R-AUTH-048 without a declared key the password alone is sent and no challenge is drawn', async () => {
    const { root, fixture } = await open('/login?auto_sign_in=false', (api) => {
      api.optionsResult = { ...api.optionsResult, localLogin: true };
    });
    expect(root.querySelector('form.local .key-note')).toBeNull();
    await submit(root, fixture);
    const api = TestBed.inject(LoginApi) as FakeLoginApi;
    expect(api.challenges).toBe(0);
    expect(api.localLogins).toEqual([{ username: '', password: 'correct horse battery staple' }]);
  });

  it('R-AUTH-048 R-UI-217 while the browser waits for the key the form says so with the spinner, and Sign in is held', async () => {
    let answer: (a: typeof assertion) => void = () => undefined;
    const { root, fixture } = await open('/login?auto_sign_in=false', (api) => {
      api.optionsResult = { ...api.optionsResult, localLogin: true, localLoginSecurityKey: true };
    });
    fakeKey(() => new Promise((r) => (answer = r)));
    await submit(root, fixture);
    expect(root.querySelector('form.local quader-loading.key-waiting')?.textContent?.trim()).toBe(
      "Waiting for your security key: touch it, or choose a passkey in the browser's window.",
    );
    expect((root.querySelector('form.local button[type="submit"]') as HTMLButtonElement).disabled).toBe(true);
    answer(assertion);
    await fixture.whenStable();
    fixture.detectChanges();
    expect(root.querySelector('form.local quader-loading.key-waiting')).toBeNull();
  });

  it('R-AUTH-048 R-UI-216 a failed key step shows its sentence and the browser\'s error by name and message, and sends nothing', async () => {
    const { root, fixture } = await open('/login?auto_sign_in=false', (api) => {
      api.optionsResult = { ...api.optionsResult, localLogin: true, localLoginSecurityKey: true };
    });
    fakeKey(async () => {
      throw new DOMException('The operation either timed out or was not allowed.', 'NotAllowedError');
    });
    await submit(root, fixture);
    const notice = root.querySelector('form.local quader-key-failure');
    expect(notice?.querySelector('[role="alert"]')?.textContent).toContain('it was cancelled, it timed out, or the key is not declared');
    const facts = [...(notice?.querySelectorAll('dt, dd') ?? [])].map((e) => e.textContent?.trim());
    expect(facts.slice(0, 4)).toEqual(['Browser error', 'NotAllowedError', "Browser's message", 'The operation either timed out or was not allowed.']);
    expect((TestBed.inject(LoginApi) as FakeLoginApi).localLogins).toEqual([]);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-AUTH-048 a refusal after a key names the key as well as the password, as the answer does not say which failed', async () => {
    const { root, fixture } = await open('/login?auto_sign_in=false', (api) => {
      api.optionsResult = { ...api.optionsResult, localLogin: true, localLoginSecurityKey: true };
      api.localLogin = async () => {
        throw new ApiError(401, { code: 'invalid_credentials' }, 'req-1');
      };
    });
    fakeKey(async () => assertion);
    await submit(root, fixture);
    const notice = root.querySelector('form.local quader-error-notice');
    expect(notice?.querySelector('[role="alert"]')?.textContent?.trim()).toBe('The user name, the password or the security key was not accepted.');
    expect(notice?.textContent).toContain('invalid_credentials');
  });

  it('R-AUTH-048 the local form links to the registration of a security key', async () => {
    const { root } = await open('/login?auto_sign_in=false');
    const link = [...root.querySelectorAll('form.local a')].find((a) => a.textContent?.trim() === 'Register a security key');
    expect(link?.getAttribute('href')).toBe('/login/security-key');
  });
});
