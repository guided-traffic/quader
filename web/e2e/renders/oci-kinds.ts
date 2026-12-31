import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { gunzipSync } from 'node:zlib';
import { APIRequestContext, Page, expect } from '@playwright/test';
import { root } from './paths';
import { expectStatus, mainProject, patient, registryToken, rootfsOf } from './seed';

/*
 * The OCI artifacts that are no image beside the images of `facts` (formats/oci.md R-OCI-053, R-OCI-054), each as its client writes it:
 *
 *   builds/portal-api  an image `1.4.0` and BuildKit's cache of its build in both forms, `buildcache` (an image manifest, BuildKit's
 *                      default) and `buildcache-index` (the index form), from the fixture of manifest/testdata/buildcache; the cache is
 *                      never the package's latest
 *   wasm/http-router   a WebAssembly component as wkg pushes it (the config of the recording of R-OCI-054), targeting a world, with twelve
 *                      exports and eight imports
 *   wasm/hello-core    a core module as wkg pushes it: an empty component member and no interface
 *   charts/signed      a Helm chart as `helm push` pushes it with its .prov (R-OCI-060): two images and a provenance layer
 *
 * Every blob is a few hundred bytes; a run again pushes the same bytes.
 */
export const ociKinds = {
  cache: { name: 'builds/portal-api', image: '1.4.0', tag: 'buildcache', index: 'buildcache-index' },
  component: { name: 'wasm/http-router', tag: '0.3.2' },
  module: { name: 'wasm/hello-core', tag: '0.1.0' },
  // charts/signed: a Helm chart as `helm push` pushes it with its .prov (R-OCI-060): the signed chart of test/integration/helmlocal/testdata
  // as the chart layer, its provenance as the provenance layer, and two images in the annotation of its Chart.yaml.
  chart: { name: 'charts/signed', tag: '0.1.0' },
} as const;

/** The Details tab of an OCI chart: its images and its provenance with the signature's badge (R-OCI-060). */
export async function* chartProvenance(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="chart-images"]')).toBeVisible();
  await expect(page.locator('main [data-testid="chart-provenance"]')).toBeVisible();
  yield '';
}

/** The Details tab of a WebAssembly component: its world, platform, author, time and interfaces (R-OCI-054). */
export async function* wasmFacts(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="wasm-facts"]')).toBeVisible();
  yield '';
}

const ociManifest = 'application/vnd.oci.image.manifest.v1+json';
const ociIndex = 'application/vnd.oci.image.index.v1+json';
const digestOf = (b: Buffer): string => `sha256:${createHash('sha256').update(b).digest('hex')}`;
const json = (v: unknown): Buffer => Buffer.from(JSON.stringify(v));

export async function seedOciKinds(ctx: APIRequestContext, edge: string, pat: string): Promise<void> {
  const push = async (name: string) => {
    const repo = `${mainProject}/images/${name}`;
    const auth = { Authorization: `Bearer ${await registryToken(ctx, edge, pat, repo)}` };
    return {
      blob: async (b: Buffer): Promise<{ digest: string; size: number }> => {
        const digest = digestOf(b);
        if ((await ctx.head(`/v2/${repo}/blobs/${digest}`, { headers: auth })).status() !== 200) {
          const start = await ctx.post(`/v2/${repo}/blobs/uploads/`, { headers: auth });
          await expectStatus(start, [202], `start upload ${repo}`);
          const location = new URL(start.headers()['location'] ?? '', edge);
          location.searchParams.set('digest', digest);
          const put = await ctx.put(location.pathname + location.search, { data: b, headers: { ...auth, 'Content-Type': 'application/octet-stream' } });
          await expectStatus(put, [201], `upload blob ${repo}`);
        }
        return { digest, size: b.length };
      },
      manifest: async (ref: string, body: Buffer, type: string): Promise<void> => {
        const res = await patient(() => ctx.put(`/v2/${repo}/manifests/${ref}`, { data: body, headers: { ...auth, 'Content-Type': type } }));
        await expectStatus(res, [201], `push ${repo}:${ref}`);
      },
    };
  };

  // builds/portal-api: an image, then the cache of its build in both forms.
  const cache = await push(ociKinds.cache.name);
  const fixture = join(root, 'internal', 'formats', 'oci', 'manifest', 'testdata', 'buildcache');
  for (const f of ['cache-config.json', 'layer-1.tar.gz', 'layer-2.tar.gz']) await cache.blob(readFileSync(join(fixture, f)));
  const layer = readFileSync(join(fixture, 'layer-1.tar.gz'));
  const imageConfig = await cache.blob(json({ architecture: 'amd64', os: 'linux', rootfs: rootfsOf([gunzipSync(layer)]), config: {} }));
  const imageLayer = await cache.blob(layer);
  await cache.manifest(
    ociKinds.cache.image,
    json({
      schemaVersion: 2,
      mediaType: ociManifest,
      config: { mediaType: 'application/vnd.oci.image.config.v1+json', ...imageConfig },
      layers: [{ mediaType: 'application/vnd.oci.image.layer.v1.tar+gzip', ...imageLayer }],
    }),
    ociManifest,
  );
  await cache.manifest(ociKinds.cache.tag, readFileSync(join(fixture, 'manifest.json')), ociManifest);
  await cache.manifest(ociKinds.cache.index, readFileSync(join(fixture, 'index.json')), ociIndex);

  // The two WebAssembly artifacts, each a config and the module's layer, named by its title as wkg names it.
  const wasm = async (name: string, tag: string, file: string, config: Record<string, unknown>, module: Buffer): Promise<void> => {
    const p = await push(name);
    const layer = await p.blob(module);
    const cfg = await p.blob(json({ ...config, layerDigests: [layer.digest] }));
    await p.manifest(
      tag,
      json({
        config: { ...cfg, mediaType: 'application/vnd.wasm.config.v0+json' },
        layers: [{ annotations: { 'org.opencontainers.image.title': file }, ...layer, mediaType: 'application/wasm' }],
        mediaType: ociManifest,
        schemaVersion: 2,
      }),
      ociManifest,
    );
  };
  const iface = (pkg: string, names: readonly string[]): string[] => names.map((n) => `${pkg}/${n}@0.2.6`);
  await wasm(
    ociKinds.component.name,
    ociKinds.component.tag,
    'http_router.wasm',
    {
      created: '2026-12-08T14:31:22.904117Z',
      author: 'Portal platform team <platform@example-company.com>',
      architecture: 'wasm',
      os: 'wasip2',
      component: {
        target: 'example-company:http-router/router@0.3.2',
        exports: [
          'wasi:http/incoming-handler@0.2.6',
          ...['routes', 'middleware', 'rate-limit', 'auth-session', 'cors', 'compression', 'metrics', 'health', 'tracing', 'feature-flags', 'config'].map(
            (n) => `example-company:http-router/${n}@0.3.2`,
          ),
        ],
        imports: [
          ...iface('wasi:http', ['types', 'outgoing-handler']),
          ...iface('wasi:io', ['streams', 'error', 'poll']),
          ...iface('wasi:clocks', ['monotonic-clock', 'wall-clock']),
          'wasi:random/random@0.2.6',
        ],
      },
    },
    Buffer.concat([Buffer.from([0x00, 0x61, 0x73, 0x6d, 0x0d, 0x00, 0x01, 0x00]), Buffer.alloc(480, 1)]),
  );
  await wasm(
    ociKinds.module.name,
    ociKinds.module.tag,
    'hello_core.wasm',
    { created: '2026-12-08T14:35:02.118733Z', author: null, architecture: 'wasm', os: 'wasip2', component: { exports: [], imports: [], target: null } },
    Buffer.concat([Buffer.from([0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00]), Buffer.alloc(240, 2)]),
  );

  // charts/signed: the config (Chart.yaml as JSON), the chart layer and the provenance layer, as `helm push` writes them.
  const chart = await push(ociKinds.chart.name);
  const signed = join(root, 'test', 'integration', 'helmlocal', 'testdata');
  const chartLayer = await chart.blob(readFileSync(join(signed, 'signed-0.1.0.tgz')));
  const provLayer = await chart.blob(readFileSync(join(signed, 'signed-0.1.0.tgz.prov')));
  const chartConfig = await chart.blob(
    json({
      apiVersion: 'v2',
      name: 'signed',
      description: 'A signed chart',
      type: 'application',
      version: ociKinds.chart.tag,
      annotations: {
        'artifacthub.io/images': '- name: gateway\n  image: registry.example-company.com/platform/gateway:2.4.1\n- name: redis\n  image: docker.io/library/redis:7.4\n',
      },
    }),
  );
  await chart.manifest(
    ociKinds.chart.tag,
    json({
      schemaVersion: 2,
      mediaType: ociManifest,
      config: { mediaType: 'application/vnd.cncf.helm.config.v1+json', ...chartConfig },
      layers: [
        { mediaType: 'application/vnd.cncf.helm.chart.content.v1.tar+gzip', ...chartLayer },
        { mediaType: 'application/vnd.cncf.helm.chart.provenance.v1.prov', ...provLayer },
      ],
      annotations: { 'org.opencontainers.image.title': 'signed', 'org.opencontainers.image.version': ociKinds.chart.tag },
    }),
    ociManifest,
  );
}
