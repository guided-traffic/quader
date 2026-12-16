import { describe, it } from 'vitest';
import { HuggingFaceApi } from '../../../api/huggingface-api';
import { FakeHuggingFaceApi } from '../../../api/testing/fakes-huggingface';
import { Get, click, expectState, fill, openDialog, stable } from '../../../testing/states';
import { HuggingFaceUploadData, HuggingFaceUploadDialog } from './huggingface-upload-dialog';

/**
 * Upload files of a Hugging Face repository in a browser (R-HF-037, Q-HF-135, Q-HF-136), opened as the repository's page opens it (40 rem,
 * at most 95 % of the window): a folder chosen, with the summary's hint, and a weight file being hashed before it is sent, the line under
 * the progress naming it. Long names, as a team's repositories and models have them. `UI_STATES_PICTURES=1` adds the dark scheme.
 */
const REPOSITORY = 'platform-engineering/huggingface-internal-models-for-support';
const MODEL = 'platform-engineering/support-chat-assistant-1b-instruct';
const WEIGHTS = 'weights/model-00001-of-00004-support-chat-assistant-1b-instruct.safetensors';

/** A file of the folder chosen: its path below the folder, a kilobyte. */
function inFolder(path: string): File {
  const f = new File([new Uint8Array(1024)], path.split('/').pop()!);
  Object.defineProperty(f, 'webkitRelativePath', { value: `support-chat/${path}` });
  return f;
}

/** Opens the dialog with a model's ID and a folder of three files; `upload` presses Upload while the weights are hashed, never answered. */
async function open(upload: boolean): Promise<void> {
  const data: HuggingFaceUploadData = { repository: REPOSITORY };
  const { panel } = await openDialog(HuggingFaceUploadDialog, {
    data,
    width: '40rem',
    maxWidth: '95vw',
    setup: (get: Get) => {
      const api = get(HuggingFaceApi) as FakeHuggingFaceApi;
      api.hashing = { path: WEIGHTS, until: new Promise(() => undefined) };
    },
  });
  await fill(panel, 'Model', MODEL);
  const input = panel.querySelector<HTMLInputElement>('[data-testid="hf-upload-folder"]')!;
  Object.defineProperty(input, 'files', { value: [inFolder('config.json'), inFolder('tokenizer.json'), inFolder(WEIGHTS)], configurable: true });
  input.dispatchEvent(new Event('change'));
  await stable();
  if (upload) await click(panel, 'Upload');
}

describe('Upload files of a Hugging Face repository in a browser (R-HF-037)', () => {
  it('huggingface-upload-chosen', async () => {
    await expectState('huggingface-upload-chosen', () => open(false));
  });
  it('huggingface-upload-hashing', async () => {
    await expectState('huggingface-upload-hashing', () => open(true));
  });
});
