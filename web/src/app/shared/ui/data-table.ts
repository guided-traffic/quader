import { Component, DestroyRef, ElementRef, LOCALE_ID, afterRenderEffect, computed, inject, input, output, untracked } from '@angular/core';
import { relativeTimeWords } from '../../features/packages/format-time';
import { Help } from './help';
import { ApiError } from '../../api/problem';
import { ErrorNotice } from '../error-notice';
import { EmptyState } from './empty-state';
import { Loading } from './loading';
import { Busy } from './busy';
import { LineScope, TableGroups, groupWidths } from './table-group';

/** One column of a `<quader-data-table>`. The label is the translated header text. */
export interface TableColumn {
  readonly id: string;
  readonly label: string;
  /** Explains the column for every row (Q-UI-1500); shown as the help sign (`<quader-help>`, R-UI-267) after the label. */
  readonly help?: string;
  /** Only where the API (or a complete client-side list) can really sort by this column. */
  readonly sortable?: boolean;
  /** Right-aligned figures. */
  readonly numeric?: boolean;
  /** The header text stays for assistive technology only (checkbox and action columns). */
  readonly hideLabel?: boolean;
  /** The column's least width (a CSS length), from the list's budget (Q-UI-308): the header cell carries it. It must hold the header's label. */
  readonly width?: string;
  /**
   * The header may wrap between its words and after a hyphen, its help sign after the last word: a label longer than every value under
   * it ("Malware scan" over "Checked") is then not the column's least width, which is its longest word or its last word with the sign
   * (Q-UI-1666). It wraps only where the list has no room for it on one line. A sortable header keeps one line: its label and its arrow
   * are one button.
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
   * The column gives its room to the others below 64 rem of the list's width (Q-UI-308, UI-A-30): its header and the list's cells
   * marked `narrow-drop` are hidden there.
   */
  readonly narrow?: boolean;
}

export type SortDirection = 'asc' | 'desc';

/** A cell without a value: empty, a bare "–", or only `<quader-no-value>` (Q-UI-561). */
function emptyCell(cell: HTMLTableCellElement, text: string): boolean {
  if (cell.children.length === 0) return text === '' || text === '–';
  return cell.children.length === 1 && cell.firstElementChild?.tagName === 'QUADER-NO-VALUE';
}

/**
 * A cell whose value starts with a relative time (`<quader-time-ago>`, maybe with a badge or a line under it): its column is a column
 * of times (Q-UI-1069). A time inside a sentence ("Created 3 days ago") is not.
 */
function startsWithTime(cell: HTMLTableCellElement): boolean {
  for (let n = cell.firstChild; n; n = n.nextSibling) {
    if (n.nodeType === Node.TEXT_NODE) {
      if (/\S/.test(n.nodeValue ?? '')) return false;
    } else if (n.nodeType === Node.ELEMENT_NODE) {
      return (n as Element).tagName === 'QUADER-TIME-AGO';
    }
  }
  return false;
}

/** A cell's padding and border across the line: what lies between its border box (measured) and its size (set). */
function frameOf(cell: HTMLElement): number {
  const style = getComputedStyle(cell);
  const edges = ['paddingInlineStart', 'paddingInlineEnd', 'borderInlineStartWidth', 'borderInlineEndWidth'] as const;
  return edges.reduce((sum, p) => sum + (parseFloat(style[p]) || 0), 0);
}

/**
 * The room the page's scrollbar takes from a table's room when the page is longer than its panel, while it is not (R-UI-277): 0 where
 * the panel shows its scrollbar or reserves its gutter (the renders' grown window, render.spec.ts), or where scrollbars lie over the
 * content and take no room. A group shares its lines in the room its
 * tables have with the scrollbar, whether it shows or not: shared at one room and not at a room a scrollbar narrower, the lines changed
 * the page's height, and at a window as high as the page the scrollbar came and went every few frames, the lines with it (Settings ›
 * Storage, System status, 2026-12-01).
 */
function scrollbarToCome(host: HTMLElement): number {
  const panel = host.closest('main');
  if (!panel) return 0;
  // The room is taken already where the panel shows its scrollbar or reserves its gutter.
  const style = getComputedStyle(panel);
  const taken = panel.offsetWidth - panel.clientWidth - (parseFloat(style.borderLeftWidth) || 0) - (parseFloat(style.borderRightWidth) || 0);
  if (taken >= 1) return 0;
  const probe = document.createElement('div');
  probe.style.cssText = 'position:absolute;visibility:hidden;overflow-y:scroll;inline-size:100px;block-size:10px';
  panel.appendChild(probe);
  const room = Math.max(0, probe.offsetWidth - probe.clientWidth);
  probe.remove();
  return room;
}

/** The active sort: one column and a direction. */
export interface TableSort {
  readonly column: string;
  readonly direction: SortDirection;
}

let nextTableId = 1;

/** The event a list sends the lists inside its rows when it stacks or stops stacking: they measure again. */
const REMEASURE = 'quader-remeasure';

/**
 * The data table of every list screen (R-UI-020, R-UI-024 to R-UI-027, R-UI-030, R-UI-037, R-UI-006).
 * It owns the frame: a table named by its caption that grows the page and never scrolls by itself, its head scrolling away
 * with the page (R-UI-215, Q-UI-1110), sortable headers
 * (`aria-sort`, a real button per sortable column), a help sign per column that needs one (`<quader-help>`, R-UI-267),
 * and the four states: loading, error (with retry), empty and filled, plus the "Load more" button of
 * cursor lists (R-UI-006). The rows are the screen's own `<tr>` elements, projected into the body, so
 * links, badges and actions stay in the screen's template.
 *
 * Sorting is a request, not a reordering: the table emits `sortChange` and the screen restarts its
 * list with the sort the API understands. A column is `sortable` only where that is true.
 *
 * Tables stacked on one page whose columns are the same, or agree at the start, name one `group` and share those column lines
 * (R-UI-277, `TableGroups`).
 */
@Component({
  selector: 'quader-data-table',
  imports: [Help, ErrorNotice, EmptyState, Loading, Busy],
  template: `
    @if (error(); as e) {
      <quader-error-notice [error]="e" (retry)="retry.emit()" />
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
      <div class="table-frame">
        <div class="table-scroll">
          <table class="data">
            <caption [id]="captionId" class="visually-hidden">
              {{ caption() }}
            </caption>
            <thead>
              <tr>
                @for (c of columns(); track c.id) {
                  <th scope="col" [class.num]="c.numeric" [class.narrow-drop]="c.narrow" [class.wrap-label]="wraps(c)" [attr.aria-sort]="ariaSort(c)" [style.min-inline-size]="c.width" [style.inline-size]="kept(c)">
                    <span class="th-inner">
                      @if (c.sortable) {
                        <button type="button" class="th-sort" (click)="toggle(c)">
                          <span [class.visually-hidden]="c.hideLabel">{{ c.label }}</span>
                          <span class="material-icons th-arrow" aria-hidden="true" [class.sorted]="isSorted(c)">{{ arrow(c) }}</span>
                        </button>
                      } @else if (wraps(c)) {
                        <!-- A header that may wrap (Q-UI-1666): its last word and the help sign never part, so the sign stands after
                             the last word and the least width is the longest word or the last word with the sign. -->
                        @let parts = labelParts(c.label);
                        <span class="th-label">{{ parts[0] }}<span class="th-last"><span>{{ parts[1] }}</span>@if (c.help) {<quader-help [text]="c.help" [about]="c.label" [column]="true" />}</span></span>
                      } @else {
                        <span [class.visually-hidden]="c.hideLabel">{{ c.label }}</span>
                      }
                      @if (c.help && !wraps(c)) {
                        <quader-help [text]="c.help" [about]="c.label" [column]="true" />
                      }
                    </span>
                  </th>
                }
              </tr>
            </thead>
            <tbody>
              <ng-content />
            </tbody>
          </table>
        </div>
      </div>
      @if (hasMore()) {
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
    '[attr.data-table-group]': 'group()',
  },
})
export class DataTable {
  /** Accessible name of the table (rendered as a visually hidden caption). */
  readonly caption = input.required<string>();
  readonly columns = input.required<readonly TableColumn[]>();
  readonly sort = input<TableSort | null>(null);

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
  readonly empty = input(false);
  readonly emptyText = input($localize`:@@table.empty:Nothing to show.`);
  readonly hasMore = input(false);

  readonly sortChange = output<TableSort>();
  readonly more = output<void>();
  readonly retry = output<void>();

  /**
   * Where its columns do not fit, the list shows each row as a block (R-UI-174, Q-UI-680); a list whose rows cannot be read so
   * turns it off.
   */
  readonly stack = input(true);
  /**
   * The list's width below which the columns marked `narrow` give way: 64 rem (Q-UI-308), or 80 rem for a list whose every column
   * is a figure with a sortable header, which holds seven columns only from there (the usage overview, Q-UI-760).
   */
  readonly narrowBelow = input<'64rem' | '80rem'>('64rem');
  /**
   * The group of tables this one shares its column lines with (R-UI-277): the tables of the same columns stacked on one page (one per
   * role, per pool, per kind, per part) name the same group, and each column gets the same width in all of them, so it starts at the
   * same place in each. Tables of the group whose columns differ share the leading columns they all agree on, two at least.
   */
  readonly group = input<string | null>(null);

  protected readonly captionId = `quader-table-${nextTableId++}`;
  private readonly locale = inject(LOCALE_ID);
  private readonly groups = inject(TableGroups);
  /** The key of the group this table reported to last, until it leaves it. */
  private joined: string | null = null;

  /**
   * In a list with a column that prefers the room, every other column with a declared width keeps it (the header cell gets it as its
   * size, not only as its least, Q-UI-330). The preferring column's size is measured (`measure`, Q-UI-1660): it takes what the others
   * leave at their natural widths, so a short value of theirs stands on one line wherever the list has the room for it.
   */
  protected kept(c: TableColumn): string | null {
    if (c.prefer || !this.columns().some((x) => x.prefer)) return null;
    return c.width ?? null;
  }

  /** The header wraps (Q-UI-1666): declared so, and neither sortable (its label and arrow are one button) nor hidden. */
  protected wraps(c: TableColumn): boolean {
    return !!c.wrap && !c.sortable && !c.hideLabel;
  }

  /** A label as what goes before its last word, with the space or hyphen after which it breaks, and its last word. */
  protected labelParts(label: string): readonly [string, string] {
    const at = Math.max(label.lastIndexOf(' '), label.lastIndexOf('-'));
    return [label.slice(0, at + 1), label.slice(at + 1)];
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
        for (const row of Array.from(current?.rows ?? [])) {
          Array.from(row.cells).forEach((cell, i) => {
            const c = columns[i];
            const text = cell.textContent?.trim() ?? '';
            const named = c && cell.colSpan === 1 && cell.tagName === 'TD' && !c.hideLabel && c.stackLabel !== false;
            if (named) cell.setAttribute('data-label', c.label);
            else cell.removeAttribute('data-label');
            cell.toggleAttribute('data-empty', cell.tagName === 'TD' && emptyCell(cell, text));
            if (cell.colSpan === 1 && startsWithTime(cell)) timed.add(i);
          });
        }
        // A column of relative times holds the widest wording of the language (Q-UI-1069): its header is marked, and the wordings are
        // laid out once, hidden, for the measurement.
        const heads = host.querySelectorAll(':scope > .table-frame > .table-scroll > table.data > thead > tr > th');
        heads.forEach((th, i) => th.classList.toggle('time-column', timed.has(i)));
        const words = host.querySelector(':scope > .time-widths');
        if (words && timed.size > 0 && words.childElementCount === 0) {
          words.replaceChildren(
            ...relativeTimeWords(this.locale).map((w) => {
              const span = document.createElement('span');
              span.textContent = w;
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
    // A web font that arrives late changes every column's width.
    void document.fonts?.ready.then(() => this.measure(host));
    // A list around this one that stacks or stops stacking (below) asks it to measure again: its blocks' rules reach this list's rows.
    const again = (): void => this.measure(host);
    host.addEventListener(REMEASURE, again);
    inject(DestroyRef).onDestroy(() => {
      observer?.disconnect();
      resized?.disconnect();
      host.removeEventListener(REMEASURE, again);
      if (frame) cancelAnimationFrame(frame);
      if (this.joined !== null) this.groups.leave(this.joined, this);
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
      host.classList.remove('stacked');
      return;
    }
    if (region.getBoundingClientRect().width === 0) return;
    if (key !== null) {
      this.measureGrouped(host, table, region, key);
      return;
    }
    // The preferring column's header cell, whose size this measurement sets (Q-UI-1660); it is laid out without one first.
    const preferred = untracked(() => this.columns()).findIndex((c) => c.prefer);
    const heads = Array.from(table.querySelectorAll<HTMLElement>(':scope > thead > tr > th'));
    const prefer = preferred >= 0 ? heads[preferred] : undefined;
    if (prefer) prefer.style.inlineSize = '';
    else heads.forEach((th) => (th.style.inlineSize = ''));
    const was = host.classList.contains('stacked');
    host.classList.remove('stacked');
    const width = table.style.inlineSize;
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
      // The room it has: a table alone has no lines to keep, and narrower by a scrollbar that comes it only wraps more, which keeps the
      // scrollbar. Counted with the scrollbar to come, its last column took 15 px no row used while a value beside it broke (the users at
      // 1,024 px).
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
    host.classList.toggle('stacked', stacked);
    this.place(host, region, stacked, was);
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
    const was = host.classList.contains('stacked');
    host.classList.remove('stacked');
    const width = table.style.inlineSize;
    table.style.inlineSize = '0px';
    const need = table.getBoundingClientRect().width;
    const least = heads.map((th) => th.getBoundingClientRect().width);
    table.style.inlineSize = 'max-content';
    const widest = heads.map((th) => th.getBoundingClientRect().width);
    table.style.inlineSize = width;
    host.classList.toggle('stacked', was);
    this.joined = key;
    this.groups.report(
      key,
      this,
      {
        ids: columns.map((c) => c.id),
        extents: {
          columns: least.map((min, i) => ({ min, max: widest[i] ?? min })),
          // The room with the page's scrollbar (`scrollbarToCome`); a table that has more takes the rest in its last column (`take`).
          room: region.clientWidth - scrollbarToCome(host),
          own: region.clientWidth,
          start: region.getBoundingClientRect().left,
          // A table stacks by its own columns (R-UI-174), never because another table of its group needs more room.
          stacks: this.stack() && need > region.clientWidth + 0.5,
        },
        prefer: columns.findIndex((c) => c.prefer),
      },
      (widths, start, scope) => this.take(host, widths, start, scope),
    );
  }

  /**
   * The group's widths, applied to this table's header cells (R-UI-277): each column the group shares at the same width in every table
   * of it, so the column starts at the same place in each. Null where this table's own columns do not fit: its rows stack. A table whose
   * group could not share its lines over all its tables without stacking one that fits says how far it shares them: only with the
   * tables of its own columns (`data-lines-columns`), or with none (`data-lines-own`).
   */
  private take(host: HTMLElement, widths: readonly number[] | null, start: number, scope: LineScope): void {
    const table = host.querySelector<HTMLElement>('table.data');
    const region = host.querySelector<HTMLElement>('.table-scroll');
    if (!table || !region) return;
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
    host.classList.toggle('stacked', stacked);
    this.place(host, region, stacked, was);
  }

  /** The size the template binds to the header cell of column `i` (`kept`), as a style value. */
  private keptAt(columns: readonly TableColumn[], i: number): string {
    const c = columns[i];
    return (c && this.kept(c)) ?? '';
  }

  /** What follows the decision to stack: the width of a stacked row's column of names, and the lists inside the rows measured again. */
  private place(host: HTMLElement, region: HTMLElement, stacked: boolean, was: boolean): void {
    if (!this.stack()) return;
    // A stacked row is a grid of names and values (Q-UI-1050): the column of names is as wide as the longest name its rows show, the
    // same in every row, so a field stands at the same place in each, and at most two fifths of the room, so a long name wraps before
    // the values lose their room; but never narrower than the longest word of the names, so a name wraps between its words and never
    // inside one (Q-UI-1068: "Veröffentli" / "cht"). The names are measured as a hidden list of the same text, on one line and at its
    // least width; the row's own name (its `th`) stands on the first line and is none of them. The width is a length, not a share in
    // the stylesheet: a field is a table of two cells, and a table's cell takes a width with a percentage in a calculation as no width
    // at all. A list in a block of a stacked list (a package's versions opened in a repository's list) stands as blocks by that list's
    // rules without being stacked itself, and measures its own names: the outer list's column is for the outer list's names.
    const names = host.querySelector<HTMLElement>(':scope > .stack-names');
    const blocks = stacked || host.parentElement?.closest('.quader-data-table.stacked') != null;
    if (blocks && names) {
      const cells = host.querySelectorAll(':scope > .table-frame > .table-scroll > table.data > tbody > tr > td[data-label]');
      const labels = [...new Set(Array.from(cells, (c) => c.getAttribute('data-label') ?? ''))];
      names.replaceChildren(
        ...labels.map((l) => {
          const span = document.createElement('span');
          span.textContent = l;
          return span;
        }),
      );
      const longest = Math.ceil(names.getBoundingClientRect().width);
      names.style.whiteSpace = 'normal';
      names.style.inlineSize = 'min-content';
      const word = Math.ceil(names.getBoundingClientRect().width);
      names.removeAttribute('style');
      host.style.setProperty('--quader-stack-names', `${Math.max(word, Math.min(longest, Math.floor(region.clientWidth * 0.4)))}px`);
    }
    if (stacked !== was) {
      for (const inner of Array.from(host.querySelectorAll(':scope > .table-frame .quader-data-table'))) inner.dispatchEvent(new Event(REMEASURE));
    }
  }

  protected readonly sortedId = computed(() => this.sort()?.column ?? null);

  protected isSorted(c: TableColumn): boolean {
    return this.sortedId() === c.id;
  }

  protected ariaSort(c: TableColumn): 'ascending' | 'descending' | 'none' | null {
    if (!c.sortable) return null;
    const s = this.sort();
    if (s?.column !== c.id) return 'none';
    return s.direction === 'asc' ? 'ascending' : 'descending';
  }

  protected arrow(c: TableColumn): string {
    const s = this.sort();
    if (s?.column !== c.id) return 'unfold_more';
    return s.direction === 'asc' ? 'arrow_upward' : 'arrow_downward';
  }

  protected toggle(c: TableColumn): void {
    const s = this.sort();
    const direction: SortDirection = s?.column === c.id && s.direction === 'asc' ? 'desc' : 'asc';
    this.sortChange.emit({ column: c.id, direction });
  }
}
