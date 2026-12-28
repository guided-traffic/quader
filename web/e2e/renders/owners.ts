import { Browser, Page, expect } from '@playwright/test';
import { authFile, edge } from './paths';
import { Schema, answer } from './answer';
import { namesReserved } from './names';
import {
  Api,
  expectStatus,
  externalGroup,
  externalUser,
  group,
  longNamePackage,
  mainProject,
  npmPublishBody,
  patient,
  projectServiceAccount,
} from './seed';

/*
 * A package's owners in its Details and who may publish there (R-API-048, R-AUTHZ-019, R-AUTHZ-024), and the page of a name with a
 * reservation's owners and who may publish a new name (R-UI-220). After the section Names reserved `@acme/*` of npm-internal for the
 * web team, its release pipeline and its CI mapping (names.ts): the power user, a member of the web team, publishes a new name under
 * the reservation, which then belongs to the reservation's owners; the long-named package gets four more owners. A later run finds the
 * version (409) and the owners (409) and changes nothing.
 */

/** One owner, the power user who published it first; it lies under the reservation `@acme/*`. */
export const ownersOne = { format: 'npm', name: '@acme/eslint-config' } as const;
/** Published under the reservation after it was made: its owners are the reservation's (reason `reserved`). */
export const ownersReserved = { format: 'npm', name: '@acme/design-tokens', repo: namesReserved.repo, version: '1.0.0' } as const;
/** Five owners with long names: the power user, two groups, the project's release pipeline and a person of a partner company. */
export const ownersMany = longNamePackage;

const ownersOf = (name: string): string =>
  `/api/v1/projects/${mainProject}/repositories/${namesReserved.repo}/packages/${encodeURIComponent(name)}/owners`;

export async function seedOwners(admin: Api, browser: Browser): Promise<void> {
  const context = await browser.newContext({ baseURL: edge, ignoreHTTPSErrors: true, storageState: authFile('power') });
  try {
    const power = await Api.of(context.request, edge);
    const created = await power.post('/api/v1/tokens', { description: 'make ui-renders owners', ttlSeconds: 600, scope: { inherit: true } });
    await expectStatus(created, [201], 'create the owners token');
    const token = (await created.json()) as { id: string; value?: string; token?: string };
    const auth = { Authorization: `Bearer ${token.value ?? token.token ?? ''}` };
    try {
      const p = { repo: ownersReserved.repo, name: ownersReserved.name, version: ownersReserved.version };
      const url = `/api/npm/${mainProject}/${p.repo}/${p.name.replace('/', '%2f')}`;
      const res = await patient(() => context.request.put(url, { data: npmPublishBody(edge, mainProject, p), headers: auth }));
      await expectStatus(res, [200, 201, 409], `npm publish ${p.name}@${p.version} under the reservation`);
    } finally {
      await expectStatus(await power.delete(`/api/v1/tokens/${token.id}`), [204, 404], 'revoke the owners token');
    }
  } finally {
    await context.close();
  }
  for (const owner of [`group:${group}`, `group:${externalGroup}`, `sa:${mainProject}/${projectServiceAccount}`, `user:${externalUser}`]) {
    const res = await admin.post(ownersOf(ownersMany.name), { owner }, { 'Idempotency-Key': `renders-owner-${owner}` });
    await expectStatus(res, [201, 409], `owner ${owner} of ${ownersMany.name}`);
  }
}

/** Opens the Details of a package page (a remembered section: opened only where it is closed) and waits for the owners. */
async function openOwners(page: Page): Promise<void> {
  const toggle = page.locator('main quader-disclosure.pkg-details button.toggle');
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(page.locator('main [data-testid="package-owners"]').first()).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  await page.locator('main quader-disclosure.pkg-details').scrollIntoViewIfNeeded();
}

/** The owners as the Details show them. */
export async function* ownersOpened(page: Page): AsyncGenerator<string> {
  await openOwners(page);
  yield '';
}

/** The owners, then who may publish the next version opened: the table of every principal with the right, ten rows and Show all. */
export async function* ownersPublishers(page: Page): AsyncGenerator<string> {
  await openOwners(page);
  yield '';
  const fold = page.locator('main [data-testid="package-owners"] quader-disclosure.publishers button.inline-toggle').first();
  if (await fold.count()) {
    await fold.click();
    await expect(page.locator('main [data-testid="publishers-table"]').first()).toBeVisible();
    await page.waitForLoadState('networkidle');
    yield 'publishers';
    const all = page.locator('main [data-testid="publishers-all"]');
    if (await all.count()) {
      await all.click();
      yield 'publishers-all';
    }
  }
}

/** One principal of the effective read as the server answers it (R-AUTHZ-024). */
function holder(principal: string, over: Partial<Schema<'EffectivePrincipal'>>): Schema<'EffectivePrincipal'> {
  const at = principal.indexOf(':');
  const kind = principal.startsWith('group:') ? 'group' : principal.startsWith('sa:') ? 'service_account' : principal.startsWith('ci:') ? 'ci_mapping' : 'user';
  return {
    principal,
    kind,
    name: principal.slice(at + 1),
    id: kind === 'user' ? `0192f0c4-7a7e-7b51-9b1e-2f0d6c9e${String(principal.length).padStart(4, '0')}` : null,
    displayName: null,
    avatarUrl: null,
    project: null,
    actions: ['annotate', 'deploy', 'read'],
    sources: [{ kind: 'role', project: mainProject, role: 'developer' }],
    publish: 'not-owner',
    ownerIdentities: [],
    covers: null,
    conditional: false,
    ...over,
  };
}

/**
 * Twelve principals who may publish in a larger installation, answered in the browser (nothing is written on the server): owners, a
 * holder of manage, an administrator, people and groups with long names through roles and policies, a CI mapping whose grant renders
 * from a job's claims and whose jobs of one CI project publish, since that project owns the name; ten rows and then Show all.
 */
const twelve: Schema<'EffectivePermissions'> = {
  repository: `${mainProject}/${namesReserved.repo}`,
  format: 'npm',
  class: 'local',
  package: ownersOne.name,
  path: null,
  namespace: null,
  visibility: 'internal',
  epoch: 1,
  ownership: {
    checked: true,
    state: 'claimed',
    versions: true,
    owners: [
      { owner: 'user:priya', display: 'priya', id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e0010', displayName: 'Priya Raman', avatarUrl: null, reason: 'first-publish', addedAt: '2026-11-02T09:00:00Z', addedBy: null },
      { owner: 'ci:gitlab-internal:repo:4712', display: 'web-platform/customer-portal-frontend', id: null, displayName: null, avatarUrl: null, reason: 'added', addedAt: '2026-11-09T09:00:00Z', addedBy: 'user:priya' },
    ],
    reservation: null,
  },
  principals: [
    holder('user:priya', { displayName: 'Priya Raman', publish: 'owner', sources: [{ kind: 'role', project: mainProject, role: 'owner' }] }),
    holder('user:maximilian.hohenberg-schneider', { displayName: 'Maximilian Hohenberg-Schneider', publish: 'manage', sources: [{ kind: 'role', project: mainProject, role: 'maintainer' }] }),
    holder('user:ada', { displayName: 'Ada Brooks', publish: 'bypass', actions: ['annotate', 'delete', 'deploy', 'manage', 'overwrite', 'read'], sources: [{ kind: 'system-role', role: 'admin' }] }),
    holder('user:sam', { displayName: 'Sam Carter' }),
    holder('user:charlotte.vandenberghe-oyelaran', { displayName: 'Charlotte Vandenberghe-Oyelaran' }),
    holder('user:noor', { displayName: 'Noor Haddad', sources: [{ kind: 'policy', name: 'release-pipeline-readers-of-the-customer-portal', project: mainProject }] }),
    holder('group:customer-portal-frontend-engineering-and-design-system', {
      sources: [
        { kind: 'policy', name: 'frontend-publishers', project: mainProject },
        { kind: 'role', project: mainProject, role: 'developer' },
      ],
    }),
    holder('group:partners', { sources: [{ kind: 'policy', name: 'partner-deliveries' }] }),
    holder(`sa:${mainProject}/${projectServiceAccount}`, { project: mainProject, sources: [{ kind: 'policy', name: 'frontend-publishers', project: mainProject }] }),
    holder('sa:backup-reader', { sources: [{ kind: 'policy', name: 'partner-deliveries' }] }),
    holder(`ci:gitlab-internal/${mainProject}/web-frontend-release-tags`, {
      sources: [{ kind: 'ci-inline', ordinal: 0, template: ['web-frontend/npm-*', '@acme/{{ project_path_slug }}-*'] }],
      conditional: true,
      publish: 'owner',
      ownerIdentities: ['ci:gitlab-internal:repo:4712'],
    }),
    holder('ci:github-acme/portal-cli-release', { sources: [{ kind: 'ci-inline', ordinal: 1 }] }),
  ],
};

/** The owners, then who may publish with twelve principals (the browser's answer), ten rows and then all of them. */
export async function* ownersTwelve(page: Page): AsyncGenerator<string> {
  await page.route(
    (url) => url.pathname === '/api/v1/authz/effective',
    (route) => answer<'EffectivePermissions'>(route, twelve),
  );
  await openOwners(page);
  await page.locator('main [data-testid="package-owners"] quader-disclosure.publishers button.inline-toggle').first().click();
  await expect(page.locator('main [data-testid="publishers-table"] tbody tr')).toHaveCount(10);
  await page.locator('main [data-testid="publishers-table"]').scrollIntoViewIfNeeded();
  yield '';
  await page.locator('main [data-testid="publishers-all"]').click();
  await expect(page.locator('main [data-testid="publishers-table"] tbody tr')).toHaveCount(12);
  yield 'all';
}

/** The page of the scope @acme with npm-internal's reservation, then who may publish a new name of it opened for npm-internal. */
export async function* namespacePublishers(page: Page): AsyncGenerator<string> {
  const repo = page.locator('main .ns-repo').filter({ has: page.locator(`a.ns-repo-name:text-is("${mainProject}/${namesReserved.repo}")`) });
  await expect(repo.locator('[data-testid="namespace-reservation"]').first()).toBeVisible();
  yield '';
  await repo.locator('quader-disclosure.ns-publishers button.inline-toggle').click();
  await expect(repo.locator('[data-testid="publishers-table"]')).toBeVisible();
  await page.waitForLoadState('networkidle');
  await repo.locator('[data-testid="publishers-table"]').scrollIntoViewIfNeeded();
  yield 'publishers';
}
