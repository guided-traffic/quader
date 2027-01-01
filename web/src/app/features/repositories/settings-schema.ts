import { FieldWidth } from '../../shared/access/fields';
import { JsonObject } from '../../shared/merge-patch';
import { SettingTexts, settingTexts } from './setting-texts.generated';

/**
 * The part of JSON Schema 2020-12 that the settings schemas of the formats use (`settingsSchema` of
 * `GET /api/v1/formats`, Q-ARCH-229) and that the repository form renders. The server compiles and
 * enforces the full schema; the form only needs enough of it to offer the right control.
 */
export interface SettingSchema {
  readonly type?: string | readonly string[];
  readonly title?: string;
  readonly description?: string;
  readonly default?: unknown;
  readonly enum?: readonly unknown[];
  readonly format?: string;
  readonly maxLength?: number;
  readonly pattern?: string;
  readonly maxItems?: number;
  readonly items?: SettingSchema;
  readonly properties?: Readonly<Record<string, SettingSchema>>;
  readonly required?: readonly string[];
  /** The repository classes a member applies to, at any depth; absent means every class its parent applies to. */
  readonly 'x-quader-classes'?: readonly string[];
  /**
   * The repository classes a value of `enum` applies to, keyed by the value as text; a value without an entry applies to every class.
   * npm's audit mode `forward` needs an upstream, so a local repository is not offered it (Q-UI-970).
   */
  readonly 'x-quader-enum-classes'?: Readonly<Record<string, readonly string[]>>;
  /** The label of each value of `enum`, keyed by the value as text (R-UI-088); a value without one is shown as it is written. */
  readonly 'x-quader-enum-titles'?: Readonly<Record<string, string>>;
  /** What the server takes for a member a remote leaves unset, by the host of its upstream (rpm.distribution, Q-RPM-85340). */
  readonly 'x-quader-host-defaults'?: Readonly<Record<string, unknown>>;
}

interface NodeBase {
  /** The member name, the last segment of `path`. */
  readonly name: string;
  /** The members from the format member down to this one. */
  readonly path: readonly string[];
  /** The JSON Pointer in the repository document (`/npm/latestGuard`), as the server's field errors name it. */
  readonly pointer: string;
  /** The id of the control, derived from the pointer. */
  readonly id: string;
  /** The member's title in the reader's language (`settingTexts`), else the schema's `title`, else the member name. */
  readonly label: string;
  /** The member's description in the reader's language, else the schema's. */
  readonly description: string | null;
}

/** One member of a settings schema as the form renders it. */
export type SettingNode =
  | (NodeBase & { readonly kind: 'group'; readonly children: readonly SettingNode[] })
  | (NodeBase & { readonly kind: 'boolean'; readonly fallback: boolean | undefined })
  | (NodeBase & {
      readonly kind: 'choice';
      readonly options: readonly unknown[];
      /** What the select shows for each of `options`: its label, else the value as written. */
      readonly labels: readonly string[];
      readonly fallback: unknown;
    })
  | (NodeBase & {
      readonly kind: 'text';
      /** A URL (`format: uri`, or a pattern that starts with the scheme): one line, the column, however long it may be. */
      readonly url: boolean;
      /** A string that may be long (a pasted key block): edited in an area, not in a line (`maxLength` above 1 KiB, not a URL). */
      readonly multiline: boolean;
      /** The field width of the member (`widthOf`, Q-UI-335). */
      readonly width: FieldWidth;
      readonly fallback: unknown;
    })
  /**
   * An array of strings (Q-UI-200): one of `options` as a checkbox each when the items are an enum, else one entry per line.
   * An empty list leaves the setting to its default, like an empty text field.
   */
  | (NodeBase & {
      readonly kind: 'list';
      readonly options: readonly string[] | null;
      /** What each checkbox of `options` says: the items' label of the option, else the option. */
      readonly labels: readonly string[] | null;
      readonly fallback: unknown;
    })
  | (NodeBase & {
      readonly kind: 'number';
      readonly integer: boolean;
      /** The field width of the member (`widthOf`, Q-UI-335). */
      readonly width: FieldWidth;
      readonly fallback: unknown;
    })
  /** A construct the form does not render (an array, a composition): shown, not edited. */
  | (NodeBase & { readonly kind: 'other' });

/** A string setting that may be longer than this many characters gets an area to edit in. */
const MULTILINE_ABOVE = 1024;
/** A string setting that may be longer than this many characters takes the column (Q-UI-335). */
const NAME_UP_TO = 128;

/**
 * The field width of a string or number member (Q-UI-335), by its schema and its name, since a schema states no unit: a period
 * (`…Seconds`, `…Ttl`, `…Interval`, `…Timeout`) is a duration, a size (`…Bytes`, `…Size`) bytes; any other number a count; a URL or
 * a string longer than 128 characters the column; any other string a name.
 */
function isUrl(s: SettingSchema): boolean {
  return s.format === 'uri' || (typeof s.pattern === 'string' && /^\^https\??:/.test(s.pattern));
}

export function widthOf(name: string, s: SettingSchema, kind: 'text' | 'number'): FieldWidth {
  if (/(Seconds|Ttl|Interval|Timeout)$/i.test(name) || /^(timeout|ttl|interval)$/i.test(name)) return 'duration';
  if (/(Bytes|Size)$/i.test(name)) return 'bytes';
  if (kind === 'number') return 'number';
  if (isUrl(s) || (typeof s.maxLength === 'number' && s.maxLength > NAME_UP_TO)) return 'full';
  return 'name';
}

function isObject(value: unknown): value is JsonObject {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isSchema(value: unknown): value is SettingSchema {
  return isObject(value);
}

function sameJson(a: unknown, b: unknown): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}

/** RFC 6901: `~` and `/` inside a member name are escaped. */
function pointerSegment(name: string): string {
  return name.replace(/~/g, '~0').replace(/\//g, '~1');
}

/** The id of the control of a document pointer: `/npm/latestGuard` is `f-npm-latestGuard`. */
export function controlIdOf(pointer: string): string {
  return 'f' + pointer.replace(/[^A-Za-z0-9_]+/g, '-');
}

/** The one type a schema names, ignoring `null` (a nullable member is edited as its other type). */
function typeOf(s: SettingSchema): string | null {
  if (typeof s.type === 'string') return s.type;
  if (Array.isArray(s.type)) {
    const types = (s.type as readonly string[]).filter((t) => t !== 'null');
    return types.length === 1 ? (types[0] ?? null) : null;
  }
  return s.properties ? 'object' : null;
}

function appliesTo(s: SettingSchema, cls: string): boolean {
  const classes = s['x-quader-classes'];
  return !Array.isArray(classes) || classes.includes(cls);
}

/** A value as the form writes it: a string as it is, anything else as JSON. */
export function shownValue(value: unknown): string {
  return typeof value === 'string' ? value : JSON.stringify(value);
}

/** The first of `texts` that is a text that is not empty, else null. */
function firstText(...texts: readonly unknown[]): string | null {
  for (const t of texts) if (typeof t === 'string' && t !== '') return t;
  return null;
}

/**
 * The label of each of `options`: its label in the reader's language (`texts.values`), else the schema's (`x-quader-enum-titles`),
 * keyed by the value as text, else the value as written.
 */
function labelsOf(s: SettingSchema, options: readonly unknown[], texts: SettingTexts | undefined): readonly string[] {
  const titles = isObject(s['x-quader-enum-titles']) ? s['x-quader-enum-titles'] : {};
  return options.map((o) => firstText(texts?.values?.[shownValue(o)], titles[shownValue(o)]) ?? shownValue(o));
}

/** The texts of every format's settings in the reader's language, by the member's pointer (R-UI-088). */
type Texts = Readonly<Record<string, SettingTexts>>;

function node(
  name: string,
  s: SettingSchema,
  cls: string,
  path: readonly string[],
  pointer: string,
  all: Texts,
): SettingNode | null {
  const texts = all[pointer];
  const base: NodeBase = {
    name,
    path,
    pointer,
    id: controlIdOf(pointer),
    label: firstText(texts?.title, s.title) ?? name,
    description: firstText(texts?.description, s.description),
  };
  const fallback = s.default;
  if (Array.isArray(s.enum)) {
    const byValue = isObject(s['x-quader-enum-classes']) ? s['x-quader-enum-classes'] : {};
    const options = s.enum.filter((o) => {
      const classes = byValue[shownValue(o)];
      return !Array.isArray(classes) || classes.includes(cls);
    });
    return { ...base, kind: 'choice', options, labels: labelsOf(s, options, texts), fallback };
  }
  switch (typeOf(s)) {
    case 'object': {
      if (!isObject(s.properties)) return { ...base, kind: 'other' };
      const children = nodesOf(s, cls, path, pointer, all);
      return children.length > 0 ? { ...base, kind: 'group', children } : null;
    }
    case 'boolean':
      return {
        ...base,
        kind: 'boolean',
        fallback: typeof fallback === 'boolean' ? fallback : undefined,
      };
    case 'string':
      return {
        ...base,
        kind: 'text',
        url: isUrl(s),
        multiline: !isUrl(s) && typeof s.maxLength === 'number' && s.maxLength > MULTILINE_ABOVE,
        width: widthOf(name, s, 'text'),
        fallback,
      };
    case 'array': {
      const items = s.items;
      if (!isSchema(items) || typeOf(items) !== 'string') return { ...base, kind: 'other' };
      const options = Array.isArray(items.enum) && items.enum.every((o) => typeof o === 'string')
        ? (items.enum as readonly string[])
        : null;
      return { ...base, kind: 'list', options, labels: options ? labelsOf(items, options, texts) : null, fallback };
    }
    case 'integer':
    case 'number':
      return { ...base, kind: 'number', integer: typeOf(s) === 'integer', width: widthOf(name, s, 'number'), fallback };
    default:
      return { ...base, kind: 'other' };
  }
}

function nodesOf(
  s: SettingSchema,
  cls: string,
  path: readonly string[],
  pointer: string,
  all: Texts,
): SettingNode[] {
  const out: SettingNode[] = [];
  for (const [name, child] of Object.entries(s.properties ?? {})) {
    if (!isSchema(child) || !appliesTo(child, cls)) continue;
    const n = node(name, child, cls, [...path, name], `${pointer}/${pointerSegment(name)}`, all);
    if (n) out.push(n);
  }
  return out;
}

/**
 * The members of a format's settings schema that apply to a repository of `cls`, in schema order,
 * for the member named `format` of the document. An object whose members all belong to other
 * classes is left out. Empty for a format without a schema. A member's title, description and value
 * labels are its units of `setting-texts.generated.ts`, which the generator writes from every format's
 * schema with the schema's English as their source (R-UI-088); the schema's own texts stand only for
 * a member the table does not hold.
 */
export function settingNodes(
  schema: SettingSchema | null | undefined,
  cls: string,
  format: string,
): readonly SettingNode[] {
  return isSchema(schema) ? nodesOf(schema, cls, [], `/${pointerSegment(format)}`, settingTexts()) : [];
}

/** The value at `path` of the member, or undefined. */
export function valueAt(member: JsonObject, path: readonly string[]): unknown {
  let current: unknown = member;
  for (const name of path) {
    if (!isObject(current)) return undefined;
    current = current[name];
  }
  return current;
}

/** A copy of the member with `value` at `path`; `undefined` removes the member there. */
export function withValue(member: JsonObject, path: readonly string[], value: unknown): JsonObject {
  const [name, ...rest] = path;
  if (name === undefined) return member;
  const out: JsonObject = { ...member };
  if (rest.length > 0) {
    out[name] = withValue(isObject(member[name]) ? member[name] : {}, rest, value);
  } else if (value === undefined) {
    delete out[name];
  } else {
    out[name] = value;
  }
  return out;
}

/**
 * The member as it is written into the document: a setting equal to its schema default is left out,
 * so the repository follows the format's default, and so is an object left empty by that. A
 * required member and a member the schema does not know stay as they are.
 */
export function pruneDefaults(
  schema: SettingSchema | null | undefined,
  member: JsonObject,
): JsonObject {
  if (!isSchema(schema)) return member;
  const properties = schema.properties ?? {};
  const required = schema.required ?? [];
  const out: JsonObject = {};
  for (const [name, value] of Object.entries(member)) {
    if (value === undefined) continue;
    const s = properties[name];
    const keep = required.includes(name);
    if (s && isObject(value) && isObject(s.properties)) {
      const inner = pruneDefaults(s, value);
      if (keep || Object.keys(inner).length > 0) out[name] = inner;
    } else if (keep || !s || !('default' in s) || !sameJson(s.default, value)) {
      out[name] = value;
    }
  }
  return out;
}

/**
 * The schema with the values of a well-known upstream's preset as the defaults of their members (R-REPO-062, R-UI-084): the server
 * stores them with a create from the preset's URL that omits them, so the form shows them in their fields and leaves them unwritten
 * while they stand. A member the schema lacks is ignored; null values or none answer the schema itself.
 */
export function withPresetDefaults(schema: SettingSchema | null | undefined, values: JsonObject | null | undefined): SettingSchema | null | undefined {
  if (!isSchema(schema) || !values || Object.keys(values).length === 0) return schema;
  const properties = { ...(schema.properties ?? {}) };
  for (const [name, value] of Object.entries(values)) {
    const s = properties[name];
    if (s) properties[name] = { ...s, default: value };
  }
  return { ...schema, properties };
}

/** The settings outside a format's `mirror` member that only a holder of `repositories:write-config` changes (Q-APK-108070). */
const ADMIN_SETTINGS: Readonly<Record<string, readonly string[]>> = { apk: ['directories'] };

/** The settings of the format that are read-only for the reader: none for a holder of `repositories:write-config`. */
export function lockedSettings(format: string | null | undefined, restricted: boolean): readonly string[] {
  return (restricted && format ? ADMIN_SETTINGS[format] : undefined) ?? [];
}

/** The host of a URL in lower case, without its port; null for no URL. */
function hostOf(url: string | null | undefined): string | null {
  return url && URL.canParse(url) ? new URL(url).hostname.toLowerCase() : null;
}

/**
 * The schema of a remote of `url` with what its host decides as the default of a member (`x-quader-host-defaults`): the field shows it and
 * it stays unwritten while it stands (R-UI-084). The choice of none goes, since unset means the host's. Another host answers the schema.
 */
export function withHostDefaults(schema: SettingSchema | null | undefined, url: string | null | undefined): SettingSchema | null | undefined {
  const host = hostOf(url);
  if (!isSchema(schema) || host === null) return schema;
  const properties = { ...(schema.properties ?? {}) };
  let named = false;
  for (const [name, s] of Object.entries(properties)) {
    const value = s['x-quader-host-defaults']?.[host];
    if (value === undefined) continue;
    named = true;
    properties[name] = { ...s, default: value, ...(s.enum ? { enum: s.enum.filter((o) => o !== null) } : {}) };
  }
  return named ? { ...schema, properties } : schema;
}

/**
 * What a number field sends: a number when the text is one as JSON writes it, otherwise the text
 * itself, which the server refuses at the field (the server validates, the form does not guess).
 */
export function numberOrText(text: string): unknown {
  const t = text.trim();
  if (t === '') return undefined;
  const n = Number(t);
  return Number.isFinite(n) && String(n) === t ? n : t;
}

/** The members set in the member, flattened (`audit.timeout`), with their values as JSON writes them. */
export function settingEntries(
  member: JsonObject,
  prefix = '',
): readonly (readonly [string, string])[] {
  const out: (readonly [string, string])[] = [];
  for (const [name, value] of Object.entries(member)) {
    if (isObject(value)) out.push(...settingEntries(value, `${prefix}${name}.`));
    else out.push([`${prefix}${name}`, typeof value === 'string' ? value : JSON.stringify(value)]);
  }
  return out;
}

/**
 * The id of the control a field error of the repository document belongs to: inside the format
 * member (`section`, `/npm`) by `targetOf`, else the generic member's field (`/includePatterns/0` is
 * `f-includePatterns`).
 */
export function errorTarget(
  pointer: string,
  nodes: readonly SettingNode[],
  section: string,
): string {
  if (pointer === section || pointer.startsWith(`${section}/`)) {
    return targetOf(nodes, pointer, controlIdOf(section));
  }
  return `f-${pointer.split('/')[1] ?? ''}`;
}

/**
 * The control a field error at `pointer` belongs to: the deepest rendered member the pointer is at
 * or below, else the section itself (a member the form does not render, or the member as a whole).
 */
export function targetOf(
  nodes: readonly SettingNode[],
  pointer: string,
  sectionId: string,
): string {
  for (const n of nodes) {
    if (pointer === n.pointer || pointer.startsWith(`${n.pointer}/`)) {
      return n.kind === 'group' ? targetOf(n.children, pointer, n.id) : n.id;
    }
  }
  return sectionId;
}

/** The label a field error at `pointer` is named by: that of the deepest member `nodes` hold at or above it; null where none does. */
export function settingLabel(nodes: readonly SettingNode[], pointer: string): string | null {
  for (const n of nodes) {
    if (pointer === n.pointer || pointer.startsWith(`${n.pointer}/`)) {
      return (n.kind === 'group' ? settingLabel(n.children, pointer) : null) ?? n.label;
    }
  }
  return null;
}
