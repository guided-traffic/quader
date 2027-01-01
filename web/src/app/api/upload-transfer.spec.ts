import { XhrFactory } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { UploadsInFront } from '../shared/in-front';
import { provideFakeApis } from './testing/fakes';
import { UploadTransfer } from './upload-transfer';

// The one client that sends a file hands what an answer says of the package's place (`Quader-Shadows`, R-REPO-048) to the dialog's
// notice, whichever of its calls a format uses. The browser's transport is a stub that answers at once.

class AnsweringXhr extends EventTarget {
  readonly upload = new EventTarget();
  status = 201;
  statusText = 'Created';
  response = '{}';
  responseText = '{}';
  responseURL = '';
  responseType = '';
  withCredentials = false;
  constructor(private readonly header: string) {
    super();
  }
  open = (): void => undefined;
  setRequestHeader = (): void => undefined;
  abort = (): void => undefined;
  getAllResponseHeaders(): string {
    return `Quader-Shadows: ${this.header}\r\n`;
  }
  getResponseHeader(name: string): string | null {
    return name.toLowerCase() === 'quader-shadows' ? this.header : null;
  }
  send(): void {
    queueMicrotask(() => this.dispatchEvent(new Event('load')));
  }
}

describe('The transfer of an upload (R-UI-012)', () => {
  for (const call of ['send', 'sendForAnswer', 'sendForHeaders'] as const) {
    it(`R-REPO-048 ${call} tells where the package stands in front of a remote repository's`, async () => {
      const header = 'repository="web/local", in=("web/all")';
      TestBed.configureTestingModule({
        providers: [provideRouter([]), ...provideFakeApis(), { provide: XhrFactory, useValue: { build: () => new AnsweringXhr(header) } }],
      });
      await TestBed.inject(UploadTransfer)[call]('PUT', '/api/npm/web/local/lib', new Blob(['x']), {});
      expect(TestBed.inject(UploadsInFront).all()).toEqual([{ repository: 'web/local', claimed: false, pairs: [{ virtual: 'web/all' }], more: false }]);
    });
  }
});
