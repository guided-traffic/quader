import { Component, input, signal } from '@angular/core';
import { describe, expect, it } from 'vitest';
import { openInPage, quiet, stable } from '../../testing/states';
import { DataTable, TableColumn } from './data-table';

/** Three rows, each with its details in a row below it that a button opens, in a room their columns do not fit: the list stands as cards. */
@Component({
  selector: 'quader-cards-with-details',
  imports: [DataTable],
  template: `
    <div [style.inline-size.px]="room()">
      <quader-data-table caption="Deletions" [columns]="columns" [group]="group()">
        @for (r of rows(); track r) {
          <tr>
            <th scope="row"><button type="button" [attr.aria-expanded]="open() === r" (click)="open.set(open() === r ? '' : r)">{{ r }}</button></th>
            <td>{{ note() }}</td>
          </tr>
          <tr class="expansion">
            <td colspan="2">
              <div class="collapse-region" [class.open]="open() === r"><div><p>The files of {{ r }}</p></div></div>
            </td>
          </tr>
        }
      </quader-data-table>
    </div>
  `,
})
class CardsWithDetails {
  readonly group = input('');
  readonly columns: readonly TableColumn[] = [
    { id: 'name', label: 'Name', width: '20rem' },
    { id: 'note', label: 'Note', width: '20rem' },
  ];
  readonly rows = signal<readonly string[]>(['alpha', 'beta', 'gamma']);
  readonly note = signal('kept');
  readonly open = signal('');
  readonly room = signal(400);
}

async function opened(group: string) {
  const fixture = await openInPage(CardsWithDetails, { group });
  await quiet();
  const host = fixture.nativeElement as HTMLElement;
  const list = host.querySelector<HTMLElement>('quader-data-table')!;
  const rows = () => Array.from(list.querySelectorAll<HTMLElement>('tbody > tr:not(.expansion)')).slice(0, 3);
  return {
    fixture,
    screen: fixture.componentInstance,
    list,
    /** Where the first three rows stand below the list's top. */
    tops: () => rows().map((r) => Math.round(r.getBoundingClientRect().top - list.getBoundingClientRect().top)),
    /** The details whose place among the cards a transition holds. */
    held: () => list.getAnimations({ subtree: true }).filter((a) => a instanceof CSSTransition && a.transitionProperty === 'display').length,
    region: () => list.querySelector<HTMLElement>('.collapse-region')!,
    toggle: () => list.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click(),
  };
}

/**
 * The details of a list's rows while the list stands as cards (R-UI-174, Q-UI-2545), measured in the states' browser with the app's
 * stylesheet and its 200 ms of motion, since no DOM without a layout has a transition: well under a second a case, no stack.
 */
describe('the closed details of a list as cards (R-UI-174)', () => {
  it.each([
    ['alone', ''],
    ['in a group', 'states'],
  ])('R-UI-174 a list %s measures itself without giving its closed details a place: nothing moves after a change', async (_, group) => {
    const { fixture, screen, list, tops, held } = await opened(group);
    expect(list.classList.contains('stacked')).toBe(true);
    const changes: readonly [string, () => void][] = [
      ['a text', () => screen.note.set('kept too')],
      ['the rows', () => screen.rows.update((r) => [...r, 'delta'])],
      ['the width', () => screen.room.set(380)],
      ['from cards to a table', () => screen.room.set(1000)],
      ['from a table to cards', () => screen.room.set(400)],
    ];
    for (const [what, change] of changes) {
      change();
      await stable(fixture);
      // A change of the width is measured some frames later; six are well inside the 200 ms a transition would run.
      for (let i = 0; i < 6; i++) await new Promise((r) => requestAnimationFrame(r));
      expect(held(), `${what}: details held among the cards`).toBe(0);
      const at = tops();
      await quiet();
      expect(tops(), `${what}: the rows moved after the change`).toEqual(at);
    }
  });

  it('R-UI-174 a row opened and closed by hand folds with its motion, also when the list measures itself meanwhile', async () => {
    const { fixture, screen, held, region, toggle } = await opened('');
    toggle();
    screen.note.set('read');
    await stable(fixture);
    expect(region().getAnimations().length, 'the opening region has no motion').toBeGreaterThan(0);
    await quiet();
    const height = region().getBoundingClientRect().height;
    expect(height).toBeGreaterThan(0);
    toggle();
    screen.note.set('read again');
    await stable(fixture);
    expect(held(), 'the closing details keep their place until they are closed, and only they').toBe(1);
    expect(region().getAnimations().length, 'the closing region has no motion').toBeGreaterThan(0);
    await quiet();
    expect(held()).toBe(0);
    expect(region().getBoundingClientRect().height).toBe(0);
  });
});
