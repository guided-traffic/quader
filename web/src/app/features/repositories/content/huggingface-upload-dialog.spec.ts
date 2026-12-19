import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { HuggingFaceApi } from '../../../api/huggingface-api';
import { ApiError } from '../../../api/problem';
import { provideFakeApis } from '../../../api/testing/fakes';
import { FakeHuggingFaceApi } from '../../../api/testing/fakes-huggingface';
import { DIALOG_DATA, DialogRef } from '../../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../../testing/screen';
import { HuggingFaceUploadData, HuggingFaceUploadDialog } from './huggingface-upload-dialog';

/** Opens the dialog as the repository's page opens it, with the in-memory fakes; `close` records its result. */
async function open(setup?: (api: FakeHuggingFaceApi) => void) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  await TestBed.configureTestingModule({
    imports: [HuggingFaceUploadDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: DIALOG_DATA, useValue: { repository: 'research/hf-local' } satisfies HuggingFaceUploadData },
      { provide: DialogRef, useValue: { close } },
    ],
  }).compileComponents();
  const api = TestBed.inject(HuggingFaceApi) as FakeHuggingFaceApi;
  setup?.(api);
  const fixture = TestBed.createComponent(HuggingFaceUploadDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const pick = async (testid: string, files: File[]): Promise<void> => {
    const input = root.querySelector<HTMLInputElement>(`[data-testid="${testid}"]`)!;
    Object.defineProperty(input, 'files', { value: files, configurable: true });
    input.dispatchEvent(new Event('change'));
    await settle(fixture);
  };
  const type = async (id: string, value: string): Promise<void> => {
    const input = root.querySelector<HTMLInputElement>(`#${id}`)!;
    input.value = value;
    input.dispatchEvent(new Event('input'));
    await settle(fixture);
  };
  const upload = async (): Promise<void> => {
    buttonOf(root, 'Upload').click();
    await settle(fixture);
  };
  return { fixture, root, api, close, pick, type, upload };
}

function buttonOf(root: ParentNode, label: string): HTMLButtonElement {
  const b = [...root.querySelectorAll<HTMLButtonElement>('button')].find((x) => text(x) === label);
  if (!b) throw new Error(`no button ${label}`);
  return b;
}

/** A file of a folder the browser read: its path below the folder chosen. */
function inFolder(path: string, size: number): File {
  const f = new File([new Uint8Array(size)], path.split('/').pop()!);
  Object.defineProperty(f, 'webkitRelativePath', { value: path });
  return f;
}

describe('Upload files of a Hugging Face repository (R-HF-037, R-HF-049)', () => {
  it('R-HF-037 commits a folder on main and links the commit, which its branch names', async () => {
    const d = await open();
    expect(d.root.querySelector<HTMLInputElement>('#hf-upload-branch')!.value).toBe('main');
    expect(d.root.querySelector<HTMLInputElement>('#hf-upload-summary')!.value).toBe('Upload files');
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.type('hf-upload-model', 'research/tiny-llama');
    await d.pick('hf-upload-folder', [inFolder('tiny-llama/config.json', 64), inFolder('tiny-llama/weights/model.safetensors', 2048)]);
    expect(text(d.root.querySelector('[data-testid="hf-upload-files"]')!)).toContain('weights/model.safetensors');
    await d.upload();
    expect(d.api.calls).toEqual([
      {
        ref: 'research/hf-local',
        kind: 'model',
        model: 'research/tiny-llama',
        branch: 'main',
        summary: 'Upload files',
        files: [
          { path: 'config.json', size: 64 },
          { path: 'weights/model.safetensors', size: 2048 },
        ],
      },
    ]);
    expect(text(d.root.querySelector('[data-testid="hf-upload-outcome"]')!)).toBe('The files are committed to research/tiny-llama on the branch main.');
    // The commit is named by its branch; its hash stands only in the link to its page, whose Details show it (R-UI-283).
    expect(text(d.root)).not.toContain('4f1c9e2');
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(link.getAttribute('href')).toBe('/projects/research/packages/huggingface/research/tiny-llama@4f1c9e2ab37d05c8e6f1a2b3c4d5e6f708192a3b');
    link.click();
    expect(d.close).toHaveBeenCalledWith(true);
    await expectAccessible(d.root);
  });

  it('R-HF-049 asks whether the files are a model or a dataset, Model chosen, and links a dataset\'s commit', async () => {
    const d = await open();
    const kind = d.root.querySelector('[data-testid="hf-upload-kind"]')!;
    const pressed = (): string[] => [...kind.querySelectorAll('button[aria-pressed="true"]')].map((b) => text(b));
    expect(pressed()).toEqual(['Model']);
    expect(text(d.root.querySelector('label[for="hf-upload-model"]')!)).toBe('ID');
    buttonOf(kind, 'Dataset').click();
    await settle(d.fixture);
    expect(pressed()).toEqual(['Dataset']);
    expect(text(d.root.querySelector('#hf-upload-model-hint')!)).toBe("The dataset's ID, organization/name. A dataset that does not exist yet is created.");
    expect(text(d.root.querySelector('#hf-upload-summary-hint')!)).toBe("The commit's message in the dataset's history.");
    await d.type('hf-upload-model', 'research/tickets');
    await d.pick('hf-upload-chooser', [new File(['a,b'], 'train.csv')]);
    await d.upload();
    expect(d.api.calls.map((c) => [c.kind, c.model])).toEqual([['dataset', 'research/tickets']]);
    // A dataset's package is datasets/<org>/<name> (Q-HF-145): its commit's page is below that name.
    const link = d.root.querySelector<HTMLAnchorElement>('a.btn-confirm')!;
    expect(link.getAttribute('href')).toBe('/projects/research/packages/huggingface/datasets/research/tickets@4f1c9e2ab37d05c8e6f1a2b3c4d5e6f708192a3b');
    await expectAccessible(d.root);
  });

  it('R-HF-037 takes no model ID other than organization/name', async () => {
    const d = await open();
    await d.pick('hf-upload-chooser', [new File(['x'], 'README.md')]);
    await d.type('hf-upload-model', 'tiny-llama');
    expect(d.root.querySelector('#hf-upload-model')!.getAttribute('aria-invalid')).toBe('true');
    expect(buttonOf(d.root, 'Upload').disabled).toBe(true);
    await d.type('hf-upload-model', 'research/tiny-llama');
    expect(buttonOf(d.root, 'Upload').disabled).toBe(false);
  });

  it('R-HF-037 R-UI-215 names the file it hashes while it hashes it, in view, and the summary says where it stands', async () => {
    let done = (): void => undefined;
    const until = new Promise<void>((resolve) => (done = resolve));
    const d = await open((api) => (api.hashing = { path: 'weights/model.safetensors', until }));
    expect(text(d.root.querySelector('#hf-upload-summary-hint')!)).toBe("The commit's message in the model's history.");
    await d.type('hf-upload-model', 'research/tiny-llama');
    await d.pick('hf-upload-folder', [inFolder('tiny-llama/weights/model.safetensors', 2048)]);
    // The dialog's one scroll never hides what the upload does (R-UI-215): its end is brought into view.
    const shown = vi.fn();
    Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', { value: shown, configurable: true });
    await d.upload();
    expect(shown).toHaveBeenCalledWith({ block: 'nearest' });
    delete (HTMLElement.prototype as Partial<HTMLElement>).scrollIntoView;
    expect(text(d.root.querySelector('[data-testid="hf-upload-hashing"]')!)).toBe('Computing the checksum of weights/model.safetensors…');
    expect(d.root.querySelector('progress')!.getAttribute('aria-label')).toBe('Progress of the checksums and the upload');
    await expectAccessible(d.root);
    done();
    await d.fixture.whenStable();
    await settle(d.fixture);
    expect(d.root.querySelector('[data-testid="hf-upload-hashing"]')).toBeNull();
  });

  it('R-UI-216 a refused upload keeps the files and says why', async () => {
    const refusal = new ApiError(403, { code: 'forbidden', status: 403, detail: 'You may not deploy to this repository.' }, 'r-1');
    const d = await open((api) => (api.committed = refusal));
    await d.type('hf-upload-model', 'research/tiny-llama');
    await d.pick('hf-upload-chooser', [new File(['x'], 'README.md')]);
    await d.upload();
    expect(text(d.root.querySelector('quader-error-notice')!)).toContain('You may not deploy to this repository');
    expect(text(d.root.querySelector('.name')!)).toBe('README.md');
    await expectAccessible(d.root);
  });
});
