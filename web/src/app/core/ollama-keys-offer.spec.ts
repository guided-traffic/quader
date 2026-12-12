import { TestBed } from '@angular/core/testing';
import { OllamaApi } from '../api/ollama-api';
import { RepositoriesApi } from '../api/repositories-api';
import { FakeRepositoriesApi } from '../api/testing/fakes-catalog';
import { FakeOllamaApi } from '../api/testing/fakes-ollama';
import { provideFakeApis } from '../api/testing/fakes';
import { OllamaKeysOffer } from './ollama-keys-offer';

function setup(keys: boolean, repository: boolean) {
  TestBed.configureTestingModule({ providers: [...provideFakeApis()] });
  const ollama = TestBed.inject(OllamaApi) as FakeOllamaApi;
  if (!keys) ollama.keyList = [];
  const repos = TestBed.inject(RepositoriesApi) as FakeRepositoriesApi;
  if (repository) repos.repositories = [...repos.repositories, { ...repos.repositories[0]!, key: 'ollama-local', format: 'ollama' }];
  return TestBed.inject(OllamaKeysOffer);
}

describe('OllamaKeysOffer (R-UI-284)', () => {
  it('R-UI-284 the entry is offered to a user who has a key or sees an Ollama repository, and to nobody else', async () => {
    for (const [keys, repository, offered] of [
      [true, false, true],
      [false, true, true],
      [false, false, false],
    ] as const) {
      TestBed.resetTestingModule();
      const offer = setup(keys, repository);
      await offer.load();
      expect(offer.offered(), `keys ${keys}, repository ${repository}`).toBe(offered);
    }
  });
});
