import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiClient } from './client';
import { HttpDebApi } from './deb-api';
import { ApiError } from './problem';
import { UploadTransfer } from './upload-transfer';

const issued = { id: '9c1e0000-0000-4000-8000-000000000009', token: 'qdr_pat_x', expiresAt: '2026-12-10T10:05:00Z', publishPath: '/api/deb/web/apt-local/upload/' };

function api(send: (...args: unknown[]) => Promise<unknown>) {
  const post = vi.fn(async () => ({ body: issued }));
  const del = vi.fn(async () => ({ status: 204, body: null }));
  const sent = vi.fn(send);
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [{ provide: ApiClient, useValue: { post, delete: del } }, { provide: UploadTransfer, useValue: { send: sent } }] });
  return { api: TestBed.runInInjectionContext(() => new HttpDebApi()), post, del, send: sent };
}

describe("The screens' upload of a Debian package (R-DEB-006)", () => {
  it('R-DEB-006 asks for the upload token, puts the .deb with its name and coordinates to the upload route, and revokes the token', async () => {
    const answer = { package: 'hello', version: '2.10-3', architecture: 'amd64', coordinates: [{ distribution: 'stable', component: 'main' }] };
    const t = api(async () => answer);
    const file = new File(['x'], 'hello_2.10-3+deb12u1_amd64.deb');
    await expect(t.api.publish('web/apt-local', file, { distribution: 'bookworm-updates', component: 'non-free' })).resolves.toBe(answer);
    expect(t.post).toHaveBeenCalledWith('/api/v1/projects/web/repositories/apt-local/upload-tokens');
    expect(t.send).toHaveBeenCalledWith(
      'PUT',
      '/api/deb/web/apt-local/upload/hello_2.10-3%2Bdeb12u1_amd64.deb?distribution=bookworm-updates&component=non-free',
      file,
      { 'Content-Type': 'application/vnd.debian.binary-package', Authorization: 'Bearer qdr_pat_x' },
      {},
    );
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);
  });

  it('R-DEB-006 a refused upload rejects with the problem of the route, and the token is revoked too', async () => {
    const refusal = new ApiError(409, { code: 'deb_filename_conflict', status: 409 }, 'r-1');
    const t = api(async () => {
      throw refusal;
    });
    await expect(t.api.publish('web/apt-local', new File(['x'], 'a.deb'), { distribution: 'stable', component: 'main' })).rejects.toBe(refusal);
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);
  });
});
