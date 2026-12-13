import { HttpHeaders } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiClient } from './client';
import { HttpGoApi, caseDecode, moduleZipOf, moduleZipPath, readModuleVersion } from './go-api';
import { ApiError } from './problem';
import { UploadTransfer } from './upload-transfer';

/** The start of a zip as git archive writes it: the local file header of its first entry, the prefix's folder. */
function zipStart(name: string): Blob {
  const n = new TextEncoder().encode(name);
  const header = new Uint8Array(30 + n.length);
  header.set([0x50, 0x4b, 0x03, 0x04]);
  header[26] = n.length & 0xff;
  header[27] = n.length >> 8;
  header.set(n, 30);
  return new Blob([header, new Uint8Array(64)]);
}

const issued = { id: '9c1e0000-0000-4000-8000-000000000012', token: 'qdr_pat_x', expiresAt: '2026-12-13T10:05:00Z', publishPath: '/files/acme/go-local/' };

function api(send: (...args: unknown[]) => Promise<unknown>) {
  const post = vi.fn(async () => ({ body: issued }));
  const del = vi.fn(async () => ({ status: 204, body: null }));
  const put = vi.fn(send);
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [{ provide: ApiClient, useValue: { post, delete: del } }, { provide: UploadTransfer, useValue: { sendForAnswer: put } }] });
  return { api: TestBed.runInInjectionContext(() => new HttpGoApi()), post, del, put };
}

const stored = () => ({ status: 201, headers: new HttpHeaders(), body: {} });

describe("The screens' upload of a Go module version (R-GO-006)", () => {
  it('R-GO-006 reads the module and the version of the first entry, and case-encodes the path', async () => {
    expect(await readModuleVersion(zipStart('github.com/Azure/sdk/v2@v2.1.0/'))).toEqual({ module: 'github.com/Azure/sdk/v2', version: 'v2.1.0' });
    expect(await readModuleVersion(zipStart('git.example.com/acme/lib@v1.4.0/go.mod'))).toEqual({ module: 'git.example.com/acme/lib', version: 'v1.4.0' });
    expect(await readModuleVersion(zipStart('lib/go.mod'))).toBeNull();
    expect(await readModuleVersion(new Blob(['no zip at all, but long enough to read a header from']))).toBeNull();
    expect(moduleZipPath('github.com/Azure/sdk/v2', 'v2.1.0-RC.1')).toBe('github.com/!azure/sdk/v2/@v/v2.1.0-!r!c.1.zip');
    expect(moduleZipOf('github.com/!azure/sdk/v2/@v/v2.1.0.zip')).toEqual({ module: 'github.com/Azure/sdk/v2', version: 'v2.1.0' });
    expect(moduleZipOf('github.com/Azure/sdk/@v/v1.0.0.zip')).toBeNull();
    expect(caseDecode('a!')).toBeNull();
  });

  it('R-GO-006 puts the zip at its path with the upload token, goes once more where the server says, and revokes the token', async () => {
    const zip = zipStart('git.example.com/acme/lib@v1.4.0/');
    const t = api(async () => stored());
    await expect(t.api.publish('acme/go-local', zip)).resolves.toEqual({ module: 'git.example.com/acme/lib', version: 'v1.4.0' });
    expect(t.post).toHaveBeenCalledWith('/api/v1/projects/acme/repositories/go-local/upload-tokens');
    expect(t.put.mock.calls.map((c) => [c[1], c[2]])).toEqual([['/files/acme/go-local/git.example.com/acme/lib/%40v/v1.4.0.zip', zip]]);
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);

    // A zip the screen cannot read goes to a stand-in path; the server's invalid_module names where it belongs, once.
    const elsewhere = new ApiError(400, { code: 'invalid_module', status: 400, canonicalPath: 'github.com/!azure/sdk/@v/v1.0.0.zip' }, 'r-1');
    let n = 0;
    const r = api(async () => {
      if (n++ === 0) throw elsewhere;
      return stored();
    });
    await expect(r.api.publish('acme/go-local', new Blob(['unread']))).resolves.toEqual({ module: 'github.com/Azure/sdk', version: 'v1.0.0' });
    expect(r.put.mock.calls.map((c) => c[1])).toEqual(['/files/acme/go-local/module.zip', '/files/acme/go-local/github.com/%21azure/sdk/%40v/v1.0.0.zip']);

    // Any other refusal is the answer, after one upload, and the token is revoked.
    const exists = new ApiError(409, { code: 'go_version_exists', status: 409 }, 'r-2');
    const x = api(async () => {
      throw exists;
    });
    await expect(x.api.publish('acme/go-local', zip)).rejects.toBe(exists);
    expect(x.put).toHaveBeenCalledOnce();
    expect(x.del).toHaveBeenCalledOnce();
  });
});
