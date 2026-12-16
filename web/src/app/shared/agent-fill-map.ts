import { DestroyRef, WritableSignal, effect, inject, isSignal, untracked } from '@angular/core';
import type { operations } from '../api/generated/schema';
import type { AgentFormId } from '../core/agent-registry';
import { AgentFillTarget, AgentForms, AgentMarks, FillOutcome, isSecretMember } from './agent-fill';

/**
 * A form's fill from a map (R-AGENT-011, R-AGENT-014): the operation's member names, as the request body of `api/openapi.yaml`
 * names them, to the form's writable signals. From the map it registers the form with `AgentForms`, builds `values` and `fill`
 * (`fillFields`: a type check per field, the marks, the refusals with their reasons, a secret member of the API document always
 * refused) and returns the marks the template shows. The map's order is the fill's: a member that decides which other fields show
 * stands first. Call it in a field initializer of the form's component, after the signals it names.
 *
 *     protected readonly marks = agentFill('createFileLink', { path: this.path, note: this.note, expiresInDays: whole(this.days, 1, 365) });
 *
 * `form` is one id, the ids of a form that submits one of several operations (each registered, `chosen` told which one a fill
 * took), or a function for a form known only later (create or replace once an input is set): the form registers once it gives an
 * id, and again under the new one when it changes.
 *
 * The check of `internal/agent/tools/hooks_test.go` holds every map's member names to the operation's input and keeps a secret out.
 */
export function agentFill<F extends AgentFormId>(
  form: F | readonly F[] | (() => F | null),
  fields: FillMap<F>,
  options: FillOptions<F> = {},
): AgentMarks {
  const marks = new AgentMarks();
  const asFields = Object.fromEntries(Object.entries(fields as Record<string, FillSource>).map(([member, f]) => [member, asField(f)]));
  const values = (): Readonly<Record<string, unknown>> =>
    options.values?.() ?? Object.fromEntries(Object.entries(asFields).map(([member, f]) => [member, untracked(() => f.read())]));
  const forms = inject(AgentForms);
  const destroyed = inject(DestroyRef);
  const target = (id: F): AgentFillTarget => ({
    form: id,
    values,
    fill: (given) => {
      options.chosen?.(id);
      const outcome = fillFields(given, { form: id, fields: asFields, marks, closed: options.closed, missing: options.missing });
      const note = (options.closed?.() ?? null) === null ? options.note?.() : null;
      return note ? { ...outcome, note } : outcome;
    },
    ...(options.ready ? { ready: options.ready } : {}),
  });
  if (typeof form === 'function') {
    effect((onCleanup) => {
      const id = form();
      if (id !== null) onCleanup(untracked(() => forms.register(target(id), destroyed)));
    });
  } else {
    for (const id of typeof form === 'string' ? [form] : form) forms.register(target(id), destroyed);
  }
  return marks;
}

/** The fill of a hook by hand over fields as the builders below make them: the form, its fields by member, its marks. */
export interface FieldsFill {
  /** The registry's form the fill is for: its secret members (`AGENT_FORM_SECRETS`) are refused. */
  readonly form: AgentFormId;
  /**
   * The fields by the members of the operation's input, a nested member dotted (`remote.url`), in the order a fill sets them: a
   * member that decides what the others mean (a profile, a switch a list shows under) stands first.
   */
  readonly fields: Readonly<Record<string, FillField>> | ReadonlyMap<string, FillField>;
  readonly marks: AgentMarks;
  /** Why the form takes no fill now (the caller may only read it, it is busy); null while it takes one. Every member is refused. */
  readonly closed?: () => string | null;
  /** The reason for a member the form has no field for, where the default would mislead the model; null for the default. */
  readonly missing?: (member: string) => string | null;
}

/**
 * Fills `given` into the fields (R-AGENT-011, R-AGENT-014), for `agentFill` and for a hook by hand (one that registers itself with
 * `AgentForms.register`): the members in the fields' order, an object opened where the fields name its members dotted, each value
 * type-checked, set and marked; a misfit, a member without a field and a secret refused with the reason the model reads. A field's
 * reason that starts with a capital is said as it is, any other after the member's name ("`<member>` takes `<reason>`."). A member
 * that is or holds a secret of the API document is never written; it is refused with the form's own reason for it where the form
 * gives one (a `refusedField`, `missing`), otherwise with the secret sentence.
 */
export function fillFields(given: Readonly<Record<string, unknown>>, f: FieldsFill): FillOutcome {
  const closed = f.closed?.() ?? null;
  if (closed !== null) return { set: [], refused: Object.keys(given).map((member) => ({ member, reason: closed })) };
  const set: string[] = [];
  const refused: { member: string; reason: string }[] = [];
  const fields = f.fields instanceof Map ? f.fields : new Map(Object.entries(f.fields));
  const members = flat(given, '', [...fields.keys()]);
  for (const [member, field] of fields) {
    if (!members.has(member) || isSecretMember(f.form, member)) continue;
    const reason = field.write(members.get(member));
    if (reason !== null) {
      refused.push({ member, reason: said(member, reason) });
      continue;
    }
    f.marks.mark(member, () => field.read());
    set.push(member);
  }
  for (const member of members.keys()) {
    const field = fields.get(member);
    if (isSecretMember(f.form, member)) {
      // Never written; the form's own reason for the member, where it gives one, says more than the secret sentence.
      const own = field ? (field.refusal ?? null) : (f.missing?.(member) ?? null);
      refused.push({ member, reason: own === null ? SECRET_REASON : said(member, own) });
    } else if (!field) refused.push({ member, reason: f.missing?.(member) ?? `The form has no field for ${member}.` });
  }
  return { set, refused };
}

/** A fill through the form's whole document, for a form whose fields the map cannot hold one to one. */
export interface DocumentFill {
  /** The registry's form the fill is for: its secret members (`AGENT_FORM_SECRETS`) are refused. */
  readonly form: AgentFormId;
  /** The form's input as its model holds it now: the body it would send, or, for a merge patch, the document its fields show. */
  readonly doc: () => Readonly<Record<string, unknown>>;
  /** Sets the form's model from a document: the model's own reading of a stored object (`draftOf`), or its fields. */
  readonly apply: (next: Readonly<Record<string, unknown>>) => void;
  readonly marks: AgentMarks;
  /** Why the form takes no fill now; null while it takes one. Every member is refused. */
  readonly closed?: () => string | null;
  /** Why the form has no field for a member (a read-only member, an act of its own button); null where it has one. */
  readonly refuse?: (member: string) => string | null;
  /** Why the form did not take a value it was given, where the default would mislead the model; null for the default. */
  readonly misfit?: (member: string, value: unknown) => string | null;
}

/**
 * A fill through the form's document (R-AGENT-011, R-AGENT-014), for a form with a draft model and a settings page that saves a merge
 * patch: each given leaf, by its dotted path, is merged into `doc()`, the result goes to `apply`, and `doc()` is read again. A leaf
 * the form now holds as given is set and marked; a leaf the model did not take (a value its fields cannot hold, a condition the format
 * lacks) is refused with what the form holds instead. A secret of the API document, and a member `refuse` names, is refused before
 * anything is set, a secret with `refuse`'s reason where it gives one.
 */
export function fillDocument(given: Readonly<Record<string, unknown>>, f: DocumentFill): FillOutcome {
  const closed = f.closed?.() ?? null;
  if (closed !== null) return { set: [], refused: Object.keys(given).map((member) => ({ member, reason: closed })) };
  const set: string[] = [];
  const refused: { member: string; reason: string }[] = [];
  let next = untracked(f.doc);
  const tried: (readonly [string, unknown])[] = [];
  for (const [member, value] of leaves(given, '')) {
    // A secret is never set; the form's own reason for it, where it gives one, says more than the secret sentence.
    const reason = isSecretMember(f.form, member) ? (f.refuse?.(member) ?? SECRET_REASON) : (f.refuse?.(member) ?? null);
    if (reason !== null) {
      refused.push({ member, reason });
      continue;
    }
    next = withAt(next, member, value);
    tried.push([member, value]);
  }
  if (tried.length === 0) return { set, refused };
  f.apply(next);
  const now = untracked(f.doc);
  for (const [member, value] of tried) {
    if (same(at(now, member), value)) {
      f.marks.mark(member, () => at(f.doc(), member));
      set.push(member);
    } else {
      refused.push({
        member,
        reason:
          f.misfit?.(member, value) ??
          `The form did not take ${JSON.stringify(value)} for ${member}: it holds ${JSON.stringify(at(now, member) ?? null)}, the value its fields offer here.`,
      });
    }
  }
  return { set, refused };
}

/**
 * The outcome of one fill of a form split over sections that each fill their part (and save it with their own button, clearing
 * their members' marks with `marks.clear(...)`): what each set and refused, and the first note.
 */
export function joinOutcomes(...outcomes: readonly FillOutcome[]): FillOutcome {
  const note = outcomes.find((o) => o.note)?.note;
  return { set: outcomes.flatMap((o) => o.set), refused: outcomes.flatMap((o) => o.refused), ...(note ? { note } : {}) };
}

/** What a map holds for a member: a field built below, or a writable signal whose current value says its kind. */
export type FillSource = FillField | WritableSignal<string> | WritableSignal<boolean> | WritableSignal<number> | WritableSignal<readonly string[]>;

/**
 * The members of a form's input: the request body's names, a nested member dotted (`remote.url`), or the query's names; for a form
 * of several operations, the members of any of them.
 */
export type FillMap<F extends AgentFormId> = Readonly<Partial<Record<FillMember<F>, FillSource>>>;

type Operation<F> = F extends keyof operations ? operations[F] : never;
type JsonBody<O> = O extends { requestBody?: infer R } ? ([NonNullable<R>] extends [never] ? never : NonNullable<R> extends { content: infer C } ? C[keyof C] : never) : never;
type Query<O> = O extends { parameters: { query?: infer Q } } ? NonNullable<Q> : never;
/** The input of the form `F` as the assistant's registry builds it: the JSON body, or the query of an operation without one. */
export type FormInput<F> = [JsonBody<Operation<F>>] extends [never] ? Query<Operation<F>> : NonNullable<JsonBody<Operation<F>>>;
type FillMember<F> = F extends unknown ? Extract<keyof FormInput<F>, string> | `${Extract<keyof FormInput<F>, string>}.${string}` : never;

export interface FillOptions<F extends AgentFormId = AgentFormId> {
  /** The body the form would submit, where it is not the map's values one to one (trimmed, an empty member left out). */
  readonly values?: () => Readonly<Record<string, unknown>>;
  /** What the model tells the user after a fill, where a field it set does not show yet (it waits for another choice). */
  readonly note?: () => string | null;
  /** Why the form takes no fill now (the caller may only read it, it is busy); null while it takes one. */
  readonly closed?: () => string | null;
  /** The reason for a member of the input the form has no field for, where the default would mislead the model; null for the default. */
  readonly missing?: (member: string) => string | null;
  /** Where the form submits one of several operations as the user chooses (once or kept in sync): the fill's operation chooses it. */
  readonly chosen?: (form: F) => void;
  /**
   * What the form does before a fill where its fields show only after a read (`AgentFillTarget.ready`): the fill waits for it, then
   * fills what shows, and `closed` says why where the read failed.
   */
  readonly ready?: () => Promise<void>;
}

/** A member's field: what it holds as the operation names it, and how a fill sets it. */
export interface FillField {
  read(): unknown;
  /**
   * Sets the field; null once set, otherwise what the field takes ("a text", "one of a, b"), which the refusal says after the
   * member's name, or a whole sentence, starting with a capital, which the refusal says as it is.
   */
  write(value: unknown): string | null;
  /** The reason of a field that takes no value (`refusedField`), said also where the member is a secret and is not written. */
  readonly refusal?: string;
}

/** A field's reason as the refusal says it: a sentence as it is, anything else after the member's name. */
function said(member: string, reason: string): string {
  return /^[A-Z]/.test(reason) ? reason : `${member} takes ${reason}.`;
}

/** What a builder may be told beyond its signal. */
export interface FieldOptions {
  /** Opens the disclosure the field stands in, before the field is set. */
  readonly open?: () => void;
  /** What the form shows for the member, where it is not the signal (a default shown while nothing is chosen). */
  readonly read?: () => unknown;
}

/** The refusal of a member the API document marks secret (R-AGENT-005); the server refuses a fill that names one too. */
const SECRET_REASON = 'A secret is never set by the assistant: the user types it.';

/** A text. */
export function text(signal: WritableSignal<string>, options: FieldOptions & { readonly max?: number } = {}): FillField {
  return field(signal, (v) => typeof v === 'string' && (options.max === undefined || v.length <= options.max), options, `a text${options.max ? ` of at most ${options.max} characters` : ''}`);
}

/** A whole number from `min` to `max`, held as a number or, by a text field, as its digits. */
export function whole(signal: WritableSignal<number> | WritableSignal<number | null> | WritableSignal<string>, min: number, max: number, options: FieldOptions = {}): FillField {
  const asText = typeof untracked(signal as WritableSignal<unknown>) === 'string';
  return {
    read: options.read ?? (() => (asText ? toNumber(signal() as string) : signal())),
    write: (v) => {
      if (typeof v !== 'number' || !Number.isInteger(v) || v < min || v > max) return `a whole number from ${min} to ${max}`;
      options.open?.();
      (signal as WritableSignal<unknown>).set(asText ? String(v) : v);
      return null;
    },
  };
}

/** Yes or no. */
export function flag(signal: WritableSignal<boolean>, options: FieldOptions = {}): FillField {
  return field(signal, (v) => typeof v === 'boolean', options, 'true or false');
}

/** One of `choices`. */
export function oneOf<T extends string>(
  signal: WritableSignal<T> | WritableSignal<T | null>,
  choices: readonly T[] | (() => readonly T[]),
  options: FieldOptions & { readonly none?: T } = {},
): FillField {
  // Choices the form reads first (the profiles stored, the providers configured) are taken as they stand at the fill.
  const now = (): readonly T[] => (typeof choices === 'function' ? untracked(choices) : choices);
  if (options.none === undefined) {
    return {
      read: options.read ?? (() => signal()),
      write: (v) => {
        const all = now();
        if (!(all as readonly unknown[]).includes(v)) return all.length > 0 ? `one of ${all.join(', ')}` : 'a value once the form has read its choices';
        options.open?.();
        (signal as WritableSignal<unknown>).set(v);
        return null;
      },
    };
  }
  // `none` is what the form holds for null (a choice that follows a default): null sets it, and it reads as null.
  const none = options.none;
  return {
    read: options.read ?? (() => (signal() === none ? null : signal())),
    write: (v) => {
      const named = now().filter((c) => c !== none);
      if (v !== null && !(named as readonly unknown[]).includes(v)) return `one of ${named.join(', ')}, or null for the default`;
      options.open?.();
      (signal as WritableSignal<unknown>).set(v ?? none);
      return null;
    },
  };
}

/** A list of texts. */
export function texts(
  signal: WritableSignal<readonly string[]> | WritableSignal<string[]>,
  options: FieldOptions & { readonly choices?: readonly string[] } = {},
): FillField {
  const fits = (x: unknown): boolean => typeof x === 'string' && (!options.choices || options.choices.includes(x));
  return {
    read: options.read ?? (() => signal()),
    write: (v) => {
      if (!Array.isArray(v) || !v.every(fits)) return options.choices ? `a list of ${options.choices.join(', ')}` : 'a list of texts';
      options.open?.();
      (signal as WritableSignal<readonly string[]>).set([...(v as string[])]);
      return null;
    },
  };
}

/**
 * The principals of a person field by their references (`user:alice`, `group:web`), of the kinds the field offers; `single` for a
 * member that names one. The field shows a reference it has not looked up by its name; the server refuses one that does not exist.
 */
export function principals(
  signal: WritableSignal<readonly string[]>,
  kinds: readonly string[] | (() => readonly string[]),
  options: FieldOptions & { readonly single?: boolean } = {},
): FillField {
  return {
    read: options.read ?? (() => (options.single ? (signal()[0] ?? null) : signal())),
    write: (v) => {
      const prefixes = (typeof kinds === 'function' ? kinds() : kinds).map((k) => (k === 'service_account' ? 'sa' : k));
      const fits = (x: unknown): boolean => typeof x === 'string' && prefixes.some((p) => x.startsWith(`${p}:`) && x.length > p.length + 1);
      const kind = prefixes.map((p) => `${p}:<name>`).join(' or ');
      const list = options.single ? [v] : v;
      if (!Array.isArray(list) || !list.every(fits)) return options.single ? `one reference, ${kind}` : `a list of references, ${kind}`;
      options.open?.();
      signal.set([...list]);
      return null;
    },
  };
}

/** A field that takes no fill while `off` gives a reason (a member the format of the dialog does not carry). */
export function unless(off: () => string | null, inner: FillSource): FillField {
  const f = asField(inner);
  return { read: () => f.read(), write: (v) => off() ?? f.write(v) };
}

/**
 * A field the form takes no value for while `reason` gives one (the user may only read it): `unless` with the field first. The
 * reason says what the field takes ("no value while …"), or is a whole sentence.
 */
export function guarded(field: FillSource, reason: () => string | null): FillField {
  return unless(reason, field);
}

/** A list of texts held as the lines of a text area, one entry per line; `split` reads the lines as the form submits them. */
export function lineList(read: () => string, write: (text: string) => void, split: (text: string) => readonly string[]): FillField {
  return {
    read: () => split(read()),
    write: (v) => {
      if (!Array.isArray(v) || !v.every((x) => typeof x === 'string')) return 'a list of texts';
      write((v as string[]).join('\n'));
      return null;
    },
  };
}

/** How a field shows a number the API counts in another unit: seconds as days, bytes as MiB. */
export interface FieldUnit {
  /** The unit the field shows, as the refusal names it ("days", "MiB"). */
  readonly name: string;
  /** The decimals of the unit the field accepts, 0 where it takes whole units only; a value it cannot hold in them is refused. */
  readonly digits: number;
  /** The field's text for a number as the API counts it. */
  toField(value: number): string;
  /** The number as the API counts it for the field's text; NaN for an entry it cannot read. */
  fromField(text: string): number;
}

/**
 * A unit `factor` times the API's (a day of seconds, a MiB of bytes), the field accepting up to `digits` decimals of it: give the
 * decimals the field's own check accepts, so a fill never sets what the field then rejects.
 */
export function factorUnit(name: string, factor: number, digits = 3): FieldUnit {
  const scale = 10 ** digits;
  return {
    name,
    digits,
    toField: (v) => String(Math.round((v / factor) * scale) / scale),
    fromField: (text) => {
      const t = text.trim();
      const n = Number(t);
      return t === '' || !Number.isFinite(n) ? Number.NaN : Math.round(n * factor);
    },
  };
}

/**
 * The units the forms show beside the API's seconds, bytes and bytes per second, each with the decimals its fields accept: days, hours
 * and MiB with three, MB/s whole (a Bastion's maximum throughput takes whole MB/s).
 */
export const UNITS = {
  days: factorUnit('days', 86_400),
  hours: factorUnit('hours', 3_600),
  mebibytes: factorUnit('MiB', 1_048_576),
  megabytesPerSecond: factorUnit('MB/s', 1_000_000, 0),
} as const;

/** What `converted` may be told beyond `FieldOptions`. */
export interface ConvertedOptions extends FieldOptions {
  /** The field's text for null, where the API's null means none or unlimited (an empty field): null is then taken and read back. */
  readonly none?: string;
}

/**
 * A whole number from `min` to `max` as the API counts it (seconds, bytes) that the form's text field holds in `unit` (days, MiB), and
 * null where `none` names the field's text for it. A value the field cannot hold exactly, in the decimals the unit allows, is refused,
 * not rounded.
 */
export function converted(signal: WritableSignal<string>, unit: FieldUnit, min: number, max: number | (() => number), options: ConvertedOptions = {}): FillField {
  const none = options.none;
  return {
    read:
      options.read ??
      (() => {
        if (none !== undefined && signal().trim() === none.trim()) return null;
        const n = unit.fromField(signal());
        return Number.isNaN(n) ? null : n;
      }),
    write: (v) => {
      if (v === null && none !== undefined) {
        options.open?.();
        signal.set(none);
        return null;
      }
      const top = typeof max === 'function' ? untracked(max) : max;
      if (typeof v !== 'number' || !Number.isInteger(v) || v < min || v > top || unit.fromField(unit.toField(v)) !== v) {
        const exactly = unit.digits === 0 ? `whole ${unit.name}` : `${unit.name} with at most ${unit.digits} decimals`;
        return `a whole number from ${min} to ${top} as the API counts it that the field holds exactly in ${exactly}${none === undefined ? '' : ', or null for none'}`;
      }
      options.open?.();
      signal.set(unit.toField(v));
      return null;
    },
  };
}

/** A member the form takes no value for from the assistant: a file the person chooses, a choice made by a search. */
export function refusedField(reason: string, read: () => unknown = () => null): FillField {
  return { read, write: () => reason, refusal: reason };
}

function field(signal: WritableSignal<unknown>, fits: (v: unknown) => boolean, options: FieldOptions, kind: string): FillField {
  return {
    read: options.read ?? (() => signal()),
    write: (v) => {
      if (!fits(v)) return kind;
      options.open?.();
      signal.set(v);
      return null;
    },
  };
}

function toNumber(digits: string): number | null {
  const t = digits.trim();
  return /^-?\d+$/.test(t) ? Number(t) : null;
}

/** The given members by the map's names: an object whose members the map names dotted (`alternatePackage.name`) is opened. */
function flat(values: Readonly<Record<string, unknown>>, prefix: string, names: readonly string[]): Map<string, unknown> {
  const out = new Map<string, unknown>();
  for (const [name, value] of Object.entries(values)) {
    const member = prefix + name;
    const opens = typeof value === 'object' && value !== null && !Array.isArray(value) && names.some((n) => n.startsWith(`${member}.`));
    if (opens) for (const [m, v] of flat(value as Record<string, unknown>, `${member}.`, names)) out.set(m, v);
    else out.set(member, value);
  }
  return out;
}

/** A bare signal is a field of the kind its value has now. */
function asField(source: FillSource): FillField {
  if (!isSignal(source)) return source;
  const now = untracked(source as WritableSignal<unknown>);
  if (typeof now === 'string') return text(source as WritableSignal<string>);
  if (typeof now === 'boolean') return flag(source as WritableSignal<boolean>);
  if (typeof now === 'number') return field(source as WritableSignal<unknown>, (v) => typeof v === 'number' && Number.isFinite(v), {}, 'a number');
  if (Array.isArray(now)) return texts(source as WritableSignal<readonly string[]>);
  throw new Error('agentFill: a bare signal holds a text, a number, a flag or a list of texts; give a field for any other value.');
}

function isObject(v: unknown): v is Readonly<Record<string, unknown>> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/** The given members as dotted paths to their leaves: an object is walked, a list, an empty object or a value is a leaf. */
function leaves(values: Readonly<Record<string, unknown>>, prefix: string): readonly (readonly [string, unknown])[] {
  const out: (readonly [string, unknown])[] = [];
  for (const [k, v] of Object.entries(values)) {
    const path = prefix ? `${prefix}.${k}` : k;
    if (isObject(v) && Object.keys(v).length > 0) out.push(...leaves(v, path));
    else out.push([path, v]);
  }
  return out;
}

/** The value at a dotted path of a document; undefined where it has none. */
function at(doc: unknown, path: string): unknown {
  let v: unknown = doc;
  for (const k of path.split('.')) {
    if (!isObject(v)) return undefined;
    v = v[k];
  }
  return v;
}

/** `doc` with the value at a dotted path replaced; the objects on the way are copied. */
function withAt(doc: Readonly<Record<string, unknown>>, path: string, value: unknown): Readonly<Record<string, unknown>> {
  const [head, ...rest] = path.split('.');
  if (head === undefined) return doc;
  if (rest.length === 0) return { ...doc, [head]: value };
  const inner = doc[head];
  return { ...doc, [head]: withAt(isObject(inner) ? inner : {}, rest.join('.'), value) };
}

const INSTANT = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2}(\.\d+)?)?(Z|[+-]\d{2}:\d{2})$/;

/** Equal as JSON; two instants equal where they name the same time (a field of minutes writes `…:00.000Z`). */
function same(a: unknown, b: unknown): boolean {
  if (typeof a === 'string' && typeof b === 'string' && INSTANT.test(a) && INSTANT.test(b)) return Date.parse(a) === Date.parse(b);
  return JSON.stringify(a ?? null) === JSON.stringify(b ?? null);
}
