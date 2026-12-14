import { Provider } from '@angular/core';
import { HuggingFaceApi, ModelCommit, ModelUpload } from '../huggingface-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/**
 * The screens' upload of files to a Hugging Face model (R-HF-037): `committed` is what the next upload answers; `calls` records each
 * upload with its model, its branch, its summary and its files' paths and sizes.
 */
export class FakeHuggingFaceApi extends HuggingFaceApi {
  committed: ModelCommit | ApiError = { commit: '4f1c9e2ab37d05c8e6f1a2b3c4d5e6f708192a3b' };
  readonly calls: {
    readonly ref: string;
    readonly model: string;
    readonly branch: string;
    readonly summary: string;
    readonly files: readonly { path: string; size: number }[];
  }[] = [];

  override async upload(ref: string, upload: ModelUpload, options: TransferOptions = {}): Promise<ModelCommit> {
    const total = upload.files.reduce((n, f) => n + f.file.size, 0);
    this.calls.push({
      ref,
      model: upload.model,
      branch: upload.branch,
      summary: upload.summary ?? '',
      files: upload.files.map((f) => ({ path: f.path, size: f.file.size })),
    });
    options.onProgress?.(total, total);
    const answer = this.committed;
    if (answer instanceof ApiError) throw answer;
    return answer;
  }
}

export function provideHuggingFaceFakes(): Provider[] {
  return [{ provide: HuggingFaceApi, useClass: FakeHuggingFaceApi }];
}
