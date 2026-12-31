import { Page } from '@playwright/test';
import { Schema, Schemas, amend } from './answer';
import { settleLoad } from './settle';

/** The addresses a change holds for: a pattern of Playwright's, or a function of the address (a path whatever its query). */
type Addresses = string | ((url: URL) => boolean);

/** The change of an answer of the schema `K`: the members to set, or a function of the server's body and the address it answers. */
export type ReloadChange<K extends keyof Schemas> = Partial<Schema<K>> | ((body: Schema<K>, url: URL) => Schema<K>);

/**
 * Changes the server's own answer to a GET of the app's API from now on, in the browser, without loading the page again: for an answer
 * the page reads later (a section that opens), or one of several a `reloadWith` follows. A write of the same address goes past it.
 */
export async function changeAnswer<K extends keyof Schemas = never>(page: Page, url: Addresses, change: ReloadChange<NoInfer<K>>): Promise<void> {
  await page.unroute(url);
  await page.route(url, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    await amend<K>(route, typeof change === 'function' ? (body) => change(body, new URL(route.request().url())) : change);
  });
}

/**
 * The same, and the page loaded again so that it reads the changed answer: a state of a screen that the seed's database cannot hold.
 * Whether the caller may read it stays the server's. The page stands still when this ends, as after a screen's first load.
 */
export async function reloadWith<K extends keyof Schemas = never>(page: Page, url: Addresses, change: ReloadChange<NoInfer<K>>): Promise<void> {
  await changeAnswer<K>(page, url, change);
  const answered = page.waitForResponse(typeof url === 'string' ? url : (r) => r.request().method() === 'GET' && url(new URL(r.url())));
  await page.reload();
  await answered;
  await settleLoad(page);
}
