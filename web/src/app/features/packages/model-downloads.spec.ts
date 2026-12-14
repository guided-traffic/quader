import { TestBed } from '@angular/core/testing';
import { RemoteDownloadsApi } from '../../api/remote-downloads-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { FakeRemoteDownloadsApi, downloadRow } from '../../api/testing/fakes-remote-downloads';
import { MODEL_DOWNLOADING } from '../../views/acts';
import { modelDownloads } from './model-downloads';

describe("A model's background downloads (formats/huggingface.md R-HF-014)", () => {
  function read() {
    TestBed.configureTestingModule({
      providers: [modelDownloads(), { provide: RemoteDownloadsApi, useClass: FakeRemoteDownloadsApi }, { provide: RepositoriesApi, useClass: FakeRepositoriesApi }],
    });
    const repos = TestBed.inject(RepositoriesApi) as FakeRepositoriesApi;
    repos.repositories.push(
      { key: 'hf-local', project: 'web', class: 'local', format: 'huggingface', description: '' },
      { key: 'hf', project: 'web', class: 'virtual', format: 'huggingface', description: '' },
      { key: 'hf-remote', project: 'web', class: 'remote', format: 'huggingface', description: '' },
    );
    const downloads = TestBed.inject(RemoteDownloadsApi) as FakeRemoteDownloadsApi;
    return { downloading: TestBed.inject(MODEL_DOWNLOADING), repos, downloads };
  }

  it('R-HF-014 only the remotes that hold the model are asked for its queue, and their classes are read once per set of repositories', async () => {
    const r = read();
    r.downloads.rows = [downloadRow({ name: 'acme/intent', origin: 'probe', state: 'running' })];
    const held = ['web/hf-local', 'web/hf', 'web/hf-remote'];
    expect(await r.downloading(held, 'acme/intent')).toBe(true);
    expect(await r.downloading(held, 'acme/intent')).toBe(true);
    expect(r.downloads.listCalls.map((c) => c.repository)).toEqual(['web/hf-remote', 'web/hf-remote']);
    expect(r.repos.listFilters).toEqual([{ name: held, class: 'remote' }]);
  });

  it('R-HF-014 a model only local and virtual repositories hold asks no queue', async () => {
    const r = read();
    expect(await r.downloading(['web/hf-local', 'web/hf'], 'acme/intent')).toBe(false);
    expect(r.downloads.listCalls).toEqual([]);
  });
});
