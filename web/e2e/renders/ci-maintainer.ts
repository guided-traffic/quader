import { Page, Route, expect } from '@playwright/test';
import { ciIssuer, ciProject, kinds, mainProject } from './seed';

/*
 * A project's CI mappings as a Maintainer of the project writes them (R-CI-019, Q-CI-97, Q-CI-98): the power user, the main project's
 * Owner in the seed, is answered as its Maintainer in the browser (`/authz/me`), and its own check holds read and deploy on two
 * repositories and read on one more. The project's list carries a second mapping the Maintainer created, the editor opens it bounded
 * by what the Maintainer holds, and its save is refused with `403 outside_own_rights` at two members. The server's own answers need a
 * second user of the seed in the role, which no other render needs; the walk answers them in the browser.
 */

const REQUEST_ID = '7d1e9b3a5c2f4e8a0b6d3c9f1a2e4b57';

/** The mapping the Maintainer created: protected tags of the web frontend publish to two npm repositories, one by a pattern. */
export const maintainerMapping = {
  name: 'web-frontend-publish-npm',
  description: 'Protected tags of the web frontend publish its npm packages.',
  priority: 40,
  enabled: true,
  match: {
    all: [
      { claim: 'project_id', equals: ciProject.id },
      { claim: 'ref_protected', equals: true },
    ],
  },
  grants: {
    inline: [
      {
        repositories: ['npm-internal', 'npm-*'],
        packages: { include: ['@acme/*'] },
        actions: ['read', 'deploy', 'overwrite'],
      },
    ],
  },
  maxTtlSeconds: 900,
  options: { crossProjectSource: 'deny', allowUnprotectedRefs: false },
  labels: {},
  tier: `project:${mainProject}`,
  project: mainProject,
  issuer: ciIssuer,
  version: 3,
  suspended: false,
  unconfirmedProtection: null,
  createdBy: `user:${kinds.power}`,
} as const;

/** What the Maintainer holds itself, per repository key of the main project: read and deploy on two, read on one, nothing elsewhere. */
const held: Record<string, readonly string[]> = {
  'npm-internal': ['read', 'deploy'],
  assets: ['read', 'deploy'],
  downloads: ['read'],
};

const problem = (route: Route, status: number, body: Record<string, unknown>): Promise<void> =>
  route.fulfill({
    status,
    headers: { 'Content-Type': 'application/problem+json', 'X-Request-Id': REQUEST_ID },
    body: JSON.stringify({ type: 'about:blank', status, requestId: REQUEST_ID, ...body }),
  });

/** The caller is the main project's Maintainer, its own check holds `held`, and the project's list carries the Maintainer's mapping. */
async function asMaintainer(page: Page): Promise<void> {
  await page.route('**/api/v1/authz/me', async (route) => {
    const res = await route.fetch();
    const me = (await res.json()) as { projects?: { key: string; role: string }[] };
    const projects = (me.projects ?? []).map((p) =>
      p.key === mainProject ? { ...p, role: 'maintainer' } : p,
    );
    await route.fulfill({ response: res, json: { ...me, projects } });
  });
  await page.route('**/api/v1/authz/check', async (route) => {
    const { checks } = route.request().postDataJSON() as {
      checks: { repository: string; action: string }[];
    };
    const results = checks.map((c) => ({
      allowed: (held[c.repository.replace(`${mainProject}/`, '')] ?? []).includes(c.action),
    }));
    await route.fulfill({ json: { results, epoch: 1 } });
  });
  // The seed offers no issuer to projects (R-CI-035); the GitLab issuer is offered here, so New mapping is the Maintainer's.
  await page.route(`**/api/v1/projects/${mainProject}/ci/issuers`, (route) =>
    route.request().method() === 'GET'
      ? route.fulfill({
          json: {
            items: [
              {
                name: ciIssuer,
                kind: 'gitlab',
                issuer: 'https://gitlab.renders.invalid',
                publicIssuer: true,
                pinClaims: ['project_id'],
              },
            ],
          },
        })
      : route.fallback(),
  );
  await page.route(`**/api/v1/projects/${mainProject}/ci/mappings`, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const body = (await res.json()) as { items: Record<string, unknown>[] };
    await route.fulfill({ response: res, json: { items: [...body.items, maintainerMapping] } });
  });
  await page.route(
    `**/api/v1/projects/${mainProject}/ci/mappings/${ciIssuer}/${maintainerMapping.name}`,
    (route) =>
      route.request().method() === 'GET'
        ? route.fulfill({
            json: maintainerMapping,
            headers: { ETag: `"${maintainerMapping.version}"` },
          })
        : problem(route, 403, {
            title: 'Outside your own rights',
            code: 'outside_own_rights',
            detail: 'The mapping grants beyond your own rights in the project.',
            errors: [
              {
                pointer: '/grants/inline/0/repositories/1',
                code: 'outside_own_rights',
                detail:
                  'a pattern, a class or a template may reach a repository you do not hold deploy, overwrite on',
              },
              {
                pointer: '/grants/inline/0/actions/2',
                code: 'outside_own_rights',
                detail: 'you do not hold "overwrite" on npm-internal',
              },
            ],
          }),
  );
}

/** The project's CI identity as its Maintainer sees it: the mappings with who created each, and New mapping offered. */
export async function* maintainerList(page: Page): AsyncGenerator<string> {
  await asMaintainer(page);
  await page.reload();
  const list = page.locator('main quader-ci-mapping-list');
  await expect(
    list.locator('tbody tr th a').filter({ hasText: maintainerMapping.name }),
  ).toBeVisible();
  await expect(list.locator('.toolbar a.btn-confirm')).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
}

/**
 * The Maintainer's mapping in the editor, bounded by what it holds: the note, the repositories it holds an action on and its actions;
 * then its save refused as beyond its own rights, at the pattern and at the action it does not hold.
 */
export async function* maintainerEditor(page: Page): AsyncGenerator<string> {
  await asMaintainer(page);
  await page.reload();
  await page
    .locator('main quader-ci-mapping-list tbody tr th a')
    .filter({ hasText: maintainerMapping.name })
    .click();
  const form = page.locator('main quader-ci-mapping-editor form');
  await expect(form.locator('[data-testid="ci-own-rights"]')).toBeVisible();
  await expect(form.locator('.quick').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
  await form
    .locator('input[name="description"]')
    .fill('Protected tags of the web frontend publish and overwrite its npm packages.');
  await form.locator('button[type="submit"]').click();
  await expect(page.locator('main quader-error-summary .summary')).toBeVisible();
  yield 'refused';
}
