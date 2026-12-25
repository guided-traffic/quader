import { HttpHeaders } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiClient } from './client';
import { HttpHexApi, hexTarballPath, readHexMetadata, releaseOf } from './hex-api';
import { ApiError } from './problem';
import { UploadTransfer } from './upload-transfer';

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

/** A tarball as `mix hex.build` writes it: VERSION, CHECKSUM, metadata.config and contents.tar.gz in a plain tar. */
function tarball(metadata: string): Blob {
  const text = (s: string) => new TextEncoder().encode(s);
  return new Blob([entry('VERSION', text('3')), entry('CHECKSUM', text('A'.repeat(64))), entry('metadata.config', text(metadata)), entry('contents.tar.gz', new Uint8Array(300)), new Uint8Array(1024)]);
}

const metadata = '{<<"app">>,<<"acme_hello">>}.\n{<<"name">>,<<"acme_hello">>}.\n{<<"version">>,<<"1.2.0">>}.\n{<<"build_tools">>,[<<"mix">>]}.\n';
const issued = { id: '9c1e0000-0000-4000-8000-000000000041', token: 'qdr_pat_x', expiresAt: '2026-12-22T10:05:00Z', publishPath: '/files/acme/hex-local/' };

function api(send: (...args: unknown[]) => Promise<unknown>) {
  const post = vi.fn(async () => ({ body: issued }));
  const del = vi.fn(async () => ({ status: 204, body: null }));
  const put = vi.fn(send);
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [{ provide: ApiClient, useValue: { post, delete: del } }, { provide: UploadTransfer, useValue: { sendForAnswer: put } }] });
  return { api: TestBed.runInInjectionContext(() => new HttpHexApi()), post, del, put };
}

describe("The screens' upload of a Hex release (R-HEX-011, R-HEX-023)", () => {
  it('R-HEX-011 reads the name and the version from the metadata.config of a tarball, and names its canonical path', async () => {
    expect(await readHexMetadata(tarball(metadata))).toEqual({ name: 'acme_hello', version: '1.2.0' });
    const spaced = '{<<"name">>, <<"acme_core"/utf8>>}.\n{<<"version">>, <<"1.0.0-rc.1">>}.\n';
    expect(await readHexMetadata(tarball(spaced))).toEqual({ name: 'acme_core', version: '1.0.0-rc.1' });
    // An icon package's list of files stands before its name and version, and may be hundreds of KB (Q-HEX-600).
    const files = `{<<"files">>,[${Array.from({ length: 9000 }, (_, i) => `<<"assets/regular/an-icon-of-${i}.svg">>`).join(',\n  ')}]}.\n`;
    expect(await readHexMetadata(tarball(files + metadata))).toEqual({ name: 'acme_hello', version: '1.2.0' });
    expect(await readHexMetadata(tarball('{<<"name">>,<<"acme_hello">>}.\n'))).toBeNull();
    expect(await readHexMetadata(new Blob([new Uint8Array(1024)]))).toBeNull();
    expect(await readHexMetadata(new Blob(['no tar at all']))).toBeNull();
    expect(hexTarballPath({ name: 'acme_hello', version: '1.2.0' })).toBe('tarballs/acme_hello-1.2.0.tar');
    expect(releaseOf('tarballs/acme_core-1.0.0-rc.1.tar')).toEqual({ name: 'acme_core', version: '1.0.0-rc.1' });
    expect(releaseOf('tarballs/upload.tar')).toBeNull();
  });

  it('R-HEX-011 puts the tarball at its path with the upload token and revokes the token; one it cannot read goes by its own name', async () => {
    const file = new File([tarball(metadata)], 'release.tar');
    const t = api(async () => ({ status: 201, headers: new HttpHeaders(), body: {} }));
    await expect(t.api.publish('acme/hex-local', file)).resolves.toEqual({ name: 'acme_hello', version: '1.2.0' });
    expect(t.post).toHaveBeenCalledWith('/api/v1/projects/acme/repositories/hex-local/upload-tokens');
    expect(t.put.mock.calls.map((c) => [c[1], c[2]])).toEqual([['/files/acme/hex-local/tarballs/acme_hello-1.2.0.tar', file]]);
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);

    const named = api(async () => ({ status: 201, headers: new HttpHeaders(), body: {} }));
    await expect(named.api.publish('acme/hex-local', new File(['unread'], 'acme_core-1.0.0.tar'))).resolves.toEqual({ name: 'acme_core', version: '1.0.0' });
    expect(named.put.mock.calls.map((c) => c[1])).toEqual(['/files/acme/hex-local/tarballs/acme_core-1.0.0.tar']);

    // A refusal is the answer, after one upload, and the token is revoked.
    const wrong = new ApiError(422, { code: 'hex_wrong_path', status: 422 }, 'r-1');
    const x = api(async () => {
      throw wrong;
    });
    await expect(x.api.publish('acme/hex-local', new File(['unread'], 'notes.txt'))).rejects.toBe(wrong);
    expect(x.put.mock.calls.map((c) => c[1])).toEqual(['/files/acme/hex-local/tarballs/upload.tar']);
    expect(x.del).toHaveBeenCalledOnce();
  });
});
