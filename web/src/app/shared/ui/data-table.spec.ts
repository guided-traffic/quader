import { Component, computed, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ApiError } from '../../api/problem';
import { seriousViolations } from '../../testing/axe';
import type { SortKey } from '../../api/types';
import { DataTable, SortableColumn, TableColumn, TableSort, sortValue, tableSortOf } from './data-table';
import { NoValue } from './no-value';
import { TimeAgo } from './time-ago';
import { TimePipe } from '../time-pipe';

@Component({
  imports: [DataTable],
  template: `
    <quader-data-table
      caption="Widgets"
      [columns]="columns"
      [sort]="sort()"
      (sortChange)="sort.set($event); sorts.push($event)"
      [loaded]="loaded()"
      [loading]="loading()"
      [error]="error()"
      [empty]="rows().length === 0"
      emptyText="No widget matches."
      [hasMore]="hasMore()"
      (more)="mores = mores + 1"
      (retry)="retries = retries + 1"
    >
      @for (r of rows(); track r) {
        <tr>
          <th scope="row">{{ r }}</th>
          <td>detail</td>
        </tr>
      }
    </quader-data-table>
  `,
})
class Host {
  readonly columns: readonly SortableColumn<'name'>[] = [
    { id: 'name', label: 'Name', sortable: true },
    { id: 'detail', label: 'Detail', help: 'Explains the detail column.' },
  ];
  readonly sort = signal<TableSort<'name'> | null>(null);
  readonly loaded = signal(true);
  readonly loading = signal(false);
  readonly error = signal<ApiError | null>(null);
  readonly rows = signal<readonly string[]>(['alpha', 'beta']);
  readonly hasMore = signal(false);
  readonly sorts: TableSort<'name'>[] = [];
  mores = 0;
  retries = 0;
}

async function render() {
  await TestBed.configureTestingModule({
    imports: [Host],
  }).compileComponents();
  const fixture = TestBed.createComponent(Host);
  await fixture.whenStable();
  const root = fixture.nativeElement as HTMLElement;
  const settle = async () => {
    fixture.detectChanges();
    await fixture.whenStable();
  };
  return { fixture, root, host: fixture.componentInstance, settle };
}

describe('Data table', () => {
  it('R-UI-020 R-UI-215 shows a captioned table with column headers and the projected rows, no region of its own and no tab stop', async () => {
    const { root } = await render();
    // The page scrolls, not the table: no scroll region to name and to reach by Tab.
    expect(root.querySelector('[role="region"]')).toBeNull();
    expect(root.querySelector('quader-data-table [tabindex]')).toBeNull();
    expect(root.querySelector('table')?.getAttribute('aria-labelledby')).toBeNull();
    expect(root.querySelector('caption')?.textContent?.trim()).toBe('Widgets');
    expect([...root.querySelectorAll('th[scope="col"]')].map((h) => h.textContent?.trim())).toEqual([
      'Nameunfold_more',
      'Detailinfo',
    ]);
    expect(root.querySelectorAll('tbody tr')).toHaveLength(2);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-174 the table, its row groups, its rows and their cells name their roles, so a stacked list read as cards keeps them', async () => {
    const { root, host, settle } = await render();
    expect(root.querySelector('table')?.getAttribute('role')).toBe('table');
    expect([...root.querySelectorAll(':is(thead, tbody)')].map((g) => g.getAttribute('role'))).toEqual(['rowgroup', 'rowgroup']);
    expect([...root.querySelectorAll('tr')].map((r) => r.getAttribute('role'))).toEqual(['row', 'row', 'row']);
    expect([...root.querySelectorAll('thead th')].map((c) => c.getAttribute('role'))).toEqual(['columnheader', 'columnheader']);
    expect([...root.querySelectorAll('tbody :is(th, td)')].map((c) => c.getAttribute('role'))).toEqual(['rowheader', 'cell', 'rowheader', 'cell']);
    // A row the screen adds later is named too.
    host.rows.set(['alpha', 'beta', 'gamma']);
    await settle();
    expect(root.querySelector('tbody tr:last-child')?.getAttribute('role')).toBe('row');
    expect([...root.querySelectorAll('tbody tr:last-child > *')].map((c) => c.getAttribute('role'))).toEqual(['rowheader', 'cell']);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-020 a sortable header is a button that announces the order with aria-sort and asks the screen to sort', async () => {
    const { root, host, settle } = await render();
    const header = root.querySelector('th[scope="col"]')!;
    expect(header.getAttribute('aria-sort')).toBe('none');
    // The column that cannot be sorted carries no aria-sort and no sort button. A stacked list shows exactly the headers with
    // aria-sort, as a row of sort buttons, and hides the others (Q-UI-391, _list-screens.scss).
    expect(root.querySelectorAll('th[scope="col"]')[1]!.hasAttribute('aria-sort')).toBe(false);
    expect(root.querySelectorAll('th button.th-sort')).toHaveLength(1);

    header.querySelector<HTMLButtonElement>('button.th-sort')!.click();
    await settle();
    expect(host.sorts.at(-1)).toEqual({ column: 'name', direction: 'asc' });
    expect(header.getAttribute('aria-sort')).toBe('ascending');
    expect(header.querySelector('.th-arrow')?.textContent).toBe('arrow_upward');

    header.querySelector<HTMLButtonElement>('button.th-sort')!.click();
    await settle();
    expect(host.sorts.at(-1)).toEqual({ column: 'name', direction: 'desc' });
    expect(header.getAttribute('aria-sort')).toBe('descending');
    expect(header.querySelector('.th-arrow')?.textContent).toBe('arrow_downward');
  });

  it('R-UI-024 a sortable column is one of the keys its list sorts by, and a header becomes the value of `sort` the API takes', () => {
    type Sort = 'name' | '-name' | 'createdAt';
    const columns: readonly SortableColumn<SortKey<Sort>>[] = [
      { id: 'name', label: 'Name', sortable: true },
      { id: 'size', label: 'Size' },
      // @ts-expect-error a header that sorts by no key of the list does not compile
      { id: 'size', label: 'Size', sortable: true },
    ];
    expect(columns).toHaveLength(3);
    expect(sortValue({ column: 'name', direction: 'desc' })).toBe('-name');
    expect(sortValue({ column: 'createdAt', direction: 'asc' })).toBe('createdAt');
    expect(tableSortOf<Sort>('-name')).toEqual({ column: 'name', direction: 'desc' });
    expect(tableSortOf<Sort>('createdAt')).toEqual({ column: 'createdAt', direction: 'asc' });
  });

  it('R-UI-300 a column with help is marked to stand above the cards where the rows stack; one without help, or without a shown label, is not', async () => {
    const { root } = await render();
    expect([...root.querySelectorAll('thead th')].map((th) => th.classList.contains('explains'))).toEqual([false, true]);
    @Component({
      imports: [DataTable],
      template: `<quader-data-table caption="Rows" [columns]="columns"><tr><td><input type="checkbox" /></td><th scope="row">alpha</th></tr></quader-data-table>`,
    })
    class Hidden {
      readonly columns: readonly TableColumn[] = [
        { id: 'pick', label: 'Choose', hideLabel: true, help: 'Chooses the row.' },
        { id: 'name', label: 'Name', help: 'The row.' },
      ];
    }
    const fixture = TestBed.createComponent(Hidden);
    await fixture.whenStable();
    expect([...(fixture.nativeElement as HTMLElement).querySelectorAll('thead th')].map((th) => th.classList.contains('explains'))).toEqual([false, true]);
  });

  it('R-UI-044 R-UI-267 the help of a column is the help sign: a real button named after the column, described by its text', async () => {
    const { root } = await render();
    const help = root.querySelectorAll<HTMLButtonElement>('th button.help-sign');
    expect(help).toHaveLength(1);
    expect(help[0]!.type).toBe('button');
    expect(help[0]!.getAttribute('aria-label')).toBe('About the column Detail');
    // The info sign, not "?": "?" opens the manual (Q-UI-1618).
    expect(help[0]!.querySelector('.material-icons')?.textContent).toBe('info');
    // The tooltip directive points aria-describedby at its message, so the help is not mouse-only.
    expect(help[0]!.getAttribute('aria-describedby')).toBeTruthy();
  });

  it('R-UI-217 a list that loads a new question shows the spinner and its sentence, never the empty sentence of the question before', async () => {
    const { root, host, settle } = await render();
    // The screen says the rows answer its question (loaded) and that there are none, while it already reads a new one (Q-UI-1234).
    host.loaded.set(true);
    host.rows.set([]);
    host.loading.set(true);
    await settle();
    const loading = root.querySelector<HTMLElement>('quader-loading')!;
    expect(loading.getAttribute('role')).toBe('status');
    expect(loading.querySelector('quader-spinner')?.getAttribute('aria-hidden')).toBe('true');
    expect(loading.textContent?.trim()).toBe('Loading.');
    expect(root.querySelector('quader-empty-state')).toBeNull();
    // With rows shown, loading is Load more's: the rows stay, and the button that was pressed is busy where the rows arrive.
    host.loading.set(false);
    host.rows.set(['alpha']);
    host.hasMore.set(true);
    await settle();
    const more = [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Load more'))!;
    more.click();
    host.loading.set(true);
    await settle();
    expect(root.querySelector('quader-loading')).toBeNull();
    expect(root.querySelectorAll('tbody tr')).toHaveLength(1);
    expect(more.disabled).toBe(true);
    expect(more.getAttribute('aria-busy')).toBe('true');
    expect(more.querySelector('quader-spinner')).toBeTruthy();
  });

  it('R-UI-042 shows loading, empty and error states instead of the table', async () => {
    const { root, host, settle } = await render();
    host.loaded.set(false);
    host.loading.set(true);
    await settle();
    expect(root.querySelector('[role="status"]')?.textContent).toContain('Loading.');
    expect(root.querySelector('table')).toBeNull();

    host.loaded.set(true);
    host.loading.set(false);
    host.rows.set([]);
    await settle();
    expect(root.querySelector('quader-empty-state')?.textContent).toContain('No widget matches.');
    expect(root.querySelector('table')).toBeNull();

    host.error.set(new ApiError(503, { code: 'unavailable' }, 'rid-1'));
    await settle();
    const retry = [...root.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Retry')!;
    retry.click();
    expect(host.retries).toBe(1);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-006 "Load more" appears while the list has more and asks the screen for the next page', async () => {
    const { root, host, settle } = await render();
    expect([...root.querySelectorAll('button')].some((b) => b.textContent?.trim() === 'Load more')).toBe(false);
    host.hasMore.set(true);
    await settle();
    [...root.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Load more')!.click();
    expect(host.mores).toBe(1);
  });

  it('R-UI-020 the headers carry the least widths, a narrow column is marked, and a stacked cell names its column', async () => {
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Things" [columns]="columns">
          <tr>
            <th scope="row">one</th>
            <td>A description</td>
            <td>–</td>
            <td class="actions"><button type="button">x</button></td>
          </tr>
        </quader-data-table>
      `,
    })
    class Budget {
      readonly columns: readonly TableColumn[] = [
        { id: 'name', label: 'Name', width: '16rem' },
        { id: 'description', label: 'Description', stackLabel: false },
        { id: 'when', label: 'When', width: '7rem', narrow: true },
        { id: 'actions', label: 'Actions', hideLabel: true, width: '2rem' },
      ];
    }
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({ imports: [Budget] }).compileComponents();
    const fixture = TestBed.createComponent(Budget);
    await fixture.whenStable();
    fixture.detectChanges();
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const table = root.querySelector<HTMLElement>('quader-data-table')!;
    expect(table.classList.contains('stack')).toBe(true);
    // No list sets a share of its width for an address any more (Q-UI-426).
    expect(table.getAttribute('style') ?? '').not.toContain('--quader-list');
    const heads = [...root.querySelectorAll<HTMLElement>('thead th')];
    expect(heads.map((h) => h.style.minInlineSize)).toEqual(['16rem', '', '7rem', '2rem']);
    expect(heads.map((h) => h.classList.contains('narrow-drop'))).toEqual([false, false, true, false]);
    // Stacked, a cell names its column unless its column says not to; an empty value leaves its line out.
    const cells = [...root.querySelectorAll<HTMLElement>('tbody td')];
    expect(cells.map((c) => c.getAttribute('data-label'))).toEqual([null, 'When', null]);
    expect(cells[1]!.hasAttribute('data-empty')).toBe(true);
    expect(cells[0]!.hasAttribute('data-empty')).toBe(false);
    // Without a column that prefers the room, the headers carry their widths as their least only.
    expect(heads.map((h) => h.style.inlineSize)).toEqual(['', '', '', '']);
  });

  it('R-UI-292 a column marked fact puts its cells on the card\'s line of facts without its name, and marks the table for compact cards', async () => {
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Things" [columns]="columns()">
          <tr>
            <th scope="row">one</th>
            <td>Private</td>
            <td>12 KiB</td>
            <td>3 days ago</td>
            <td class="actions"><button type="button">x</button></td>
          </tr>
        </quader-data-table>
      `,
    })
    class Facts {
      readonly facts = signal(true);
      readonly columns = computed<readonly TableColumn[]>(() => [
        { id: 'name', label: 'Name', width: '10rem' },
        { id: 'visibility', label: 'Visibility', fact: this.facts() },
        { id: 'size', label: 'Size', numeric: true, fact: this.facts() },
        { id: 'activity', label: 'Last activity' },
        { id: 'actions', label: 'Actions', hideLabel: true },
      ]);
    }
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({ imports: [Facts] }).compileComponents();
    const fixture = TestBed.createComponent(Facts);
    await fixture.whenStable();
    fixture.detectChanges();
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const table = root.querySelector<HTMLElement>('quader-data-table')!;
    const cells = () => [...root.querySelectorAll<HTMLElement>('tbody td')];
    expect(table.classList.contains('fact-cards')).toBe(true);
    // A fact names no column; a field that is no fact keeps its name; the actions are neither.
    expect(cells().map((c) => c.hasAttribute('data-fact'))).toEqual([true, true, false, false]);
    expect(cells().map((c) => c.getAttribute('data-label'))).toEqual([null, null, 'Last activity', null]);
    // A list without facts has the cards of fields.
    fixture.componentInstance.facts.set(false);
    fixture.detectChanges();
    await fixture.whenStable();
    expect(table.classList.contains('fact-cards')).toBe(false);
    expect(cells().map((c) => c.hasAttribute('data-fact'))).toEqual([false, false, false, false]);
    expect(cells().map((c) => c.getAttribute('data-label'))).toEqual(['Visibility', 'Size', 'Last activity', null]);
  });

  it('R-UI-174 a header that may wrap breaks between its words, its last word and its help sign one piece; a sortable one wraps inside its button', async () => {
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Things" [columns]="columns" [sort]="{ column: 'count', direction: 'desc' }">
          <tr><th scope="row">one</th><td>Checked</td><td>Checked</td><td>3</td><td>now</td><td>2</td></tr>
        </quader-data-table>
      `,
    })
    class Wrapping {
      readonly columns: readonly SortableColumn<'count' | 'last' | 'size'>[] = [
        { id: 'name', label: 'Name' },
        { id: 'malware', label: 'Malware-Scan', help: 'Whether the files were checked.', wrap: true },
        { id: 'scan', label: 'Last malware scan', wrap: true },
        { id: 'count', label: 'Number of downloads', sortable: true },
        { id: 'last', label: 'Downloaded last', help: 'When a client last downloaded it.', sortable: true },
        { id: 'size', label: 'Size', sortable: true, hideLabel: true },
      ];
    }
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({ imports: [Wrapping] }).compileComponents();
    const fixture = TestBed.createComponent(Wrapping);
    await fixture.whenStable();
    fixture.detectChanges();
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const heads = [...root.querySelectorAll<HTMLElement>('thead th')];
    // A sortable header may wrap without being declared so; a hidden label does not.
    expect(heads.map((h) => h.classList.contains('wrap-label'))).toEqual([false, true, true, true, true, false]);
    // The label reads whole and breaks where its text may (after the hyphen, at a space); a span that does not wrap, begun by a word joiner
    // the stylesheet draws, holds the help sign to the last word (Q-UI-2583).
    const label = heads[1]!.querySelector('.th-label')!;
    expect(label.textContent).toBe('Malware-Scaninfo');
    expect(label.firstChild!.textContent).toBe('Malware-Scan');
    expect(label.children[1]!.classList).toContain('th-join');
    expect(label.children[1]!.querySelector('.help-sign')!.getAttribute('aria-label')).toBe('About the column Malware-Scan');
    expect(heads[1]!.querySelectorAll('.help-sign')).toHaveLength(1);
    // Without a help sign the label stands alone.
    expect(heads[2]!.querySelector('.th-label')!.innerHTML.replace(/<!--.*?-->/g, '')).toBe('<span>Last malware scan</span>');
    // A sortable header is one button whose label wraps inside it: the label, then the arrow joined to its last word, so the arrow never
    // stands alone on a line. The button is named by the label alone.
    const sort = heads[3]!.querySelector<HTMLButtonElement>('button.th-sort')!;
    expect(heads[3]!.querySelector('.th-label')).toBeNull();
    const text = sort.querySelector('.th-text')!;
    expect(text.firstChild!.textContent).toBe('Number of downloads');
    expect(text.children[0]!.classList).toContain('th-join');
    expect(text.children[0]!.lastElementChild!.classList).toContain('th-arrow');
    expect(sort.querySelector('.th-arrow')!.textContent).toBe('arrow_downward');
    expect(sort.querySelector('.th-arrow')!.getAttribute('aria-hidden')).toBe('true');
    expect(heads[3]!.getAttribute('aria-sort')).toBe('descending');
    // Its help sign is no part of the button (a button in a button is no control), but its next sibling, which the stylesheet places
    // beside the arrow on the last line (_list-screens.scss).
    const last = heads[4]!.querySelector<HTMLButtonElement>('button.th-sort')!;
    expect(last.querySelector('.help-sign')).toBeNull();
    expect(last.nextElementSibling?.tagName).toBe('QUADER-HELP');
    expect(heads[4]!.querySelector('.th-inner > quader-help .help-sign')!.getAttribute('aria-label')).toBe('About the column Downloaded last');
    expect(heads[4]!.querySelectorAll('.help-sign')).toHaveLength(1);
    // A sortable header without a visible label keeps its one piece: the label for assistive technology, and the arrow.
    expect(heads[5]!.querySelector('.th-text')).toBeNull();
    expect(heads[5]!.querySelector('button.th-sort .visually-hidden')!.textContent).toBe('Size');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-174 a header of one word keeps its translation\'s soft hyphen, its last part and the arrow joined', async () => {
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Things" [columns]="columns">
          <tr><th scope="row">one</th><td>Kritisch</td></tr>
        </quader-data-table>
      `,
    })
    class Compound {
      readonly columns: readonly SortableColumn<'severity'>[] = [
        { id: 'name', label: 'Name' },
        { id: 'severity', label: 'Schwere\u00ADgrad', sortable: true },
      ];
    }
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({ imports: [Compound] }).compileComponents();
    const fixture = TestBed.createComponent(Compound);
    await fixture.whenStable();
    fixture.detectChanges();
    await fixture.whenStable();
    const sort = (fixture.nativeElement as HTMLElement).querySelectorAll('thead th')[1]!.querySelector<HTMLButtonElement>('button.th-sort')!;
    // Drawn as one word where the line has room, as "Schwere-" over "grad" where it has not (Q-UI-2569); the soft hyphen stands in the
    // label's one text, where Firefox and WebKit break at it too, and the arrow is joined to "grad" (Q-UI-2583).
    const text = sort.querySelector('.th-text')!;
    expect(text.firstChild!.textContent).toBe('Schwere\u00ADgrad');
    expect(text.children[0]!.classList).toContain('th-join');
  });

  it('R-UI-292 a fact whose one shown text is the dash, with a sentence for the ear beside it, has no value and leaves the card\'s line of facts', async () => {
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Things" [columns]="columns">
          <tr>
            <th scope="row">one</th>
            <td><span aria-hidden="true">–</span><span class="visually-hidden">Each registry has its own visibility.</span></td>
            <td><span class="material-icons" aria-hidden="true">lock</span>Private</td>
            <td>0 B</td>
          </tr>
        </quader-data-table>
      `,
    })
    class Dash {
      readonly columns: readonly TableColumn[] = [
        { id: 'name', label: 'Name' },
        { id: 'visibility', label: 'Visibility', fact: true },
        { id: 'class', label: 'Class', fact: true },
        { id: 'size', label: 'Size', fact: true },
      ];
    }
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({ imports: [Dash] }).compileComponents();
    const fixture = TestBed.createComponent(Dash);
    await fixture.whenStable();
    fixture.detectChanges();
    await fixture.whenStable();
    const cells = [...(fixture.nativeElement as HTMLElement).querySelectorAll<HTMLElement>('tbody td')];
    expect(cells.map((c) => c.hasAttribute('data-empty'))).toEqual([true, false, false]);
  });

  it('R-UI-146 a cell without a value is the dash with the accessible name None, and a stacked row leaves its line out', async () => {
    @Component({
      imports: [DataTable, NoValue],
      template: `
        <quader-data-table caption="Things" [columns]="columns">
          <tr>
            <th scope="row">one</th>
            <td><quader-no-value /></td>
            <td>value</td>
          </tr>
        </quader-data-table>
      `,
    })
    class Empty {
      readonly columns: readonly TableColumn[] = [
        { id: 'name', label: 'Name' },
        { id: 'email', label: 'Email' },
        { id: 'origin', label: 'Origin' },
      ];
    }
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({ imports: [Empty] }).compileComponents();
    const fixture = TestBed.createComponent(Empty);
    await fixture.whenStable();
    fixture.detectChanges();
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const [none, value] = [...root.querySelectorAll<HTMLElement>('tbody td')];
    expect(none!.querySelector('[aria-hidden="true"]')!.textContent).toBe('–');
    expect(none!.querySelector('.visually-hidden')!.textContent).toBe('None');
    expect(none!.hasAttribute('data-empty')).toBe(true);
    expect(value!.hasAttribute('data-empty')).toBe(false);
  });

  it('R-UI-275 a column that prefers the room takes what the others leave at their natural widths, and keeps its least where they do not fit', async () => {
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Things" [columns]="columns">
          @for (r of rows(); track r) {
            <tr>
              <th scope="row">{{ r }}</th>
              <td>generic</td>
              <td class="actions"><button type="button">x</button></td>
            </tr>
          }
        </quader-data-table>
      `,
    })
    class Prefer {
      readonly rows = signal(['one']);
      readonly columns: readonly TableColumn[] = [
        { id: 'name', label: 'Name', width: '13rem', prefer: true },
        { id: 'format', label: 'Format' },
        { id: 'actions', label: 'Actions', hideLabel: true, width: '2rem' },
      ];
    }
    // jsdom lays nothing out: the widths are what the browser would measure. The preferring column's header is 200 px at the table's
    // least and 900 px at its widest (a long description); the others are 150 and 50 px at the table's widest.
    let room = 1000;
    const tables: string[] = [];
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const least = this.closest('table')?.style.inlineSize === '0px';
      const row = this.parentElement;
      const head = this.tagName === 'TH' && row?.parentElement?.tagName === 'THEAD' ? Array.from(row.children).indexOf(this) : -1;
      if (head >= 0) tables.push(this.closest('table')!.style.inlineSize);
      const width = this.tagName === 'TABLE' ? 250 : head === 0 ? (least ? 200 : 900) : head === 1 ? 150 : head === 2 ? 50 : room;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => room);
    try {
      TestBed.resetTestingModule();
      await TestBed.configureTestingModule({ imports: [Prefer] }).compileComponents();
      const fixture = TestBed.createComponent(Prefer);
      await fixture.whenStable();
      fixture.detectChanges();
      await fixture.whenStable();
      const root = fixture.nativeElement as HTMLElement;
      const heads = [...root.querySelectorAll<HTMLElement>('thead th')];
      expect(heads.map((h) => h.style.minInlineSize)).toEqual(['13rem', '', '2rem']);
      // The others at their natural widths (150 and 50 px) leave 800 px; a declared width of another column is kept as its size.
      expect(tables).toContain('max-content');
      expect(heads.map((h) => h.style.inlineSize)).toEqual(['800px', '', '2rem']);
      expect(root.querySelector<HTMLElement>('table.data')!.style.inlineSize).toBe('');
      // Less room than the others and the preferring column's least need: it keeps its least, and the others share the rest.
      room = 300;
      fixture.componentInstance.rows.set(['one', 'two']);
      fixture.detectChanges();
      await fixture.whenStable();
      await new Promise((r) => setTimeout(r));
      expect(heads[0]!.style.inlineSize).toBe('200px');
    } finally {
      rect.mockRestore();
      client.mockRestore();
    }
  });

  it('R-UI-174 a stacked cell is named after its column also when the columns changed before the rows did', async () => {
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Versions" [columns]="columns()">
          @for (r of rows(); track r) {
            <tr>
              <th scope="row">{{ r }}</th>
              @if (graded()) {
                <td>grade</td>
              }
              <td>published</td>
            </tr>
          }
        </quader-data-table>
      `,
    })
    class Changing {
      readonly graded = signal(false);
      readonly rows = signal(['1.0.0']);
      readonly columns = computed<readonly TableColumn[]>(() => [
        { id: 'version', label: 'Version' },
        ...(this.graded() ? [{ id: 'grade', label: 'Vulnerabilities' }] : []),
        { id: 'published', label: 'Published' },
      ]);
    }
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({ imports: [Changing] }).compileComponents();
    const fixture = TestBed.createComponent(Changing);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.componentInstance.graded.set(true);
    fixture.detectChanges();
    await fixture.whenStable();
    // A later change of the body: the observer labels the cells with the columns of now.
    fixture.componentInstance.rows.set(['1.0.0', '2.0.0']);
    fixture.detectChanges();
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r));
    const root = fixture.nativeElement as HTMLElement;
    const labels = [...root.querySelectorAll('tbody tr')].map((tr) => [...tr.querySelectorAll('td')].map((td) => td.getAttribute('data-label')));
    expect(labels).toEqual([
      ['Vulnerabilities', 'Published'],
      ['Vulnerabilities', 'Published'],
    ]);
  });

  it('R-UI-174 the rows stack where the columns at their least widths need more than the region has, and only there', async () => {
    // jsdom lays nothing out: the table's least width and the region's room are what the browser would measure. The table is
    // measured with its width set to nothing (its least), then given its width back.
    let need = 900;
    let has = 700;
    const widths: string[] = [];
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      if (this.tagName === 'TABLE') widths.push((this as HTMLElement).style.inlineSize);
      const width = this.tagName === 'TABLE' ? need : has;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => has);
    try {
      const { root, host, settle } = await render();
      await settle();
      const table = root.querySelector('quader-data-table')!;
      expect(table.classList.contains('stacked')).toBe(true);
      expect(widths).toContain('0px');
      expect(root.querySelector<HTMLElement>('table.data')!.style.inlineSize).toBe('');
      // Room enough: the rows are a table again when the body changes.
      has = 900;
      host.rows.set(['alpha', 'beta', 'gamma']);
      await settle();
      await new Promise((r) => setTimeout(r));
      expect(table.classList.contains('stacked')).toBe(false);
      need = 901;
      host.rows.set(['alpha']);
      await settle();
      await new Promise((r) => setTimeout(r));
      expect(table.classList.contains('stacked')).toBe(true);
    } finally {
      rect.mockRestore();
      client.mockRestore();
    }
  });

  it('R-UI-174 a table whose stacked rows the screen shows elsewhere hides its frame while stacked and is measured as a table, so it stops stacking where it fits', async () => {
    // Q-UI-2271: stacked, the frame is not laid out (its region is 0 px wide, as the stylesheet's display: none makes it); the table
    // is measured with the class off, so the room it reads is the region's as a table.
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Registries" [columns]="columns" [stackedElsewhere]="true">
          @for (r of rows(); track r) {
            <tr><th scope="row">{{ r }}</th><td>detail</td></tr>
          }
        </quader-data-table>
      `,
    })
    class Elsewhere {
      readonly columns: readonly TableColumn[] = [
        { id: 'name', label: 'Name' },
        { id: 'detail', label: 'Detail' },
      ];
      readonly rows = signal<readonly string[]>(['alpha', 'beta']);
    }
    let has = 700;
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const hidden = !!this.closest('.quader-data-table.stacked.stacked-elsewhere') && this.closest('.table-frame') !== null;
      const width = hidden ? 0 : this.tagName === 'TABLE' ? 900 : has;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(function (this: HTMLElement) {
      return this.closest('.quader-data-table.stacked.stacked-elsewhere') && this.closest('.table-frame') ? 0 : has;
    });
    try {
      TestBed.resetTestingModule();
      await TestBed.configureTestingModule({ imports: [Elsewhere] }).compileComponents();
      const fixture = TestBed.createComponent(Elsewhere);
      fixture.detectChanges();
      await fixture.whenStable();
      const table = (fixture.nativeElement as HTMLElement).querySelector('quader-data-table')!;
      expect(table.classList.contains('stacked-elsewhere')).toBe(true);
      expect(table.classList.contains('stacked')).toBe(true);
      // Room enough: measured with its frame laid out, it is a table again.
      has = 900;
      fixture.componentInstance.rows.set(['alpha', 'beta', 'gamma']);
      fixture.detectChanges();
      await fixture.whenStable();
      await new Promise((r) => setTimeout(r));
      expect(table.classList.contains('stacked')).toBe(false);
    } finally {
      rect.mockRestore();
      client.mockRestore();
    }
  });

  it('R-UI-174 a stacked list measures its longest column name for the column of names its rows share', async () => {
    // The hidden list of names holds the names the stacked rows show (not the row's own name, which stands on the first line); its
    // width is the list's `--quader-stack-names`, the same for every row.
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const width = this.tagName === 'TABLE' ? 900 : this.classList.contains('stack-names') ? 87.2 : 700;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => 700);
    try {
      const { root, settle } = await render();
      await settle();
      const table = root.querySelector<HTMLElement>('quader-data-table')!;
      expect(table.classList.contains('stacked')).toBe(true);
      const names = root.querySelector('.stack-names')!;
      expect(names.getAttribute('aria-hidden')).toBe('true');
      expect([...names.querySelectorAll('span')].map((s) => s.textContent?.trim())).toEqual(['Detail']);
      expect(table.style.getPropertyValue('--quader-stack-names')).toBe('88px');
    } finally {
      rect.mockRestore();
      client.mockRestore();
    }
  });

  it("R-UI-174 a stacked list's column of names is at most two fifths of a card, not of the list the cards stand side by side in", async () => {
    // Three cards of 250 px in a list of 774 px: the names are 300 px on one line and their longest word 60 px, so the column takes two
    // fifths of a card, 100 px, where two fifths of the list (309 px) would have left a card's values 150 px.
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const names = this.classList.contains('stack-names');
      const width = this.tagName === 'TABLE' ? 900 : names ? ((this as HTMLElement).style.inlineSize === 'min-content' ? 60 : 300) : 774;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => 774);
    const style = window.getComputedStyle.bind(window);
    const grid = vi.spyOn(window, 'getComputedStyle').mockImplementation((e: Element, pseudo?: string | null) => {
      const computed = style(e, pseudo);
      if (e.tagName !== 'TBODY' || !e.closest('quader-data-table.stacked')) return computed;
      return new Proxy(computed, { get: (t, k) => (k === 'gridTemplateColumns' ? '250px 250px 250px' : Reflect.get(t, k)) });
    });
    try {
      const { root, settle } = await render();
      await settle();
      const table = root.querySelector<HTMLElement>('quader-data-table')!;
      expect(table.classList.contains('stacked')).toBe(true);
      expect(table.style.getPropertyValue('--quader-stack-names')).toBe('100px');
    } finally {
      grid.mockRestore();
      rect.mockRestore();
      client.mockRestore();
    }
  });

  it("R-UI-174 a stacked row's column of names is never narrower than its longest word, so a name wraps only between words", async () => {
    // Two fifths of 200 px are 80 px; the names are 300 px on one line and their longest word 120 px ("Veröffentlicht" in a list of
    // German names): the column takes 120 px, and a name of two words wraps between them.
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const names = this.classList.contains('stack-names');
      const width = this.tagName === 'TABLE' ? 900 : names ? ((this as HTMLElement).style.inlineSize === 'min-content' ? 119.4 : 300) : 200;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => 200);
    try {
      const { root, settle } = await render();
      await settle();
      const table = root.querySelector<HTMLElement>('quader-data-table')!;
      expect(table.classList.contains('stacked')).toBe(true);
      expect(table.style.getPropertyValue('--quader-stack-names')).toBe('120px');
      // The measurement leaves the hidden list as it found it.
      expect(root.querySelector<HTMLElement>('.stack-names')!.getAttribute('style') ?? '').toBe('');
    } finally {
      rect.mockRestore();
      client.mockRestore();
    }
  });

  it('R-UI-174 a cell behind one that spans several columns carries the name of its own column', async () => {
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Endpoints" [columns]="columns">
          <tr>
            <th scope="row">partners</th>
            <td colspan="3">No longer configured</td>
            <td>4 (2)</td>
            <td>web</td>
          </tr>
          <tr>
            <th scope="row">default</th>
            <td>https://quader.example.com</td>
            <td>quader.example.com</td>
            <td>all</td>
            <td>0 (0)</td>
            <td>web</td>
          </tr>
        </quader-data-table>
      `,
    })
    class Spanning {
      readonly columns: readonly TableColumn[] = ['Name', 'Base URL', 'Hosts', 'Exposure', 'Rules', 'Pool'].map((label) => ({ id: label, label }));
    }
    await TestBed.configureTestingModule({ imports: [Spanning] }).compileComponents();
    const fixture = TestBed.createComponent(Spanning);
    fixture.detectChanges();
    await fixture.whenStable();
    const rows = [...(fixture.nativeElement as HTMLElement).querySelectorAll('tbody tr')];
    expect(rows.map((tr) => [...tr.querySelectorAll('td')].map((td) => td.getAttribute('data-label')))).toEqual([
      [null, 'Rules', 'Pool'],
      ['Base URL', 'Hosts', 'Exposure', 'Rules', 'Pool'],
    ]);
  });

  it('R-UI-174 a list in a block of a stacked list measures the names of its own rows', async () => {
    // A package's versions opened in a repository's packages at 390 px: the versions fit by themselves and stand as blocks by the
    // rules of the list around them. Without names of their own they took the outer list's column ("Aktualisiert", 82 px), and
    // "Veröffentlicht" broke inside itself there (2026-11-24).
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Packages" [columns]="outer">
          <tr>
            <th scope="row">acme-agent</th>
            <td>1.3.0-1</td>
          </tr>
          <tr>
            <td colspan="2">
              <quader-data-table class="inner" caption="Versions" [columns]="inner">
                <tr>
                  <th scope="row">1.2.0-1</th>
                  <td>716 B</td>
                  <td>now</td>
                </tr>
              </quader-data-table>
            </td>
          </tr>
        </quader-data-table>
      `,
    })
    class Nested {
      readonly outer: readonly TableColumn[] = [
        { id: 'name', label: 'Package' },
        { id: 'latest', label: 'Aktualisiert' },
      ];
      readonly inner: readonly TableColumn[] = [
        { id: 'version', label: 'Version' },
        { id: 'size', label: 'Größe' },
        { id: 'published', label: 'Veröffentlicht' },
      ];
    }
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const inner = !!this.closest('quader-data-table.inner');
      let width = 300;
      if (this.tagName === 'TABLE') width = inner ? 100 : 900;
      else if (this.classList.contains('stack-names')) width = inner ? 97.5 : 82;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => 300);
    try {
      TestBed.resetTestingModule();
      await TestBed.configureTestingModule({ imports: [Nested] }).compileComponents();
      const fixture = TestBed.createComponent(Nested);
      await fixture.whenStable();
      fixture.detectChanges();
      await fixture.whenStable();
      const root = fixture.nativeElement as HTMLElement;
      const [outer, inner] = [...root.querySelectorAll<HTMLElement>('quader-data-table')];
      expect(outer!.classList.contains('stacked')).toBe(true);
      expect(outer!.style.getPropertyValue('--quader-stack-names')).toBe('82px');
      // The versions are no stacked list of their own, and still name their fields from a column of their own names.
      expect(inner!.classList.contains('stacked')).toBe(false);
      const names = inner!.querySelector(':scope > .stack-names')!;
      expect([...names.querySelectorAll('span')].map((s) => s.textContent)).toEqual(['Größe', 'Veröffentlicht']);
      expect(inner!.style.getPropertyValue('--quader-stack-names')).toBe('98px');
    } finally {
      rect.mockRestore();
      client.mockRestore();
    }
  });

  it('R-UI-103 R-UI-174 a column of relative times holds the widest relative time of the language, whatever age its rows show', async () => {
    // A token created a moment ago reads "now", one of an hour "59 minutes ago": the list keeps its form while its times grow (Q-UI-1069).
    @Component({
      imports: [DataTable, TimeAgo, NoValue],
      template: `
        <quader-data-table caption="Tokens" [columns]="columns">
          <tr>
            <th scope="row">laptop</th>
            <td><quader-time-ago [at]="at" absolute="title" /></td>
            <td>Created <quader-time-ago [at]="at" absolute="title" /></td>
            <td class="no-time">Never</td>
          </tr>
          <tr>
            <th scope="row">ci</th>
            <td><quader-no-value /></td>
            <td>–</td>
            <td><quader-time-ago [at]="at" absolute="title" /></td>
          </tr>
        </quader-data-table>
      `,
    })
    class Times {
      readonly at = new Date().toISOString();
      readonly columns: readonly TableColumn[] = [
        { id: 'name', label: 'Token' },
        { id: 'created', label: 'Created' },
        { id: 'note', label: 'Note' },
        { id: 'lastUsed', label: 'Last used', width: '9rem' },
      ];
    }
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const width = this.classList.contains('time-widths') ? 97.3 : this.tagName === 'TABLE' ? 400 : 700;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    try {
      TestBed.resetTestingModule();
      await TestBed.configureTestingModule({ imports: [Times] }).compileComponents();
      const fixture = TestBed.createComponent(Times);
      await fixture.whenStable();
      fixture.detectChanges();
      await fixture.whenStable();
      const root = fixture.nativeElement as HTMLElement;
      const table = root.querySelector<HTMLElement>('quader-data-table')!;
      // A column whose value starts with a relative time in some row; a time inside a sentence is no column of times.
      const heads = [...root.querySelectorAll<HTMLElement>('thead th')];
      expect(heads.map((h) => h.classList.contains('time-column'))).toEqual([false, true, false, true]);
      // The widest wordings of the language, measured once: their width is every such column's least.
      const words = [...root.querySelectorAll(':scope quader-data-table > .time-widths span')].map((s) => s.textContent);
      expect(words).toEqual(expect.arrayContaining(['now', '59\u00a0minutes ago', 'in 59\u00a0minutes', '12\u00a0months ago', 'in 4\u00a0weeks']));
      expect(root.querySelector('.time-widths')!.getAttribute('aria-hidden')).toBe('true');
      expect(table.style.getPropertyValue('--quader-time-width')).toBe('98px');
      // A declared width stays the column's least as an inline style, which the stylesheet's least of a column of times yields to.
      expect(heads[3]!.style.minInlineSize).toBe('9rem');
    } finally {
      rect.mockRestore();
    }
  });

  it("R-UI-174 a column of stamps holds the widest stamp of the reader's form, whether its rows read Today or a date, the stamp first or after words", async () => {
    // A cleanup run of 23:49 reads "Today 23:49" until midnight and "14.12.2026 23:49" after it: the list keeps its form (Q-UI-2145).
    @Component({
      imports: [DataTable, TimePipe],
      template: `
        <quader-data-table caption="Runs" [columns]="columns">
          <tr>
            <th scope="row"><time [attr.datetime]="today">{{ today | time: 'stamp' }}</time></th>
            <td><time [attr.datetime]="today">{{ today | time }}</time></td>
            <td>Next run <time [attr.datetime]="today">{{ today | time: 'stamp' : undefined : 'Next run' }}</time></td>
          </tr>
          <tr>
            <th scope="row"><time [attr.datetime]="before">{{ before | time: 'stamp' }}</time></th>
            <td>–</td>
            <td>–</td>
          </tr>
        </quader-data-table>
      `,
    })
    class Stamps {
      readonly today = new Date().toISOString();
      readonly before = new Date(Date.now() - 3 * 86_400_000).toISOString();
      readonly columns: readonly TableColumn[] = [
        { id: 'started', label: 'Started' },
        { id: 'at', label: 'At' },
        { id: 'when', label: 'When' },
      ];
    }
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const width = this.classList.contains('stamp-widths') ? 154.2 : this.tagName === 'TABLE' ? 400 : 700;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    try {
      TestBed.resetTestingModule();
      await TestBed.configureTestingModule({ imports: [Stamps] }).compileComponents();
      const fixture = TestBed.createComponent(Stamps);
      await fixture.whenStable();
      fixture.detectChanges();
      await fixture.whenStable();
      const root = fixture.nativeElement as HTMLElement;
      // The rows read today's form and a date's.
      expect([...root.querySelectorAll('tbody th time')].map((t) => t.textContent)).toEqual([expect.stringMatching(/^Today /), expect.stringMatching(/^\d\d\.\d\d\.\d{4} /)]);
      // A column whose value holds a stamp, at its start or after words (a rule's "Next run today 23:49", Q-UI-2419); a time of
      // another part makes none.
      expect(root.querySelector('tbody td:last-child time')!.textContent).toMatch(/^today /);
      const heads = [...root.querySelectorAll<HTMLElement>('thead th')];
      expect(heads.map((h) => h.classList.contains('time-column'))).toEqual([true, false, true]);
      // The widest stamps of the form, today's and a day's, hidden; their width is the column's own least.
      const words = [...root.querySelectorAll('quader-data-table > .stamp-widths span')].map((w) => w.textContent);
      expect(words).toEqual(expect.arrayContaining(['Today 23:58', expect.stringMatching(/^28\.12\.\d{4} 23:58$/)]));
      expect(root.querySelector('.stamp-widths')!.getAttribute('aria-hidden')).toBe('true');
      expect(heads.map((h) => h.style.getPropertyValue('--quader-time-width'))).toEqual(['155px', '', '155px']);
    } finally {
      rect.mockRestore();
    }
  });

  it('R-UI-174 a change of the list\'s width measures its columns again, a report of the same width does not', async () => {
    // Only the ruler across the list is observed: nothing puts a scrollbar beside the rows any more (R-UI-215). jsdom has no
    // ResizeObserver: a stand-in hands the observer the widths the browser would report.
    const observers: { observed: Element[]; callback: ResizeObserverCallback }[] = [];
    class FakeResizeObserver {
      readonly observed: Element[] = [];
      constructor(readonly callback: ResizeObserverCallback) {
        observers.push(this);
      }
      observe(el: Element): void {
        this.observed.push(el);
      }
      readonly unobserve = vi.fn();
      readonly disconnect = vi.fn();
    }
    vi.stubGlobal('ResizeObserver', FakeResizeObserver);
    const need = 963;
    let has = 968;
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const width = this.tagName === 'TABLE' ? need : has;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => has);
    try {
      const { root, settle } = await render();
      await settle();
      const table = root.querySelector('quader-data-table')!;
      expect(table.classList.contains('stacked')).toBe(false);
      const observer = observers.at(-1)!;
      const ruler = root.querySelector('.table-width')!;
      expect(observer.observed).toEqual([ruler]);
      const report = async (width: number): Promise<void> => {
        observer.callback([{ target: ruler, contentRect: { width } } as ResizeObserverEntry], observer as unknown as ResizeObserver);
        await new Promise((r) => requestAnimationFrame(() => r(undefined)));
      };
      await report(968);
      expect(table.classList.contains('stacked')).toBe(false);
      // A narrower window: the room is less than the columns need.
      has = 953;
      await report(953);
      expect(table.classList.contains('stacked')).toBe(true);
      // The same width again (the stacked rows are taller) measures nothing, whatever the room would say now.
      has = 968;
      await report(953);
      expect(table.classList.contains('stacked')).toBe(true);
      await report(968);
      expect(table.classList.contains('stacked')).toBe(false);
    } finally {
      rect.mockRestore();
      client.mockRestore();
      vi.unstubAllGlobals();
    }
  });

  it('R-UI-174 a web font that finishes loading after the table was measured measures it again, though the room stayed the same', async () => {
    // The icons' font, late, left a header's icons as their names in the fallback font while the table measured, and nothing measured
    // again when it arrived: the `ready` of the moment the table was made had resolved before the font's load began.
    const fonts = Object.assign(new EventTarget(), { ready: Promise.resolve() });
    const had = Object.getOwnPropertyDescriptor(document, 'fonts');
    Object.defineProperty(document, 'fonts', { configurable: true, value: fonts });
    let need = 700;
    const has = 800;
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const width = this.tagName === 'TABLE' ? need : has;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => has);
    try {
      const { root, settle } = await render();
      await settle();
      const table = root.querySelector('quader-data-table')!;
      expect(table.classList.contains('stacked')).toBe(false);
      // The font arrives: the columns need more than the room, which did not change.
      need = 900;
      fonts.dispatchEvent(new Event('loadingdone'));
      expect(table.classList.contains('stacked')).toBe(true);
    } finally {
      rect.mockRestore();
      client.mockRestore();
      if (had) Object.defineProperty(document, 'fonts', had);
      else delete (document as { fonts?: unknown }).fonts;
    }
  });
});

describe('Data tables in a group', () => {
  it('R-UI-277 tables of one group and the same columns share their column widths; a table of other columns keeps its own', async () => {
    @Component({
      imports: [DataTable],
      template: `
        @for (t of tables(); track t) {
          <quader-data-table [class]="t" [caption]="t" [columns]="columns" group="replicas">
            <tr><th scope="row">{{ t }}-1</th><td>node</td></tr>
          </quader-data-table>
        }
        <quader-data-table class="keys" caption="keys" [columns]="other" group="replicas">
          <tr><th scope="row">k</th><td>1</td></tr>
        </quader-data-table>
      `,
    })
    class Grouped {
      readonly tables = signal(['api', 'worker']);
      readonly columns: readonly TableColumn[] = [
        { id: 'name', label: 'Name' },
        { id: 'node', label: 'Node' },
      ];
      readonly other: readonly TableColumn[] = [
        { id: 'id', label: 'Key ID' },
        { id: 'sealed', label: 'Sealed values' },
      ];
    }
    // jsdom lays nothing out: the header cells' widths are what the browser would measure, at the table's least width and at its
    // widest. Alone, api would lay out 160 + 120 and worker 200 + 90; together each column is as wide as its widest table needs.
    const sizes: Record<string, [number, number][]> = {
      api: [
        [100, 160],
        [80, 120],
      ],
      worker: [
        [120, 200],
        [80, 90],
      ],
      keys: [
        [50, 50],
        [50, 50],
      ],
    };
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const row = this.parentElement;
      const head = this.tagName === 'TH' && row?.parentElement?.tagName === 'THEAD' ? Array.from(row.children).indexOf(this) : -1;
      const which = Object.keys(sizes).find((k) => this.closest('quader-data-table')?.classList.contains(k));
      const least = this.closest('table')?.style.inlineSize === '0px';
      const width = head >= 0 && which ? sizes[which]![head]![least ? 0 : 1] : 1000;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => 1000);
    try {
      TestBed.resetTestingModule();
      await TestBed.configureTestingModule({ imports: [Grouped] }).compileComponents();
      const fixture = TestBed.createComponent(Grouped);
      fixture.detectChanges();
      await fixture.whenStable();
      const root = fixture.nativeElement as HTMLElement;
      const widths = (t: string): string[] =>
        [...root.querySelectorAll<HTMLElement>(`quader-data-table.${t} thead th`)].map((h) => h.style.inlineSize);
      // The natural widths 200 and 120 in 1,000 px, the rest in proportion: the same lines in both; the last column takes the table's
      // rest from the browser.
      expect(widths('api')).toEqual(['625px', '']);
      expect(widths('worker')).toEqual(['625px', '']);
      expect(root.querySelector('quader-data-table.api')!.getAttribute('data-table-group')).toBe('replicas');
      // The key table names the group, but its columns are others: it shares nothing with the replicas' tables.
      expect(widths('keys')).toEqual(['500px', '']);
      // A table that goes leaves the group: the one left lays out by its own widths (160 and 120, the rest in proportion).
      fixture.componentInstance.tables.set(['api']);
      fixture.detectChanges();
      await fixture.whenStable();
      expect(widths('api')).toEqual(['572px', '']);
    } finally {
      rect.mockRestore();
      client.mockRestore();
    }
  });

  it("R-UI-277 the widths a table of a group takes do not depend on its room at the moment of the share: its last column is the browser's", async () => {
    @Component({
      imports: [DataTable],
      template: `
        @for (t of ['api', 'worker']; track t) {
          <quader-data-table [class]="t" [caption]="t" [columns]="columns" group="replicas">
            <tr><th scope="row">{{ t }}-1</th><td>node</td><td>ready</td></tr>
          </quader-data-table>
        }
      `,
    })
    class Rooms {
      readonly columns: readonly TableColumn[] = [
        { id: 'name', label: 'Name' },
        { id: 'node', label: 'Node' },
        { id: 'state', label: 'State' },
      ];
    }
    const sizes: [number, number][] = [
      [120, 200],
      [80, 120],
      [60, 80],
    ];
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const row = this.parentElement;
      const head = this.tagName === 'TH' && row?.parentElement?.tagName === 'THEAD' ? Array.from(row.children).indexOf(this) : -1;
      const least = this.closest('table')?.style.inlineSize === '0px';
      const width = head >= 0 ? sizes[head]![least ? 0 : 1] : this.tagName === 'TABLE' ? 260 : 1000;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    // The worker's list is shared while the page shows its scrollbar (1,000 px less 15), the api's after it went: on the CI runner the
    // rest counted in px stayed in one list of Settings › Storage, and the browser spread it over every column of that one.
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(function (this: HTMLElement) {
      return this.closest('quader-data-table.worker') ? 985 : 1000;
    });
    try {
      TestBed.resetTestingModule();
      await TestBed.configureTestingModule({ imports: [Rooms] }).compileComponents();
      const fixture = TestBed.createComponent(Rooms);
      fixture.detectChanges();
      await fixture.whenStable();
      const root = fixture.nativeElement as HTMLElement;
      const widths = (t: string): string[] =>
        [...root.querySelectorAll<HTMLElement>(`quader-data-table.${t} thead th`)].map((h) => h.style.inlineSize);
      // 400 natural px shared in the narrower 985: 493 and 295 in both (the whole px of the rounding to the widest), the state column
      // the rest of each table's own room.
      expect(widths('api')).toEqual(['493px', '295px', '']);
      expect(widths('worker')).toEqual(widths('api'));
    } finally {
      rect.mockRestore();
      client.mockRestore();
    }
  });

  it('R-UI-277 a table of no group whose natural widths do not fit gives the column that lacks least its widest in full; where they fit it leaves the room to the browser', async () => {
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Finds" [columns]="columns">
          <tr><th scope="row">build-helpers-2.4.0-rc.1.tgz</th><td>Not checkable</td><td>Release</td></tr>
        </quader-data-table>
      `,
    })
    class Alone {
      readonly columns: readonly TableColumn[] = [
        { id: 'file', label: 'File' },
        { id: 'verdict', label: 'Verdict' },
        { id: 'actions', label: 'Actions' },
      ];
    }
    // The file lacks 30 px for its name on one line, the verdict 300 for its sentence, the act nothing.
    const sizes: [number, number][] = [
      [100, 130],
      [100, 400],
      [50, 50],
    ];
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const row = this.parentElement;
      const head = this.tagName === 'TH' && row?.parentElement?.tagName === 'THEAD' ? Array.from(row.children).indexOf(this) : -1;
      const least = this.closest('table')?.style.inlineSize === '0px';
      const width = head >= 0 ? sizes[head]![least ? 0 : 1] : this.tagName === 'TABLE' ? 250 : 1000;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    let room = 400;
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => room);
    try {
      TestBed.resetTestingModule();
      await TestBed.configureTestingModule({ imports: [Alone] }).compileComponents();
      const fixture = TestBed.createComponent(Alone);
      fixture.detectChanges();
      await fixture.whenStable();
      const root = fixture.nativeElement as HTMLElement;
      const widths = (): string[] => [...root.querySelectorAll<HTMLElement>('thead th')].map((h) => h.style.inlineSize);
      // 150 px over the least widths: the act's 0 and the file's 30 first, the verdict the 120 left; the act takes the rest.
      expect(widths()).toEqual(['130px', '220px', '']);
      // 580 px of natural widths fit 1,000: the browser shares them, as before.
      room = 1000;
      root.querySelector('quader-data-table')!.dispatchEvent(new Event('quader-remeasure'));
      expect(widths()).toEqual(['', '', '']);
    } finally {
      rect.mockRestore();
      client.mockRestore();
    }
  });

  // The list of every project's repositories filtered to upstream (2026-12-15): Project declares 12 rem and holds "Upstream" alone. The
  // table needs 400 px at its declared widths; `room` is the room its region has.
  async function capped(room: number): Promise<string[]> {
    @Component({
      imports: [DataTable],
      template: `
        <quader-data-table caption="Repositories" [columns]="columns">
          <tr><th scope="row">prometheus-community Off</th><td>Upstream</td><td>4 minutes ago</td></tr>
        </quader-data-table>
      `,
    })
    class Across {
      readonly columns: readonly TableColumn[] = [
        { id: 'key', label: 'Repository', width: '13rem' },
        { id: 'project', label: 'Project', width: '12rem' },
        { id: 'activity', label: 'Last activity', width: '8rem', narrow: true },
      ];
    }
    // Each column's whole value with its declared least left out: the key 240 px, the project 124; the last activity is hidden (0).
    const natural = [240, 124, 0];
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const row = this.parentElement;
      const head = this.tagName === 'TH' && row?.parentElement?.tagName === 'THEAD' ? Array.from(row.children).indexOf(this) : -1;
      const open = (this as HTMLElement).style?.minInlineSize === '0px' && this.closest('table')?.style.inlineSize === 'max-content';
      const width = head >= 0 ? (open ? natural[head]! : 200) : this.tagName === 'TABLE' ? 400 : 1000;
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => room);
    try {
      TestBed.resetTestingModule();
      await TestBed.configureTestingModule({ imports: [Across] }).compileComponents();
      const fixture = TestBed.createComponent(Across);
      fixture.detectChanges();
      await fixture.whenStable();
      const root = fixture.nativeElement as HTMLElement;
      return [...root.querySelectorAll<HTMLElement>('thead th')].map((h) => h.style.minInlineSize);
    } finally {
      rect.mockRestore();
      client.mockRestore();
    }
  }

  it("R-UI-173 a declared least width holds no more than the column's widest value, so its room goes to the others", async () => {
    expect(await capped(1000)).toEqual(['min(13rem, 240px)', 'min(12rem, 124px)', '8rem']);
  });

  it('R-UI-173 a table that stacks at its declared least widths keeps them: the cap shares room, it does not unstack a table', async () => {
    expect(await capped(300)).toEqual(['13rem', '12rem', '8rem']);
  });
});

// A pair of columns shown apart where they fit and joined where they do not (api-and-ui.md Q-UI-1708, the owner's "a" of 2026-12-06):
// a version's Vulnerabilities and Malware scan, and Security for both. jsdom lays nothing out: the widths are what the browser would
// measure of each form at the table's least width (`0px`) and at its widest (`max-content`). Unit, milliseconds.
@Component({
  imports: [DataTable],
  template: `
    <quader-data-table caption="Versions" [columns]="columns">
      @for (r of rows(); track r) {
        <tr>
          <th scope="row">{{ r }}</th>
          <td>grade</td>
          <td>mark</td>
          <td>both</td>
        </tr>
        <tr class="expansion">
          <td data-row-span>opened</td>
        </tr>
      }
    </quader-data-table>
  `,
})
class Paired {
  readonly columns: readonly SortableColumn<'grade'>[] = [
    { id: 'version', label: 'Version' },
    { id: 'grade', label: 'Vulnerabilities', sortable: true, pair: 'split' },
    { id: 'malware', label: 'Malware scan', pair: 'split' },
    { id: 'grade', label: 'Security', sortable: true, pair: 'joined' },
  ];
  readonly rows = signal<readonly string[]>(['1.0.0', '2.0.0']);
}

describe('A pair of columns apart or joined (R-UI-174)', () => {
  // Apart: the version 100 px, the grade 120 px at its least and 200 px on one line, the mark 90 and 110 px; the joint column hidden.
  // Joined: the version 100 px, the joint column 130 and 210 px. The table needs 310 px apart at its least and 410 px with the pair on
  // one line; 230 px joined.
  const split = { least: [100, 120, 90, 0], widest: [100, 200, 110, 0] };
  const joined = { least: [100, 0, 0, 130], widest: [100, 0, 0, 210] };
  const sum = (w: readonly number[]): number => w.reduce((a, b) => a + b, 0);
  let has = 0;
  const measured: string[] = [];
  const fake = (): void => {
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const host = this.closest('quader-data-table');
      const form = host?.classList.contains('pair-joined') ? joined : split;
      const table = host?.querySelector<HTMLElement>('table.data');
      const at = table?.style.inlineSize === 'max-content' ? form.widest : form.least;
      let width = has;
      if (this.tagName === 'TABLE') {
        measured.push(`${form === joined ? 'joined' : 'split'} ${table!.style.inlineSize}`);
        width = sum(at);
      } else if (this.tagName === 'TH' && this.getAttribute('scope') === 'col') {
        width = at[Array.from(this.parentElement!.children).indexOf(this)] ?? 0;
      }
      return { width, height: 10, top: 0, left: 0, right: width, bottom: 10, x: 0, y: 0, toJSON: () => ({}) } as DOMRect;
    });
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => has);
  };
  afterEach(() => vi.restoreAllMocks());

  async function paired(room: number) {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
    has = room;
    measured.length = 0;
    fake();
    await TestBed.configureTestingModule({ imports: [Paired] }).compileComponents();
    const fixture = TestBed.createComponent(Paired);
    await fixture.whenStable();
    fixture.detectChanges();
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const host = root.querySelector('quader-data-table')!;
    const form = (): string => `${host.classList.contains('pair-joined') ? 'joined' : 'split'}${host.classList.contains('stacked') ? ' stacked' : ''}`;
    const again = async (): Promise<void> => {
      const rows = fixture.componentInstance.rows;
      rows.set([...rows(), `${rows().length + 1}.0.0`]);
      fixture.detectChanges();
      await fixture.whenStable();
      await new Promise((r) => setTimeout(r));
    };
    return { root, host, form, again };
  }

  it('R-UI-174 R-UI-094 the pair stands apart where the table has the room with it on one line, joined where not, stacked joined below', async () => {
    // 410 px with the pair on one line: apart. The decision measures the pair apart first.
    const wide = await paired(410);
    expect(wide.form()).toBe('split');
    expect(measured[0]).toBe('split 0px');
    // Its least (310 px) would fit 409 px, but a value of the pair would wrap: joined, whose 230 px fit.
    expect((await paired(409)).form()).toBe('joined');
    // Below the joined form's least: the rows stack, and a block shows the joint column.
    expect((await paired(229)).form()).toBe('joined stacked');
  });

  it('R-UI-174 the decision is stable at a width: measured again, the table keeps its form', async () => {
    for (const room of [410, 300, 200]) {
      const t = await paired(room);
      const first = t.form();
      await t.again();
      await t.again();
      expect(t.form()).toBe(first);
    }
  });

  it('R-UI-174 R-UI-110 each cell carries its form, a cell across the row spans the columns shown, and a stacked block names the joint column', async () => {
    const wide = await paired(410);
    const row = wide.root.querySelector('tbody tr')!;
    expect(Array.from(row.children, (c) => c.getAttribute('data-pair'))).toEqual([null, 'split', 'split', 'joined']);
    expect(Array.from(wide.root.querySelectorAll('thead th'), (c) => c.getAttribute('data-pair'))).toEqual([null, 'split', 'split', 'joined']);
    const across = wide.root.querySelector<HTMLTableCellElement>('td[data-row-span]')!;
    // Apart: the version and the two of the pair.
    expect(across.colSpan).toBe(3);
    expect(across.hasAttribute('data-pair')).toBe(false);
    expect(across.hasAttribute('data-label')).toBe(false);
    const narrow = await paired(200);
    expect(narrow.form()).toBe('joined stacked');
    // Joined: the version and the joint column.
    expect(narrow.root.querySelector<HTMLTableCellElement>('td[data-row-span]')!.colSpan).toBe(2);
    // The column of names a block's fields share holds the joint column's name, not those of the two it hides.
    expect(Array.from(narrow.host.querySelectorAll(':scope > .stack-names span'), (s) => s.textContent)).toEqual(['Security']);
  });
});
