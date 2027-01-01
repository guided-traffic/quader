import type { PropertiesPatch, PropertyDefinition, RepositoryPropertySet } from '../../api/properties-api';
import { characters } from '../../shared/ui/search-text';

/*
 * The rules of an item's properties as the editor checks them before the server does (storage.md R-STOR-020): a key of 1 to 255
 * characters without control characters, characters that are not displayed, a space at an end and `= , ; |`, never below a reserved
 * namespace in any letter case; a value of at most 2,400 characters without control characters but tab. The server decides again and its
 * refusal is shown whole.
 */

export const KEY_MAX = 255;
export const VALUE_MAX = 2400;

const KEY_FORBIDDEN = /[=,;|]/;
/**
 * The controls and what no reader sees, the properties the server's isInvisible names (internal/properties), from the browser's tables: format characters (zero-width,
 * bidirectional), the line and paragraph separators, every other default-ignorable character, the variation selectors, the blank Braille
 * pattern, and every space but the plain one.
 */
const KEY_HIDDEN = /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\p{Default_Ignorable_Code_Point}\p{Variation_Selector}\u2800]|(?! )\p{Zs}/u;
const KEY_SPACE_AT_END = /^ | $/;
// eslint-disable-next-line no-control-regex
const VALUE_CONTROL = /[\u0000-\u0008\u000a-\u001f\u007f]/;

/** The reserved namespace a stored key lies below (`npm.` of `npm.deprecated`), as Quader and the formats write it, or null. */
function namespaceOf(key: string, prefixes: readonly string[]): string | null {
  return prefixes.find((p) => key.startsWith(p)) ?? null;
}

/**
 * The reserved namespace a key a person writes would lie below, in any letter case (`npm.` of `Npm.deprecated`; the regular expression's
 * `iu` is the server's simple case folding), or null for a key a person may set.
 */
export function reservedPrefixOf(key: string, prefixes: readonly string[]): string | null {
  return prefixes.find((p) => new RegExp(`^${p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`, 'iu').test(key)) ?? null;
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

/**
 * An item's properties split into the person's keys and Quader's, each group by namespace, in the server's order. Quader's are only the
 * keys spelled as Quader writes them: a stored `Npm.deprecated` is a person's and never stands under Quader's.
 */
export interface SplitProperties {
  readonly own: readonly PropertyEntry[];
  readonly reserved: readonly ReservedGroup[];
}

export function splitProperties(properties: Readonly<Record<string, readonly string[]>>, prefixes: readonly string[]): SplitProperties {
  const own: PropertyEntry[] = [];
  const groups = new Map<string, PropertyEntry[]>();
  for (const [key, values] of Object.entries(properties)) {
    const prefix = namespaceOf(key, prefixes);
    if (prefix === null) own.push({ key, values });
    else groups.set(prefix, [...(groups.get(prefix) ?? []), { key, values }]);
  }
  const reserved = [...groups.entries()].map(([prefix, entries]) => ({ prefix, entries }));
  return { own, reserved };
}

/** What is wrong with a key, or null: the words the editor shows under its field. */
export type KeyProblem = 'empty' | 'long' | 'character' | 'space' | 'reserved' | 'twice';

export function keyProblem(key: string, prefixes: readonly string[], others: readonly string[]): KeyProblem | null {
  if (key === '') return 'empty';
  if (characters(key) > KEY_MAX) return 'long';
  if (KEY_FORBIDDEN.test(key) || KEY_HIDDEN.test(key)) return 'character';
  if (KEY_SPACE_AT_END.test(key)) return 'space';
  if (reservedPrefixOf(key, prefixes) !== null) return 'reserved';
  if (others.includes(key)) return 'twice';
  return null;
}

export type ValueProblem = 'long' | 'character';

export function valueProblem(value: string): ValueProblem | null {
  if (characters(value) > VALUE_MAX) return 'long';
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
export function definitionOf(key: string, sets: readonly RepositoryPropertySet[]): PropertyDefinition | null {
  for (const s of sets) {
    const d = s.properties.find((p) => p.property === key);
    if (d) return d;
  }
  return null;
}

/** The editor's rows of an item's own properties, each with the definition a set gives its key. */
export function rowsOf(own: readonly PropertyEntry[], sets: readonly RepositoryPropertySet[], nextId: () => number): PropertyRow[] {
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
export function suggestionsOf(sets: readonly RepositoryPropertySet[], rows: readonly PropertyRow[]): readonly { readonly set: string; readonly definition: PropertyDefinition }[] {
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
