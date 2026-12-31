import { Component, ElementRef, Signal, computed, inject, input, model, signal } from '@angular/core';
import type { ApiError } from '../../api/problem';
import { onSubmitAttempt } from '../field-edit';
import { ProblemWords, standingFieldError } from '../field-errors';
import { GrowArea } from '../ui/grow-area';
import { Help } from '../ui/help';
import { Spinner } from '../ui/spinner';
import { Unavailable } from '../ui/unavailable';

let nextFieldId = 1;

/**
 * When a field may show its error (the owner's rule of 2026-11-12, CLAUDE.md, and the style guide's Forms): once the user has
 * touched and left it, or once a submit of its form was attempted (the form's `submit`, or a click on its submit or confirm
 * button, so a form saved by a button's click is covered too). An error that is there before, from a live check or a preview of
 * an untouched field, waits. A field outside any form shows its error at once: there is no submit to wait for. Every
 * `<quader-text-field>` and `<quader-select-field>` uses it, so every form follows the rule without its own state. Once the person
 * changes the value, the answer's refusal leaves (`standingFieldError`, Q-UI-2558, Q-UI-2562).
 */
function revealRule(): { readonly touched: () => void; readonly reveal: Signal<boolean> } {
  const host = inject(ElementRef<HTMLElement>).nativeElement as HTMLElement;
  const touched = signal(false);
  const attempted = signal(false);
  const outside = signal(false);
  onSubmitAttempt(
    host,
    () => attempted.set(true),
    () => outside.set(true),
  );
  return { touched: () => touched.set(true), reveal: computed(() => touched() || attempted() || outside()) };
}

/**
 * A labelled text input with its error text below (R-UI-044: field errors as text next to the
 * field, 3.3.1). The error is tied to the input with `aria-describedby` and `aria-invalid`; the
 * form's summary is the screen's `<quader-error-notice>`. `type="password"` fields are for secrets
 * only and switch autocomplete and spellcheck off (R-UI-043).
 *
 * `hint` is one muted line under the field for the input's format (a list separated by commas, a name's characters); what the
 * setting does is its `help`, behind the help sign after the label (R-UI-267).
 */
@Component({
  selector: 'quader-text-field',
  imports: [GrowArea, Help, Unavailable],
  template: `
    <div class="field">
      @if (help()) {
        <!-- The help sign after the label's last word, outside the label: its tap pins its sentence and never focuses the field. -->
        <span class="field-label-line"
          ><label class="field-label help-anchor" [for]="id">{{ label() }}</label><quader-help [text]="help()" [about]="label()"
        /></span>
      } @else {
        <label class="field-label" [class.visually-hidden]="labelHidden()" [for]="id">{{ label() }}</label>
      }
      @if (type() === 'textarea') {
        <textarea
          class="area-input"
          [class]="keyBlock() ? 'key-input' : 'field-w-' + width()"
          [quaderGrow]="grow()"
          [rows]="rows()"
          [id]="id"
          [name]="name()"
          [value]="value()"
          [readonly]="readonly() || unavailable() !== ''"
          [required]="required()"
          [quaderUnavailable]="unavailable()"
          [attr.aria-invalid]="shownError() ? 'true' : null"
          [attr.aria-describedby]="describedBy()"
          (input)="value.set($any($event.target).value)"
          (blur)="rule.touched()"
        ></textarea>
      } @else {
        <input
          class="text-input"
          [class]="'field-w-' + width()"
          [id]="id"
          [type]="type()"
          [name]="name()"
          [value]="value()"
          [readonly]="readonly() || unavailable() !== ''"
          [required]="required()"
          [quaderUnavailable]="unavailable()"
          [attr.autocomplete]="autocomplete()"
          [attr.spellcheck]="secret() || type() === 'password' ? 'false' : null"
          [attr.aria-invalid]="shownError() ? 'true' : null"
          [attr.aria-describedby]="describedBy()"
          (input)="value.set($any($event.target).value)"
          (blur)="rule.touched()"
        />
      }
      @if (hint()) {
        <p class="hint" [id]="id + '-hint'">{{ hint() }}</p>
      }
    </div>
    @if (shownError(); as text) {
      <p class="field-error" [id]="id + '-error'">{{ text }}</p>
    }
  `,
  styles: `
    :host {
      display: block;
      inline-size: 100%;
    }
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-3);
    }
    .field:has(+ .field-error) {
      margin-block-end: var(--quader-space-1);
    }
    .area-input {
      resize: vertical;
    }
    .hint {
      margin: 0;
    }
    .field-error {
      margin: 0 0 var(--quader-space-3);
      color: var(--quader-status-bad);
      font: var(--quader-type-body-small);
    }
  `,
})
export class TextField {
  readonly label = input.required<string>();
  /** In a table whose column and row already name the field (Q-UI-2527): the label is there for a screen reader only. */
  readonly labelHidden = input(false);
  /**
   * The width of the expected input (Q-UI-335): a count `number`, a period `duration`, a byte count, a date or a long ID `bytes`,
   * a key, a name or a login `name`, a URL, a description, a pattern or a list `full`. Every place names it, so a field is never
   * as wide as the column by accident.
   */
  readonly width = input.required<FieldWidth>();
  readonly value = model('');
  readonly name = input('');
  readonly type = input<'text' | 'email' | 'password' | 'date' | 'number' | 'textarea'>('text');
  /** The input's format, one muted line under the field. */
  readonly hint = input('');
  /** What the setting does, behind the help sign after the label (R-UI-267); empty shows no sign. */
  readonly help = input('');
  /**
   * The screen's own check of the value, shown as it stands once the field may show an error (`revealRule`). A refusal of the answer is
   * never a sentence here: it is `refusal` with its `pointer` (Q-UI-2564).
   */
  readonly error = input<string | null>(null);
  /** The refused answer whose problem at `pointer` the field shows until its value changes (Q-UI-2562); null while there is none. */
  readonly refusal = input<ApiError | null | undefined>(null);
  /** The member of the request the field edits, `/description`: the answer's problem there or below it is the field's. */
  readonly pointer = input<string | null>(null);
  /** The form's own sentence of the answer's problem at `pointer`; null says it in its code's words (`fieldMessage`). */
  readonly words = input<ProblemWords | null>(null);
  readonly required = input(false);
  readonly readonly = input(false);
  /**
   * The reason a value fixed elsewhere cannot be changed here (R-UI-270): the field is read-only and unavailable, the reason its
   * tooltip and its accessible description; empty leaves the field as it is.
   */
  readonly unavailable = input('');
  /** A secret value: no spellcheck, no autocomplete (R-UI-043). */
  readonly secret = input(false);
  readonly autocomplete = input<string | null>('off');
  /**
   * A textarea that grows with its text, its lines as they wrap (R-UI-215: no scroll region of its own; `quaderGrow`): a list of one
   * entry per line, a reason. Otherwise it keeps three rows and scrolls a long text.
   */
  readonly grow = input(false);
  /** A textarea for a key or a certificate, armored or PEM (`key-input` of `_controls.scss`): the monospace face, a line of the block on one line. */
  readonly keyBlock = input(false);
  /** The rows a growing textarea shows at least: what it usually holds, 1 for a field of one short value such as a claim path. */
  readonly minRows = input(3);
  protected readonly rows = computed(() => (this.grow() ? this.minRows() : 3));

  protected readonly id = `quader-field-${nextFieldId++}`;
  protected readonly rule = revealRule();
  /** The error once the field was touched or its form submitted (`revealRule`); the answer's until the value changes (`standingFieldError`). */
  private readonly standing = standingFieldError(this.error, this.refusal, this.pointer, this.words);
  protected readonly shownError = computed(() => (this.rule.reveal() ? this.standing() : null));
  protected readonly describedBy = computed(() => {
    const ids: string[] = [];
    if (this.hint()) ids.push(`${this.id}-hint`);
    if (this.shownError()) ids.push(`${this.id}-error`);
    return ids.length > 0 ? ids.join(' ') : null;
  });
}

/** The style guide's five field widths (Forms; Q-UI-334), each a class `field-w-<width>` of `_controls.scss`. */
export type FieldWidth = 'number' | 'duration' | 'bytes' | 'name' | 'full';

export interface SelectOption {
  readonly value: string;
  readonly label: string;
}

/**
 * A native `<select>` in a form field: the platform widget is keyboard-operable and announced correctly. It takes the style
 * guide's field width of a choice (`name`, half the column) unless its place fills a line (`full`), so the selects of one form
 * column line up whatever their options say (Q-UI-334). While its options load (`loading`), it is the same select, held, its one option saying so.
 */
@Component({
  selector: 'quader-select-field',
  host: { '[class.full]': "width() === 'full'" },
  template: `
    <div class="field">
      @if (help()) {
        <!-- As a text field's (R-UI-267): the help sign after the label's last word, outside the label. -->
        <span class="field-label-line"
          ><label class="field-label help-anchor" [for]="id">{{ label() }}</label><quader-help [text]="help()" [about]="label()"
        /></span>
      } @else {
        <label class="field-label" [for]="id">{{ label() }}</label>
      }
      <span class="field-busy-wrap">
      <select
        class="select-input"
        [class]="'field-w-' + width()"
        [id]="id"
        [name]="name()"
        [disabled]="loading() !== null"
        [attr.aria-busy]="loading() !== null ? 'true' : null"
        [attr.aria-invalid]="shownError() ? 'true' : null"
        [attr.aria-describedby]="describedBy()"
        (change)="value.set($any($event.target).value)"
        (blur)="rule.touched()"
      >
        @if (loading(); as text) {
          <option value="" selected>{{ text }}</option>
        } @else {
          @for (o of options(); track o.value) {
            <option [value]="o.value" [selected]="o.value === value()">{{ o.label }}</option>
          }
        }
      </select>
      @if (loading() !== null) {
        <!-- The options load: the spinner inside the held select, before its arrow, after the delay of every load (R-UI-217). -->
        <quader-spinner class="field-busy quader-spinner-delayed" />
      }
      </span>
      @if (hint()) {
        <p class="hint" [id]="id + '-hint'">{{ hint() }}</p>
      }
    </div>
    @if (shownError(); as text) {
      <p class="field-error" [id]="id + '-error'">{{ text }}</p>
    }
  `,
  imports: [Help, Spinner],
  styles: `
    :host {
      display: inline-block;
      max-inline-size: 100%;
    }

    :host(.full) {
      display: block;
    }
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-3);
    }
    .field:has(+ .field-error) {
      margin-block-end: var(--quader-space-1);
    }
    .hint {
      margin: 0;
    }
    .field-error {
      margin: 0 0 var(--quader-space-3);
      color: var(--quader-status-bad);
      font: var(--quader-type-body-small);
    }
  `,
})
export class SelectField {
  readonly label = input.required<string>();
  readonly options = input.required<readonly SelectOption[]>();
  readonly value = model('');
  readonly name = input('');
  /** The screen's own check, as the text field's; the answer's refusal is `refusal` with its `pointer`. */
  readonly error = input<string | null>(null);
  /** The refused answer whose problem at `pointer` the select shows until its value changes (Q-UI-2562). */
  readonly refusal = input<ApiError | null | undefined>(null);
  /** The member of the request the select edits. */
  readonly pointer = input<string | null>(null);
  /** The form's own sentence of the answer's problem at `pointer`, as the text field's. */
  readonly words = input<ProblemWords | null>(null);
  /**
   * The field width (Q-UI-334): a choice is `name`; `full` where the select fills its line; `fit` as wide as its longest option and the
   * arrow, for a short choice that stands alone (a lifetime of "30 days", Q-UI-1793), never wider than its column.
   */
  readonly width = input<Extract<FieldWidth, 'name' | 'full'> | 'fit'>('name');
  /** What the select says while its options load, such as "Loading projects…"; null once they are there. */
  readonly loading = input<string | null>(null);
  /** What the setting does, behind the help sign after the label (R-UI-267); empty for none. */
  readonly help = input('');
  /** A sentence under the select, as a text field's hint; empty for none. */
  readonly hint = input('');

  protected readonly id = `quader-select-${nextFieldId++}`;
  protected readonly rule = revealRule();
  /** The error once the field was touched or its form submitted (`revealRule`); the answer's until the value changes (`standingFieldError`). */
  private readonly standing = standingFieldError(this.error, this.refusal, this.pointer, this.words);
  protected readonly shownError = computed(() => (this.rule.reveal() ? this.standing() : null));
  protected readonly describedBy = computed(
    () => [this.hint() ? this.id + '-hint' : '', this.shownError() ? this.id + '-error' : ''].filter((s) => s !== '').join(' ') || null,
  );
}
