import { Component, DestroyRef, ElementRef, LOCALE_ID, afterEveryRender, afterRenderEffect, computed, inject, input, output, untracked } from '@angular/core';
import { relativeTimeWords } from '../../features/packages/format-time';
import { isStamp, stampWords, timeFormat } from '../time-format';
import { Help } from './help';
import { ApiError } from '../../api/problem';
import type { SortKey } from '../../api/types';
import { ErrorNotice } from '../error-notice';
import { EmptyState } from './empty-state';
import { Loading } from './loading';
import { Busy } from './busy';
import { LineScope, TableExtents, TableGroups, groupWidths } from './table-group';

/** What a column says of itself, whether its header sorts or not. The label is the translated header text. */
interface ColumnFacts {
  readonly id: string;
  readonly label: string;
  /**
   * Explains the column for every row (Q-UI-1500); shown as the help sign (`<quader-help>`, R-UI-267) after the label, and where the rows
   * stack as cards, with the label in the row above them, once for every card (Q-UI-2560).
   */
  readonly help?: string;
  /** Right-aligned figures. */
  readonly numeric?: boolean;
  /**
   * The column stands at the row's end: its header and its cells (`td.end`) right-aligned on one line, beside a name that takes the rest
   * (`prefer`; the upstream registries, the owner, 2026-12-03). Stacked, its value stands in the column of values as every other.
   */
  readonly end?: boolean;
  /** The header text stays for assistive technology only (checkbox and action columns). */
  readonly hideLabel?: boolean;
  /** The column's least width (a CSS length), from the list's budget (Q-UI-308): the header cell carries it. It must hold the header's label. */
  readonly width?: string;
  /**
   * The header may wrap between its words and after a hyphen, its help sign after the last word: a label longer than every value under
   * it ("Malware scan" over "Checked") is then not the column's least width, which is its longest word or its last word with the sign
   * (Q-UI-1666). It wraps only where the list has no room for it on one line. A sortable header may wrap in every list, declared or not
   * (`wraps`).
   */
  readonly wrap?: boolean;
  /**
   * The column takes everything the others leave at their natural widths, and every other column with a `width` keeps it (Q-UI-330,
   * Q-UI-1660): the name of a repository list, of an image or package list or of the search results, the scope of a token list. Its own
   * `width` is its least, which it keeps where the others' natural widths leave less.
   */
  readonly prefer?: boolean;
  /** When the rows stack (R-UI-174), the cell shows its column's name before its value; false where the value says it. */
  readonly stackLabel?: boolean;
  /**
   * A fact that says itself (a level or a class with its icon and word, a size): where the rows stack, its value stands on the card's one
   * line of facts beside the other facts, without its column's name, and the card's actions stand in its top end corner, so the name and
   * its description take the card's width under them (R-UI-292, the repositories' compact card).
   */
  readonly fact?: boolean;
  /**
   * The column gives its room to the others below 64 rem of the list's width (Q-UI-308, UI-A-30): its header and the list's cells
   * marked `narrow-drop` are hidden there.
   */
  readonly narrow?: boolean;
  /**
   * The column is one of a pair that the table shows apart where they fit and joined where they do not (Q-UI-1708): `split` for each of
   * the two, `joined` for the one that shows both, which follows them. The table decides by its own room, before it stacks its rows
   * (R-UI-174): apart where it fits with the two at their natural widths and every other column at its least, joined where it does not;
   * stacked rows show the joined column. A row has a cell for each of the three; the table hides those of the form it does not show.
   */
  readonly pair?: 'split' | 'joined';
}

/** One column of a `<quader-data-table>` whose header sorts nothing. */
export interface TableColumn extends ColumnFacts {
  readonly sortable?: false;
}

/**
 * A column of a list that sorts by the keys `K`: those its API names (`SortKey` of the list's sort), or those of a complete list sorted in
 * the browser. A sortable column whose id is no key of the list does not compile (Q-UI-2611).
 */
export type SortableColumn<K extends string> = TableColumn | (ColumnFacts & { readonly id: K; readonly sortable: boolean });

/** The table has a pair of columns (`TableColumn.pair`): both of its forms are among the columns. */
export function hasPair(columns: readonly SortableColumn<string>[]): boolean {
  return columns.some((c) => c.pair === 'split') && columns.some((c) => c.pair === 'joined');
}

/** How many columns a table shows in a form of its pair (Q-UI-1708): those of the other form are hidden. */
export function shownColumns(columns: readonly SortableColumn<string>[], joined: boolean): number {
  if (!hasPair(columns)) return columns.length;
  return columns.filter((c) => c.pair !== (joined ? 'split' : 'joined')).length;
}

/**
 * The form of a pair a table shows (Q-UI-1708): apart where the table fits with the pair's columns at their natural widths and every other
 * at its least (`need`, its least width, `least` and `widest`, each column's width at the table's least and at its widest), joined where it
 * does not. A split value that wraps reads worse than the joined column, whose two lines each keep their line.
 */
export function splitNeed(columns: readonly SortableColumn<string>[], need: number, least: readonly number[], widest: readonly number[]): number {
  return columns.reduce((sum, c, i) => (c.pair === 'split' ? sum + Math.max(0, (widest[i] ?? 0) - (least[i] ?? 0)) : sum), need);
}

export type SortDirection = 'asc' | 'desc';

/**
 * A cell without a value: empty, a bare "–", or only `<quader-no-value>` (Q-UI-561); also a cell whose one shown text is the dash beside a
 * sentence for the ear (the built-in project's level, Q-UI-844). A stacked row leaves its line out, and a compact card its fact
 * (R-UI-292): a dash without a name says nothing on a card.
 */
function emptyCell(cell: HTMLTableCellElement, text: string): boolean {
  if (cell.children.length === 0) return text === '' || text === '–';
  if (cell.children.length === 1 && cell.firstElementChild?.tagName === 'QUADER-NO-VALUE') return true;
  return text.includes('–') && shownText(cell) === '–';
}

/** The text of a cell a reader sees: its text outside `.visually-hidden`. */
function shownText(cell: HTMLTableCellElement): string {
  const walker = cell.ownerDocument.createTreeWalker(cell, NodeFilter.SHOW_TEXT);
  let shown = '';
  for (let n = walker.nextNode(); n; n = walker.nextNode()) if (!n.parentElement?.closest('.visually-hidden')) shown += n.nodeValue ?? '';
  return shown.trim();
}

/**
 * A cell whose value starts with a relative time (`<quader-time-ago>`, maybe with a badge or a line under it): its column is a column
 * of times (Q-UI-1069). A time inside a sentence ("Created 3 days ago") is not.
 */
function startsWithTime(cell: HTMLTableCellElement): boolean {
  return firstElement(cell)?.tagName === 'QUADER-TIME-AGO';
}

/**
 * A `<time>` of a cell's value that is a stamp (the `stamp` part, "Today 23:49" or "14.12.2026 23:49") makes its column a column of
 * stamps (Q-UI-2145), wherever it stands in the cell: a time never breaks, so a stamp after words ("Next run 14.12.2026 23:49") sets the
 * column's least width as one at its start does. A time of another part is not.
 */
function isStampElement(time: HTMLTimeElement): boolean {
  // Read outside the label pass's effect: the form in force is a signal, and a change of it rewrites the cells, which labels them again.
  return untracked(() => isStamp(time.textContent?.trim() ?? '', time.dateTime));
}

/** The first `<time>` of a cell's own value: none of a list nested in the cell. */
function cellTime(cell: HTMLTableCellElement): HTMLTimeElement | null {
  const time = cell.querySelector('time');
  return time && time.closest('td, th') === cell ? time : null;
}

/** The element a cell's value starts with: null where text comes first. */
function firstElement(cell: HTMLTableCellElement): Element | null {
  for (let n = cell.firstChild; n; n = n.nextSibling) {
    if (n.nodeType === Node.TEXT_NODE) {
      if (/\S/.test(n.nodeValue ?? '')) return null;
    } else if (n.nodeType === Node.ELEMENT_NODE) {
      return n as Element;
    }
  }
  return null;
}

/** A cell's padding and border across the line: what lies between its border box (measured) and its size (set). */
function frameOf(cell: HTMLElement): number {
  const style = getComputedStyle(cell);
  const edges = ['paddingInlineStart', 'paddingInlineEnd', 'borderInlineStartWidth', 'borderInlineEndWidth'] as const;
  return edges.reduce((sum, p) => sum + (parseFloat(style[p]) || 0), 0);
}

/**
 * The width of a card of a stacked list (Q-UI-2311): a column of the grid its body lays the cards out in, as the browser resolved it; the
 * table's room where the body is no grid (its frame hidden, `stackedElsewhere`).
 */
function cardWidth(host: HTMLElement, region: HTMLElement): number {
  const body = host.querySelector(':scope > .table-frame > .table-scroll > table.data > tbody');
  const track = body ? parseFloat(getComputedStyle(body).gridTemplateColumns) : NaN;
  return Number.isFinite(track) && track > 0 ? track : region.clientWidth;
}

/** A projected cell's role, set explicitly with the table's own (Q-UI-2314): a row's header, or a cell. */
function cellRole(cell: HTMLTableCellElement): 'rowheader' | 'columnheader' | 'cell' {
  if (cell.tagName !== 'TH') return 'cell';
  return cell.getAttribute('scope') === 'col' ? 'columnheader' : 'rowheader';
}

/** The active sort: one column, a key the list sorts by, and a direction. */
export interface TableSort<K extends string> {
  readonly column: K;
  readonly direction: SortDirection;
}

/**
 * A table's sort as the value of `sort` the API takes: the one way from a header to a request, so that a key or a direction the list does
 * not take fails the type check (sort-rule.mjs, Q-UI-2611).
 */
export function sortValue<K extends string>(sort: TableSort<K>): K | `-${K}` {
  return sort.direction === 'desc' ? `-${sort.column}` : sort.column;
}

/** The table's sort of a value of `sort`, the way back. */
export function tableSortOf<S extends string>(sort: S): TableSort<SortKey<S>> {
  const desc = sort.startsWith('-');
  return { column: (desc ? sort.slice(1) : sort) as SortKey<S>, direction: desc ? 'desc' : 'asc' };
}

let nextTableId = 1;

/**
 * Takes a list's cards out for a measurement as a table; standAs gives them back in the same task. Whether it stood as cards. The class
 * `as-table` keeps the closed details of its rows as the cards show them, hidden (_list-screens.scss, R-UI-174): shown as rows of the
 * table between the two, each took a place among the cards until its transition of `display` ended.
 */
function asTable(host: HTMLElement): boolean {
  const was = host.classList.contains('stacked');
  host.classList.remove('stacked');
  host.classList.toggle('as-table', was);
  return was;
}

/** The list stands as cards or as a table; one that begins to stand as cards hides the closed details at once, without their transition. */
function standAs(host: HTMLElement, stacked: boolean, was: boolean): void {
  const begins = stacked && !was;
  host.classList.remove('as-table');
  host.classList.toggle('stacking', begins);
  host.classList.toggle('stacked', stacked);
  markEnd(host);
  if (!begins) return;
  host.getBoundingClientRect();
  host.classList.remove('stacking');
}

/**
 * The element around a list that ends it with cards or with **Load more** says so by the class `ends-stacked`, so the space before the
 * section after that element (_list-screens.scss, Q-UI-59600) is found from its class: a rule that asks what any element holds asks
 * every element of the page again each time a list measures itself (Q-UI-125575).
 */
function markEnd(host: HTMLElement): void {
  const around = host.parentElement;
  around?.classList.toggle('ends-stacked', !!around.lastElementChild?.matches('.quader-data-table:is(.stacked, .with-more)'));
}

/** The event a list sends the lists inside its rows when it stacks or stops stacking: they measure again. */
const REMEASURE = 'quader-remeasure';

/**
 * The data table of every list screen (R-UI-020, R-UI-024 to R-UI-027, R-UI-030, R-UI-037, R-UI-006).
 * It owns the frame: a table named by its caption that grows the page and never scrolls by itself, its head scrolling away
 * with the page (R-UI-215, Q-UI-1110), sortable headers
 * (`aria-sort`, a real button per sortable column), a help sign per column that needs one (`<quader-help>`, R-UI-267; where the rows
 * stack, the column's name and its sign stand in the row above the cards, beside the sort buttons, R-UI-300),
 * and the four states: loading, error (with retry), empty and filled, plus the "Load more" button of
 * cursor lists (R-UI-006). The rows are the screen's own `<tr>` elements, projected into the body, so
 * links, badges and actions stay in the screen's template.
 *
 * Sorting is a request, not a reordering: the table emits `sortChange` and the screen restarts its
 * list with the sort the API understands. A column is `sortable` only where that is true.
 *
 * Tables stacked on one page whose columns are the same, or agree at the start, name one `group` and share those column lines
 * (R-UI-277, `TableGroups`).
 *
 * A pair of columns (`TableColumn.pair`, Q-UI-1708: a list's **Vulnerabilities** and **Malware scan**) stands apart where the table has
 * the room and joined in one column (**Security**) where it has not. The rows carry the cells of both forms, and a cell across the row
 * (`data-row-span`) spans the columns shown.
 */
@Component({
  selector: 'quader-data-table',
  imports: [Help, ErrorNotice, EmptyState, Loading, Busy],
  template: `
    @if (error(); as e) {
      <quader-error-notice [error]="e" [text]="errorText()" (retry)="retry.emit()" />
    }
    @if (!loaded() || (loading() && empty())) {
      <!-- A list read again after its failure keeps the notice in place and shows no "Loading." under it (R-UI-216). A list that
           reads the answer to a new question shows the load, never the empty sentence of the question before (R-UI-217, Q-UI-1234). -->
      @if (loading() && !error()) {
        <quader-loading class="table-status" size="page">{{ loadingText() }}</quader-loading>
      }
    } @else if (empty()) {
      <quader-empty-state [text]="emptyText()"><ng-content select="[emptyAction]" /></quader-empty-state>
    } @else {
      <div class="table-width" aria-hidden="true"></div>
      <!-- The names a stacked row labels its fields with, measured for the width of its column of names (R-UI-174, Q-UI-1050). -->
      <div class="stack-names" aria-hidden="true"></div>
      <!-- The widest relative times of the language, measured for the least width of a column of times (Q-UI-1069). -->
      <div class="time-widths" aria-hidden="true"></div>
      <!-- The widest stamps of the reader's form, today's and a day's, measured in a column's font for its least width (Q-UI-2145). -->
      <div class="stamp-widths" aria-hidden="true"></div>
      <div class="table-frame">
        <div class="table-scroll">
          <!-- The roles stand explicitly (Q-UI-2314): a stacked list lays its rows out as cards, and an engine that takes a table's roles
               from its display would read the cards as text. -->
          <table class="data" role="table">
            <caption [id]="captionId" class="visually-hidden">
              {{ caption() }}
            </caption>
            <thead role="rowgroup">
              <tr role="row">
                @for (c of columns(); track c.id + ':' + (c.pair ?? '')) {
                  <th scope="col" role="columnheader" [attr.data-pair]="c.pair ?? null" [class.explains]="!!c.help && !c.hideLabel" [class.num]="c.numeric" [class.end]="c.end" [class.narrow-drop]="c.narrow" [class.wrap-label]="wraps(c)" [attr.aria-sort]="ariaSort(c)" [style.min-inline-size]="c.width" [style.inline-size]="kept(c)">
                    <span class="th-inner">
                      @if (c.sortable && wraps(c)) {
                        <!-- A sortable header that may wrap (Q-UI-1666): the label wraps inside its button, its last word and the
                             arrow joined (th-join, Q-UI-2583); the help sign after the button stands
                             beside the arrow (_list-screens.scss). -->
                        <button type="button" class="th-sort" (click)="toggle(c)">
                          <span class="th-text">{{ c.label }}<span class="th-join"><span class="th-wj" aria-hidden="true"></span><span class="material-icons th-arrow" aria-hidden="true" [class.sorted]="isSorted(c)">{{ arrow(c) }}</span></span></span>
                        </button>
                      } @else if (c.sortable) {
                        <!-- A sortable header whose label is for assistive technology only: the arrow alone. -->
                        <button type="button" class="th-sort" (click)="toggle(c)">
                          <span class="visually-hidden">{{ c.label }}</span>
                          <span class="material-icons th-arrow" aria-hidden="true" [class.sorted]="isSorted(c)">{{ arrow(c) }}</span>
                        </button>
                      } @else if (wraps(c)) {
                        <!-- A header that may wrap (Q-UI-1666): its last word and the help sign never part (th-join, Q-UI-2583),
                             so the sign stands after the last word and the least width is the longest word or the last word with the
                             sign. -->
                        <span class="th-label"><span>{{ c.label }}</span>@if (c.help) {<span class="th-join"><span class="th-wj" aria-hidden="true"></span><quader-help [text]="c.help" [about]="c.label" [column]="true" /></span>}</span>
                      } @else {
                        <span [class.visually-hidden]="c.hideLabel">{{ c.label }}</span>
                      }
                      @if (c.help && (c.sortable || !wraps(c))) {
                        <quader-help [text]="c.help" [about]="c.label" [column]="true" />
                      }
                    </span>
                  </th>
                }
              </tr>
            </thead>
            <tbody role="rowgroup">
              <ng-content />
            </tbody>
          </table>
        </div>
      </div>
      @if (withMore()) {
        <p class="table-more">
          <button class="btn btn-default"
            type="button"
            [disabled]="loading()"
            [quaderBusy]="loading()"
            (click)="more.emit()"
            i18n="@@list.load-more"
          >
            Load more
          </button>
        </p>
      }
    }
  `,
  host: {
    class: 'quader-data-table',
    '[class.narrow-early]': 'narrowBelow() === "80rem"',
    '[class.stack]': 'stack()',
    '[class.stacked-elsewhere]': 'stackedElsewhere()',
    '[class.fact-cards]': 'factCards()',
    '[class.with-more]': 'withMore()',
    '[attr.data-table-group]': 'group()',
    '[style.--quader-card-least]': 'leastCard()',
  },
})
export class DataTable<K extends string = string> {
  /** Accessible name of the table (rendered as a visually hidden caption). */
  readonly caption = input.required<string>();
  readonly columns = input.required<readonly SortableColumn<K>[]>();
  readonly sort = input<TableSort<K> | null>(null);

  /** True once the first answer has arrived. */
  readonly loaded = input(true);
  /**
   * True while a request is running. Before `loaded`, or while the list is empty, it shows the load in the table's place (a new
   * question: another search, filter, level or sort); with rows shown it is **Load more**'s, which shows its spinner where the rows
   * arrive (R-UI-217). A live view's read again (R-UI-213) does not set it. `loaded` says that the rows shown answer the question
   * the screen asks now: a screen that keeps the rows of the question before while it reads a new one sets it false.
   */
  readonly loading = input(false);
  /** What loads, in a sentence ("Loading the members."); "Loading." where the screen knows no more. */
  readonly loadingText = input($localize`:@@table.loading:Loading.`);
  readonly error = input<ApiError | null>(null);
  /** The sentence of the error in place of its code's, where the screen knows more (`ErrorNotice.text`); null says the code's. */
  readonly errorText = input<string | null>(null);
  readonly empty = input(false);
  readonly emptyText = input($localize`:@@table.empty:Nothing to show.`);
  readonly hasMore = input(false);
  /** **Load more** stands under the rows. */
  protected readonly withMore = computed(() => this.hasMore() && this.loaded() && !this.empty());

  readonly sortChange = output<TableSort<K>>();
  readonly more = output<void>();
  readonly retry = output<void>();

  /**
   * Where its columns do not fit, the list shows each row as a block (R-UI-174, Q-UI-680); a list whose rows cannot be read so
   * turns it off.
   */
  readonly stack = input(true);
  /**
   * Where the rows stack, the screen shows them in a form of its own (the upstream registries' cards, Q-UI-2271): the table keeps them
   * for its measurement alone and shows no frame while `stacked`, and the screen's form beside it follows that class, so both switch in
   * one style change and nothing is measured twice.
   */
  readonly stackedElsewhere = input(false);
  /**
   * The list's width below which the columns marked `narrow` give way: 64 rem (Q-UI-308), or 80 rem for a list whose every column
   * is a figure with a sortable header, which holds seven columns only from there (the usage overview, Q-UI-760).
   */
  readonly narrowBelow = input<'64rem' | '80rem'>('64rem');
  /**
   * The least width of a card where the rows stack (Q-UI-2311): 20 rem, or more for a list whose fields hold sentences, which a card of
   * 20 rem breaks over many lines (the jobs' **Result**, Q-UI-43620). A card is never wider than the list.
   */
  readonly leastCard = input<'20rem' | '28rem'>('20rem');
  /**
   * The group of tables this one shares its column lines with (R-UI-277): the tables of the same columns stacked on one page (one per
   * role, per pool, per kind, per part) name the same group, and each column gets the same width in all of them, so it starts at the
   * same place in each. Tables of the group whose columns differ share the leading columns they all agree on, two at least.
   */
  readonly group = input<string | null>(null);

  /** Its stacked rows are compact cards (R-UI-292): a column is a `fact`, so its cards have a line of facts and their actions in the corner. */
  protected readonly factCards = computed(() => this.columns().some((c) => c.fact));

  protected readonly captionId = `quader-table-${nextTableId++}`;
  private readonly locale = inject(LOCALE_ID);
  private readonly groups = inject(TableGroups);
  /** The key of the group this table reported to last, until it leaves it. */
  private joined: string | null = null;
  /** The columns of stamps (Q-UI-2145), each with a stamp of its cells, whose font the column's least width is measured in. */
  private stamps = new Map<number, HTMLTimeElement>();

  /**
   * In a list with a column that prefers the room, every other column with a declared width keeps it (the header cell gets it as its
   * size, not only as its least, Q-UI-330). The preferring column's size is measured (`measure`, Q-UI-1660): it takes what the others
   * leave at their natural widths, so a short value of theirs stands on one line wherever the list has the room for it.
   */
  protected kept(c: SortableColumn<string>): string | null {
    if (c.prefer || !this.columns().some((x) => x.prefer)) return null;
    return c.width ?? null;
  }

  /** The header wraps (Q-UI-1666): sortable or declared so, and not hidden. */
  protected wraps(c: SortableColumn<string>): boolean {
    return (!!c.wrap || !!c.sortable) && !c.hideLabel;
  }

  constructor() {
    // Each cell carries its column's name for the stacked rows, and an empty value ("–") is marked, so a stacked row leaves its
    // line out. The rows are the screen's, projected: they are labelled after every change of the body.
    const host = inject(ElementRef<HTMLElement>).nativeElement as HTMLElement;
    let observer: MutationObserver | undefined;
    let body: Element | null = null;
    afterRenderEffect(() => {
      this.columns();
      this.group();
      // The body appears with the first answer and goes with an empty list or an error: look for it again then.
      this.loaded();
      this.empty();
      this.error();
      const current = host.querySelector('tbody');
      const changed = (): void => {
        label();
        this.measure(host);
      };
      // The columns are read when the body changes, not when the observer was made: a list whose columns follow its data (a
      // package's versions gain Vulnerabilities with the first grade) named every cell after the column before it.
      const label = (): void => {
        const columns = untracked(() => this.columns());
        const timed = new Set<number>();
        const stamps = new Map<number, HTMLTimeElement>();
        // A column's times are of one part: its first cell that holds a `<time>` decides whether it is a column of stamps.
        const decided = new Set<number>();
        for (const row of Array.from(current?.rows ?? [])) {
          row.setAttribute('role', 'row');
          // The column a cell stands in: a cell that spans several moves those behind it on by as many.
          let at = 0;
          for (const cell of Array.from(row.cells)) {
            const c = columns[at];
            cell.setAttribute('role', cellRole(cell));
            const text = cell.textContent?.trim() ?? '';
            const across = cell.colSpan > 1 || cell.hasAttribute('data-row-span');
            const fact = !!c?.fact && !across && cell.tagName === 'TD';
            const named = c && !across && cell.tagName === 'TD' && !c.hideLabel && c.stackLabel !== false && !fact;
            if (named) cell.setAttribute('data-label', c.label);
            else cell.removeAttribute('data-label');
            // A fact of a card's line of facts (R-UI-292): it stands without its column's name.
            cell.toggleAttribute('data-fact', fact);
            // The form of the pair the cell belongs to (Q-UI-1708): the table hides the cells of the form it does not show.
            if (c?.pair && !across) cell.setAttribute('data-pair', c.pair);
            else cell.removeAttribute('data-pair');
            cell.toggleAttribute('data-empty', cell.tagName === 'TD' && emptyCell(cell, text));
            if (!across && startsWithTime(cell)) timed.add(at);
            const time = across || decided.has(at) ? null : cellTime(cell);
            if (time) {
              decided.add(at);
              if (isStampElement(time)) stamps.set(at, time);
            }
            at += cell.colSpan;
          }
        }
        this.spanRows(host);
        // A column of relative times holds the widest wording of the language (Q-UI-1069): its header is marked, and the wordings are
        // laid out once, hidden, for the measurement.
        const heads = host.querySelectorAll(':scope > .table-frame > .table-scroll > table.data > thead > tr > th');
        heads.forEach((th, i) => th.classList.toggle('time-column', timed.has(i) || stamps.has(i)));
        // A column of stamps holds the widest stamp of the reader's form (Q-UI-2145): the stamps are laid out again when the form or the
        // year changes, and each such column measures them in its own cells' font (`reserveStamps`).
        this.stamps = stamps;
        const stamped = host.querySelector<HTMLElement>(':scope > .stamp-widths');
        const form = `${untracked(() => timeFormat())} ${new Date().getFullYear()}`;
        if (stamped && stamps.size > 0 && stamped.dataset['form'] !== form) {
          stamped.dataset['form'] = form;
          stamped.replaceChildren(
            ...stampWords().map((w) => {
              const span = document.createElement('span');
              span.textContent = w; // shown-text: a time's own wording
              return span;
            }),
          );
        }
        const words = host.querySelector(':scope > .time-widths');
        if (words && timed.size > 0 && words.childElementCount === 0) {
          words.replaceChildren(
            ...relativeTimeWords(this.locale).map((w) => {
              const span = document.createElement('span');
              span.textContent = w; // shown-text: a time's own wording
              return span;
            }),
          );
        }
      };
      changed();
      if (current !== body && typeof MutationObserver !== 'undefined') {
        observer?.disconnect();
        body = current;
        if (current) {
          observer = new MutationObserver(changed);
          observer.observe(current, { childList: true, subtree: true, characterData: true });
        }
      }
      // The list's width: an element of no height across the table. Only a change of its width is a reason to measure; the change
      // of the frame's height that the stacking makes is not. Nothing puts a scrollbar beside the rows (R-UI-215), so the ruler's
      // width is the room's. The measurement waits for the next frame: a change of the layout inside the observer's callback would
      // start a second round of every observer of the page ("ResizeObserver loop completed with undelivered notifications").
      const ruler = host.querySelector('.table-width');
      if (ruler !== measured && typeof ResizeObserver !== 'undefined') {
        resized?.disconnect();
        measured = ruler;
        if (ruler) {
          let last = -1;
          resized = new ResizeObserver((entries) => {
            const width = entries[entries.length - 1]?.contentRect.width ?? -1;
            if (width === last) return;
            last = width;
            cancelAnimationFrame(frame);
            frame = requestAnimationFrame(() => this.measure(host));
          });
          resized.observe(ruler);
        }
      }
    });
    let measured: Element | null = null;
    let resized: ResizeObserver | undefined;
    let frame = 0;
    // A list around this one that stacks or stops stacking (below) asks it to measure again: its blocks' rules reach this list's rows.
    const again = (): void => this.measure(host);
    host.addEventListener(REMEASURE, again);
    // A web font that arrives late changes every column's width, and the width of the room does not change with it: every font that
    // finishes loading measures again, also one whose load began after the table was drawn. The icons' font, late, left a header's
    // icons as their names in the fallback font, and the widths the table set for that header stayed (a column of 75 px too many
    // beside a project's name in two lines, `namespace-oci-deep` at 1,024 px, Test and Release 49082680793).
    const fonts = typeof document !== 'undefined' ? document.fonts : undefined;
    void fonts?.ready.then(again);
    fonts?.addEventListener?.('loadingdone', again);
    // What follows the list in its element, and **Load more**, change without a measurement.
    afterEveryRender(() => markEnd(host));
    inject(DestroyRef).onDestroy(() => {
      host.parentElement?.classList.remove('ends-stacked');
      observer?.disconnect();
      resized?.disconnect();
      host.removeEventListener(REMEASURE, again);
      fonts?.removeEventListener?.('loadingdone', again);
      if (frame) cancelAnimationFrame(frame);
      if (this.joined !== null) this.groups.leave(this.joined, this);
    });
  }

  /**
   * Each column of stamps is at least as wide as the widest stamp of the reader's form, today's ("Today 23:49") or a day's ("14.12.2026
   * 23:49"), in its cells' font (a row's header is bold), so the list keeps its form when its stamps turn into dates at midnight
   * (Q-UI-2145). The width is the header's own `--quader-time-width`, which the stylesheet's least of a column of times reads. Called
   * with the rows as a table.
   */
  private reserveStamps(host: HTMLElement): void {
    const words = host.querySelector<HTMLElement>(':scope > .stamp-widths');
    const heads = host.querySelectorAll<HTMLElement>(':scope > .table-frame > .table-scroll > table.data > thead > tr > th');
    heads.forEach((th, i) => {
      const stamp = this.stamps.get(i);
      if (!stamp?.isConnected || !words || words.childElementCount === 0) {
        th.style.removeProperty('--quader-time-width');
        return;
      }
      const font = getComputedStyle(stamp);
      words.style.fontFamily = font.fontFamily;
      words.style.fontSize = font.fontSize;
      words.style.fontWeight = font.fontWeight;
      th.style.setProperty('--quader-time-width', `${Math.ceil(words.getBoundingClientRect().width)}px`);
    });
  }

  /**
   * Stacks the rows where the columns do not fit (R-UI-174, Q-UI-680): the table at its least width, which is each column's
   * declared least width (`width`) or its longest word, and a column that never breaks at its whole value, against the room of
   * its room. The table is measured as a table, so a stacked one is taken
   * out of its blocks for the measurement and back in the same task; nothing is painted between.
   */
  private measure(host: HTMLElement): void {
    // The least width of a column of times, before the table is measured with it (Q-UI-1069).
    const times = host.querySelector<HTMLElement>(':scope > .time-widths');
    if (times && times.childElementCount > 0) host.style.setProperty('--quader-time-width', `${Math.ceil(times.getBoundingClientRect().width)}px`);
    // Measured as a table, with the class off: a table whose stacked rows the screen shows elsewhere has no frame while stacked
    // (`stackedElsewhere`, Q-UI-2271), and its room is read only with the frame laid out. Given back in the same task.
    const was = asTable(host);
    this.reserveStamps(host);
    const table = host.querySelector<HTMLElement>('table.data');
    const region = host.querySelector<HTMLElement>('.table-scroll');
    // A table that shows no rows or is not laid out (a closed section, a tab not shown), or whose group changed, leaves the group it was
    // in (R-UI-277): its room would narrow the others'. It measures again when its width comes back.
    const laidOut = !!table && !!region && region.getBoundingClientRect().width > 0;
    const key = laidOut ? this.groupKey() : null;
    if (this.joined !== null && this.joined !== key) {
      this.groups.leave(this.joined, this);
      this.joined = null;
    }
    if (!table || !region) {
      standAs(host, false, was);
      return;
    }
    if (!laidOut || key !== null) {
      standAs(host, was, was);
      if (key !== null) this.measureGrouped(host, table, region, key);
      return;
    }
    // The preferring column's header cell, whose size this measurement sets (Q-UI-1660); it is laid out without one first.
    const preferred = untracked(() => this.columns()).findIndex((c) => c.prefer);
    const heads = Array.from(table.querySelectorAll<HTMLElement>(':scope > thead > tr > th'));
    const prefer = preferred >= 0 ? heads[preferred] : undefined;
    if (prefer) prefer.style.inlineSize = '';
    else heads.forEach((th) => (th.style.inlineSize = ''));
    const width = table.style.inlineSize;
    // A pair of columns stands apart where the table has the room for it, joined where it has not (Q-UI-1708): decided first, and the
    // rest of the measurement is the form's it shows.
    this.choosePair(host, table, heads, region.clientWidth);
    this.capLeast(table, heads, region.clientWidth);
    table.style.inlineSize = '0px';
    const need = table.getBoundingClientRect().width;
    const least = prefer?.getBoundingClientRect().width ?? 0;
    const leastOf = heads.map((th) => th.getBoundingClientRect().width);
    const stacked = this.stack() && need > region.clientWidth + 0.5;
    // Without a preferring column, where the natural widths do not fit, the room is shared by a group's rule (R-UI-277): each column
    // keeps its least, the columns that lack least for their widest value get it in full first, the rest goes by what they lack. The
    // browser gives every column the same part of what it lacks, so a short value a few px short stayed in two lines beside a column of
    // long text that took nearly all the rest (a file's name beside its verdict at 1,024 px, an action beside its target at 1,280 px).
    let shared: number[] | null = null;
    if (!prefer && !stacked && heads.length > 1) {
      table.style.inlineSize = 'max-content';
      const columns = leastOf.map((min, i) => ({ min, max: Math.max(min, heads[i]!.getBoundingClientRect().width) }));
      const room = region.clientWidth;
      if (columns.reduce((a, c) => a + c.max, 0) > room + 0.5) shared = groupWidths([{ columns, room }]);
    }
    // The room the others leave: the table at its widest, each column without a declared width at its value's whole length (its
    // max-content) and each with one at that width, the preferring column's own content left out. Where the others and the preferring
    // column's least fit the room, it takes exactly what they leave; where they do not, it keeps its least and the others share the
    // rest as the browser shares it. A column that asks for the whole table (a size of 100%) made every other column its least width:
    // "2 findings · 2 fixable" stood in two lines beside 1,200 px of an image's name and description (owner, 2026-11-28).
    let size = '';
    if (prefer && !stacked) {
      table.style.inlineSize = 'max-content';
      const others = heads.reduce((sum, th, i) => (i === preferred ? sum : sum + th.getBoundingClientRect().width), 0);
      const left = Math.floor(region.clientWidth - others);
      size = `${Math.max(left, Math.ceil(least)) - frameOf(prefer)}px`;
    }
    table.style.inlineSize = width;
    if (prefer) prefer.style.inlineSize = size;
    if (shared) {
      // The last column shown has no width of its own and takes the rest of the table's room from the browser, as in a group (`take`).
      const widths = shared;
      const last = widths.reduce((at, w, i) => (w > 0 ? i : at), -1);
      heads.forEach((th, i) => (th.style.inlineSize = i !== last && widths[i]! > 0 ? `${widths[i]! - frameOf(th)}px` : ''));
    }
    standAs(host, stacked, was);
    this.place(host, region, stacked, was);
  }

  /**
   * A declared least width (`TableColumn.width`) holds no more than the column's widest value (R-UI-173): the header cell's least becomes
   * the smaller of the two, measured with the table at its widest and the declared least widths left out. Room a column declares and no
   * value of it uses is the other columns' to share: the list of every project's repositories, filtered to the project upstream, kept
   * 12 rem for "Upstream" and broke "prometheus-community Off" into two lines beside it (2026-12-15). A table of a group caps each column
   * by its own values, and the group's least is the widest of them (R-UI-277). A list with a preferring column keeps its declared widths as
   * sizes (Q-UI-330), and a column of times keeps the room of the widest time it may show (Q-UI-1069, Q-UI-2145): neither is capped.
   * The cap shares the room of a table that stands as a table; it never makes one that stacks at its declared widths stand as a table: a
   * path that may break anywhere asks for no width of its own, and a WebAssembly artifact's "http_router.wasm" stood broken in a 136 px
   * column at 390 px once its neighbour's least was capped (2026-12-15).
   */
  private capLeast(table: HTMLElement, heads: readonly HTMLElement[], room: number): void {
    const columns = untracked(() => this.columns());
    if (columns.some((c) => c.prefer)) return;
    const declared = heads.map((th, i) => (th.classList.contains('time-column') ? '' : (columns[i]?.width ?? '')));
    if (!declared.some((w) => w !== '')) return;
    heads.forEach((th, i) => {
      if (declared[i]) th.style.minInlineSize = declared[i]!;
    });
    const width = table.style.inlineSize;
    table.style.inlineSize = '0px';
    const stacks = this.stack() && table.getBoundingClientRect().width > room + 0.5;
    table.style.inlineSize = width;
    if (stacks) return;
    heads.forEach((th, i) => {
      if (declared[i]) th.style.minInlineSize = '0px';
    });
    table.style.inlineSize = 'max-content';
    // Read as a table only: a table that stands as blocks keeps its headers in boxes of a pixel, whose width is no column's.
    const asTable = getComputedStyle(table).display === 'table';
    const natural = heads.map((th) => (asTable && getComputedStyle(th).display === 'table-cell' ? th.getBoundingClientRect().width : 0));
    table.style.inlineSize = width;
    heads.forEach((th, i) => {
      if (!declared[i]) return;
      // A hidden column (a pair's other form, a column the narrow list drops) has no width to read: it keeps its declared least.
      const own = Math.ceil(natural[i]!) - frameOf(th);
      th.style.minInlineSize = own > 0 ? `min(${declared[i]}, ${own}px)` : declared[i]!;
    });
  }

  /** The group this table is in (R-UI-277), or null. */
  private groupKey(): string | null {
    return untracked(() => this.group()) || null;
  }

  /**
   * A table of a group measures its columns, each at the table's least width and at its widest, and reports them with their ids to the
   * group, which hands every table of it the shared widths (R-UI-277, `take`). The table is measured as a table and given back its state
   * in the same task, as above; a declared width that a preferring column makes the others keep (`kept`) stays part of the measurement.
   */
  private measureGrouped(host: HTMLElement, table: HTMLElement, region: HTMLElement, key: string): void {
    const columns = untracked(() => this.columns());
    const heads = Array.from(table.querySelectorAll<HTMLElement>(':scope > thead > tr > th'));
    heads.forEach((th, i) => (th.style.inlineSize = this.keptAt(columns, i)));
    const was = asTable(host);
    const wasJoined = host.classList.contains('pair-joined');
    const room = region.clientWidth;
    this.capLeast(table, heads, room);
    const width = table.style.inlineSize;
    const start = region.getBoundingClientRect().left;
    // One form of the table, as the group lays it out (R-UI-277): each column at the table's least width and at its widest.
    const form = (): { need: number; extents: { min: number; max: number }[] } => {
      table.style.inlineSize = '0px';
      const need = table.getBoundingClientRect().width;
      const least = heads.map((th) => th.getBoundingClientRect().width);
      table.style.inlineSize = 'max-content';
      const widest = heads.map((th) => th.getBoundingClientRect().width);
      table.style.inlineSize = width;
      return { need, extents: least.map((min, i) => ({ min, max: widest[i] ?? min })) };
    };
    // A table with a pair of columns measures both of its forms (Q-UI-1708): the group shows the pair apart where every table of it has
    // the room, joined where one has not, so the tables of a group switch together.
    const paired = hasPair(columns);
    let joined: TableExtents | undefined;
    let shown: TableExtents;
    if (paired) {
      this.showPair(host, false);
      const split = form();
      const least = split.extents.map((e) => e.min);
      const widest = split.extents.map((e) => e.max);
      shown = { columns: split.extents, room, start, stacks: splitNeed(columns, split.need, least, widest) > room + 0.5 };
      this.showPair(host, true);
      const together = form();
      joined = { columns: together.extents, room, start, stacks: this.stack() && together.need > room + 0.5 };
      this.showPair(host, wasJoined);
    } else {
      host.classList.remove('pair-joined');
      const one = form();
      // Whether its own columns fit (R-UI-174); the group stacks all its tables where one does not (R-UI-277, TableGroups).
      shown = { columns: one.extents, room, start, stacks: this.stack() && one.need > room + 0.5 };
    }
    standAs(host, was, was);
    this.joined = key;
    this.groups.report(
      key,
      this,
      {
        ids: columns.map((c) => c.id),
        // The page's panel keeps its scrollbar's room whether it scrolls or not (R-UI-215): the room does not change when it starts to.
        extents: shown,
        joined,
        prefer: columns.findIndex((c) => c.prefer),
      },
      (widths, at, scope, together) => this.take(host, widths, at, scope, together),
    );
  }

  /**
   * Shows the pair of columns apart or joined where the table has one (Q-UI-1708): apart where it fits with the pair's two columns at their
   * natural widths and every other column at its least (`splitNeed`), joined where it does not. The table is measured as a table and
   * given its width back in the same task.
   */
  private choosePair(host: HTMLElement, table: HTMLElement, heads: readonly HTMLElement[], room: number): void {
    const columns = untracked(() => this.columns());
    this.showPair(host, false);
    if (!hasPair(columns)) return;
    const width = table.style.inlineSize;
    table.style.inlineSize = '0px';
    const need = table.getBoundingClientRect().width;
    const least = heads.map((th) => th.getBoundingClientRect().width);
    table.style.inlineSize = 'max-content';
    const widest = heads.map((th) => th.getBoundingClientRect().width);
    table.style.inlineSize = width;
    this.showPair(host, splitNeed(columns, need, least, widest) > room + 0.5);
  }

  /** The form of the pair shown (Q-UI-1708): the cells of the other form are hidden by `pair-joined`, and a cell across the row spans the rest. */
  private showPair(host: HTMLElement, joined: boolean): void {
    host.classList.toggle('pair-joined', joined && hasPair(untracked(() => this.columns())));
    this.spanRows(host);
  }

  /** A cell across its row (`data-row-span`: the versions opened under a package's row) spans the columns the table shows. */
  private spanRows(host: HTMLElement): void {
    const cells = host.querySelectorAll<HTMLTableCellElement>(':scope > .table-frame > .table-scroll > table.data > tbody > tr > td[data-row-span]');
    if (cells.length === 0) return;
    const span = shownColumns(
      untracked(() => this.columns()),
      host.classList.contains('pair-joined'),
    );
    cells.forEach((cell) => {
      if (cell.colSpan !== span) cell.colSpan = span;
    });
  }

  /**
   * The group's widths, applied to this table's header cells (R-UI-277): each column the group shares at the same width in every table
   * of it, so the column starts at the same place in each. Null where this table's own columns do not fit: its rows stack. A table whose
   * group could not share its lines over all its tables without stacking one that fits says how far it shares them: only with the
   * tables of its own columns (`data-lines-columns`), or with none (`data-lines-own`).
   */
  private take(host: HTMLElement, widths: readonly number[] | null, start: number, scope: LineScope, joined: boolean): void {
    const table = host.querySelector<HTMLElement>('table.data');
    const region = host.querySelector<HTMLElement>('.table-scroll');
    if (!table || !region) return;
    // The group's form of the pair (Q-UI-1708), before its widths: they are that form's.
    this.showPair(host, joined);
    const columns = untracked(() => this.columns());
    const heads = Array.from(table.querySelectorAll<HTMLElement>(':scope > thead > tr > th'));
    const stacked = this.stack() && widths === null;
    host.toggleAttribute('data-lines-own', scope === 'table' && !stacked);
    host.toggleAttribute('data-lines-columns', scope === 'columns' && !stacked);
    const shared = widths !== null && !stacked && widths.length === heads.length ? [...widths] : null;
    // A table that starts right of the group's start (in an indented section) has its first column narrower by its indent.
    if (shared && shared.length > 0) shared[0] = shared[0]! - Math.max(0, region.getBoundingClientRect().left - start);
    // A table with more room than the group's (the group's is its narrowest) gives the rest to its last column shown, which has no width
    // of its own: the browser gives it the table's rest whatever room the table has when it is laid out. A rest counted in px from the
    // room at the moment of the share went stale where the room changed and no share reached the table again: the browser spread the
    // 15 px of a scrollbar gone over every column of one list, and its Connection stood 3 px right of the other list's (Settings ›
    // Storage at 1,440 px, CI runs 46723817100, 46729178549, 46731751632).
    const last = shared ? shared.reduce((at, w, i) => (w > 0 ? i : at), -1) : -1;
    heads.forEach((th, i) => {
      const w = shared?.[i] ?? 0;
      th.style.inlineSize = i === last ? '' : w > 0 ? `${w - frameOf(th)}px` : this.keptAt(columns, i);
    });
    const was = host.classList.contains('stacked');
    standAs(host, stacked, was);
    this.place(host, region, stacked, was);
  }

  /** The size the template binds to the header cell of column `i` (`kept`), as a style value. */
  private keptAt(columns: readonly SortableColumn<string>[], i: number): string {
    const c = columns[i];
    return (c && this.kept(c)) ?? '';
  }

  /** What follows the decision to stack: the width of a stacked row's column of names, and the lists inside the rows measured again. */
  private place(host: HTMLElement, region: HTMLElement, stacked: boolean, was: boolean): void {
    if (!this.stack()) return;
    // A stacked row is a grid of names and values (Q-UI-1050): the column of names is as wide as the longest name its rows show, the
    // same in every row, so a field stands at the same place in each, and at most two fifths of a card (Q-UI-2311), so a long name wraps
    // before the values lose their room; but never narrower than the longest word of the names, so a name wraps between its words and
    // never inside one (Q-UI-1068: "Veröffentli" / "cht"). The names are measured as a hidden list of the same text, on one line and at
    // its least width; the row's own name (its `th`) stands on the first line and is none of them. The width is a length, not a share in
    // the stylesheet: a field is a table of two cells, and a table's cell takes a width with a percentage in a calculation as no width
    // at all. A list inside a stacked list (a package's versions opened under its card) stands as cards by that list's
    // rules without being stacked itself, and measures its own names: the outer list's column is for the outer list's names.
    const names = host.querySelector<HTMLElement>(':scope > .stack-names');
    const blocks = stacked || host.parentElement?.closest('.quader-data-table.stacked') != null;
    if (blocks && names) {
      // Not the names of the pair's form the table does not show (Q-UI-1708): its cells are hidden.
      const hidden = host.classList.contains('pair-joined') ? 'split' : 'joined';
      const cells = host.querySelectorAll(`:scope > .table-frame > .table-scroll > table.data > tbody > tr > td[data-label]:not([data-pair='${hidden}'])`);
      const labels = [...new Set(Array.from(cells, (c) => c.getAttribute('data-label') ?? ''))];
      names.replaceChildren(
        ...labels.map((l) => {
          const span = document.createElement('span');
          span.textContent = l; // shown-text: a column's name, Quader's own
          return span;
        }),
      );
      const longest = Math.ceil(names.getBoundingClientRect().width);
      names.style.whiteSpace = 'normal';
      names.style.inlineSize = 'min-content';
      const word = Math.ceil(names.getBoundingClientRect().width);
      names.removeAttribute('style');
      host.style.setProperty('--quader-stack-names', `${Math.max(word, Math.min(longest, Math.floor(cardWidth(host, region) * 0.4)))}px`);
    }
    if (stacked !== was) {
      for (const inner of Array.from(host.querySelectorAll(':scope > .table-frame .quader-data-table'))) inner.dispatchEvent(new Event(REMEASURE));
    }
  }

  protected readonly sortedId = computed(() => this.sort()?.column ?? null);

  protected isSorted(c: SortableColumn<string>): boolean {
    return this.sortedId() === c.id;
  }

  protected ariaSort(c: SortableColumn<string>): 'ascending' | 'descending' | 'none' | null {
    if (!c.sortable) return null;
    const s = this.sort();
    if (s?.column !== c.id) return 'none';
    return s.direction === 'asc' ? 'ascending' : 'descending';
  }

  protected arrow(c: SortableColumn<string>): string {
    const s = this.sort();
    if (s?.column !== c.id) return 'unfold_more';
    return s.direction === 'asc' ? 'arrow_upward' : 'arrow_downward';
  }

  protected toggle(c: SortableColumn<string>): void {
    const s = this.sort();
    const direction: SortDirection = s?.column === c.id && s.direction === 'asc' ? 'desc' : 'asc';
    this.sortChange.emit({ column: c.id as K, direction });
  }
}
