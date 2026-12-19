import { HttpHeaders } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiClient } from './client';
import { HttpHuggingFaceApi, pathOf } from './huggingface-api';
import { ApiError } from './problem';
import { UploadTransfer } from './upload-transfer';

const issued = { id: '9c1e0000-0000-4000-8000-000000000019', token: 'qdr_pat_x', expiresAt: '2026-12-14T10:05:00Z', publishPath: '/api/huggingface/acme/hf-local/' };
const base = issued.publishPath;
const commit = '4f1c9e2ab37d05c8e6f1a2b3c4d5e6f708192a3b';

/** A recorded call: the method, the path and the body as text. */
interface Call {
  readonly method: string;
  readonly url: string;
  readonly body: string;
  readonly headers: Record<string, string>;
}

/** The API with a transfer that answers by the path; every call is recorded with its body read. */
function api(answer: (url: string, body: string) => unknown) {
  const calls: Call[] = [];
  const record = async (method: string, url: string, body: Blob, headers: Record<string, string>): Promise<string> => {
    const text = body.size < 4096 ? await body.text() : `<${body.size} bytes>`;
    calls.push({ method, url, body: text, headers });
    return text;
  };
  const sendForAnswer = vi.fn(async (method: string, url: string, body: Blob, headers: Record<string, string>) => {
    const text = await record(method, url, body, headers);
    return { status: 200, headers: new HttpHeaders(), body: answer(url, text) };
  });
  const sendForHeaders = vi.fn(async (method: string, url: string, body: Blob, headers: Record<string, string>) => {
    await record(method, url, body, headers);
    const n = /\/(\d+)\?/.exec(url)?.[1];
    return new HttpHeaders(n ? { ETag: `"part-${n}"` } : {});
  });
  const post = vi.fn(async () => ({ body: issued }));
  const del = vi.fn(async () => ({ status: 204, body: null }));
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      { provide: ApiClient, useValue: { post, delete: del } },
      { provide: UploadTransfer, useValue: { sendForAnswer, sendForHeaders } },
    ],
  });
  return { api: TestBed.runInInjectionContext(() => new HttpHuggingFaceApi()), calls, post, del };
}

describe("The screens' upload of files to a Hugging Face model or dataset (R-HF-037, R-HF-049)", () => {
  it('R-HF-037 creates the model, asks preupload and commits a small file inside the commit, with the token, and revokes it', async () => {
    const t = api((url) =>
      url.includes('/preupload/') ? { files: [{ path: 'config.json', uploadMode: 'regular', shouldIgnore: false }] } : url.includes('/commit/') ? { commitOid: commit } : {},
    );
    const r = await t.api.upload('acme/hf-local', { kind: 'model', model: 'acme/tiny', branch: 'main', summary: 'First upload', files: [{ path: 'config.json', file: new Blob(['{}']) }] });
    expect(r).toEqual({ commit });
    expect(t.calls.map((c) => c.url)).toEqual([`${base}api/repos/create`, `${base}api/models/acme/tiny/preupload/main`, `${base}api/models/acme/tiny/commit/main`]);
    expect(JSON.parse(t.calls[0]!.body)).toEqual({ name: 'tiny', organization: 'acme', type: 'model' });
    expect(JSON.parse(t.calls[1]!.body)).toEqual({ files: [{ path: 'config.json', size: 2, sample: 'e30=' }] });
    expect(t.calls[2]!.body.trimEnd().split('\n').map((l) => JSON.parse(l))).toEqual([
      { key: 'header', value: { summary: 'First upload', description: '' } },
      { key: 'file', value: { path: 'config.json', content: 'e30=', encoding: 'base64' } },
    ]);
    expect(t.calls[2]!.headers).toEqual(expect.objectContaining({ Authorization: 'Bearer qdr_pat_x', 'Content-Type': 'application/x-ndjson' }));
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);
  });

  it('R-HF-037 keeps an existing model and branch, hashes a file by LFS and sends it in its parts to the grants, then verifies it', async () => {
    const exists = new ApiError(409, { code: 'conflict', status: 409 }, 'r-1');
    const t = api((url, body) => {
      if (url.endsWith('api/repos/create') || url.includes('/branch/')) throw exists;
      if (url.includes('/preupload/')) return { files: [{ path: 'model.bin', uploadMode: 'lfs' }] };
      if (url.endsWith('/batch')) {
        const { objects } = JSON.parse(body) as { objects: { oid: string; size: number }[] };
        const o = objects[0]!;
        const at = `https://quader.example/api/huggingface/acme/hf-local/acme/tiny.git/info/lfs/objects/${o.oid}/${o.size}`;
        return {
          objects: [{ ...o, actions: { upload: { href: `${at}?grant=g`, header: { chunk_size: '4', '00001': `${at}/1?grant=g1`, '00002': `${at}/2?grant=g2` } }, verify: { href: `${at}/verify` } } }],
        };
      }
      return url.includes('/commit/') ? { commitOid: commit } : {};
    });
    const bin = new Blob([new Uint8Array([0, 1, 2, 3, 4, 5])]);
    const seen: [number, number][] = [];
    const hashing: (string | null)[] = [];
    const r = await t.api.upload(
      'acme/hf-local',
      { kind: 'model', model: 'acme/tiny', branch: 'feature/x', files: [{ path: 'model.bin', file: bin }] },
      { onProgress: (loaded, total) => seen.push([loaded, total]), onHashing: (path) => hashing.push(path) },
    );
    expect(hashing).toEqual(['model.bin', null]);
    expect(r).toEqual({ commit });
    // A file by LFS counts twice in the progress: hashed in slices, then sent.
    expect(seen).toEqual([
      [6, 12],
      [12, 12],
    ]);
    const oid = '17e88db187afd62c16e5debf3e6527cd006bc012bc90b51a810cd80c2d511f43';
    const object = `${base}acme/tiny.git/info/lfs/objects/${oid}/6`;
    expect(t.calls.map((c) => `${c.method} ${c.url}`)).toEqual([
      `POST ${base}api/repos/create`,
      `POST ${base}api/models/acme/tiny/branch/feature%2Fx`,
      `POST ${base}api/models/acme/tiny/preupload/feature%2Fx`,
      `POST ${base}acme/tiny.git/info/lfs/objects/batch`,
      `PUT ${object}/1?grant=g1`,
      `PUT ${object}/2?grant=g2`,
      `POST ${object}?grant=g`,
      `POST ${object}/verify`,
      `POST ${base}api/models/acme/tiny/commit/feature%2Fx`,
    ]);
    // A grant carries no token: the upload grant is the credential of the bytes (R-HF-028).
    expect(t.calls[4]!.headers).toEqual({});
    expect(JSON.parse(t.calls[6]!.body)).toEqual({ oid, parts: [{ partNumber: 1, etag: '"part-1"' }, { partNumber: 2, etag: '"part-2"' }] });
    expect(JSON.parse(t.calls[8]!.body.trimEnd().split('\n')[1]!)).toEqual({ key: 'lfsFile', value: { path: 'model.bin', algo: 'sha256', oid, size: 6 } });
  });

  it('R-HF-049 creates a dataset with its type and sends its calls and its LFS objects below the dataset\'s addresses', async () => {
    const t = api((url) => {
      if (url.includes('/preupload/')) return { files: [{ path: 'train.parquet', uploadMode: 'lfs' }] };
      if (url.endsWith('/batch')) return { objects: [] };
      return url.includes('/commit/') ? { commitOid: commit } : {};
    });
    const r = await t.api.upload('acme/hf-local', { kind: 'dataset', model: 'acme/tickets', branch: 'main', files: [{ path: 'train.parquet', file: new Blob(['PAR1']) }] });
    expect(r).toEqual({ commit });
    expect(JSON.parse(t.calls[0]!.body)).toEqual({ name: 'tickets', organization: 'acme', type: 'dataset' });
    expect(t.calls.map((c) => c.url)).toEqual([
      `${base}api/repos/create`,
      `${base}api/datasets/acme/tickets/preupload/main`,
      `${base}datasets/acme/tickets.git/info/lfs/objects/batch`,
      `${base}api/datasets/acme/tickets/commit/main`,
    ]);
  });

  it('R-HF-037 a refusal is the answer, and the token is revoked', async () => {
    const forbidden = new ApiError(403, { code: 'forbidden', status: 403 }, 'r-2');
    const t = api(() => {
      throw forbidden;
    });
    await expect(t.api.upload('acme/hf-local', { kind: 'model', model: 'acme/tiny', branch: 'main', files: [{ path: 'a', file: new Blob(['a']) }] })).rejects.toBe(forbidden);
    expect(t.del).toHaveBeenCalledOnce();
  });

  it('R-HF-037 reaches an answered address on the screen own origin', () => {
    expect(pathOf('https://elsewhere.example/api/huggingface/a/b/x?grant=1')).toBe('/api/huggingface/a/b/x?grant=1');
    expect(pathOf('/api/huggingface/a/b/x')).toBe('/api/huggingface/a/b/x');
  });
});
