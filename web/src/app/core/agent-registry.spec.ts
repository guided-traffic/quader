import { Routes } from '@angular/router';
import { routes } from '../app.routes';
import { routerRoutes } from '../testing/router-routes';
import { AGENT_FORMS, AGENT_VIEWS, formsOn, pathOf, viewGaps, viewOf } from './agent-registry';

async function gaps(rs: Routes): Promise<ReturnType<typeof viewGaps>> {
  const router = new Set<string>();
  await routerRoutes(rs, '', router);
  return viewGaps(router);
}

describe('the assistant registry of views and forms', () => {
  it('R-AGENT-010 every route of the router has an entry in the registry, and every entry is a route', async () => {
    const { missing, stale } = await gaps(routes);
    expect(AGENT_VIEWS.length).toBeGreaterThan(80);
    expect(missing, 'routes of the router without an entry').toEqual([]);
    expect(stale, 'entries that are no route of the router').toEqual([]);
  });

  it('R-AGENT-010 a route added to a copy of the router fails with its path', async () => {
    const copy: Routes = [...routes, { path: 'agent-test/:thing', redirectTo: '/' }];
    expect((await gaps(copy)).missing).toEqual(['/agent-test/{thing}']);
  });

  it('R-AGENT-011 every view of the registry is the view of the path its route leads to', () => {
    for (const view of AGENT_VIEWS) {
      const params = Object.fromEntries(view.params.map((p, i) => [p, view.route.includes(`{${p}…}`) ? `n${i}/m ${i}` : `v ${i}`]));
      const path = pathOf(view.route, params);
      expect(path, view.route).not.toBeNull();
      expect(viewOf(`${path}?q=1#top`), view.route).toEqual({ route: view.route, params });
    }
  });

  it('R-AGENT-011 a route or a parameter the registry does not hold leads nowhere', () => {
    expect(pathOf('/nowhere', {})).toBeNull();
    expect(pathOf('/projects/{project}', {})).toBeNull();
    expect(pathOf('/projects/{project}', { project: '' })).toBeNull();
    expect(pathOf('/projects/{project}', { project: 'a/b' })).toBe('/projects/a%2Fb');
    expect(viewOf('/projects/web/repositories/new')?.route).toBe('/projects/{project}/repositories/new');
    expect(viewOf('/no/such/page/at/all')).toBeNull();
  });

  it('R-AGENT-010 the forms of a page are the registry forms its markers name', () => {
    const root = document.createElement('div');
    root.innerHTML =
      '<form data-agent-form="none"></form>' +
      '<form data-agent-form="createToken createServiceAccountTechnicalToken"></form>' +
      '<h2 data-agent-form="deleteRepository"></h2><form data-agent-form="noSuchOperation"></form><form></form>';
    expect(formsOn(root)).toEqual(['createServiceAccountTechnicalToken', 'createToken', 'deleteRepository']);
    expect(AGENT_FORMS).toContain('createProjectRepository');
  });
});
