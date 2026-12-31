import { HttpHeaders } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiClient } from './client';
import { HttpNpmApi } from './npm-api';
import { npmTarballOf, npmTarballPath, readNpmManifest } from './npm-tarball';
import { ApiError } from './problem';
import { UploadTransfer } from './upload-transfer';

/** A tar entry as npm pack writes one: a ustar header of 512 bytes and the content padded to the next block. */
function entry(name: string, content: string, type = '0'): Uint8Array {
  const data = new TextEncoder().encode(content);
  const header = new Uint8Array(512);
  const put = (at: number, s: string) => header.set(new TextEncoder().encode(s), at);
  put(0, name);
  put(100, '0000644\0');
  put(124, `${data.length.toString(8).padStart(11, '0')}\0`);
  put(156, type);
  put(257, 'ustar\0');
  const out = new Uint8Array(512 + Math.ceil(data.length / 512) * 512);
  out.set(header);
  out.set(data, 512);
  return out;
}

/** The gzip stream of a tar archive of the entries, closed by its two zero blocks. */
async function tgz(...entries: Uint8Array[]): Promise<Blob> {
  const gzip = new CompressionStream('gzip');
  const writer = gzip.writable.getWriter();
  void Promise.all([...entries, new Uint8Array(1024)].map((e) => writer.write(e as Uint8Array<ArrayBuffer>))).then(() => writer.close());
  const out: BlobPart[] = [];
  const reader = gzip.readable.getReader();
  for (let r = await reader.read(); !r.done; r = await reader.read()) out.push(r.value);
  return new Blob(out);
}

const issued = { id: '9c1e0000-0000-4000-8000-000000000036', token: 'qdr_pat_x', expiresAt: '2026-12-10T10:05:00Z', publishPath: '/files/web/npm-local/' };

/** The transfer's answer of a deploy: its status, the server's npm-notice when it sent one, the item it stored. */
const stored = (body: unknown, notice?: string, status = 201) => ({ status, headers: new HttpHeaders(notice ? { 'npm-notice': notice } : {}), body });

function api(send: (...args: unknown[]) => Promise<unknown>) {
  const post = vi.fn(async () => ({ body: issued }));
  const del = vi.fn(async () => ({ status: 204, body: null }));
  const put = vi.fn(send);
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [{ provide: ApiClient, useValue: { post, delete: del } }, { provide: UploadTransfer, useValue: { sendForAnswer: put } }] });
  return { api: TestBed.runInInjectionContext(() => new HttpNpmApi()), post, del, put };
}

describe("The screens' upload of an npm package (R-NPM-036)", () => {
  it('R-NPM-036 reads the name and the version from the package.json of the tarball, after the entries before it, cleaned as npm cleans them', async () => {
    const file = await tgz(entry('package/README.md', '# ui\n'.repeat(200)), entry('package/package.json', '{"name":" @acme/ui ","version":"v1.3.0"}'));
    expect(await readNpmManifest(file)).toEqual({ name: '@acme/ui', version: '1.3.0' });
    // Another first component is npm's too; a package.json deeper down or none at all is not read, and neither is a file that is no gzip.
    expect(await readNpmManifest(await tgz(entry('left-pad/package.json', '{"name":"left-pad","version":"1.0.0"}')))).toEqual({ name: 'left-pad', version: '1.0.0' });
    expect(await readNpmManifest(await tgz(entry('package/lib/package.json', '{"name":"x","version":"1.0.0"}')))).toBeNull();
    expect(await readNpmManifest(await tgz(entry('package/index.js', '')))).toBeNull();
    expect(await readNpmManifest(new Blob(['no gzip']))).toBeNull();
    expect(npmTarballPath('@acme/ui', '1.3.0')).toBe('@acme/ui/-/ui-1.3.0.tgz');
    expect(npmTarballOf('@acme/ui/-/ui-1.3.0-rc.1.tgz')).toEqual({ name: '@acme/ui', version: '1.3.0-rc.1' });
    expect(npmTarballOf('misc/ui.tgz')).toBeNull();
  });

  it('R-NPM-036 a package that is a plain tar is sent once, to its own path', async () => {
    const file = new Blob([entry('package/index.js', 'x'), entry('package/package.json', '{"name":"@acme/ui","version":"1.3.0"}'), new Uint8Array(1024)] as BlobPart[]);
    const t = api(async () => stored({ path: '@acme/ui/-/ui-1.3.0.tgz' }));
    await expect(t.api.publish('web/npm-local', file)).resolves.toEqual({ name: '@acme/ui', version: '1.3.0', notice: null });
    expect(t.put.mock.calls.map((c) => c[1])).toEqual(['/files/web/npm-local/%40acme/ui/-/ui-1.3.0.tgz']);
    // What is neither a gzip stream nor a tar is not read: 600 bytes, more than a header.
    expect(await readNpmManifest(new Blob(['neither '.repeat(75)]))).toBeNull();
  });

  it('R-NPM-036 puts the tarball at its path under the files address with the upload token, goes once more where the server says it belongs, and revokes the token', async () => {
    const file = await tgz(entry('package/package.json', '{"name":"@acme/ui","version":"1.3.0"}'));
    const t = api(async () => stored({ path: '@acme/ui/-/ui-1.3.0.tgz' }));
    await expect(t.api.publish('web/npm-local', file)).resolves.toEqual({ name: '@acme/ui', version: '1.3.0', notice: null });
    expect(t.post).toHaveBeenCalledWith('/api/v1/projects/web/repositories/npm-local/upload-tokens');
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: 'Bearer qdr_pat_x' };
    expect(t.put.mock.calls.map((c) => [c[0], c[1], c[2], c[3]])).toEqual([['PUT', '/files/web/npm-local/%40acme/ui/-/ui-1.3.0.tgz', file, headers]]);
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);

    // A tarball the screen cannot read goes to a stand-in path; the server's npm_deploy_path names where it belongs, once.
    const elsewhere = new ApiError(400, { code: 'npm_deploy_path', status: 400, canonicalPath: 'left-pad/-/left-pad-1.0.1.tgz' }, 'r-1');
    let n = 0;
    const r = api(async () => {
      if (n++ === 0) throw elsewhere;
      return stored({});
    });
    await expect(r.api.publish('web/npm-local', new Blob(['unread']))).resolves.toEqual({ name: 'left-pad', version: '1.0.1', notice: null });
    expect(r.put.mock.calls.map((c) => c[1])).toEqual(['/files/web/npm-local/package.tgz', '/files/web/npm-local/left-pad/-/left-pad-1.0.1.tgz']);

    // Any other refusal is the answer, after one upload, and the token is revoked.
    const exists = new ApiError(409, { code: 'npm_version_exists', status: 409 }, 'r-2');
    const x = api(async () => {
      throw exists;
    });
    await expect(x.api.publish('web/npm-local', file)).rejects.toBe(exists);
    expect(x.put).toHaveBeenCalledOnce();
    expect(x.del).toHaveBeenCalledOnce();
  });

  it("R-NPM-036 the server's npm-notice is the result's notice: latest kept back by the latest guard, or the acknowledged retry", async () => {
    const file = await tgz(entry('package/package.json', '{"name":"@acme/ui","version":"1.3.0"}'));
    const kept = api(async () => stored({ path: '@acme/ui/-/ui-1.3.0.tgz' }, 'latest stays at 2.0.0; move it with npm dist-tag add'));
    await expect(kept.api.publish('web/npm-local', file)).resolves.toEqual({
      name: '@acme/ui',
      version: '1.3.0',
      notice: 'latest stays at 2.0.0; move it with npm dist-tag add',
    });
    const retry = '@acme/ui@1.3.0 was already published by you at 2026-12-10T09:00:00Z; nothing changed';
    const again = api(async () => stored({ path: '@acme/ui/-/ui-1.3.0.tgz' }, retry, 200));
    expect((await again.api.publish('web/npm-local', file)).notice).toBe(retry);
  });
});
