import { Page, Route, expect } from '@playwright/test';
import { ciIssuer, group, privateIssuer, serviceAccount } from './seed';

/*
 * The grants that follow a job's subject in the renders (R-CI-024, R-UI-035, Q-UI-1862 to Q-UI-1864). The seed holds no mapping that
 * uses them: the bound needs a login provider of the CI system's own server, and the renders' only provider is the profile's sign-in
 * server. So the walks fill the editor's disclosure by hand and answer in the browser what the server would: the save's refusals, a
 * dry run with groups from a claim, an issued token's derived principals and a mapping of the CI view that follows the subject.
 */

const REQUEST_ID = '7d1e4c9a2b8f4a3e9b6c0d5f8a2e1c47';

const problem = (route: Route, status: number, body: Record<string, unknown>): Promise<void> =>
  route.fulfill({
    status,
    headers: { 'Content-Type': 'application/problem+json', 'X-Request-Id': REQUEST_ID },
    body: JSON.stringify({ type: 'about:blank', status, requestId: REQUEST_ID, ...body }),
  });

/** Answers the GET of `path` with its real body changed by `change`. */
async function changeGet(page: Page, path: string, change: (body: Record<string, unknown>) => unknown): Promise<void> {
  await page.route((url) => url.pathname === path, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    await route.fulfill({ response: res, json: change((await res.json()) as Record<string, unknown>) });
  });
}

/** Waits until every finite animation of the page has run. */
async function still(page: Page): Promise<void> {
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

const disclosure = (page: Page) => page.locator('main [data-testid="ci-derived"]');

/** Opens the editor's closed disclosure by its heading's button. */
async function openDisclosure(page: Page): Promise<void> {
  const d = disclosure(page);
  await expect(d).toBeVisible();
  await d.locator('button[aria-expanded="false"]').first().click();
  await expect(d.locator('[data-testid="ci-triggering-user"]')).toBeVisible();
}

/**
 * A new mapping of the private issuer (system tier): the disclosure opened and filled, the bound with its provider, a service account
 * and the groups of a claim with their defaults; then a save the server refuses at the provider and at an allowed pattern, answered in
 * the browser.
 */
export async function* derivedNew(page: Page): AsyncGenerator<string> {
  await openDisclosure(page);
  const d = disclosure(page);
  await d.locator('[data-testid="ci-triggering-user"] input').check();
  await d.locator('select[name="ifUnknown"]').selectOption('mapping_only');
  await expect(d.locator('[data-testid="ci-mapping-only"]')).toBeVisible();
  const account = d.locator('quader-principal-field input').first();
  await account.fill(serviceAccount);
  await page.locator('[role="option"]').filter({ hasText: serviceAccount }).first().click();
  await d.locator('[data-testid="ci-claim-groups"] input').check();
  await d.locator('input[name="claimGroupsClaim"]').fill('groups_direct');
  await expect(d.locator('input[name="claimGroupsTemplate"]')).not.toHaveValue('');
  await still(page);
  yield 'open';
  await page.route(`**/api/v1/ci/issuers/${privateIssuer}/mappings`, (route) =>
    route.request().method() === 'POST'
      ? problem(route, 422, {
          title: 'Validation failed',
          code: 'validation_failed',
          detail: 'The mapping is not valid.',
          errors: [
            { pointer: '/grants/triggeringUser/loginProvider', code: 'login_provider_issuer_mismatch', detail: 'the login provider ui-dev has another issuer' },
            { pointer: '/grants/groupsFromClaim/allowed/0', code: 'claim_groups_allowed_unanchored', detail: 'the pattern has no fixed part' },
          ],
        })
      : route.fallback(),
  );
  await d.locator('textarea[name="claimGroupsAllowed"]').fill('*');
  await page.locator('main quader-ci-mapping-editor form input[name="name"]').fill('portal-pipelines-as-their-starter');
  await page.locator('main quader-ci-mapping-editor form button[type="submit"]').click();
  await expect(page.locator('main quader-error-summary .summary')).toBeVisible();
  await still(page);
  yield 'refused';
}

/** A stored mapping of the public issuer: the disclosure opened offers the bound and the service accounts, and says why no claim groups. */
export async function* derivedPublic(page: Page): AsyncGenerator<string> {
  await openDisclosure(page);
  await expect(disclosure(page).locator('[data-testid="ci-claim-groups-public"]')).toBeVisible();
  await still(page);
  yield 'open';
}

/** A project's mapping: the disclosure opened holds the bound alone. */
export async function* derivedProject(page: Page): AsyncGenerator<string> {
  await openDisclosure(page);
  await expect(disclosure(page).locator('[data-testid="ci-claim-groups"]')).toHaveCount(0);
  await still(page);
  yield 'open';
}

/** The claim tester of the public issuer with a dry run that matched a mapping taking groups from a claim, answered in the browser. */
export async function* derivedTester(page: Page): AsyncGenerator<string> {
  await page.route(`**/api/v1/ci/issuers/${ciIssuer}/evaluate`, async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const res = await route.fetch();
    const body = (await res.json()) as Record<string, unknown> & { grants?: Record<string, unknown> | null };
    await route.fulfill({
      response: res,
      json: {
        ...body,
        grants: { ...(body.grants ?? {}), triggeringUser: { loginProvider: 'gitlab', ifUnknown: 'deny' } },
        claimGroups: [
          { name: 'acme/customer-portal', groupId: '0193a2c4-5b6d-7e8f-9a0b-1c2d3e4f5a6b' },
          { name: 'acme/customer-portal/web-frontend', reason: 'no_such_group' },
          { name: 'partners/agency', reason: 'not_allowed' },
        ],
      },
    });
  });
  const tester = page.locator('main quader-ci-claim-tester');
  await tester.locator('button.btn-confirm + button.btn-default').first().click();
  await tester.locator('button.btn-confirm').first().click();
  await expect(tester.locator('[data-testid="ci-test-claim-groups"]')).toBeVisible();
  await still(page);
  yield 'claim-groups';
}

/**
 * The issued tokens with the first one bound to the person who started its job (the marker of the list), then its detail as an
 * administrator reads it: the person, a service account, a group from the claim and the names of the claim it ignored.
 */
export async function* derivedIssuances(page: Page): AsyncGenerator<string> {
  await changeGet(page, '/api/v1/ci/issuances', (body) => {
    const items = (body['items'] as Record<string, unknown>[] | undefined) ?? [];
    const first = items[0];
    if (first) {
      const groups = (first['groups'] as Record<string, unknown>[] | undefined) ?? [];
      items[0] = {
        ...first,
        groups: [...groups, { id: '0193a2c4-5b6d-7e8f-9a0b-1c2d3e4f5a6b', name: `gitlab-${group}`, fromClaim: true }],
        derived: {
          triggeringUserBound: true,
          triggeringUser: { id: '0193a2c4-0000-7000-8000-000000000001', name: 'sam' },
          serviceAccounts: [{ id: '0193a2c4-0000-7000-8000-000000000002', name: serviceAccount }],
          claimGroupsIgnored: {
            names: [
              { name: 'acme/customer-portal/web-frontend', reason: 'no_such_group' },
              { name: 'partners/agency', reason: 'not_allowed' },
            ],
            count: 5,
          },
        },
      };
    }
    return { ...body, items };
  });
  await page.reload();
  const list = page.locator('main quader-ci-issuance-list');
  await expect(list.locator('[data-testid="ci-issuance-bound-mark"]').first()).toBeVisible();
  yield 'bound';
  await list.locator('tbody tr td.actions button').first().click();
  await expect(page.locator('quader-ci-issuance-detail [data-testid="ci-issuance-ignored"]')).toBeVisible();
  await still(page);
  yield 'detail';
}

/** The CI view with the first pipeline's first mapping following the job's subject: its fold says what it gives beyond the count. */
export async function* derivedView(page: Page): AsyncGenerator<string> {
  await changeGet(page, '/api/v1/ci/view/pipelines', (body) => {
    const items = (body['items'] as { mappings?: { mapping: { grants: Record<string, unknown> } }[] }[] | undefined) ?? [];
    const m = items[0]?.mappings?.[0];
    if (m) {
      m.mapping.grants = {
        ...m.mapping.grants,
        serviceAccounts: [serviceAccount],
        triggeringUser: { loginProvider: 'gitlab', ifUnknown: 'deny' },
      };
    }
    return body;
  });
  await page.reload();
  const list = page.locator('main quader-ci-pipeline-list');
  await expect(list.locator('tbody tr').first()).toBeVisible();
  await list.locator('th button[aria-expanded]').first().click();
  await expect(list.locator('[data-testid="ci-view-derived"]').first()).toBeVisible();
  await still(page);
  yield 'derived';
}
