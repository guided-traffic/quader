import { describe, it } from 'vitest';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { ApiError } from '../../api/problem';
import { click, expectState, fieldRefusal, openInPage, serverFailure, stable, until } from '../../testing/states';
import { RepositorySetCreate } from './repository-set-create';

/** The form of an npm set; `refusal` is the server's answer to **Create repository set**. */
async function open(refusal: ApiError | null = null): Promise<HTMLElement> {
  const inputs = { project: 'platform-engineering', format: 'npm' };
  const fixture = await openInPage(RepositorySetCreate, inputs, {
    setup: (get) => {
      const fake = get(RepositoriesApi) as FakeRepositoriesApi;
      fake.formatsResult = [PACKAGE_FORMAT];
      fake.quickSetupError = refusal;
    },
  });
  const form = fixture.nativeElement as HTMLElement;
  await until(() => form.querySelector<HTMLInputElement>('#f-set-local-key')?.value === 'npm-local', 'the suggested keys');
  return form;
}

describe('the form of a repository set in a browser (R-UI-023, R-UI-083, R-UI-086, R-UI-173, R-UI-175)', () => {
  it('R-UI-086 the server refuses a key and the upstream URL: the summary, both fields, Advanced settings open', async () => {
    const refusal = fieldRefusal({
      '/local/key': { code: 'invalid_value', reason: 'taken', detail: 'a repository of the project has this key' },
      '/remote/remote/url': { code: 'invalid_value', reason: 'url', detail: 'not an https URL' },
    });
    await expectState('repository-set-refused-fields', async () => click(await open(refusal), 'Create repository set'));
  });

  it('R-UI-042 the server refuses the set as a whole: the error notice with its request ID', async () => {
    await expectState('repository-set-refused', async () => click(await open(serverFailure()), 'Create repository set'));
  });

  it('R-UI-086 a key the form itself refuses: the summary and the sentence under the field', async () => {
    await expectState('repository-set-invalid', async () => {
      const form = await open();
      const key = form.querySelector<HTMLInputElement>('#f-set-remote-key')!;
      key.value = 'npm mirror of the platform team';
      key.dispatchEvent(new Event('input'));
      await stable();
      await click(form, 'Create repository set');
    });
  });
});
