import { Injectable, Provider } from '@angular/core';
import { MavenApi, MavenDeployed } from '../maven-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/**
 * The screens' upload of a Maven file (R-MVN-006): `answer` decides what the deploy of a path answers (stored by default); `calls` records
 * each deploy's path and size in the order they went.
 */
@Injectable()
export class FakeMavenApi extends MavenApi {
  answer: (path: string) => MavenDeployed | ApiError = () => ({ created: true });
  readonly calls: { readonly ref: string; readonly path: string; readonly size: number }[] = [];

  override async deploy(ref: string, path: string, file: Blob, options: TransferOptions = {}): Promise<MavenDeployed> {
    this.calls.push({ ref, path, size: file.size });
    options.onProgress?.(file.size, file.size);
    const answer = this.answer(path);
    if (answer instanceof ApiError) throw answer;
    return answer;
  }
}

export function provideMavenFakes(): Provider[] {
  return [{ provide: MavenApi, useClass: FakeMavenApi }];
}
