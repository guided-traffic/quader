import { provideHttpClient } from '@angular/common/http';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { App } from './app';
import { routes } from './app.routes';
import { FakeLegalApi, FakeLoginApi, FakeSessionApi, provideFakeApis } from './api/testing/fakes';
import { LegalApi, LegalPages } from './api/legal-api';
import { LoginApi } from './api/login-api';
import { ApiError } from './api/problem';
import { SessionApi } from './api/session-api';
import { Layout } from './core/layout';
import { BrowserStorage } from './core/storage';
import { seriousViolations } from './testing/axe';

const both: LegalPages = {
  imprint: { html: '<p>Example Operations GmbH<br>Musterstraße 1</p><table><tbody><tr><td>HRB 12345</td></tr></tbody></table>', lang: 'en' },
  privacy: { html: '<p>Wir speichern die Adresse jeder Anfrage 30 Tage.</p>', lang: 'de' },
};

interface Setup {
  readonly legal?: LegalPages;
  readonly signedOut?: boolean;
  readonly publicContent?: boolean;
}

async function render(url: string, s: Setup = {}) {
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
  if (s.legal) (TestBed.inject(LegalApi) as FakeLegalApi).pagesResult = s.legal;
  if (s.signedOut) {
    (TestBed.inject(SessionApi) as FakeSessionApi).whoamiResult = new ApiError(401, { code: 'unauthenticated' }, null);
  }
  if (s.publicContent) (TestBed.inject(LoginApi) as FakeLoginApi).optionsResult.publicContent = true;
  const fixture = TestBed.createComponent(App);
  await TestBed.inject(Router).navigateByUrl(url);
  await fixture.whenStable();
  fixture.detectChanges();
  await fixture.whenStable();
  return { fixture, root: fixture.nativeElement as HTMLElement };
}

const footerLinks = (root: HTMLElement): string[] =>
  [...root.querySelectorAll('main quader-legal-footer nav a')].map((a) => `${a.textContent?.trim()} ${a.getAttribute('href')}`);

describe('Imprint and privacy notice', () => {
  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((e) => e.remove()));

  it('R-UI-226 without any text the bar holds the support note alone, in the shell and on the sign-in screen', async () => {
    const shell = await render('/projects');
    expect(shell.root.querySelector('header.topbar')).toBeTruthy();
    expect(shell.root.querySelector('quader-legal-footer nav')).toBeNull();
    expect(shell.root.querySelectorAll('quader-legal-footer .legal-bar a.support-note')).toHaveLength(1);
    TestBed.resetTestingModule();
    const login = await render('/login', { signedOut: true });
    expect(login.root.querySelector('main h1')?.textContent).toContain('Sign in');
    expect(login.root.querySelector('quader-legal-footer nav')).toBeNull();
    expect(login.root.querySelectorAll('quader-legal-footer .legal-bar a.support-note')).toHaveLength(1);
    expect(await seriousViolations(login.root)).toEqual([]);
  });

  it('R-UI-226 the support note stands left of the legal links and opens the owner company in a new tab, saying so', async () => {
    for (const [url, setup] of [
      ['/projects', { legal: both }],
      ['/logged-out', { legal: both, signedOut: true }],
    ] as const) {
      const { root } = await render(url, setup);
      const line = root.querySelector('quader-legal-footer .legal-bar-line')!;
      expect([...line.children].map((c) => c.tagName + (c.className ? `.${c.className}` : ''))).toEqual(['A.support-note', 'NAV.legal-links']);
      const note = line.querySelector<HTMLAnchorElement>('a.support-note')!;
      expect(note.getAttribute('href')).toBe('https://guided-traffic.com');
      expect(note.getAttribute('target')).toBe('_blank');
      expect(note.getAttribute('rel')).toBe('noopener noreferrer');
      expect(note.textContent?.replace(/\s+/g, ' ').trim()).toBe('Professional support for Quader: guided-traffic.com(opens in a new tab)');
      expect(note.querySelector('.visually-hidden')?.textContent).toBe('(opens in a new tab)');
      expect(await seriousViolations(root)).toEqual([]);
      TestBed.resetTestingModule();
    }
  });

  it('R-UI-226 the footer links both pages at the end of the content panel, after the screen', async () => {
    const { root } = await render('/projects', { legal: both });
    expect(footerLinks(root)).toEqual(['Imprint /legal/imprint', 'Privacy notice /legal/privacy']);
    const main = root.querySelector('main')!;
    expect(main.lastElementChild?.tagName).toBe('QUADER-LEGAL-FOOTER');
    expect(root.querySelector('quader-legal-footer nav')?.getAttribute('aria-label')).toBe('Legal information');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-226 a click on a link opens its text in a drawer from the right; Escape, a click beside it and its button close it', async () => {
    const { fixture, root } = await render('/projects', { legal: both });
    // The drawer closes after its motion, which a test's DOM does not run: one task more than the fixture's settling.
    const settle = async () => {
      fixture.detectChanges();
      await fixture.whenStable();
      await new Promise((r) => setTimeout(r));
      fixture.detectChanges();
    };
    const drawer = () => document.querySelector<HTMLElement>('.quader-drawer [role="dialog"]');
    const link = (name: string) => [...root.querySelectorAll<HTMLAnchorElement>('quader-legal-footer a')].find((a) => a.textContent?.trim() === name)!;
    expect(root.querySelector('quader-legal-footer .legal-bar nav')).toBeTruthy();
    expect(link('Imprint').getAttribute('aria-haspopup')).toBe('dialog');

    // A click that asks for a new tab keeps the browser's way to the page's address. The page lets it pass; then the test stops it,
    // since jsdom would load the address in this document (it opens no tab).
    const newTab = new MouseEvent('click', { bubbles: true, cancelable: true, ctrlKey: true });
    let preventedByPage: boolean | undefined;
    window.addEventListener('click', (e) => ((preventedByPage = e.defaultPrevented), e.preventDefault()), { once: true });
    link('Imprint').dispatchEvent(newTab);
    await settle();
    expect(preventedByPage).toBe(false);
    expect(drawer()).toBeNull();

    link('Imprint').focus();
    link('Imprint').click();
    await settle();
    const dialog = drawer()!;
    expect(dialog.getAttribute('aria-modal')).toBe('true');
    expect(document.getElementById(dialog.getAttribute('aria-labelledby')!)?.textContent?.trim()).toBe('Imprint');
    expect(document.activeElement?.classList.contains('drawer-title')).toBe(true);
    expect(dialog.querySelector('.legal-drawer-body .readme')?.innerHTML).toContain('Musterstraße 1');
    expect(TestBed.inject(Router).url).toBe('/projects');
    expect(await seriousViolations(dialog)).toEqual([]);
    dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle();
    expect(drawer()).toBeNull();
    expect(document.activeElement).toBe(link('Imprint'));

    // The privacy notice in the other language says so in the drawer too; a click beside the drawer closes it.
    link('Privacy notice').click();
    await settle();
    expect(document.getElementById(drawer()!.getAttribute('aria-labelledby')!)?.textContent?.trim()).toBe('Privacy notice');
    expect(drawer()!.querySelector('.legal-language')?.textContent).toContain('available in German only');
    document.querySelector<HTMLElement>('.quader-drawer-backdrop')!.click();
    await settle();
    expect(drawer()).toBeNull();

    link('Imprint').click();
    await settle();
    drawer()!.querySelector<HTMLButtonElement>('button.drawer-close')!.click();
    await settle();
    expect(drawer()).toBeNull();
  });

  it('R-UI-226 a page without a text in any language has no link', async () => {
    const { root } = await render('/projects', { legal: { imprint: null, privacy: both.privacy } });
    expect(footerLinks(root)).toEqual(['Privacy notice /legal/privacy']);
  });

  it('R-UI-226 the bare screens end with the footer: sign-in and signed out', async () => {
    for (const url of ['/login', '/logged-out']) {
      const { root } = await render(url, { legal: both, signedOut: true });
      expect(root.querySelector('header.topbar')).toBeNull();
      expect(footerLinks(root)).toEqual(['Imprint /legal/imprint', 'Privacy notice /legal/privacy']);
      expect(await seriousViolations(root)).toEqual([]);
      TestBed.resetTestingModule();
    }
  });

  it('R-UI-225 signed in, a legal page stands in the shell with its heading and the operator text', async () => {
    const { root } = await render('/legal/imprint', { legal: both });
    expect(root.querySelector('header.topbar')).toBeTruthy();
    expect(root.querySelector('main h1')?.textContent?.trim()).toBe('Imprint');
    const text = root.querySelector('quader-legal-page .readme')!;
    expect(text.innerHTML).toContain('Musterstraße 1');
    expect(text.querySelector('table')).toBeTruthy();
    expect(root.querySelector('.legal-language')).toBeNull();
    expect(root.querySelector('quader-legal-footer a[aria-current="page"]')?.textContent?.trim()).toBe('Imprint');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-225 signed out without public content, a legal page stands alone; a text of the other language says so and carries its lang', async () => {
    const { root } = await render('/legal/privacy', { legal: both, signedOut: true });
    expect(root.querySelector('header.topbar')).toBeNull();
    expect(root.querySelector('main h1')?.textContent?.trim()).toBe('Privacy notice');
    expect(root.querySelector('.legal-language')?.textContent).toContain('available in German only');
    expect(root.querySelector('quader-package-readme.legal-text')?.getAttribute('lang')).toBe('de');
    expect(root.querySelector('a.bare-logo-link')?.getAttribute('href')).toBe('/');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-225 a visitor of the public content reads a legal page in the shell', async () => {
    const { root } = await render('/legal/imprint', { legal: both, signedOut: true, publicContent: true });
    expect(root.querySelector('header.topbar')).toBeTruthy();
    expect(root.querySelector('main h1')?.textContent?.trim()).toBe('Imprint');
  });

  it('R-UI-225 a page without a text is Page not found at its address', async () => {
    const { root } = await render('/legal/imprint', { legal: { imprint: null, privacy: both.privacy } });
    // The guard answers with the not-found screen without changing the address (skipLocationChange), as capabilityGuard does.
    expect(root.querySelector('main h1')?.textContent).toContain('Page not found');
    expect(root.querySelector('quader-legal-page')).toBeNull();
  });
});
