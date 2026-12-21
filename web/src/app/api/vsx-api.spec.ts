import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiClient } from './client';
import { ApiError } from './problem';
import { UploadTransfer } from './upload-transfer';
import { HttpVsxApi } from './vsx-api';

const issued = { id: '9c1e0000-0000-4000-8000-000000000033', token: 'qdr_pat_x', expiresAt: '2026-12-21T10:05:00Z', publishPath: '/api/vsx/acme/vsx-own/api/-/publish' };

function api(send: () => Promise<unknown>) {
  const del = vi.fn(async () => ({ status: 204, body: null }));
  const post = vi.fn<(...args: unknown[]) => Promise<unknown>>(send);
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [{ provide: ApiClient, useValue: { post: async () => ({ body: issued }), delete: del } }, { provide: UploadTransfer, useValue: { send: post } }],
  });
  return { api: TestBed.runInInjectionContext(() => new HttpVsxApi()), del, post };
}

const file = new File([new Uint8Array(16)], 'deploy-hints-1.3.0.vsix');

describe("The screens' upload of a VS Code extension (R-VSX-029)", () => {
  it('R-VSX-029 posts the .vsix with the upload token, answers what the server stored and revokes the token', async () => {
    const t = api(async () => ({ namespace: 'Acme', name: 'deploy-hints', version: '1.3.0', targetPlatform: 'linux-x64' }));
    await expect(t.api.publish('acme/vsx-own', file)).resolves.toEqual({ id: 'Acme.deploy-hints', version: '1.3.0', platform: 'linux-x64' });
    expect(t.post.mock.calls[0]).toEqual(['POST', issued.publishPath, file, { 'Content-Type': 'application/octet-stream', Authorization: 'Bearer qdr_pat_x' }, {}]);
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);
  });

  it("R-UI-216 a refusal in Open VSX's shape reads as a problem with the server's sentence, and the token is revoked", async () => {
    const body = { error: 'Extension acme.deploy-hints 1.3.0 is already published.', code: 'vsx_version_exists' };
    for (const e of [new ApiError(409, body, 'r-1'), new ApiError(409, null, 'r-1', null, { body: JSON.stringify(body) })]) {
      const t = api(async () => Promise.reject(e));
      const got = (await t.api.publish('acme/vsx-own', file).catch((x: unknown) => x)) as ApiError;
      expect(got.problem).toEqual({ code: 'vsx_version_exists', status: 409, detail: body.error });
      expect([got.status, got.requestId, got.answer.body]).toEqual([409, 'r-1', null]);
      expect(t.del).toHaveBeenCalledTimes(1);
    }
    const page = new ApiError(502, null, 'r-2', null, { body: '<html>Bad Gateway</html>' });
    await expect(api(async () => Promise.reject(page)).api.publish('acme/vsx-own', file)).rejects.toBe(page);
  });
});
