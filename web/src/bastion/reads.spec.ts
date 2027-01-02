import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { ApiError } from '../app/api/problem';
import { ClientSetupReads, PackageReads } from '../app/api/package-reads';
import { ContentsQuery, PackageVersionContents, PackageVersionScripts } from '../app/api/packages-api';
import { VulnerabilityReads } from '../app/api/vulnerability-reads';
import { describeProblem } from '../app/core/http/problem-messages';
import { failureMayPass } from '../app/shared/none-on-refusal';
import { bastionDataInterceptor } from './data/http';
import { provideBastionReads } from './data/reads';

// The Bastion's reads that answer a query from a whole document of the catalogue, or ask the catalogue for what the main installation
// narrows itself (bastion.md R-BAS-104, R-BAS-106, R-BAS-118). Answers of tens of bytes; milliseconds.

const ID = 'pkg_hello';
const turn = (): Promise<void> => new Promise((r) => setTimeout(r, 0));

describe('The Bastion answers a query of its views (R-BAS-118)', () => {
  let http: HttpTestingController;
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(withInterceptors([bastionDataInterceptor])), provideHttpClientTesting(), ...provideBastionReads()],
    });
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => http.verify());

  it('R-BAS-106 the files of a Debian package are filtered and continued over the whole list, of the one architecture the catalogue holds', async () => {
    const paths = ['/usr/bin/hello', '/usr/share/doc/hello/README', '/usr/share/man/HELLO.1', '/etc/hello.conf', '/usr/bin/other'];
    const held = {
      state: 'available', repository: 'web/deb', architecture: 'amd64', architectures: ['amd64', 'arm64'],
      changelog: { file: 'changelog.gz', text: 'c', truncated: false, bidi: 0 },
      copyright: { text: 'l', truncated: false, bidi: 0, licenses: [] },
      files: { total: 7, kept: 5, matched: 5, offset: 0, items: paths.map((path) => ({ path, kind: 'file', size: 1 })) },
    };
    const reads = TestBed.inject(PackageReads);
    const ask = async (query?: ContentsQuery): Promise<PackageVersionContents> => {
      const answer = reads.contents(ID, '1.0', query);
      answer.catch(() => undefined); // a refusal is the caller's to judge, turns later
      http.expectOne(`/ui/data/v1/packages/${ID}/versions/1.0/contents`).flush(held);
      await turn();
      for (const state of http.match(`/ui/data/v1/packages/${ID}/versions/1.0/state`)) state.flush({});
      return answer;
    };
    const shown = async (query?: ContentsQuery): Promise<unknown[]> => {
      const { files } = await ask(query);
      return [files?.total, files?.kept, files?.matched, files?.offset, files?.items.map((f) => paths.indexOf(f.path))];
    };
    expect(await shown()).toEqual([7, 5, 5, 0, [0, 1, 2, 3, 4]]);
    expect(await shown({ offset: 2, limit: 2 })).toEqual([7, 5, 5, 2, [2, 3]]);
    expect(await shown({ q: ' Hello ' })).toEqual([7, 5, 4, 0, [0, 1, 2, 3]]);
    expect(await shown({ q: 'hello', offset: 3, limit: 2 })).toEqual([7, 5, 4, 3, [3]]);
    expect(await shown({ q: 'none' })).toEqual([7, 5, 0, 0, []]);

    // A page of the list alone goes without the texts, and no list stands under another architecture's name.
    const whole = await ask({ architecture: 'amd64' });
    expect([whole.changelog?.text, whole.copyright?.text, whole.architectures]).toEqual(['c', 'l', ['amd64']]);
    const list = await ask({ texts: false });
    expect([list.changelog, list.copyright]).toEqual([undefined, undefined]);
    await expect(ask({ architecture: 'arm64' })).rejects.toMatchObject({ status: 404 });
  });

  it('R-BAS-106 the scripts are of the one file the catalogue holds, with the names of all, and none where the catalogue left them out', async () => {
    const reads = TestBed.inject(PackageReads);
    const at = `/ui/data/v1/packages/${ID}/versions`;
    const ask = async (version: string, contents: object | null, state?: object): Promise<PackageVersionScripts | null> => {
      const answer = reads.scripts(ID, version);
      answer.catch(() => undefined);
      const req = http.expectOne(`${at}/${version}/contents`);
      if (contents) req.flush(contents);
      else req.flush({ status: 404 }, { status: 404, statusText: 'Not Found' });
      await turn();
      if (state) http.expectOne(`${at}/${version}/state`).flush(state);
      return answer;
    };
    const files = ['amd64', 'arm64'].map((label) => ({ path: `${label}.deb`, label }));
    const scripts = { repository: 'web/deb', file: 'amd64.deb', files, state: 'read', items: [] };
    expect(await ask('1', { scripts })).toEqual(scripts);
    expect(await ask('2', { files: {} }, { times: {}, omitted: ['scripts'] })).toBeNull();
    expect(await ask('3', null, { times: {}, omitted: ['contents', 'scripts'] })).toBeNull();
    await expect(ask('4', { files: {} }, { times: {}, omitted: ['contents'] })).rejects.toMatchObject({ status: 404 });
  });

  it('R-BAS-118 the packages whose name begins with a text are the search’s, those alone', async () => {
    const root = 'example.com/mod';
    const page = TestBed.inject(PackageReads).list({ project: 'web', format: ['go'], namePrefix: root, sort: 'name' })(null, 4);
    const req = http.expectOne((r) => r.url === '/ui/data/v1/packages');
    expect(req.request.params.get('q')).toBe(root);
    // Names that begin with the text lead this order, so one page holds them.
    expect(req.request.params.get('sort')).toBe('relevance');
    req.flush({ items: [root, `${root}/v2`, 'Example.com/mod/v3', `a.example/${root}`].map((name) => ({ id: name, name })), nextCursor: 'more' });
    const { items, nextCursor } = await page;
    expect(items.map((p) => p.name)).toEqual([root, `${root}/v2`]);
    expect(nextCursor).toBeNull();
  });

  it('R-BAS-103 a document the catalogue lacks for now is a failure that may pass with its own sentence, a plain 404 is none', async () => {
    const at = `/ui/data/v1/packages/${ID}`;
    const ask = async <T>(read: () => Promise<T>, document: string, stateAt: string, state: object | null): Promise<unknown> => {
      TestBed.resetTestingModule();
      TestBed.configureTestingModule({
        providers: [provideHttpClient(withInterceptors([bastionDataInterceptor])), provideHttpClientTesting(), ...provideBastionReads()],
      });
      http = TestBed.inject(HttpTestingController);
      const answer = read().catch((e: unknown) => e);
      const gone = [{ status: 404, code: 'not_found' }, { status: 404, statusText: 'Not Found' }] as const;
      http.expectOne((r) => r.url === at + document).flush(...gone);
      await turn();
      const asked = http.expectOne(at + stateAt);
      if (state) asked.flush(state);
      else asked.flush(...gone);
      return answer;
    };
    const grades = (): Promise<unknown> => TestBed.inject(VulnerabilityReads).packageReport(ID);
    const findings = (): Promise<unknown> => TestBed.inject(VulnerabilityReads).versionReport(ID, '1');
    const versions = (): Promise<unknown> => TestBed.inject(PackageReads).versions(ID)(null, 50);
    const images = (): Promise<unknown> => TestBed.inject(PackageReads).versions(ID, { group: 'content' })(null, 50);
    const version = (): Promise<unknown> => TestBed.inject(PackageReads).version(ID, '1');
    const withheld = { withheld: true };
    const page = "This package's page is not available at the moment. Downloads are not affected.";
    for (const [read, document, stateAt, state, sentence] of [
      [grades, '/vulnerabilities', '/state', { unread: ['packageVulnerabilities'] }, 'The vulnerability grades cannot be shown at the moment.'],
      [findings, '/versions/1/vulnerabilities', '/versions/1/state', { times: {}, unread: ['vulnerabilities'] }, "This version's vulnerabilities cannot be shown at the moment."],
      [grades, '/vulnerabilities', '/state', withheld, page],
      [versions, '/versions', '/state', withheld, page],
      [images, '/images', '/state', withheld, page],
      [version, '/versions/1', '/state', withheld, page],
    ] as const) {
      const failure = (await ask(read, document, stateAt, state)) as ApiError;
      expect(failureMayPass(failure)).toBe(true);
      expect([describeProblem(failure).text, failure.isRead]).toEqual([sentence, true]);
    }
    // Without the mark the answer is what it was: no grades, a list left out at its bound, no version.
    expect(failureMayPass(await ask(grades, '/vulnerabilities', '/state', null))).toBe(false);
    expect(failureMayPass(await ask(findings, '/versions/1/vulnerabilities', '/versions/1/state', { times: {} }))).toBe(false);
    expect(await ask(versions, '/versions', '/state', { unread: ['packageVulnerabilities'] })).toMatchObject({ items: [], leftOut: true });
    expect(failureMayPass(await ask(version, '/versions/1', '/state', null))).toBe(false);
  });

  it('R-BAS-104 a set-up is found by the name its command has: a role’s package, a dataset’s Hub ID beside a model of the same ID', async () => {
    const setups = TestBed.inject(ClientSetupReads);
    const packages = [
      { id: 'model', format: 'huggingface', name: 'acme/tickets', key: 'acme/tickets' },
      { id: 'dataset', format: 'huggingface', name: 'datasets/acme/tickets', key: 'datasets/acme/tickets' },
      { id: 'role', format: 'ansible', name: 'acme.web', key: 'role/16' },
    ];
    for (const [id, name, kind] of [['model', 'acme/tickets'], ['dataset', 'acme/tickets', 'dataset'], ['role', 'role/16']] as const) {
      const answer = setups.get('web/hub', { client: 'tool', package: name, version: '1', ...(kind ? { kind } : {}) });
      const req = http.expectOne((r) => r.url === '/ui/data/v1/packages');
      // The reader of the catalogue answers the packages of these names or keys.
      const names = req.request.params.getAll('name') ?? [];
      expect(req.request.params.has('q')).toBe(false);
      req.flush({ items: packages.filter((p) => names.includes(p.name) || names.includes(p.key)), nextCursor: null });
      await turn();
      http.expectOne(`/ui/data/v1/setup/web/hub/tool/${id}/1`).flush({ client: 'tool', snippets: [] });
      await answer;
    }
  });
});
