import { DestroyRef, WritableSignal, inject, isSignal, untracked } from '@angular/core';
import type { operations } from '../api/generated/schema';
import type { AgentFormId } from '../core/agent-registry';
import { AgentForms, AgentMarks, FillOutcome } from './agent-fill';

/**
 * A form's fill from a map (R-AGENT-011, R-AGENT-014): the operation's member names, as the request body of `api/openapi.yaml`
 * names them, to the form's writable signals. From the map it registers the form with `AgentForms`, builds `values` and `fill`
 * (a type check per field, the marks, the refusals with their reasons, a secret member always refused) and returns the marks the
 * template shows. The map's order is the fill's: a member that decides which other fields show stands first. Call it in a field
 * initializer of the form's component, after the signals it names.
 *
 *     protected readonly marks = agentFill('createFileLink', { path: this.path, note: this.note, expiresInDays: whole(this.days, 1, 365) });
 *
 * The check of `internal/agent/tools/hooks_test.go` holds every map's member names to the operation's input and keeps a secret out.
 */
export function agentFill<F extends AgentFormId>(form: F | readonly F[], fields: FillMap<F>, options: FillOptions<F> = {}): AgentMarks {
  const marks = new AgentMarks();
  const entries = Object.entries(fields as Record<string, FillSource>).map(([member, f]) => [member, asField(f)] as const);
  const map = new Map(entries);
  const values = (): Readonly<Record<string, unknown>> =>
    options.values?.() ?? Object.fromEntries(entries.map(([member, f]) => [member, untracked(() => f.read())]));
  const fill = (values: Readonly<Record<string, unknown>>): FillOutcome => {
    const set: string[] = [];
    const refused: { member: string; reason: string }[] = [];
    const closed = options.closed?.() ?? null;
    if (closed !== null) return { set, refused: Object.keys(values).map((member) => ({ member, reason: closed })) };
    const given = flat(values, '', [...map.keys()]);
    for (const [member, f] of entries) {
      if (!given.has(member) || SECRET.test(member)) continue;
      const reason = f.write(given.get(member));
      if (reason !== null) {
        refused.push({ member, reason: /^[A-Z]/.test(reason) ? reason : `${member} takes ${reason}.` });
        continue;
      }
      marks.mark(member, () => f.read());
      set.push(member);
    }
    for (const member of given.keys()) {
      if (SECRET.test(member)) refused.push({ member, reason: SECRET_REASON });
      else if (!map.has(member)) refused.push({ member, reason: options.missing?.(member) ?? `The form has no field for ${member}.` });
    }
    const note = options.note?.();
    return { set, refused, ...(note ? { note } : {}) };
  };
  const forms = inject(AgentForms);
  const destroyed = inject(DestroyRef);
  // One form that submits one of several operations, as its place decides (a token's owner): it takes the fill of each.
  for (const id of typeof form === 'string' ? [form] : form) {
    const chosen = options.chosen;
    forms.register({ form: id, values, fill: chosen ? (v) => (chosen(id), fill(v)) : fill }, destroyed);
  }
  return marks;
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
  /** The reason for a member of the input the form has no field for, where the default would mislead the model. */
  readonly missing?: (member: string) => string;
  /** Where the form submits one of several operations as the user chooses (once or kept in sync): the fill's operation chooses it. */
  readonly chosen?: (form: F) => void;
}

/** A member's field: what it holds as the operation names it, and how a fill sets it. */
export interface FillField {
  read(): unknown;
  /**
   * Sets the field; null once set, otherwise what the field takes ("a text", "one of a, b"), which the refusal says after the
   * member's name, or a whole sentence, starting with a capital, which the refusal says as it is.
   */
  write(value: unknown): string | null;
}

/** What a builder may be told beyond its signal. */
export interface FieldOptions {
  /** Opens the disclosure the field stands in, before the field is set. */
  readonly open?: () => void;
  /** What the form shows for the member, where it is not the signal (a default shown while nothing is chosen). */
  readonly read?: () => unknown;
}

/** A member the assistant never sets (R-AGENT-005), by its name; the server refuses a fill that names a secret of the document too. */
const SECRET = /(password|secret|token|apikey|privatekey|passphrase)$/i;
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
  choices: readonly T[],
  options: FieldOptions & { readonly none?: T } = {},
): FillField {
  if (options.none === undefined) {
    return field(signal as WritableSignal<unknown>, (v) => (choices as readonly unknown[]).includes(v), options, `one of ${choices.join(', ')}`);
  }
  // `none` is what the form holds for null (a choice that follows a default): null sets it, and it reads as null.
  const none = options.none;
  const named = choices.filter((c) => c !== none);
  return {
    read: options.read ?? (() => (signal() === none ? null : signal())),
    write: (v) => {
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

/** A member the form takes no value for from the assistant: a file the person chooses, a choice made by a search. */
export function refusedField(reason: string, read: () => unknown = () => null): FillField {
  return { read, write: () => reason };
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
