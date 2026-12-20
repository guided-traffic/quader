import { Router } from '@angular/router';
import { UpstreamCatalogueApi } from '../../../api/upstream-catalogue-api';
import { SessionApi } from '../../../api/session-api';
import { FakeSessionApi } from '../../../api/testing/fakes';
import { FakeUpstreamCatalogueApi, upstreamPackage, upstreamVersion } from '../../../api/testing/fakes-upstream-catalogue';
import { renderScreen, settle, text } from '../../../testing/screen';
import { contentShapeOf } from '../../../views/repositories/content-shape';
import { RemoteUpstream } from './remote-upstream';

describe('The tab Upstream marks a pre-release', () => {
  it('R-CUR-007 a version the server flags as a pre-release carries the badge Pre-release, whatever the format', async () => {
    const versions = [
      upstreamVersion({ version: '6.0.0-M1', flags: ['prerelease'] }),
      upstreamVersion({ version: '5.3.39', flags: [] }),
    ];
    const { root, fixture } = await renderScreen(RemoteUpstream, {
      inputs: { repository: 'web/central', project: 'web', format: 'maven', shape: contentShapeOf('maven', 'remote') },
      setup: async (get) => {
        (get(SessionApi) as FakeSessionApi).meResult = { capabilities: [], roles: [] };
        const c = get(UpstreamCatalogueApi) as FakeUpstreamCatalogueApi;
        c.packages['org.springframework:spring-core'] = upstreamPackage({ name: 'org.springframework:spring-core', tags: {}, versions, total: 2 });
        await get(Router).navigateByUrl('/projects/web/repositories/central/upstream?name=org.springframework%3Aspring-core');
      },
    });
    await settle(fixture);
    const badges = (version: string) =>
      [...root.querySelectorAll<HTMLTableRowElement>('quader-upstream-package tbody tr')]
        .find((tr) => tr.querySelector('th .version')?.textContent === version)!
        .querySelectorAll('th .badge');
    expect([...badges('6.0.0-M1')].map((b) => text(b))).toEqual(['Pre-release']);
    expect(badges('5.3.39').length).toBe(0);
  });
});
