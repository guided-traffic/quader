import { HttpHeaders } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiClient } from './client';
import { ApiError } from './problem';
import { HttpRubygemsApi, gemOf, gemPath, readGemSpec } from './rubygems-api';
import { UploadTransfer } from './upload-transfer';

/** The gzip of a text, as `gem build` packs metadata.gz. */
async function gzip(text: string): Promise<Uint8Array<ArrayBuffer>> {
  const gz = new CompressionStream('gzip');
  const writer = gz.writable.getWriter();
  void writer.write(new TextEncoder().encode(text)).then(() => writer.close());
  const chunks: Uint8Array[] = [];
  const reader = gz.readable.getReader();
  for (let r = await reader.read(); !r.done; r = await reader.read()) chunks.push(r.value);
  const out = new Uint8Array(chunks.reduce((n, c) => n + c.length, 0));
  chunks.reduce((at, c) => (out.set(c, at), at + c.length), 0);
  return out;
}

/** A tar entry: its 512-byte header with the name and the octal size, then the body padded to whole blocks. */
function entry(name: string, body: Uint8Array): Uint8Array<ArrayBuffer> {
  const header = new Uint8Array(512);
  header.set(new TextEncoder().encode(name));
  header.set(new TextEncoder().encode(body.length.toString(8).padStart(11, '0')), 124);
  const out = new Uint8Array(512 + Math.ceil(body.length / 512) * 512);
  out.set(header);
  out.set(body, 512);
  return out;
}

/** A .gem as `gem build` writes it: a plain tar of metadata.gz, data.tar.gz and checksums.yaml.gz, ended by two zero blocks. */
async function gem(spec: string, first = 'metadata.gz'): Promise<Blob> {
  const meta = await gzip(spec);
  const parts = first === 'metadata.gz' ? [entry('metadata.gz', meta), entry('data.tar.gz', new Uint8Array(700))] : [entry(first, new Uint8Array(700)), entry('metadata.gz', meta)];
  return new Blob([...parts, new Uint8Array(1024)]);
}

const nokogiri = `--- !ruby/object:Gem::Specification
name: nokogiri
version: !ruby/object:Gem::Version
  version: 1.18.3
platform: x86_64-linux-gnu
authors:
- Mike Dalessio
`;

const issued = { id: '9c1e0000-0000-4000-8000-000000000031', token: 'qdr_pat_x', expiresAt: '2026-12-19T10:05:00Z', publishPath: '/files/acme/gems-local/' };

function api(send: (...args: unknown[]) => Promise<unknown>) {
  const post = vi.fn(async () => ({ body: issued }));
  const del = vi.fn(async () => ({ status: 204, body: null }));
  const put = vi.fn(send);
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [{ provide: ApiClient, useValue: { post, delete: del } }, { provide: UploadTransfer, useValue: { sendForAnswer: put } }] });
  return { api: TestBed.runInInjectionContext(() => new HttpRubygemsApi()), post, del, put };
}

const stored = () => ({ status: 201, headers: new HttpHeaders(), body: {} });

describe("The screens' upload of a gem (R-GEMS-011, R-GEMS-024)", () => {
  it('R-GEMS-011 reads the name, the version and the platform from the metadata.gz of a .gem, and names its canonical path', async () => {
    expect(await readGemSpec(await gem(nokogiri))).toEqual({ name: 'nokogiri', version: '1.18.3', platform: 'x86_64-linux-gnu' });
    const quoted = "--- !ruby/object:Gem::Specification\nname: 'acme-billing'\nversion: !ruby/object:Gem::Version\n  version: '2.4.0'\nplatform: ruby\n";
    expect(await readGemSpec(await gem(quoted, 'data.tar.gz'))).toEqual({ name: 'acme-billing', version: '2.4.0', platform: 'ruby' });
    expect(await readGemSpec(await gem('name: rack\n'))).toBeNull();
    expect(await readGemSpec(new Blob([new Uint8Array(1024)]))).toBeNull();
    expect(await readGemSpec(new Blob(['no tar at all']))).toBeNull();
    expect(gemPath({ name: 'nokogiri', version: '1.18.3', platform: 'x86_64-linux-gnu' })).toBe('gems/nokogiri-1.18.3-x86_64-linux-gnu.gem');
    expect(gemPath({ name: 'rack', version: '3.1.8', platform: 'ruby' })).toBe('gems/rack-3.1.8.gem');
    expect(gemOf('gems/acme-billing-2.4.0.gem')).toEqual({ name: 'acme-billing', version: '2.4.0', platform: 'ruby' });
    expect(gemOf('gems/nokogiri-1.18.3-arm64-darwin.gem')).toEqual({ name: 'nokogiri', version: '1.18.3', platform: 'arm64-darwin' });
    expect(gemOf('gems/rack.gem')).toBeNull();
    expect(gemOf('specs.4.8.gz')).toBeNull();
  });

  it("R-GEMS-002 reads a file's name by the server's rule: the shortest name whose rest is a version and a last part", () => {
    for (const [full, name, version, platform] of [
      ['http-2-next-1.0.3', 'http-2-next', '1.0.3', 'ruby'],
      ['sorbet-static-0.5.1-universal-darwin-20', 'sorbet-static', '0.5.1', 'universal-darwin-20'],
      ['x-1.0-x86_64-darwin-19', 'x', '1.0', 'x86_64-darwin-19'],
      ['oldgem-0.9.1-x86-mswin32-60', 'oldgem', '0.9.1', 'x86-mswin32-60'],
      ['nokogiri-1.19.7-x86_64-linux-gnu', 'nokogiri', '1.19.7', 'x86_64-linux-gnu'],
      ['foo-2-1.0', 'foo-2', '1.0', 'ruby'],
      ['foo-2-1.0-java', 'foo-2', '1.0', 'java'],
      ['a-1.0-1.0-java', 'a-1.0', '1.0', 'java'],
      ['foo-2-deadbeef-1.0', 'foo-2-deadbeef', '1.0', 'ruby'],
      ['shopify-proxy-2-jit-3.6.5-aarch64-linux-musl', 'shopify-proxy-2-jit', '3.6.5', 'aarch64-linux-musl'],
      ['foo-1.0-20261224', 'foo', '1.0', '20261224'],
      ['rack-1.0-i386-mingw32', 'rack', '1.0', 'i386-mingw32'],
      ['rack-1.0-x86_64-darwin10.7.0', 'rack', '1.0', 'x86_64-darwin10.7.0'],
      ['rack-1.0-x64-mingw-ucrt-3.2-3.2.2', 'rack', '1.0', 'x64-mingw-ucrt-3.2-3.2.2'],
      ['rack-1.0-java-17', 'rack-1.0-java', '17', 'ruby'],
      ['rack-1.0-x86_64-linux-3.2.0', 'rack-1.0-x86_64-linux', '3.2.0', 'ruby'],
    ] as const) {
      expect(gemOf(`gems/${full}.gem`), full).toEqual({ name, version, platform });
    }
    for (const full of ['.foo-1.0', '1-2', 'rack-1.0-linux-', 'rack-1.0-ruby', `rack-1.0-${'a'.repeat(65)}`]) {
      expect(gemOf(`gems/${full}.gem`), full).toBeNull();
    }
  });

  it('R-GEMS-024 names the gem as the screen read it where the server stores it under another spelling of its platform', async () => {
    const spec = (name: string) => `--- !ruby/object:Gem::Specification\nname: ${name}\nversion: !ruby/object:Gem::Version\n  version: '1.0'\nplatform: i686-linux\n`;
    for (const name of ['acme', 'acme-2-java']) {
      const moved = new ApiError(422, { code: 'rubygems_deploy_path', status: 422, canonicalPath: `gems/${name}-1.0-x86-linux.gem` }, 'r-4');
      let sent = 0;
      const t = api(async () => {
        if (sent++ === 0) throw moved;
        return stored();
      });
      await expect(t.api.publish('acme/gems-local', new File([await gem(spec(name))], 'a.gem'))).resolves.toEqual({ name, version: '1.0', platform: 'x86-linux' });
    }
  });

  it('R-GEMS-011 puts the .gem at its path with the upload token, goes once more where the server says, and revokes the token', async () => {
    const file = new File([await gem(nokogiri)], 'nokogiri.gem');
    const t = api(async () => stored());
    await expect(t.api.publish('acme/gems-local', file)).resolves.toEqual({ name: 'nokogiri', version: '1.18.3', platform: 'x86_64-linux-gnu' });
    expect(t.post).toHaveBeenCalledWith('/api/v1/projects/acme/repositories/gems-local/upload-tokens');
    expect(t.put.mock.calls.map((c) => [c[1], c[2]])).toEqual([['/files/acme/gems-local/gems/nokogiri-1.18.3-x86_64-linux-gnu.gem', file]]);
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);

    // A .gem the screen cannot read goes under its own name; the server's rubygems_deploy_path names where it belongs, once.
    const elsewhere = new ApiError(422, { code: 'rubygems_deploy_path', status: 422, canonicalPath: 'gems/rack-3.1.8.gem' }, 'r-1');
    let n = 0;
    const r = api(async () => {
      if (n++ === 0) throw elsewhere;
      return stored();
    });
    await expect(r.api.publish('acme/gems-local', new File(['unread'], 'rack.gem'))).resolves.toEqual({ name: 'rack', version: '3.1.8', platform: 'ruby' });
    expect(r.put.mock.calls.map((c) => c[1])).toEqual(['/files/acme/gems-local/gems/rack.gem', '/files/acme/gems-local/gems/rack-3.1.8.gem']);

    // A build for one Ruby is stored at its content address: the result names the platform of the .gem, never the hash (R-UI-283).
    const addressed = new ApiError(422, { code: 'rubygems_deploy_path', status: 422, canonicalPath: 'gems/nokogiri-1.18.3-0a6fa489.gem' }, 'r-3');
    for (const [chosen, platform] of [[file, 'x86_64-linux-gnu'], [new File(['unread'], 'upload.gem'), 'ruby']] as const) {
      let sent = 0;
      const b = api(async () => {
        if (sent++ === 0) throw addressed;
        return stored();
      });
      await expect(b.api.publish('acme/gems-local', chosen)).resolves.toEqual({ name: 'nokogiri', version: '1.18.3', platform });
    }

    // Any other refusal is the answer, after one upload, and the token is revoked.
    const exists = new ApiError(409, { code: 'rubygems_version_exists', status: 409 }, 'r-2');
    const x = api(async () => {
      throw exists;
    });
    await expect(x.api.publish('acme/gems-local', file)).rejects.toBe(exists);
    expect(x.put).toHaveBeenCalledOnce();
    expect(x.del).toHaveBeenCalledOnce();
  });
});
