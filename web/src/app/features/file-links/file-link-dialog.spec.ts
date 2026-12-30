import { Injectable } from '@angular/core';
import { vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { FileLink, FileLinksApi, RevealedFileLink } from '../../api/file-links-api';
import { problem } from '../../api/testing/access-fakes';
import type { Page } from '../../api/pagination';
import { provideFakeApis } from '../../api/testing/fakes';
import { LIVE_SLOW_MS } from '../../core/live-refresh';
import { DIALOG_DATA, DialogRef } from '../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../testing/screen';
import { FileLinkDialog, FileLinkDialogData } from './file-link-dialog';

// Share by link (api-and-ui.md R-UI-278) over a fake of the links' API: the rows of the caller's and another's links, a paused one with
// its sentence (Q-UI-1865), and the reveal of the caller's own link (Q-UI-1866), also of one that ended meanwhile (api-and-ui.md
// Q-API-577); the pages of a file with more links than one, their number, and the read again of the pages shown. The component in jsdom,
// well under a second.

const URL_MAIN = 'https://quader.internal.example/files/-/qdr_lnk_7Hq2000000000000000000000000000000000000002Xb9Qa/installer-2.4.1.msi';
/** The link's path below a base URL, as the API's `address` carries it. */
const ADDRESS = new URL(URL_MAIN).pathname;

function link(id: string, hint: string, state: FileLink['state'], createdByCaller: boolean, createdBy: string): FileLink {
  return {
    id, path: 'tools/installer-2.4.1.msi', name: 'installer-2.4.1.msi', hint, state, createdAt: '2026-12-01T10:00:00Z', createdBy,
    createdByCaller, revokedAt: null, revokedBy: null, downloads: 3, lastUsedAt: null,
  };
}

/** The links' API of one file: the caller's live link, another publisher's, and one whose creator can no longer publish. */
@Injectable()
class FakeLinks extends FileLinksApi {
  readonly reveals: string[] = [];
  /** The IDs of links revoked since the list was read: their reveal answers 404. */
  readonly ended = new Set<string>();
  links = [
    link('l1', 'qdr_lnk_Own1', 'active', true, 'user:priya'),
    link('l2', 'qdr_lnk_Oth2', 'active', false, 'user:ada'),
    link('l3', 'qdr_lnk_Gon3', 'creatorWithoutAccess', false, 'user:noor'),
  ];
  /** Each read of the list: its cursor (the index of the page's first link) and its size. */
  readonly reads: { readonly cursor: string | null; readonly limit: number }[] = [];
  /** The failure the next read answers with. */
  fails: Error | null = null;
  override async list(_repository: string, _path: string, cursor: string | null, limit: number): Promise<Page<FileLink>> {
    this.reads.push({ cursor, limit });
    const failure = this.fails;
    this.fails = null;
    if (failure) throw failure;
    const from = Number(cursor ?? 0);
    const to = from + limit;
    return { items: this.links.slice(from, to), nextCursor: to < this.links.length ? String(to) : null, total: this.links.length };
  }
  override async create(): Promise<RevealedFileLink> {
    const made = link('new', 'qdr_lnk_New4', 'active', true, 'user:priya');
    this.links = [made, ...this.links];
    return { ...made, address: ADDRESS, url: URL_MAIN };
  }
  override async reveal(_repository: string, id: string): Promise<RevealedFileLink> {
    this.reveals.push(id);
    if (this.ended.has(id)) throw problem(404, 'not_found');
    const l = this.links.find((x) => x.id === id)!;
    return { ...l, address: ADDRESS, url: URL_MAIN };
  }
  override async revoke(): Promise<void> {
    throw new Error('not in this test');
  }
}

async function open(prepare: (api: FakeLinks) => void = () => undefined) {
  TestBed.resetTestingModule();
  const api = new FakeLinks();
  prepare(api);
  await TestBed.configureTestingModule({
    imports: [FileLinkDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      { provide: FileLinksApi, useValue: api },
      { provide: DIALOG_DATA, useValue: { repository: 'web/assets', path: 'tools/installer-2.4.1.msi' } satisfies FileLinkDialogData },
      { provide: DialogRef, useValue: { close: () => undefined } },
    ],
  }).compileComponents();
  const fixture = TestBed.createComponent(FileLinkDialog);
  await settle(fixture);
  return { fixture, api, root: fixture.nativeElement as HTMLElement };
}

const rows = (root: HTMLElement): HTMLElement[] => [...root.querySelectorAll<HTMLElement>('.link-row')];
const buttons = (row: HTMLElement): string[] => [...row.querySelectorAll('button')].map((b) => b.getAttribute('aria-label') ?? text(b));

describe('Share by link (R-UI-278)', () => {
  it("R-UI-278 offers Show link on the caller's own link only, revoke on every live one, and says why a link is paused", async () => {
    const d = await open();
    const [own, other, paused] = rows(d.root);
    expect(buttons(own!)).toEqual(['Show link', 'More actions for the link qdr_lnk_Own1…']);
    expect(buttons(other!)).toEqual(['More actions for the link qdr_lnk_Oth2…']);
    expect(buttons(paused!)).toEqual(['More actions for the link qdr_lnk_Gon3…']);
    expect(text(paused!.querySelector('.badge')!)).toBe('Paused');
    expect(text(paused!.querySelector('[data-testid="link-reason"]')!)).toBe(
      'The person who created it can no longer download or publish this file. It opens again when they can.',
    );
    expect(own!.querySelector('[data-testid="link-reason"]')).toBeNull();
    await expectAccessible(d.root);
  });

  it("R-UI-278 shows the caller's own link again through the reveal", async () => {
    const d = await open();
    [...rows(d.root)[0]!.querySelectorAll('button')].find((b) => text(b) === 'Show link')!.click();
    await settle(d.fixture);
    expect(d.api.reveals).toEqual(['l1']);
    const shown = d.root.querySelector('[data-testid="link-shown"]')!;
    expect(text(shown)).toContain('qdr_lnk_Own1');
    expect(shown.querySelector('input')?.value ?? text(shown)).toContain(ADDRESS);
  });

  it('R-UI-278 shows no link and the failure when the link ended before the reveal', async () => {
    const d = await open();
    d.api.ended.add('l1');
    [...rows(d.root)[0]!.querySelectorAll('button')].find((b) => text(b) === 'Show link')!.click();
    await settle(d.fixture);
    expect(d.api.reveals).toEqual(['l1']);
    expect(d.root.querySelector('[data-testid="link-shown"]')).toBeNull();
    expect(d.root.querySelector('quader-error-notice')).not.toBeNull();
  });

  /** 60 links in the API's order: two live ones, then the revoked. */
  const sixty = (api: FakeLinks): void => {
    api.links = Array.from({ length: 60 }, (_, i) => link(`m${i}`, `qdr_lnk_M${String(i).padStart(3, '0')}`, i < 2 ? 'active' : 'revoked', true, 'user:priya'));
  };
  const count = (root: HTMLElement): string => text(root.querySelector('[data-testid="links-count"]')!);
  const more = (root: HTMLElement): HTMLButtonElement | null => root.querySelector<HTMLButtonElement>('[data-testid="links-more"]');

  it('R-UI-278 shows a page of the links with their number, and the next page with Load more', async () => {
    const d = await open(sixty);
    expect(rows(d.root)).toHaveLength(50);
    expect(count(d.root)).toBe('Showing 50 of 60 links.');
    await expectAccessible(d.root);
    more(d.root)!.click();
    await settle(d.fixture);
    expect(d.api.reads).toEqual([{ cursor: null, limit: 50 }, { cursor: '50', limit: 50 }]);
    expect(rows(d.root).map((r) => text(r.querySelector('.hint')!))).toEqual(d.api.links.map((l) => `${l.hint}…`));
    expect(count(d.root)).toBe('60 links');
    expect(more(d.root)).toBeNull();
  });

  it('R-UI-278 says how many links a file has that fit a page, and nothing where it has none', async () => {
    expect(count((await open()).root)).toBe('3 links');
    expect(count((await open((api) => (api.links = api.links.slice(0, 1)))).root)).toBe('1 link');
    const none = await open((api) => (api.links = []));
    expect(none.root.querySelector('[data-testid="links-count"]')).toBeNull();
    expect(none.root.querySelector('[data-testid="links-none"]')).not.toBeNull();
  });

  it('R-UI-278 lists and counts a new link at once, the pages shown read again', async () => {
    const d = await open();
    d.root.querySelector<HTMLButtonElement>('[data-testid="link-create"]')!.click();
    await settle(d.fixture);
    expect(text(rows(d.root)[0]!)).toContain('qdr_lnk_New4');
    expect(count(d.root)).toBe('4 links');
  });

  it('R-UI-278 keeps the links shown when the next page fails, and reads it again with Retry', async () => {
    const d = await open(sixty);
    d.api.fails = problem(422, 'validation_failed');
    more(d.root)!.click();
    await settle(d.fixture);
    expect(rows(d.root)).toHaveLength(50);
    expect(d.root.querySelector('quader-error-notice')).not.toBeNull();
    d.fixture.debugElement.query((e) => e.name === 'quader-error-notice').triggerEventHandler('retry');
    await settle(d.fixture);
    expect(rows(d.root)).toHaveLength(60);
    expect(d.root.querySelector('quader-error-notice')).toBeNull();
  });

  it('R-UI-213 reads every page shown again in place, so a link revoked elsewhere changes and none is folded away', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const d = await open(sixty);
      more(d.root)!.click();
      await settle(d.fixture);
      d.api.links = d.api.links.map((l) => (l.id === 'm1' ? { ...l, state: 'revoked' } : l));
      vi.advanceTimersByTime(LIVE_SLOW_MS);
      await settle(d.fixture);
      expect(rows(d.root)).toHaveLength(60);
      expect(text(rows(d.root)[1]!.querySelector('.badge')!)).toBe('Revoked');
      expect(d.root.querySelector('quader-loading')).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });
});
