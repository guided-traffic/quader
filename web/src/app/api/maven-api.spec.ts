import { HttpHeaders } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiClient } from './client';
import { HttpMavenApi } from './maven-api';
import { ApiError } from './problem';
import { UploadTransfer } from './upload-transfer';

const issued = { id: '9c1e0000-0000-4000-8000-000000000012', token: 'qdr_pat_x', expiresAt: '2026-12-14T10:05:00Z', publishPath: '/files/web/maven-local/' };
const PATH = 'org/acme/tools/http-client/2.4.1/http-client-2.4.1.jar';

function api(...answers: (() => Promise<unknown>)[]) {
  const post = vi.fn(async () => ({ body: issued }));
  const del = vi.fn(async () => ({ status: 204, body: null }));
  const put = vi.fn(async () => answers.shift()!());
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [{ provide: ApiClient, useValue: { post, delete: del } }, { provide: UploadTransfer, useValue: { sendForAnswer: put } }] });
  return { api: TestBed.runInInjectionContext(() => new HttpMavenApi()), post, del, put };
}

describe("The screens' upload of a Maven file (R-MVN-006)", () => {
  it('R-MVN-006 puts the file at its path of the layout under the files address with an upload token of its own, and revokes it', async () => {
    const file = new File([new Uint8Array(16)], 'http-client-2.4.1.jar');
    const answered = (status: number) => async () => ({ status, headers: new HttpHeaders(), body: { path: PATH } });
    const t = api(answered(201));
    await expect(t.api.deploy('web/maven-local', PATH, file)).resolves.toEqual({ created: true });
    expect(t.post).toHaveBeenCalledWith('/api/v1/projects/web/repositories/maven-local/upload-tokens');
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: 'Bearer qdr_pat_x' };
    expect(t.put.mock.calls.map((c: unknown[]) => c.slice(0, 4))).toEqual([['PUT', `/files/web/maven-local/${PATH}`, file, headers]]);
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);

    // No answer stored nothing: the file goes once more, and the same bytes stored already answer 200.
    const lost = new ApiError(0, { code: 'network', status: 0 }, 'r-0');
    const r = api(async () => {
      throw lost;
    }, answered(200));
    await expect(r.api.deploy('web/maven-local', PATH, file)).resolves.toEqual({ created: false });
    expect(r.put).toHaveBeenCalledTimes(2);

    // A refusal is the answer, and the token is revoked.
    const exists = new ApiError(409, { code: 'maven_file_exists', status: 409 }, 'r-1');
    const x = api(async () => {
      throw exists;
    });
    await expect(x.api.deploy('web/maven-local', PATH, file)).rejects.toBe(exists);
    expect(x.put).toHaveBeenCalledOnce();
    expect(x.del).toHaveBeenCalledOnce();
  });
});
