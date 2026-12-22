import { Page, Route, expect } from '@playwright/test';
import { Schema, problem as respondProblem } from './answer';
import { Api, ciIssuer, ciProject, expectStatus, externalGroup, kinds, mainProject } from './seed';

/*
 * The delegations of CI mappings in the renders (R-CI-023, R-UI-035): two delegations of the GitLab issuer's mappings, one to the power
 * user, who sees its mappings under Your work › CI mappings (Q-UI-1860), and one to the partners' group, whose only member is no kind
 * of user of the renders; the power user's delegation holds two mappings. The refusals of a narrowing (409) and of a mapping outside
 * the delegation (403) are answered in the browser: the server's own answers need a change the seed would have to undo.
 */

const REQUEST_ID = '5c2e8a7f1d3b4e6a9c0f2b7d4e1a8c36';

/** The power user's delegation: two GitLab projects of the web frontend publish to its npm repositories. */
export const powerDelegation = {
  delegate: `user:${kinds.power}`,
  description: 'The web frontend team publishes its npm packages from its own pipelines.',
  allowedRepositoryIds: [ciProject.id, '4712'],
  allowedRepositories: [`${mainProject}/npm-*`, `${mainProject}/assets`],
  allowedActions: ['read', 'deploy'],
  maxTtlSeconds: 900,
} as const;

/** The partners' delegation: every pipeline of one GitLab group reads the shared assets. */
const partnerDelegation = {
  delegate: `group:${externalGroup}`,
  description: 'The pipelines of the partner agency read the shared build assets.',
  allowedTenantIds: ['2201'],
  allowedRepositories: [`${mainProject}/assets`],
  allowedActions: ['read'],
  maxTtlSeconds: null,
} as const;

/** The mappings of the power user's delegation, written by an administrator in its tier as its delegate would. */
export const delegatedMappings = [
  {
    name: 'web-frontend-publishes-npm',
    description: 'Protected pushes of the web frontend publish its npm packages.',
    priority: 10,
    match: {
      all: [
        { claim: 'project_id', in: [ciProject.id] },
        { claim: 'ref_protected', equals: true },
        { claim: 'pipeline_source', in: ['push', 'web'] },
      ],
    },
    grants: { inline: [{ repositories: [`${mainProject}/npm-internal`], packages: { include: ['@acme/*'] }, actions: ['read', 'deploy'] }] },
    maxTtlSeconds: 900,
  },
  {
    name: 'design-tokens-read-assets',
    description: 'The design tokens project reads the shared assets for its builds.',
    priority: 20,
    match: { all: [{ claim: 'project_id', equals: '4712' }] },
    grants: { inline: [{ repositories: [`${mainProject}/assets`], packages: { include: ['**'] }, actions: ['read'] }] },
    maxTtlSeconds: 600,
  },
] as const;

/** The two delegations and the power user's mappings; a second run finds them by their delegates and adds nothing. */
export async function seedDelegations(admin: Api): Promise<void> {
  const url = `/api/v1/ci/issuers/${ciIssuer}/delegations`;
  const listed = await admin.get(url);
  await expectStatus(listed, [200], `delegations of ${ciIssuer}`);
  const have = ((await listed.json()) as { items: { id: string; delegate: string | null }[] }).items;
  const ensure = async (body: { readonly delegate: string }): Promise<string> => {
    const found = have.find((d) => d.delegate === body.delegate);
    if (found) return found.id;
    const res = await admin.post(url, body);
    await expectStatus(res, [201], `delegation to ${body.delegate}`);
    return ((await res.json()) as { id: string }).id;
  };
  const power = await ensure(powerDelegation);
  await ensure(partnerDelegation);
  for (const m of delegatedMappings) {
    const res = await admin.post(`/api/v1/ci/issuers/${ciIssuer}/mappings?tier=${encodeURIComponent(`delegation:${power}`)}`, m);
    await expectStatus(res, [201, 409], `delegated mapping ${m.name}`);
  }
}

/** A refusal as the server writes it, with the extension members of its code. */
const problem = (
  route: Route,
  status: number,
  body: Omit<Schema<'Problem'>, 'type' | 'status' | 'requestId'> & { readonly [extension: string]: unknown },
): Promise<void> => respondProblem(route, { type: 'about:blank', status, requestId: REQUEST_ID, ...body }, { headers: { 'X-Request-Id': REQUEST_ID } });

/** Waits until every finite animation of the page has run. */
async function still(page: Page): Promise<void> {
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/**
 * The issuer's Delegations tab with the two delegations, then the question of Delete of the first row, which names its mappings,
 * cancelled. By places: the German pass walks it.
 */
export async function* delegationsTab(page: Page): AsyncGenerator<string> {
  const list = page.locator('main quader-ci-delegation-list');
  await expect(list.locator('tbody tr')).toHaveCount(2);
  yield '';
  const row = list.locator('tbody tr').filter({ hasText: kinds.power }).first();
  await row.locator('td.actions button').click();
  const menu = page.locator('.cdk-overlay-container [role="menu"]');
  await expect(menu).toBeVisible();
  await menu.locator('.menu-item').nth(1).click();
  const ask = page.locator('quader-confirm-dialog');
  await expect(ask).toBeVisible();
  await expect(ask.locator('li').first()).toBeVisible();
  await still(page);
  yield 'delete';
  await page.keyboard.press('Escape');
  await expect(ask).toHaveCount(0);
}

/** The form of the power user's delegation, then a narrowing the server refuses (409), answered in the browser with its mappings. */
export async function* delegationRefused(page: Page): AsyncGenerator<string> {
  const list = page.locator('main quader-ci-delegation-list');
  const row = list.locator('tbody tr').filter({ hasText: kinds.power }).first();
  await row.locator('td.actions button').click();
  await page.locator('.cdk-overlay-container [role="menu"] .menu-item').first().click();
  const form = page.locator('main quader-ci-delegation-form form');
  await expect(form).toBeVisible();
  yield '';
  const tier = page.url().split('/').pop() ?? '';
  await page.route(`**/api/v1/ci/issuers/${ciIssuer}/delegations/*`, (route) =>
    route.request().method() === 'PUT'
      ? problem(route, 409, {
          title: 'Mappings outside the delegation',
          code: 'mappings_outside_delegation',
          detail: 'The change would leave 1 mappings of the delegation outside its bounds; change or delete them first.',
          mappings: [`${ciIssuer}/delegation:${tier}/${delegatedMappings[0].name}`],
        })
      : route.fallback(),
  );
  // Drops deploy: the mapping that publishes would fall outside.
  await form.locator('.actions-set quader-checkbox input').nth(2).click();
  await form.locator('button[type="submit"]').click();
  await expect(page.locator('main [data-testid="ci-delegation-outside"]')).toBeVisible();
  yield 'refused';
}

/**
 * The delegate's editor (R-CI-023): the first mapping of its delegation from Your work › CI mappings, then a save the server refuses as
 * outside the delegation (403, answered in the browser with a member of each kind).
 */
export async function* delegateEditor(page: Page): AsyncGenerator<string> {
  const card = page.locator('main [data-testid="ci-delegation-card"]').first();
  await card.locator('tbody tr th a').first().click();
  const form = page.locator('main quader-ci-mapping-editor form');
  await expect(form).toBeVisible();
  await expect(form.locator('[data-testid="ci-delegation-pins"]')).toBeVisible();
  yield '';
  await page.route(`**/api/v1/ci/issuers/${ciIssuer}/mappings/*`, (route) =>
    route.request().method() === 'PUT'
      ? problem(route, 403, {
          title: 'Outside the delegation',
          code: 'outside_delegation',
          detail: 'The mapping is outside the bounds of its delegation.',
          errors: [
            { pointer: '/match', code: 'invalid_value', reason: 'refused', problem: 'outside_delegation', detail: "the condition pins none of the delegation's IDs" },
            { pointer: '/grants/inline/0/repositories/0', code: 'invalid_value', reason: 'refused', problem: 'outside_delegation', detail: 'the delegation grants on web-frontend/npm-*, web-frontend/assets' },
            { pointer: '/grants/inline/0/actions/1', code: 'invalid_value', reason: 'refused', problem: 'outside_delegation', detail: 'the delegation allows the actions read, deploy' },
            { pointer: '/maxTtlSeconds', code: 'invalid_value', reason: 'refused', problem: 'outside_delegation', detail: "the delegation bounds a token's lifetime to 900 seconds" },
          ],
        })
      : route.fallback(),
  );
  await form.locator('input[name="description"]').fill('Protected pushes and tags of the web frontend publish its npm packages.');
  await form.locator('button[type="submit"]').click();
  await expect(page.locator('main quader-error-summary .summary')).toBeVisible();
  yield 'refused';
}

/** A new mapping of the delegate's delegation, as it starts inside the delegation: its first ID pinned, its repositories, its lifetime. */
export async function* delegateNew(page: Page): AsyncGenerator<string> {
  await page.locator('main [data-testid="ci-delegation-card"] .toolbar a.btn-confirm').first().click();
  await expect(page.locator('main quader-ci-mapping-editor form [data-testid="ci-delegation-pins"]')).toBeVisible();
  yield '';
}

/** The claim tester over the delegation's tier, from the toolbar of its mappings. */
export async function* delegateTester(page: Page): AsyncGenerator<string> {
  await page.locator('main [data-testid="ci-delegation-card"] .toolbar a.btn-default').first().click();
  await expect(page.locator('main quader-ci-claim-tester')).toBeVisible();
  await expect(page.locator('main quader-ci-claim-tester textarea').first()).toBeVisible();
  yield '';
}
