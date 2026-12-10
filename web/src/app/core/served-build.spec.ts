import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withNavigationErrorHandler } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { BrowserNavigation } from './browser-navigation';
import { loadGoneScreen } from './gone-script';
import { conventionsInterceptor } from './http/interceptors';
import { BUILD_HEADER, withServedBuild } from './served-build';

@Component({ template: 'screen' })
class Screen {}

const OWN = '0123456789abcdef';

interface Window {
  readonly router: Router;
  readonly assigned: string[];
  /** One answer of the management API that names `build`, through the app's interceptor. */
  answer(build: string | null, status?: number): void;
}

/** A window whose document names `own` as its build (none for null), with the app's guard and handler of a failed navigation. */
function windowOf(own: string | null): Window {
  document.head.querySelectorAll('meta[name="quader-build"]').forEach((m) => m.remove());
  if (own !== null) {
    const meta = document.createElement('meta');
    meta.name = 'quader-build';
    meta.content = own;
    document.head.append(meta);
  }
  const assigned: string[] = [];
  TestBed.configureTestingModule({
    providers: [
      provideRouter(
        withServedBuild([
          { path: 'login', component: Screen },
          {
            path: '',
            children: [
              { path: 'projects', component: Screen },
              { path: 'repositories', component: Screen },
            ],
          },
        ]),
        withNavigationErrorHandler(loadGoneScreen),
      ),
      provideHttpClient(withInterceptors([conventionsInterceptor])),
      provideHttpClientTesting(),
      { provide: BrowserNavigation, useValue: { assign: (url: string) => assigned.push(url) } },
    ],
  });
  const http = TestBed.inject(HttpClient);
  const backend = TestBed.inject(HttpTestingController);
  return {
    router: TestBed.inject(Router),
    assigned,
    answer: (build, status = 200) => {
      void firstValueFrom(http.get('/api/v1/auth/whoami')).catch(() => undefined);
      const headers: Record<string, string> = build === null ? {} : { [BUILD_HEADER]: build };
      backend.expectOne('/api/v1/auth/whoami').flush(status === 200 ? {} : null, { status, statusText: 'x', headers });
    },
  };
}

describe('R-UI-213: an open window takes a new build at its next navigation', () => {
  afterEach(() => document.head.querySelectorAll('meta[name="quader-build"]').forEach((m) => m.remove()));

  it('loads the next screen from the server once an answer names another build, with its query and fragment', async () => {
    const w = windowOf(OWN);
    await w.router.navigateByUrl('/projects');
    w.answer('fedcba9876543210');
    await w.router.navigateByUrl('/repositories?tab=tags#row-3').catch(() => undefined);
    expect(w.assigned).toEqual(['/repositories?tab=tags#row-3']);
    expect(w.router.url).toBe('/projects');
  });

  it('navigates in the window while the answers name its own build', async () => {
    const w = windowOf(OWN);
    await w.router.navigateByUrl('/projects');
    w.answer(OWN);
    await w.router.navigateByUrl('/repositories');
    await w.router.navigateByUrl('/login');
    expect(w.assigned).toEqual([]);
    expect(w.router.url).toBe('/login');
  });

  it('takes the build from a refusal too, and follows the last answer during a rollout', async () => {
    const w = windowOf(OWN);
    await w.router.navigateByUrl('/projects');
    w.answer('fedcba9876543210');
    w.answer(OWN);
    await w.router.navigateByUrl('/repositories');
    expect(w.assigned).toEqual([]);
    w.answer('fedcba9876543210', 403);
    await w.router.navigateByUrl('/login').catch(() => undefined);
    expect(w.assigned).toEqual(['/login']);
  });

  it('never reloads without a navigation, nor for a change of the query alone', async () => {
    const w = windowOf(OWN);
    await w.router.navigateByUrl('/projects?q=a');
    // Whatever the answer starts runs out on the test's clock: no reload waits for a time, however long.
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] });
    try {
      w.answer('fedcba9876543210');
      await vi.runAllTimersAsync();
    } finally {
      vi.useRealTimers();
    }
    expect(w.assigned).toEqual([]);
    await w.router.navigateByUrl('/projects?q=ab#top');
    expect(w.assigned).toEqual([]);
    expect(w.router.url).toBe('/projects?q=ab#top');
  });

  it('compares nothing in a window whose page named no build (the dev server), nor at its first navigation', async () => {
    const plain = windowOf(null);
    plain.answer('fedcba9876543210');
    await plain.router.navigateByUrl('/projects');
    await plain.router.navigateByUrl('/repositories');
    expect(plain.assigned).toEqual([]);
    TestBed.resetTestingModule();
    const fresh = windowOf(OWN);
    fresh.answer('fedcba9876543210');
    await fresh.router.navigateByUrl('/projects');
    expect(fresh.assigned).toEqual([]);
    expect(fresh.router.url).toBe('/projects');
  });
});
