import { Injectable, Provider } from '@angular/core';
import { ApkApi, ApkPublished } from '../apk-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/** The screens' upload of an apk package (R-APK-013): `published` is what the next upload answers; `uploads` records each upload. */
@Injectable()
export class FakeApkApi extends ApkApi {
  published: ApkPublished | ApiError = {
    path: 'v3.25/main/x86_64/acme-agent-1.4.3-r0.apk',
    directory: 'v3.25/main/x86_64',
    name: 'acme-agent',
    version: '1.4.3-r0',
  };
  readonly uploads: { readonly ref: string; readonly file: string; readonly directory: string; readonly arch: string }[] = [];

  override async publish(ref: string, file: File, directory: string, arch: string, options: TransferOptions = {}): Promise<ApkPublished> {
    this.uploads.push({ ref, file: file.name, directory, arch });
    options.onProgress?.(file.size, file.size);
    if (this.published instanceof ApiError) throw this.published;
    return this.published;
  }
}

export function provideApkFakes(): Provider[] {
  return [{ provide: ApkApi, useClass: FakeApkApi }];
}
