import { Injectable, Provider } from '@angular/core';
import { ContentCopyInput, CopyApi, CopyOutcome, CopyResult, VersionCopyInput } from '../copy-api';
import { ApiError } from '../problem';

/** A copy that took one file and refused nothing. */
export function copyResult(over: Partial<CopyResult> = {}): CopyResult {
  return { files: 1, folders: 0, unchanged: 0, bytes: 2048, messages: [], versions: [], unreadable: 0, ...over };
}

/** One call of the fake: the operation, the source (a version's repository, or the input's), and the input as sent. */
export interface CopyCall {
  readonly op: 'copy' | 'move' | 'version';
  readonly repository?: string;
  readonly name?: string;
  readonly version?: string;
  readonly input: ContentCopyInput | VersionCopyInput;
}

/**
 * The copy API in memory: every call is recorded and answered by `answer` (a result, or a job above the synchronous bound); `failure`
 * makes the next call fail as a refusal of the whole request does.
 */
@Injectable()
export class FakeCopyApi extends CopyApi {
  calls: CopyCall[] = [];
  answer: (call: CopyCall) => CopyOutcome = () => ({ done: true, result: copyResult() });
  failure: ApiError | null = null;

  override async copyContent(input: ContentCopyInput, move: boolean): Promise<CopyOutcome> {
    return this.call({ op: move ? 'move' : 'copy', input });
  }

  override async copyVersion(repository: string, name: string, version: string, input: VersionCopyInput): Promise<CopyOutcome> {
    return this.call({ op: 'version', repository, name, version, input });
  }

  private call(c: CopyCall): CopyOutcome {
    this.calls.push(c);
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
    return this.answer(c);
  }
}

export function provideCopyFakes(): Provider[] {
  return [{ provide: CopyApi, useClass: FakeCopyApi }];
}
