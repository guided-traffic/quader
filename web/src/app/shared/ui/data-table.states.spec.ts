import { Component, input, signal } from '@angular/core';
import { describe, expect, it } from 'vitest';
import { openInPage, quiet, stable } from '../../testing/states';
import { DataTable, TableColumn } from './data-table';
import { Disclosure } from './disclosure';
import { IdList } from './id-list';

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

/** Two keys as cards: the row's name is a column with its help, a field another, and one column explains nothing. */
@Component({
  selector: 'quader-cards-with-help',
  imports: [DataTable],
  template: `
    <div style="inline-size: 358px">
      <quader-data-table caption="Signing keys" [columns]="columns">
        @for (r of rows; track r) {
          <tr>
            <th scope="row">{{ r }}</th>
            <td>Primary</td>
            <td>Generated</td>
          </tr>
        }
      </quader-data-table>
    </div>
  `,
})
class CardsWithHelp {
  readonly columns: readonly TableColumn[] = [
    { id: 'created', label: 'Key created', width: '14rem', help: 'Quader dates a key it generates one hour before it makes it.' },
    { id: 'state', label: 'State', width: '14rem', help: 'Primary signs, Next waits.' },
    { id: 'origin', label: 'Origin', width: '14rem' },
  ];
  readonly rows = ['22.12.2026 02:00', '19.12.2026 02:00'];
}

describe('the help of a column while the list stands as cards (R-UI-300)', () => {
  it("R-UI-300 a column's help stands once above the cards, its name and its sign, also of the row's name; a column without help stays hidden", async () => {
    const fixture = await openInPage(CardsWithHelp);
    await quiet();
    const list = (fixture.nativeElement as HTMLElement).querySelector<HTMLElement>('quader-data-table')!;
    expect(list.classList.contains('stacked')).toBe(true);
    const shown = (th: HTMLElement): boolean => th.getBoundingClientRect().width > 1 && getComputedStyle(th).clipPath === 'none';
    const heads = Array.from(list.querySelectorAll<HTMLElement>('thead th'));
    expect(heads.map((th) => [th.textContent?.replace('info', '').trim(), shown(th)])).toEqual([
      ['Key created', true],
      ['State', true],
      ['Origin', false],
    ]);
    // One sign per column, none in the cards: a tab stop per column, not per row (Q-UI-2552).
    expect(list.querySelectorAll('thead button.help-sign')).toHaveLength(2);
    expect(list.querySelectorAll('tbody button.help-sign')).toHaveLength(0);
    // The row of names above the cards: the signs stand on the line of their names, above the first card.
    const sign = heads[0]!.querySelector('button.help-sign')!.getBoundingClientRect();
    const card = list.querySelector('tbody tr')!.getBoundingClientRect();
    expect(sign.bottom).toBeLessThanOrEqual(card.top);
  });
});

/** An endpoint with its surface, a list of identifiers in a cell of identifiers (`translate="no"`), in a room the list on one line does not fit. */
@Component({
  selector: 'quader-table-with-identifiers',
  imports: [DataTable, IdList],
  template: `
    <div style="inline-size: 300px">
      <quader-data-table caption="Endpoints" [columns]="columns">
        <tr>
          <th scope="row">default</th>
          <td translate="no"><quader-id-list [ids]="surface" /></td>
        </tr>
      </quader-data-table>
    </div>
  `,
})
class TableWithIdentifiers {
  readonly columns: readonly TableColumn[] = [{ id: 'name', label: 'Name' }, { id: 'surface', label: 'Surface' }];
  readonly surface = ['ui', 'api', 'ci_exchange', 'packages', 'files'];
}

describe('a list of identifiers in a table (R-UI-171, R-UI-174)', () => {
  it('R-UI-174 a list of identifiers asks for its widest item, not for its length: the table stands, and the list wraps between its items', async () => {
    const fixture = await openInPage(TableWithIdentifiers);
    await quiet();
    const list = (fixture.nativeElement as HTMLElement).querySelector<HTMLElement>('quader-data-table')!;
    expect(list.classList.contains('stacked')).toBe(false);
    const items = Array.from(list.querySelectorAll<HTMLElement>('.id-item'));
    expect(new Set(items.map((i) => Math.round(i.getBoundingClientRect().top))).size, 'the lines of the list').toBeGreaterThan(1);
    for (const i of items) expect(i.getClientRects().length, `${i.textContent} in two lines`).toBe(1);
  });
});

/** A list of three rows whose cards are wider than the usual, with a list of the usual cards in its last row, both without room for columns. */
@Component({
  selector: 'quader-cards-of-sentences',
  imports: [DataTable],
  template: `
    <div [style.inline-size.px]="room()">
      <quader-data-table class="outer" caption="Jobs" [columns]="columns" leastCard="28rem">
        @for (r of rows; track r) {
          <tr>
            <th scope="row">{{ r }}</th>
            <td>Repository catalog/ollama-replication: 1,204 added</td>
          </tr>
        }
        <tr class="expansion">
          <td colspan="2">
            <quader-data-table class="inner" caption="Attempts" [columns]="columns">
              @for (r of rows; track r) {
                <tr>
                  <th scope="row">{{ r }}</th>
                  <td>kept</td>
                </tr>
              }
            </quader-data-table>
          </td>
        </tr>
      </quader-data-table>
    </div>
  `,
})
class CardsOfSentences {
  readonly columns: readonly TableColumn[] = [
    { id: 'name', label: 'Kind', width: '32rem' },
    { id: 'result', label: 'Result', width: '32rem' },
  ];
  readonly rows = ['alpha', 'beta', 'gamma'];
  readonly room = signal(760);
}

/** Measured in the states' browser, where the stylesheet's grid has a layout: well under a second, no stack. */
describe('the least width of a card (R-UI-174)', () => {
  it('R-UI-174 a list that declares wider cards lays fewer beside each other, never wider than itself, and a list in one of its rows keeps the usual ones', async () => {
    const fixture = await openInPage(CardsOfSentences);
    await quiet();
    const host = fixture.nativeElement as HTMLElement;
    const cards = (): number[] => {
      expect(host.querySelector('.outer')!.classList.contains('stacked'), 'the list stands as cards').toBe(true);
      return getComputedStyle(host.querySelector('.outer tbody')!).gridTemplateColumns.split(' ').map(parseFloat);
    };
    const least = (list: string): string => getComputedStyle(host.querySelector(`.${list}`)!).getPropertyValue('--quader-card-least');
    expect([least('outer'), least('inner')]).toEqual(['28rem', '20rem']);
    expect(cards()).toHaveLength(1);
    fixture.componentInstance.room.set(1000);
    await stable(fixture);
    await quiet();
    expect(cards()).toHaveLength(2);
    fixture.componentInstance.room.set(358);
    await stable(fixture);
    await quiet();
    expect(cards()).toEqual([358]);
  });
});

/** A list that ends the component before a section, and one the section follows directly. */
@Component({
  selector: 'quader-list-before-a-section',
  imports: [DataTable, Disclosure],
  template: `
    <div [style.inline-size.px]="room()">
      <div class="around">
        <quader-data-table caption="Tokens" [columns]="columns" [hasMore]="more()">
          <tr><th scope="row">alpha</th><td>kept</td></tr>
        </quader-data-table>
        @if (note()) {
          <p>A note under the list.</p>
        }
      </div>
      <quader-disclosure class="after-component" heading="Advanced"><p>Text</p></quader-disclosure>
      <quader-data-table caption="Versions" [columns]="columns" [hasMore]="more()">
        <tr><th scope="row">alpha</th><td>kept</td></tr>
      </quader-data-table>
      <quader-disclosure class="after-list" heading="Advanced"><p>Text</p></quader-disclosure>
    </div>
  `,
})
class ListBeforeASection {
  readonly columns: readonly TableColumn[] = [
    { id: 'name', label: 'Name', width: '20rem' },
    { id: 'note', label: 'Note', width: '20rem' },
  ];
  readonly room = signal(900);
  readonly more = signal(false);
  readonly note = signal(false);
}

describe('the space between a list and the section after it (R-UI-176)', () => {
  it('R-UI-176 a section after cards or after Load more keeps 12 px, also where the list ends a component, and none after a table or after a note', async () => {
    const fixture = await openInPage(ListBeforeASection);
    const host = fixture.nativeElement as HTMLElement;
    const gaps = async (change: () => void): Promise<string[]> => {
      change();
      await stable(fixture);
      await quiet();
      return ['.after-component', '.after-list'].map((s) => getComputedStyle(host.querySelector(s)!).marginBlockStart);
    };
    const { room, more, note } = fixture.componentInstance;
    expect(await gaps(() => undefined), 'tables').toEqual(['0px', '0px']);
    expect(await gaps(() => more.set(true)), 'tables with Load more').toEqual(['12px', '12px']);
    expect(await gaps(() => (more.set(false), room.set(400))), 'cards').toEqual(['12px', '12px']);
    expect(await gaps(() => note.set(true)), 'a note after the first list').toEqual(['0px', '12px']);
    expect(await gaps(() => (note.set(false), room.set(900))), 'tables again').toEqual(['0px', '0px']);
  });
});
