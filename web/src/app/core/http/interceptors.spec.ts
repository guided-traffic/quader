import {
  HttpClient,
  HttpXsrfTokenExtractor,
  provideHttpClient,
  withInterceptors,
  withXsrfConfiguration,
} from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { CSRF_COOKIE, CSRF_HEADER } from '../../app.config';
import { ApiClient } from '../../api/client';
import { ApiError } from '../../api/problem';
import { FakeSessionApi, provideFakeApis } from '../../api/testing/fakes';
import { SessionApi } from '../../api/session-api';
import { AuthzEpoch } from '../authz-epoch';
import { PERSON_ACT_MS } from '../person-activity';
import { SessionStore } from '../session-store';
import { conventionsInterceptor, problemInterceptor, resilienceInterceptor } from './interceptors';

function setup() {
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      provideHttpClient(
        withXsrfConfiguration({ cookieName: CSRF_COOKIE, headerName: CSRF_HEADER }),
        withInterceptors([problemInterceptor, resilienceInterceptor, conventionsInterceptor]),
      ),
      provideHttpClientTesting(),
      { provide: HttpXsrfTokenExtractor, useValue: { getToken: () => 'csrf-token' } },
      ...provideFakeApis(),
    ],
  });
  return {
    client: TestBed.inject(ApiClient),
    http: TestBed.inject(HttpTestingController),
    epoch: TestBed.inject(AuthzEpoch),
    session: TestBed.inject(SessionStore),
  };
}

/** `ms` of the test's clock pass at once: the retry's wait is an RxJS `timer`, which runs on `setInterval`. */
const pass = async (ms: number): Promise<void> => {
  await vi.advanceTimersByTimeAsync(ms);
};

describe('HTTP layer', () => {
  // The retry's wait is the interceptor's own (R-UI-042): it is stepped on the test's clock, to the millisecond, never waited for.
  beforeEach(() => void vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] }));
  afterEach(() => {
    vi.useRealTimers();
    TestBed.inject(HttpTestingController).verify();
  });

  it('R-AUTH-012 sends X-CSRF-Token on unsafe requests and not on GET', async () => {
    const { client, http } = setup();
    const get = client.getJson('/api/v1/system/info');
    const getReq = http.expectOne('/api/v1/system/info');
    expect(getReq.request.headers.has(CSRF_HEADER)).toBe(false);
    getReq.flush({});
    await get;

    const post = client.post('/auth/logout');
    const req = http.expectOne('/auth/logout');
    expect(req.request.headers.get(CSRF_HEADER)).toBe('csrf-token');
    req.flush(null);
    await post;
  });

  it('R-AUTH-010 a read of a tab nobody acted in for a minute carries Quader-Background; a write and a read after an act do not', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    const { client, http } = setup();
    const marked = async (method: 'GET' | 'POST'): Promise<string | null> => {
      const call = method === 'GET' ? client.getJson('/api/v1/system/banner') : client.post('/auth/logout');
      const req = http.expectOne((r) => r.method === method);
      const mark = req.request.headers.get('Quader-Background');
      req.flush(method === 'GET' ? {} : null);
      await call;
      return mark;
    };
    expect(await marked('GET')).toBeNull(); // opening the page is an act
    vi.setSystemTime(Date.now() + PERSON_ACT_MS);
    expect(await marked('GET')).toBe('true');
    expect(await marked('POST')).toBeNull();
    document.dispatchEvent(new MouseEvent('pointermove'));
    expect(await marked('GET')).toBe('true');
    for (const act of ['pointerdown', 'keydown', 'input', 'wheel', 'touchstart']) {
      vi.setSystemTime(Date.now() + PERSON_ACT_MS);
      document.body.dispatchEvent(new Event(act, { bubbles: true }));
      expect(await marked('GET'), act).toBeNull();
    }
  });

  it('R-API-014 sends the idempotency key of the form on a create', async () => {
    const { client, http } = setup();
    const p = client.post('/api/v1/repositories', { key: 'npm-local' }, { idempotencyKey: 'form-1' });
    const req = http.expectOne('/api/v1/repositories');
    expect(req.request.headers.get('Idempotency-Key')).toBe('form-1');
    req.flush({ key: 'npm-local' }, { status: 201, statusText: 'Created', headers: { Location: '/api/v1/repositories/npm-local', ETag: '"1"' } });
    const r = await p;
    expect(r.status).toBe(201);
    expect(r.etag).toBe('"1"');
    expect(r.location).toBe('/api/v1/repositories/npm-local');
  });

  it('R-API-012 / R-API-013 a patch carries If-Match and the merge-patch media type', async () => {
    const { client, http } = setup();
    const p = client.patch('/api/v1/repositories/x', { description: null }, '"3"');
    const req = http.expectOne('/api/v1/repositories/x');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.headers.get('If-Match')).toBe('"3"');
    expect(req.request.headers.get('Content-Type')).toBe('application/merge-patch+json');
    req.flush({});
    await p;
  });

  it('R-API-010 a page request carries limit and the opaque cursor', async () => {
    const { client, http } = setup();
    const fetchPage = client.page<string>('/api/v1/groups', { sort: '-name', format: ['a', 'b'] });
    const p = fetchPage('abc', 50);
    const req = http.expectOne((r) => r.url === '/api/v1/groups');
    expect(req.request.params.get('cursor')).toBe('abc');
    expect(req.request.params.get('limit')).toBe('50');
    expect(req.request.params.getAll('format')).toEqual(['a', 'b']);
    req.flush({ items: ['x'], nextCursor: null });
    expect((await p).items).toEqual(['x']);
  });

  it('R-API-009 maps a problem+json answer to an ApiError with code, fields and request id', async () => {
    const { client, http } = setup();
    const p = client.post('/api/v1/repositories', {});
    http.expectOne('/api/v1/repositories').flush(
      {
        code: 'validation_failed',
        status: 422,
        requestId: 'rid-1',
        errors: [{ pointer: '/key', code: 'invalid_value', reason: 'key', detail: 'bad' }],
      },
      { status: 422, statusText: 'Unprocessable', headers: { 'Content-Type': 'application/problem+json' } },
    );
    const err = (await p.catch((e: unknown) => e)) as ApiError;
    expect(err).toBeInstanceOf(ApiError);
    expect(err.code).toBe('validation_failed');
    expect(err.requestId).toBe('rid-1');
    expect(err.fieldErrors.get('/key')?.detail).toBe('bad');
  });

  it('R-UI-042 keeps the highest own authz epoch and sends it as Quader-Authz-Min-Epoch', async () => {
    const { client, http, epoch } = setup();
    const w = client.put('/api/v1/permission-policies/p', {}, '"1"');
    http.expectOne('/api/v1/permission-policies/p').flush({}, { status: 200, statusText: 'OK', headers: { 'Quader-Authz-Epoch': '1842' } });
    await w;
    expect(epoch.value()).toBe(1842);

    const r = client.getJson('/api/v1/authz/me');
    const meReq = http.expectOne('/api/v1/authz/me');
    expect(meReq.request.headers.get('Quader-Authz-Min-Epoch')).toBe('1842');
    meReq.flush({});
    await r;
    epoch.note(5);
    expect(epoch.value()).toBe(1842);
  });

  it('R-UI-042 412 authz_epoch_unknown drops the epoch and repeats the GET without it', async () => {
    const { client, http, epoch } = setup();
    epoch.note(99);
    const p = client.getJson('/api/v1/authz/me');
    http
      .expectOne('/api/v1/authz/me')
      .flush({ code: 'authz_epoch_unknown' }, { status: 412, statusText: 'Precondition Failed' });
    await pass(0);
    const retry = http.expectOne('/api/v1/authz/me');
    expect(retry.request.headers.has('Quader-Authz-Min-Epoch')).toBe(false);
    retry.flush({ capabilities: [] });
    await p;
    expect(epoch.value()).toBeNull();
  });

  it('R-UI-042 a network error retries a GET once and then gives up', async () => {
    const { client, http } = setup();
    const p = client.getJson('/api/v1/system/info').catch((e: unknown) => e);
    http.expectOne('/api/v1/system/info').error(new ProgressEvent('error'));
    await pass(0);
    http.expectOne('/api/v1/system/info').error(new ProgressEvent('error'));
    const err = (await p) as ApiError;
    expect(err.status).toBe(0);
    expect(err.afterRetry).toBe(true);
  });

  it('R-UI-042 a POST without an idempotency key is not repeated after a network error', async () => {
    const { client, http } = setup();
    const p = client.post('/api/v1/users/bob/disable').catch((e: unknown) => e);
    http.expectOne('/api/v1/users/bob/disable').error(new ProgressEvent('error'));
    const err = (await p) as ApiError;
    expect(err.afterRetry).toBe(false);
    http.expectNone('/api/v1/users/bob/disable');
  });

  it('R-UI-042 a create with an idempotency key is repeated once with the same key', async () => {
    const { client, http } = setup();
    const p = client.post('/api/v1/repositories', {}, { idempotencyKey: 'k' });
    http.expectOne('/api/v1/repositories').error(new ProgressEvent('error'));
    await pass(0);
    const retry = http.expectOne('/api/v1/repositories');
    expect(retry.request.headers.get('Idempotency-Key')).toBe('k');
    retry.flush({}, { status: 201, statusText: 'Created' });
    expect((await p).status).toBe(201);
  });

  it('R-UI-042 a DELETE that answers 404 after a retry counts as done', async () => {
    const { client, http } = setup();
    const p = client.delete('/api/v1/groups/g');
    http.expectOne('/api/v1/groups/g').error(new ProgressEvent('error'));
    await pass(0);
    http.expectOne('/api/v1/groups/g').flush({ code: 'not_found' }, { status: 404, statusText: 'Not Found' });
    expect((await p).status).toBe(204);
  });

  it('R-UI-042 409 idempotency_in_progress waits Retry-After and repeats with the same key', async () => {
    const { client, http } = setup();
    const p = client.post('/api/v1/repositories', {}, { idempotencyKey: 'k' });
    http
      .expectOne('/api/v1/repositories')
      .flush({ code: 'idempotency_in_progress' }, { status: 409, statusText: 'Conflict', headers: { 'Retry-After': '2' } });
    await pass(1_999);
    http.expectNone('/api/v1/repositories');
    await pass(1);
    const retry = http.expectOne('/api/v1/repositories');
    expect(retry.request.headers.get('Idempotency-Key')).toBe('k');
    retry.flush({}, { status: 201, statusText: 'Created' });
    await p;
  });

  it('R-UI-042 a 429 on a GET retries once after Retry-After, a 429 on a POST is surfaced', async () => {
    const { client, http } = setup();
    const g = client.getJson('/api/v1/system/info');
    http.expectOne('/api/v1/system/info').flush({}, { status: 429, statusText: 'Too Many', headers: { 'Retry-After': '3' } });
    await pass(2_999);
    http.expectNone('/api/v1/system/info');
    await pass(1);
    http.expectOne('/api/v1/system/info').flush({});
    await g;

    const p = client.post('/api/v1/users/bob/disable').catch((e: unknown) => e);
    http.expectOne('/api/v1/users/bob/disable').flush({ code: 'rate_limited' }, { status: 429, statusText: 'Too Many', headers: { 'Retry-After': '7' } });
    const err = (await p) as ApiError;
    expect(err.retryAfterSeconds).toBe(7);
  });

  it('R-UI-097 a GET with noRetry surfaces its 429 at once, with Retry-After, and is not sent again', async () => {
    const { client, http } = setup();
    const g = client.getJson('/api/v1/search/suggestions', { params: { q: 'web' }, noRetry: true }).catch((e: unknown) => e);
    http.expectOne((r) => r.url === '/api/v1/search/suggestions').flush({ code: 'rate_limited' }, { status: 429, statusText: 'Too Many', headers: { 'Retry-After': '3' } });
    const err = (await g) as ApiError;
    expect(err.status).toBe(429);
    expect(err.retryAfterSeconds).toBe(3);
    // Past the wait it names, nothing is sent either.
    await pass(3_000);
    http.expectNone((r) => r.url === '/api/v1/search/suggestions');
  });

  it('R-UI-004 a 401 during use ends the session; a 401 of whoami does not', async () => {
    const { client, http, session } = setup();
    await session.load();
    expect(session.state()).toBe('authenticated');

    const probe = client.getJson('/api/v1/auth/whoami').catch(() => null);
    http.expectOne('/api/v1/auth/whoami').flush({ code: 'unauthenticated' }, { status: 401, statusText: 'Unauthorized' });
    await probe;
    expect(session.ended()).toBe(false);

    // A 401 that is not about the session (a token's code) ends nothing: its notice shows it as every failure.
    const token = client.getJson('/api/v1/repositories').catch((e: unknown) => e);
    http.expectOne('/api/v1/repositories').flush({ code: 'invalid_token' }, { status: 401, statusText: 'Unauthorized' });
    expect(((await token) as ApiError).signedOut).toBe(false);
    expect(session.ended()).toBe(false);

    const p = client.getJson('/api/v1/repositories').catch((e: unknown) => e);
    http.expectOne('/api/v1/repositories').flush({ code: 'unauthenticated' }, { status: 401, statusText: 'Unauthorized' });
    expect(((await p) as ApiError).signedOut).toBe(true);
    expect(session.ended()).toBe(true);
    expect(session.state()).toBe('unknown');
  });

  it('R-UI-004 the 401 of an endpoint that admits no request without a credential ends the session too', async () => {
    const { client, http, session } = setup();
    await session.load();
    const p = client.getJson('/api/v1/repositories').catch((e: unknown) => e);
    http.expectOne('/api/v1/repositories').flush({ code: 'credentials_required' }, { status: 401, statusText: 'Unauthorized' });
    expect(((await p) as ApiError).signedOut).toBe(true);
    expect(session.ended()).toBe(true);
  });

  it('R-UI-042 401 reauthentication_required asks for a recent sign-in and keeps the session', async () => {
    const { client, http, session } = setup();
    await session.load();
    const p = client.post('/api/v1/tokens', {}).catch(() => null);
    http.expectOne('/api/v1/tokens').flush({ code: 'reauthentication_required' }, { status: 401, statusText: 'Unauthorized' });
    await p;
    expect(session.reauthRequired()).toBe(true);
    expect(session.ended()).toBe(false);
    expect(session.state()).toBe('authenticated');
  });

  it('R-UI-005 a 403 drops the cached decisions but keeps the epoch', async () => {
    const { client, http, session, epoch } = setup();
    await session.load();
    const api = TestBed.inject(SessionApi) as FakeSessionApi;
    await session.check([{ repository: 'r', action: 'read' }]);
    epoch.note(7);
    const p = client.getJson('/api/v1/repositories').catch(() => null);
    http.expectOne('/api/v1/repositories').flush({ code: 'forbidden' }, { status: 403, statusText: 'Forbidden' });
    await p;
    await session.check([{ repository: 'r', action: 'read' }]);
    expect(api.checkCalls.length).toBe(2);
    expect(epoch.value()).toBe(7);
  });

  it('R-UI-216 a gateway\'s 502 keeps its call, time, headers and its error page as text; a credential parameter is named without its value', async () => {
    const { client, http } = setup();
    const before = Date.now();
    const p = client.getJson('/api/v1/projects/platform/repositories/npm-local', { params: { token: 'secret-1', page: 2 } }).catch((e: unknown) => e);
    const page = '<html><body><h1>502 Bad Gateway</h1>' + 'x'.repeat(5_000) + '</body></html>';
    http
      .expectOne((r) => r.url === '/api/v1/projects/platform/repositories/npm-local')
      .flush(page, { status: 502, statusText: '', headers: { 'Content-Type': 'text/html', 'X-Request-Id': 'rid-gw', Server: 'edge', 'Set-Cookie': 'a=b' } });
    const err = (await p) as ApiError;
    expect(err.status).toBe(502);
    expect(err.problem).toBeNull();
    expect(err.requestId).toBe('rid-gw');
    expect(err.answer.call).toEqual({ method: 'GET', path: '/api/v1/projects/platform/repositories/npm-local?token=[redacted]&page=2' });
    expect(err.answer.at.getTime()).toBeGreaterThanOrEqual(before);
    expect(err.answer.contentType).toBe('text/html');
    expect(err.answer.body?.length).toBe(4_000);
    expect(err.answer.body?.startsWith('<html><body><h1>502 Bad Gateway</h1>')).toBe(true);
    expect(err.answer.bodyLength).toBe(page.length);
    expect(err.answer.headers.map(([n]) => n)).toEqual(['content-type', 'x-request-id', 'server']);
    expect(err.answer.inRow).toBe(1);
    expect(err.isRead).toBe(true);
    expect(err.message).toBe('HTTP 502 Bad Gateway');
  });

  it('R-UI-216 a call that fails again counts its failures in a row; an answer ends the row', async () => {
    const { client, http } = setup();
    const fail = async (): Promise<ApiError> => {
      const p = client.getJson('/api/v1/system/info').catch((e: unknown) => e);
      http.expectOne('/api/v1/system/info').flush('', { status: 504, statusText: 'Gateway Timeout' });
      return (await p) as ApiError;
    };
    expect((await fail()).answer.inRow).toBe(1);
    expect((await fail()).answer.inRow).toBe(2);
    const ok = client.getJson('/api/v1/system/info');
    http.expectOne('/api/v1/system/info').flush({});
    await ok;
    expect((await fail()).answer.inRow).toBe(1);
  });

  it('R-UI-216 a problem document in a Blob is read', async () => {
    const { http } = setup();
    const blob = TestBed.inject(HttpClient)
      .get('/api/v1/repositories/x/files/a.tgz', { responseType: 'blob' })
      .toPromise()
      .catch((e: unknown) => e);
    http
      .expectOne('/api/v1/repositories/x/files/a.tgz')
      .flush(new Blob([JSON.stringify({ code: 'not_found', detail: 'No file a.tgz.', requestId: 'rid-b' })]), { status: 404, statusText: 'Not Found' });
    const missing = (await blob) as ApiError;
    expect(missing.code).toBe('not_found');
    expect(missing.requestId).toBe('rid-b');
    expect(missing.answer.body).toBeNull();
  });

  it('does not touch requests outside /api/v1/ and /auth/', async () => {
    const { client, http } = setup();
    const p = client.post('/somewhere/else', {}, { idempotencyKey: 'k' });
    const req = http.expectOne('/somewhere/else');
    expect(req.request.headers.has('Idempotency-Key')).toBe(false);
    req.flush({});
    await p;
  });
});
