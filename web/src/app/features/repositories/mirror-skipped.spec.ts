import { vi } from 'vitest';
import { ApiError } from '../../api/problem';
import { MirrorSkippedVersion, RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi, sampleMirrorStatus } from '../../api/testing/fakes-catalog';
import { button, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { MIRROR_SKIPPED_PAGE, MirrorSkipped } from './mirror-skipped';
import { MirrorStatusPanel } from './mirror-status';

// R-REPO-056, Q-REPO-69110: the versions a mirror left out say why. Unit tier, milliseconds: the fake API answers a few rows.

const REF = 'web/images-remote';
const commit = '076e1794aa2de8bde4445d532c7910cebb94ab6a';

const skipped = (name: string, version: string, reason: MirrorSkippedVersion['reason'] = 'docker_schema1'): MirrorSkippedVersion => ({
  name,
  version,
  reason,
  detail: `the format's sentence on ${version}`,
  at: '2026-12-28T09:14:03Z',
});

async function render(items: readonly MirrorSkippedVersion[], setup: (fake: FakeRepositoriesApi) => void = () => undefined) {
  const r = await renderScreen(MirrorSkipped, {
    inputs: { key: REF },
    setup: (get) => {
      const fake = get(RepositoriesApi) as FakeRepositoriesApi;
      fake.mirrorSkippedItems = [...items];
      setup(fake);
    },
  });
  return { r, fake: r.get(RepositoriesApi) as FakeRepositoriesApi };
}

const rows = (root: HTMLElement): HTMLElement[] => [...root.querySelectorAll<HTMLElement>('tbody tr')];

describe('The versions a mirror left out', () => {
  it('R-REPO-056 each version stands with its package and why in the words of the screen, the format’s sentence folded', async () => {
    const { r } = await render([
      skipped('library/golang', '1.10-windows', 'foreign_layer'),
      skipped('library/postgres', '8.4'),
      skipped('tools/notes', 'nightly', 'not_accepted'),
    ]);
    const shown = rows(r.root);
    expect(shown.map((x) => [text(x.querySelector('th')!), text(x.querySelector('td')!)])).toEqual([
      ['library/golang', '1.10-windows'],
      ['library/postgres', '8.4'],
      ['tools/notes', 'nightly'],
    ]);
    expect(text(shown[0]!)).toContain('A layer of the image lies outside the registry');
    expect(text(shown[1]!)).toContain('old manifest format (schema 1)');
    expect(text(shown[2]!)).toContain('not one that Quader accepts');
    expect(button(shown[1]!, /Technical details/).getAttribute('aria-expanded')).toBe('false');
    await expectAccessible(r.root);
  });

  it('R-UI-283 a tag that is a commit’s hash is named Commit tag, the hash behind its button', async () => {
    const { r } = await render([skipped('tools/notes', commit)]);
    const cell = rows(r.root)[0]!.querySelector('td')!;
    expect(text(cell)).toContain('Commit tag');
    expect(text(cell)).not.toContain(commit);
    expect(cell.querySelector('button')?.getAttribute('aria-label')).toBe('Commit tags of tools/notes');
  });

  it('R-REPO-056 a page is read on with Load more; a failed read says so', async () => {
    const many = Array.from({ length: MIRROR_SKIPPED_PAGE + 1 }, (_, i) => skipped('library/old', `1.${i}`));
    const { r, fake } = await render(many);
    expect(rows(r.root)).toHaveLength(MIRROR_SKIPPED_PAGE);
    button(r.root, 'Load more').click();
    await settle(r.fixture);
    expect(rows(r.root)).toHaveLength(MIRROR_SKIPPED_PAGE + 1);
    expect(fake.mirrorSkippedCalls).toEqual([
      { key: REF, cursor: null, limit: MIRROR_SKIPPED_PAGE },
      { key: REF, cursor: String(MIRROR_SKIPPED_PAGE), limit: MIRROR_SKIPPED_PAGE },
    ]);
    const failed = await render([], (f) => (f.mirrorSkippedError = new ApiError(500, null, null)));
    expect(failed.r.root.querySelector('quader-error-notice')).not.toBeNull();
  });

  it('R-REPO-056 the status counts them with Show them, which leads to the list; a mirror that left none out shows neither', async () => {
    const open = (versionsSkipped: number) =>
      renderScreen(MirrorStatusPanel, {
        inputs: { key: REF },
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          fake.repositories = [{ ...fake.repositories[0]!, project: 'web', key: 'images-remote' }];
          fake.mirrorStatuses = [sampleMirrorStatus({ versionsSkipped })];
          fake.mirrorSkippedItems = [skipped('library/postgres', '8.4')];
        },
      });
    const some = await open(1);
    const fact = some.root.querySelector<HTMLElement>('[data-testid="mirror-skipped-count"]')!;
    expect(text(fact)).toContain('1');
    const heading = some.root.querySelector<HTMLElement>('#mirror-skipped-heading')!;
    heading.scrollIntoView = vi.fn();
    button(fact, 'Show them').click();
    expect(heading.scrollIntoView).toHaveBeenCalled();
    expect(document.activeElement).toBe(heading);
    expect(rows(some.root)).toHaveLength(1);
    const none = await open(0);
    expect(none.root.querySelector('quader-mirror-skipped')).toBeNull();
    expect(none.root.querySelector('[data-testid="mirror-skipped-count"]')).toBeNull();
  });
});
