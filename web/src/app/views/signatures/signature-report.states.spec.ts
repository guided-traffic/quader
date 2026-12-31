import { describe, it } from 'vitest';
import { repositoryReport, sigstoreEntry } from '../../api/testing/fakes-signatures';
import { expectState, openInPage, stable } from '../../testing/states';
import { SignatureReport } from './signature-report';

/**
 * The signatures of a version in a browser (R-SIG-009): a signature that leaves out files of the artifact, so that the version
 * carries no badge and the state says why, with the long identity a pipeline of a nested project has.
 */
const uncovered = repositoryReport({
  repository: 'platform-engineering/pypi-internal-release-candidates',
  state: 'unsupported',
  signatures: [
    sigstoreEntry({
      state: 'unsupported',
      reason: 'content_uncovered',
      detail: 'not covered: customer_portal_api_client/_native.cpython-313-x86_64-linux-gnu.so, customer_portal_api_client/py.typed and 3 more',
      trust: null,
      identity: 'https://gitlab.example.com/platform-engineering/customer-portal/api-client//.gitlab/ci/release-candidates.yml@refs/heads/release/2026.12',
      repository: 'platform-engineering/pypi-internal-release-candidates',
    }),
  ],
});

describe('the signatures of a version in a browser (R-SIG-009, R-UI-173, R-UI-175, R-UI-215)', () => {
  it('R-SIG-009 files without a signature: no badge, and why', async () => {
    await expectState('signature-report-uncovered', async () => {
      const page = (await openInPage(SignatureReport, { report: uncovered, format: 'pypi' })).nativeElement as HTMLElement;
      page.querySelector<HTMLButtonElement>('.sig-technical button[aria-expanded]')!.click();
      await stable();
    });
  });
});
