import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { APIRequestContext, Page, expect } from '@playwright/test';
import { Schema, amend } from './answer';
import { edge, root } from './paths';
import { expectStatus, mainProject, otherProject, patient, registryToken, remoteCache, remoteImage, tarGz } from './seed';

/*
 * The Helm charts of the renders (formats/helm.md R-HELM-011, R-HELM-021). The seed uploads through the repository's /files/ address at
 * each archive's canonical path, as the screen's Upload chart does: each archive a few hundred bytes, its Chart.yaml with every fact the
 * page shows. A remote of the local repository in the other project reads its index; nothing is fetched from a public repository.
 *
 *   gateway 1.4.0   app version, Kubernetes version, keywords, two maintainers, three dependencies (one of this repository, one at an
 *                   oci:// address with an alias, one with a condition), values.yaml and a README; four images in its annotation: one
 *                   and one with its digest at an address of this installation, one of a remote, one of Docker Hub nobody fetched
 *   gateway 1.3.0   deprecated through the platform (R-HELM-012)
 *   redis 19.0.0    the dependency gateway names in this repository, so its name links
 *   signed 0.1.0    the integration test's archive with its provenance file (test/integration/helmlocal/testdata)
 */

/** The repositories: the local one the seed uploads to, and a remote of it. */
export const helmRepos = { local: 'charts', cache: 'charts-cache' } as const;

/** The chart as the screens open it. */
export const helmChart = { format: 'helm', name: 'gateway', repo: helmRepos.local, version: '1.4.0', deprecated: '1.3.0' } as const;

/** The chart with its provenance file. */
export const helmSigned = { format: 'helm', name: 'signed', repo: helmRepos.local, version: '0.1.0' } as const;

/**
 * The Details tab of the chart with its images graded (R-HELM-022). The images held are the server's answer; their grades are set in the
 * browser, since the render backend scans no image: one clean, one with findings, one whose scan waits. The fourth image is held nowhere.
 */
export async function* helmChartImages(page: Page): AsyncGenerator<string> {
  const url = '**/api/v1/packages/*/versions/*/images';
  const grades: Partial<Schema<'VulnerabilityGrade'>>[] = [
    { grade: 'S', state: 'checked', evaluation: 'evaluated', os: 'Alpine 3.22', checkedAt: '2026-12-28T06:12:44Z' },
    {
      grade: 'D',
      state: 'checked',
      evaluation: 'evaluated',
      os: 'Debian 13',
      checkedAt: '2026-12-28T06:12:51Z',
      open: { critical: 2, high: 14, medium: 37, low: 61, none: 0, unknown: 0 },
      fixable: 23,
    },
    { grade: 'N/A', state: 'queued', stateSince: '2026-12-28T06:12:51Z' },
  ];
  await page.route(url, (route) =>
    amend<'PackageVersionImages'>(route, (body) => {
      body.items.forEach((image, i) => {
        if (image.held?.vulnerabilityGrade) Object.assign(image.held.vulnerabilityGrade, grades[i]);
      });
      return body;
    }),
  );
  await page.reload();
  await expect(page.locator('main quader-chart-images tbody a')).toHaveCount(3);
  yield '';
  await page.unroute(url);
}

/** An address of the installation (server.additional_base_urls of deploy/ui-dev/config.sh), as a chart names its images. */
const registry = 'packages.dmz-berlin.example.com';

/** The image the gateway chart pins by its digest, one of `images` (seed.ts). */
const pinned = { name: 'portal/api', tag: '1.4.0' } as const;

/** The digest the registry answers for the pinned image: the seed pushed it before the charts. */
async function pinnedDigest(ctx: APIRequestContext, pat: string): Promise<string> {
  const repo = `${mainProject}/images/${pinned.name}`;
  const headers = { Authorization: `Bearer ${await registryToken(ctx, edge, pat, repo, 'pull')}`, Accept: 'application/vnd.oci.image.manifest.v1+json' };
  const res = await patient(() => ctx.head(`/v2/${repo}/manifests/${pinned.tag}`, { headers }));
  await expectStatus(res, [200], `HEAD ${repo}:${pinned.tag}`);
  return res.headers()['docker-content-digest'] ?? '';
}

function chartYaml(name: string, version: string, digest: string): string {
  if (name === 'redis') {
    return ['apiVersion: v2', 'name: redis', `version: ${version}`, 'appVersion: 7.4.1', 'description: An in-memory store for the gateway\'s sessions.', 'type: application', ''].join('\n');
  }
  return [
    'apiVersion: v2',
    'name: gateway',
    `version: ${version}`,
    'appVersion: 2.4.1',
    'description: The ingress gateway of the payments team, with rate limits per tenant and the session store beside it.',
    'type: application',
    'kubeVersion: ">=1.29.0-0"',
    'home: https://git.example.invalid/payments/gateway',
    'sources:',
    '  - https://git.example.invalid/payments/gateway',
    'keywords:',
    '  - ingress',
    '  - gateway',
    '  - payments',
    'maintainers:',
    '  - name: Payments team',
    '    email: payments@example.invalid',
    '  - name: Ada Lovelace',
    'dependencies:',
    '  - name: redis',
    '    version: ^19.0.0',
    `    repository: https://charts.example.invalid/platform/`,
    '    condition: redis.enabled',
    '  - name: common',
    '    version: 2.x',
    '    repository: oci://registry.example.invalid/charts',
    '    alias: lib',
    '  - name: grafana-agent',
    '    version: ~0.42.0',
    '    repository: https://grafana.github.io/helm-charts/',
    '    condition: monitoring.enabled',
    'annotations:',
    '  artifacthub.io/license: Apache-2.0',
    '  artifacthub.io/images: |',
    '    - name: gateway',
    `      image: ${registry}/${mainProject}/images/portal/web:1.4.0`,
    '    - name: sessions',
    `      image: ${registry}/${mainProject}/images/${pinned.name}:${pinned.tag}@${digest}`,
    '    - name: agent',
    `      image: ${registry}/${otherProject}/${remoteCache.key}/${remoteImage.name}:${remoteImage.single}`,
    '    - name: envoy',
    '      image: docker.io/envoyproxy/envoy:v1.31.2',
    '',
  ].join('\n');
}

const VALUES = [
  '# The number of gateway pods.',
  'replicaCount: 2',
  'image:',
  '  repository: registry.example.invalid/payments/gateway',
  '  tag: ""',
  'redis:',
  '  enabled: true',
  'monitoring:',
  '  enabled: false',
  'limits:',
  '  requestsPerTenant: 200',
  '',
].join('\n');

const README = [
  '# gateway',
  '',
  'The ingress gateway of the payments team. It routes each tenant to its services and limits its requests.',
  '',
  '## Install',
  '',
  '```shell',
  'helm install gateway quader/gateway --set replicaCount=3',
  '```',
  '',
  'Set `redis.enabled=false` to use a session store of your own.',
  '',
].join('\n');

/** The archive `helm package` writes of a seeded version: the chart's directory with its Chart.yaml, values and README. */
function archive(name: string, version: string, digest: string): Buffer {
  const entries: [string, Buffer][] = [[`${name}/Chart.yaml`, Buffer.from(chartYaml(name, version, digest))]];
  if (name === 'gateway') {
    entries.push([`${name}/values.yaml`, Buffer.from(VALUES)], [`${name}/README.md`, Buffer.from(README)]);
  }
  return tarGz(entries);
}

/** Uploads the charts and the signed fixture, and deprecates gateway 1.3.0. A version stored already answers 409, which is kept. */
export async function seedHelm(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}`, 'Content-Type': 'application/octet-stream' };
  const put = async (path: string, data: Buffer): Promise<void> => {
    const res = await patient(() => ctx.put(`/files/${project}/${helmRepos.local}/${path}`, { data, headers: auth }));
    await expectStatus(res, [200, 201, 409], `upload ${path}`);
  };
  const digest = await pinnedDigest(ctx, token);
  for (const [name, version] of [
    ['redis', '19.0.0'],
    ['gateway', '1.3.0'],
    ['gateway', '1.4.0'],
  ] as const) {
    await put(`charts/${name}/${name}-${version}.tgz`, archive(name, version, digest));
  }
  const fixture = join(root, 'test', 'integration', 'helmlocal', 'testdata');
  await put('charts/signed/signed-0.1.0.tgz', readFileSync(join(fixture, 'signed-0.1.0.tgz')));
  await put('charts/signed/signed-0.1.0.tgz.prov', readFileSync(join(fixture, 'signed-0.1.0.tgz.prov')));
  const deprecation = `/api/v1/projects/${project}/repositories/${helmRepos.local}/packages/${helmChart.name}/deprecation`;
  const res = await patient(() => ctx.put(deprecation, { data: { version: helmChart.deprecated }, headers: { Authorization: `Bearer ${token}` } }));
  await expectStatus(res, [200], `deprecate gateway ${helmChart.deprecated}`);
}
