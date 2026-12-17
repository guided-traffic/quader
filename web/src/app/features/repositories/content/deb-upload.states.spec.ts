import { describe, it } from 'vitest';
import { DebApi, DebCoordinate, DebPublished } from '../../../api/deb-api';
import { ApiError } from '../../../api/problem';
import { FakeDebApi } from '../../../api/testing/fakes-deb';
import { IndexStateApi } from '../../../api/index-state-api';
import { FakeIndexStateApi } from '../../../api/testing/fakes-index-state';
import { TransferOptions } from '../../../api/upload-transfer';
import { Get, REQUEST_ID, click, expectState, openDialog, stable } from '../../../testing/states';
import { DebUploadData, DebUploadDialog } from './deb-upload-dialog';

/**
 * Upload package of a Debian repository in a browser (R-DEB-006, R-UI-216, Q-DEB-152), opened as the repository's page opens it (40 rem,
 * at most 95 % of the window): as it opens, a package chosen, its bytes on their way, the stored package, and the refusals of the route.
 * Long names, as a team's repositories and packages have them. `UI_STATES_PICTURES=1` adds the dark scheme.
 */
const REPOSITORY = 'platform-engineering/debian-internal-packages-for-bookworm-and-trixie';
const PACKAGE = 'platform-engineering-kubernetes-node-bootstrap';
const VERSION = '2:18.6.0~rc12-1+deb13u4';
const FILE = `${PACKAGE}_18.6.0~rc12-1+deb13u4_amd64.deb`;
const UPLOAD_PATH = ['', 'api', 'deb', 'platform-engineering', 'debian-internal-packages-for-bookworm-and-trixie', 'upload', FILE].join('/');

const refusal = (status: number, code: string, detail: string): ApiError =>
  new ApiError(status, { code, status, detail, requestId: REQUEST_ID }, REQUEST_ID, null, {
    // The upload route, as the server's publishPath names it with the file appended (the screens build no protocol address, R-ARCH-007).
    call: { method: 'PUT', path: UPLOAD_PATH },
  });

const stored: DebPublished = {
  path: `pool/p/${PACKAGE}/${FILE}`,
  package: PACKAGE,
  version: VERSION,
  architecture: 'amd64',
  sha256: '5f1c'.padEnd(64, '0'),
  coordinates: [
    { distribution: 'bookworm-platform-backports', component: 'main' },
    { distribution: 'trixie-platform', component: 'main' },
    { distribution: 'trixie-platform', component: 'non-free-firmware' },
  ],
  index: [{ distribution: 'trixie-platform', changeSeq: 43, publishedSeq: 42 }],
};

/** The repository's suites: several, with long names and three components. */
function suites(api: FakeIndexStateApi): void {
  const suite = (unit: string, publishedAt: string, components: string[]) =>
    ({ unit, publishedAt, changeSeq: 4, publishedSeq: 4, generation: 4, state: 'current', deb: { components } }) as const;
  api.index = {
    units: [
      suite('bookworm-platform-backports', '2026-12-01T08:00:00Z', ['main']),
      suite('trixie-platform', '2026-12-09T08:00:00Z', ['contrib', 'main', 'non-free-firmware']),
    ],
  };
}

/** Opens the dialog, the fake's upload set by `answer`, the file chosen when `file` is set, and Upload pressed with `upload`. */
async function open(
  answer: (api: FakeDebApi) => void = () => undefined,
  options: { readonly file?: boolean; readonly upload?: boolean } = {},
): Promise<void> {
  const data: DebUploadData = { repository: REPOSITORY };
  const { panel } = await openDialog(DebUploadDialog, {
    data,
    width: '40rem',
    maxWidth: '95vw',
    setup: (get: Get) => {
      const api = get(DebApi) as FakeDebApi;
      suites(get(IndexStateApi) as FakeIndexStateApi);
      answer(api);
    },
  });
  await stable();
  if (options.file) {
    const input = panel.querySelector<HTMLInputElement>('input[type="file"]')!;
    const dt = new DataTransfer();
    dt.items.add(new File([new Uint8Array(184 * 1024)], FILE));
    input.files = dt.files;
    input.dispatchEvent(new Event('change'));
    await stable();
  }
  if (options.upload) await click(panel, 'Upload');
}

/** An upload whose bytes are `share` of the way, never answered. */
const pending =
  (share: number) =>
  (api: FakeDebApi): void => {
    api.publish = (_ref: string, file: File, _at: DebCoordinate, o: TransferOptions = {}): Promise<DebPublished> => {
      o.onProgress?.(Math.round(file.size * share), file.size);
      return new Promise(() => undefined);
    };
  };

const states: Readonly<Record<string, readonly [(api: FakeDebApi) => void, { readonly file?: boolean; readonly upload?: boolean }]>> = {
  'deb-upload-empty': [() => undefined, {}],
  'deb-upload-chosen': [() => undefined, { file: true }],
  'deb-upload-sending': [pending(0.4), { file: true, upload: true }],
  'deb-upload-completed': [(api) => void (api.published = stored), { file: true, upload: true }],
  'deb-upload-refused-exists': [
    (api) => void (api.published = refusal(409, 'deb_version_exists', `${PACKAGE} ${VERSION} amd64 is stored with other bytes; delete the file first.`)),
    { file: true, upload: true },
  ],
  'deb-upload-refused-control': [
    (api) => void (api.published = refusal(422, 'deb_invalid_control', 'The control file has no field Maintainer; Package, Version, Architecture, Maintainer and Description are required.')),
    { file: true, upload: true },
  ],
};

describe('Upload package of a Debian repository in a browser (R-DEB-006, R-UI-216)', () => {
  for (const [name, [answer, options]] of Object.entries(states)) {
    it(name, async () => {
      await expectState(name, () => open(answer, options));
    });
  }
});
