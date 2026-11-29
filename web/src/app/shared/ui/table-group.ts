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
 * one, each column gains in proportion to its natural width; where they do not fit, each column keeps its least and the rest goes to
 * the columns in proportion to what they lack. The whole px left over by the rounding goes to the preferring or the widest column.
 *
 * A table that starts further right than the group's leftmost (one in an indented section) counts as if its first column began there:
 * the first width is counted from the group's start (`groupStart`), and that table's first column is narrower by its indent, so every
 * later column starts at the same x on the page in each table.
 */
export function groupWidths(given: readonly TableExtents[], prefer = -1): number[] | null {
  if (given.length === 0) return null;
  const base = groupStart(given);
  const tables = given.map((t) => {
    const indent = (t.start ?? 0) - base;
    if (indent === 0) return t;
    return {
      room: t.room + indent,
      columns: t.columns.map((c, i) => (i === 0 ? { min: c.min + indent, max: c.max + indent } : c)),
    };
  });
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
  const lack = max.map((m, i) => m - min[i]!);
  const lacking = sum(lack);
  const free = room - sum(min);
  return min.map((m, i) => m + (lacking > 0 ? (free * lack[i]!) / lacking : 0));
}

function sum(values: readonly number[]): number {
  return values.reduce((a, b) => a + b, 0);
}

/** One table of a group: what it measured, and how it takes the group's widths. */
interface Member {
  extents: TableExtents;
  prefer: number;
  /**
   * The widths the table takes, counted from `start` (the x of the group's leftmost table): the group's, or, with `own`, the table's own
   * (the group's tables shown as tables do not fit their lines into the narrowest room). Null for a table that stacks.
   */
  apply: (widths: readonly number[] | null, start: number, own: boolean) => void;
}

/**
 * The groups of data tables on the page (R-UI-277): tables of the same columns under one group name share their column lines. A table
 * reports what it measured whenever it measures itself; the group computes the widths again and hands them to each of its tables, the
 * others without measuring them again. The key is the group's name with the columns' ids, so a table whose columns differ (a list
 * that gains a column with its data) is a group of its own and never takes widths that are not its columns'.
 */
@Injectable({ providedIn: 'root' })
export class TableGroups {
  private readonly groups = new Map<string, Map<object, Member>>();

  /** A table of the group measured itself: the group's widths are computed again and applied to each of its tables. */
  report(key: string, table: object, extents: TableExtents, prefer: number, apply: Member['apply']): void {
    let group = this.groups.get(key);
    if (!group) {
      group = new Map();
      this.groups.set(key, group);
    }
    group.set(table, { extents, prefer, apply });
    this.settle(group);
  }

  /** The table left the group (it went, it shows no rows, or its columns or its group changed); the others share without it. */
  leave(key: string, table: object): void {
    const group = this.groups.get(key);
    if (!group?.delete(table)) return;
    if (group.size === 0) this.groups.delete(key);
    else this.settle(group);
  }

  /**
   * A table whose own columns do not fit its room stacks (R-UI-174) and shares nothing; the others share the group's lines. Where those
   * do not fit into the narrowest room together (a table in an indented section beside one that just fits), each lays out its own
   * columns as a table rather than stacking one whose columns fit, and says so (`own`).
   */
  private settle(group: Map<object, Member>): void {
    const members = [...group.values()];
    const shown = members.filter((m) => !m.extents.stacks);
    const extents = shown.map((m) => m.extents);
    const widths = shown.length > 0 ? groupWidths(extents, shown[0]!.prefer) : null;
    const start = groupStart(extents);
    for (const m of members) {
      if (m.extents.stacks) m.apply(null, start, false);
      else if (widths) m.apply(widths, start, false);
      else m.apply(groupWidths([m.extents], m.prefer), m.extents.start ?? 0, true);
    }
  }
}
