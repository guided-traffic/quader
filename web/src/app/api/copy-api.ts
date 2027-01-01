import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { JobReference } from './jobs-api';
import { seg } from './query';
import { repositoryUrl } from './refs';
import { Schema } from './types';

/* The copy and the move of items and the copy of a version (tag `items` and `packages`, storage.md R-STOR-019, R-STOR-119, R-API-027). */

export type ContentCopyInput = Schema<'ContentCopyInput'>;
export type VersionCopyInput = Schema<'VersionCopyInput'>;
export type CopyResult = Schema<'CopyResult'>;
export type CopyMessage = Schema<'CopyMessage'>;
/** Why an item of a copy was refused or left out: the API's closed list (Q-UI-2090), every entry of which the dialog says. */
export type CopyCode = Schema<'CopyCode'>;
/** What a format says of a version it took, which is no refusal: the API's closed list (formats/go.md Q-GO-16941). */
export type CopyNoteCode = Schema<'CopyNoteCode'>;
export type CopyVersionNote = Schema<'CopyVersionNote'>;
export type CopyVersionResult = Schema<'CopyVersionResult'>;
/** Why the source remote could not fetch a file of a refused version (storage.md Q-STOR-21860). */
export type CopyFetchFailure = Schema<'CopyFetchFailure'>;

/** A copy answers its result (200), or the job that runs it above the synchronous bound (202, R-API-015). */
export type CopyOutcome = { readonly done: true; readonly result: CopyResult } | { readonly done: false; readonly job: JobReference };

/**
 * The copy API: the server decides `read` (a move: `delete`) on every source item and `deploy` on every target path itself, and reports
 * a refused item in the result, not as a failure; a request it cannot run at all (a virtual source, a target of another format) is an
 * `ApiError`. `dryRun` reports the same and changes nothing.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpCopyApi) })
export abstract class CopyApi {
  /** `POST /api/v1/content/copy`, or `/move` with `move`. */
  abstract copyContent(input: ContentCopyInput, move: boolean): Promise<CopyOutcome>;
  /** `POST …/repositories/{repo}/packages/{name}/versions/{version}/copy`: a version with its closure (R-STOR-119); `repository` is its source. */
  abstract copyVersion(repository: string, name: string, version: string, input: VersionCopyInput): Promise<CopyOutcome>;
}

@Injectable()
export class HttpCopyApi extends CopyApi {
  private readonly client = inject(ApiClient);

  copyContent(input: ContentCopyInput, move: boolean): Promise<CopyOutcome> {
    return this.send(`/api/v1/content/${move ? 'move' : 'copy'}`, input);
  }

  copyVersion(repository: string, name: string, version: string, input: VersionCopyInput): Promise<CopyOutcome> {
    return this.send(`${repositoryUrl(repository)}/packages/${seg(name)}/versions/${seg(version)}/copy`, input);
  }

  private async send(url: string, input: unknown): Promise<CopyOutcome> {
    const r = await this.client.post<CopyResult | { job: JobReference }>(url, input);
    return r.status === 202 && 'job' in r.body ? { done: false, job: r.body.job } : { done: true, result: r.body as CopyResult };
  }
}
