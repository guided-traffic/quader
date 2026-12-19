import { Injectable, forwardRef, inject } from '@angular/core';
import { bytesOf, sha256Of } from '../shared/sha256-stream';
import { ApiError } from './problem';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/*
 * The screens' upload of files to a Hugging Face model or dataset (formats/huggingface.md R-HF-037, R-HF-049, Q-HF-113, Q-HF-150): one
 * commit of the chosen files on a branch, through the format's own write routes as huggingface_hub drives them, with the caller's upload
 * token of five minutes. A dataset's routes are a model's with the type's prefix (R-HF-042): api/datasets/{id}/…, datasets/{id}.git/….
 *
 *   create {type} (409 kept) ──▶ branch (409 kept) ──▶ preupload ──▶ LFS batch, PUT, completion, verify ──▶ commit (NDJSON)
 */

/** A file of the commit: its path in the model or dataset and its bytes. */
export interface ModelFile {
  readonly path: string;
  readonly file: Blob;
}

/** What a commit's files are: a model's or a dataset's (Q-HF-150). */
export type HubKind = 'model' | 'dataset';

/** What one upload asks: its kind, the model or dataset as `<org>/<name>`, the branch and the files; the summary names the commit. */
export interface ModelUpload {
  readonly kind: HubKind;
  readonly model: string;
  readonly branch: string;
  readonly files: readonly ModelFile[];
  readonly summary?: string;
}

/** How an upload is followed and stopped; `onHashing` names the file being hashed, and `null` once its hash is done. */
export interface ModelUploadOptions extends TransferOptions {
  readonly onHashing?: (path: string | null) => void;
}

/** The commit the upload made. */
export interface ModelCommit {
  readonly commit: string;
}

/** How many files one preupload asks about (the server takes 1,000). */
const PREUPLOAD_CHUNK = 256;
const SAMPLE_BYTES = 512;
const MEDIA_LFS = 'application/vnd.git-lfs+json';
/** The commit's summary when none is given. */
export const DEFAULT_SUMMARY = 'Upload files';

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpHuggingFaceApi) })
export abstract class HuggingFaceApi {
  /**
   * One commit of the files on the branch (R-HF-037, R-HF-049): `POST …/upload-tokens` issues the caller's token for this repository; the
   * model or dataset is created with its type (an existing one is kept), a branch other than `main` is created from `main` (an existing one is kept), preupload names how
   * each file travels, a file by LFS is hashed in slices, sent and verified, and the commit names every file. The progress counts a file by
   * LFS twice, once hashed and once sent; nothing holds a whole file in memory but one of the commit's own, at most 10 MB. The token is revoked once the upload
   * answered, failed or was cancelled, and is never shown, logged, stored or put into an address. A refusal rejects with its `ApiError`.
   */
  abstract upload(ref: string, upload: ModelUpload, options?: ModelUploadOptions): Promise<ModelCommit>;
}

@Injectable()
export class HttpHuggingFaceApi extends HuggingFaceApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async upload(ref: string, upload: ModelUpload, options: ModelUploadOptions = {}): Promise<ModelCommit> {
    const issued = await this.tokens.issue(ref);
    const call = new Calls(this.transfer, issued.publishPath, issued.token, options.signal);
    // A dataset's addresses put the type's prefix before its ID (R-HF-042): api/datasets/{id}/… and datasets/{id}.git/….
    const dataset = upload.kind === 'dataset';
    const api = `${dataset ? 'api/datasets' : 'api/models'}/${upload.model}`;
    const model = dataset ? `datasets/${upload.model}` : upload.model;
    const rev = encodeURIComponent(upload.branch);
    try {
      const [organization = '', name = ''] = upload.model.split('/');
      await keepConflict(call.json(`api/repos/create`, { name, organization, type: upload.kind }));
      if (upload.branch !== 'main') await keepConflict(call.json(`${api}/branch/${rev}`, {}));

      const modes = new Map<string, string>();
      for (let i = 0; i < upload.files.length; i += PREUPLOAD_CHUNK) {
        const chunk = upload.files.slice(i, i + PREUPLOAD_CHUNK);
        const files = await Promise.all(chunk.map(async (f) => ({ path: f.path, size: f.file.size, sample: base64Of(await bytesOf(f.file.slice(0, SAMPLE_BYTES))) })));
        const answer = (await call.json(`${api}/preupload/${rev}`, { files })) as PreuploadAnswer | null;
        for (const f of answer?.files ?? []) if (!f.shouldIgnore) modes.set(f.path, f.uploadMode);
      }

      const total = upload.files.reduce((n, f) => n + f.file.size * (modes.get(f.path) === 'lfs' ? 2 : 1), 0);
      let sent = 0;
      const onProgress = (loaded: number): void => options.onProgress?.(Math.min(sent + loaded, total), total);
      const lines: string[] = [JSON.stringify({ key: 'header', value: { summary: upload.summary?.trim() || DEFAULT_SUMMARY, description: '' } })];
      for (const f of upload.files) {
        const mode = modes.get(f.path);
        if (mode === undefined) continue;
        if (mode === 'lfs') {
          options.onHashing?.(f.path);
          const oid = await call.lfs(model, f.file, onProgress, () => options.onHashing?.(null));
          lines.push(JSON.stringify({ key: 'lfsFile', value: { path: f.path, algo: 'sha256', oid, size: f.file.size } }));
          sent += f.file.size;
        } else {
          lines.push(JSON.stringify({ key: 'file', value: { path: f.path, content: base64Of(await bytesOf(f.file)), encoding: 'base64' } }));
        }
        sent += f.file.size;
        onProgress(0);
      }
      const answer = await call.send<{ commitOid?: string }>(`${api}/commit/${rev}`, new Blob([lines.join('\n') + '\n']), 'application/x-ndjson');
      return { commit: answer?.commitOid ?? '' };
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/** The calls of one upload: below the repository's protocol address with the token, and to an upload grant without it. */
class Calls {
  constructor(
    private readonly transfer: UploadTransfer,
    private readonly base: string,
    private readonly token: string,
    private readonly signal: AbortSignal | undefined,
  ) {}

  /** A JSON question to a route below the repository's address, with the token. */
  json(path: string, body: unknown, type = 'application/json'): Promise<unknown> {
    return this.send(path, new Blob([JSON.stringify(body)]), type);
  }

  send<T>(path: string, body: Blob, type: string): Promise<T | null> {
    const headers = { Authorization: `Bearer ${this.token}`, 'Content-Type': type, Accept: type === 'application/x-ndjson' ? 'application/json' : type };
    return this.transfer.sendForAnswer<T>('POST', `${this.base}${path}`, body, headers, { signal: this.signal }).then((a) => a.body);
  }

  /**
   * Sends one file by LFS (R-HF-028) to the model or dataset `model` (a dataset's as `datasets/<id>`): it is hashed in slices, the batch names where, the bytes go there whole or in its parts with the
   * upload grant, each a slice of the file, a completion assembles the parts, and verify confirms the object. `onProgress` counts the bytes
   * hashed, then the file's size and the bytes sent; `hashed` is called once the hash is done. Answers the file's SHA-256.
   */
  async lfs(model: string, file: Blob, onProgress: (loaded: number) => void, hashed: () => void): Promise<string> {
    const oid = hexOf(await sha256Of(file, { signal: this.signal, onProgress }));
    hashed();
    const object = `${model}.git/info/lfs/objects/${oid}/${file.size}`;
    const ask = { operation: 'upload', transfers: ['basic', 'multipart'], hash_algo: 'sha256', objects: [{ oid, size: file.size }] };
    const answer = (await this.json(`${model}.git/info/lfs/objects/batch`, ask, MEDIA_LFS)) as BatchAnswer | null;
    const entry = answer?.objects?.[0];
    if (entry?.error) throw new ApiError(entry.error.code, { code: 'lfs_refused', title: entry.error.message, status: entry.error.code }, null);
    const upload = entry?.actions?.upload;
    if (upload) {
      const chunk = Number(upload.header?.['chunk_size'] ?? 0);
      if (chunk > 0) {
        const parts: { partNumber: number; etag: string }[] = [];
        for (let n = 1, offset = 0; offset < file.size; n++, offset += chunk) {
          const at = offset;
          const href = pathOf(upload.header?.[String(n).padStart(5, '0')] ?? '');
          const headers = await this.transfer.sendForHeaders('PUT', href, file.slice(at, at + chunk), {}, { signal: this.signal, onProgress: (l) => onProgress(file.size + at + l) });
          parts.push({ partNumber: n, etag: headers.get('ETag') ?? '' });
        }
        const completion = new Blob([JSON.stringify({ oid, parts })]);
        await this.transfer.sendForAnswer('POST', pathOf(upload.href), completion, { 'Content-Type': MEDIA_LFS, Accept: MEDIA_LFS }, { signal: this.signal });
      } else {
        await this.transfer.sendForHeaders('PUT', pathOf(upload.href), file, { 'Content-Type': 'application/octet-stream' }, { signal: this.signal, onProgress: (l) => onProgress(file.size + l) });
      }
    }
    if (entry?.actions?.verify) await this.json(`${object}/verify`, { oid, size: file.size }, MEDIA_LFS);
    return oid;
  }
}

interface PreuploadAnswer {
  readonly files?: readonly { path: string; uploadMode: string; shouldIgnore?: boolean }[];
}

interface BatchAnswer {
  readonly objects?: readonly {
    oid: string;
    size: number;
    actions?: { upload?: { href: string; header?: Record<string, string> }; verify?: { href: string } };
    error?: { code: number; message: string };
  }[];
}

/** A create or a branch that exists already answers 409, which the upload keeps (huggingface_hub's exist_ok). */
async function keepConflict(call: Promise<unknown>): Promise<void> {
  try {
    await call;
  } catch (e) {
    if (!(e instanceof ApiError) || e.status !== 409) throw e;
  }
}

/** The path and query of an address the server answered: an upload grant is reached on the screen's own origin. */
export function pathOf(href: string): string {
  const u = new URL(href, location.origin);
  return u.pathname + u.search;
}

export function base64Of(bytes: ArrayBuffer): string {
  const view = new Uint8Array(bytes);
  let binary = '';
  for (let i = 0; i < view.length; i += 0x8000) binary += String.fromCharCode(...view.subarray(i, i + 0x8000));
  return btoa(binary);
}

function hexOf(bytes: Uint8Array): string {
  return [...bytes].map((b) => b.toString(16).padStart(2, '0')).join('');
}
