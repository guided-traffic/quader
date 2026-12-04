import { Page, Route, expect } from '@playwright/test';

/*
 * Connected accounts at CI providers in the renders (R-UI-280, R-AUTH-047): the profile declares no provider connection and runs no
 * provider, so a connect cannot happen there. As the ClamAV walks do, the walks answer the screens' reads in the browser with what the
 * API answers once a user connected accounts: one account at GitHub through the app, one at GitLab through the app without access in
 * this sign-in, one at Forgejo with a pasted token. The times count from the render's clock.
 */

const HOUR = 3_600_000;
const iso = (msFromNow: number): string => new Date(Date.now() + msFromNow).toISOString().replace(/\.\d{3}Z$/, 'Z');

interface Account {
  readonly id: string;
  readonly provider: string;
  readonly kind: string;
  readonly webUrl: string;
  readonly providerAccountId: string;
  readonly login: string;
  readonly how: 'app' | 'token';
  readonly connectedAt: string;
  readonly lastUsedAt: string | null;
  readonly activeUntil: string | null;
  readonly sessions: number;
  readonly revocable: boolean;
  readonly revokePage: string;
}

function accounts(): Account[] {
  return [
    {
      id: '0193a8c0-0000-7000-8000-00000000a001', provider: 'github', kind: 'github', webUrl: 'https://github.com', providerAccountId: '583231',
      login: 'sam-builds', how: 'app', connectedAt: iso(-2 * HOUR), lastUsedAt: iso(-HOUR), activeUntil: iso(6 * HOUR), sessions: 1,
      revocable: true, revokePage: 'https://github.com/settings/apps/authorizations',
    },
    {
      id: '0193a8c0-0000-7000-8000-00000000a002', provider: 'gitlab-corp', kind: 'gitlab', webUrl: 'https://gitlab.example.com',
      providerAccountId: '4711', login: 'sam.berger', how: 'app', connectedAt: iso(-26 * HOUR), lastUsedAt: null, activeUntil: null, sessions: 0,
      revocable: true, revokePage: 'https://gitlab.example.com/-/user_settings/applications',
    },
    {
      id: '0193a8c0-0000-7000-8000-00000000a003', provider: 'codeberg', kind: 'forgejo', webUrl: 'https://codeberg.org', providerAccountId: '90210',
      login: 'sam', how: 'token', connectedAt: iso(-30 * 60_000), lastUsedAt: iso(-20 * 60_000), activeUntil: iso(7 * HOUR), sessions: 1,
      revocable: false, revokePage: 'https://codeberg.org/user/settings/applications',
    },
  ];
}

const offer = {
  offered: true,
  items: [
    { name: 'github', kind: 'github', webUrl: 'https://github.com', connect: 'app', startUrl: '/auth/connect/github/start', revocable: true, revokePage: 'https://github.com/settings/apps/authorizations' },
    { name: 'gitlab-corp', kind: 'gitlab', webUrl: 'https://gitlab.example.com', connect: 'app', startUrl: '/auth/connect/gitlab-corp/start', revocable: true, revokePage: 'https://gitlab.example.com/-/user_settings/applications' },
    { name: 'bitbucket', kind: 'bitbucket', webUrl: 'https://bitbucket.org', connect: 'app', startUrl: '/auth/connect/bitbucket/start', revocable: false, revokePage: 'https://bitbucket.org/account/settings/app-authorizations/' },
    { name: 'codeberg', kind: 'forgejo', webUrl: 'https://codeberg.org', connect: 'token', startUrl: null, revocable: false, revokePage: 'https://codeberg.org/user/settings/applications' },
  ],
};

const json = (route: Route, body: unknown): Promise<void> =>
  route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });

/** Answers the user's reads with `count` of the three accounts, then loads the page again. */
async function answer(page: Page, count: number): Promise<void> {
  await page.route('**/api/v1/users/me/ci-providers', (route) => json(route, offer));
  await page.route('**/api/v1/users/me/ci-accounts', (route) => json(route, { items: accounts().slice(0, count) }));
  await page.reload();
  await expect(page.locator('main quader-data-table').first()).toBeVisible();
  await expect(page.locator('main [data-testid="connect-app"]').first()).toBeVisible();
}

/** No account: the empty state above the providers to connect at. */
export async function* accountsNone(page: Page): AsyncGenerator<string> {
  await answer(page, 0);
  yield '';
}

/** One account, active in this sign-in, and its Disconnect dialog (the access is revoked at GitHub now). */
export async function* accountsOne(page: Page): AsyncGenerator<string> {
  await answer(page, 1);
  yield '';
  await page.locator('main td.actions button').first().click();
  await expect(page.getByRole('dialog')).toBeVisible();
  yield 'disconnect';
}

/**
 * Three accounts (through an app with and without access in this sign-in, a pasted token), the Disconnect dialog of the pasted token,
 * which links the provider's page, and the dialog that takes a pasted token.
 */
export async function* accountsThree(page: Page): AsyncGenerator<string> {
  await answer(page, 3);
  yield '';
  await page.locator('main td.actions button').nth(2).click();
  await expect(page.getByRole('dialog')).toBeVisible();
  yield 'disconnect-token';
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await page.locator('main [data-testid="connect-token"]').click();
  await expect(page.getByRole('dialog').locator('input[type="password"]')).toBeVisible();
  yield 'paste';
}

/** The page a connect returned to, with its outcome. */
export async function* accountsOutcome(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/users/me/ci-providers', (route) => json(route, offer));
  await page.route('**/api/v1/users/me/ci-accounts', (route) => json(route, { items: accounts().slice(0, 1) }));
  await page.goto('/ui/user-settings/connected-accounts?connect=connected&provider=github');
  await expect(page.locator('main [data-testid="connect-outcome"]')).toBeVisible();
  yield '';
  await page.goto('/ui/user-settings/connected-accounts?connect=failed&provider=gitlab-corp');
  await expect(page.locator('main [data-testid="connect-outcome"]')).toBeVisible();
  yield 'failed';
}

/** A user's accounts on the user's page of the admin area, with an administrator's Disconnect dialog. */
export async function* userAccounts(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/users/*/ci-accounts', (route) =>
    json(route, { items: accounts().map((a) => ({ ...a, activeUntil: null })) }),
  );
  await page.reload();
  const section = page.locator('main quader-user-ci-accounts');
  await expect(section.locator('quader-data-table')).toBeVisible();
  await section.scrollIntoViewIfNeeded();
  yield '';
  await section.locator('td.actions button').first().click();
  await expect(page.getByRole('dialog')).toBeVisible();
  yield 'disconnect';
}

/** The provider connections of the CI identity area, read-only, with the callback URLs. */
export async function* providerConnections(page: Page): AsyncGenerator<string> {
  const base = new URL(page.url()).origin;
  await page.route('**/api/v1/ci/providers', (route) =>
    json(route, {
      items: [
        { name: 'bitbucket', kind: 'bitbucket', webUrl: 'https://bitbucket.org', apiUrl: 'https://api.bitbucket.org/2.0', clientId: 'Xb8cQk2rT4mN', connect: 'app', callbackUrl: `${base}/auth/connect/bitbucket/callback`, revocable: false, caBundleRef: null, useOutboundProxy: false, accounts: 0, source: 'configuration' },
        { name: 'codeberg', kind: 'forgejo', webUrl: 'https://codeberg.org', apiUrl: 'https://codeberg.org/api/v1', clientId: null, connect: 'token', callbackUrl: `${base}/auth/connect/codeberg/callback`, revocable: false, caBundleRef: null, useOutboundProxy: false, accounts: 4, source: 'configuration' },
        { name: 'github', kind: 'github', webUrl: 'https://github.com', apiUrl: 'https://api.github.com', clientId: 'Iv23liQuaderApp01', connect: 'app', callbackUrl: `${base}/auth/connect/github/callback`, revocable: true, caBundleRef: null, useOutboundProxy: false, accounts: 17, source: 'configuration' },
        { name: 'gitlab-corp', kind: 'gitlab', webUrl: 'https://gitlab.example.com', apiUrl: 'https://gitlab.example.com/api/v4', clientId: '3f6a1c9e0b2d4e5f8a7c6b5d4e3f2a1b0c9d8e7f6a5b4c3d2e1f0a9b8c7d6e5f', connect: 'app', callbackUrl: `${base}/auth/connect/gitlab-corp/callback`, revocable: true, caBundleRef: 'file:/etc/quader/gitlab-ca.pem', useOutboundProxy: true, accounts: 9, source: 'configuration' },
      ],
    }),
  );
  await page.reload();
  await expect(page.locator('main quader-ci-provider-list quader-data-table tbody tr').first()).toBeVisible();
  yield 'listed';
}
