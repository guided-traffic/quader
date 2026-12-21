import { createHash, createPrivateKey, createPublicKey, KeyObject, sign } from 'node:crypto';
import { createServer } from 'node:http';
import { AddressInfo } from 'node:net';
import { APIRequestContext } from '@playwright/test';
import { zipArchive } from './advisories';
import { edge } from './paths';
import { patient } from './seed';

/*
 * The VS Code extensions of the renders (formats/vsx.md R-VSX-015): a stub of an Open VSX registry on this machine's loopback, which the
 * profile's egress policy lets a remote reach (deploy/ui-dev/config.sh), and the downloads through the remote vsx-remote that store two
 * versions of one extension. The seed reaches no public upstream: the stub answers only while the seed fills the remote, and the remote
 * fetches nothing in the background (its downloadOnProbe is off). Each .vsix is a zip of a few hundred bytes, the same on every run; the
 * registry's key is an Ed25519 key of a fixed seed, so its signatures are the same too.
 *
 *   1.4.0   signed by the registry's key, which the stub serves: the store reads the signature valid by the key the remote stored
 *   1.3.0   signed by a key the stub no longer serves: stored as Key unavailable, and the store's verdict is No key
 */

/** The remote, the project that holds it, and the extension it stores, by its folded ID (R-VSX-003). */
export const vsxRepos = { remote: 'vsx-remote' } as const;
export const vsxExtension = { format: 'vsx', name: 'acme.portal-tools', namespace: 'Acme', extension: 'portal-tools', signed: '1.4.0', keyless: '1.3.0' } as const;

/**
 * The stored path of a version's .vsix in the remote (formats/vsx.md R-VSX-012): Open VSX's path with the namespace and the name folded.
 * An extension has no version page before its view, so the renders show the stored file's page, which carries the file's signatures.
 */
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

/** The .vsix of a version, as vsce writes it: its manifest, [Content_Types].xml, its package.json and its script. */
function vsix(version: string): Buffer {
  const { namespace: ns, extension: name } = vsxExtension;
  const manifest = `<?xml version="1.0" encoding="utf-8"?>
<PackageManifest Version="2.0.0" xmlns="http://schemas.microsoft.com/developer/vsx-schema/2011">
  <Metadata>
    <Identity Language="en-US" Id="${name}" Version="${version}" Publisher="${ns}"/>
    <DisplayName>Portal tools</DisplayName>
    <Description xml:space="preserve">Snippets, tasks and a schema of the customer portal's configuration.</Description>
    <Properties>
      <Property Id="Microsoft.VisualStudio.Code.Engine" Value="^1.90.0" />
      <Property Id="Microsoft.VisualStudio.Code.ExtensionDependencies" Value="" />
      <Property Id="Microsoft.VisualStudio.Code.ExtensionPack" Value="" />
      <Property Id="Microsoft.VisualStudio.Code.ExtensionKind" Value="workspace" />
    </Properties>
  </Metadata>
  <Installation><InstallationTarget Id="Microsoft.VisualStudio.Code"/></Installation>
  <Assets><Asset Type="Microsoft.VisualStudio.Code.Manifest" Path="extension/package.json" Addressable="true" /></Assets>
</PackageManifest>`;
  const pkg = JSON.stringify({ name, displayName: 'Portal tools', version, publisher: ns, engines: { vscode: '^1.90.0' }, extensionDependencies: [], extensionPack: [] });
  return zipArchive([
    { name: 'extension.vsixmanifest', data: Buffer.from(manifest) },
    { name: '[Content_Types].xml', data: Buffer.from('<?xml version="1.0" encoding="utf-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>') },
    { name: 'extension/package.json', data: Buffer.from(pkg) },
    { name: 'extension/extension.js', data: Buffer.from('exports.activate = () => {};\n') },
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

/** The versions the stub holds, newest first, each with the key that signed it. */
const versions = [
  { version: vsxExtension.signed, key: servedKey, published: '2026-12-08T09:15:00.250250Z' },
  { version: vsxExtension.keyless, key: retiredKey, published: '2026-11-17T14:40:00.125125Z' },
] as const;

/** Starts the stub of the registry on {@link stubPort}: its versions' page, document and files, and the key it still serves. */
function startRegistry(): Promise<{ close: () => Promise<void> }> {
  const { namespace: ns, extension: name } = vsxExtension;
  const dir = (v: string): string => `api/${ns}/${name}/${v}/file/`;
  const file = (v: string, ext: string): string => `${ns}.${name}-${v}${ext}`;
  const object = (v: (typeof versions)[number]) => ({
    namespace: ns,
    name,
    version: v.version,
    targetPlatform: 'universal',
    preRelease: false,
    timestamp: v.published,
    displayName: 'Portal tools',
    description: "Snippets, tasks and a schema of the customer portal's configuration.",
    license: 'MIT',
    files: {
      download: `${vsxStubUrl}${dir(v.version)}${file(v.version, '.vsix')}`,
      sha256: `${vsxStubUrl}${dir(v.version)}${file(v.version, '.sha256')}`,
      manifest: `${vsxStubUrl}${dir(v.version)}package.json`,
      vsixmanifest: `${vsxStubUrl}${dir(v.version)}extension.vsixmanifest`,
      signature: `${vsxStubUrl}${dir(v.version)}${file(v.version, '.sigzip')}`,
      publicKey: `${vsxStubUrl}api/-/public-key/${v.key.id}`,
    },
    engines: { vscode: '^1.90.0' },
    dependencies: [],
    bundledExtensions: [],
    extensionKind: ['workspace'],
    verified: false,
    deprecated: false,
  });
  const server = createServer((req, res) => {
    const url = new URL(req.url ?? '/', vsxStubUrl);
    const path = url.pathname.slice(1);
    const send = (type: string, body: Buffer | string): void => {
      res.writeHead(200, { 'Content-Type': type }).end(body);
    };
    const json = (body: unknown): void => send('application/json', JSON.stringify(body));
    if (path === 'api/v2/-/query') {
      const ours = url.searchParams.get('namespaceName')?.toLowerCase() === ns.toLowerCase() && url.searchParams.get('extensionName')?.toLowerCase() === name;
      const all = ours ? versions.map(object) : [];
      return json({ offset: 0, totalSize: all.length, extensions: all });
    }
    if (path.toLowerCase() === `api/${ns}/${name}`.toLowerCase()) return json(object(versions[0]));
    if (path === `api/-/public-key/${servedKey.id}`) return send('application/x-pem-file', servedKey.pem);
    for (const v of versions) {
      if (!path.startsWith(dir(v.version))) continue;
      const bytes = vsix(v.version);
      switch (path.slice(dir(v.version).length)) {
        case file(v.version, '.vsix'):
          return send('application/octet-stream', bytes);
        case file(v.version, '.sha256'):
          return send('text/plain', createHash('sha256').update(bytes).digest('hex'));
        case file(v.version, '.sigzip'):
          return send('application/zip', sigzip(bytes, v.key));
      }
    }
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

/**
 * Downloads the two versions' .vsix through the remote as an editor does, which stores each with its signature's files; the signature
 * job checks them afterwards. A database of an earlier run holds them: each answer is then the stored one.
 */
export async function seedVsx(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const registry = await startRegistry();
  try {
    const { namespace: ns, extension: name } = vsxExtension;
    for (const v of versions) {
      const path = `api/${ns}/${name}/${v.version}/file/${ns}.${name}-${v.version}.vsix`;
      const res = await patient(() => ctx.get(`/api/vsx/${project}/${vsxRepos.remote}/${path}`, { headers: { Authorization: `Bearer ${token}` } }));
      if (res.status() !== 200) throw new Error(`the .vsix of ${ns}.${name} ${v.version}: ${res.status()} ${(await res.text()).slice(0, 300)}`);
      await res.body();
    }
  } finally {
    await registry.close();
  }
}
