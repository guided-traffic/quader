import { TestBed } from '@angular/core/testing';
import { RepositoriesApi } from '../../api/repositories-api';
import { UpstreamApi } from '../../api/upstream-api';
import { FakeSessionApi, provideFakeApis } from '../../api/testing/fakes';
import { FakeRepositoriesApi, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeUpstreamApi } from '../../api/testing/fakes-upstream';
import { SessionApi } from '../../api/session-api';
import { SessionStore } from '../../core/session-store';
import { AdminRepositories } from './admin-repositories';

async function listed(capabilities: readonly string[]): Promise<readonly string[]> {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [...provideFakeApis()] });
  const repos = TestBed.inject(RepositoriesApi) as FakeRepositoriesApi;
  repos.formatsResult = [PACKAGE_FORMAT];
  repos.repositories = [
    { key: 'npm-local', project: 'web', class: 'local', format: 'npm' },
    { key: 'npmjs', project: 'upstream', class: 'remote', format: 'npm', disabled: false },
  ];
  const upstream = TestBed.inject(UpstreamApi) as FakeUpstreamApi;
  upstream.set('npmjs', { state: 'active' });
  upstream.set('docker-hub', { state: 'switched-off', storedBytes: 2048 });
  (TestBed.inject(SessionApi) as FakeSessionApi).meResult = { capabilities: [...capabilities] };
  await TestBed.inject(SessionStore).load();
  const all = await TestBed.inject(AdminRepositories).listAll();
  return all.map((r) => `${r.project}/${r.key}${r.disabled ? ' off' : ''}`);
}

describe('The repositories a screen of the admin area names (R-UI-190)', () => {
  it('R-UI-190 a reader of every configuration gets the registries that are off beside the list, in its order; any other caller the list', async () => {
    const admin = await listed(['repositories:read-config']);
    expect(admin).toContain('upstream/docker-hub off');
    expect(admin).toContain('upstream/npmjs');
    expect(admin.filter((r) => r === 'upstream/npmjs' || r === 'upstream/npmjs off')).toEqual(['upstream/npmjs']);
    expect(admin.at(-1)).toBe('web/npm-local');
    expect([...admin].sort()).toEqual(admin);

    expect(await listed([])).toEqual(['upstream/npmjs', 'web/npm-local']);
  });
});
