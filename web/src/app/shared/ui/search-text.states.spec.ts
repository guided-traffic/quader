import { Component, signal } from '@angular/core';
import { describe, it } from 'vitest';
import { expectState, openInPage, stable } from '../../testing/states';
import { ListHead } from './list-head';

/** The head of a list with its filters and its act beside the search, as most lists have it. */
@Component({
  selector: 'quader-search-text-cut',
  imports: [ListHead],
  template: `
    <quader-list-head searchLabel="Filter packages" [(search)]="search">
      <button headEnd class="btn btn-confirm" type="button">New package</button>
    </quader-list-head>
  `,
})
class SearchTextCut {
  readonly search = signal('');
}

/** The hint of a search text that was cut, in a list's head beside its filters and its act, at every width and in both languages. */
describe('the hint of a search text that was cut in a browser (R-API-011, R-UI-100)', () => {
  it('R-API-011 the hint of a cut text in the head of a list: a line of its own, inside the window', async () => {
    await expectState('search-text-cut', async () => {
      const fixture = await openInPage(SearchTextCut);
      const field = (fixture.nativeElement as HTMLElement).querySelector<HTMLInputElement>('input')!;
      field.value = 'npm error code E404 '.repeat(20);
      field.dispatchEvent(new InputEvent('input', { bubbles: true }));
      field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      await stable(fixture);
      if (!document.querySelector('quader-search-text-hint .hint')) throw new Error('the hint did not show');
      // What a screen reader hears of it takes no room on the page.
      const said = document.querySelector('.cdk-live-announcer-element');
      if (!said || said.getBoundingClientRect().width > 1) throw new Error('the announcement is missing or shows on the page');
    });
  });
});
