import { describe, it } from 'vitest';
import { MavenApi } from '../../../api/maven-api';
import { ApiError } from '../../../api/problem';
import { FakeMavenApi } from '../../../api/testing/fakes-maven';
import { Get, REQUEST_ID, click, expectState, openDialog, stable } from '../../../testing/states';
import { MavenUploadData, MavenUploadDialog } from './maven-upload-dialog';

/**
 * Upload package of a Maven repository in a browser (R-MVN-006, R-UI-216), opened as the repository's page opens it (40 rem, at most
 * 95 % of the window): a file refused by the repository, its sentence in the row with **Details** under it. `UI_STATES_PICTURES=1` adds
 * the dark scheme.
 */
const POM = `<project xmlns="http://maven.apache.org/POM/4.0.0"><groupId>org.acme.platform</groupId><artifactId>kubernetes-node-bootstrap-client</artifactId><version>18.6.0</version></project>`;
const JAR = 'kubernetes-node-bootstrap-client-18.6.0.jar';

const quota = (path: string): ApiError =>
  new ApiError(
    507,
    {
      code: 'quota_exceeded',
      status: 507,
      detail: 'The storage quota of the repository platform-engineering/maven-internal is reached: it holds 384.5 MiB of its quota of 384.0 MiB.',
      requestId: REQUEST_ID,
    },
    REQUEST_ID,
    null,
    { call: { method: 'PUT', path } },
  );

async function open(): Promise<void> {
  const data: MavenUploadData = { repository: 'platform-engineering/maven-internal' };
  const { panel } = await openDialog(MavenUploadDialog, {
    data,
    width: '40rem',
    maxWidth: '95vw',
    setup: (get: Get) => {
      const api = get(MavenApi) as FakeMavenApi;
      api.answer = (path) => (path.endsWith('.jar') ? quota(path) : { created: true });
    },
  });
  const input = panel.querySelector<HTMLInputElement>('input[type="file"]')!;
  Object.defineProperty(input, 'files', { value: [new File([POM], 'pom.xml'), new File([new Uint8Array(2048)], JAR)], configurable: true });
  input.dispatchEvent(new Event('change'));
  // The POM is read from its bytes before the plan is shown.
  await new Promise((resolve) => setTimeout(resolve, 0));
  await stable();
  await click(panel, 'Upload');
}

describe('Upload package of a Maven repository in a browser (R-MVN-006, R-UI-216)', () => {
  it('maven-upload-refused-file', async () => {
    await expectState('maven-upload-refused-file', open);
  });
});
