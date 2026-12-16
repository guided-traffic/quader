import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { MavenApi } from '../../../api/maven-api';
import { ApiError } from '../../../api/problem';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeMavenApi } from '../../../api/testing/fakes-maven';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { MavenUploadData, MavenUploadDialog } from './maven-upload-dialog';

const POM = `<project xmlns="http://maven.apache.org/POM/4.0.0"><parent><groupId>org.acme.tools</groupId><artifactId>parent</artifactId><version>2.4.1</version></parent><artifactId>http-client</artifactId></project>`;
const FOLDER = 'org/acme/tools/http-client/2.4.1';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakeMavenApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [MavenUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'web/maven-local' } satisfies MavenUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(MavenApi) as FakeMavenApi;
  setup?.(api);
  const fixture = TestBed.createComponent(MavenUploadDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const choose = async (files: readonly File[]): Promise<void> => {
    const input = root.querySelector<HTMLInputElement>('input[type="file"]')!;
    Object.defineProperty(input, 'files', { value: files, configurable: true });
    input.dispatchEvent(new Event('change'));
    // The POM is read from its bytes before the plan is shown.
    await new Promise((resolve) => setTimeout(resolve, 0));
    await settle(fixture);
  };
  const upload = async (): Promise<void> => {
    buttonOf(root, 'Upload').click();
    await settle(fixture);
  };
  const rows = () => [...root.querySelectorAll('tbody tr')].map((tr) => [text(tr.querySelector('th')!), text(tr.querySelector('td')!)]);
  return { fixture, root, api, close, choose, upload, rows };
}

function buttonOf(root: ParentNode, label: string): HTMLButtonElement {
  const b = [...root.querySelectorAll<HTMLButtonElement>('button')].find((x) => text(x) === label);
  if (!b) throw new Error(`no button ${label}`);
  return b;
}

const chosen = () => [new File([POM], 'pom.xml'), new File([new Uint8Array(2048)], 'http-client-2.4.1.jar'), new File(['x'], 'http-client-2.4.1.jar.sha1')];

describe('Upload package of a Maven repository (R-MVN-006)', () => {
  it("R-MVN-006 reads the coordinates from the POM, shows each file's path before the upload and its outcome after, and links the version", async () => {
    const d = await open((api) => (api.answer = (path) => ({ created: !path.endsWith('.pom') })));
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.choose(chosen());
    expect([...d.root.querySelectorAll('[data-testid="maven-upload-coordinates"] div')].map((x) => text(x))).toEqual(['Packageorg.acme.tools:http-client', 'Version2.4.1']);
    expect(d.rows()).toEqual([
      [`${FOLDER}/http-client-2.4.1.pomfrom pom.xml`, 'waiting'],
      [`${FOLDER}/http-client-2.4.1.jar`, 'waiting'],
      ['http-client-2.4.1.jar.sha1', 'Not sent: Quader computes checksums and maven-metadata.xml itself.'],
    ]);
    await d.upload();
    expect(d.api.calls).toEqual([
      { ref: 'web/maven-local', path: `${FOLDER}/http-client-2.4.1.pom`, size: POM.length },
      { ref: 'web/maven-local', path: `${FOLDER}/http-client-2.4.1.jar`, size: 2048 },
    ]);
    expect(d.rows().map((r) => r[1])).toEqual(['check_circlestored already', 'check_circleuploaded', 'Not sent: Quader computes checksums and maven-metadata.xml itself.']);
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(text(link)).toBe('Open version');
    expect(link.getAttribute('href')).toBe('/projects/web/packages/maven/org.acme.tools:http-client@2.4.1');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    await expectAccessible(d.root);
  });

  it('R-UI-216 a refused file says why and holds back the files after it; Upload sends them all again', async () => {
    const refusal = new ApiError(409, { code: 'pom_coordinates', status: 409, detail: 'The POM names org.acme:lib:1.0, the path org.acme.tools:http-client:2.4.1.' }, 'r-1');
    const d = await open((api) => (api.answer = () => refusal));
    await d.choose(chosen());
    await d.upload();
    expect(d.api.calls).toHaveLength(1);
    expect(d.rows()[0]![1]).toContain('org.acme:lib:1.0');
    expect(d.rows()[1]![1]).toBe('not sent');
    d.api.answer = () => ({ created: true });
    await d.upload();
    expect(d.api.calls.map((c) => c.path)).toEqual([`${FOLDER}/http-client-2.4.1.pom`, `${FOLDER}/http-client-2.4.1.pom`, `${FOLDER}/http-client-2.4.1.jar`]);
    buttonOf(d.root, 'Close').click();
    expect(d.close).toHaveBeenCalledWith(true);
  });

  it('R-UI-215 a refused file\'s outcome is brought into view, so the dialog\'s one scroll never hides it', async () => {
    const refusal = new ApiError(409, { code: 'pom_coordinates', status: 409, detail: 'The POM names org.acme:lib:1.0, the path org.acme.tools:http-client:2.4.1.' }, 'r-1');
    const d = await open((api) => (api.answer = () => refusal));
    await d.choose(chosen());
    const shown = vi.fn(function (this: HTMLElement) {
      return this;
    });
    Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', { value: shown, configurable: true });
    try {
      await d.upload();
      expect(shown).toHaveBeenCalledWith({ block: 'nearest' });
      expect((shown.mock.contexts[0] as HTMLElement).classList).toContain('failed');
    } finally {
      delete (HTMLElement.prototype as Partial<HTMLElement>).scrollIntoView;
    }
  });

  it('R-MVN-007 a POM it cannot read is refused with the reason, and nothing can be sent', async () => {
    const d = await open();
    await d.choose([new File(['<project><artifactId>lib</artifactId><version>1.0</version></project>'], 'pom.xml'), new File(['x'], 'lib-1.0.jar')]);
    expect(text(d.root.querySelector('[data-testid="maven-upload-refusal"] span:last-child')!)).toBe('The POM names no groupId, nor does its parent.');
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    buttonOf(d.root, 'Cancel').click();
    expect(d.close).toHaveBeenCalledWith(false);
  });
});
