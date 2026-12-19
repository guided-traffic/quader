import { Injectable, Provider } from '@angular/core';
import { Job } from '../jobs-api';
import { NuGetApi, NuGetPublished, NuGetPublishOptions, SymbolsRefused } from '../nuget-api';
import { ApiError } from '../problem';

/** The job id the fake's reindex answers with. */
export const NUGET_REINDEX_JOB = '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d40';

/** A NuGet reindex job as `GET …/reindex` answers it. */
export function nugetReindexJob(id: string, state: Job['state'], done = 0, result: Job['result'] = null): Job {
  return {
    id,
    kind: 'nuget-reindex',
    state,
    replica: null,
    attempt: 1,
    maxAttempts: 5,
    enqueuedAt: '2026-12-10T08:00:00Z',
    startedAt: state === 'queued' ? null : '2026-12-10T08:00:01Z',
    finishedAt: state === 'succeeded' || state === 'failed' || state === 'cancelled' ? '2026-12-10T08:00:41Z' : null,
    progress: state === 'queued' ? null : { done, total: 12, unit: 'packages' },
    result,
    error: null,
    triggeredBy: null,
    target: { kind: 'repository', key: '7' },
    href: `/api/v1/system/jobs/${id}`,
  };
}

/**
 * The screens' push of a NuGet package (R-NUGET-006): `published` is what the next push answers, a stored version or a refusal;
 * `symbolsRefusal` refuses the symbol package after the package was stored. `calls` records each push's repository and files.
 */
@Injectable()
export class FakeNuGetApi extends NuGetApi {
  published: NuGetPublished | ApiError = { id: 'Contoso.Logging', version: '2.4.0', symbols: 'none' };
  symbolsRefusal: ApiError | null = null;
  readonly calls: { readonly ref: string; readonly pkg: number; readonly symbols: number | null }[] = [];

  override async publish(ref: string, pkg: Blob, symbols: Blob | null, options: NuGetPublishOptions = {}): Promise<NuGetPublished> {
    this.calls.push({ ref, pkg: pkg.size, symbols: symbols?.size ?? null });
    options.onProgress?.(pkg.size, pkg.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    if (!symbols) return { ...answer, symbols: 'none' };
    options.onSymbols?.();
    if (this.symbolsRefusal) throw new SymbolsRefused({ ...answer, symbols: 'none' }, this.symbolsRefusal);
    return { ...answer, symbols: 'stored' };
  }
}

export function provideNuGetFakes(): Provider[] {
  return [{ provide: NuGetApi, useClass: FakeNuGetApi }];
}
