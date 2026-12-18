import { Response } from '@playwright/test';

/**
 * The failure of a screen whose call the server passed on to a host outside this machine (Q-UI-2381), or null for any other answer.
 *
 * A quader that make ui-renders starts refuses every address but loopback (`UI_LOOPBACK_ONLY` of deploy/ui-dev/config.sh): a call of a
 * screen that no walk answers in the browser and that the server would pass on to a remote's upstream is answered at once with 502 and
 * the problem code `egress_denied`, instead of reading the public registry or waiting for it (`repository-npm-upstream-readme`, CI run
 * 50255785821: its lookup of lodash went to registry.npmjs.org). The tab Upstream expects a 502 of its calls (`upstreamExpected`), so
 * the answer is told by its code, and the screen fails whatever it expects, naming the call; the egress check after the pass
 * (web/scripts/render-egress.mjs) names the upstream's address, also of a call the page did not see answered.
 */
export async function egressDenied(response: Response): Promise<string | null> {
  if (response.status() !== 502) return null;
  const body: unknown = await response.json().catch(() => null);
  if (typeof body !== 'object' || body === null) return null;
  const { code, detail } = body as { code?: unknown; detail?: unknown };
  if (code !== 'egress_denied') return null;
  const url = new URL(response.url());
  const said = typeof detail === 'string' ? ` (${detail.slice(0, 200)})` : '';
  return `${response.request().method()} ${url.pathname}${url.search} answered 502 egress_denied${said}: no walk answered it in the browser, and the server asked a host outside this machine`;
}
