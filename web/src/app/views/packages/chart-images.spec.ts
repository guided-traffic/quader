import { vi } from 'vitest';
import type { PackageVersionImages } from '../../api/packages-api';
import { PackagesApi } from '../../api/packages-api';
import { ApiError } from '../../api/problem';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { malwareStatus } from '../../api/testing/fakes-malware';
import { sampleGrade } from '../../api/testing/fakes-vulnerabilities';
import { LIVE_IDLE_MS } from '../../core/live-refresh';
import { expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { ChartImagesBlock, imageLines, imageName } from './chart-images';

const digest = `sha256:${'ab'.repeat(32)}`;
const commit = '076e1794aa2de8bde4445d532c7910cebb94ab6a';
const web = 'packages.example.com/web/images/portal/web:1.4.0';
const api = `packages.example.com/web/images/portal/api:1.4.0@${digest}`;
const envoy = 'docker.io/envoyproxy/envoy:v1.31.2';

/** The version held of an image, as the answer names it. */
const held = (name: string, version: string, repository: string, more: object = {}) => ({
  packageId: `pkg_${name}`,
  format: 'oci',
  name,
  key: name,
  version,
  repository,
  ...more,
});

describe("A Helm chart's images (R-HELM-022, R-OCI-060)", () => {
  const list = [
    { name: 'web', image: web },
    { name: '', image: api },
    { name: 'envoy', image: envoy },
  ];
  const open = async (answer: PackageVersionImages | ApiError, resolve = true) => {
    const r = await renderScreen(ChartImagesBlock, {
      inputs: { images: list, packageId: 'pkg_chart', version: '1.4.0', resolve },
      setup: (get) => {
        const fake = get(PackagesApi) as FakePackagesApi;
        if (answer instanceof ApiError) fake.imagesFailure = answer;
        else fake.imagesFixtures.set('pkg_chart', answer);
      },
    });
    return { ...r, fake: r.get(PackagesApi) as FakePackagesApi };
  };
  const none: PackageVersionImages = { items: list.map((i) => ({ image: i.image })) };
  const both = { vulnerabilityGrade: sampleGrade('B', { high: 1 }), malware: malwareStatus() };
  const some: PackageVersionImages = {
    items: [
      { image: web, name: 'web', held: held('portal/web', '1.4.0', 'web/images-local', both) },
      { image: api, held: held('portal/api', '1.4.1', 'platform/images', both) },
      { image: envoy, name: 'envoy' },
    ],
  };

  it('R-UI-283 an image is named by its repository and tag; its digest and a tag that is a commit are its details', () => {
    const named = (reference: string) => {
      const n = imageName(reference);
      return [n.text, n.tag, n.hashes.map((h) => h.value)];
    };
    expect(named(envoy)).toEqual([envoy, 'v1.31.2', []]);
    expect(named(api)).toEqual(['packages.example.com/web/images/portal/api:1.4.0', '1.4.0', [digest]]);
    expect(named(`localhost:5000/app@${digest}`)).toEqual(['localhost:5000/app', '', [digest]]);
    expect(named(`localhost:5000/app:${commit}`)).toEqual(['localhost:5000/app', commit, [commit]]);
  });

  it('R-HELM-022 the tag the image is held under is said only where the reference names another or none, and never a commit', () => {
    const tagOf = (image: string, version: string) =>
      imageLines([{ name: '', image }], [{ image, held: held('app', version, 'web/images') }])[0]?.heldTag;
    expect(tagOf('r.example.com/app:1.0', '1.0')).toBe('');
    expect(tagOf(`r.example.com/app@${digest}`, '1.0')).toBe('1.0');
    expect(tagOf(`r.example.com/app@${digest}`, commit)).toBe('');
  });

  it('R-HELM-022 each image held here leads to its version in the project that holds it, with its grade and scan; another stays text', async () => {
    const { root, fake } = await open(some);
    expect(fake.imagesCalls).toEqual(['pkg_chart@1.4.0']);
    const rows = [...root.querySelectorAll('tbody tr')];
    expect(rows.map((r) => r.querySelector('th a')?.getAttribute('href') ?? null)).toEqual([
      '/projects/web/packages/oci/portal/web@1.4.0',
      '/projects/platform/packages/oci/portal/api@1.4.1',
      null,
    ]);
    expect(rows.map((r) => text(r.querySelector('th a, th .not-held')!))).toEqual([web, 'packages.example.com/web/images/portal/api:1.4.0', envoy]);
    expect(rows.map((r) => text(r.querySelectorAll('td')[0]!))).toEqual(['web/images-local', expect.stringContaining('under the tag 1.4.1'), expect.anything()]);
    expect(rows.map((r) => r.querySelectorAll('quader-grade').length > 0)).toEqual([true, true, false]);
    expect(rows.map((r) => r.querySelectorAll('quader-malware-mark').length > 0)).toEqual([true, true, false]);
    expect(text(root)).not.toContain('sha256:');
    expect(rows[1]!.querySelector('quader-hash-details button')?.getAttribute('aria-label')).toBe('Digest of packages.example.com/web/images/portal/api:1.4.0');
    await expectAccessible(root);
  });

  it('R-HELM-022 none held here is the list and one sentence that claims no more than the reader may know', async () => {
    const { root } = await open(none);
    expect(root.querySelector('table')).toBeNull();
    expect(root.querySelectorAll('li')).toHaveLength(3);
    expect(text(root.querySelector('[data-testid="chart-images-none"]')!)).toBe('No repository you may read holds one of these images.');
    expect(text(root)).not.toContain('sha256:');
    await expectAccessible(root);
  });

  it('R-HELM-022 a failed read keeps the list and says so; a Bastion shows the list and asks nothing', async () => {
    const failed = await open(new ApiError(503, null, null));
    expect(failed.root.querySelectorAll('li')).toHaveLength(3);
    expect(failed.root.querySelector('quader-error-notice')).not.toBeNull();
    expect(failed.root.querySelector('[data-testid="chart-images-none"]')).toBeNull();
    const bastion = await open(some, false);
    expect(bastion.fake.imagesCalls).toEqual([]);
    expect(bastion.root.querySelectorAll('li')).toHaveLength(3);
    expect(bastion.root.querySelector('a, [data-testid="chart-images-none"]')).toBeNull();
  });

  it('R-UI-213 an image pushed while the page is open gets its link in place', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const r = await open(none);
      r.fake.imagesFixtures.set('pkg_chart', some);
      vi.advanceTimersByTime(LIVE_IDLE_MS);
      await settle(r.fixture);
      expect(r.root.querySelectorAll('tbody th a')).toHaveLength(2);
    } finally {
      vi.useRealTimers();
    }
  });
});
