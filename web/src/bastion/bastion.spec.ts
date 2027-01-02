import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { LOCALE_ID, Type } from '@angular/core';
import { clearTranslations, loadTranslations } from '@angular/localize';
import { TestBed } from '@angular/core/testing';
import { Title } from '@angular/platform-browser';
import { Router, TitleStrategy, provideRouter } from '@angular/router';
import { ClientSetupReads, PackageReads } from '../app/api/package-reads';
import { ApiError } from '../app/api/problem';
import { BrowserNavigation } from '../app/core/browser-navigation';
import { DOCS_SERVED } from '../app/core/help-topics';
import { LIVE_IDLE_MS } from '../app/core/live-refresh';
import { BrowserStorage } from '../app/core/storage';
import { QuaderTitleStrategy, TITLE_SUFFIX } from '../app/core/title-strategy';
import { BASTION_MARK } from '../app/shared/brand/mark-geometry';
import { formatTime } from '../app/shared/time-format';
import { germanTranslations } from '../app/testing/german';
import { SignatureReads } from '../app/api/signature-reads';
import { VulnerabilityReads } from '../app/api/vulnerability-reads';
import { NamespaceOf } from '../app/views/packages/namespace-of';
import { PackageName } from '../app/views/packages/package-name';
import { BastionApp } from './app';
import { bastionConfig } from './app.config';
import { seg } from '../app/api/query';
import { bastionDataInterceptor } from './data/http';
import { provideBastionReads } from './data/reads';
import { SCHEME_KEY } from './data/scheme';
import { answerFormats } from './testing/formats';
import indexHtml from './index.html' with { loader: 'text' };
import schemeScript from './public/scheme.js' with { loader: 'text' };

// The Bastion's application (bastion.md R-BAS-116 to R-BAS-118, api-and-ui.md R-UI-227, R-UI-228) against the HTTP testing backend: the
// reads ask the data path with the catalogue's spelling, and the shell shows the state's age, the sentence of a Bastion that is not
// ready and the legal links. Answers of tens of bytes; the file runs in well under a second.

let backend: HttpTestingController | null = null;

function setup(): HttpTestingController {
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      provideHttpClient(withInterceptors([bastionDataInterceptor])),
      provideHttpClientTesting(),
      ...provideBastionReads(),
    ],
  });
  backend = TestBed.inject(HttpTestingController);
  return backend;
}

const turn = (): Promise<void> => new Promise((r) => setTimeout(r, 0));
const ID = '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10';

describe('The Bastion application (R-UI-228)', () => {
  afterEach(() => {
    backend?.verify();
    backend = null;
  });

  it('R-BAS-104 a list the catalogue does not hold is answered as one left out, and any other failure stays one', async () => {
    const http = setup();
    const reads = TestBed.inject(PackageReads);
    const gone = { status: 404, statusText: 'Not Found', headers: { 'Content-Type': 'application/problem+json' } };
    const none = { items: [], nextCursor: null, leftOut: true };
    const versions = `/ui/data/v1/packages/${ID}/versions`;

    const list = reads.versions(ID)(null, 50);
    http.expectOne((r) => r.url === versions).flush({ code: 'not_found' }, gone);
    await turn();
    // The package's state would say that the catalogue withholds it (Q-BAS-182335); asked once for the reads that come together.
    http.expectOne(`/ui/data/v1/packages/${ID}/state`).flush({ code: 'not_found' }, gone);
    expect(await list).toEqual(none);
    for (const images of [reads.versions(ID, { group: 'content' }), reads.namedImagesFirst(ID, {})]) {
      const page = images(null, 50);
      http.expectOne(`/ui/data/v1/packages/${ID}/images`).flush({ code: 'not_found' }, gone);
      expect(await page).toEqual(none);
    }

    const failed = reads.versions(ID)(null, 50);
    http.expectOne((r) => r.url === versions).flush({ code: 'unavailable' }, { status: 503, statusText: 'Service Unavailable' });
    await expect(failed).rejects.toBeInstanceOf(ApiError);
  });

  it('R-UI-228 the reads ask the data path in the catalogue spelling and answer in the main installation shapes', async () => {
    const http = setup();
    const reads = TestBed.inject(PackageReads);

    // The times the builder took out of the version's documents come back from its state, by pointer (R-BAS-103, Q-UI-1451): one read of
    // the state serves the version's documents read with it.
    // The pointer of the first file's scan, a JSON pointer and no address (built so, as R-ARCH-007's search reads every literal).
    const scanned = ['', 'files', '0', 'malware', 'scannedAt'].join('/');
    const version = reads.version(ID, '1.0.0+build.1');
    http.expectOne(`/ui/data/v1/packages/${ID}/versions/1.0.0%2Bbuild.1`).flush({ version: '1.0.0+build.1', files: [{ malware: { state: 'clean' } }] });
    await turn();
    http.expectOne(`/ui/data/v1/packages/${ID}/versions/1.0.0%2Bbuild.1/state`).flush({
      times: { version: { [scanned]: '2026-11-26T10:00:00Z', '/gone/at': 'x' }, docs: { '/builtAt': '2026-11-26T09:00:00Z' } },
    });
    const v = await version;
    expect(v.version).toBe('1.0.0+build.1');
    expect(v.files[0]?.malware).toEqual({ state: 'clean', scannedAt: '2026-11-26T10:00:00Z' });
    const tree = reads.docs(ID, '1.0.0+build.1');
    http.expectOne(`/ui/data/v1/packages/${ID}/versions/1.0.0%2Bbuild.1/docs`).flush({ groups: [] });
    expect(await tree).toEqual({ groups: [], builtAt: '2026-11-26T09:00:00Z' });

    // A file of the documentation is one segment per part of its path, as the grammar writes it; a version without a state keeps its
    // documents as they are.
    const file = reads.docFile(ID, '2.0.0', "docs/it's(1).md");
    http.expectOne(`/ui/data/v1/packages/${ID}/versions/2.0.0/docs/files/docs/it%27s%281%29.md`).flush({ html: '<p>x</p>' });
    await turn();
    http.expectOne(`/ui/data/v1/packages/${ID}/versions/2.0.0/state`).flush({ type: 'about:blank', status: 404, code: 'not_found' }, {
      status: 404,
      statusText: 'Not Found',
      headers: { 'Content-Type': 'application/problem+json' },
    });
    expect(await file).toEqual({ html: '<p>x</p>' });

    const lookup = reads.lookup('npm', '@acme/ui');
    const req = http.expectOne((r) => r.url === '/ui/data/v1/packages/lookup');
    expect(req.request.params.get('format')).toBe('npm');
    expect(req.request.params.get('name')).toBe('@acme/ui');
    expect(req.request.method).toBe('GET');
    req.flush({ id: ID, name: '@acme/ui' });
    await lookup;

    // A version's dependencies are one search by their names in the repositories that hold the version (R-UI-221).
    const dependencies = reads.list({ format: ['npm'], repository: ['acme/npm-local'], name: ['@acme/ui', 'left-pad'] })(null, 2);
    const hreq = http.expectOne((r) => r.url === '/ui/data/v1/packages');
    expect(hreq.request.params.getAll('name')).toEqual(['@acme/ui', 'left-pad']);
    expect(hreq.request.params.getAll('repository')).toEqual(['acme/npm-local']);
    hreq.flush({ items: [], nextCursor: null });
    await dependencies;

    // An image's list by content is the catalogue's document of the main installation's answer (R-BAS-130, Q-BAS-501); a repository
    // keeps the rows it holds, in pages of the view's size.
    const page = reads.versions(ID, { sort: '-version', group: 'content', repository: ['acme/images'] })(null, 1);
    const ireq = http.expectOne(`/ui/data/v1/packages/${ID}/images`);
    expect(ireq.request.params.keys()).toEqual([]);
    ireq.flush({
      items: [
        { version: '2.0', aliases: ['latest'], repositories: ['acme/images'] },
        { version: '1.9', repositories: ['acme/other'] },
        { version: '1.0', repositories: ['acme/images', 'acme/other'] },
      ],
    });
    expect(await page).toEqual({ items: [{ version: '2.0', aliases: ['latest'], repositories: ['acme/images'] }], nextCursor: '1' });

    // A repository's opened image orders the document in one read: the images a name names, then those only commit tags name (Q-UI-115200).
    const first = reads.namedImagesFirst(ID, { sort: '-version', repository: ['acme/images'] })(null, 2);
    http.expectOne(`/ui/data/v1/packages/${ID}/images`).flush({
      items: [
        { version: '9c1e4a7b0d', repositories: ['acme/images'] },
        { version: '4f2a9c1d3e', aliases: ['main'], repositories: ['acme/images'] },
        { version: 'edge', repositories: ['acme/other'] },
        { version: 'nightly', repositories: ['acme/images'] },
      ],
    });
    const ordered = await first;
    expect(ordered.items.map((v) => v.version)).toEqual(['4f2a9c1d3e', 'nightly']);
    expect(ordered.nextCursor).toBe('2');

    // A version list narrowed to a repository keeps its versions, page by page.
    const held = reads.versions(ID, { sort: '-version', repository: ['acme/npm-local'] })(null, 100);
    const vreq = http.expectOne((r) => r.url === `/ui/data/v1/packages/${ID}/versions`);
    expect(vreq.request.params.keys().sort()).toEqual(['limit']);
    vreq.flush({ items: [{ version: '1.0.0', repositories: ['acme/npm-local'] }, { version: '0.9.0', repositories: ['acme/npm-other'] }], nextCursor: 'c2' });
    expect(await held).toEqual({ items: [{ version: '1.0.0', repositories: ['acme/npm-local'] }], nextCursor: 'c2' });

    // A walk of every page with the main installation's 500 asks the Bastion's largest page (Q-UI-1445): its 400 stood in the renders.
    const all = reads.versions(ID)(null, 500);
    const allReq = http.expectOne((r) => r.url === `/ui/data/v1/packages/${ID}/versions`);
    expect(allReq.request.params.get('limit')).toBe('100');
    allReq.flush({ items: [], nextCursor: null });
    await all;

    // A README the catalogue does not hold is none, as the main installation's 404.
    const readme = reads.readme(ID, '1.0.0');
    http.expectOne(`/ui/data/v1/packages/${ID}/versions/1.0.0/readme`).flush({ type: 'about:blank', status: 404, code: 'not_found' }, {
      status: 404,
      statusText: 'Not Found',
      headers: { 'Content-Type': 'application/problem+json' },
    });
    expect(await readme).toBeNull();

    // What the catalogue holds no document for answers as a read the caller may not make, without a request.
    await expect(reads.dependents(ID, '1.0.0')).rejects.toBeInstanceOf(ApiError);
    await expect(reads.images(ID, '1.0.0')).rejects.toBeInstanceOf(ApiError);
    await expect(reads.layerFiles(ID, '1.0.0', 'sha256:00')).rejects.toBeInstanceOf(ApiError);
    await expect(TestBed.inject(VulnerabilityReads).advisory('npm', 'GHSA-1')).rejects.toMatchObject({ status: 404 });
    expect(await TestBed.inject(SignatureReads).releases('acme/npm')).toEqual([]);
    expect(seg("a+b!'()*~")).toBe('a%2Bb%21%27%28%29%2A~');
  });

  it("R-UI-228 a version's set-up is found by the package's catalogue ID, which a search of its repository answers", async () => {
    const http = setup();
    const setupReads = TestBed.inject(ClientSetupReads);
    const answer = setupReads.get('acme/npm-local', { client: 'npm', package: '@acme/ui', version: '1.0.0', credentials: 'none' });
    const search = http.expectOne((r) => r.url === '/ui/data/v1/packages');
    expect(search.request.params.get('repository')).toBe('acme/npm-local');
    search.flush({ items: [{ id: 'other', name: '@acme/ui-kit' }, { id: ID, name: '@acme/ui' }], nextCursor: null });
    await turn();
    http.expectOne(`/ui/data/v1/setup/acme/npm-local/npm/${ID}/1.0.0`).flush({ client: 'npm', snippets: [] });
    expect(await answer).toEqual({ client: 'npm', snippets: [] });
  });

  it("R-UI-273 the pull by digest reads the image's set-up without a version, not the repository's, whose snippet names a placeholder image", async () => {
    const http = setup();
    const answer = TestBed.inject(ClientSetupReads).get('acme/images', { client: 'docker', package: 'tools/agent', credentials: 'none' });
    http.expectOne((r) => r.url === '/ui/data/v1/packages').flush({ items: [{ id: ID, name: 'tools/agent' }], nextCursor: null });
    await turn();
    const snippet = { id: 'docker.install', tab: 'install', content: 'docker pull bastion.example.org/acme/images/tools/agent\n' };
    http.expectOne(`/ui/data/v1/setup/acme/images/docker/${ID}`).flush({ client: 'docker', snippets: [snippet] });
    expect((await answer).snippets[0]?.content).not.toContain('myapp');
  });

  it('R-UI-228 a failed read is the error the notice shows whole: its status, its code and its call', async () => {
    const http = setup();
    const version = TestBed.inject(PackageReads).version(ID, '9.9.9');
    http.expectOne(`/ui/data/v1/packages/${ID}/versions/9.9.9`).flush(
      { type: 'about:blank', title: 'Not Found', status: 404, code: 'not_found', detail: 'Nothing is offered at this address.' },
      { status: 404, statusText: 'Not Found', headers: { 'Content-Type': 'application/problem+json' } },
    );
    await turn();
    http.expectOne(`/ui/data/v1/packages/${ID}/state`).flush({ code: 'not_found' }, { status: 404, statusText: 'Not Found' });
    const e = await version.catch((x: unknown) => x);
    expect(e).toBeInstanceOf(ApiError);
    expect((e as ApiError).status).toBe(404);
    expect((e as ApiError).problem?.code).toBe('not_found');
    expect((e as ApiError).answer?.call).toEqual({ method: 'GET', path: `/ui/data/v1/packages/${ID}/versions/9.9.9` });
  });
});

describe("The Bastion's pages (R-UI-229)", () => {
  afterEach(() => {
    backend?.verify();
    backend = null;
  });

  /** A view's namespace as the Bastion's pages draw it, once the catalogue's formats are read (Q-BAS-590). */
  async function drawn<T>(component: Type<T>, inputs: Record<string, unknown>): Promise<HTMLElement> {
    const fixture = TestBed.createComponent(component);
    for (const [k, v] of Object.entries(inputs)) fixture.componentRef.setInput(k, v);
    fixture.detectChanges();
    await turn();
    answerFormats(backend!);
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  it('R-UI-229 a namespace is text at the Bastion, which has no namespace page, and the package keeps its link', async () => {
    setup();
    const head = await drawn(NamespaceOf, { format: 'npm', name: '@team-a/widgets', project: 'platform', links: false });
    expect(head.textContent).toContain('Scope');
    expect(head.textContent).toContain('@team-a');
    expect(head.querySelector('a')).toBeNull();
    const row = await drawn(PackageName, {
      format: 'npm',
      name: '@team-a/widgets',
      project: 'platform',
      link: ['/projects', 'platform', 'packages', 'npm', '@team-a/widgets'],
      namespaceLinks: false,
    });
    expect(row.querySelector('.ns-text')?.textContent).toBe('@team-a');
    expect(row.querySelector('[data-testid=namespace-link]')).toBeNull();
    expect(row.querySelectorAll('a')).toHaveLength(1);
    const main = await drawn(NamespaceOf, { format: 'npm', name: '@team-a/widgets', project: 'platform' });
    expect(main.querySelector('a')?.textContent).toBe('@team-a');
  });
});

describe('The Bastion shell (R-UI-227)', () => {
  afterEach(() => {
    backend?.verify();
    backend = null;
  });

  async function shell(stateAnswer: (req: ReturnType<HttpTestingController['expectOne']>) => void) {
    const http = setup();
    const fixture = TestBed.createComponent(BastionApp);
    fixture.detectChanges();
    http.expectOne((r) => r.url === '/ui/data/v1/legal').flush({ imprint: { html: '<p>Example GmbH</p>', lang: 'de' }, privacy: null });
    stateAnswer(http.expectOne('/ui/data/v1/state'));
    await turn();
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  it('R-UI-227 an old state shows the band with its time, the footer the imprint and As of with date and time, and nothing names another party', async () => {
    const root = await shell((req) =>
      req.flush({ confirmedAt: '2026-11-26T08:00:00Z', staleAfterSeconds: 3600, stale: true, docs: true }),
    );
    expect(root.querySelector('.stale-band')?.textContent).toContain('Newer information is not available right now.');
    const footer = root.querySelector('.bastion-footer')?.textContent ?? '';
    expect(footer).toContain('Imprint');
    expect(footer).not.toContain('Privacy notice');
    expect(footer).toContain('As of');
    // The time of the state to the minute, no weekday, no seconds (the owner, 2026-12-02); the full form in its title.
    const at = root.querySelector('.bastion-footer .legal-bar .as-of time')!;
    expect(at.textContent?.trim()).toBe(formatTime('2026-11-26T08:00:00Z', { part: 'stamp' }));
    expect(at.textContent).toMatch(/^\d{2}\.\d{2}\.2026 \d{2}:\d{2}$/);
    expect(at.getAttribute('title')).toBe(formatTime('2026-11-26T08:00:00Z'));
    expect(root.querySelector('.bastion-footer a')?.getAttribute('aria-haspopup')).toBe('dialog');
    // The support note is the main application's alone (R-UI-226).
    expect(root.querySelector('.support-note')).toBeNull();
    expect(root.textContent).not.toContain('guided-traffic.com');
    expect(root.textContent?.toLowerCase()).not.toContain('main installation');
  });

  it('R-UI-227 the German Stand: keeps the capital of Heute after its colon', async () => {
    // The words before the time decide its case (api-and-ui.md Q-UI-2419): English "As of today", German "Stand: Heute".
    const lang = $localize as { locale?: string };
    const before = lang.locale;
    loadTranslations(germanTranslations());
    lang.locale = 'de';
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    try {
      vi.setSystemTime(new Date(2026, 11, 2, 9, 0, 0));
      const confirmed = new Date(2026, 11, 2, 8, 49, 0).toISOString();
      const http = setup();
      const fixture = TestBed.createComponent(BastionApp);
      fixture.detectChanges();
      http.expectOne((r) => r.url === '/ui/data/v1/legal').flush({ imprint: null, privacy: null });
      http.expectOne('/ui/data/v1/state').flush({ confirmedAt: confirmed, staleAfterSeconds: 3600, stale: false, docs: false });
      await vi.advanceTimersByTimeAsync(0);
      fixture.detectChanges();
      const asOf = (fixture.nativeElement as HTMLElement).querySelector('.bastion-footer .as-of')?.textContent?.trim();
      expect(asOf).toBe('Stand: Heute 8:49\u00a0Uhr');
    } finally {
      vi.useRealTimers();
      lang.locale = before;
      clearTranslations();
    }
  });

  it('R-UI-227 As of says today and the time on the visitor’s day, and the date once midnight passed, at the next tick even when the read fails', async () => {
    // A fixed clock in the browser's zone: 23:59:30 on 2 December, the state confirmed at 23:58.
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    try {
      vi.setSystemTime(new Date(2026, 11, 2, 23, 59, 30));
      const confirmed = new Date(2026, 11, 2, 23, 58, 0).toISOString();
      const http = setup();
      const fixture = TestBed.createComponent(BastionApp);
      fixture.detectChanges();
      http.expectOne((r) => r.url === '/ui/data/v1/legal').flush({ imprint: null, privacy: null });
      http.expectOne('/ui/data/v1/state').flush({ confirmedAt: confirmed, staleAfterSeconds: 3600, stale: false, docs: false });
      await vi.advanceTimersByTimeAsync(0);
      fixture.detectChanges();
      const asOf = () => (fixture.nativeElement as HTMLElement).querySelector('.bastion-footer .as-of time')?.textContent?.trim();
      expect(asOf()).toBe('today 23:58');
      expect((fixture.nativeElement as HTMLElement).querySelector('.bastion-footer .as-of')?.textContent?.trim()).toBe('As of today 23:58');

      // The shell's next live tick, one idle interval later, past midnight; the read fails and the time turns into the date all the same.
      await vi.advanceTimersByTimeAsync(LIVE_IDLE_MS);
      http.expectOne((r) => r.url === '/ui/data/v1/legal').flush(null, { status: 503, statusText: 'Service Unavailable' });
      http.expectOne('/ui/data/v1/state').flush(null, { status: 503, statusText: 'Service Unavailable' });
      await vi.advanceTimersByTimeAsync(0);
      fixture.detectChanges();
      expect(asOf()).toBe('02.12.2026 23:58');
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-UI-227 a Bastion without a catalogue to show says so in place of the page, and a fresh state shows no band', async () => {
    const notReady = await shell((req) =>
      req.flush(
        { type: 'about:blank', status: 503, code: 'not_ready', detail: 'This page is not available right now. Try again in a few minutes.' },
        { status: 503, statusText: 'Service Unavailable', headers: { 'Content-Type': 'application/problem+json' } },
      ),
    );
    expect(notReady.querySelector('.not-ready')?.textContent).toContain('This page is not available right now. Try again in a few minutes.');
    expect(notReady.querySelector('router-outlet')).toBeNull();
  });

  it('R-UI-227 a not_ready with its Retry-After is said at once, without the retry of a read that would hold the spinner 30 s', async () => {
    const root = await shell((req) =>
      req.flush(
        { type: 'about:blank', status: 503, code: 'not_ready', detail: 'This page is not available right now. Try again in a few minutes.' },
        { status: 503, statusText: 'Service Unavailable', headers: { 'Content-Type': 'application/problem+json', 'Retry-After': '30' } },
      ),
    );
    expect(root.querySelector('.not-ready')).not.toBeNull();
    backend?.expectNone('/ui/data/v1/state');
  });

  it("R-UI-227 the top bar shows the Bastion's tower and the name Bastion by Quader, not Quader's wall", async () => {
    const root = await shell((req) =>
      req.flush({ confirmedAt: new Date().toISOString(), staleAfterSeconds: 3600, stale: false, docs: false }),
    );
    const product = root.querySelector('.topbar .product');
    const box = (r: Element) => ['x', 'y', 'width', 'height'].map((a) => Number(r.getAttribute(a)));
    const stones = [...(product?.querySelectorAll('quader-mark rect.stone') ?? [])].map(box);
    const accent = [...(product?.querySelectorAll('quader-mark rect.accent') ?? [])].map(box);
    const tower = (s: { x: number; y: number; width: number; height: number }) => [s.x, s.y, s.width, s.height];
    expect(stones).toEqual(BASTION_MARK.stones.map(tower));
    expect(accent).toEqual([tower(BASTION_MARK.coloured)]);
    // Two lines, each untranslated; "by Quader" in lower case, the capitals only drawn, so the link's name reads as words.
    expect(product?.querySelector('.product-name')?.textContent?.trim()).toBe('Bastion by Quader');
    const lines = [...(product?.querySelectorAll('.product-name > span') ?? [])];
    expect(lines.map((l) => [l.className, l.textContent, l.getAttribute('translate')])).toEqual([
      ['product-word', 'Bastion', 'no'],
      ['product-maker', 'by Quader', 'no'],
    ]);
  });

  it('R-UI-227 every title ends in Bastion by Quader, and the first paint says Loading Bastion in both languages', async () => {
    // The application's own binding of the suffix, as app.config.ts provides it.
    const suffix = bastionConfig.providers.filter((p) => typeof p === 'object' && p !== null && 'provide' in p && p.provide === TITLE_SUFFIX);
    expect(suffix.length).toBe(1);
    // A Bastion serves no documentation site: its views link none (R-UI-050).
    const docs = bastionConfig.providers.find((p) => typeof p === 'object' && p !== null && 'provide' in p && p.provide === DOCS_SERVED);
    expect(docs).toEqual({ provide: DOCS_SERVED, useValue: false });
    TestBed.configureTestingModule({
      providers: [
        provideRouter([{ path: 'x', title: 'Projects', children: [] }]),
        { provide: TitleStrategy, useExisting: QuaderTitleStrategy },
        ...suffix,
      ],
    });
    await TestBed.inject(Router).navigateByUrl('/x');
    expect(TestBed.inject(Title).getTitle()).toBe('Projects – Bastion by Quader');
    const boot = new DOMParser().parseFromString(indexHtml, 'text/html').querySelectorAll('quader-root .quader-loading-text [lang]');
    expect([...boot].map((s) => `${s.getAttribute('lang')}: ${s.textContent}`)).toEqual([
      'en: Loading Bastion.',
      'de: Bastion wird geladen.',
    ]);
  });

  it('R-UI-227 a fresh state shows the page and no band', async () => {
    const root = await shell((req) =>
      req.flush({ confirmedAt: new Date().toISOString(), staleAfterSeconds: 3600, stale: false, docs: false }),
    );
    expect(root.querySelector('.stale-band')).toBeNull();
    expect(root.querySelector('router-outlet')).not.toBeNull();
  });
});

describe("The Bastion's top bar (R-UI-227)", () => {
  /** The system's scheme, which a test changes as the visitor's system would. */
  let system: { dark: boolean; change: () => void };
  const root = document.documentElement;

  beforeEach(() => {
    const listeners: ((e: { matches: boolean }) => void)[] = [];
    system = { dark: false, change: () => listeners.forEach((l) => l({ matches: system.dark })) };
    vi.stubGlobal('matchMedia', () => ({
      matches: system.dark,
      addEventListener: (_: string, l: (e: { matches: boolean }) => void) => listeners.push(l),
    }));
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    TestBed.inject(BrowserStorage).remove('local', SCHEME_KEY);
    root.removeAttribute('data-scheme');
    document.head.querySelectorAll('meta[name="quader-locales"]').forEach((m) => m.remove());
    backend = null;
  });

  /** The bar of a page whose head lists `locales`, in the build `locale`, at `url`; it loads afresh with each call. */
  async function bar(options: { locales?: string; locale?: string; url?: string } = {}) {
    TestBed.resetTestingModule();
    if (options.locales) {
      const meta = document.createElement('meta');
      meta.name = 'quader-locales';
      meta.content = options.locales;
      document.head.append(meta);
    }
    const opened: string[] = [];
    TestBed.configureTestingModule({
      providers: [
        provideRouter([{ path: '**', children: [] }]),
        provideHttpClient(withInterceptors([bastionDataInterceptor])),
        provideHttpClientTesting(),
        ...provideBastionReads(),
        { provide: LOCALE_ID, useValue: options.locale ?? 'en' },
        { provide: BrowserNavigation, useValue: { assign: (url: string) => opened.push(url) } },
      ],
    });
    await TestBed.inject(Router).navigateByUrl(options.url ?? '/');
    const fixture = TestBed.createComponent(BastionApp);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    return {
      opened,
      settle: () => fixture.whenStable(),
      toggle: el.querySelector<HTMLButtonElement>('.scheme-toggle')!,
      language: el.querySelector<HTMLButtonElement>('.language-button'),
    };
  }

  const shown = (): string | null => root.getAttribute('data-scheme');
  const kept = (): string | null => TestBed.inject(BrowserStorage).get('local', SCHEME_KEY);

  it('R-UI-227 the mode is a toggle that follows the system until it is used, and keeps a choice only while it differs from the system', async () => {
    const { toggle, settle } = await bar();
    expect(toggle.hasAttribute('aria-haspopup')).toBe(false);
    expect([shown(), toggle.getAttribute('aria-label'), toggle.textContent?.trim()]).toEqual([null, 'Switch to dark mode', 'dark_mode']);

    // The system changes while the page is open.
    system.dark = true;
    system.change();
    await settle();
    expect([shown(), toggle.getAttribute('aria-label'), toggle.title]).toEqual([null, 'Switch to light mode', 'Switch to light mode']);

    // One click shows the other mode and keeps it; the next one is back at the system's and keeps nothing.
    toggle.click();
    await settle();
    expect([shown(), kept(), toggle.getAttribute('aria-label')]).toEqual(['light', 'light', 'Switch to dark mode']);
    toggle.click();
    await settle();
    expect([shown(), kept()]).toEqual([null, null]);

    // A kept choice shows again at the next load, and ends once the system shows it by itself.
    toggle.click();
    const again = await bar();
    expect([shown(), again.toggle.getAttribute('aria-label')]).toEqual(['light', 'Switch to dark mode']);
    system.dark = false;
    system.change();
    await again.settle();
    expect([shown(), kept(), again.toggle.getAttribute('aria-label')]).toEqual([null, null, 'Switch to dark mode']);
  });

  it("R-UI-227 the head's script shows a kept mode before the first paint, and nothing else a browser might hold there", () => {
    const script = new DOMParser().parseFromString(indexHtml, 'text/html').querySelector('head > script');
    // Neither deferred nor a module: the browser holds the first paint for it.
    expect(script?.getAttributeNames()).toEqual(['src']);
    expect(script?.getAttribute('src')).toBe('scheme.js');
    const run = new Function(schemeScript as string) as () => void;
    for (const [stored, want] of [['dark', 'dark'], ['light', 'light'], ['blue', null], [null, null]] as const) {
      root.removeAttribute('data-scheme');
      if (stored === null) TestBed.inject(BrowserStorage).remove('local', SCHEME_KEY);
      else TestBed.inject(BrowserStorage).set('local', SCHEME_KEY, stored);
      run();
      expect(shown()).toBe(want);
    }
  });

  it('R-UI-227 the language button names the language in force and lists every served one in its own words; only a choice opens another', async () => {
    // Three languages, one more than Quader has: the list is the page's, not the application's.
    const { language, opened, settle } = await bar({ locales: 'en de fr', locale: 'de', url: '/projects/web/packages?q=ui' });
    expect(language?.getAttribute('aria-label')).toBe('Language: Deutsch');
    expect(language?.querySelector('.topbar-label')?.textContent).toBe('Deutsch');
    expect(language?.getAttribute('aria-haspopup')).toBe('menu');
    const items = () => [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container [role="menuitemradio"]')];
    const open = async () => {
      language!.click();
      await settle();
    };
    await open();
    expect(items().map((i) => [i.lang, i.querySelector('span:last-child')?.textContent, i.getAttribute('aria-checked')])).toEqual([
      ['en', 'English', 'false'],
      ['de', 'Deutsch', 'true'],
      ['fr', 'Français', 'false'],
    ]);
    expect(opened).toEqual([]);
    items()[1]!.click();
    await settle();
    expect(opened).toEqual([]);
    await open();
    items()[2]!.click();
    expect(opened).toEqual(['/ui/fr/projects/web/packages?q=ui']);
  });

  it('R-UI-227 a page that lists no languages offers none', async () => {
    const { language } = await bar({ locale: 'en-US' });
    expect(language).toBeNull();
  });
});
