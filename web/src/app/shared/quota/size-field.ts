import { Component, computed, input, model } from '@angular/core';
import { ProblemWords, standingFieldError } from '../field-errors';
import type { ApiError } from '../../api/problem';
import { Help } from '../ui/help';
import { SIZE_UNITS, SizeUnit } from './quota-model';

let nextId = 1;

/**
 * A size with its unit (storage.md R-STOR-029): the number in a field of a number's width and the unit, MiB, GiB or TiB, in a select
 * beside it, one line. Empty is none, which the placeholder says. What the setting does is its `help`, behind the help sign after the
 * label (R-UI-267); the error stands under the line. Read-only, the field keeps its value and the select its unit, both unchangeable.
 */
@Component({
  selector: 'quader-size-field',
  imports: [Help],
  template: `
    <div class="field">
      <span class="field-label-line"
        ><label class="field-label help-anchor" [for]="id">{{ label() }}</label><quader-help [text]="help()" [about]="label()"
      /></span>
      <span class="line">
        <input
          class="text-input field-w-number"
          type="text"
          inputmode="decimal"
          autocomplete="off"
          [id]="id"
          [name]="name()"
          [value]="text()"
          [readonly]="readonly()"
          [placeholder]="placeholder()"
          [attr.aria-invalid]="standingError() ? 'true' : null"
          [attr.aria-describedby]="standingError() ? id + '-error' : null"
          (input)="text.set($any($event.target).value)"
        />
        <select
          class="select-input"
          [attr.aria-label]="unitLabel"
          [disabled]="readonly()"
          (change)="unit.set($any($event.target).value)"
        >
          @for (u of units; track u) {
            <option [value]="u" [selected]="u === unit()" translate="no">{{ u }}</option>
          }
        </select>
      </span>
    </div>
    @if (standingError(); as e) {
      <p class="field-error" [id]="id + '-error'">{{ e }}</p>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .field {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-3);
    }
    .field:has(+ .field-error) {
      margin-block-end: var(--quader-space-1);
    }
    .line {
      display: inline-flex;
      gap: var(--quader-space-2);
    }
    .field-error {
      margin: 0 0 var(--quader-space-3);
      color: var(--quader-status-bad);
      font: var(--quader-type-body-small);
    }
  `,
})
export class SizeField {
  readonly label = input.required<string>();
  readonly help = input('');
  readonly name = input('');
  readonly text = model('');
  readonly unit = model<SizeUnit>('GiB');
  readonly readonly = input(false);
  /** The field's error, shown at once: the form that holds it decides when (after a save was attempted). */
  readonly error = input<string | null>(null);
  /** The refused answer whose problem at `pointer` the field shows until its value changes (Q-UI-2562); null while there is none. */
  readonly refusal = input<ApiError | null | undefined>(null);
  /** The member of the request the field edits: the answer's problem there or below it is the field's. */
  readonly pointer = input<string | null>(null);
  /** The form's own sentence of the answer's problem at `pointer`; null says it in its code's words (`fieldMessage`). */
  readonly words = input<ProblemWords | null>(null);
  /** The answer's refusal until the person changes the value, else the screen's check as it stands (`standingFieldError`, Q-UI-2564). */
  protected readonly standingError = standingFieldError(this.error, this.refusal, this.pointer, this.words);
  /** What an empty field means. */
  readonly emptyText = input('');

  protected readonly id = `quader-size-field-${nextId++}`;
  protected readonly units = SIZE_UNITS;
  protected readonly unitLabel = $localize`:@@quota.field.unit:Unit`;
  protected readonly placeholder = computed(() => this.emptyText());
}
