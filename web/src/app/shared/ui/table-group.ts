import { Injectable } from '@angular/core';

/** A column's widths in one table, border box in px: at the table's least width and at its widest (every value on one line). */
export interface ColumnExtent {
  readonly min: number;
  readonly max: number;
}

/** What one table of a group measured: its columns, the room its region gives it, and the x where that room starts on the page. */
export interface TableExtents {
  readonly columns: readonly ColumnExtent[];
  readonly room: number;
  readonly start?: number;
  /** The table's own columns do not fit its room at their least widths: it stacks its rows by itself (R-UI-174). */
  readonly stacks?: boolean;
}

/** Where the group's lines are counted from: the start of its leftmost table. */
export function groupStart(tables: readonly TableExtents[]): number {
  return tables.length === 0 ? 0 : Math.min(...tables.map((t) => t.start ?? 0));
}

/**
 * The widths every table of a group gives its columns (R-UI-277), border box in whole px, or null where the group's columns do not fit
 * its room at their least widths.
 *
 * A column's least is the largest least of the group's tables, and its natural width the largest natural width, so each table's widest
 * value fits the column in every table. The room is the smallest of the tables'. The widths are shared as the browser shares a table's
 * room: where the natural widths fit, the column that prefers the room (`prefer`, Q-UI-1660) takes what the others leave, or, without
 * one, each column gains in proportion to its natural width; where they do not fit, each column keeps its least, the columns that lack
 * least for their widest value get it in full first, and the rest goes to the others in proportion to what they lack. The whole px left
 * over by the rounding goes to the preferring or the widest column.
 *
 * A table that starts further right than the group's leftmost (one in an indented section) counts as if its first column began there:
 * the first width is counted from the group's start (`groupStart`), and that table's first column is narrower by its indent, so every
 * later column starts at the same x on the page in each table.
 */
export function groupWidths(given: readonly TableExtents[], prefer = -1): number[] | null {
  if (given.length === 0) return null;
  const base = groupStart(given);
  const tables = given.map((t) => fromStart(t, base));
  const count = tables[0]!.columns.length;
  // Whole px up: a width rounded down below a column's least (157 for 157.89) let the browser take the fraction from the preferring
  // column, by another amount in each table, and the lines stood a pixel apart.
  const largest = (i: number, of: keyof ColumnExtent): number => Math.max(...tables.map((t) => t.columns[i]?.[of] ?? 0));
  const exact = Array.from({ length: count }, (_, i) => largest(i, 'min'));
  const min = exact.map((m) => Math.ceil(m));
  const max = Array.from({ length: count }, (_, i) => Math.max(min[i]!, Math.ceil(largest(i, 'max'))));
  const room = Math.floor(Math.min(...tables.map((t) => t.room)));
  if (sum(exact) > room + 0.5) return null;
  // The least widths fit only by their fractions (872.4 px in 872): each column keeps its exact least and the rest is shared unrounded,
  // the same fractions in every table; rounded up they no longer fit, and the table stacked though its columns fit.
  if (sum(min) > room) return share(exact, exact, room);
  let widths: number[];
  if (prefer >= 0 && prefer < count) {
    const left = room - (sum(max) - max[prefer]!);
    if (left >= min[prefer]!) {
      widths = max.map((m, i) => (i === prefer ? left : m));
    } else {
      const others = share(
        min.filter((_, i) => i !== prefer),
        max.filter((_, i) => i !== prefer),
        room - min[prefer]!,
      );
      widths = [...others.slice(0, prefer), min[prefer]!, ...others.slice(prefer)];
    }
  } else {
    widths = share(min, max, room);
  }
  const whole = widths.map((w) => Math.floor(w));
  const rest = room - sum(whole);
  if (rest > 0 && count > 0) {
    const to = prefer >= 0 && prefer < count ? prefer : whole.indexOf(Math.max(...whole));
    whole[to] = whole[to]! + rest;
  }
  return whole;
}

/** The room shared over columns with their least and natural widths, as the browser shares an automatic table's. */
function share(min: readonly number[], max: readonly number[], room: number): number[] {
  const natural = sum(max);
  if (natural <= room) {
    const extra = room - natural;
    if (natural === 0) return max.map(() => extra / Math.max(1, max.length));
    return max.map((m) => m + (extra * m) / natural);
  }
  // What a column lacks for its widest value: the columns that lack least get it in full first, so a short value stands in one line;
  // shared in proportion alone, a name 9 px short stayed in two lines beside a column of warnings that took nearly all of the rest
  // (System status, a replica named prod1-small-runner-7frzt). What is left after them goes to the others by what they lack.
  const lack = max.map((m, i) => m - min[i]!);
  const widths = [...min];
  let free = room - sum(min);
  const open = lack.map((_, i) => i).sort((a, b) => lack[a]! - lack[b]!);
  while (open.length > 0 && lack[open[0]!]! <= free) {
    const i = open.shift()!;
    widths[i] = max[i]!;
    free -= lack[i]!;
  }
  const lacking = sum(open.map((i) => lack[i]!));
  for (const i of open) widths[i] = min[i]! + (lacking > 0 ? (free * lack[i]!) / lacking : 0);
  return widths;
}

function sum(values: readonly number[]): number {
  return values.reduce((a, b) => a + b, 0);
}

/** A table's extents counted from the group's start: its first column and its room wider by its indent. */
function fromStart(t: TableExtents, base: number): TableExtents {
  const indent = (t.start ?? 0) - base;
  if (indent === 0) return { room: t.room, columns: t.columns };
  return { room: t.room + indent, columns: t.columns.map((c, i) => (i === 0 ? { min: c.min + indent, max: c.max + indent } : c)) };
}

/** How far a table's lines are shared: with every table of its group, only with the group's tables of its own columns, or with none. */
export type LineScope = 'group' | 'columns' | 'table';

/** One table of a group as the group lays it out: its columns' ids, what it measured, and the column that prefers the room (or -1). */
export interface GroupTable {
  readonly ids: readonly string[];
  readonly extents: TableExtents;
  readonly prefer: number;
  /**
   * A table with a pair of columns (`TableColumn.pair`, Q-UI-1708): what it measured with the pair joined. Its `extents` are then those
   * of the pair apart, whose `stacks` says that the pair does not fit apart (its two columns at their natural widths, every other at its
   * least).
   */
  readonly joined?: TableExtents;
}

/**
 * The form of a group's pairs (Q-UI-1708): apart where every table with a pair has the room for it, else joined in every one, so the
 * tables of a group switch together; and each table as the group lays it out in that form.
 */
export function pairForm(tables: readonly GroupTable[]): { readonly joined: boolean; readonly shown: GroupTable[] } {
  const joined = tables.some((t) => t.joined !== undefined && t.extents.stacks === true);
  return { joined, shown: tables.map((t) => (joined && t.joined ? { ...t, extents: t.joined } : t)) };
}

/** The widths a table of a group takes (null for its own layout), the x they are counted from, and how far they are shared. */
export interface TableLines {
  readonly widths: number[] | null;
  readonly start: number;
  readonly scope: LineScope;
}

/** How many leading column ids every list agrees on. */
export function leadingCount(lists: readonly (readonly string[])[]): number {
  if (lists.length === 0) return 0;
  const first = lists[0]!;
  let n = 0;
  while (n < first.length && lists.every((l) => l[n] === first[n])) n++;
  return n;
}

/**
 * The lines of a group's tables (R-UI-277), in their order. Tables of the same columns share every width (`groupWidths`). Where the group
 * holds tables of other columns too and all of them agree on their first n ≥ 2 column ids (the System page's role tables and scanner
 * tables: name, node, version, state), every table shares those n widths and lays out its remaining columns in what is left of its room
 * (`leadingLines`). Where the leading widths do not fit, the tables of each set of columns share among themselves (scope `columns`);
 * where those do not fit the narrowest room, each table lays out its own (scope `table`).
 */
export function groupLines(tables: readonly GroupTable[]): TableLines[] {
  const sets = new Map<string, number[]>();
  tables.forEach((t, i) => {
    const key = t.ids.join('\n');
    sets.set(key, [...(sets.get(key) ?? []), i]);
  });
  if (sets.size <= 1) return sameColumns(tables);
  const indices = [...sets.values()];
  const n = leadingCount(indices.map((set) => tables[set[0]!]!.ids));
  if (n >= 2) {
    const shared = leadingLines(tables, indices, n);
    if (shared) return shared;
  }
  const lines = new Array<TableLines>(tables.length);
  for (const set of indices) {
    const own = sameColumns(set.map((i) => tables[i]!));
    set.forEach((i, k) => {
      const l = own[k]!;
      lines[i] = n >= 2 && l.scope === 'group' ? { ...l, scope: 'columns' } : l;
    });
  }
  return lines;
}

/** Tables of the same columns: the group's widths for all, or, where they do not fit the narrowest room, each table's own. */
function sameColumns(tables: readonly GroupTable[]): TableLines[] {
  const extents = tables.map((t) => t.extents);
  const widths = tables.length > 0 ? groupWidths(extents, tables[0]!.prefer) : null;
  if (widths) {
    const start = groupStart(extents);
    return tables.map(() => ({ widths, start, scope: 'group' }));
  }
  return tables.map((t) => ({
    widths: groupWidths([t.extents], t.prefer),
    start: t.extents.start ?? 0,
    scope: 'table',
  }));
}

/**
 * The leading n columns shared over sets of tables of other columns. They are laid out as one table whose last column stands for each
 * set's remaining columns, at the largest least and natural width any set's remaining columns have together, so every set keeps at least
 * the least widths of its remaining columns beside the shared ones. A shared column that a set prefers (`prefer`) prefers the room there:
 * it takes what the other columns of every table leave at their natural widths, and keeps its least where they do not fit, the others
 * sharing the rest by what they lack. Then each set lays out its remaining columns in what is left of its own narrowest room, as a table
 * of those columns: its own preferring column takes the rest, else each column gains in proportion. Null where the shared widths or a
 * set's remaining columns do not fit.
 */
function leadingLines(tables: readonly GroupTable[], sets: readonly (readonly number[])[], n: number): TableLines[] | null {
  const base = groupStart(tables.map((t) => t.extents));
  const counted = tables.map((t) => fromStart(t.extents, base));
  const largest = (set: readonly number[], i: number, of: keyof ColumnExtent): number =>
    Math.max(...set.map((t) => counted[t]!.columns[i]?.[of] ?? 0));
  const leads = sets.map((set): TableExtents => {
    let min = 0;
    let max = 0;
    for (let i = n; i < counted[set[0]!]!.columns.length; i++) {
      const least = Math.ceil(largest(set, i, 'min'));
      min += least;
      max += Math.max(least, Math.ceil(largest(set, i, 'max')));
    }
    return {
      room: Math.min(...set.map((t) => counted[t]!.room)),
      columns: [...Array.from({ length: n }, (_, i) => ({ min: largest(set, i, 'min'), max: largest(set, i, 'max') })), { min, max }],
    };
  });
  const preferring = sets.map((set) => tables[set[0]!]!.prefer).filter((p) => p >= 0 && p < n);
  const lead = groupWidths(leads, preferring.length > 0 ? Math.min(...preferring) : -1);
  if (!lead) return null;
  const shared = lead.slice(0, n);
  const used = sum(shared);
  const lines = new Array<TableLines>(tables.length);
  for (const set of sets) {
    const prefer = tables[set[0]!]!.prefer;
    const rest = set.map((t) => ({ room: counted[t]!.room - used, columns: counted[t]!.columns.slice(n) }));
    const widths = rest[0]!.columns.length === 0 ? [] : groupWidths(rest, prefer >= n ? prefer - n : -1);
    if (!widths) return null;
    for (const t of set) lines[t] = { widths: [...shared, ...widths], start: base, scope: 'group' };
  }
  return lines;
}

/** One table of a group: its columns and what it measured, and how it takes the group's widths. */
interface Member extends GroupTable {
  /**
   * The widths the table takes, counted from `start` (the x of the group's leftmost table): the group's, or, with the scope `columns`
   * or `table`, those it shares only with the tables of its own columns, or its own alone. Null for a table that stacks.
   */
  readonly apply: (widths: readonly number[] | null, start: number, scope: LineScope, joined: boolean) => void;
  /** What the table was handed last, as text; undefined for a table that has just reported, which laid itself out without the group's. */
  given?: string;
}

/** Hands the table its lines, unless it stands in them already: each hand-over lays the table out again. */
function hand(m: Member, widths: readonly number[] | null, start: number, scope: LineScope, joined: boolean): void {
  const given = `${widths?.join(' ')} ${start} ${scope} ${joined}`;
  if (m.given === given) return;
  m.given = given;
  m.apply(widths, start, scope, joined);
}

/**
 * The groups of data tables on the page (R-UI-277): the tables under one group name share their column lines, every one where their
 * columns are the same, the leading ones they agree on where their columns differ (`groupLines`). A table reports what it measured
 * whenever it measures itself; the group computes the widths again and hands them to that table and to each other one whose lines they
 * change, without measuring it again. Handed to every table each time, the work of a page grew with the square of its tables: ten
 * Bastions with their closed lists held a page of a phone's width for 17 s (2026-12-30). Each table reports its columns' ids with its
 * widths, so a table whose columns change (a list that gains a column with its data) never takes widths that are not its columns'.
 */
@Injectable({ providedIn: 'root' })
export class TableGroups {
  private readonly groups = new Map<string, Map<object, Member>>();

  /** A table of the group measured itself: the group's widths are computed again and applied to each of its tables. */
  report(name: string, table: object, measured: GroupTable, apply: Member['apply']): void {
    let group = this.groups.get(name);
    if (!group) {
      group = new Map();
      this.groups.set(name, group);
    }
    group.set(table, { ...measured, apply });
    this.settle(group);
  }

  /** The table left the group (it went, it shows no rows, or its group changed); the others share without it. */
  leave(name: string, table: object): void {
    const group = this.groups.get(name);
    if (!group?.delete(table)) return;
    if (group.size === 0) this.groups.delete(name);
    else this.settle(group);
  }

  /**
   * A group stacks together (R-UI-277, the owner's rule of 2026-12-04): where the columns of one of its tables do not fit that table's
   * room (R-UI-174), every table of the group stands as blocks, so a page never shows them half as tables and half as blocks; the widest
   * decides. Where every table fits alone, they share their lines (`groupLines`); where they cannot fit them into the narrowest room
   * together (a table in an indented section beside one that just fits), they share less rather than stack, and say so (the scope).
   */
  private settle(group: Map<object, Member>): void {
    const members = [...group.values()];
    // The pairs first (Q-UI-1708): apart in every table or joined in every one; a group that stacks shows them joined.
    const { joined, shown } = pairForm(members);
    const start = groupStart(shown.map((m) => m.extents));
    if (shown.some((m) => m.extents.stacks)) {
      for (const m of members) hand(m, null, start, 'group', m.joined !== undefined);
      return;
    }
    const lines = groupLines(shown);
    members.forEach((m, i) => {
      const together = joined && m.joined !== undefined;
      const l = lines[i];
      if (l) hand(m, l.widths, l.start, l.scope, together);
      else hand(m, null, start, 'group', together);
    });
  }
}
