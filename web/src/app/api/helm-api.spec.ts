import { HttpHeaders } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiClient } from './client';
import { HttpHelmApi, chartArchiveOf, chartArchivePath, readChartIdentity } from './helm-api';
import { ApiError } from './problem';
import { UploadTransfer } from './upload-transfer';

/** A tar entry as helm package writes one: a ustar header of 512 bytes and the content padded to the next block. */
function entry(name: string, content: string): Uint8Array {
  const data = new TextEncoder().encode(content);
  const header = new Uint8Array(512);
  const put = (at: number, s: string) => header.set(new TextEncoder().encode(s), at);
  put(0, name);
  put(100, '0000644\0');
  put(124, `${data.length.toString(8).padStart(11, '0')}\0`);
  put(156, '0');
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

const issued = { id: '9c1e0000-0000-4000-8000-000000000011', token: 'qdr_pat_x', expiresAt: '2026-12-12T10:05:00Z', publishPath: '/files/web/charts/' };

function api(send: (...args: unknown[]) => Promise<unknown>) {
  const post = vi.fn(async () => ({ body: issued }));
  const del = vi.fn(async () => ({ status: 204, body: null }));
  const put = vi.fn(send);
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [{ provide: ApiClient, useValue: { post, delete: del } }, { provide: UploadTransfer, useValue: { sendForAnswer: put } }] });
  return { api: TestBed.runInInjectionContext(() => new HttpHelmApi()), post, del, put };
}

const stored = () => ({ status: 201, headers: new HttpHeaders(), body: {} });

describe("The screens' upload of a Helm chart (R-HELM-011)", () => {
  it("R-HELM-011 reads the name and the version from the archive's Chart.yaml, plain or quoted, after the entries before it", async () => {
    const yaml = '# a comment\napiVersion: v2\nname: "gateway"\ndescription: x\nversion: 1.4.0 # released\ndependencies:\n  - name: redis\n    version: 19.0.0\n';
    const file = await tgz(entry('gateway/values.yaml', 'a: 1\n'.repeat(300)), entry('gateway/Chart.yaml', yaml));
    expect(await readChartIdentity(file)).toEqual({ name: 'gateway', version: '1.4.0' });
    // A Chart.yaml of a subchart is not read, and neither is a file that is no gzip.
    expect(await readChartIdentity(await tgz(entry('gateway/charts/redis/Chart.yaml', 'name: redis\nversion: 19.0.0\n')))).toBeNull();
    expect(await readChartIdentity(new Blob(['no gzip']))).toBeNull();
    expect(chartArchivePath('gateway', '1.4.0')).toBe('charts/gateway/gateway-1.4.0.tgz');
    expect(chartArchiveOf('charts/gateway/gateway-1.4.0-rc.1.tgz')).toEqual({ name: 'gateway', version: '1.4.0-rc.1' });
    expect(chartArchiveOf('charts/gateway/other-1.4.0.tgz')).toBeNull();
  });

  it('R-HELM-011 puts the archive at its path with the upload token, its provenance file beside it, goes once more where the server says, and revokes the token', async () => {
    const file = await tgz(entry('gateway/Chart.yaml', 'name: gateway\nversion: 1.4.0\n'));
    const prov = new Blob(['-----BEGIN PGP SIGNED MESSAGE-----']);
    const t = api(async () => stored());
    await expect(t.api.publish('web/charts', file, prov)).resolves.toEqual({ name: 'gateway', version: '1.4.0', provenance: true, provenanceFailure: null });
    expect(t.post).toHaveBeenCalledWith('/api/v1/projects/web/repositories/charts/upload-tokens');
    expect(t.put.mock.calls.map((c) => [c[1], c[2]])).toEqual([
      ['/files/web/charts/charts/gateway/gateway-1.4.0.tgz', file],
      ['/files/web/charts/charts/gateway/gateway-1.4.0.tgz.prov', prov],
    ]);
    expect(t.del).toHaveBeenCalledWith(`/api/v1/tokens/${issued.id}`);

    // An archive the screen cannot read goes to a stand-in path; the server's invalid_chart names where it belongs, once.
    const elsewhere = new ApiError(400, { code: 'invalid_chart', status: 400, canonicalPath: 'charts/nginx/nginx-1.0.0.tgz' }, 'r-1');
    let n = 0;
    const r = api(async () => {
      if (n++ === 0) throw elsewhere;
      return stored();
    });
    await expect(r.api.publish('web/charts', new Blob(['unread']), null)).resolves.toEqual({ name: 'nginx', version: '1.0.0', provenance: false, provenanceFailure: null });
    expect(r.put.mock.calls.map((c) => c[1])).toEqual(['/files/web/charts/chart.tgz', '/files/web/charts/charts/nginx/nginx-1.0.0.tgz']);

    // Any other refusal is the answer, after one upload, and the token is revoked.
    const exists = new ApiError(409, { code: 'helm_version_exists', status: 409 }, 'r-2');
    const x = api(async () => {
      throw exists;
    });
    await expect(x.api.publish('web/charts', file, prov)).rejects.toBe(exists);
    expect(x.put).toHaveBeenCalledOnce();
    expect(x.del).toHaveBeenCalledOnce();
  });

  it('R-HELM-011 a stored chart is published whatever becomes of its provenance file: a refusal is named beside it, a cancel is none', async () => {
    const file = await tgz(entry('gateway/Chart.yaml', 'name: gateway\nversion: 1.4.0\n'));
    const prov = new Blob(['another chart']);
    const second = (failure: Error) => {
      let n = 0;
      return api(async () => {
        if (n++ === 1) throw failure;
        return stored();
      });
    };
    const refusal = new ApiError(400, { code: 'invalid_provenance', status: 400 }, 'r-3');
    const refused = second(refusal);
    await expect(refused.api.publish('web/charts', file, prov)).resolves.toEqual({ name: 'gateway', version: '1.4.0', provenance: false, provenanceFailure: refusal });
    expect(refused.put).toHaveBeenCalledTimes(2);
    expect(refused.del).toHaveBeenCalledOnce();
    const cancelled = second(new DOMException('The upload was cancelled.', 'AbortError'));
    await expect(cancelled.api.publish('web/charts', file, prov)).resolves.toEqual({ name: 'gateway', version: '1.4.0', provenance: false, provenanceFailure: null });
  });
});
