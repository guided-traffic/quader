import { APIRequestContext, Page } from '@playwright/test';
import { answeredInBrowser } from './routes';

/*
 * A screen's write that the server carries out fails the screen. The seed is the one writer of the renders: the workers render
 * the screens side by side, and a walk that stored or deleted something changed what another screen, rendered at the same moment, shows.
 * The issuer the assistant's fill saved stood in the list of issuers and in its documentation shot (2026-12-20). A walk answers the acts
 * it pictures in the browser (answer.ts).
 */

const WRITES = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

/** An operation that takes a write's method and changes nothing another screen shows. */
interface Question {
  readonly match: RegExp;
  /** Only with `dryRun: true` in the body. */
  readonly dryRun?: true;
  readonly why: string;
}

const NOTHING_SHOWN: readonly Question[] = [
  { match: /^POST \/api\/v1\/authz\/(check|explain|validate-policy|validate-token-scope)$/, why: 'evaluates a permission, a policy or a scope and stores nothing' },
  {
    match: /^POST \/api\/v1\/(projects\/[^/]+\/)?ci\/issuers\/[^/]+\/(evaluate|conditions:from-pick)$/,
    why: 'a dry run of the mappings with typed claims, and a pick as a condition: issues and stores nothing (R-CI-019, R-CI-038)',
  },
  { match: /^POST \/api\/v1\/endpoints\/[^/]+\/check-exposure$/, why: 'what an unsaved exposure rule would show: reads the stored rules and stores nothing (R-EP-016)' },
  {
    match: /^POST \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/delivery-rules\/check$/,
    why: "the decision of a remote's delivery rules on a name: reads the stored rules and writes nothing (R-CUR-006); a VS Code extension's page asks it per member (R-VSX-025)",
  },
  { match: /^POST \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/upstream\/vulnerabilities$/, why: 'the verdicts of versions not stored: fetches and writes nothing (R-CUR-009)' },
  { match: /^POST \/api\/v1\/(projects\/[^/]+\/repositories\/[^/]+\/)?cleanup-rules\/preview$/, why: 'what an unsaved rule would select: stores nothing, writes no event (Q-STOR-554)' },
  {
    match: /^POST \/api\/v1\/(content\/copy|projects\/[^/]+\/repositories\/[^/]+\/packages\/.+\/versions\/[^/]+\/copy)$/,
    dryRun: true,
    why: 'the report of a copy whose transaction is rolled back (R-STOR-019)',
  },
  {
    match: /^POST \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/links\/[^/]+\/reveal$/,
    why: 'shows a live link again to its creator: a POST, so that no GET answer carries a credential',
  },
  {
    match: /^POST \/api\/v1\/auth\/device\/verify$/,
    why: "finds the device login of a typed code and gives it a new public ID: the walk's own login (cli-login.ts), which no list shows",
  },
];

/** Whether a body sent as JSON asks for a dry run. */
function isDryRun(body: unknown): boolean {
  try {
    const value = (typeof body === 'string' ? JSON.parse(body) : body) as { dryRun?: unknown } | null | undefined;
    return value?.dryRun === true;
  } catch {
    return false;
  }
}

/** `METHOD /path` of a write to one of `origins`, or null for a read, another host and one of {@link NOTHING_SHOWN}. */
function writeLine(method: string, url: string, body: unknown, origins: readonly string[]): string | null {
  const u = new URL(url, origins[0]);
  if (!WRITES.has(method.toUpperCase()) || !origins.includes(u.origin)) return null;
  const line = `${method.toUpperCase()} ${u.pathname}`;
  return NOTHING_SHOWN.some((q) => q.match.test(line) && (!q.dryRun || isDryRun(body))) ? null : line;
}

/** How long the judgement waits for the answer of a write still open when the screen ends; one without an answer by then counts as sent. */
const OPEN_MS = 5_000;

/** One write sent: its line, how it was sent, and its status (null when it failed, or its answer never came). */
interface Write {
  readonly line: string;
  readonly how: string;
  readonly status: Promise<number | null>;
  readonly inBrowser: () => Promise<boolean>;
}

/**
 * Watches the pages of the page's context and the context's request client (the walks' `Api.of(page.context().request)`) for writes to
 * the installation at `origins` (its address first, its Bastion's after). The returned judgement, asked once the screen has ended,
 * answers one line for each write the server carried out. It is made at the end, not as an answer arrives: only then is it known whether
 * a handler's answer was taken (routes.ts), and a write sent by the last act may still be open.
 */
export function watchWrites(page: Page, origins: readonly string[]): () => Promise<string[]> {
  const writes: Write[] = [];
  const context = page.context();
  context.on('request', (request) => {
    const line = writeLine(request.method(), request.url(), request.postData(), origins);
    if (line === null) return;
    const status = request.response().then((r) => r?.status() ?? null, () => null);
    writes.push({ line, how: 'the page', status, inBrowser: () => answeredInBrowser(request) });
  });
  const client: APIRequestContext = context.request;
  const fetch = client.fetch.bind(client);
  client.fetch = (urlOrRequest, options) => {
    const named = typeof urlOrRequest === 'string';
    const body = options?.data ?? (named ? null : urlOrRequest.postData());
    const line = writeLine(options?.method ?? (named ? 'GET' : urlOrRequest.method()), named ? urlOrRequest : urlOrRequest.url(), body, origins);
    const sent = fetch(urlOrRequest, options);
    if (line !== null) writes.push({ line, how: 'the walk, through the API', status: sent.then((r) => r.status(), () => null), inBrowser: async () => false });
    return sent;
  };
  return async () => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const late = new Promise<null>((resolve) => (timer = setTimeout(() => resolve(null), OPEN_MS)));
    const reached = async (w: Write): Promise<string | null> => {
      const status = await Promise.race([w.status, late]);
      // A refusal (4xx, 5xx) changed nothing; a walk that meets one on purpose names it in the screen's `expected`.
      if ((status !== null && status >= 400) || (await Promise.race([w.inBrowser(), late]))) return null;
      const how = status === null ? `${w.how}, without an answer` : w.how;
      return `${w.line} reached the server (${how}): the seed is the renders' one writer, a walk answers its acts in the browser`;
    };
    const lines = await Promise.all(writes.map(reached));
    clearTimeout(timer);
    return [...new Set(lines.filter((l) => l !== null))];
  };
}
