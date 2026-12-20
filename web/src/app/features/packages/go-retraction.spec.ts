import { PackagesApi } from '../../api/packages-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi, GENERIC_FORMAT, GO_FORMAT } from '../../api/testing/fakes-catalog';
import { FakePackagesApi, OCI_PACKAGE, ociFixture } from '../../api/testing/fakes-packages';
import { inProject, renderScreen, text } from '../../testing/screen';
import { PackageVersionPage } from './package-version';

describe("A Go module's retracted version", () => {
  const ledger = 'git.corp.example/payments/ledger';
  /** The page of `version` of a module of two versions, v1.3.0 retracted in the go.mod of v1.4.0, with what `over` changes. */
  const page = (version: string, over: (v: { version: string; arrivedBy?: string; yanked?: unknown; metadata: Record<string, unknown> }) => void) =>
    renderScreen(
      PackageVersionPage,
      inProject({
        inputs: { format: 'go', name: ledger, version },
        setup: (get) => {
          (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [GENERIC_FORMAT, GO_FORMAT];
          const fake = get(PackagesApi) as FakePackagesApi;
          ociFixture(fake);
          const id = 'pkg_01JBQ9GORETRC';
          fake.packages.push({ ...OCI_PACKAGE, id, format: 'go', name: ledger, latestVersion: 'v1.4.0', versionCount: 2, repositories: ['web/go-proxy'] });
          const oci = fake.versionList.find((v) => v.version === '1.1.0')!;
          for (const v of ['v1.4.0', 'v1.3.0']) {
            const row = { ...oci, packageId: id, format: 'go', name: ledger, version: v, readme: null, metadata: { kind: 'go-module', module: { path: ledger, version: v } } };
            over(row);
            fake.versionList.push(row as typeof oci);
          }
        },
      }),
    );

  it('R-GO-009 is Retracted, the go command\'s word, once on its banner, which names the version whose go.mod retracts it', async () => {
    const { root } = await page('v1.3.0', (v) => {
      if (v.version !== 'v1.3.0') return;
      v.yanked = { reason: 'Rounds every sum down.' };
      v.metadata = { ...v.metadata, retractedBy: 'v1.4.0' };
    });
    const banner = text(root.querySelector('[data-testid="yank-banner"] .deprecation-text')!);
    expect(banner).toMatch(/^Retracted in the go\.mod of v1\.4\.0: .* Reason: Rounds every sum down\.$/);
    expect(banner).not.toContain('Yanked');
  });

  it('R-GO-009 a remote\'s retraction without the retracting version is Retracted upstream', async () => {
    const { root } = await page('v1.3.0', (v) => {
      v.arrivedBy = 'fetch';
      if (v.version === 'v1.3.0') v.yanked = { reason: 'Rounds every sum down.' };
    });
    expect(text(root.querySelector('[data-testid="yank-banner"] strong')!)).toBe('Retracted upstream.');
  });
});
