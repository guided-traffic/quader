import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Job, JobReference } from './jobs-api';
import { readNpmManifest, npmTarballOf, npmTarballPath } from './npm-tarball';
import { ApiError } from './problem';
import { encodePath } from './refs';
import { repositoryUrl } from './repositories-api';
import { Schema } from './types';
import { ScreenPublish, TransferAnswer, TransferOptions, UploadTransfer } from './upload-transfer';

/* The screens' upload of an npm package (formats/npm.md R-NPM-036, api-and-ui.md Q-UI-1879): the tarball's deploy through /files/. */

/**
 * What an upload from the screen stored: the package's name and version as the server stored them, and the server's `npm-notice` (the
 * latest guard kept `latest` where it was, or the upload was the acknowledged retry of the caller's own publish; null for none).
 */
export interface NpmPublished {
  readonly name: string;
  readonly version: string;
  readonly notice: string | null;
}

/** A path for a tarball the screen could not read: the server reads it and answers the path it belongs at, or why it is no package. */
const UNREAD_PATH = 'package.tgz';

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpNpmApi) })
export abstract class NpmApi {
  /**
   * The screens' upload of a `.tgz` (R-NPM-036, Q-UI-1879): the name and the version of its package.json address it at its path,
   * `<name>/-/<basename>-<version>.tgz`; `POST …/upload-tokens` issues the caller's token of five minutes for this repository, and the
   * tarball goes with it as the raw body to that path under the repository's `/files/` address (`publishPath`, served by the role
   * packages with every check of `npm publish`). The server reads the tarball again; when it answers `npm_deploy_path` with the path the
   * tarball belongs at (a package.json the screen read otherwise, or could not read), the tarball goes once more to that path. The token
   * is revoked once the upload answered, and is never shown, logged, stored or put into an address. The answer's `npm-notice` is the
   * result's `notice`. A refusal rejects with the `ApiError` of the files API's problem.
   */
  abstract publish(ref: string, tarball: Blob, options?: TransferOptions): Promise<NpmPublished>;
  /**
   * `POST …/reindex` of a local repository (R-NPM-035): the job that reads every stored tarball again and rewrites what Quader keeps of
   * each version where it now reads differently. A reindex that is queued or running already rejects with `409 reindex_running`, whose
   * problem names that job.
   */
  abstract reindex(ref: string, idempotencyKey: string): Promise<JobReference>;
  /** `GET …/reindex` (R-REPO-016): the repository's newest reindex job, whatever its state, or null when none is kept. */
  abstract latestReindex(ref: string): Promise<Job | null>;
}

/**
 * What a finished npm reindex recorded (R-NPM-035): the packages and versions read, the packages rewritten, and the versions left as
 * stored, damaged (their tarball no longer has its integrity) or refused (the reader refuses them now), each named up to twenty times.
 */
export interface NpmReindexResult {
  readonly packages: number;
  readonly versions: number;
  readonly rewritten: number;
  readonly damaged: number;
  readonly refused: number;
  readonly damagedVersions: readonly string[];
  readonly refusedVersions: readonly string[];
}

/** The counts of an npm reindex job's result, or null for a result that has none of them. */
export function npmReindexResultOf(result: unknown): NpmReindexResult | null {
  if (!result || typeof result !== 'object') return null;
  const r = result as Record<string, unknown>;
  const n = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : null);
  const names = (v: unknown) => (Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []);
  const counts = [n(r['packages']), n(r['versions']), n(r['rewritten']), n(r['damaged']), n(r['refused'])];
  if (counts.some((c) => c === null)) return null;
  const [packages, versions, rewritten, damaged, refused] = counts as number[];
  return {
    packages: packages!,
    versions: versions!,
    rewritten: rewritten!,
    damaged: damaged!,
    refused: refused!,
    damagedVersions: names(r['damagedVersions']),
    refusedVersions: names(r['refusedVersions']),
  };
}

@Injectable()
export class HttpNpmApi extends NpmApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);
  private readonly client = inject(ApiClient);

  override async reindex(ref: string, idempotencyKey: string): Promise<JobReference> {
    return (await this.client.post<{ job: JobReference }>(`${repositoryUrl(ref)}/reindex`, undefined, { idempotencyKey })).body.job;
  }

  override async latestReindex(ref: string): Promise<Job | null> {
    return (await this.client.getJson<Schema<'RepositoryReindex'>>(`${repositoryUrl(ref)}/reindex`)).body.job;
  }

  override async publish(ref: string, tarball: Blob, options: TransferOptions = {}): Promise<NpmPublished> {
    const read = await readNpmManifest(tarball);
    const first = read ? npmTarballPath(read.name, read.version) : UNREAD_PATH;
    const issued = await this.tokens.issue(ref);
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: `Bearer ${issued.token}` };
    const send = (path: string): Promise<TransferAnswer<{ path?: string }>> =>
      this.transfer.sendForAnswer<{ path?: string }>('PUT', `${issued.publishPath}${encodePath(path)}`, tarball, headers, options);
    try {
      let path = first;
      let answer: TransferAnswer<{ path?: string }>;
      try {
        answer = await send(path);
      } catch (e) {
        const canonical = canonicalOf(e);
        if (canonical === null || canonical === path) throw e;
        path = canonical;
        answer = await send(path);
      }
      const stored = npmTarballOf(path) ?? { name: read?.name ?? '', version: read?.version ?? '' };
      return { ...stored, notice: answer.headers.get('npm-notice') || null };
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/** The path a tarball belongs at, as the server's `npm_deploy_path` names it; `null` for any other answer. */
function canonicalOf(e: unknown): string | null {
  if (!(e instanceof ApiError) || e.problem?.code !== 'npm_deploy_path') return null;
  const p = e.problem['canonicalPath'];
  return typeof p === 'string' && p !== '' ? p : null;
}
