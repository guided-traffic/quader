import { Browser, Page, expect } from '@playwright/test';
import { Schema, answer } from './answer';
import { ownersOne } from './owners';
import { authFile, edge } from './paths';
import { namesReserved } from './names';
import { Api, ciIssuer, ciProject, expectStatus, kinds, mainProject, projectServiceAccount } from './seed';

/*
 * The explainer (R-UI-028, R-AUTHZ-024): the admin area's **Explain access** asked about a publish the power user owns, the same
 * publish by the project's release pipeline, which the name's owner refuses, a CI mapping whose grant renders from a job's claims, and a
 * token whose scope keeps it to reading; and a package's own line with **Why?** (R-UI-028). The seed adds the token and the mapping; a
 * later run finds both (the token by its description, the mapping 409) and changes nothing.
 */

/** A token of the power user that reads npm-internal and nothing more: its scope refuses a publish (`deny.scope`). */
export const scopedToken = 'build laptop, read-only';
/** A CI mapping of the main project whose inline grant renders its package pattern from the job's claims. */
export const templatedMapping = 'web-frontend-group-scopes-publish';

const repository = `${mainProject}/${namesReserved.repo}`;

export async function seedExplain(admin: Api, browser: Browser): Promise<void> {
  const context = await browser.newContext({ baseURL: edge, ignoreHTTPSErrors: true, storageState: authFile('power') });
  try {
    const power = await Api.of(context.request, edge);
    const listed = await power.get('/api/v1/tokens?owner=me&state=active');
    await expectStatus(listed, [200], "the power user's tokens");
    const items = ((await listed.json()) as { items: { description: string }[] }).items;
    if (!items.some((t) => t.description === scopedToken)) {
      const created = await power.post('/api/v1/tokens', {
        description: scopedToken,
        ttlSeconds: 30 * 86_400,
        scope: { repositories: [{ repositories: [repository], actions: ['read'] }] },
      });
      await expectStatus(created, [201], 'create the read-only token');
    }
  } finally {
    await context.close();
  }
  const mapping = await admin.post(`/api/v1/projects/${mainProject}/ci/mappings`, {
    issuer: ciIssuer,
    name: templatedMapping,
    description: 'Every protected pipeline of the Acme groups publishes the packages of its own npm scope.',
    priority: 30,
    match: { all: [{ claim: 'project_id', equals: ciProject.id }, { claim: 'ref_protected', equals: true }] },
    grants: { inline: [{ repositories: [namesReserved.repo], packages: { include: ['@{{ namespace_path | slug }}/*'] }, actions: ['read', 'deploy'] }] },
  });
  await expectStatus(mapping, [201, 409], `CI mapping ${mainProject}/${templatedMapping}`);
}

/** The address of a question of the explainer (R-UI-003). */
function question(q: Record<string, string>): string {
  return `/ui/admin/permissions/explain?${new URLSearchParams(q).toString()}`;
}

/** Asks a question through the page's address and waits for its answer. */
async function ask(page: Page, q: Record<string, string>): Promise<void> {
  await page.goto(question(q));
  await expect(page.locator('main [data-testid="explanation"]')).toBeVisible();
  await page.waitForLoadState('networkidle');
}

/**
 * The explainer as it opens, then four answers: the power user's publish of a name it owns (allowed through its project role); the
 * release pipeline's publish of the same name (granted by the project's policy, refused by the name's owner); the CI mapping whose
 * grant renders from a job's claims (conditional); the power user's read-only token asked to publish (refused by its scope).
 */
export async function* explainAnswers(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="explain-question"]')).toBeVisible();
  yield '';
  const publish = { repository, package: ownersOne.name, action: 'deploy' };
  await ask(page, { principal: `user:${kinds.power}`, ...publish });
  yield 'allowed';
  await ask(page, { principal: `sa:${mainProject}/${projectServiceAccount}`, ...publish });
  yield 'ownership';
  await ask(page, { principal: `ci:${ciIssuer}/${mainProject}/${templatedMapping}`, ...publish });
  yield 'conditional';
  const listed = await page.request.get(`/api/v1/tokens?owner=${kinds.power}&state=active`);
  const token = ((await listed.json()) as { items: { id: string; description: string }[] }).items.find((t) => t.description === scopedToken);
  if (!token) throw new Error(`no token "${scopedToken}" of ${kinds.power}`);
  await ask(page, { token: token.id, ...publish });
  yield 'token';
}

/** A user's page with **Explain access** in its header and **Explain** in its tokens' rows. */
export async function* userExplainAccess(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="explain-access"]')).toBeVisible();
  yield '';
}

/** Opens the Details of a package page and waits for the reader's own line. */
async function openVerdict(page: Page): Promise<void> {
  const toggle = page.locator('main quader-disclosure.pkg-details button.toggle');
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
  await expect(page.locator('main [data-testid="owners-verdict"]').first()).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/** Opens **Why?** of the reader's line and waits for its explanation. */
async function openWhy(page: Page): Promise<void> {
  const why = page.locator('main [data-testid="owners-verdict"] quader-explain-why button.inline-toggle').first();
  await why.click();
  await expect(page.locator('main [data-testid="owners-verdict"] [data-testid="explanation"]')).toBeVisible();
  await page.locator('main [data-testid="owners-verdict"]').scrollIntoViewIfNeeded();
}

/** The power user's own line on a name it owns, then its **Why?** opened. */
export async function* ownVerdictCan(page: Page): AsyncGenerator<string> {
  await openVerdict(page);
  await page.locator('main [data-testid="owners-verdict"]').scrollIntoViewIfNeeded();
  yield '';
  await openWhy(page);
  yield 'why';
}

/**
 * The line of a reader who may deploy in the repository and not this name, answered in the browser (nothing is written on the server):
 * the check refuses the name's publish, and the explanation names the owner that refuses it, then every check.
 */
export async function* ownVerdictCannot(page: Page): AsyncGenerator<string> {
  await page.route(
    (url) => url.pathname === '/api/v1/authz/check',
    async (route) => {
      const body = route.request().postDataJSON() as { checks: { action: string; package?: string }[] };
      const results = body.checks.map((c) => ({ allowed: c.action === 'read' || (c.action === 'deploy' && !c.package) }));
      await answer<'PermissionCheckResponse'>(route, { results, epoch: refused.epoch });
    },
  );
  await page.route(
    (url) => url.pathname === '/api/v1/authz/explain',
    (route) => answer<'PermissionExplanation'>(route, refused),
  );
  await page.route(
    (url) => url.pathname.endsWith(`/packages/${encodeURIComponent(ownersOne.name)}/owners`),
    (route) =>
      route.request().method() === 'GET'
        ? answer<'PackageOwners'>(route, otherOwners)
        : route.fallback(),
  );
  await page.reload();
  await openVerdict(page);
  await page.locator('main [data-testid="owners-verdict"]').scrollIntoViewIfNeeded();
  yield '';
  await openWhy(page);
  yield 'why';
  await page.locator('main [data-testid="owners-verdict"] [data-testid="explanation"] quader-disclosure button.inline-toggle').first().click();
  await expect(page.locator('main [data-testid="owners-verdict"] ol.steps')).toBeVisible();
  yield 'every-check';
}

const paymentsTeam: Schema<'PackageOwner'> = {
  owner: 'group:customer-portal-payments-and-invoicing-platform-team',
  display: 'customer-portal-payments-and-invoicing-platform-team',
  reason: 'added',
  addedAt: '2026-11-02T09:00:00Z',
  addedBy: 'user:ada',
};

/** The owners of the name in this answer: another team. */
const otherOwners: Schema<'PackageOwners'> = {
  repository,
  domain: repository,
  format: 'npm',
  package: ownersOne.name,
  state: 'claimed',
  checked: true,
  reservation: null,
  owners: [paymentsTeam],
};

/** The explanation of a developer's publish of a name another team owns, as the server answers it. */
const refused: Schema<'PermissionExplanation'> = {
  decision: 'deny',
  reason: 'deny.ownership',
  status: 403,
  conditional: false,
  subject: {
    principal: `user:${kinds.power}`,
    kind: 'user',
    principals: [`user:${kinds.power}`, 'group:web-team'],
    internal: true,
    projectRole: { project: mainProject, role: 'developer', via: ['group:customer-portal-frontend-engineering-and-design-system'] },
    capabilities: [],
    scope: null,
    token: null,
    projectIdentity: null,
  },
  coordinate: { repository, class: 'local', format: 'npm', package: ownersOne.name, path: null, actions: ['deploy'], endpoint: null },
  steps: [
    { check: 'credential', action: null, result: 'allow', decides: false, reason: null, detail: '', repository: null, level: null, endpoint: null, rule: null, exposure: null, sources: [], ownership: null, cacheFillAction: null },
    { check: 'level', action: 'deploy', result: 'skip', decides: false, reason: null, detail: '', repository, level: 'internal', endpoint: null, rule: null, exposure: null, sources: [], ownership: null, cacheFillAction: null },
    {
      check: 'grant',
      action: 'deploy',
      result: 'allow',
      decides: false,
      reason: 'allow.grant',
      detail: '',
      repository,
      level: null,
      endpoint: null,
      rule: null,
      exposure: null,
      sources: [
        { kind: 'role', project: mainProject, role: 'developer', via: 'group:customer-portal-frontend-engineering-and-design-system' },
        { kind: 'policy', name: 'release-pipeline-readers-of-the-customer-portal', project: mainProject, via: 'group:web-team' },
      ],
      ownership: null,
      cacheFillAction: null,
    },
    {
      check: 'ownership',
      action: 'deploy',
      result: 'deny',
      decides: true,
      reason: 'deny.ownership',
      detail: '',
      repository,
      level: null,
      endpoint: null,
      rule: null,
      exposure: null,
      sources: [],
      ownership: {
        state: 'claimed',
        versions: true,
        verdict: 'not-owner',
        owners: [paymentsTeam],
        reservation: null,
      },
      cacheFillAction: null,
    },
    { check: 'shadowing', action: 'deploy', result: 'info', decides: false, reason: null, detail: '', repository, level: null, endpoint: null, rule: null, exposure: null, sources: [], ownership: null, cacheFillAction: null },
  ],
  epoch: 1842,
};

/** The explainer asked about a repository alone (Q-UI-1815): the page opens on who has access to it. */
export const holdersPath = question({ repository, action: 'read' });

/** Who has access to the repository, each row with **Explain**, as the explainer lists it while no one is named. */
export async function* holdersListed(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="access-holders"]')).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
}

/** A repository key no seed creates: its page answers 404 to everyone, as a hidden one does (R-AUTHZ-016). */
export const noAccessKey = 'release-candidates-of-the-payments-team';

/** The page of a repository a reader may not read: the `404` as it opens, then a `403`, which the browser answers (Q-UI-1812). */
export async function* noAccessStates(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="no-access"]')).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
  await page.route(
    (url) => url.pathname === `/api/v1/projects/${mainProject}/repositories/${noAccessKey}`,
    (route) =>
      route.fulfill({
        status: 403,
        contentType: 'application/problem+json',
        body: JSON.stringify({ type: 'about:blank', title: 'Forbidden', status: 403, code: 'forbidden', requestId: '01JEC4M2Q8ZK7T5W3N6R1V9B0D' }),
      }),
  );
  await page.reload();
  await expect(page.locator('main [data-testid="no-access"] .mark')).toHaveText('lock');
  await page.locator('main quader-technical-details button').first().click();
  yield 'forbidden';
}

/** A file's Details opened at its section **Access** (Q-UI-1814). */
export async function* fileAccess(page: Page): AsyncGenerator<string> {
  const toggle = page.locator('main quader-disclosure.details > .disclosure').getByRole('button', { name: 'Details', exact: true });
  await toggle.click();
  const explain = page.locator('main [data-testid="file-explain"]');
  await expect(explain).toBeVisible();
  await explain.scrollIntoViewIfNeeded();
  yield 'access';
}

/**
 * The claim tester's answer with the main project's templated mapping matched (Q-UI-1816): **Explain access** in the head of the mapping,
 * which asks the explainer about the mapping and the repository of its grant. The dry run's answer is the browser's.
 */
export async function* testerExplain(page: Page): AsyncGenerator<string> {
  const evaluate = `**/api/v1/ci/issuers/${ciIssuer}/evaluate*`;
  await page.route(evaluate, (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        trace: [
          {
            tier: `project:${mainProject}`,
            mapping: templatedMapping,
            matched: true,
            contributes: true,
            leaves: [
              { pointer: '/match/all/0', claim: 'project_id', operator: 'equals', expected: [ciProject.id], actual: [ciProject.id], absent: false, passed: true },
              { pointer: '/match/all/1', claim: 'ref_protected', operator: 'equals', expected: ['true'], actual: ['true'], absent: false, passed: true },
            ],
          },
        ],
        selected: [templatedMapping],
        grants: { policies: [], groups: [], inline: [{ repositories: [namesReserved.repo], packages: { include: ['@acme/*'] }, actions: ['read', 'deploy'] }] },
        scope: 'read deploy',
        ttlSeconds: 900,
        warnings: [],
        claimGroups: [],
      }),
    }),
  );
  await page.locator('main .row-actions button.btn-default').click();
  await expect(page.locator('main #ci-t-claims')).not.toHaveValue('');
  await page.locator('main .row-actions button.btn-confirm').click();
  const explain = page.locator('main [data-testid="ci-test-explain"]');
  await expect(explain).toBeVisible();
  await explain.scrollIntoViewIfNeeded();
  yield 'explain';
  await page.unroute(evaluate);
}
