import { vi } from 'vitest';
import { FileLinksApi } from '../../api/file-links-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { FakeFileLinksApi, LINK_ADDRESS, fileLink } from '../../api/testing/fakes-file-links';
import { LIVE_SLOW_MS } from '../../core/live-refresh';
import { button, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { RepositoryDetail } from '../repositories/repository-detail';

// The section Shared links on a repository's page (api-and-ui.md R-UI-278, Q-UI-104530) over a fake of the links' API: when it stands
// there and what it asks, its rows, its pages and its acts. The page in jsdom, a second for all.

const links = () => [
  fileLink('l1', 'qdr_lnk_Own1', 'active', true, 'user:priya'),
  fileLink('l2', 'qdr_lnk_Oth2', 'active', false, 'user:ada', { path: 'readme.txt', name: 'readme.txt' }),
  fileLink('l3', 'qdr_lnk_Old3', 'fileDeleted', false, 'user:noor', { path: 'tools/gone.msi', name: 'gone.msi', revokedAt: '2026-12-02T10:00:00Z' }),
];

interface Setup {
  readonly key?: string;
  readonly deploy?: boolean;
  readonly consumer?: boolean;
  readonly prepare?: (api: FakeFileLinksApi, repositories: FakeRepositoriesApi) => void;
}

async function open({ key = 'generic-local', deploy = true, consumer = false, prepare }: Setup = {}) {
  const r = await renderScreen(RepositoryDetail, {
    inputs: { project: 'web', key },
    setup: (get) => {
      const api = get(FileLinksApi) as FakeFileLinksApi;
      const repositories = get(RepositoriesApi) as FakeRepositoriesApi;
      api.links = links();
      repositories.consumerOnly = consumer;
      (get(SessionApi) as FakeSessionApi).allow = (c) => (c.action === 'deploy' ? deploy : !consumer);
      prepare?.(api, repositories);
    },
  });
  const api = r.get(FileLinksApi) as FakeFileLinksApi;
  const section = () => r.root.querySelector<HTMLElement>('quader-repository-links');
  const toggle = async () => {
    section()!.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(r.fixture);
  };
  const rows = () => [...section()!.querySelectorAll<HTMLElement>('.link-row')];
  return { ...r, api, section, toggle, rows };
}

const ONE = { path: null, cursor: null, limit: 1 };
const PAGE = { path: null, cursor: null, limit: 50 };

describe('Shared links of a repository (R-UI-278)', () => {
  it('R-UI-278 stands closed in both layouts of the page for who may deploy, and asks for one link until it is opened', async () => {
    for (const consumer of [false, true]) {
      const d = await open({ consumer });
      expect(d.section()!.querySelector('button[aria-expanded]')!.getAttribute('aria-expanded')).toBe('false');
      expect(d.api.reads).toEqual([ONE]);
      await d.toggle();
      expect(d.api.reads).toEqual([ONE, PAGE]);
      expect(d.rows()).toHaveLength(3);
    }
  });

  it('R-UI-278 is absent without a link, for a remote or a disabled repository, and for a reader, who asks nothing', async () => {
    const none = await open({ prepare: (api) => (api.links = []) });
    expect([none.section(), none.api.reads]).toEqual([null, [ONE]]);
    const silent: Setup[] = [
      { deploy: false },
      { deploy: false, consumer: true },
      { key: 'npm-remote' },
      { prepare: (_, r) => (r.repositories = r.repositories.map((x) => ({ ...x, disabled: true }))) },
    ];
    for (const s of silent) {
      const d = await open(s);
      expect([d.section(), d.api.reads], JSON.stringify(s)).toEqual([null, []]);
    }
  });

  it("R-UI-278 names each link's file and folder and leads to the file's page, but not to a deleted file's", async () => {
    const d = await open();
    await d.toggle();
    expect(d.rows().map((r) => text(r.querySelector('[data-testid="link-file"]')!))).toEqual(['installer-2.4.1.msi tools', 'readme.txt', 'gone.msi tools']);
    expect(d.rows().map((r) => r.querySelector('[data-testid="link-file"] a')?.getAttribute('href') ?? null)).toEqual([
      '/projects/web/repositories/generic-local/files/tools/installer-2.4.1.msi',
      '/projects/web/repositories/generic-local/files/readme.txt',
      null,
    ]);
    await expectAccessible(d.section()!);
  });

  it('R-UI-278 reads on over an empty page with a cursor, for the section and for its list', async () => {
    const d = await open({
      prepare: (api) => {
        api.links = Array.from({ length: 60 }, (_, i) => fileLink(`m${i}`, `qdr_lnk_M${i}`, 'revoked', false, 'user:ada'));
        for (let i = 0; i < 55; i++) api.kept.add(`m${i}`);
        // The page asks for one link: one that the caller may manage lies behind two others.
        api.links = [api.links[0]!, api.links[1]!, api.links[59]!, ...api.links.slice(2, 59)];
      },
    });
    expect(d.section()).not.toBeNull();
    await d.toggle();
    expect(d.rows()).toHaveLength(5);
    expect(d.section()!.querySelector('[data-testid="repo-links-more"]')).toBeNull();
  });

  it('R-UI-278 shows a page of the links, and the next with Load more', async () => {
    const d = await open({
      prepare: (api) => (api.links = Array.from({ length: 72 }, (_, i) => fileLink(`m${i}`, `qdr_lnk_M${i}`, 'active', false, 'user:ada'))),
    });
    await d.toggle();
    expect(d.rows()).toHaveLength(50);
    button(d.section()!, 'Load more').click();
    await settle(d.fixture);
    expect(d.rows()).toHaveLength(72);
    expect(d.section()!.querySelector('[data-testid="repo-links-more"]')).toBeNull();
  });

  it("R-UI-278 shows the caller's own link again at its row, and Revoke asks, ends the link and reads the list again", async () => {
    const d = await open();
    await d.toggle();
    button(d.rows()[0]!, 'Show link').click();
    await settle(d.fixture);
    const shown = d.rows()[0]!.querySelector('[data-testid="link-shown"]')!;
    expect(shown.querySelector('input')?.value ?? text(shown)).toContain(LINK_ADDRESS);

    d.rows()[0]!.querySelector<HTMLButtonElement>('[aria-label="More actions for the link qdr_lnk_Own1…"]')!.click();
    await settle(d.fixture);
    const body = d.root.ownerDocument.body;
    button(body.querySelector('.menu')!, 'Revoke').click();
    await settle(d.fixture);
    const dialog = body.querySelector<HTMLElement>('[role="dialog"]')!;
    expect(text(dialog)).toContain('can no longer download installer-2.4.1.msi');
    expect(d.api.revokes).toEqual([]);
    button(dialog, 'Revoke link').click();
    await settle(d.fixture);
    expect(d.api.revokes).toEqual(['l1']);
    expect(text(d.rows()[0]!.querySelector('.badge')!)).toBe('Revoked');
    expect(d.section()!.querySelector('[data-testid="link-shown"]')).toBeNull();
  });

  it('R-UI-213 reads the links again every 30 seconds while the section is open, and nothing once it is closed', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const d = await open();
      await d.toggle();
      d.api.links = d.api.links.map((l) => ({ ...l, downloads: 9 }));
      vi.advanceTimersByTime(LIVE_SLOW_MS);
      await settle(d.fixture);
      expect(text(d.rows()[0]!)).toContain('9 downloads');
      await d.toggle();
      const reads = d.api.reads.length;
      vi.advanceTimersByTime(3 * LIVE_SLOW_MS);
      await settle(d.fixture);
      expect(d.api.reads).toHaveLength(reads);
    } finally {
      vi.useRealTimers();
    }
  });
});
