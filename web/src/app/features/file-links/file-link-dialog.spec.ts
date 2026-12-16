import { Injectable } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { FileLink, FileLinksApi, RevealedFileLink } from '../../api/file-links-api';
import { problem } from '../../api/testing/access-fakes';
import { provideFakeApis } from '../../api/testing/fakes';
import { DIALOG_DATA, DialogRef } from '../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../testing/screen';
import { FileLinkDialog, FileLinkDialogData } from './file-link-dialog';

// Share by link (api-and-ui.md R-UI-278) over a fake of the links' API: the rows of the caller's and another's links, a paused one with
// its sentence (Q-UI-1865), and the reveal of the caller's own link (Q-UI-1866), also of one that ended meanwhile (api-and-ui.md
// Q-API-577). The component in jsdom, well under a second.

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
  readonly links = [
    link('l1', 'qdr_lnk_Own1', 'active', true, 'user:priya'),
    link('l2', 'qdr_lnk_Oth2', 'active', false, 'user:ada'),
    link('l3', 'qdr_lnk_Gon3', 'creatorWithoutAccess', false, 'user:noor'),
  ];
  override async list(): Promise<readonly FileLink[]> {
    return this.links;
  }
  override async create(): Promise<RevealedFileLink> {
    throw new Error('not in this test');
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

async function open() {
  TestBed.resetTestingModule();
  const api = new FakeLinks();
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
      'The person who created it can no longer publish here. It opens again when they can.',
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
});
