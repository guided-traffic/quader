import { TestBed } from '@angular/core/testing';
import { ApiError } from '../api/problem';
import { RepositoriesApi } from '../api/repositories-api';
import { FakeRepositoriesApi } from '../api/testing/fakes-catalog';
import { RepositoryDestinationReads } from './repository-destinations';

describe('the places to install from of a repository', () => {
  it('R-UI-216 keeps no answer whose server address failed: the next panel reads it again', async () => {
    const catalog = new FakeRepositoriesApi();
    TestBed.configureTestingModule({
      providers: [{ provide: RepositoriesApi, useValue: catalog }, RepositoryDestinationReads],
    });
    const reads = TestBed.inject(RepositoryDestinationReads);
    const repository = 'web/generic-local';
    catalog.formatsError = new ApiError(502, null, null, null, { call: { method: 'GET', path: '/api/v1/formats' } });
    expect((await reads.of(repository)).main).toBeNull();
    catalog.formatsError = null;
    expect((await reads.of(repository)).main).toBe('https://quader.example.net');
    // An answer with the address is kept for the page.
    await reads.of(repository);
    expect(catalog.baseUrlCalls).toBe(2);
  });
});
