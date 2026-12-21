import { describe, it } from 'vitest';
import { RepositoriesApi } from '../../api/repositories-api';
import { expectState, failNext, fieldRefusal, fill, openDialog, openInPage, serverFailure, stable, submit } from '../../testing/states';
import { CacheInvalidateData, CacheInvalidateDialog, RemoteCacheInvalidation } from './remote-cache';

/**
 * The question of **Invalidate cache** in a browser (R-UI-011, Q-UI-2098, R-UI-173, R-UI-175), opened as RemoteCacheInvalidation of
 * remote-cache.ts opens it (36rem), with a long repository reference: as it opens, with **Advanced** open, a refused prefix at its
 * field, and a failure of the server.
 */
const REF = 'platform-engineering/npmjs-remote-eu-central-1-kubernetes-infrastructure';
const open = (virtual = false) =>
  openDialog(CacheInvalidateDialog, { data: { ref: REF, virtual } satisfies CacheInvalidateData, width: '36rem' });

async function advanced(panel: HTMLElement): Promise<void> {
  // By its place, not its English name: the German pass measures these states too.
  panel.querySelector<HTMLButtonElement>('quader-disclosure button[aria-expanded]')!.click();
  await stable();
}

describe('the question of Invalidate cache in a browser (R-UI-011)', () => {
  it('as it opens', async () => {
    await expectState('cache-invalidate', () => open());
  });

  it('with Advanced open on a remote: the path prefix and what is invalidated', async () => {
    await expectState('cache-invalidate-advanced', async () => {
      const { panel } = await open();
      await advanced(panel);
    });
  });

  it('with Advanced open on a virtual repository: the path prefix alone', async () => {
    await expectState('cache-invalidate-virtual', async () => {
      const { panel } = await open(true);
      await advanced(panel);
    });
  });

  it('a refused prefix: the sentence under the field', async () => {
    await expectState('cache-invalidate-invalid', async () => {
      const { panel, get } = await open();
      await advanced(panel);
      await fill(panel, 'Path prefix', '@platform-engineering/../kubernetes-infrastructure-operators');
      failNext(get(RepositoriesApi), 'invalidateCache', fieldRefusal({ '/path': { code: 'invalid_value', reason: 'path', detail: 'The path may not contain a segment "..".' } }));
      await submit(panel);
    });
  });

  it('a failure of the server: the error notice with its request ID', async () => {
    await expectState('cache-invalidate-failed', async () => {
      const { panel, get } = await open();
      failNext(get(RepositoriesApi), 'invalidateCache', serverFailure());
      await submit(panel);
    });
  });
});

/**
 * The section **Cache** of a remote whose format can pass artifacts through (R-REPO-044, Q-UI-2114), open, as the settings page shows it:
 * a copy kept and the box cleared with its unsaved note, a remote that keeps none, and the box a mirror holds with its reason.
 */
describe('the section Cache with Keep a copy in a browser (R-REPO-044)', () => {
  const section = async (inputs: Record<string, unknown>) => {
    const fixture = await openInPage(RemoteCacheInvalidation, { project: 'platform-engineering', repository: 'release-downloads-eu-central-1', canChange: true, ...inputs });
    (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('quader-disclosure button[aria-expanded]')!.click();
    await stable(fixture);
    return fixture;
  };

  it('a copy kept, the box cleared: Save changes and Discard changes', async () => {
    await expectState('cache-store-cleared', async () => {
      const fixture = await section({ storeArtifacts: true });
      (fixture.nativeElement as HTMLElement).querySelector<HTMLInputElement>('[data-testid="cache-store"] .check-row input')!.click();
      await stable(fixture);
    });
  });

  it('a remote that keeps no copy', async () => {
    await expectState('cache-store-off', () => section({ storeArtifacts: false }));
  });

  it('a mirror holds the box', async () => {
    await expectState('cache-store-fixed', () => section({ storeArtifacts: true, fixedBy: 'A mirror keeps every artifact it discovers.' }));
  });
});
