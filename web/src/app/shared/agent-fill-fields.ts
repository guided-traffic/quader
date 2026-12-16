import { AgentMarks, FillOutcome } from './agent-fill';
import type { FillField } from './agent-fill-map';

/**
 * The fill of a hook by hand (R-AGENT-011, R-AGENT-014) over fields as `agent-fill-map.ts` builds them, for a form `agentFill` cannot
 * register: one whose form is known only once its view's inputs are set (create or replace, a project's or the instance's), and one
 * a reason closes while it shows (the user may only read it). The hook registers itself with `AgentForms.register` and fills here:
 * the members in the fields' order, each type-checked and marked; a misfit, a member without a field and a secret refused with the
 * reason the model reads.
 */
export interface FieldsFill {
  /** The fields by the members of the operation's input, in the order a fill sets them. */
  readonly fields: Readonly<Record<string, FillField>>;
  readonly marks: AgentMarks;
  /** Why the form takes no fill now; null while it does. */
  readonly closed?: () => string | null;
  /** The reason for a member the form has no field for, where the default would mislead the model. */
  readonly missing?: (member: string) => string;
}

/** A member the assistant never sets (R-AGENT-005), by its name, as `agent-fill-map.ts` refuses it. */
const SECRET = /(password|secret|token|apikey|privatekey|passphrase)$/i;

export function fillFields(given: Readonly<Record<string, unknown>>, f: FieldsFill): FillOutcome {
  const closed = f.closed?.() ?? null;
  if (closed !== null) return { set: [], refused: Object.keys(given).map((member) => ({ member, reason: closed })) };
  const set: string[] = [];
  const refused: { member: string; reason: string }[] = [];
  for (const [member, field] of Object.entries(f.fields)) {
    if (!(member in given) || SECRET.test(member)) continue;
    const reason = field.write(given[member]);
    if (reason !== null) {
      refused.push({ member, reason: `${member} takes ${reason}.` });
      continue;
    }
    f.marks.mark(member, () => field.read());
    set.push(member);
  }
  for (const member of Object.keys(given)) {
    if (SECRET.test(member)) refused.push({ member, reason: 'A secret is never set by the assistant: the user types it.' });
    else if (!(member in f.fields)) refused.push({ member, reason: f.missing?.(member) ?? `The form has no field for ${member}.` });
  }
  return { set, refused };
}

/** A list of texts held as the lines of a text area, one entry per line. */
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

/**
 * A field the form takes no value for while `reason` gives one (the user may only read it). The model reads the refusal as
 * "`<member>` takes `<reason>`.", so the reason starts with what the field takes: "no value while …".
 */
export function guarded(field: FillField, reason: () => string | null): FillField {
  return { read: () => field.read(), write: (v) => reason() ?? field.write(v) };
}
