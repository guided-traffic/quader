import { HttpHeaders } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiClient } from './client';
import { ApiError } from './problem';
import { HttpPubApi, archiveOf, readPubspec } from './pub-api';
import { UploadTransfer } from './upload-transfer';

/** A tar entry: its 512-byte header with the name and the octal size, then the body padded to whole blocks. */
function entry(name: string, body: string): Uint8Array<ArrayBuffer> {
  const bytes = new TextEncoder().encode(body);
  const out = new Uint8Array(512 + Math.ceil(bytes.length / 512) * 512);
  out.set(new TextEncoder().encode(name));
  out.set(new TextEncoder().encode(bytes.length.toString(8).padStart(11, '0')), 124);
  out.set(bytes, 512);
  return out;
}

/** An archive as `dart pub publish --to-archive` writes it: a gzipped tar whose pubspec may stand behind other files. */
async function archive(pubspec: string, name = 'pubspec.yaml'): Promise<Blob> {
  const gz = new CompressionStream('gzip');
  const writer = gz.writable.getWriter();
  const tar = [entry('lib', ''), entry('lib/acme.dart', 'x'.repeat(1500)), entry(name, pubspec), new Uint8Array(1024)];
  void (async () => {
    for (const part of tar) await writer.write(part);
    await writer.close();
  })();
  return new Blob([await new Response(gz.readable).arrayBuffer()]);
}

const issued = { id: '9c1e0000-0000-4000-8000-000000000032', token: 'qdr_pat_x', expiresAt: '2026-12-20T10:05:00Z', publishPath: '/files/acme/dart-local/' };

function api(send: (...args: unknown[]) => Promise<unknown>) {
  const del = vi.fn(async () => ({ status: 204, body: null }));
  const put = vi.fn(send);
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [{ provide: ApiClient, useValue: { post: async () => ({ body: issued }), delete: del } }, { provide: UploadTransfer, useValue: { sendForAnswer: put } }],
  });
  return { api: TestBed.runInInjectionContext(() => new HttpPubApi()), del, put };
}

const stored = () => ({ status: 201, headers: new HttpHeaders(), body: {} });

describe("The screens' upload of a Dart or Flutter archive (R-PUB-011, R-PUB-025)", () => {
  it('R-PUB-011 reads the name and the version of the pubspec of an archive, wherever it stands in it', async () => {
    expect(await readPubspec(await archive('# A package.\nname: acme_core\nversion: 1.2.3+4\ndependencies:\n  meta: ^1.16.0\n'))).toEqual({ name: 'acme_core', version: '1.2.3+4' });
    expect(await readPubspec(await archive('version: "0.3.0-dev.1" # next\nname: \'acme_plugin\'\n'))).toEqual({ name: 'acme_plugin', version: '0.3.0-dev.1' });
    expect(await readPubspec(await archive('name: acme_core\n'))).toBeNull();
    expect(await readPubspec(await archive('name: acme_core\nversion: 1.0.0\n', 'example/pubspec.yaml'))).toBeNull();
    expect(await readPubspec(new Blob(['no archive at all']))).toBeNull();
    expect(archiveOf('packages/acme_core/versions/1.2.3+4.tar.gz')).toEqual({ name: 'acme_core', version: '1.2.3+4' });
    expect(archiveOf('packages/upload.tar.gz')).toBeNull();
  });

  it('R-PUB-011 puts the archive at its path with the upload token, goes once more where the server says, and revokes the token', async () => {
    const t = api(async () => stored());
    const file = new File([await archive('name: acme_core\nversion: 1.2.3+4\n')], 'acme.tar.gz');
    await expect(t.api.publish('acme/dart-local', file)).resolves.toEqual({ name: 'acme_core', version: '1.2.3+4' });
    expect(t.put.mock.calls.map((c) => [c[1], c[2]])).toEqual([['/files/acme/dart-local/packages/acme_core/versions/1.2.3%2B4.tar.gz', file]]);
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);

    const elsewhere = new ApiError(422, { code: 'content_refused', status: 422, canonicalPath: 'packages/acme_core/versions/1.2.0.tar.gz' }, 'r-1');
    let n = 0;
    const r = api(async () => {
      if (n++ === 0) throw elsewhere;
      return stored();
    });
    await expect(r.api.publish('acme/dart-local', new File(['unread'], 'a.tar.gz'))).resolves.toEqual({ name: 'acme_core', version: '1.2.0' });
    expect(r.put.mock.calls.map((c) => c[1])).toEqual(['/files/acme/dart-local/packages/upload.tar.gz', '/files/acme/dart-local/packages/acme_core/versions/1.2.0.tar.gz']);

    // The path the server names is followed once, and any refusal after it is the answer.
    const always = api(async () => {
      throw elsewhere;
    });
    await expect(always.api.publish('acme/dart-local', new File(['unread'], 'a.tar.gz'))).rejects.toBe(elsewhere);
    expect(always.put).toHaveBeenCalledTimes(2);
    expect(always.del).toHaveBeenCalledOnce();
  });
});
