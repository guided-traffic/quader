import { Page, expect } from '@playwright/test';
import { Schema, amend, answer, problem } from './answer';
import { at, failure, whoReads } from './downloads';
import { answerFailedRows, failedRowId } from './downloads-failed';
import { leaveRoutes } from './routes';
import { answerNpm, capsUrl, emptyLevel, hubCaps, levelsUrl, ollamaCaps, open, packageUrl, previewUrl, requestsUrl, tab, verdictsUrl } from './upstream';

/**
 * A failed download says why beyond the tab Downloads (api-and-ui.md R-UI-299): the tab Upstream's version row with the failure's
 * sentence and **Details**, which leads to the row on the tab Downloads, opened; the preview of a download whose versions the upstream
 * did not answer, its failure as stages; and a mirror's failed packages (R-REPO-086), each with its sentence, what the pass does with it
 * and its details on demand. Every answer is the browser's, in the form the API gives the session's reader: the render profile reaches
 * no upstream, and its remotes store no failure. Nothing is changed on the server. The controls are found by their place, so the
 * German pass walks them too.
 */

type Failure = Schema<'RemoteDownloadFailure'>;
type Exchange = Schema<'RemoteDownloadExchange'>;
type Version = Schema<'UpstreamVersion'>;

function exchange(over: Partial<Exchange>): Exchange {
  return { role: 'file', method: 'GET', address: '', status: 200, contentType: null, received: 0, expected: null, ms: 0, answeredHost: null, ...over };
}

/** The permission check of the page answers manage, as it does for a Maintainer of the repository. */
async function asManager(p: Page): Promise<void> {
  await p.route('**/api/v1/authz/check', (r) => {
    const { checks } = r.request().postDataJSON() as { checks: { action: string }[] };
    return amend<'PermissionCheckResponse'>(r, (body) => ({ ...body, results: body.results.map((x, n) => (checks[n]?.action === 'manage' ? { ...x, allowed: true } : x)) }));
  });
}

// ---- The tab Upstream: a version whose download failed ----

const allExceptBlocked: Schema<'DeliveryDecision'> = { delivered: true, decidedBy: { mode: 'allExceptBlocked' } };

function tag(version: string, over: Partial<Version> = {}): Version {
  return {
    version, published: null, size: null, unpackedSize: null, flags: [], platforms: [], digest: null, delivery: allExceptBlocked,
    stored: 'none', queued: null, request: null, contextWindow: '128K', inputs: ['text', 'image'], ...over,
  };
}

/**
 * muse-glimmer-1.5's tags with four failed downloads, each of another kind as the version row's failure carries it (its class and code):
 * the owner's model above Quader's layer bound (the tab Downloads' first row), a 503 of the upstream's blob store, a file whose digest
 * did not match and a tag the upstream does not have.
 */
function failedTags(): Version[] {
  const gguf = 18_556_700_761;
  const ollama = 'https://registry.ollama.ai/v2';
  return [
    tag('latest', { size: gguf, builds: [{ format: 'gguf', size: gguf }], stored: 'whole', digest: `sha256:${'5b1e0c42'.repeat(8)}` }),
    tag('30b-mlx-bf16', {
      sizeApprox: 63_000_000_000,
      builds: [{ format: 'mlx' }],
      failed: {
        id: failedRowId(1),
        at: at(-6),
        failure: failure({
          class: 'bound', step: 'parse', code: 'upstream_failed', status: 200, received: 316_007, at: at(-6),
          bound: { key: 'model_layers', limit: 10_000, value: 10_001, raisedBy: 'nobody' }, retry: { decision: 'none', reason: 'repeats', at: null },
          address: `${ollama}/library/muse-glimmer-1.5/manifests/30b-mlx-bf16`,
        }),
      },
    }),
    tag('30b-q8_0', {
      sizeApprox: 32_000_000_000,
      failed: {
        id: failedRowId(11),
        at: at(-14),
        failure: failure({ class: 'upstream_error', code: 'upstream_error', status: 503, at: at(-14), address: `${ollama}/library/muse-glimmer-1.5/blobs/sha256:${'9c4e1b07'.repeat(8)}` }),
      },
    }),
    tag('30b-q4_k_m', {
      size: gguf,
      builds: [{ format: 'gguf', size: gguf }],
      failed: {
        id: failedRowId(12),
        at: at(-40),
        failure: failure({ class: 'integrity', step: 'verify', code: 'upstream_integrity_mismatch', status: 200, at: at(-40), address: `${ollama}/library/muse-glimmer-1.5/blobs/sha256:${'2f7a0d61'.repeat(8)}` }),
      },
    }),
    tag('30b-thinking-fp16', {
      failed: {
        id: failedRowId(13),
        at: at(-90),
        failure: failure({ class: 'upstream_not_found', code: 'not_found', status: 404, at: at(-90), address: `${ollama}/library/muse-glimmer-1.5/manifests/30b-thinking-fp16` }),
      },
    }),
    tag('30b-nvfp4', { sizeApprox: 19_542_400_873, builds: [{ format: 'mlx' }] }),
  ];
}

/**
 * An Ollama remote's tab Upstream with muse-glimmer-1.5 looked up: each failed tag says why in its cache column, with **Details**; then
 * **Details** of the model above the layer bound followed to the tab Downloads, the package's rows listed and that row opened to its
 * stages (`?name=…&row=…`).
 */
export async function* upstreamVersionFailedWalk(p: Page): AsyncGenerator<string> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, ollamaCaps));
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(verdictsUrl, (r) => answer<'UpstreamVulnerabilities'>(r, { notCovered: true, versions: [] }));
  await p.route(packageUrl, (r) => {
    const versions = failedTags();
    return answer<'UpstreamPackage'>(r, {
      mayDownload: true, askedVersion: null, partial: false, commitTags: 0, displayName: null, name: 'library/muse-glimmer-1.5', description: '', tags: {},
      delivery: allExceptBlocked, stored: 'partial', request: null, versions, total: versions.length, nextCursor: null, done: true, note: null,
    });
  });
  await open(p, '?name=muse-glimmer-1.5');
  const why = p.locator(`${tab} [data-testid="upstream-version-why"]`);
  await expect(why).toHaveCount(4);
  yield '';
  // Details of the model above the bound: the tab Downloads with the package's rows, that row opened.
  await answerFailedRows(p);
  await why.first().locator('a').click();
  await expect(p.locator('main quader-remote-downloads .collapse-region.open [data-testid="download-stages"]')).toBeVisible();
  await p.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'details';
  await leaveRoutes(p);
}

// ---- The preview of a download: the upstream did not answer its versions ----

const cdnError =
  '<html>\r\n<head><title>502 Bad Gateway</title></head>\r\n<body>\r\n<center><h1>502 Bad Gateway</h1></center>\r\n' +
  '<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n';

/** The problem `POST …/downloads/preview` answers when the upstream's versions could not be read (R-CUR-036): 502 with `failure`. */
function previewRefusal(name: string): Schema<'Problem'> & { readonly failure: Failure } {
  const address = `https://registry.npmjs.org/${name}`;
  const f = failure({
    class: 'upstream_error',
    side: 'upstream',
    step: 'status',
    code: 'upstream_error',
    address,
    status: 502,
    excerpt: cdnError,
    trace: '7d1e5a0c3b9f4e2d8a6c1b0f9e8d7c6b',
    exchanges: [exchange({ role: 'plan', address, status: 502, contentType: 'text/html', received: 155, ms: 30_004, answeredHost: 'registry.npmjs.org' })],
    detail: 'The upstream registry.npmjs.org answered with an error (status 502). A later attempt may succeed.',
    attempt: 0,
    at: at(0),
  });
  const { earlier: _earlier, stages: _stages, ...one } = f;
  return {
    type: '/api/v1/problems/upstream_error',
    title: 'Bad Gateway',
    status: 502,
    code: 'upstream_error',
    detail: "The upstream's answer could not be read for the catalogue.",
    failure: one as Failure,
  };
}

/**
 * The npm remote's tab Upstream with **Download every version** of a package asked while registry.npmjs.org answered 502: the dialog's
 * error notice says why in a sentence and shows the request's stages; then the failed stage's last exchange unfolded.
 */
export async function* downloadPreviewFailedWalk(p: Page): AsyncGenerator<string> {
  await answerNpm(p);
  await asManager(p);
  await p.route(previewUrl, (r) => problem(r, previewRefusal('gitlab-ai-provider')));
  await open(p, '?name=gitlab-ai-provider');
  await p.locator(`${tab} [data-testid="upstream-download-every"]`).first().click();
  const dialog = p.locator('quader-download-preview-dialog');
  const stages = dialog.locator('[data-testid="preview-stages"]');
  await expect(stages).toBeVisible();
  yield '';
  await stages.locator('quader-technical-details button').first().click();
  const exchange = stages.locator('quader-technical-details .collapse-region.open');
  await expect(exchange).toBeVisible();
  await p.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  await exchange.scrollIntoViewIfNeeded();
  yield 'exchange';
  await p.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await leaveRoutes(p);
}

/** The preview's refusal is the walk's state, not a failure. */
export const downloadPreviewFailedExpected = [
  { match: /^POST \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/downloads\/preview answered 502$/, why: 'the walk answers an upstream that did not answer the versions to render the preview\'s failure' },
];

// ---- A mirror's failed packages ----

const npmBusy =
  '<!DOCTYPE html><html><head><title>registry.npmjs.org | 503: Service temporarily unavailable</title></head><body><h1>Service ' +
  'temporarily unavailable</h1><p>Ray ID: 8f2a6c1d9e3b4a70 &bull; Performance &amp; security by Cloudflare</p></body></html>';

function tarball(name: string, version: string): string {
  const base = name.split('/').at(-1);
  return `${name}/-/${base}-${version}.tgz`;
}

/**
 * A mirror's failed packages as `GET …/mirror/failures` answers them, the latest first (R-REPO-086): a 503 whose attempts are spent, a
 * package document above Quader's bound that every attempt would refuse, a tarball whose digest did not match, an answer that ended
 * early; each failure in a row's failure's form without stages and earlier attempts. What the upstream wrote stays in them:
 * the walk's reader manages the repository.
 */
export function mirrorFailureItems(): Schema<'MirrorFailure'>[] {
  const registry = 'https://registry.npmjs.org';
  const of = (f: Failure): Failure => {
    const { earlier: _earlier, stages: _stages, ...one } = f;
    return one as Failure;
  };
  const pad = tarball('left-pad', '1.3.0');
  const types = '@types/node';
  const stream = tarball('event-stream', '4.0.1');
  const ky = tarball('ky', '1.7.4');
  return [
    {
      name: 'left-pad',
      attempts: 3,
      permanent: false,
      at: at(-4),
      failure: of(failure({
        class: 'upstream_error', step: 'status', code: 'upstream_error', file: pad, address: `${registry}/${pad}`, status: 503, excerpt: npmBusy,
        retry: { decision: 'none', reason: 'attempts_spent', at: null }, trace: '4bf92f3577b34da6a3ce929d0e0e4736', attempt: 3, at: at(-4),
        exchanges: [exchange({ address: `${registry}/${pad}`, status: 503, contentType: 'text/html', received: 238, ms: 1_412, answeredHost: 'registry.npmjs.org' })],
        detail: 'The upstream registry.npmjs.org answered with an error (status 503). A later attempt may succeed.',
      })),
    },
    {
      name: types,
      attempts: 1,
      permanent: true,
      at: at(-11),
      failure: of(failure({
        class: 'bound', side: 'quader', step: 'parse', code: 'upstream_failed', address: `${registry}/@types%2fnode`, status: 200, received: 71_303_168,
        bound: { key: 'json_document_bytes', limit: 67_108_864, value: 71_303_168, raisedBy: 'nobody' },
        retry: { decision: 'none', reason: 'repeats', at: null }, trace: '0af7651916cd43dd8448eb211c80319c', at: at(-11),
        exchanges: [exchange({ role: 'plan', address: `${registry}/@types%2fnode`, contentType: 'application/json', received: 71_303_168, ms: 6_208 })],
        detail: 'Quader does not take this: a JSON document of the upstream is 68 MiB, more than the 64 MiB it reads. No setting raises this limit. Another attempt ends the same.',
      })),
    },
    {
      name: 'event-stream',
      attempts: 3,
      permanent: false,
      at: at(-19),
      failure: of(failure({
        class: 'integrity', step: 'verify', code: 'upstream_integrity_mismatch', file: stream, address: `${registry}/${stream}`, status: 200, received: 8_514, expected: 8_514,
        retry: { decision: 'none', reason: 'attempts_spent', at: null }, trace: '5f8e2d1c0b9a48776655443322110ffe', attempt: 3, at: at(-19),
        exchanges: [exchange({ address: `${registry}/${stream}`, contentType: 'application/octet-stream', received: 8_514, expected: 8_514, ms: 96 })],
        detail: 'The file failed its integrity check: its sha512 does not match the one the package document names.',
      })),
    },
    {
      name: 'ky',
      attempts: 3,
      permanent: false,
      at: at(-70),
      failure: of(failure({
        class: 'network', side: 'connection', step: 'body', code: 'upstream_body_short', file: ky, address: `${registry}/${ky}`, status: 200, received: 4_096, expected: 51_740,
        retry: { decision: 'none', reason: 'attempts_spent', at: null }, trace: '9a3c5e7f1b2d4f6a8c0e2a4c6e8a0c2e', attempt: 3, at: at(-70),
        exchanges: [exchange({ address: `${registry}/${ky}`, contentType: 'application/octet-stream', received: 4_096, expected: 51_740, ms: 2_870 })],
        detail: 'The upstream registry.npmjs.org ended its answer after 4096 of 51740 bytes.',
      })),
    },
  ];
}

/**
 * An OCI remote of an internal registry that is no preset, at a namespace it does not have (R-CUR-009, Q-CUR-332): the sentence names
 * the registry's host to who manages the repository or reads its configuration, and says "The upstream" to any other reader, as the
 * API answers each (Q-CUR-325). The screen renders as an administrator and as a Reader.
 */
export async function* upstreamUnknownHostWalk(p: Page): AsyncGenerator<string> {
  await p.unrouteAll({ behavior: 'ignoreErrors' });
  const who = await whoReads(p);
  const host = who.manager || who.config ? 'registry.internal.example:8443' : null;
  await p.route(capsUrl, (r) => answer<'UpstreamCatalogue'>(r, { ...hubCaps, searchHint: null, guide: null, hosts: [] }));
  await p.route(requestsUrl, (r) => answer<'DeliveryRequestPage'>(r, { items: [], nextCursor: null }));
  await p.route(levelsUrl, (r) =>
    answer<'UpstreamLevelPage'>(r, { ...emptyLevel, unknown: { upstream: host, rule: null, forbidden: null, suggestion: null } }),
  );
  await open(p, '?level=team-tools');
  await expect(p.locator(`${tab} quader-empty-state`)).toContainText(host ?? /The upstream|Der Upstream/);
  yield '';
  await leaveRoutes(p);
}
