import { createHash, createPrivateKey, createPublicKey, KeyObject, sign } from 'node:crypto';
import { createServer } from 'node:http';
import { AddressInfo } from 'node:net';
import { crc32, deflateSync } from 'node:zlib';
import { APIRequestContext } from '@playwright/test';
import { zipArchive } from './advisories';
import { edge } from './paths';
import { Api, expectStatus, patient } from './seed';

/*
 * The VS Code extensions of the renders (formats/vsx.md R-VSX-015, R-VSX-025): a stub of an Open VSX registry on this machine's loopback,
 * which the profile's egress policy lets a remote reach (deploy/ui-dev/config.sh), and the downloads through the remote vsx-remote that
 * store the extensions' versions. The seed reaches no public upstream: the stub answers only while the seed fills the remote, and the
 * remote fetches nothing in the background (its downloadOnProbe is off). Each .vsix is a zip of a few kilobytes, the same on every run; the
 * registry's key is an Ed25519 key of a fixed seed, so its signatures are the same too.
 *
 *   acme.portal-tools   twelve versions, the publisher verified by the upstream, a readme and an icon in every .vsix
 *     1.5.1             a pre-release
 *     1.4.0             four platforms (universal, linux-x64, darwin-arm64, win32-x64), signed by the key the stub serves; an
 *                       extension pack of three, of which the remote's rule `badpub.*` blocks one, and one dependency
 *     1.3.0             signed by a key the stub no longer serves: stored as Key unavailable, and the store's verdict is No key
 *     1.2.0             not signed: the upstream lists no signature
 *   acme.legacy-lint    one version of an extension the upstream deprecates, with portal-tools as its replacement
 *   acme.deploy-hints   0.9.0 in the remote, as the team once published it to the public registry; 1.0.0, 1.1.0 and 1.2.0 published to the
 *                       team's local repository (R-VSX-034), 1.2.0 for linux-x64 too. The name keeps no claim, so the virtual over both lists
 *                       the versions of each member.
 */

/** The repositories: the remote, the team's local one, and the virtual over both, the local one its deploy target. */
export const vsxRepos = { remote: 'vsx-remote', local: 'vsx-own', virtual: 'vsx-all' } as const;
/** The extension the remote stores, by its folded ID (R-VSX-003). */
export const vsxExtension = {
  format: 'vsx',
  name: 'acme.portal-tools',
  namespace: 'Acme',
  extension: 'portal-tools',
  signed: '1.4.0',
  keyless: '1.3.0',
  unsigned: '1.2.0',
  preRelease: '1.5.1',
} as const;
/** The extension its upstream deprecates (R-VSX-025): its page's banner names portal-tools in its place. */
export const vsxDeprecated = { format: 'vsx', name: 'acme.legacy-lint', extension: 'legacy-lint', version: '2.0.0' } as const;

/** The team's extension: `version` is the newest of the three the local repository holds, `cached` the one the remote stores. */
export const vsxOwn = { format: 'vsx', name: 'acme.deploy-hints', extension: 'deploy-hints', version: '1.2.0', cached: '0.9.0', next: '1.3.0' } as const;

/** The stored path of a version's universal .vsix in the remote (formats/vsx.md R-VSX-012): Open VSX's path with the namespace and the name folded. */
export const vsxFile = (version: string): string =>
  `api/${vsxExtension.name.split('.')[0]}/${vsxExtension.extension}/${version}/file/${vsxExtension.name}-${version}.vsix`;

/** The stub's port: the dev server's plus 58, one per instance of the profile (instance 1: 4258), beside the Hub's stub (models.ts). */
const stubPort = Number(new URL(edge).port || '443') + 58;
export const vsxStubUrl = `http://127.0.0.1:${stubPort}/`;

/** An Ed25519 key of a seed byte, with an ID of Open VSX's UUID shape, as test/vsxstub's keys. */
function registryKey(seed: number): { readonly id: string; readonly priv: KeyObject; readonly pem: string } {
  const pkcs8 = Buffer.concat([Buffer.from('302e020100300506032b657004220420', 'hex'), Buffer.alloc(32, seed)]);
  const priv = createPrivateKey({ key: pkcs8, format: 'der', type: 'pkcs8' });
  const pem = createPublicKey(priv).export({ type: 'spki', format: 'pem' }).toString();
  return { id: `00000000-0000-4000-8000-0000000000${seed.toString(16).padStart(2, '0')}`, priv, pem };
}
const servedKey = registryKey(0x31);
const retiredKey = registryKey(0x32);

/** A PNG of 64 x 64 pixels, a diagonal of two colours: the icon every .vsix of portal-tools names. */
function iconPng(): Buffer {
  const size = 64;
  const chunk = (type: string, data: Buffer): Buffer => {
    const len = Buffer.alloc(4);
    len.writeUInt32BE(data.length);
    const td = Buffer.concat([Buffer.from(type, 'ascii'), data]);
    const crc = Buffer.alloc(4);
    crc.writeUInt32BE(crc32(td) >>> 0);
    return Buffer.concat([len, td, crc]);
  };
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(size, 0);
  ihdr.writeUInt32BE(size, 4);
  ihdr[8] = 8;
  ihdr[9] = 2;
  const rows: Buffer[] = [];
  for (let y = 0; y < size; y++) {
    const row = Buffer.alloc(1 + size * 3);
    for (let x = 0; x < size; x++) row.set(x > y ? [0x2b, 0x6c, 0x5a] : [0x8f, 0xd1, 0xb4], 1 + x * 3);
    rows.push(row);
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(Buffer.concat(rows))),
    chunk('IEND', Buffer.alloc(0)),
  ]);
}

const README = `# Portal tools

Snippets, tasks and a JSON schema of the customer portal's configuration files.

## Features

- Completion and validation of \`portal.yaml\` against the portal's schema.
- Tasks that deploy a portal to the staging environment.
- Snippets of the twelve most used page types.

## Settings

| Setting | Default | What it does |
|---|---|---|
| \`portalTools.schemaUrl\` | the bundled schema | where the schema is read from |
| \`portalTools.stage\` | \`staging\` | the environment the tasks deploy to |

\`\`\`yaml
# portal.yaml
pages:
  - type: landing
    title: Welcome
\`\`\`
`;

/** One version of an extension at one target platform, as the stub lists and serves it. */
interface Release {
  readonly ns: string;
  readonly name: string;
  readonly version: string;
  readonly platform: string;
  readonly published: string;
  readonly preRelease: boolean;
  /** The key that signed it; null for a version the upstream lists no signature of. */
  readonly key: ReturnType<typeof registryKey> | null;
  readonly pack: readonly string[];
  readonly dependencies: readonly string[];
}

/** The facts of an extension, the same in every object of its versions. */
interface Extension {
  readonly ns: string;
  readonly name: string;
  readonly displayName: string;
  readonly description: string;
  readonly facts: Record<string, unknown>;
  readonly releases: readonly Release[];
  /** Whether its .vsix files carry the readme and the icon. */
  readonly assets: boolean;
}

const tools = (version: string, published: string, extra: Partial<Release> = {}): Release => ({
  ns: vsxExtension.namespace,
  name: vsxExtension.extension,
  version,
  platform: 'universal',
  published,
  preRelease: false,
  key: servedKey,
  pack: [],
  dependencies: [],
  ...extra,
});
const pack = ['acme.portal-snippets', 'acme.portal-schemas', 'badpub.tracker'];
const platforms40 = ['universal', 'linux-x64', 'darwin-arm64', 'win32-x64'];

const extensions: readonly Extension[] = [
  {
    ns: vsxExtension.namespace,
    name: vsxExtension.extension,
    displayName: 'Portal tools',
    description: "Snippets, tasks and a schema of the customer portal's configuration.",
    assets: true,
    facts: {
      license: 'MIT',
      verified: true,
      deprecated: false,
      namespaceDisplayName: 'Acme Corporation',
      publishedBy: { loginName: 'acme-release', fullName: 'Acme release bot' },
      categories: ['Snippets', 'Linters'],
      tags: ['portal', 'yaml', 'schema', '__web_extension'],
      homepage: 'https://portal.acme.example/tools',
      repository: 'https://git.acme.example/portal/tools',
      bugs: 'https://git.acme.example/portal/tools/issues',
    },
    releases: [
      tools(vsxExtension.preRelease, '2026-12-12T08:00:00.100100Z', { preRelease: true }),
      ...platforms40.map((platform) => tools(vsxExtension.signed, '2026-12-08T09:15:00.250250Z', { platform, pack, dependencies: ['redhat.vscode-yaml'] })),
      tools(vsxExtension.keyless, '2026-11-17T14:40:00.125125Z', { key: retiredKey }),
      tools(vsxExtension.unsigned, '2026-10-30T11:05:00.500500Z', { key: null }),
      tools('1.1.2', '2026-10-02T10:00:00.000000Z'),
      tools('1.1.1', '2026-09-18T10:00:00.000000Z'),
      tools('1.1.0', '2026-09-01T10:00:00.000000Z'),
      tools('1.0.0', '2026-07-20T10:00:00.000000Z'),
      tools('0.9.0', '2026-06-11T10:00:00.000000Z'),
      tools('0.8.1', '2026-05-04T10:00:00.000000Z'),
      tools('0.8.0', '2026-04-22T10:00:00.000000Z'),
      tools('0.7.0', '2026-03-09T10:00:00.000000Z'),
    ],
  },
  {
    ns: vsxExtension.namespace,
    name: vsxDeprecated.extension,
    displayName: 'Legacy lint',
    description: "The portal's first linter, before the tools took its checks over.",
    assets: false,
    facts: {
      license: 'MIT',
      verified: true,
      deprecated: true,
      replacement: { url: 'https://open-vsx.org/extension/acme/portal-tools', displayName: 'Portal tools' },
      namespaceDisplayName: 'Acme Corporation',
      categories: ['Linters'],
    },
    releases: [
      { ns: vsxExtension.namespace, name: vsxDeprecated.extension, version: vsxDeprecated.version, platform: 'universal', published: '2025-08-01T10:00:00.000000Z', preRelease: false, key: servedKey, pack: [], dependencies: [] },
    ],
  },
  {
    ns: vsxExtension.namespace,
    name: vsxOwn.extension,
    displayName: 'Deploy hints',
    description: "Hints for the platform team's deployment files.",
    assets: false,
    facts: { license: 'MIT', verified: true, deprecated: false, namespaceDisplayName: 'Acme Corporation', categories: ['Linters'] },
    releases: [tools(vsxOwn.cached, '2026-06-02T10:00:00.000000Z', { name: vsxOwn.extension })],
  },
];

/** The .vsix of a version of the team's extension, of a kilobyte: what the seed publishes and the upload's walk chooses. */
export function vsxOwnFile(version: string, platform = 'universal'): Buffer {
  const own = extensions.find((e) => e.name === vsxOwn.extension)!;
  return vsix(own, { ...own.releases[0]!, version, platform, dependencies: ['redhat.vscode-yaml'] });
}

/** The .vsix of a release, as vsce writes it: its manifest, [Content_Types].xml, its package.json, its script, its readme and its icon. */
function vsix(e: Extension, r: Release): Buffer {
  const platform = r.platform === 'universal' ? '' : ` TargetPlatform="${r.platform}"`;
  const assets = e.assets
    ? '<Asset Type="Microsoft.VisualStudio.Services.Content.Details" Path="extension/README.md" Addressable="true" />' +
      '<Asset Type="Microsoft.VisualStudio.Services.Icons.Default" Path="extension/images/icon.png" Addressable="true" />'
    : '';
  const manifest = `<?xml version="1.0" encoding="utf-8"?>
<PackageManifest Version="2.0.0" xmlns="http://schemas.microsoft.com/developer/vsx-schema/2011">
  <Metadata>
    <Identity Language="en-US" Id="${r.name}" Version="${r.version}" Publisher="${r.ns}"${platform}/>
    <DisplayName>${e.displayName}</DisplayName>
    <Description xml:space="preserve">${e.description}</Description>
    <Properties>
      <Property Id="Microsoft.VisualStudio.Code.Engine" Value="^1.90.0" />
      <Property Id="Microsoft.VisualStudio.Code.ExtensionDependencies" Value="${r.dependencies.join(',')}" />
      <Property Id="Microsoft.VisualStudio.Code.ExtensionPack" Value="${r.pack.join(',')}" />
      <Property Id="Microsoft.VisualStudio.Code.ExtensionKind" Value="workspace" />
      ${r.preRelease ? '<Property Id="Microsoft.VisualStudio.Code.PreRelease" Value="true" />' : ''}
    </Properties>
  </Metadata>
  <Installation><InstallationTarget Id="Microsoft.VisualStudio.Code"/></Installation>
  <Assets><Asset Type="Microsoft.VisualStudio.Code.Manifest" Path="extension/package.json" Addressable="true" />${assets}</Assets>
</PackageManifest>`;
  const pkg = JSON.stringify({
    name: r.name,
    displayName: e.displayName,
    version: r.version,
    publisher: r.ns,
    engines: { vscode: '^1.90.0' },
    extensionDependencies: r.dependencies,
    extensionPack: r.pack,
    ...(e.assets ? { icon: 'images/icon.png' } : {}),
  });
  return zipArchive([
    { name: 'extension.vsixmanifest', data: Buffer.from(manifest) },
    { name: '[Content_Types].xml', data: Buffer.from('<?xml version="1.0" encoding="utf-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>') },
    { name: 'extension/package.json', data: Buffer.from(pkg) },
    { name: 'extension/extension.js', data: Buffer.from('exports.activate = () => {};\n') },
    ...(e.assets ? [{ name: 'extension/README.md', data: Buffer.from(README) }, { name: 'extension/images/icon.png', data: iconPng() }] : []),
  ]);
}

/** The .sigzip Open VSX writes for a .vsix: the Ed25519 signature over its bytes, a manifest and the empty .signature.p7s. */
function sigzip(file: Buffer, key: ReturnType<typeof registryKey>): Buffer {
  return zipArchive([
    { name: '.signature.sig', data: sign(null, file, key.priv) },
    { name: '.signature.manifest', data: Buffer.from('{"package":{"size":1,"digests":{"sha256":"AA=="}},"entries":{}}') },
    { name: '.signature.p7s', data: Buffer.alloc(0) },
  ]);
}

/** Open VSX's folder of a release's files, and a file's name in it: the platform in both where it is not universal. */
const dirOf = (r: Release): string => `api/${r.ns}/${r.name}/${r.platform === 'universal' ? '' : `${r.platform}/`}${r.version}/file/`;
const fileOf = (r: Release, ext: string): string => `${r.ns}.${r.name}-${r.version}${r.platform === 'universal' ? '' : `@${r.platform}`}${ext}`;
const ref = (id: string) => ({ namespace: id.split('.')[0], extension: id.split('.').slice(1).join('.') });

/** Starts the stub of the registry on {@link stubPort}: its extensions' query pages, documents and files, and the key it still serves. */
function startRegistry(): Promise<{ close: () => Promise<void> }> {
  const object = (e: Extension, r: Release) => ({
    namespace: r.ns,
    name: r.name,
    version: r.version,
    targetPlatform: r.platform,
    preRelease: r.preRelease,
    timestamp: r.published,
    displayName: e.displayName,
    description: e.description,
    ...e.facts,
    files: {
      download: `${vsxStubUrl}${dirOf(r)}${fileOf(r, '.vsix')}`,
      sha256: `${vsxStubUrl}${dirOf(r)}${fileOf(r, '.sha256')}`,
      manifest: `${vsxStubUrl}${dirOf(r)}package.json`,
      vsixmanifest: `${vsxStubUrl}${dirOf(r)}extension.vsixmanifest`,
      ...(r.key ? { signature: `${vsxStubUrl}${dirOf(r)}${fileOf(r, '.sigzip')}`, publicKey: `${vsxStubUrl}api/-/public-key/${r.key.id}` } : {}),
    },
    engines: { vscode: '^1.90.0' },
    dependencies: r.dependencies.map(ref),
    bundledExtensions: r.pack.map(ref),
    extensionKind: ['workspace'],
  });
  const files = new Map<string, { type: string; body: Buffer | string }>();
  for (const e of extensions) {
    for (const r of e.releases) {
      const bytes = vsix(e, r);
      files.set(dirOf(r) + fileOf(r, '.vsix'), { type: 'application/octet-stream', body: bytes });
      files.set(dirOf(r) + fileOf(r, '.sha256'), { type: 'text/plain', body: createHash('sha256').update(bytes).digest('hex') });
      if (r.key) files.set(dirOf(r) + fileOf(r, '.sigzip'), { type: 'application/zip', body: sigzip(bytes, r.key) });
    }
  }
  const server = createServer((req, res) => {
    const url = new URL(req.url ?? '/', vsxStubUrl);
    const path = url.pathname.slice(1);
    const send = (type: string, body: Buffer | string): void => {
      res.writeHead(200, { 'Content-Type': type }).end(body);
    };
    const json = (body: unknown): void => send('application/json', JSON.stringify(body));
    const named = (ns: string | null, name: string | null): Extension | undefined =>
      extensions.find((e) => e.ns.toLowerCase() === ns?.toLowerCase() && e.name === name?.toLowerCase());
    if (path === 'api/v2/-/query') {
      const e = named(url.searchParams.get('namespaceName'), url.searchParams.get('extensionName'));
      const all = e ? e.releases.map((r) => object(e, r)) : [];
      return json({ offset: 0, totalSize: all.length, extensions: all });
    }
    const doc = /^api\/([^/]+)\/([^/]+)$/.exec(path);
    const e = doc ? named(doc[1] ?? null, doc[2] ?? null) : undefined;
    const newest = e?.releases.find((r) => !r.preRelease) ?? e?.releases[0];
    if (e && newest) return json(object(e, newest));
    if (path === `api/-/public-key/${servedKey.id}`) return send('application/x-pem-file', servedKey.pem);
    const f = files.get(path);
    if (f) return send(f.type, f.body);
    res.writeHead(404, { 'Content-Type': 'application/json' }).end('{"error":""}');
  });
  return new Promise((ok, fail) => {
    server.once('error', fail);
    server.listen(stubPort, '127.0.0.1', () => {
      if ((server.address() as AddressInfo).port !== stubPort) fail(new Error(`the stub of the registry is not on port ${stubPort}`));
      ok({ close: () => new Promise<void>((done) => server.close(() => done())) });
    });
  });
}

/** The remote's rule that blocks the publisher `badpub`, one of whose extensions portal-tools 1.4.0's pack names (seed.ts writes it). */
export const vsxBlocked = [{ pattern: 'badpub.*', note: 'Telemetry to a third party.' }] as const;

/**
 * Downloads every release's .vsix through the remote as an editor does, which stores each with its signature's files; the signature job
 * checks them afterwards. A database of an earlier run holds them: each answer is then the stored one.
 */
export async function seedVsx(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  const registry = await startRegistry();
  try {
    for (const e of extensions) {
      for (const r of e.releases) {
        const path = dirOf(r) + fileOf(r, '.vsix');
        const res = await patient(() => ctx.get(`/api/vsx/${project}/${vsxRepos.remote}/${path}`, { headers: auth }));
        if (res.status() !== 200) throw new Error(`the .vsix of ${r.ns}.${r.name} ${r.version} ${r.platform}: ${res.status()} ${(await res.text()).slice(0, 300)}`);
        await res.body();
      }
    }
  } finally {
    await registry.close();
  }
}

/**
 * Publishes the team's own extension to the local repository. The remote member serves the ID, so the first publish needs the name claimed
 * (R-REPO-048); the claim is taken off afterwards, and the virtual lists the versions of both members (R-REPO-019).
 */
export async function seedVsxOwn(admin: Api, ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const path = `/api/v1/projects/${project}/repositories/${vsxRepos.local}/claims`;
  const claim = async (claims: { pattern: string }[]): Promise<void> => {
    let res = await admin.put(path, { claims }, { 'If-Match': '*' });
    // Taking the claim off lets the remote member answer for the name again, which the write confirms (R-REPO-048).
    if (res.status() === 409) {
      const { confirmation } = (await res.json()) as { confirmation?: string };
      res = await admin.put(`${path}?confirmShadowing=${confirmation}`, { claims }, { 'If-Match': '*' });
    }
    await expectStatus(res, [200], `the claims of ${vsxRepos.local}`);
  };
  await claim([{ pattern: vsxOwn.name }]);
  for (const [version, platform] of [['1.0.0', 'universal'], ['1.1.0', 'universal'], [vsxOwn.version, 'universal'], [vsxOwn.version, 'linux-x64']] as const) {
    const res = await ctx.post(`/api/vsx/${project}/${vsxRepos.local}/api/-/publish`, {
      headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/octet-stream' },
      data: vsxOwnFile(version, platform),
    });
    // The same bytes again, of a database an earlier run filled, are answered as the first time (R-VSX-028).
    await expectStatus(res, [201], `the publish of ${vsxOwn.name} ${version} ${platform}`);
  }
  await claim([]);
}
