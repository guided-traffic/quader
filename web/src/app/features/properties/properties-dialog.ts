import { formatNumber } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, LOCALE_ID, computed, inject, resource, signal } from '@angular/core';
import { AgentForms, AgentMark, AgentMarks, FillOutcome } from '../../shared/agent-fill';
import { ItemPropertiesReach, PropertiesApi, PropertyDefinition } from '../../api/properties-api';
import { ApiError } from '../../api/problem';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { DIRECTION_MARKS, codePointOf, controlsIn, markedText } from '../../shared/direction-marks';
import { Busy } from '../../shared/ui/busy';
import { Checkbox } from '../../shared/ui/checkbox';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle } from '../../shared/ui/dialog';
import { Loading } from '../../shared/ui/loading';
import { nameOf } from '../repositories/content/file-paths';
import {
  KeyProblem,
  PropertyEntry,
  PropertyRow,
  ValueProblem,
  definitionOf,
  keyProblem,
  patchOf,
  reservedPrefixOf,
  rowFor,
  rowsOf,
  suggestionsOf,
  valueProblem,
} from './property-rules';
import { fileWords } from '../../shared/blob-name';

export interface PropertiesDialogData {
  /** `<project>/<key>` of the repository that holds the item. */
  readonly repository: string;
  readonly path: string;
  /** What the page names the folder by where its own name is a hash (R-UI-283). */
  readonly title?: string;
  /** A folder: **Also apply to everything below** is offered. */
  readonly folder: boolean;
  /** The item's own keys as stored, the reserved ones left out. */
  readonly own: readonly PropertyEntry[];
  readonly reservedPrefixes: readonly string[];
}

let nextRowId = 1;
const newId = (): number => nextRowId++;

/**
 * **Edit properties** of a file, a folder or a version's file (storage.md R-STOR-020, Q-UI-1841): a row per key with its
 * values; a key a property set of the repository defines takes the set's form (one of its values, or several), and the sets' keys not
 * yet set are offered under the rows, each with its default in the field (R-STOR-021). A folder's change can reach everything below it
 * (`recursive`): once its box is ticked, the number of files and folders below stands under it before anything is saved, and a change past
 * the bound of one change cannot be saved (Q-UI-51531). Saves one merge patch of what changed and closes with `true`; a refusal stays in the dialog, whole.
 */
@Component({
  selector: 'quader-properties-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AgentMark, Busy, Checkbox, DialogClose, DialogTitle, ErrorNotice, Loading],
  template: `
    <h2 quaderDialogTitle data-agent-form="patchItemProperties" i18n="@@props.dialog.title">Edit properties</h2>
    <div class="dialog-body">
      <p class="props-of">
        <span class="material-icons" aria-hidden="true">{{ data.folder ? 'folder' : 'description' }}</span><code translate="no">{{ name }}</code>
      </p>
      @if (rows().length === 0) {
        <p class="hint" data-testid="props-dialog-empty" i18n="@@props.dialog.empty">No properties yet. Add one, or take one of the property sets below.</p>
      }
      <div class="props-rows" role="list">
        @for (r of rows(); track r.id; let i = $index) {
          <div class="props-item" role="listitem" [attr.data-key]="r.key">
          <div class="props-row">
            <div class="props-key">
              @if (r.stored || r.definition) {
                <span class="field-label" [id]="'prop-key-' + r.id"><code translate="no">{{ r.key }}</code></span>
              } @else {
                <input
                  class="text-input props-key-input"
                  type="text"
                  autocomplete="off"
                  spellcheck="false"
                  [id]="'prop-key-' + r.id"
                  [attr.list]="keysListId"
                  [attr.aria-label]="keyLabel"
                  placeholder="Key"
                  i18n-placeholder="@@props.dialog.key"
                  [value]="r.key"
                  [attr.aria-invalid]="keyError(r) ? 'true' : null"
                  (input)="setKey(r.id, $any($event.target).value)"
                />
              }
            </div>
            <div class="props-values-edit">
              @if (isChoice(r)) {
                @if (r.definition!.valueType === 'single') {
                  <select
                    class="select-input"
                    [attr.aria-labelledby]="'prop-key-' + r.id"
                    (change)="setValues(r.id, [$any($event.target).value])"
                  >
                    @for (a of choicesOf(r); track a) {
                      <option [value]="a" [selected]="a === r.values[0]" translate="no">{{ marked(a) }}</option>
                    }
                  </select>
                } @else {
                  <div class="props-choices" role="group" [attr.aria-labelledby]="'prop-key-' + r.id">
                    @for (a of choicesOf(r); track a) {
                      <quader-checkbox [checked]="r.values.includes(a)" (checkedChange)="toggle(r.id, a, $event)"
                        ><span translate="no">{{ marked(a) }}</span></quader-checkbox
                      >
                    }
                  </div>
                }
              } @else {
                @for (v of r.values; track $index; let j = $index) {
                  <div class="props-value-line">
                    <input
                      class="text-input props-value-input"
                      type="text"
                      autocomplete="off"
                      spellcheck="false"
                      [attr.aria-label]="valueLabel(r, j)"
                      [value]="v"
                      [attr.aria-invalid]="valueError(v) ? 'true' : null"
                      [attr.aria-describedby]="directionNote(r, j) ? 'prop-direction-' + r.id + '-' + j : null"
                      (input)="setValue(r.id, j, $any($event.target).value)"
                    />
                    @if (r.values.length > 1) {
                      <button class="btn btn-tertiary btn-icon" type="button" [attr.aria-label]="removeValueLabel(r, j)" (click)="removeValue(r.id, j)">
                        <span class="material-icons" aria-hidden="true">close</span>
                      </button>
                    }
                  </div>
                }
                <button class="btn btn-tertiary props-add-value" type="button" (click)="addValue(r.id)">
                  <span class="material-icons" aria-hidden="true">add</span>
                  <ng-container i18n="@@props.dialog.add-value">Add value</ng-container>
                </button>
              }
            </div>
            <button class="btn btn-tertiary btn-icon props-remove" type="button" [attr.aria-label]="removeLabel(r, i)" (click)="removeRow(r.id)">
              <span class="material-icons" aria-hidden="true">delete</span>
            </button>
          </div>
          <!-- The row's refusals under it, across its columns: the key's, then each value's, with what a field cannot draw of it. -->
          @if (keyError(r); as e) {
            <p class="field-error" data-testid="props-key-error">{{ e }}</p>
          }
          @for (v of r.values; track $index; let j = $index) {
            @if (valueError(v); as e) {
              <p class="field-error">{{ e }}</p>
            }
            @if (directionNote(r, j); as n) {
              <p class="hint props-direction" [id]="'prop-direction-' + r.id + '-' + j">{{ n }}</p>
            }
          }
          <quader-agent-mark [on]="marks.has(r.key)" />
          </div>
        }
      </div>
      <datalist [id]="keysListId">
        @for (s of suggestions(); track s.definition.property) {
          <option [value]="s.definition.property"></option>
        }
      </datalist>
      <button class="btn btn-default props-add" type="button" data-testid="props-add" (click)="addRow()">
        <span class="material-icons" aria-hidden="true">add</span>
        <ng-container i18n="@@props.dialog.add">Add property</ng-container>
      </button>

      @if (setsFailure(); as f) {
        <quader-error-notice [error]="f" (retry)="setsFailure.retry()" />
      } @else if (setsRead.isLoading() && !setsRead.hasValue()) {
        <quader-loading i18n="@@props.dialog.sets-loading">Loading the property sets.</quader-loading>
      } @else if (suggestions().length > 0) {
        <div class="props-suggest" data-testid="props-suggest">
          <span class="field-label" i18n="@@props.dialog.suggest">From the property sets</span>
          <div class="props-suggest-keys">
            @for (s of suggestions(); track s.definition.property) {
              <button class="btn btn-default props-suggest-key" type="button" [attr.title]="s.set" (click)="take(s.definition)">
                <span class="material-icons" aria-hidden="true">add</span><code translate="no">{{ s.definition.property }}</code>
              </button>
            }
          </div>
        </div>
      }

      @if (data.folder) {
        <div class="props-recursive">
          <quader-checkbox [checked]="recursive()" [help]="recursiveHelp" [about]="recursiveName" (checkedChange)="recursive.set($event)"
            ><ng-container i18n="@@props.dialog.recursive">Also apply to everything below</ng-container></quader-checkbox
          >
          @if (recursive()) {
            <div class="props-reach" role="status" data-testid="props-reach">
              @if (reachFailure(); as f) {
                <quader-error-notice [error]="f" (retry)="reachFailure.retry()" />
              } @else if (reach(); as r) {
                <p [class.field-error]="r.tooMany" [class.hint]="!r.tooMany">{{ reachText(r) }}</p>
              } @else {
                <quader-loading i18n="@@props.dialog.reach-loading">Counting what is below this folder.</quader-loading>
              }
            </div>
          }
        </div>
      }
      @if (failure(); as f) {
        <quader-error-notice [error]="f" />
      }
    </div>
    <div class="dialog-actions">
      <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@props.dialog.cancel">Cancel</button>
      <button class="btn btn-confirm" type="button" data-testid="props-save" [disabled]="busy() || !changed() || invalid() || held()" [quaderBusy]="busy()" (click)="save()">
        <ng-container i18n="@@props.dialog.save">Save properties</ng-container>
      </button>
    </div>
  `,
  styles: `
    /* The item's icon beside the first line of its name, which may wrap. */
    .props-of {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
      margin-block: 0 var(--quader-space-3);
    }
    .props-of .material-icons {
      flex: none;
      font-size: 1.125rem;
      margin-block: calc((var(--quader-line) - 1.125rem) / 2);
    }
    .props-of code {
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }
    .props-rows {
      container-type: inline-size;
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-3);
      margin-block-end: var(--quader-space-3);
    }
    /* Key, values and the row's remove on one line; the key as wide as a key of a set usually is, the values the rest. */
    .props-row {
      display: grid;
      grid-template-columns: minmax(0, 14rem) minmax(0, 1fr) auto;
      gap: var(--quader-space-1) var(--quader-space-3);
      align-items: start;
    }
    .props-item :is(.field-error, .props-direction) {
      margin: var(--quader-space-1) 0 0;
    }
    .props-key {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      min-inline-size: 0;
    }
    /* The key on the middle of its first field's line: a field is a control high. */
    .props-key .field-label {
      padding-block-start: calc((var(--quader-control-height) - var(--quader-line)) / 2);
      overflow-wrap: anywhere;
    }
    .props-key-input {
      inline-size: 100%;
    }
    .props-values-edit {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--quader-space-1);
      min-inline-size: 0;
    }
    .props-value-line {
      display: flex;
      align-items: center;
      gap: var(--quader-space-1);
      inline-size: 100%;
    }
    .props-value-input {
      flex: 1 1 auto;
      min-inline-size: 0;
    }
    /* As high as a field, so that the key and the row's remove stand on the boxes' middle. */
    .props-choices {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1) var(--quader-space-4);
      min-block-size: var(--quader-control-height);
    }
    /* A phone: the key above its values, the remove beside the key. */
    @container (max-width: 28rem) {
      .props-row {
        grid-template-columns: minmax(0, 1fr) auto;
      }
      .props-values-edit {
        grid-column: 1 / -1;
        grid-row: 2;
      }
      .props-remove {
        grid-column: 2;
        grid-row: 1;
      }
    }
    .props-suggest {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block: var(--quader-space-4) 0;
    }
    .props-suggest-keys {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
    .props-suggest-key code {
      overflow-wrap: anywhere;
    }
    .props-recursive {
      margin-block-start: var(--quader-space-4);
    }
    /* Under the box's words, not under the box. */
    .props-reach {
      margin-inline-start: calc(1rem + var(--quader-space-2));
    }
    .props-reach p {
      margin-block: var(--quader-space-1) 0;
    }
  `,
})
export class PropertiesDialog {
  protected readonly data = inject<PropertiesDialogData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, PropertiesDialog>>(DialogRef);
  private readonly api = inject(PropertiesApi);

  protected readonly name = this.data.title ?? (this.data.folder ? nameOf(this.data.path) : fileWords(this.data.path));
  protected readonly keysListId = `prop-keys-${newId()}`;

  /** The repository's sets: their keys are offered, their definitions shape a row (R-STOR-021). */
  protected readonly setsRead = resource({ loader: () => this.api.repositorySets(this.data.repository) });
  protected readonly setsFailure = failureOf(this.setsRead);
  private readonly sets = computed(() => valueOf(this.setsRead) ?? []);

  private readonly edited = signal<PropertyRow[] | null>(null);
  /** The rows: the stored keys with the definitions the sets give them, once the sets are read, and every edit since. */
  protected readonly rows = computed<readonly PropertyRow[]>(() => {
    const e = this.edited();
    if (e) return e;
    return rowsOf(this.data.own, this.sets(), newId);
  });
  protected readonly suggestions = computed(() => suggestionsOf(this.sets(), this.rows()));
  protected readonly recursive = signal(false);
  /** What the change writes below the folder, counted once the box is ticked and again with each tick (Q-UI-51531). */
  private readonly reachRead = resource({
    params: () => (this.data.folder && this.recursive() ? { path: this.data.path } : undefined),
    loader: ({ params }) => this.api.reach(this.data.repository, params.path),
  });
  protected readonly reach = computed(() => valueOf(this.reachRead) ?? null);
  protected readonly reachFailure = failureOf(this.reachRead);
  /** Saving waits for the count and stays off past the bound; a count that failed holds nothing back, the server decides the change. */
  protected readonly held = computed(() => this.recursive() && this.reachFailure() === null && (this.reach()?.tooMany ?? true));
  protected readonly busy = signal(false);
  protected readonly failure = signal<ApiError | null>(null);

  protected readonly patch = computed(() => patchOf(this.data.own, this.rows()));
  protected readonly changed = computed(() => Object.keys(this.patch()).length > 0);
  protected readonly invalid = computed(() => this.rows().some((r) => this.keyProblemOf(r) !== null || r.values.some((v) => valueProblem(v) !== null)));

  /** The keys the assistant set or removed (R-AGENT-014). */
  protected readonly marks = new AgentMarks();

  constructor() {
    // The patch's members are the properties' keys: a fill sets a key's values or, with null, removes it (R-AGENT-011).
    inject(AgentForms).register({ form: 'patchItemProperties', values: () => this.patch(), fill: (v) => this.agentFill(v) }, inject(DestroyRef));
  }

  private agentFill(values: Readonly<Record<string, unknown>>): FillOutcome {
    const set: string[] = [];
    const refused: { member: string; reason: string }[] = [];
    for (const [key, value] of Object.entries(values)) {
      const own = this.rows().find((r) => r.key === key);
      const others = this.rows().filter((r) => r !== own).map((r) => r.key);
      const problem = own?.stored ? null : keyProblem(key, this.data.reservedPrefixes, others);
      if (problem !== null) {
        refused.push({ member: key, reason: `The key ${key} is not allowed here (${problem}).` });
        continue;
      }
      if (value === null) {
        // The removed row is gone with its mark: the dialog's save names what it removes.
        if (own) this.removeRow(own.id);
        set.push(key);
        continue;
      }
      const list = typeof value === 'string' ? [value] : value;
      if (!Array.isArray(list) || list.length === 0 || !list.every((x) => typeof x === 'string' && valueProblem(x) === null)) {
        refused.push({ member: key, reason: `${key} takes a list of values (texts without line breaks), or null to remove the property.` });
        continue;
      }
      const definition = own?.definition ?? definitionOf(key, this.sets());
      const allowed = definition?.allowedValues ?? [];
      if (allowed.length > 0 && !list.every((x) => allowed.includes(x as string))) {
        refused.push({ member: key, reason: `${key} takes values of its property set: ${allowed.join(', ')}.` });
        continue;
      }
      if (own) this.setValues(own.id, list as string[]);
      else this.update((rows) => [...rows, { id: newId(), key, values: [...(list as string[])], stored: false, definition }]);
      this.marks.mark(key, () => this.rows().find((r) => r.key === key)?.values ?? null);
      set.push(key);
    }
    return { set, refused };
  }

  protected readonly keyLabel = $localize`:@@props.dialog.key:Key`;
  protected readonly recursiveName = $localize`:@@props.dialog.recursive:Also apply to everything below`;
  protected readonly recursiveHelp = $localize`:@@props.dialog.recursive-help:The keys you change here are set or removed on every file and folder below this folder as well. The others keep their own properties.`;

  private readonly locale = inject(LOCALE_ID);
  /** The count in a sentence: the folder itself is named, the files and folders below it counted. */
  protected reachText(r: ItemPropertiesReach): string {
    const n = (v: number): string => formatNumber(v, this.locale, '1.0-0');
    if (r.tooMany) {
      return $localize`:@@props.dialog.reach-too-many:Too many files and folders for one change: the most is ${n(r.limit)}:limit:. Change a folder further down.`;
    }
    const below = r.items - 1;
    if (below === 0) return $localize`:@@props.dialog.reach-none:Nothing is below this folder.`;
    if (below === 1) return $localize`:@@props.dialog.reach-one:Changes this folder and 1\u00a0file or folder below it.`;
    return $localize`:@@props.dialog.reach-many:Changes this folder and ${n(below)}:count:\u00a0files and folders below it.`;
  }

  private update(f: (rows: PropertyRow[]) => PropertyRow[]): void {
    this.edited.set(f([...this.rows()]));
  }

  private change(id: number, f: (r: PropertyRow) => PropertyRow): void {
    this.update((rows) => rows.map((r) => (r.id === id ? f(r) : r)));
  }

  /** The key takes the set's form: one of its values, or several. */
  protected isChoice(r: PropertyRow): boolean {
    return r.definition !== null && r.definition.valueType !== 'any' && r.definition.allowedValues.length > 0;
  }

  /** A choice's words: the browser draws them as plain text, so a bidirectional control stands in them by its short name. */
  protected readonly marked = markedText;

  /** The allowed values of a set's key, with a stored value the set no longer allows kept, so that it shows as it is. */
  protected choicesOf(r: PropertyRow): readonly string[] {
    const allowed = r.definition?.allowedValues ?? [];
    return [...allowed, ...r.values.filter((v) => v !== '' && !allowed.includes(v))];
  }

  protected setKey(id: number, key: string): void {
    this.change(id, (r) => ({ ...r, key: key.trim(), definition: definitionOf(key.trim(), this.sets()) }));
  }

  protected setValue(id: number, index: number, value: string): void {
    this.change(id, (r) => ({ ...r, values: r.values.map((v, i) => (i === index ? value : v)) }));
  }

  protected setValues(id: number, values: readonly string[]): void {
    this.change(id, (r) => ({ ...r, values: [...values] }));
  }

  protected toggle(id: number, value: string, on: boolean): void {
    this.change(id, (r) => ({ ...r, values: on ? [...r.values.filter((v) => v !== ''), value] : r.values.filter((v) => v !== value) }));
  }

  protected addValue(id: number): void {
    this.change(id, (r) => ({ ...r, values: [...r.values, ''] }));
  }

  protected removeValue(id: number, index: number): void {
    this.change(id, (r) => ({ ...r, values: r.values.filter((_, i) => i !== index) }));
  }

  protected addRow(): void {
    this.update((rows) => [...rows, { id: newId(), key: '', values: [''], stored: false, definition: null }]);
  }

  protected removeRow(id: number): void {
    this.update((rows) => rows.filter((r) => r.id !== id));
  }

  /** A key of a set, with its default in its field. */
  protected take(definition: PropertyDefinition): void {
    this.update((rows) => [...rows, rowFor(definition, newId())]);
  }

  /** A stored key is not written again, so its spelling is no reason against saving the others. */
  private keyProblemOf(r: PropertyRow): KeyProblem | null {
    if (r.stored) return null;
    const others = this.rows()
      .filter((o) => o.id !== r.id)
      .map((o) => o.key);
    return keyProblem(r.key, this.data.reservedPrefixes, others);
  }

  protected keyError(r: PropertyRow): string | null {
    const p = this.keyProblemOf(r);
    // An empty key says nothing until the row has a value: a row just added is not yet an error.
    if (p === 'empty' && r.values.every((v) => v === '')) return null;
    return p === null ? null : keyWords(p, r.key, this.data.reservedPrefixes);
  }

  protected valueError(v: string): string | null {
    const p = valueProblem(v);
    return p === null ? null : valueWords(p);
  }

  /**
   * A field and a choice draw no mark for a bidirectional control, so the row says which ones a value holds (Q-STOR-80000); of several
   * values, which value it is.
   */
  protected directionNote(r: PropertyRow, j: number): string | null {
    const held = controlsIn(r.values[j]!).map((c) => `${DIRECTION_MARKS.get(c)} (${codePointOf(c)})`);
    if (held.length === 0) return null;
    const note =
      held.length === 1
        ? $localize`:@@props.value.direction:This value holds a character that changes the direction of the text: ${held[0]}:mark:. It is kept.`
        : $localize`:@@props.value.directions:This value holds characters that change the direction of the text: ${held.join(', ')}:marks:. They are kept.`;
    return r.values.length > 1 ? `${$localize`:@@props.value.nth:Value ${j + 1}:n::`} ${note}` : note;
  }

  protected valueLabel(r: PropertyRow, j: number): string {
    return r.values.length > 1 ? $localize`:@@props.dialog.value-n:Value ${j + 1}:n: of ${r.key}:key:` : $localize`:@@props.dialog.value-of:Value of ${r.key}:key:`;
  }

  protected removeValueLabel(r: PropertyRow, j: number): string {
    return $localize`:@@props.dialog.remove-value:Remove value ${j + 1}:n: of ${r.key}:key:`;
  }

  protected removeLabel(r: PropertyRow, i: number): string {
    return r.key ? $localize`:@@props.dialog.remove:Remove ${r.key}:key:` : $localize`:@@props.dialog.remove-row:Remove property ${i + 1}:n:`;
  }

  protected async save(): Promise<void> {
    if (this.busy() || !this.changed() || this.invalid() || this.held()) return;
    this.busy.set(true);
    this.failure.set(null);
    try {
      await this.api.change(this.data.repository, this.data.path, this.patch(), this.data.folder && this.recursive());
      this.ref.close(true);
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}

function keyWords(p: KeyProblem, key: string, prefixes: readonly string[]): string {
  switch (p) {
    case 'empty':
      return $localize`:@@props.key.empty:Enter a key.`;
    case 'long':
      return $localize`:@@props.key.long:A key has at most 255\u00a0characters.`;
    case 'character':
      return $localize`:@@props.key.character:A key has no = , ; or | and no control or invisible characters.`;
    case 'space':
      return $localize`:@@props.key.space:A key does not start or end with a space.`;
    case 'reserved': {
      const prefix = reservedPrefixOf(key, prefixes) ?? '';
      return $localize`:@@props.key.reserved:Keys below ${prefix}:prefix: are set by Quader.`;
    }
    case 'twice':
      return $localize`:@@props.key.twice:This key is set above.`;
  }
}

function valueWords(p: ValueProblem): string {
  return p === 'long' ? $localize`:@@props.value.long:A value has at most 2,400\u00a0characters.` : $localize`:@@props.value.character:A value has no control characters but tab.`;
}
