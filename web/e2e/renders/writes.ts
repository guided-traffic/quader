import { APIRequestContext, Page } from '@playwright/test';
import { answeredInBrowser } from './routes';

/*
 * A screen's write that the server carries out fails the screen. The seed is the one writer of the renders: the workers render
 * the screens side by side, and a walk that stored or deleted something changed what another screen, rendered at the same moment, shows.
 * The issuer the assistant's fill saved stood in the list of issuers and in its documentation shot (lander gate 62, 2026-12-20). A walk
 * answers the acts it pictures in the browser (answer.ts), as the token form and the mappings' saves did before.
 */

const WRITES = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

/** The operations that take a write's method and change nothing another screen shows, each with its reason. */
export const NOTHING_SHOWN: readonly { readonly match: RegExp; readonly why: string }[] = [
  { match: /^POST \/api\/v1\/authz\/(check|explain|validate-policy|validate-token-scope)$/, why: 'evaluates a permission, a policy or a scope and stores nothing' },
  {
    match: /^POST \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/links\/[^/]+\/reveal$/,
    why: 'shows a live link again to its creator: a POST, so that no GET answer carries a credential',
  },
  {
    match: /^POST \/api\/v1\/auth\/device\/verify$/,
    why: "finds the device login of a typed code and gives it a new public ID: the walk's own login (cli-login.ts), which no list shows",
  },
];

/** `METHOD /path` of a write, or null for a read or one of {@link NOTHING_SHOWN}. */
function writeLine(method: string, url: string, origin: string): string | null {
  const u = new URL(url, origin);
  if (!WRITES.has(method.toUpperCase()) || u.origin !== origin) return null;
  const line = `${method.toUpperCase()} ${u.pathname}`;
  return NOTHING_SHOWN.some((r) => r.match.test(line)) ? null : line;
}

/**
 * Watches the page and its context's request client (the walks' `Api.of(page.context().request)`) for a write to the installation that
 * the browser did not answer, and answers the failures of the screen: one line for each such write, with how it was sent.
 */
export function watchWrites(page: Page, origin: string): () => string[] {
  const seen = new Set<string>();
  const say = (line: string, how: string): void => {
    seen.add(`${line} reached the server (${how}): the seed is the renders' one writer, a walk answers its acts in the browser`);
  };
  // A refusal (4xx, 5xx) changed nothing; a walk that meets one on purpose names it in the screen's `expected`.
  page.on('response', (r) => {
    const request = r.request();
    const line = writeLine(request.method(), request.url(), origin);
    if (line !== null && r.status() < 400 && !answeredInBrowser(request)) say(line, 'the page');
  });
  page.on('requestfailed', (request) => {
    const line = writeLine(request.method(), request.url(), origin);
    if (line !== null && !answeredInBrowser(request)) say(line, 'the page, without an answer');
  });
  const client: APIRequestContext = page.context().request;
  const fetch = client.fetch.bind(client);
  client.fetch = async (urlOrRequest, options) => {
    const method = options?.method ?? (typeof urlOrRequest === 'string' ? 'GET' : urlOrRequest.method());
    const line = writeLine(method, typeof urlOrRequest === 'string' ? urlOrRequest : urlOrRequest.url(), origin);
    const res = await fetch(urlOrRequest, options);
    if (line !== null && res.status() < 400) say(line, 'the walk, through the API');
    return res;
  };
  return () => [...seen];
}
