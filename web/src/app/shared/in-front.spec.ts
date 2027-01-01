import { LOCALE_ID } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { settle, text } from '../testing/screen';
import { InFront, UploadsInFront, UploadsInFrontNotice, inFrontText, parseInFront } from './in-front';

// What a person is told when a package they uploaded or copied stands in front of a remote repository's (R-REPO-048, Q-REPO-219780): the
// header as the server writes it (internal/repository/in_front.go has the same values), the sentence for each form, and the notice.

const pair = { virtual: 'web/all', remote: 'web/remote' };
const UNDO_CLAIMED = " To undo it, delete the version and remove the claim of its name in the repository's settings, under Names.";
const UNDO = ' To undo it, delete the version.';

const cases: readonly [string, InFront, string, string][] = [
  [
    'a claimed name',
    { repository: 'web/local', claimed: true, pairs: [pair], more: false },
    'repository="web/local", claimed, in=("web/all";remote="web/remote")',
    `With this version the package comes from web/local in web/all, no longer from web/remote.${UNDO_CLAIMED}`,
  ],
  [
    'an unclaimed name in two virtual repositories',
    { repository: 'web/local', claimed: false, pairs: [pair, { virtual: 'web/more', remote: 'web/remote' }], more: false },
    'repository="web/local", in=("web/all";remote="web/remote" "web/more";remote="web/remote")',
    `With this version the package comes from web/local first in web/all and web/more, before web/remote.${UNDO}`,
  ],
  [
    'a remote repository the reader does not see',
    { repository: 'web/local', claimed: true, pairs: [pair, { virtual: 'web/more' }], more: false },
    'repository="web/local", claimed, in=("web/all";remote="web/remote" "web/more")',
    `With this version the package comes from web/local in web/all and web/more, no longer from a remote repository.${UNDO_CLAIMED}`,
  ],
  [
    'no virtual repository the reader sees',
    { repository: 'web/local', claimed: true, pairs: [], more: false },
    'repository="web/local", claimed, in=()',
    `With this version the package comes from web/local in virtual repositories you cannot open, no longer from a remote repository.${UNDO_CLAIMED}`,
  ],
  [
    'more than are named',
    { repository: 'web/local', claimed: false, pairs: [pair], more: true },
    'repository="web/local", in=("web/all";remote="web/remote"), more',
    `With this version the package comes from web/local first in web/all and more, before a remote repository.${UNDO}`,
  ],
];

describe('A package in front of a remote repository (R-REPO-048)', () => {
  for (const [name, f, header, sentence] of cases) {
    it(`R-REPO-048 ${name}: the header and its sentence`, () => {
      expect(parseInFront(header)).toEqual(f);
      expect(inFrontText(f, 'en')).toBe(sentence);
    });
  }

  it('R-REPO-048 a header of another shape says nothing', () => {
    for (const h of [null, '', 'web/all', 'repository="web/local"', 'repository="web/local", in=("web/all"), other']) expect(parseInFront(h)).toBeNull();
  });

  it('R-REPO-048 the notice of a dialog has a line for each package once, and a dialog opened later starts without', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: LOCALE_ID, useValue: 'en' }] });
    const uploads = TestBed.inject(UploadsInFront);
    const first = TestBed.createComponent(UploadsInFrontNotice);
    for (const h of [null, cases[0]![2], cases[0]![2], cases[1]![2]]) uploads.tell(h);
    await settle(first);
    const lines = (root: HTMLElement) => [...root.querySelectorAll('[data-testid="in-front"] .said')].map((e) => text(e));
    expect(lines(first.nativeElement)).toEqual([`${cases[0]![3]} Open Names`, cases[1]![3]]);
    const links = [...(first.nativeElement as HTMLElement).querySelectorAll('a')].map((a) => a.getAttribute('href'));
    expect(links).toEqual(['/projects/web/repositories/local/settings#names']);
    const later = TestBed.createComponent(UploadsInFrontNotice);
    await settle(later);
    expect(lines(later.nativeElement)).toEqual([]);
  });
});
