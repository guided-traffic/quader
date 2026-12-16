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
export function agentFill<F extends AgentFormId>(form: F, fields: FillMap<F>, options: FillOptions = {}): AgentMarks {
  const marks = new AgentMarks();
  const entries = Object.entries(fields as Record<string, FillSource>).map(([member, f]) => [member, asField(f)] as const);
  const map = new Map(entries);
  const values = (): Readonly<Record<string, unknown>> =>
    options.values?.() ?? Object.fromEntries(entries.map(([member, f]) => [member, untracked(() => f.read())]));
  const fill = (given: Readonly<Record<string, unknown>>): FillOutcome => {
    const set: string[] = [];
    const refused: { member: string; reason: string }[] = [];
    for (const [member, f] of entries) {
      if (!(member in given) || SECRET.test(member)) continue;
      const reason = f.write(given[member]);
      if (reason !== null) {
        refused.push({ member, reason: `${member} takes ${reason}.` });
        continue;
      }
      marks.mark(member, () => f.read());
      set.push(member);
    }
    for (const member of Object.keys(given)) {
      if (SECRET.test(member)) refused.push({ member, reason: SECRET_REASON });
      else if (!map.has(member)) refused.push({ member, reason: options.missing?.(member) ?? `The form has no field for ${member}.` });
    }
    return { set, refused };
  };
  inject(AgentForms).register({ form, values, fill }, inject(DestroyRef));
  return marks;
}

/** What a map holds for a member: a field built below, or a writable signal whose current value says its kind. */
export type FillSource = FillField | WritableSignal<string> | WritableSignal<boolean> | WritableSignal<number> | WritableSignal<readonly string[]>;

/** The members of a form's input: the request body's names, a nested member dotted (`remote.url`), or the query's names. */
export type FillMap<F extends AgentFormId> = Readonly<Partial<Record<FillMember<F>, FillSource>>>;

type Operation<F> = F extends keyof operations ? operations[F] : never;
type JsonBody<O> = O extends { requestBody?: infer R } ? ([NonNullable<R>] extends [never] ? never : NonNullable<R> extends { content: infer C } ? C[keyof C] : never) : never;
type Query<O> = O extends { parameters: { query?: infer Q } } ? NonNullable<Q> : never;
/** The input of the form `F` as the assistant's registry builds it: the JSON body, or the query of an operation without one. */
export type FormInput<F> = [JsonBody<Operation<F>>] extends [never] ? Query<Operation<F>> : NonNullable<JsonBody<Operation<F>>>;
type FillMember<F> = Extract<keyof FormInput<F>, string> | `${Extract<keyof FormInput<F>, string>}.${string}`;

export interface FillOptions {
  /** The body the form would submit, where it is not the map's values one to one (trimmed, an empty member left out). */
  readonly values?: () => Readonly<Record<string, unknown>>;
  /** The reason for a member of the input the form has no field for, where the default would mislead the model. */
  readonly missing?: (member: string) => string;
}

/** A member's field: what it holds as the operation names it, and how a fill sets it. */
export interface FillField {
  read(): unknown;
  /** Sets the field; null once set, otherwise what the field takes ("a text", "one of a, b"), which the model reads in its refusal. */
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
export function oneOf<T extends string>(signal: WritableSignal<T> | WritableSignal<T | null>, choices: readonly T[], options: FieldOptions = {}): FillField {
  return field(signal as WritableSignal<unknown>, (v) => (choices as readonly unknown[]).includes(v), options, `one of ${choices.join(', ')}`);
}

/** A list of texts. */
export function texts(signal: WritableSignal<readonly string[]> | WritableSignal<string[]>, options: FieldOptions = {}): FillField {
  return {
    read: options.read ?? (() => signal()),
    write: (v) => {
      if (!Array.isArray(v) || !v.every((x) => typeof x === 'string')) return 'a list of texts';
      options.open?.();
      (signal as WritableSignal<readonly string[]>).set([...(v as string[])]);
      return null;
    },
  };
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
