import type { PropertiesPatch, PropertyDefinition, PropertySet } from '../../api/properties-api';

/*
 * The rules of an item's properties as the editor checks them before the server does (storage.md R-STOR-020): a key of 1 to 255
 * characters without control characters and without `= , ; |`, never below a reserved namespace; a value of at most 2,400 characters
 * without control characters but tab. The server decides again and its refusal is shown whole.
 */

export const KEY_MAX = 255;
export const VALUE_MAX = 2400;

const KEY_FORBIDDEN = /[=,;|]/;
// eslint-disable-next-line no-control-regex
const KEY_CONTROL = /[\u0000-\u001f\u007f]/;
// eslint-disable-next-line no-control-regex
const VALUE_CONTROL = /[\u0000-\u0008\u000a-\u001f\u007f]/;

/** The reserved namespace a key lies below (`npm.` of `npm.deprecated`), or null for a key a person may set. */
export function reservedPrefixOf(key: string, prefixes: readonly string[]): string | null {
  return prefixes.find((p) => key.startsWith(p)) ?? null;
}

/** A key with its values, as the block and the editor show it. */
export interface PropertyEntry {
  readonly key: string;
  readonly values: readonly string[];
}

/** The keys Quader writes below one namespace, read only. */
export interface ReservedGroup {
  readonly prefix: string;
  readonly entries: readonly PropertyEntry[];
}

/** An item's properties split into the person's keys and Quader's, each group by namespace, in the server's order. */
export interface SplitProperties {
  readonly own: readonly PropertyEntry[];
  readonly reserved: readonly ReservedGroup[];
}

export function splitProperties(properties: Readonly<Record<string, readonly string[]>>, prefixes: readonly string[]): SplitProperties {
  const own: PropertyEntry[] = [];
  const groups = new Map<string, PropertyEntry[]>();
  for (const [key, values] of Object.entries(properties)) {
    const prefix = reservedPrefixOf(key, prefixes);
    if (prefix === null) own.push({ key, values });
    else groups.set(prefix, [...(groups.get(prefix) ?? []), { key, values }]);
  }
  const reserved = [...groups.entries()].map(([prefix, entries]) => ({ prefix, entries }));
  return { own, reserved };
}

/** What is wrong with a key, or null: the words the editor shows under its field. */
export type KeyProblem = 'empty' | 'long' | 'character' | 'reserved' | 'twice';

export function keyProblem(key: string, prefixes: readonly string[], others: readonly string[]): KeyProblem | null {
  if (key === '') return 'empty';
  if (key.length > KEY_MAX) return 'long';
  if (KEY_FORBIDDEN.test(key) || KEY_CONTROL.test(key)) return 'character';
  if (reservedPrefixOf(key, prefixes) !== null) return 'reserved';
  if (others.includes(key)) return 'twice';
  return null;
}

export type ValueProblem = 'long' | 'character';

export function valueProblem(value: string): ValueProblem | null {
  if (value.length > VALUE_MAX) return 'long';
  if (VALUE_CONTROL.test(value)) return 'character';
  return null;
}

/** A row of the editor: a key, its values, and the set's definition that offers it (its type, its allowed values). */
export interface PropertyRow {
  /** Stable across edits, for the template's track. */
  readonly id: number;
  readonly key: string;
  readonly values: readonly string[];
  /** The key was stored before the editor opened: it stays as it is written, only its values change. */
  readonly stored: boolean;
  readonly definition: PropertyDefinition | null;
}

/** The first definition of `key` among the sets, in their order. */
export function definitionOf(key: string, sets: readonly PropertySet[]): PropertyDefinition | null {
  for (const s of sets) {
    const d = s.properties.find((p) => p.property === key);
    if (d) return d;
  }
  return null;
}

/** The editor's rows of an item's own properties, each with the definition a set gives its key. */
export function rowsOf(own: readonly PropertyEntry[], sets: readonly PropertySet[], nextId: () => number): PropertyRow[] {
  return own.map((e) => ({ id: nextId(), key: e.key, values: [...e.values], stored: true, definition: definitionOf(e.key, sets) }));
}

/** A new row for a set's property: its default in the field, as the set gives it. */
export function rowFor(definition: PropertyDefinition, id: number): PropertyRow {
  return { id, key: definition.property, values: definition.defaultValue !== null ? [definition.defaultValue] : [''], stored: false, definition };
}

/** The values a row stores: its fields in order, blank fields left out and each value once. */
export function valuesOf(row: PropertyRow): string[] {
  return [...new Set(row.values.filter((v) => v !== ''))];
}

/** The keys the sets offer that no row holds yet, each with its set's name, in the sets' order. */
export function suggestionsOf(sets: readonly PropertySet[], rows: readonly PropertyRow[]): readonly { readonly set: string; readonly definition: PropertyDefinition }[] {
  const held = new Set(rows.map((r) => r.key));
  const out: { set: string; definition: PropertyDefinition }[] = [];
  for (const s of sets) {
    for (const d of s.properties) {
      if (held.has(d.property) || out.some((o) => o.definition.property === d.property)) continue;
      out.push({ set: s.name, definition: d });
    }
  }
  return out;
}

const sameValues = (a: readonly string[], b: readonly string[]): boolean => {
  const sa = new Set(a);
  return sa.size === new Set(b).size && b.every((v) => sa.has(v));
};

/**
 * The merge patch from the stored own properties to the editor's rows: a key whose values changed with its values, a key that has none
 * left or whose row went with `null`. Only what changed: with `recursive` the patch is what every item below the folder takes.
 */
export function patchOf(stored: readonly PropertyEntry[], rows: readonly PropertyRow[]): PropertiesPatch {
  const out: Record<string, readonly string[] | null> = {};
  const now = new Map(rows.map((r) => [r.key, valuesOf(r)] as const));
  for (const e of stored) {
    const values = now.get(e.key);
    if (values === undefined || values.length === 0) out[e.key] = null;
  }
  for (const [key, values] of now) {
    if (key === '' || values.length === 0) continue;
    const before = stored.find((e) => e.key === key);
    if (!before || !sameValues(before.values, values)) out[key] = values;
  }
  return out;
}
