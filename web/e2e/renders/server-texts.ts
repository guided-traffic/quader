import { Locator, Page, expect } from '@playwright/test';
import { Schema, answer, read } from './answer';
import { mirrorFailureItems } from './downloads-why';
import { ciIssuer, mainProject } from './seed';
import { changeAnswer, reloadWith } from './reload';
import { settleAct } from './settle';
import { TestResult, exchange, failedTest, passedTest, testStream } from './upstream-test';

/**
 * The failures a server reports, each where a screen says it (R-UI-214, Q-UI-1080): the screen's own sentence from the code, and the
 * server's English text folded under **Technical details**, opened in the picture. The seed's installation fails at none of them (no
 * upstream, no CI issuer and no Valkey fails in the profile), so each walk answers the failing state in the browser from the real
 * answer and saves nothing. The controls are found by their place, never by their words: every screen here is in the German pass,
 * whose check `english` finds a server's English sentence shown as the page's own (layout.ts).
 */

/** The time `minutes` from now, RFC 3339. */
function at(minutes: number): string {
  return new Date(Date.now() + minutes * 60_000).toISOString();
}

/** Opens every **Technical details** inside `scope`, each once the one before it stands still. */
async function openDetails(page: Page, scope: Locator): Promise<void> {
  const toggles = scope.locator('quader-technical-details button.inline-toggle');
  await expect(toggles.first()).toBeVisible();
  for (const toggle of await toggles.all()) {
    await toggle.click();
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    // A fold that opens moves the next one down: its click waits for the end of it.
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  }
}

/**
 * A remote repository's settings (`npmjs`): a save that the server answers with two warnings, said in the screen's words above the
 * form (R-REPO-008); then **Test connection** of its upstream failed at the stage TLS on an untrusted certificate, the reason in words
 * and the client's message folded under it (R-REPO-064, R-UI-288). The save is answered in the browser with the stored document: nothing
 * is written.
 */
export async function* remoteSettingsFailures(page: Page): AsyncGenerator<string> {
  const repo = `**/api/v1/projects/${mainProject}/repositories/npmjs`;
  await expect(page.locator('main form.top #f-description')).toBeVisible();
  await page.route(repo, async (route) => {
    if (route.request().method() !== 'PATCH') return route.fallback();
    const res = await route.fetch({ method: 'GET', postData: undefined });
    const body = await read<'Repository'>(res);
    const warnings: Schema<'RepositoryWarning'>[] = [
      { code: 'plain_http_upstream', pointer: '/remote/url', detail: 'the upstream is reached over plain http: credentials and content cross the network unprotected' },
      {
        code: 'public_populates_remote',
        pointer: '/visibility/artifacts',
        detail: 'A request without a credential at this installation fills the cache of this repository: its cacheFillAction is read. Through a Bastion it never does. Set it to deploy to let only a deploying caller fill it.',
      },
    ];
    await answer<'Repository'>(route, { ...body, warnings }, { response: res });
  });
  await page.locator('main form.top #f-description').fill('The public npm registry, cached for the web team.');
  await page.locator('main form.top button[type="submit"]').click();
  await expect(page.locator('main .settings > p.banner-warning')).toHaveCount(2);
  yield 'saved-warnings';
  await page.unroute(repo);
  const upstream = page.locator('main quader-upstream-settings');
  const asked = 'https://registry.npm.example-company.com/-/ping';
  const untrusted = failedTest(
    passedTest({ asked, format: { probePath: '-/ping' } }),
    'tls',
    'certificate_unknown_authority',
    'tls: failed to verify certificate: x509: certificate signed by unknown authority',
    { facts: [{ name: 'names', value: 'registry.npm.example-company.com' }, { name: 'issuer', value: 'Example Company Root CA' }, { name: 'notAfter', value: '2027-06-30' }, { name: 'trustStore', value: 'system' }] },
  );
  await page.route('**/upstream-tests', (route) => testStream(route, untrusted));
  await upstream.locator('.test button').click();
  // The facts of the test stand without a click (Q-UI-1226).
  await expect(upstream.locator('[data-stage="tls"] [data-testid="connection-test-reason"]')).toBeVisible();
  yield 'test-failed';
  await page.unroute('**/upstream-tests');
}

/**
 * A well-known registry of the project `upstream` (Debian): **Test connection** failed at the stage TCP on a refused connection, the
 * reason in words and the client's message folded (R-REPO-064, R-UI-192, R-UI-288).
 */
export async function* registryTestFailure(page: Page): AsyncGenerator<string> {
  const test = page.locator('main form .actions button[type="button"]').first();
  await expect(test).toBeVisible();
  // The saved registry is tested at its own address (`…/upstream-test`), a changed one at the project's (`…/upstream-tests`).
  const tests = (url: URL): boolean => /\/upstream-tests?$/.test(url.pathname);
  const refused = failedTest(
    passedTest({ asked: 'https://deb.debian.org/debian/dists/stable/InRelease' }),
    'tcp',
    'connection_refused',
    'dial tcp 151.101.2.132:443: connect: connection refused',
    { facts: [{ name: 'failedFirst', value: '151.101.2.132:443' }] },
  );
  await page.route(tests, (route) => testStream(route, refused));
  await test.click();
  await expect(page.locator('main [data-stage="tcp"] [data-testid="connection-test-reason"]')).toBeVisible();
  yield 'test-failed';
  await page.unroute(tests);
}

/** Docker Hub's token service as the test names it, with its answer to the login (none: not asked). */
const hubLogin = (login: string | null): Record<string, string> => ({
  tokenService: 'auth.docker.io',
  realm: 'https://auth.docker.io/token',
  service: 'registry.docker.io',
  tokenServiceAllowed: 'yes',
  extraHost: 'auth.docker.io',
  receivesCredential: 'yes',
  ...(login ? { login } : {}),
});

/** The test of Docker Hub's registry, whose probe the registry answers 401 with its challenge (R-REPO-024, R-REPO-064). */
const HUB = 'https://registry-1.docker.io/v2/';
const hubTest = (credential: string, login: Record<string, string>): TestResult =>
  passedTest({ asked: HUB, status: '401 Unauthorized', credential, login, format: { probePath: 'v2/', contentType: 'application/json' } });

/**
 * **Test connection** of an upstream registry (Docker Hub), each answer a person meets, in stages with what each learned (R-UI-288,
 * Q-UI-1226): the owner's case first, an account the token service accepted, then the registry without an account, a
 * refused account, the upstream's own error with its answer folded open, a name that does not resolve and a token service on a host
 * the registry may not reach. Answered by the route, so no registry is contacted.
 */
export async function* registryTests(page: Page): AsyncGenerator<string> {
  const test = page.locator('main form .actions button[type="button"]').first();
  await expect(test).toBeVisible();
  const tests = (url: URL): boolean => /\/upstream-tests?$/.test(url.pathname);
  const challenge = { 'Content-Type': 'application/json', 'Www-Authenticate': 'Bearer realm="https://auth.docker.io/token",service="registry.docker.io"' };
  const answers: [string, TestResult][] = [
    ['accepted', hubTest('basic', hubLogin('200 OK'))],
    ['anonymous', hubTest('none', hubLogin(null))],
    [
      'refused',
      failedTest(hubTest('basic', hubLogin('401 Unauthorized')), 'credential', 'credential_refused', 'the token service on auth.docker.io refused the credential: 401 Unauthorized', {
        exchange: exchange('https://auth.docker.io/token?service=', 401, { 'Content-Type': 'application/json' }, '{"details":"incorrect username or password"}'),
      }),
    ],
    [
      'upstream-error',
      failedTest(hubTest('basic', {}), 'http', 'upstream_server_error', `GET ${HUB} answered 502 Bad Gateway`, {
        facts: [{ name: 'request', value: `GET ${HUB}` }, { name: 'status', value: '502 Bad Gateway' }, { name: 'protocol', value: 'HTTP/1.1' }, { name: 'server', value: 'nginx' }],
        exchange: exchange(
          HUB,
          502,
          { 'Content-Type': 'text/html', Server: 'nginx' },
          '<html>\r\n<head><title>502 Bad Gateway</title></head>\r\n<body>\r\n<center><h1>502 Bad Gateway</h1></center>\r\n<hr><center>nginx</center>\r\n</body>\r\n</html>\r\n',
        ),
      }),
    ],
    [
      'dns',
      failedTest(hubTest('none', {}), 'dns', 'name_not_found', 'lookup registry-1.docker.io: no such host', {
        facts: [{ name: 'name', value: 'registry-1.docker.io' }],
      }),
    ],
    [
      'token-foreign',
      failedTest(
        hubTest('none', {
          tokenService: 'gitlab.example-company.com',
          realm: 'https://gitlab.example-company.com/jwt/auth',
          service: 'container_registry',
          tokenServiceAllowed: 'no',
        }),
        'credential',
        'token_service_not_allowed',
        "the registry's token service is on gitlab.example-company.com, which is neither the upstream nor one of the repository's further hosts; Quader did not ask it",
        { exchange: exchange(HUB, 401, { ...challenge, 'Www-Authenticate': 'Bearer realm="https://gitlab.example-company.com/jwt/auth",service="container_registry"' }, '{"errors":[{"code":"UNAUTHORIZED","message":"authentication required"}]}') },
      ),
    ],
  ];
  for (const [state, result] of answers) {
    await page.route(tests, (route) => testStream(route, result));
    await test.click();
    await expect(page.locator('main [data-testid="connection-test-copy"]')).toBeVisible();
    if (state === 'upstream-error') await openDetails(page, page.locator('main [data-stage="http"]'));
    yield `test-${state}`;
    await page.unroute(tests);
  }
}

/**
 * The claim tester of the seed's CI issuer: a dry run answered as one that matches no mapping, with the failure in words and its
 * reason folded, a mapping looked at whose failed condition's sentence is folded, and two warnings in the screen's words
 * (R-CI-019, R-CI-010). The seed's issuer has no mapping, so the dry run's answer is the browser's.
 */
export async function* claimTesterFailure(page: Page): AsyncGenerator<string> {
  const evaluate = `**/api/v1/ci/issuers/${ciIssuer}/evaluate`;
  await page.route(evaluate, (route) =>
    answer<'CiEvaluateResult'>(route, {
      selected: [],
      // claimGroups is always part of the answer (R-CI-024): the tester reads it whether a mapping matched or not.
      claimGroups: [],
      failure: 'no_matching_mapping',
      detail: 'No mapping of the issuer matches these claims.',
      trace: [
        {
          tier: 'system',
          mapping: 'web-frontend-release',
          matched: false,
          contributes: false,
          failedLeaf: '/match/all/1',
          detail: 'ref_protected equals true: value false',
          leaves: [
            { pointer: '/match/all/0', claim: 'project_id', operator: 'equals', expected: ['4711'], actual: ['4711'], absent: false, passed: true },
            { pointer: '/match/all/1', claim: 'ref_protected', operator: 'equals', expected: ['true'], actual: ['false'], absent: false, passed: false },
          ],
        },
      ],
      warnings: [
        { code: 'scope_policy_grants_not_checked', pointer: '/scope', names: ['delete:web-frontend/npm-internal'], detail: 'the scope asks for delete:web-frontend/npm-internal, which only a listed policy or group may give; the dry run reads no policy and took the item as held' },
        { code: 'mutable_user_claim', pointer: '/match/all/2', names: ['user_login'], detail: 'a condition on user_login: GitLab users can change it' },
      ],
    }),
  );
  await page.locator('main .row-actions button.btn-default').click();
  await expect(page.locator('main #ci-t-claims')).not.toHaveValue('');
  await page.locator('main .row-actions button.btn-confirm').click();
  await expect(page.locator('main [data-testid="ci-test-failure"]')).toBeVisible();
  await openDetails(page, page.locator('main'));
  yield 'failed';
  await page.unroute(evaluate);
}

/** The keys tab of the seed's CI issuer whose last fetch failed: the class and the status in words, the stored line folded (R-CI-003). */
export async function* issuerKeysFailure(page: Page): AsyncGenerator<string> {
  await reloadWith<'CiKeyStatus'>(page, `**/api/v1/ci/issuers/${ciIssuer}/keys`, (b) => ({
    ...b,
    lastError: 'http_status status=502 host=gitlab.renders.invalid',
    lastErrorAt: at(-7),
  }));
  // The line's facts stand without a click (Q-UI-1227).
  await expect(page.locator('main [data-testid="key-error-facts"]')).toBeVisible();
  yield 'failed';
  await page.unroute(`**/api/v1/ci/issuers/${ciIssuer}/keys`);
}

/** The list of CI issuers, the seed's issuer with a failed key fetch said in words (R-CI-003, R-UI-035). */
export async function* issuerListFailure(page: Page): AsyncGenerator<string> {
  await reloadWith<'CiIssuerList'>(page, '**/api/v1/ci/issuers', (b) => ({
    ...b,
    items: b.items.map((i) => ({
      ...i,
      keys: { usable: 0, ignored: 0, fetchedAt: null, lastError: 'tls_verification_failed host=gitlab.renders.invalid', lastErrorAt: at(-3) },
    })),
  }));
  await expect(page.locator('main td .bad').first()).toBeVisible();
  yield 'failed';
  await page.unroute('**/api/v1/ci/issuers');
}

/**
 * A failed job of every ending and two that wait for the object store (R-UI-038): the reason in words, the attempt or the tries, and the
 * handler's text folded, opened for the first.
 */
export async function* jobsFailures(page: Page): AsyncGenerator<string> {
  const job = (over: Partial<Schema<'Job'>>): Schema<'Job'> => ({
    id: crypto.randomUUID(),
    kind: 'vuln-sync',
    state: 'failed',
    replica: 'quader-worker-7c9f8d6b5-x2kqp',
    enqueuedAt: at(-50),
    startedAt: at(-49),
    finishedAt: at(-45),
    attempt: 3,
    maxAttempts: 3,
    progress: null,
    result: null,
    triggeredBy: null,
    target: null,
    href: '/api/v1/system/jobs/x',
    error: null,
    ...over,
  });
  const failed = [
    job({
      error: {
        code: 'attempts_exhausted',
        detail: 'the archive is not a valid zip archive: entry "MAL-2026-16369.json" is larger than the limit of 4 MiB (vulnerabilities.osv.max_record_bytes)',
        attempt: 3,
      },
    }),
    job({ kind: 'mirror-pass', state: 'queued', finishedAt: null, attempt: 1, error: { code: 'job_timeout', detail: 'the pass ran past its 30 minutes', attempt: 1 } }),
    job({ kind: 'gc', state: 'cancelled', attempt: 1, error: { code: 'cancelled' } }),
    job({
      kind: 'deb-index',
      state: 'queued',
      replica: null,
      finishedAt: null,
      attempt: 0,
      maxAttempts: 5,
      error: {
        code: 'waiting_for_store',
        reason: 'store_full',
        detail:
          'quota_exceeded: The object store of connection "default" refuses the write because it is full or over its quota (XMinioStorageFull); nothing was stored. An administrator of the installation has to free space in the store or raise its quota.',
        since: new Date(Date.now() - 42 * 60_000).toISOString(),
        tries: 6,
      },
    }),
    job({
      kind: 'conda-index',
      state: 'queued',
      replica: null,
      finishedAt: null,
      attempt: 0,
      maxAttempts: 5,
      error: {
        code: 'waiting_for_store',
        reason: 'store_unavailable',
        detail: 'object_store_unavailable: the object store is unavailable; retry',
        since: new Date(Date.now() - 20_000).toISOString(),
        tries: 1,
      },
    }),
  ];
  failed[0]!.href = `/api/v1/system/jobs/${failed[0]!.id}`;
  // The failed jobs head the first page only, which stays a page long: the list reads its pages again while a job is active
  // (R-UI-213), and the same jobs added to its second read too stood twice in it (CI run 46532639225, NG0955).
  await reloadWith<'JobList'>(page, '**/api/v1/system/jobs?**', (b, url) => {
    const items = b.items;
    if (url.searchParams.has('cursor')) return b;
    return { ...b, items: [...failed, ...items].slice(0, Number(url.searchParams.get('limit') ?? items.length + failed.length)) };
  });
  const first = page.locator('main tbody tr').first();
  await openDetails(page, first);
  yield 'failed';
  await page.unroute('**/api/v1/system/jobs?**');
}

/** **Settings › Malware scanning** with a signature database whose update fails: the title from the code, the task's text folded (R-MAL-023). */
export async function* malwareDatabaseFailure(page: Page): AsyncGenerator<string> {
  const settings = '**/api/v1/malware/settings';
  await reloadWith<'MalwareSettings'>(page, settings, (b) => ({
    ...b,
    database: {
      ...b.database,
      lastError: {
        code: 'database_missing',
        detail: 'The repository ops/clamav-db holds no main.cvd, daily.cvd or bytecode.cvd at its root.',
        at: at(-25),
        failures: 12,
      },
    },
  }));
  await openDetails(page, page.locator('main [data-testid="malware-db-error"]'));
  yield 'failed';
  await page.unroute(settings);
}

/** **Advisory sources** with a source whose last run failed on a known code and one on a code the screen does not know (R-VULN-022). */
export async function* advisorySourceFailures(page: Page): AsyncGenerator<string> {
  const sources = '**/api/v1/vulnerabilities/sources';
  await reloadWith<'VulnerabilitySourceList'>(page, sources, (b) => ({
    ...b,
    items: b.items.map((s, i) =>
      i === 0
        ? {
            ...s,
            failures: 2,
            lastError: {
              type: '/api/v1/problems/archive_limit',
              code: 'archive_limit',
              status: 502,
              title: 'The archive crosses a limit.',
              detail: 'the archive is not a valid zip archive: entry "MAL-2026-16369.json" is larger than the limit of 4 MiB',
            },
          }
        : i === 1
          ? { ...s, failures: 1, lastError: { type: '/api/v1/problems/upstream_changed', code: 'upstream_changed', status: 502, title: 'The source changed.', detail: 'the source answered 418 to the request of the index' } }
          : s,
    ),
  }));
  await openDetails(page, page.locator('main quader-data-table tbody tr').first());
  yield 'failed';
  await page.unroute(sources);
}

/**
 * **Settings › Signatures**, the public root's last refresh failed: the screen's sentence, the task's text folded (R-SIG-036); then the
 * root and npm's keys out of use since a restore, also after a failed refresh and where none runs (R-SIG-017).
 */
export async function* signatureRootFailure(page: Page): AsyncGenerator<string> {
  const settings = '**/api/v1/signatures/settings';
  await reloadWith<'SignatureSettings'>(page, settings, (b) => ({
    ...b,
    trustRoot: {
      source: 'refreshed',
      refresh: true,
      fetchedAt: at(-3 * 1440),
      checkedAt: at(-26 * 60),
      tufVersion: 171,
      heldRootVersion: null,
      heldNpmKeysVersion: null,
      lastError: 'tuf: fetching timestamp.json from https://tuf-repo-cdn.sigstore.dev: dial tcp: i/o timeout',
      lastErrorAt: at(-120),
    },
  }));
  const section = page.locator('main quader-disclosure').filter({ has: page.locator('[data-testid="signature-root"]') });
  const toggle = section.locator('button.toggle').first();
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  // The opening section moves its Technical details: their press waits for it (Q-UI-2584).
  await settleAct(page);
  await openDetails(page, section.locator('[data-testid="signature-root"]'));
  yield 'failed';
  // After a restore whose backup is from before the versions 172 and 173: both documents out of use, the section closed, then open; then
  // with a refresh that failed since; then in an installation that runs no refresh, the public root alone.
  const held = (change: Partial<Schema<'SignatureTrustRoot'>>) =>
    reloadWith<'SignatureSettings'>(page, settings, (b) => ({
      ...b,
      trustRoot: {
        source: 'refreshed',
        refresh: true,
        fetchedAt: at(-3 * 1440),
        checkedAt: at(-26 * 60),
        tufVersion: 171,
        heldRootVersion: 173,
        heldNpmKeysVersion: 172,
        lastError: null,
        lastErrorAt: null,
        ...change,
      },
    }));
  const open = async (): Promise<void> => {
    await toggle.click();
    await expect(section.locator('[data-testid="signature-root-held"]')).toBeVisible();
    await settleAct(page);
  };
  await held({});
  await toggle.scrollIntoViewIfNeeded();
  yield 'held-closed';
  await open();
  yield 'held';
  await held({ lastError: 'tuf: fetching timestamp.json from https://tuf-repo-cdn.sigstore.dev: dial tcp: i/o timeout', lastErrorAt: at(-25) });
  await open();
  yield 'held-failed';
  await held({ source: 'release', refresh: false, checkedAt: null, tufVersion: 166, heldNpmKeysVersion: null });
  await open();
  yield 'held-no-refresh';
  await page.unroute(settings);
}

/**
 * The section Mirror of the remote `npmjs` stored as a mirror whose passes fail: the reason of the last error in words with the pass's
 * message and code folded, and a last complete pass whose discovery did not see everything, the format's note folded (R-UI-021).
 */
export async function* mirrorFailure(page: Page): AsyncGenerator<string> {
  const repo = `**/api/v1/projects/${mainProject}/repositories/npmjs`;
  const status: Schema<'MirrorStatus'> = {
    mode: 'mirror',
    state: 'failing',
    nextPassAt: at(40),
    lastFullPassAt: at(-3 * 1440),
    pass: null,
    lastCompletePass: {
      kind: 'full',
      method: 'listing',
      outcome: 'partial',
      startedAt: at(-3 * 1440),
      finishedAt: at(-3 * 1440 + 52),
      packages: 9874,
      packagesFailed: 126,
      itemsStored: 41210,
      bytesStored: 9_126_805_504,
      discoveryComplete: false,
      discoveryNote: 'the upstream search stops at 10000 results; the names past it are not discovered',
    },
    errors: {
      consecutiveFailures: 4,
      lastAt: at(-35),
      lastCode: 'upstream_unavailable',
      lastMessage: 'registry.npmjs.org did not answer within 30 s (3 attempts)',
    },
    rateLimit: { waits: 0, waitSeconds: 0, lastAt: null, lastStatus: null, until: null },
    bound: { reached: null, at: null, maxBytes: null, usedBytes: 9_126_805_504 },
    versionsSkipped: 0,
  };
  await page.route(`${repo}/mirror`, (route) => answer<'MirrorStatus'>(route, status));
  // The pass's failed packages, the latest first, a page of 126 (R-REPO-086).
  await page.route(`${repo}/mirror/failures*`, (route) => answer<'MirrorFailurePage'>(route, { items: mirrorFailureItems(), nextCursor: 'bW9yZQ' }));
  await changeAnswer<'Repository'>(page, repo, (body) => ({ ...body, remote: body.remote && { ...body.remote, mode: 'mirror' } }));
  await page.reload();
  await page.waitForLoadState('networkidle');
  const section = page.locator('main quader-disclosure').filter({ has: page.locator('quader-mirror-settings') });
  const toggle = section.locator('button.toggle').first();
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(section.locator('[data-testid="mirror-error"]')).toBeVisible();
  await expect(section.locator('[data-testid="mirror-failures"] > li')).toHaveCount(4);
  // The opening section moves its Technical details: their press waits for it (Q-UI-2584).
  await settleAct(page);
  await openDetails(page, section.locator('quader-mirror-status'));
  yield 'failed';
  await page.unroute(`${repo}/mirror/failures*`);
  await page.unroute(`${repo}/mirror`);
  await page.unroute(repo);
}

/** A version's invalid signature with the verifier's note, which the entry's Technical details hold (R-SIG-035). */
export async function* signatureNote(page: Page): AsyncGenerator<string> {
  const report = '**/api/v1/packages/*/versions/*/signatures';
  const note = 'the signature does not verify with the certificate of the bundle: crypto/ecdsa: verification error';
  await reloadWith<'SignatureVersionReport'>(page, report, (b) => ({
    ...b,
    repositories: b.repositories.map((r) => ({
      ...r,
      signatures: (r.signatures ?? []).map((s, i) => (i === 0 ? { ...s, detail: note } : s)),
    })),
  }));
  for (const fold of await page.locator('main quader-signature-report quader-disclosure button.inline-toggle').all()) {
    await fold.click();
    await expect(fold).toHaveAttribute('aria-expanded', 'true');
    // A fold that opens moves the next one down: its click waits for the end of it.
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  }
  await expect(page.locator('main [data-testid="signature-note"]').first()).toBeVisible();
  yield 'note';
  await page.unroute(report);
}

/**
 * **System status** with Valkey degraded on the profile's replica (R-OPS-003): the reason in words on the card and in the replica's
 * row, and the client's own text, which names an address, folded in the row.
 */
export async function* valkeyDegraded(page: Page): AsyncGenerator<string> {
  await changeAnswer<'SystemInfo'>(page, '**/api/v1/system/info', (b) => ({ ...b, valkey: { ...b.valkey, degradedReplicas: 1 } }));
  await reloadWith<'ReplicaList'>(page, '**/api/v1/system/replicas', (b) => ({
    ...b,
    items: b.items.map((r) => ({
      ...r,
      degraded: ['valkey'],
      valkey: r.valkey && {
        ...r.valkey,
        state: 'degraded',
        reasonCode: 'probe_failed',
        reason: 'probe failed: dial tcp 10.42.3.17:6379: i/o timeout',
      },
    })),
  }));
  await openDetails(page, page.locator('main'));
  yield 'valkey-degraded';
  await page.unroute('**/api/v1/system/replicas');
  await page.unroute('**/api/v1/system/info');
}

/**
 * **System status** in the two production modes of Valkey (R-HA-056): behind a primary endpoint the card names the mode and no
 * Sentinel, in Sentinel mode it names the primary name and the configured Sentinels. The profile runs one instance (standalone).
 */
export async function* valkeyModes(page: Page): AsyncGenerator<string> {
  const info = '**/api/v1/system/info';
  await reloadWith<'SystemInfo'>(page, info, (b) => ({ ...b, valkey: { ...b.valkey, mode: 'endpoint', primaryName: '', sentinels: 0 } }));
  // walk-words: the mode as the server names it, which the page shows as it is in either language.
  await expect(page.locator('main').getByText('endpoint', { exact: true })).toBeVisible();
  yield 'valkey-endpoint';
  await reloadWith<'SystemInfo'>(page, info, (b) => ({ ...b, valkey: { ...b.valkey, mode: 'sentinel', primaryName: 'quader', sentinels: 3 } }));
  await expect(page.locator('main').getByText('quader', { exact: true })).toBeVisible();
  yield 'valkey-sentinel';
  await page.unroute(info);
}
