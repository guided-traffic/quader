import { Page, expect } from '@playwright/test';
import { amend } from './answer';
import { Api, expectStatus } from './seed';

/*
 * The named outbound proxies (repositories-and-proxy.md R-REPO-037, api-and-ui.md Q-UI-2080, Q-UI-2081), through the API as the
 * break-glass account: two proxies that are the default of nothing and that no remote names, so that nothing the profile fetches goes
 * through an address that does not answer. The walk of the list shows them as defaults and in use in the browser. A run of the seed
 * that finds a proxy leaves it as it is.
 */

/** The proxy the editor's renders open: a user, a password and hosts that bypass it. */
export const gatewayProxy = 'partner-gateway';

const proxies = [
  { name: 'corp-egress', proxyUrl: 'http://egress.corp.example:3128', username: 'quader', password: { value: 'proxy-' + 'render' } },
  {
    name: gatewayProxy,
    proxyUrl: 'https://gateway.partner.example:8443',
    username: 'artifacts',
    password: { value: 'gateway-' + 'render' },
    bypassHosts: ['*.internal.example', 'registry.partner.example'],
  },
] as const;

export async function seedOutboundProxies(admin: Api): Promise<void> {
  for (const p of proxies) await expectStatus(await admin.post('/api/v1/system/outbound-proxies', p), [201, 409], `outbound proxy ${p.name}`);
}

/** The list as seeded, then with the defaults set and remotes that name the gateway, answered in the browser. */
export async function* proxyList(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-data-table tbody tr').first()).toBeVisible();
  yield '';
  const list = '**/api/v1/system/outbound-proxies';
  await page.route(list, (r) =>
    amend<'OutboundProxyList'>(r, (body) => ({
      items: body.items.map((p) =>
        p.name === gatewayProxy
          ? { ...p, defaultScopes: ['system'], repositories: ['web-frontend/npmjs', 'platform/maven-central'] }
          : { ...p, defaultScopes: ['repositories'] },
      ),
    })),
  );
  await page.reload();
  await expect(page.locator('main quader-data-table tbody tr').first()).toBeVisible();
  yield 'defaults';
  await page.unroute(list);
}

/** The editor of the gateway: its details open with the hosts that bypass it. */
export async function* proxyEditor(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main form.proxy-editor')).toBeVisible();
  await expect(page.locator('main textarea[name="bypassHosts"]')).toBeVisible();
  yield '';
}
