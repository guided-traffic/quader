import { Injectable, Provider } from '@angular/core';
import { HuggingFaceApi, ModelCommit, ModelUpload, ModelUploadOptions } from '../huggingface-api';
import { ApiError } from '../problem';

/**
 * The screens' upload of files to a Hugging Face model or dataset (R-HF-037, R-HF-049): `committed` is what the next upload answers;
 * `calls` records each upload with its kind, its ID, its branch, its summary and its files' paths and sizes. `hashing`, when set, is awaited while the upload says it
 * hashes that file, so a test sees the dialog in the middle of a hash.
 */
@Injectable()
export class FakeHuggingFaceApi extends HuggingFaceApi {
  committed: ModelCommit | ApiError = { commit: '4f1c9e2ab37d05c8e6f1a2b3c4d5e6f708192a3b' };
  readonly calls: {
    readonly ref: string;
    readonly kind: string;
    readonly model: string;
    readonly branch: string;
    readonly summary: string;
    readonly files: readonly { path: string; size: number }[];
  }[] = [];

  hashing: { readonly path: string; readonly until: Promise<void> } | null = null;

  override async upload(ref: string, upload: ModelUpload, options: ModelUploadOptions = {}): Promise<ModelCommit> {
    const total = upload.files.reduce((n, f) => n + f.file.size, 0);
    this.calls.push({
      ref,
      kind: upload.kind,
      model: upload.model,
      branch: upload.branch,
      summary: upload.summary ?? '',
      files: upload.files.map((f) => ({ path: f.path, size: f.file.size })),
    });
    if (this.hashing) {
      options.onHashing?.(this.hashing.path);
      await this.hashing.until;
      options.onHashing?.(null);
    }
    options.onProgress?.(total, total);
    const answer = this.committed;
    if (answer instanceof ApiError) throw answer;
    return answer;
  }
}

export function provideHuggingFaceFakes(): Provider[] {
  return [{ provide: HuggingFaceApi, useClass: FakeHuggingFaceApi }];
}
