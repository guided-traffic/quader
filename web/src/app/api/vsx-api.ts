import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiError } from './problem';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/* The screens' upload of a VS Code extension (formats/vsx.md R-VSX-029, R-VSX-034): ovsx's own publish, with a token of the session. */

/** A version as the upload stored it: the extension's ID as the `.vsix` writes it, the version, and its target platform. */
export interface VsxPublished {
  readonly id: string;
  readonly version: string;
  /** `universal` for a `.vsix` of every platform. */
  readonly platform: string;
}

/** What the publish answers of the version it stored: Open VSX's document, of which the screen reads the identity. */
interface PublishAnswer {
  readonly namespace: string;
  readonly name: string;
  readonly version: string;
  readonly targetPlatform?: string;
}

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpVsxApi) })
export abstract class VsxApi {
  /**
   * The screens' upload of a `.vsix` (R-VSX-029): `POST …/upload-tokens` issues the caller's token of five minutes for this repository, and
   * the file goes with it as the raw body to the publish route (`publishPath`), where the server runs every check of `ovsx publish` and
   * answers the version it stored; the file names the extension, the version and the platform, the screen none of them. The token is
   * revoked once the upload answered, and is never shown, logged, stored or put into an address. A refusal rejects with an `ApiError` whose
   * code and sentence are the publish route's.
   */
  abstract publish(ref: string, vsix: File, options?: TransferOptions): Promise<VsxPublished>;
}

@Injectable()
export class HttpVsxApi extends VsxApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, vsix: File, options: TransferOptions = {}): Promise<VsxPublished> {
    const issued = await this.tokens.issue(ref);
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: `Bearer ${issued.token}` };
    try {
      const d = await this.transfer.send<PublishAnswer>('POST', issued.publishPath, vsix, headers, options);
      return { id: `${d.namespace}.${d.name}`, version: d.version, platform: d.targetPlatform ?? 'universal' };
    } catch (e) {
      throw vsxFailure(e);
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/**
 * The refusal of the publish route as the screens read one (R-UI-216): the route answers Open VSX's shape with the platform's code,
 * `{"error": "<sentence>", "code": "<code>"}` (R-VSX-011), whose sentence becomes the problem's `detail`; every other fact of the answer
 * stays. Anything else passes unchanged.
 */
export function vsxFailure(e: unknown): unknown {
  if (!(e instanceof ApiError)) return e;
  const said = e.problem ?? parsed(e.answer.body);
  if (typeof said?.['error'] !== 'string' || typeof said['code'] !== 'string') return e;
  const problem = { code: said['code'], status: e.status, detail: said['error'] };
  const out = new ApiError(e.status, problem, e.requestId, e.retryAfterSeconds, { ...e.answer, body: null, bodyLength: null });
  out.afterRetry = e.afterRetry;
  return out;
}

function parsed(body: string | null): Readonly<Record<string, unknown>> | null {
  try {
    const v: unknown = JSON.parse(body ?? 'null');
    return typeof v === 'object' ? (v as Record<string, unknown> | null) : null;
  } catch {
    return null;
  }
}
