import { Component, ElementRef, computed, inject, input, model, signal } from '@angular/core';
import { ApiError } from '../../api/problem';
import { announceEdit } from '../../shared/field-edit';
import { ProblemWords, standingFieldError } from '../../shared/field-errors';
import { Spinner } from '../../shared/ui/spinner';

let nextPickerId = 1;

/**
 * A list of names the user builds one entry at a time (the policies and groups of a mapping, R-UI-035): the chosen names as
 * removable chips, and below them one control from the start, whatever the list's state (Q-UI-334): a text field that suggests
 * the `options` as the user types (a combobox through the platform's `datalist`, so a long list stays usable) and **Add**.
 * While the options load, the field is held and says so; a name picked from the suggestions is added at once. A name that is
 * not among the options can still be typed, because the server is the one that knows whether it exists (`unknown_policy`);
 * where the options could not be read (`options` null) that is the only way. An add or a remove is an edit of the field: the picker
 * announces it (`announceEdit`), so the refusal at its `pointer` leaves, and with it a summary's line (Q-UI-2578).
 */
@Component({
  selector: 'quader-ci-name-picker',
  imports: [Spinner],
  template: `
    <div class="picker">
      <span class="label" [id]="id + '-label'">{{ label() }}</span>
      @if (value().length > 0) {
        <ul class="chips" [attr.aria-labelledby]="id + '-label'">
          @for (v of value(); track v) {
            <li class="chip">
              <span class="chip-name" translate="no" [attr.title]="v">{{ v }}</span>
              @if (!readonly()) {
                <button type="button" class="chip-remove" (click)="remove(v)" [attr.aria-label]="removeLabel(v)">
                  <span class="material-icons" aria-hidden="true">close</span>
                </button>
              }
            </li>
          }
        </ul>
      } @else {
        <p class="none" i18n="@@ci.picker.none">None.</p>
      }
      @if (!readonly()) {
        <div class="add">
          <label class="visually-hidden" [for]="id + '-input'">{{ addLabel() }}</label>
          <span class="field-wrap field-busy-wrap">
          <input
            #field
            class="text-input field-w-name"
            [id]="id + '-input'"
            autocomplete="off"
            spellcheck="false"
            [attr.list]="id + '-options'"
            [disabled]="loading() !== null"
            [attr.aria-busy]="loading() !== null ? 'true' : null"
            [placeholder]="loading() ?? addLabel()"
            (input)="typed.set(field.value)"
            (change)="pickedFromList(field)"
            (keydown.enter)="$event.preventDefault(); add(field)"
          />
          @if (loading() !== null) {
            <!-- The names load: the spinner inside the held field, at its end, after the delay of every load (R-UI-217). -->
            <quader-spinner class="field-busy quader-spinner-delayed" />
          }
          </span>
          <datalist [id]="id + '-options'">
            @for (o of available(); track o) {
              <option [value]="o"></option>
            }
          </datalist>
          <button class="btn btn-default" type="button" [attr.aria-describedby]="id + '-label'" [disabled]="loading() !== null || typed().trim() === ''" (click)="add(field)" i18n="@@ci.picker.add">Add</button>
        </div>
      }
      @if (standing(); as text) {
        <p class="field-error">{{ text }}</p>
      }
    </div>
  `,
  styles: `
    .field-wrap {
      flex: 0 1 var(--quader-field-width-name);
      min-inline-size: 0;
    }
    .picker {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
    }
    .label {
      font: var(--quader-type-label-large);
    }
    .chips {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
      margin: 0;
      padding: 0;
      list-style: none;
    }
    /* A chip is one line, at most as wide as the field: a long name is cut with an ellipsis, the whole in its title; a policy of 47
       characters broke its chip into two lines at 390 px (2026-11-25). */
    .chip {
      display: inline-flex;
      align-items: center;
      gap: var(--quader-space-1);
      max-inline-size: 100%;
      min-inline-size: 0;
      white-space: nowrap;
      padding: 0 var(--quader-space-2);
      border: 1px solid var(--quader-border-strong);
      border-radius: var(--quader-pill-radius);
      background: var(--quader-surface-raised);
    }
    .chip-name {
      overflow: hidden;
      text-overflow: ellipsis;
      min-inline-size: 0;
    }
    .chip-remove {
      flex: none;
      display: inline-flex;
      padding: 0;
      border: 0;
      background: none;
      color: inherit;
      cursor: pointer;
    }
    .chip-remove .material-icons {
      font-size: 1rem;
    }
    .none {
      margin: 0;
      color: var(--quader-text-muted);
    }
    .add {
      display: flex;
      gap: var(--quader-space-2);
      align-items: center;
    }
    /* The field keeps its width and gives way on a narrow line, so **Add** stays beside it. */
    .add .text-input {
      flex: 1 1 auto;
      min-inline-size: 0;
    }
    .field-error {
      margin: 0;
      color: var(--quader-status-bad);
      font: var(--quader-type-body-small);
    }
    .visually-hidden {
      position: absolute;
      inline-size: 1px;
      block-size: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }
  `,
})
export class NamePicker {
  readonly label = input.required<string>();
  /** The field's name and its placeholder, such as "Add a policy". */
  readonly addLabel = input.required<string>();
  /** The names to suggest; null where they could not be read: then a typed name is the way. */
  readonly options = input<readonly string[] | null>(null);
  /** What the field says while the options load, such as "Loading policies…": it is held until then. Null once they are read. */
  readonly loading = input<string | null>(null);
  readonly value = model<readonly string[]>([]);
  readonly readonly = input(false);
  /** The screen's own check of the names, shown as it stands; a refusal of the answer is `refusal` with its `pointer` (Q-UI-2564). */
  readonly error = input<string | null>(null);
  /** The refused answer whose problem at `pointer` the picker shows until its names change (Q-UI-2562); null while there is none. */
  readonly refusal = input<ApiError | null | undefined>(null);
  /** The member of the request the names are, such as `/grants/policies`; a problem at it or below it (`/grants/policies/0`) is the picker's. */
  readonly pointer = input<string | null>(null);
  /** The form's own sentence of the answer's problem at `pointer`, as a text field's (Q-UI-2563). */
  readonly words = input<ProblemWords | null>(null);
  protected readonly standing = standingFieldError(this.error, this.refusal, this.pointer, this.words);
  private readonly host = inject(ElementRef<HTMLElement>).nativeElement as HTMLElement;

  protected readonly id = `quader-ci-picker-${nextPickerId++}`;
  protected readonly typed = signal('');
  protected readonly available = computed(() => (this.options() ?? []).filter((o) => !this.value().includes(o)));

  protected removeLabel(name: string): string {
    return $localize`:@@ci.picker.remove:Remove ${name}:name:`;
  }

  protected remove(name: string): void {
    this.value.set(this.value().filter((v) => v !== name));
    announceEdit(this.host);
  }

  /** A name taken from the suggestions is added at once; a typed one waits for **Add** or Enter. */
  protected pickedFromList(field: HTMLInputElement): void {
    if ((this.options() ?? []).includes(field.value.trim())) this.add(field);
  }

  /** Adds the field's name and empties the field. */
  protected add(field: HTMLInputElement): void {
    const name = field.value.trim();
    if (name && !this.value().includes(name)) {
      this.value.set([...this.value(), name]);
      announceEdit(this.host);
    }
    field.value = '';
    this.typed.set('');
  }
}
