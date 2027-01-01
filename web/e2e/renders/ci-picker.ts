import { Page, expect } from '@playwright/test';
import { Problem, Schema, amend, answer, problem } from './answer';
import { bitbucketIssuer, ciIssuer, githubIssuer } from './seed';
import { settleAct } from './settle';

/*
 * The pipeline picker in the renders (R-UI-281, R-CI-038): the profile declares no provider connection and runs no provider, so the
 * walks answer the picker's reads in the browser with what a provider shows a user of a mid-sized company: two organizations and the
 * user's own account, their repositories, the branches of one with two of them protected, its environments. Each issuer of the seed
 * browses its own CI system's provider: the GitHub issuer at GitHub, the GitLab issuer at GitLab, the Bitbucket issuer at Bitbucket.
 * Only the issuer's `browseProvider` is added in the browser (the render database has no connection it could name); the condition of
 * every pick is the server's own.
 */


const HOUR = 3_600_000;
const iso = (msFromNow: number): string => new Date(Date.now() + msFromNow).toISOString().replace(/\.\d{3}Z$/, 'Z');

interface Provider {
  readonly name: string;
  readonly kind: Schema<'CiProviderKind'>;
  readonly webUrl: string;
  readonly login: string;
}

export const githubProvider: Provider = { name: 'github', kind: 'github', webUrl: 'https://github.com', login: 'sam-builds' };
const gitlabProvider: Provider = { name: 'gitlab-corp', kind: 'gitlab', webUrl: 'https://gitlab.example.com', login: 'sam.berger' };
const bitbucketProvider: Provider = { name: 'bitbucket', kind: 'bitbucket', webUrl: 'https://bitbucket.org', login: 'sam-berger' };

const tenants: Schema<'CiBrowseTenant'>[] = [
  { id: '81234567', name: 'acme-corp', kind: 'organization', key: '51234001:acme-corp' },
  { id: '81234890', name: 'acme-labs', kind: 'organization', key: '51234002:acme-labs' },
  { id: '583231', name: 'sam-builds', kind: 'user', key: '51234003:sam-builds' },
];
const repositories: Schema<'CiBrowseRepository'>[] = [
  { id: '702113845', path: 'acme-corp/payments-api', key: 'acme-corp/payments-api', private: true, defaultBranch: 'main' },
  { id: '702113911', path: 'acme-corp/payments-worker', key: 'acme-corp/payments-worker', private: true, defaultBranch: 'main' },
  { id: '688042517', path: 'acme-corp/web-frontend', key: 'acme-corp/web-frontend', private: true, defaultBranch: 'main' },
  { id: '688042966', path: 'acme-corp/design-system', key: 'acme-corp/design-system', private: false, defaultBranch: 'main' },
  { id: '659921004', path: 'acme-corp/infra-terraform', key: 'acme-corp/infra-terraform', private: true, defaultBranch: 'main' },
];
const branches: Schema<'CiBrowseBranch'>[] = [
  { name: 'main', protected: true },
  { name: 'release/2026.12', protected: true },
  { name: 'feature/checkout-redesign', protected: false },
  { name: 'renovate/node-24.x', protected: false },
];
const environments: Schema<'CiBrowseEnvironment'>[] = [{ name: 'production' }, { name: 'staging' }, { name: 'review-checkout-redesign' }];

const glTenants: Schema<'CiBrowseTenant'>[] = [
  { id: '4711', name: 'acme/customer-portal', kind: 'group', key: 'group:4711' },
  { id: '4712', name: 'acme/customer-portal/backend', kind: 'group', key: 'group:4712' },
  { id: '90', name: 'sam.berger', kind: 'user', key: 'user:sam.berger' },
];
const glRepositories: Schema<'CiBrowseRepository'>[] = [
  { id: '4242', path: 'acme/customer-portal/web-frontend', key: '4242', private: true, defaultBranch: 'main' },
  { id: '4243', path: 'acme/customer-portal/api-gateway', key: '4243', private: true, defaultBranch: 'main' },
];

const bbWorkspace: Schema<'CiBrowseTenant'>[] = [{ id: '{a5f1c0de-7c2b-4e1a-9f3d-5b8e2a91c4d7}', name: 'acme', kind: 'workspace', key: 'acme' }];
const bbRepositories: Schema<'CiBrowseRepository'>[] = [
  { id: '{3b3a2ea5-9d72-4e8c-b56f-7f1f4cbd3c4a}', path: 'acme/portal-cli', key: 'acme/portal-cli', private: true, defaultBranch: 'main' },
  { id: '{9e0c8b60-4f34-4f0d-9a87-1a2b3c4d5e6f}', path: 'acme/portal-web', key: 'acme/portal-web', private: true, defaultBranch: 'main' },
];
const bbBranches: Schema<'CiBrowseBranch'>[] = [
  { name: 'main', protected: null },
  { name: 'develop', protected: null },
];

/** One page of a list: the matches of `q` by `name`, two pages of three. */
function pageOf<T>(url: URL, list: readonly T[], name: (t: T) => string): { items: T[]; next: string | null } {
  const q = (url.searchParams.get('q') ?? '').toLowerCase();
  const found = list.filter((t) => name(t).toLowerCase().includes(q));
  const from = Number(url.searchParams.get('cursor') ?? '0') || 0;
  return { items: found.slice(from, from + 3), next: from + 3 < found.length ? String(from + 3) : null };
}

interface Options {
  readonly provider: Provider;
  /** The account holds no access in this sign-in. */
  readonly inactive?: boolean;
  /** The tenants' answer refused, as the provider refuses it. */
  readonly refuse?: Problem;
  readonly bitbucket?: boolean;
  readonly gitlab?: boolean;
}

/** Answers the reads of the picker in the browser: the connection, the user's account and the provider's lists. */
export async function answerPicker(page: Page, o: Options): Promise<void> {
  const p = o.provider;
  await page.route('**/api/v1/users/me/ci-providers', (route) =>
    answer<'CiProviderChoices'>(route, {
      offered: true,
      items: [{ name: p.name, kind: p.kind, webUrl: p.webUrl, connect: 'app', startUrl: `/auth/connect/${p.name}/start?key=of-this-session`, revocable: p.kind !== 'bitbucket', revokePage: `${p.webUrl}/settings` }],
    }),
  );
  await page.route('**/api/v1/users/me/ci-accounts', (route) =>
    answer<'ConnectedAccountList'>(route, {
      items: [
        {
          id: '0193a8c0-0000-7000-8000-00000000a001', provider: p.name, kind: p.kind, webUrl: p.webUrl, providerAccountId: '583231', login: p.login,
          how: 'app', connectedAt: iso(-2 * HOUR), lastUsedAt: iso(-HOUR), activeUntil: o.inactive ? null : iso(6 * HOUR), sessions: o.inactive ? 0 : 1,
          revocable: p.kind !== 'bitbucket', revokePage: `${p.webUrl}/settings`,
        },
      ],
    }),
  );
  await page.route('**/api/v1/users/me/ci-accounts/*/browse/**', (route) => {
    const url = new URL(route.request().url());
    const list = url.pathname.split('/').pop();
    if (list === 'tenants' && o.refuse) return problem(route, o.refuse);
    switch (list) {
      case 'tenants':
        return answer<'CiBrowseTenantPage'>(route, pageOf(url, o.bitbucket ? bbWorkspace : o.gitlab ? glTenants : tenants, (t) => t.name));
      case 'repositories':
        return answer<'CiBrowseRepositoryPage'>(route, pageOf(url, o.bitbucket ? bbRepositories : o.gitlab ? glRepositories : repositories, (r) => r.path));
      case 'branches':
        return answer<'CiBrowseBranchPage'>(route, pageOf(url, o.bitbucket ? bbBranches : branches, (b) => b.name));
      default:
        return answer<'CiBrowseEnvironmentPage'>(route, pageOf(url, o.bitbucket ? [] : environments, (e) => e.name));
    }
  });
}

/** An issuer of the seed answered with the connection its picker browses with: the render database holds no connection to name. */
async function withPicker(page: Page, issuer: string, connection: string): Promise<void> {
  await page.route(`**/api/v1/ci/issuers/${issuer}`, (route) => amend<'CiIssuer'>(route, { browseProvider: connection }));
}

const dialog = (page: Page) => page.getByRole('dialog');
const step = (page: Page, i: number) => dialog(page).locator('quader-ci-pick-field').nth(i);

/** Opens a step's list (typing `text` into it) and waits for its answer. */
export async function openStep(page: Page, i: number, text = ''): Promise<void> {
  const input = step(page, i).locator('input');
  await input.click();
  if (text) await input.pressSequentially(text);
  // The list's popup is open and has its answer: rows, "nothing of that name", or the failure (an empty listbox has no height).
  await expect(page.locator('quader-ci-pick-field .popup')).toBeVisible();
  await expect(page.locator('[role="listbox"][aria-busy="true"]')).toHaveCount(0);
}

export async function takeOption(page: Page, name: string): Promise<void> {
  await page.locator('[role="option"]', { has: page.locator('.primary', { hasText: name }) }).first().click();
  await expect(page.locator('quader-ci-pick-field .popup')).toHaveCount(0);
}

async function openPicker(page: Page): Promise<void> {
  await page.locator('main [data-testid="ci-pick"]').click();
  await expect(dialog(page)).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/**
 * A new mapping of the GitHub Actions issuer picked at GitHub: the editor with **Pick from GitHub…**; the organizations; a search of the
 * repositories with **Show more**; the branches with two protected; the pick with its environment and the sentence of what it pins; the
 * condition it fills, each ID with its repository's path.
 */
export async function* pickerSteps(page: Page): AsyncGenerator<string> {
  await withPicker(page, githubIssuer, githubProvider.name);
  await answerPicker(page, { provider: githubProvider });
  await page.reload();
  await expect(page.locator('main [data-testid="ci-pick"]')).toBeVisible();
  yield '';
  await openPicker(page);
  await openStep(page, 0);
  yield 'tenants';
  await takeOption(page, 'acme-corp');
  await openStep(page, 1, 'pay');
  yield 'repositories';
  await takeOption(page, 'acme-corp/payments-api');
  await openStep(page, 2);
  yield 'branches';
  await takeOption(page, 'main'); // walk-words: the branch's name, not a word of the pages
  await openStep(page, 3);
  await takeOption(page, 'production');
  await expect(dialog(page).locator('[data-testid="picker-summary"]')).toBeVisible();
  yield 'picked';
  await dialog(page).locator('button.btn-confirm').click();
  await expect(dialog(page)).toHaveCount(0);
  yield 'condition';
}

/** A search with no match, and the list of repositories with more than one page, Show more at its end. */
export async function* pickerEmpty(page: Page): AsyncGenerator<string> {
  await withPicker(page, githubIssuer, githubProvider.name);
  await answerPicker(page, { provider: githubProvider });
  await page.reload();
  await openPicker(page);
  await openStep(page, 0, 'globex');
  yield '';
  await step(page, 0).locator('input').fill('');
  await openStep(page, 0, 'acme-c');
  await takeOption(page, 'acme-corp');
  await openStep(page, 1);
  yield 'more';
}

/** GitHub's single sign-on refusal, said in full with the link that authorizes the app; then a rate limit with its time. */
export async function* pickerErrors(page: Page): AsyncGenerator<string> {
  await withPicker(page, githubIssuer, githubProvider.name);
  await answerPicker(page, {
    provider: githubProvider,
    refuse: {
      type: 'about:blank', title: 'Single sign-on required', status: 403, code: 'ci_provider_sso_required', requestId: '01JEB8Y6SVQ3C0W8T5ZK2M7F4D',
      detail: 'GitHub asks for single sign-on before it shows the installations of the app: authorize the app for the organization at GitHub, then search again.',
      authorizeUrl: 'https://github.com/orgs/acme-corp/sso?authorization_request=A5Y3ZQ7DWM2V6',
    },
  });
  await page.reload();
  await openPicker(page);
  await step(page, 0).locator('input').click();
  await expect(dialog(page).locator('[data-testid="error-notice"]')).toBeVisible();
  yield '';
}

/**
 * Without access in this sign-in: the access the provider no longer takes, said with **Connect again**; and the editor back from a
 * connect that failed, its draft kept and the outcome said once.
 */
export async function* pickerBounce(page: Page): AsyncGenerator<string> {
  await withPicker(page, githubIssuer, githubProvider.name);
  await answerPicker(page, {
    provider: githubProvider,
    refuse: {
      type: 'about:blank', title: 'Connect the account', status: 409, code: 'connect_required', requestId: '01JEB8Z0K7N4R2T6V9X1C3E5G8',
      detail: "The provider github no longer accepts this sign-in's access (401): connect the account again.",
      provider: 'github', connect: 'app', startUrl: '/auth/connect/github/start?key=of-this-session',
    },
  });
  await page.reload();
  await openPicker(page);
  await step(page, 0).locator('input').click();
  await expect(dialog(page).locator('[data-testid="picker-reconnect"]')).toBeVisible();
  yield '';
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await page.goto(`${new URL(page.url()).pathname}?pick=1&connect=failed&provider=github`);
  await expect(page.locator('main [data-testid="ci-connect-outcome"]')).toBeVisible();
  yield 'outcome';
}

/** A new mapping of the GitLab issuer picked at GitLab: a group among its subgroups, each by its own ID, and a project. */
export async function* pickerGitLab(page: Page): AsyncGenerator<string> {
  await withPicker(page, ciIssuer, gitlabProvider.name);
  await answerPicker(page, { provider: gitlabProvider, gitlab: true });
  await page.reload();
  await openPicker(page);
  await openStep(page, 0, 'portal');
  yield '';
  await takeOption(page, 'acme/customer-portal');
  await openStep(page, 1);
  await takeOption(page, 'acme/customer-portal/web-frontend');
  await dialog(page).locator('button.btn-confirm').click();
  await expect(dialog(page)).toHaveCount(0);
  yield 'condition';
}

/**
 * A writing mapping of the Bitbucket issuer picked at Bitbucket: the note of R-CI-032 in the picker, the issuer's workspace alone, and
 * the branch a write must name before the pick can be used; then the condition the server makes of it.
 */
export async function* pickerBitbucket(page: Page): AsyncGenerator<string> {
  await withPicker(page, bitbucketIssuer, bitbucketProvider.name);
  await answerPicker(page, { provider: bitbucketProvider, bitbucket: true });
  await page.reload();
  await openPicker(page);
  await expect(dialog(page).locator('[data-testid="ci-unconfirmed-note"]')).toBeVisible();
  await openStep(page, 0);
  await takeOption(page, 'acme');
  await openStep(page, 1);
  await takeOption(page, 'acme/portal-cli');
  yield '';
  await openStep(page, 2);
  await takeOption(page, 'main'); // walk-words: the branch's name, not a word of the pages
  yield 'branch';
  await dialog(page).locator('button.btn-confirm').click();
  await expect(dialog(page)).toHaveCount(0);
  yield 'condition';
}

/**
 * A new GitHub Actions issuer with **More settings** open: **Pipeline picker** holds the connection on github.com, the default the
 * form fills in (R-CI-038), among the connections of its kind and "None".
 */
export async function* pickerSetting(page: Page): AsyncGenerator<string> {
  const connection = (name: string, kind: Schema<'CiProviderKind'>, webUrl: string): Schema<'CiProvider'> => ({
    name, kind, webUrl, apiUrl: `${webUrl}/api`, clientId: 'Iv23liQuaderApp01', connect: 'app', callbackUrl: `https://quader.example.com/auth/connect/${name}/callback`,
    revocable: true, caBundleRef: null, useOutboundProxy: false, accounts: 3, source: 'configuration',
  });
  await page.route('**/api/v1/ci/providers', (route) =>
    answer<'CiProviderList'>(route, {
      items: [
        connection('github', 'github', 'https://github.com'),
        connection('github-acme-enterprise', 'github', 'https://acme.ghe.com'),
        connection('gitlab-corp', 'gitlab', 'https://gitlab.example.com'),
      ],
    }),
  );
  await page.reload();
  const form = page.locator('main quader-ci-issuer-form');
  await expect(form).toBeVisible();
  // The side bar's open group settles after the load: the press waits for it (Q-UI-2584).
  await settleAct(page);
  await form.locator('[data-testid="ci-kind-github"]').click();
  const more = form.locator('quader-disclosure button[aria-expanded]').last();
  await more.click();
  await expect(more).toHaveAttribute('aria-expanded', 'true');
  await expect(form.locator('select[name="browseProvider"]')).toHaveValue('github');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  await form.locator('select[name="browseProvider"]').scrollIntoViewIfNeeded();
  yield '';
}
