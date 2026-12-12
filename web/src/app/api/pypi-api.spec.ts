import { HttpHeaders } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiClient } from './client';
import { ApiError } from './problem';
import { HttpPypiApi, pypiStored } from './pypi-api';
import { UploadTransfer } from './upload-transfer';

const issued = { id: '9c1e0000-0000-4000-8000-000000000011', token: 'qdr_pat_x', expiresAt: '2026-12-12T10:05:00Z', publishPath: '/files/web/pypi-local/' };

function api(send: (...args: unknown[]) => Promise<unknown>) {
  const post = vi.fn(async () => ({ body: issued }));
  const del = vi.fn(async () => ({ status: 204, body: null }));
  const put = vi.fn(send);
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [{ provide: ApiClient, useValue: { post, delete: del } }, { provide: UploadTransfer, useValue: { sendForAnswer: put } }] });
  return { api: TestBed.runInInjectionContext(() => new HttpPypiApi()), post, del, put };
}

describe("The screens' upload of a PyPI distribution (R-PYPI-011)", () => {
  it('R-PYPI-011 puts the file at its name under the files address with the upload token, reads the stored path, and revokes the token', async () => {
    const file = new File([new Uint8Array(16)], 'acme_client-2.1.0-py3-none-any.whl');
    const t = api(async () => ({ status: 201, headers: new HttpHeaders(), body: { path: 'packages/acme-client/acme_client-2.1.0-py3-none-any.whl' } }));
    await expect(t.api.publish('web/pypi-local', file)).resolves.toEqual({ project: 'acme-client', file: 'acme_client-2.1.0-py3-none-any.whl' });
    expect(t.post).toHaveBeenCalledWith('/api/v1/projects/web/repositories/pypi-local/upload-tokens');
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: 'Bearer qdr_pat_x' };
    expect(t.put.mock.calls.map((c) => [c[0], c[1], c[2], c[3]])).toEqual([['PUT', '/files/web/pypi-local/acme_client-2.1.0-py3-none-any.whl', file, headers]]);
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);

    // A refusal is the answer, and the token is revoked.
    const exists = new ApiError(409, { code: 'pypi_file_exists', status: 409 }, 'r-1');
    const x = api(async () => {
      throw exists;
    });
    await expect(x.api.publish('web/pypi-local', file)).rejects.toBe(exists);
    expect(x.del).toHaveBeenCalledOnce();
  });

  it('R-PYPI-011 the stored path names the project and the file; any other path names neither', () => {
    expect(pypiStored('packages/six/six-1.17.0.tar.gz')).toEqual({ project: 'six', file: 'six-1.17.0.tar.gz' });
    expect(pypiStored('six-1.17.0.tar.gz')).toBeNull();
    expect(pypiStored('packages/six/x/six.whl')).toBeNull();
  });
});
