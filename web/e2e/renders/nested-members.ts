import { Page, expect } from '@playwright/test';
import { Schema } from './answer';
import { changeReal } from './deb-member-dates';
import { mainProject } from './seed';

/**
 * The member list of the virtual npm repository npm with a virtual member (R-REPO-018, Q-UI-2101): npm-team, a virtual repository over
 * npm-internal, before the remote npmjs; the effective order names npm-internal through npm-team. Among the repositories to add,
 * npm-shared is a virtual one that does not contain npm and is offered, npm-portal one that contains it and is not. The seed has no
 * nested virtual repository, so the member lists are answered in the browser; whether the caller may read the configuration stays the
 * server's.
 */
export async function* nestedMembers(page: Page): AsyncGenerator<string> {
  const base = `/api/v1/projects/${mainProject}/repositories/npm`;
  const repo = (url: URL): boolean => url.pathname === base;
  const list = (url: URL): boolean => url.pathname === '/api/v1/repositories';
  await page.route(repo, (route) =>
    changeReal<'Repository'>(route, (body) => ({
      ...body,
      virtual: {
        ...body.virtual,
        members: ['npm-team', 'npmjs'],
        deployTarget: null,
        effectiveMembers: [
          { key: 'npm-internal', chain: ['npm-team'] },
          { key: 'npmjs', chain: [] },
        ],
      },
    })),
  );
  const virtualOf = (like: Schema<'RepositorySummary'>, key: string, description: string): Schema<'RepositorySummary'> => ({
    ...like,
    key,
    class: 'virtual',
    description,
  });
  await page.route(list, (route) =>
    changeReal<'RepositoryList'>(route, (body) => {
      const found = body.items.find((r) => r.project === mainProject && r.key === 'npm');
      if (!found) return body;
      if (new URL(route.request().url()).searchParams.get('view') === 'full') {
        // The member lists of the project's virtual npm repositories: npm-portal contains npm, so it would close a cycle.
        const npm = found as Schema<'Repository'>;
        const doc = (key: string, members: string[]): Schema<'Repository'> => ({ ...npm, key, virtual: { ...npm.virtual, members, deployTarget: null } });
        return { ...body, items: [...body.items, doc('npm-team', ['npm-internal']), doc('npm-shared', ['npmjs']), doc('npm-portal', ['npm'])] };
      }
      const own = found as Schema<'RepositorySummary'>;
      return {
        ...body,
        items: [
          ...body.items,
          virtualOf(own, 'npm-team', 'The packages of the frontend team.'),
          virtualOf(own, 'npm-shared', 'Shared packages and the public registry.'),
          virtualOf(own, 'npm-portal', 'Everything the customer portal installs.'),
        ],
      };
    }),
  );
  await page.reload();
  await expect(page.locator('[data-testid="vm-chain"]')).toHaveCount(1);
  await expect(page.locator('[data-testid="vm-available"] [role="option"]', { hasText: 'npm-shared' })).toHaveCount(1);
  yield '';
  await page.unroute(repo);
  await page.unroute(list);
}
