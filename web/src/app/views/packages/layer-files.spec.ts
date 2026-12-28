import { vi } from 'vitest';
import type { PackageFileEntry, PackageVersionLayerFiles } from '../../api/packages-api';
import { PackagesApi } from '../../api/packages-api';
import { ApiError } from '../../api/problem';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { LIVE_IDLE_MS } from '../../core/live-refresh';
import { buttonByText, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { LAYER_FILES_PAGE, LayerFiles, listsFiles } from './layer-files';

const digest = `sha256:${'ab'.repeat(32)}`;
const file = (path: string, size = 1): PackageFileEntry => ({ path, kind: 'file', size });
const listed = (items: PackageFileEntry[], complete = true): PackageVersionLayerFiles => ({ state: 'listed', items, complete, nextCursor: null });

describe('The files in a layer (R-OCI-041)', () => {
  const open = async (answer: PackageVersionLayerFiles | ApiError) => {
    const r = await renderScreen(LayerFiles, {
      inputs: { packageId: 'pkg_kit', version: '1.0', digest, name: 'src' },
      setup: (get) => {
        const fake = get(PackagesApi) as FakePackagesApi;
        if (answer instanceof ApiError) fake.layerFilesFailure = answer;
        else fake.layerFilesFixtures.set(digest, answer);
      },
    });
    return { ...r, fake: r.get(PackagesApi) as FakePackagesApi };
  };
  const rows = (root: HTMLElement) => [...root.querySelectorAll('tbody tr')].map((tr) => text(tr));
  const notes = (root: HTMLElement) => [...root.querySelectorAll('.note')].map((n) => text(n));

  it('R-OCI-041 the files are offered for an uncompressed tar alone', () => {
    const types = ['application/vnd.oci.image.layer.v1.tar', 'application/vnd.docker.image.rootfs.diff.tar', 'application/vnd.cncf.model.weight.v1.TAR'];
    expect(types.map(listsFiles)).toEqual([true, true, true]);
    expect([...types.map((t) => `${t}+gzip`), 'application/vnd.docker.image.rootfs.diff.tar.gzip', 'application/vnd.docker.ai.gguf.v3', ''].filter(listsFiles)).toEqual([]);
  });

  it('R-OCI-041 the list names each file with its size and a link with its target, under the layer, which no digest names', async () => {
    const { root } = await open(listed([file('src/train.py', 2048), { path: 'src/latest.py', kind: 'link', target: 'train.py' }]));
    expect(text(root.querySelector('h3')!)).toBe('Files in src');
    expect(document.activeElement).toBe(root.querySelector('h3'));
    expect(rows(root)).toEqual([expect.stringMatching(/^src\/train\.py ?2\.0 KiB$/), expect.stringContaining('link to train.py')]);
    expect(notes(root)).toEqual(['2 files']);
    expect(text(root)).not.toContain('sha256:');
    await expectAccessible(root);
  });

  it('R-OCI-041 a long list comes a page at a time and says that more follow', async () => {
    const r = await open(listed(Array.from({ length: LAYER_FILES_PAGE + 1 }, (_, i) => file(`data/${i}`))));
    expect(rows(r.root)).toHaveLength(LAYER_FILES_PAGE);
    expect(notes(r.root)).toEqual([`The first ${LAYER_FILES_PAGE} files`]);
    buttonByText(r.root, 'Show more').click();
    await settle(r.fixture);
    expect(rows(r.root)).toHaveLength(LAYER_FILES_PAGE + 1);
    expect(notes(r.root)).toEqual([`${LAYER_FILES_PAGE + 1} files`]);
    expect(r.root.querySelector('.more')).toBeNull();
    expect(r.fake.layerFilesCalls).toHaveLength(2);
  });

  it('R-OCI-041 a layer without a list says why in one sentence, a list that breaks off keeps its files', async () => {
    const of = async (a: PackageVersionLayerFiles | ApiError) => (await open(a)).root;
    expect(notes(await of({ state: 'not_a_tar', items: [], complete: true, nextCursor: null }))).toEqual([expect.stringContaining('not an uncompressed tar')]);
    expect(notes(await of(listed([])))).toEqual(['This layer holds no files.']);
    const missing = await of(new ApiError(404, null, null));
    expect(notes(missing)).toEqual([expect.stringContaining('not stored in a repository you may read')]);
    expect(missing.querySelector('quader-error-notice')).toBeNull();
    expect((await of(new ApiError(503, null, null))).querySelector('quader-error-notice')).not.toBeNull();
    const broken = await of(listed([file('a')], false));
    expect(rows(broken)).toHaveLength(1);
    expect(text(broken.querySelector('[data-testid="layer-files-broken"]')!)).toContain('The list ends here');
  });

  it('R-OCI-041 R-UI-213 a held layer says what a refused download says, and its files appear in place once it is served', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const r = await open({ state: 'held', code: 'malware_check_pending', items: [], complete: true, nextCursor: null });
      expect(notes(r.root)).toHaveLength(1);
      expect(notes(r.root)[0]).not.toBe('This layer holds no files.');
      r.fake.layerFilesFixtures.set(digest, listed([file('a')]));
      vi.advanceTimersByTime(LIVE_IDLE_MS);
      await settle(r.fixture);
      expect(rows(r.root)).toHaveLength(1);
    } finally {
      vi.useRealTimers();
    }
  });
});
