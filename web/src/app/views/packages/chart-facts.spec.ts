import { chartImages, chartOf, chartProvenanceStored, chartValues } from './image-facts';
import { dependencyNames } from './version-metadata';

const digest = `sha256:${'ab'.repeat(32)}`;

/** A chart's Chart.yaml in the field names of an OCI chart's configuration (formats/oci.md R-OCI-042, formats/helm.md Q-HELM-31). */
const chartYaml = {
  apiVersion: 'v2',
  name: 'gateway',
  version: '1.4.0',
  appVersion: '2.4.1',
  type: 'application',
  kubeVersion: '>=1.29.0-0',
  keywords: ['ingress', 'gateway'],
  maintainers: [{ name: 'Payments team', email: 'payments@example.com' }],
  dependencies: [
    { name: 'redis', version: '^19.0.0', repository: 'https://charts.example.com/', condition: 'redis.enabled' },
    { name: 'common', version: '2.x', repository: 'oci://registry.example.com/charts', alias: 'lib' },
    { name: 'local', version: '0.1.0', repository: 'file://../local' },
  ],
};

describe('A Helm chart shows the same blocks whichever format stores it (R-HELM-021)', () => {
  const oci = { kind: 'helm-chart', digest, configs: { [digest]: { chart: chartYaml } }, chartFiles: { hasValues: true, values: 'replicaCount: 2\n' } };
  const helm = {
    kind: 'helm-chart',
    digest,
    chart: chartYaml,
    chartFiles: { hasValues: true, values: 'replicaCount: 2\n', valuesCut: false },
    images: { list: [{ name: 'gateway', image: 'registry.example.com/gateway:2.4.1' }, { image: 'registry.example.com/sidecar:1.0' }], omitted: 1, invalid: false },
  };

  it("R-HELM-021 reads an OCI chart's configuration and a Helm repository's top-level chart into one view", () => {
    const a = chartOf(oci)!;
    expect(chartOf(helm)).toEqual(a);
    expect(a.facts).toEqual([
      ['Chart', 'gateway'],
      ['Chart version', '1.4.0'],
      ['App version', '2.4.1'],
      ['Type', 'application'],
      ['Kubernetes version', '>=1.29.0-0'],
      ['Keywords', 'ingress, gateway'],
    ]);
    expect(a.maintainers).toEqual(['Payments team <payments@example.com>']);
    expect(a.dependencies.map((d) => [d.name, d.alias, d.range, d.condition, d.chartRepository])).toEqual([
      ['redis', '', '^19.0.0', 'redis.enabled', true],
      ['common', 'lib', '2.x', '', false],
      ['local', '', '0.1.0', '', false],
    ]);
    expect(chartValues(helm)).toEqual({ text: 'replicaCount: 2\n', cut: false, masked: 0 });
    expect(chartValues(oci)).toEqual(chartValues(helm));
    // A Bastion's marks are counted beside the values (R-BAS-107).
    expect(chartValues({ chartFiles: { hasValues: true, values: 'x\n', masked: 2 } })?.masked).toBe(2);
    // Another kind, and a chart whose Chart.yaml the reader may not see, have no chart view.
    expect(chartOf({ ...helm, kind: 'image' })).toBeNull();
    expect(chartOf({ kind: 'helm-chart', digest })).toBeNull();
  });

  it("R-HELM-021 a Helm repository's chart names its images as text, with the entries not shown counted", () => {
    expect(chartImages(helm)).toEqual({
      list: [
        { name: 'gateway', image: 'registry.example.com/gateway:2.4.1' },
        { name: '', image: 'registry.example.com/sidecar:1.0' },
      ],
      omitted: 1,
      invalid: false,
    });
    expect(chartImages({ ...helm, images: { list: [], omitted: 0, invalid: true } })).toEqual({ list: [], omitted: 0, invalid: true });
    expect(chartImages(oci)).toBeNull();
  });

  it("R-OCI-060 an OCI chart names its images and its provenance in the blocks a Helm repository's chart shows", () => {
    const layer = (mediaType: string) => ({ digest: `sha256:${'cd'.repeat(32)}`, mediaType, size: 600 });
    const signed = {
      ...oci,
      images: helm.images,
      blobs: { [digest]: { layers: [layer('application/vnd.cncf.helm.chart.content.v1.tar+gzip'), layer('application/vnd.cncf.helm.chart.provenance.v1.prov')] } },
    };
    expect(chartImages(signed)).toEqual(chartImages(helm));
    expect(chartProvenanceStored('oci', signed, [])).toBe(true);
    expect(chartProvenanceStored('oci', { ...signed, blobs: { [digest]: { layers: [layer('application/vnd.cncf.helm.chart.content.v1.tar+gzip')] } } }, [])).toBe(false);
    // A Helm repository's chart by its .prov beside the archive; an image, and a version of another format, have no provenance block.
    expect(chartProvenanceStored('helm', helm, [{ path: 'charts/gateway/gateway-1.4.0.tgz' }, { path: 'charts/gateway/gateway-1.4.0.tgz.prov' }])).toBe(true);
    expect(chartProvenanceStored('helm', helm, [{ path: 'charts/gateway/gateway-1.4.0.tgz' }])).toBe(false);
    expect(chartProvenanceStored('oci', { ...signed, kind: 'image' }, [])).toBeNull();
    expect(chartProvenanceStored('npm', signed, [])).toBeNull();
  });

  it('R-HELM-021 a dependency at an oci:// address or in a folder names no chart of a chart repository, so it is never looked up', () => {
    const groups = [
      {
        label: null,
        text: null,
        entries: chartOf(helm)!.dependencies.map((d) => ({
          alternatives: [{ name: d.chartRepository ? d.name : '', written: d.name, qualifiers: d.range }],
          mark: null,
        })),
      },
    ];
    expect(dependencyNames(groups)).toEqual(['redis']);
  });
});
