import { Component, DestroyRef, ElementRef, Injectable, Signal, ViewEncapsulation, afterRenderEffect, computed, effect, inject, input, signal, untracked } from '@angular/core';
import type { AgentFormId } from '../core/agent-registry';
import { AGENT_FORM_SECRETS } from '../core/agent-registry.generated';

/**
 * The assistant's way into a form (R-AGENT-011, R-AGENT-014): a form that takes a fill registers itself while it is shown, by the id of
 * the registry's form it submits (the operationId of its marker `data-agent-form`, Q-AGENT-35). The assistant reads the form's values
 * and sets them through the form's own model, never through the page's elements, and never submits it: the user's click saves
 * (R-AGENT-004).
 */

/** What a fill did: the members it set, and each member it did not set with the reason the model reads. */
export interface FillOutcome {
  readonly set: readonly string[];
  readonly refused: readonly { readonly member: string; readonly reason: string }[];
  /** What the model tells the user beside the members, where the form asks for something the fill does not do (a confirmation). */
  readonly note?: string;
}

/** A form that takes the assistant's fill. */
export interface AgentFillTarget {
  /** The registry's form, the operation it submits. */
  readonly form: AgentFormId;
  /** The form's values as the operation's input names them, without a secret member (R-AGENT-005). */
  values(): Readonly<Record<string, unknown>>;
  /** Sets the members it has a field for and marks them (R-AGENT-014); never submits and never moves the focus. */
  fill(values: Readonly<Record<string, unknown>>): FillOutcome;
  /**
   * What the form does before a fill, where its fields show only after a read (a section that loads the stored values when it opens):
   * the fill waits for it, a bounded time, and then fills what shows.
   */
  ready?(): Promise<void>;
}

/** The forms on the page that take a fill, and the dialogs a view opens for the assistant. */
@Injectable({ providedIn: 'root' })
export class AgentForms {
  private readonly targets = signal<readonly AgentFillTarget[]>([]);
  private readonly openers = signal<ReadonlyMap<AgentFormId, Opener>>(new Map());

  /** The form opened last that is still shown: the open form of the view a turn carries (Q-AGENT-20). */
  readonly current = computed<AgentFillTarget | null>(() => this.targets().at(-1) ?? null);

  /**
   * Registers a form while the component that holds it lives; the function returned takes it back before, where the form a component
   * holds changes (a create that became a replace).
   */
  register(target: AgentFillTarget, destroyed: DestroyRef): () => void {
    this.targets.update((ts) => [...ts, target]);
    const off = (): void => this.targets.update((ts) => (ts.includes(target) ? ts.filter((t) => t !== target) : ts));
    destroyed.onDestroy(off);
    return off;
  }

  /**
   * Registers the way a view opens the dialog of `form` (its button's act), while the view lives. Where the view cannot open it for
   * the assistant (a row's own button, nothing chosen yet), `open` returns the reason, which the model reads.
   */
  registerOpener(form: AgentFormId, open: Opener, destroyed: DestroyRef): void {
    this.openers.update((m) => new Map(m).set(form, open));
    destroyed.onDestroy(() =>
      this.openers.update((m) => {
        if (m.get(form) !== open) return m;
        const next = new Map(m);
        next.delete(form);
        return next;
      }),
    );
  }

  /** The shown form of `form` that takes a fill, the one opened last; null for none. */
  target(form: string): AgentFillTarget | null {
    return [...this.targets()].reverse().find((t) => t.form === form) ?? null;
  }

  /** Opens the dialog of `form` where the view offers it: true; false where it does not; the reason where it cannot now. */
  open(form: string): boolean | string {
    const open = this.openers().get(form as AgentFormId);
    if (!open) return false;
    return open() ?? true;
  }
}

/** A view's act that opens a dialog; a reason where it cannot. */
export type Opener = () => string | void;

/** The reason of a confirmation or a dialog a row's own button opens, for the opener of a view with many rows. */
export function rowConfirmation(what: string): string {
  return `Each ${what} has its own button in its row, which opens this dialog for it: tell the user which row's button to press.`;
}

/** The reason of an opener of a dialog that a row's own button opens, where the button has a name of its own. */
export function rowDialog(what: string, button: string): string {
  return `Each ${what} has its own ${button} button in its row, which opens this dialog for it: tell the user which row's button to press.`;
}

/** The reason of an opener of a dialog that an entry of a row's actions menu opens. */
export function rowMenuDialog(what: string, entry: string): string {
  return `The menu of actions in the row of each ${what} has the entry ${entry}, which opens this dialog for it: tell the user which row's menu to open.`;
}

/** The reason of an opener whose button needs a permission the user lacks. */
export function lacks(capability: string): string {
  return `The user lacks the permission ${capability}, which this needs, so the view does not offer it: tell the user whom to ask.`;
}

/**
 * A view's opener of a dialog or a confirmation that opens it as its button does, where the view shows that button; otherwise it
 * answers `unless`'s reason, which the model reads.
 */
export function openWhen(open: () => unknown, unless: () => string | null = () => null): Opener {
  return () => {
    const reason = untracked(unless);
    if (reason !== null) return reason;
    void open();
    return undefined;
  };
}

/**
 * The fill of a confirmation (R-AGENT-011): it acts on what it names and has nothing to fill; the person confirms it, by typing the
 * name where it asks for it. Every member is refused, and the note says so.
 */
export const confirmationFill = noteFill(
  'The confirmation is open and has nothing to fill: the user reads what it names and confirms it with its button, or cancels it.',
  'The confirmation has no field for this member: it acts on what it names.',
);

/**
 * The fill of a form that has nothing the assistant may set (a confirmation, a form whose one field is a secret): every member is
 * refused with `reason`, and the note tells the model what the person does.
 */
export function noteFill(note: string, reason = 'The form has no field the assistant fills.'): (values: Readonly<Record<string, unknown>>) => FillOutcome {
  return (values) => ({ set: [], refused: Object.keys(values).map((member) => ({ member, reason })), note });
}

/**
 * The marks of the fields the assistant set in one form (R-AGENT-014): a mark holds the value the fill set, and goes once the field
 * holds another (the user changed it), or when the form is saved (`clear`) or closed (the component goes). Create it in the form's
 * injection context.
 */
export class AgentMarks {
  private readonly marks = signal<ReadonlyMap<string, { readonly read: () => unknown; readonly set: string }>>(new Map());
  /** The members that carry a mark. */
  readonly marked: Signal<ReadonlySet<string>> = computed(() => new Set(this.marks().keys()));

  constructor() {
    // A field that no longer holds what the assistant set was changed: its mark goes for good, and an undo does not bring it back.
    effect(() => {
      const marks = this.marks();
      const changed = [...marks].filter(([, m]) => json(m.read()) !== m.set).map(([member]) => member);
      if (changed.length === 0) return;
      untracked(() =>
        this.marks.update((current) => {
          const next = new Map(current);
          for (const member of changed) next.delete(member);
          return next;
        }),
      );
    });
  }

  /** Marks `member`, whose field `read` reads; call it after the field was set. */
  mark(member: string, read: () => unknown): void {
    const set = json(untracked(read));
    this.marks.update((m) => new Map(m).set(member, { read, set }));
  }

  has(member: string): boolean {
    return this.marked().has(member);
  }

  /** Any of `members` carries a mark. */
  any(...members: string[]): boolean {
    const marked = this.marked();
    return members.some((m) => marked.has(m));
  }

  /** The form was saved: every mark goes; `members` alone where one form of a page saves a part of it (a section). */
  clear(...members: string[]): void {
    if (members.length === 0) this.marks.set(new Map());
    else this.marks.update((m) => new Map([...m].filter(([member]) => !members.includes(member))));
  }
}

function json(value: unknown): string {
  return JSON.stringify(value ?? null);
}

/**
 * Whether `member` of the input of `form` (dotted, `remote.password`) is, lies in or holds a member the API document marks secret
 * (R-AGENT-005): a fill never sets it. The generated `AGENT_FORM_SECRETS` names them; the server refuses a fill that names one too.
 */
export function isSecretMember(form: AgentFormId, member: string): boolean {
  const names = member.split('.');
  return (AGENT_FORM_SECRETS[form] ?? []).some((path) => {
    const steps = secretSteps(path);
    for (let i = 0; i < Math.min(names.length, steps.length); i++) {
      if (steps[i] !== '*' && steps[i] !== names[i]) return false;
    }
    return true;
  });
}

/**
 * A form's values without its secret members, before they go into a turn's view (R-AGENT-005): every member the API document marks
 * secret for `form`, at any depth, and every object that carries a typed `value` alone (a `SecretField` the user typed). The server
 * drops the document's secret members as well; this is the browser's half.
 */
export function withoutSecrets(value: unknown, form: AgentFormId): unknown {
  return strip(value, (AGENT_FORM_SECRETS[form] ?? []).map(secretSteps));
}

/** A secret's path as steps: a member's name, `[]` for every item of a list, `*` for every member of a map. */
function secretSteps(path: string): readonly string[] {
  return path.replaceAll('[]', '.[]').split('.');
}

function strip(value: unknown, paths: readonly (readonly string[])[]): unknown {
  if (Array.isArray(value)) {
    const inner = paths.filter((p) => p[0] === '[]').map((p) => p.slice(1));
    return value.map((v) => strip(v, inner));
  }
  if (typeof value !== 'object' || value === null) return value;
  const out: Record<string, unknown> = {};
  for (const [name, v] of Object.entries(value)) {
    const here = paths.filter((p) => p[0] === name || p[0] === '*');
    if (here.some((p) => p.length === 1)) continue;
    if (typeof v === 'object' && v !== null && !Array.isArray(v) && 'value' in v && Object.keys(v).length === 1) continue;
    out[name] = strip(v, here.map((p) => p.slice(1)));
  }
  return out;
}

/**
 * The line under a field the assistant set (R-AGENT-014): "Filled by the assistant", shown while `on`, and no room while off. Put it as
 * the field's last child or right after the field: the bar of `agent-mark.scss` finds the field from where the mark stands, no wrapper.
 */
@Component({
  selector: 'quader-agent-mark',
  host: { '[class.on]': 'on()' },
  // The bar's rules reach the field around or before the mark, outside the component.
  encapsulation: ViewEncapsulation.None,
  styleUrl: './agent-mark.scss',
  template: `
    @if (on()) {
      <p class="agent-mark-line">
        <span class="material-icons" aria-hidden="true">auto_awesome</span>
        @if (fields(); as f) {
          <span i18n="@@agent.mark.fields">Filled by the assistant: {{ f }}</span>
        } @else {
          <span i18n="@@agent.mark">Filled by the assistant</span>
        }
      </p>
    }
  `,
})
export class AgentMark {
  readonly on = input(false);
  /** The fields of a group the line stands under, where it marks more than one field. */
  readonly fields = input('');
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  constructor() {
    // The bar of a mark under the field it follows reaches up exactly to that field (`--agent-mark-reach`, agent-mark.scss), however
    // large the room between them; measured while the mark shows and again whenever its container changes size.
    afterRenderEffect((onCleanup) => {
      if (!this.on() || typeof ResizeObserver === 'undefined') return;
      const parent = this.host.parentElement;
      if (!parent) return;
      const watch = new ResizeObserver(() => this.reach());
      watch.observe(parent);
      onCleanup(() => watch.disconnect());
    });
  }

  private reach(): void {
    const field = this.host.previousElementSibling?.getBoundingClientRect();
    const reach = field && field.height > 0 ? Math.max(0, this.host.getBoundingClientRect().top - field.bottom) : 0;
    this.host.style.setProperty('--agent-mark-reach', `${reach}px`);
  }
}
