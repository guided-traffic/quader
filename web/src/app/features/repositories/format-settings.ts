import { NgTemplateOutlet } from '@angular/common';
import { Component, LOCALE_ID, computed, inject, input, model } from '@angular/core';
import { FieldProblem } from '../../api/problem';
import { fieldMessage } from '../../shared/field-errors';
import { Disclosure } from '../../shared/ui/disclosure';
import { GrowArea } from '../../shared/ui/grow-area';
import { InheritedSetting, InstallationValues } from './inherited-setting';
import { JsonObject } from '../../shared/merge-patch';
import {
  SettingNode,
  controlIdOf,
  numberOrText,
  shownValue,
  targetOf,
  valueAt,
  withValue,
} from './settings-schema';

type Of<K extends SettingNode['kind']> = Extract<SettingNode, { kind: K }>;

/** The rows a list's textarea shows at least, empty or short. */
const LIST_ROWS = 3;
/** The rows a block of text (a keyring) shows at least; a longer block stored folds behind its number of lines. */
const BLOCK_ROWS = 8;

function entriesOf(text: string): string[] {
  return text
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l.length > 0);
}

/** The part of a format's settings a group shows: its own settings, or the members of its `mirror` object (Q-UI-344). */
export type FormatPart = 'settings' | 'mirror';

function isMirrorNode(n: SettingNode): boolean {
  return n.path.length === 1 && n.path[0] === 'mirror';
}

/** The nodes of `part`: every node but the `mirror` object, or that object's members (empty when the format has none). */
export function formatPartNodes(nodes: readonly SettingNode[], part: FormatPart): readonly SettingNode[] {
  if (part === 'settings') return nodes.filter((n) => !isMirrorNode(n));
  const mirror = nodes.find(isMirrorNode);
  return mirror?.kind === 'group' ? mirror.children : [];
}

/**
 * The settings of a format, rendered from its settings schema (R-ARCH-004, R-UI-021, Q-UI-78): the
 * member named after the format, edited in place. Every member of the schema that applies to the
 * class gets a native control by its type; an object is a group of its members under a heading of
 * `headingLevel`, without a frame. Labels, descriptions and the labels of an enum's values are the
 * schema's texts in the reader's language (`settingNodes`, Q-UI-79, R-UI-088). An empty field, and a value equal to the default, leave the
 * setting to the format's default when the document is written (Q-UI-80).
 */
@Component({
  selector: 'quader-format-settings',
  imports: [Disclosure, GrowArea, NgTemplateOutlet, InheritedSetting],
  template: `
    <div class="format-settings" [id]="sectionId()" tabindex="-1">
      @for (e of errors(sectionId()); track $index) {
        <p class="field-error">{{ message(e) }}</p>
      }
      <ng-container *ngTemplateOutlet="list; context: { $implicit: shownNodes() }" />
    </div>

    <ng-template #list let-items>
      <div class="form-grid">
        @for (n of asNodes(items); track n.pointer) {
          @switch (n.kind) {
            @case ('group') {
              <div
                class="settings-group"
                role="group"
                [id]="n.id"
                tabindex="-1"
                [attr.aria-labelledby]="n.id + '-h'"
                [attr.aria-describedby]="describedBy(n)"
              >
                @switch (levelOf(n)) {
                  @case (3) {
                    <h3 class="group-heading" [id]="n.id + '-h'">{{ n.label }}</h3>
                  }
                  @case (4) {
                    <h4 class="group-heading" [id]="n.id + '-h'">{{ n.label }}</h4>
                  }
                  @default {
                    <h5 class="group-heading" [id]="n.id + '-h'">{{ n.label }}</h5>
                  }
                }
                <ng-container *ngTemplateOutlet="notes; context: { $implicit: n }" />
                <ng-container *ngTemplateOutlet="list; context: { $implicit: group(n).children }" />
              </div>
            }
            @case ('boolean') {
              <div class="field">
                <label class="check-row" [for]="n.id">
                  <input
                    type="checkbox"
                    [id]="n.id"
                    [checked]="checked(n)"
                    [attr.aria-invalid]="invalid(n)"
                    [attr.aria-describedby]="describedBy(n)"
                    (change)="set(n, $any($event.target).checked)"
                  />
                  <span>{{ n.label }}</span>
                </label>
                <ng-container *ngTemplateOutlet="notes; context: { $implicit: n }" />
              </div>
            }
            @case ('choice') {
              <!-- A choice of a few short values the format declares is as wide as its longest value (Q-UI-2118). -->
              <div class="field">
                <label class="field-label" [for]="n.id">{{ n.label }}</label>
                <select
                  class="select-input field-w-fit"
                  [id]="n.id"
                  [attr.aria-invalid]="invalid(n)"
                  [attr.aria-describedby]="describedBy(n)"
                  (change)="choose(n, $any($event.target).value)"
                >
                  @if (choice(n).fallback === undefined) {
                    <option value="" [selected]="selected(n) < 0" i18n="@@repo.format.automatic">Automatic</option>
                  }
                  @for (label of choice(n).labels; track $index) {
                    <option [value]="$index" [selected]="$index === selected(n)">
                      {{ label }}
                    </option>
                  }
                </select>
                <ng-container *ngTemplateOutlet="notes; context: { $implicit: n }" />
              </div>
            }
            @case ('list') {
              <div class="field">
                @if (listNode(n).options; as options) {
                  <fieldset class="check-list" [id]="n.id" tabindex="-1" [attr.aria-describedby]="describedBy(n)">
                    <legend class="field-label">{{ n.label }}</legend>
                    @for (o of options; track o; let i = $index) {
                      <label class="check-row">
                        <input
                          type="checkbox"
                          [id]="n.id + '-' + o"
                          [checked]="entries(n).includes(o)"
                          (change)="toggle(n, o, $any($event.target).checked)"
                        />
                        <span>{{ listNode(n).labels?.[i] ?? o }}</span>
                      </label>
                    }
                    <ng-container *ngTemplateOutlet="notes; context: { $implicit: n }" />
                  </fieldset>
                } @else {
                  <label class="field-label" [for]="n.id">{{ n.label }}</label>
                  <textarea
                    class="area-input field-w-full"
                    quaderGrow
                    [id]="n.id"
                    [rows]="listRows"
                    autocomplete="off"
                    spellcheck="false"
                    [readOnly]="isLocked(n)"
                    [value]="listText(n)"
                    [attr.aria-invalid]="invalid(n)"
                    [attr.aria-describedby]="listDescribedBy(n)"
                    (input)="typeList(n, $any($event.target).value)"
                    (blur)="showDefaultAgain(n, $event)"
                  ></textarea>
                  @if (isLocked(n)) {
                    <p class="hint" role="note" [id]="n.id + '-l'">
                      <span class="material-icons inline" aria-hidden="true">lock</span>
                      <ng-container i18n="@@repo.format.locked">Only an administrator of the installation can change this list.</ng-container>
                    </p>
                  } @else {
                    <p class="hint" [id]="n.id + '-l'" i18n="@@repo.format.list">One entry per line.</p>
                  }
                  <ng-container *ngTemplateOutlet="notes; context: { $implicit: n }" />
                }
              </div>
            }
            @case ('other') {
              <div class="field">
                <span class="field-label" [id]="n.id" tabindex="-1">{{ n.label }}</span>
                <ng-container *ngTemplateOutlet="notes; context: { $implicit: n }" />
                <p class="hint" i18n="@@repo.format.other">
                  This setting cannot be changed here. Set it through the API.
                </p>
                @if (current(n) !== undefined) {
                  <pre class="code-block" translate="no" tabindex="0">{{ show(current(n)) }}</pre>
                }
              </div>
            }
            @default {
              <div class="field">
                <label class="field-label" [for]="n.id">{{ n.label }}</label>
                @if (inherits(n)) {
                  <!-- A setting whose empty value follows the installation's (R-UI-084): the installation's figure or a value of its own. -->
                  <quader-inherited-setting
                    [pointer]="n.pointer"
                    [controlId]="n.id"
                    [label]="n.label"
                    [value]="current(n)"
                    [describedBy]="describedBy(n)"
                    [invalid]="invalid(n) !== null"
                    (valueChange)="set(n, $event)"
                  />
                } @else if (isMultiline(n)) {
                  <ng-template #block>
                    <textarea
                      class="area-input key-input"
                      quaderGrow
                      [id]="n.id"
                      [rows]="blockRows"
                      autocomplete="off"
                      spellcheck="false"
                      [value]="text(n)"
                      [attr.aria-invalid]="invalid(n)"
                      [attr.aria-describedby]="describedBy(n)"
                      (input)="type(n, $any($event.target).value)"
                      (blur)="showDefaultAgain(n, $event)"
                    ></textarea>
                  </ng-template>
                  @if (folded(n); as lines) {
                    <!-- A block longer than its rows (a keyring) is a detail: it grows the page only when it is asked for (R-UI-215). -->
                    <quader-disclosure class="whole-text" [inline]="true" [heading]="wholeText" [note]="linesNote(lines)">
                      <ng-container [ngTemplateOutlet]="block" />
                    </quader-disclosure>
                  } @else {
                    <ng-container [ngTemplateOutlet]="block" />
                  }
                } @else {
                  <input
                    class="text-input"
                    [class]="'field-w-' + widthOf(n)"
                    [id]="n.id"
                    [type]="isUrl(n) ? 'url' : 'text'"
                    [attr.inputmode]="inputMode(n)"
                    autocomplete="off"
                    spellcheck="false"
                    [value]="text(n)"
                    [attr.aria-invalid]="invalid(n)"
                    [attr.aria-describedby]="describedBy(n)"
                    (input)="type(n, $any($event.target).value)"
                    (blur)="showDefaultAgain(n, $event)"
                  />
                }
                <ng-container *ngTemplateOutlet="notes; context: { $implicit: n }" />
              </div>
            }
          }
        }
      </div>
    </ng-template>

    <ng-template #notes let-item>
      @let n = asNode(item);
      @if (n.description) {
        <p class="hint" [id]="n.id + '-d'">{{ n.description }}</p>
      }
      @for (e of errors(n.id); track $index) {
        <p class="field-error" [id]="n.id + '-e'">{{ message(e) }}</p>
      }
    </ng-template>
  `,
  styles: `
    // A group is a heading over its fields, as every other group of the page, without a frame (R-UI-088).
    .settings-group {
      min-inline-size: 0;

      > .hint {
        margin-block: var(--quader-space-1) 0;
      }

      .form-grid {
        margin-block: var(--quader-space-3) 0;
      }
    }

    // On the settings page a group heading is the size of the section's headings (repository-detail.scss, .details h3).
    .group-heading {
      margin: 0;
      font-size: var(--quader-text-size);
      font-weight: 600;
    }

    // In Advanced settings of the creation form it is the type of the form's other group headings (repository-create.scss).
    :host-context(.advanced-settings) .group-heading {
      margin-block-start: var(--quader-space-1);
      font: var(--quader-type-title-medium);
      font-weight: var(--quader-heading-weight);
    }

    // The options of a list are checkboxes under the setting's label, as any other field.
    .check-list {
      min-inline-size: 0;
      margin: 0;
      padding: 0;
      border: 0;

      legend {
        margin-block-end: var(--quader-space-1);
      }
    }
  `,
})
export class FormatSettings {
  /** The members of the schema that apply to the repository's class (`settingNodes`). */
  readonly nodes = input.required<readonly SettingNode[]>();
  /** The pointer of the format member in the document (`/npm`). */
  readonly pointer = input.required<string>();
  /** The content of the format member. */
  readonly value = model.required<JsonObject>();
  /** Server field problems by pointer (`ApiError.fieldErrors`). */
  readonly fieldErrors = input<ReadonlyMap<string, FieldProblem>>(new Map());
  /**
   * Which members it shows (R-UI-083, Q-UI-344): `settings` every member but the format's `mirror` object, `mirror` that object's
   * members, so that a mirror is one topic in the Mirror group.
   */
  readonly part = input<FormatPart>('settings');
  /**
   * The level of the heading of a group the part shows (an object of the schema): one below the heading the part stands under,
   * 3 under a section of the settings page (an `h2`), 4 under a group of the creation form's Advanced settings (an `h3`).
   */
  readonly headingLevel = input<3 | 4>(3);
  /**
   * The top-level members of the part this one shows, null for all; `omit` those it leaves to another (Q-UI-2360: RPM's paths of remote
   * members stand under Members of a virtual repository's form, not in its Advanced settings). Field problems follow what is shown.
   */
  readonly only = input<readonly string[] | null>(null);
  readonly omit = input<readonly string[]>([]);
  /** The top-level lists the reader may not change, shown read-only with the reason (`lockedSettings`). */
  readonly locked = input<readonly string[]>([]);

  protected readonly shownNodes = computed(() => {
    const only = this.only();
    const omit = this.omit();
    return formatPartNodes(this.nodes(), this.part()).filter(
      (n) => (only === null || only.includes(n.path[0] ?? '')) && !omit.includes(n.path[0] ?? ''),
    );
  });
  protected readonly sectionId = computed(() => {
    const only = this.only();
    // A part of some members is a section of its own beside the one of the rest, never named like a member's control.
    const id = controlIdOf(this.part() === 'mirror' ? `${this.pointer()}/mirror` : this.pointer());
    return only === null ? id : `${id}--${only.join('-')}`;
  });

  /** The field problems of the member by the id of the control that shows them. */
  private readonly problems = computed(() => {
    const prefix = this.pointer();
    const byId = new Map<string, FieldProblem[]>();
    for (const [pointer, problem] of this.fieldErrors()) {
      if (pointer !== prefix && !pointer.startsWith(`${prefix}/`)) continue;
      const top = pointer.slice(prefix.length + 1).split('/')[0] ?? '';
      if (this.omit().includes(top) || (this.only() !== null && !this.only()!.includes(top)))
        continue;
      const id = targetOf(this.shownNodes(), pointer, this.sectionId());
      byId.set(id, [...(byId.get(id) ?? []), problem]);
    }
    return byId;
  });

  protected errors(id: string): readonly FieldProblem[] {
    return this.problems().get(id) ?? [];
  }

  protected message(problem: FieldProblem): string {
    return fieldMessage(problem);
  }

  protected invalid(n: SettingNode): 'true' | null {
    return this.errors(n.id).length > 0 ? 'true' : null;
  }

  protected describedBy(n: SettingNode): string | null {
    const ids = [n.description ? `${n.id}-d` : null, this.errors(n.id).length > 0 ? `${n.id}-e` : null].filter(
      (id) => id !== null,
    );
    return ids.length > 0 ? ids.join(' ') : null;
  }

  // Template variables of an ng-template are untyped; these restore the type.
  protected asNodes(items: unknown): readonly SettingNode[] {
    return items as readonly SettingNode[];
  }

  protected asNode(item: unknown): SettingNode {
    return item as SettingNode;
  }

  protected group(n: SettingNode): Of<'group'> {
    return n as Of<'group'>;
  }

  /** The heading level of a group: `headingLevel` for one the part shows directly, one more for each object it lies in. */
  protected levelOf(n: SettingNode): number {
    const depth = n.path.length - (this.part() === 'mirror' ? 2 : 1);
    return this.headingLevel() + depth;
  }

  protected choice(n: SettingNode): Of<'choice'> {
    return n as Of<'choice'>;
  }

  /** The field width of a line (Q-UI-335): the member's, `name` for a construct without one. */
  protected widthOf(n: SettingNode): string {
    return n.kind === 'text' || n.kind === 'number' ? n.width : 'name';
  }

  protected inputMode(n: SettingNode): string | null {
    return n.kind === 'number' ? (n.integer ? 'numeric' : 'decimal') : null;
  }

  protected listNode(n: SettingNode): Of<'list'> {
    return n as Of<'list'>;
  }

  protected isMultiline(n: SettingNode): boolean {
    return n.kind === 'text' && n.multiline;
  }

  /** What the user typed into a list, so that a blank line being typed is not rewritten under the cursor. */
  private readonly drafts = new Map<string, string>();

  /** The entries in effect: the one set, else the schema default. */
  protected entries(n: SettingNode): readonly string[] {
    const v = this.effective(n);
    return Array.isArray(v) ? v.filter((e): e is string => typeof e === 'string') : [];
  }

  /** The list as text: what is set, else the schema default (R-UI-084), and a blank line being typed stays. */
  protected listText(n: SettingNode): string {
    const current = this.current(n);
    const set = Array.isArray(current) ? current.map(String) : [];
    const draft = this.drafts.get(n.id);
    if (draft !== undefined && JSON.stringify(entriesOf(draft)) === JSON.stringify(set)) return draft;
    return current === undefined ? this.entries(n).join('\n') : set.join('\n');
  }

  /** The least rows of a list's textarea; it grows with its entries as they wrap (R-UI-215, `quaderGrow`). */
  protected readonly listRows = LIST_ROWS;
  /** The least rows of a block of text; it grows with its lines as well. */
  protected readonly blockRows = BLOCK_ROWS;
  protected readonly wholeText = $localize`:@@repo.format.block.whole:Show the whole text`;
  private readonly numbers = new Intl.NumberFormat(inject(LOCALE_ID));
  /** Whether a block folds, decided when it first holds text: a block that grows past its rows while it is typed stays open. */
  private readonly folds = new Map<string, boolean>();

  /**
   * The number of lines a block that stands folded holds now, or 0: a block of more lines than its rows, as it first holds text (a
   * keyring of a thousand lines would otherwise make the page tens of thousands of pixels long the moment its section opens).
   */
  protected folded(n: SettingNode): number {
    const text = this.text(n);
    // An emptied block forgets its fold: a preset's keyring left behind when its URL changes must not fold the key pasted after it.
    if (text === '') {
      this.folds.delete(n.id);
      return 0;
    }
    const lines = text.split('\n').length;
    const folds = this.folds.get(n.id) ?? lines > BLOCK_ROWS;
    this.folds.set(n.id, folds);
    return folds ? lines : 0;
  }

  protected linesNote(lines: number): string {
    return lines === 1
      ? $localize`:@@repo.format.block.line:1\u00a0line`
      : $localize`:@@repo.format.block.lines:${this.numbers.format(lines)}:count:\u00a0lines`;
  }

  protected listDescribedBy(n: SettingNode): string {
    const ids = this.describedBy(n);
    return ids ? `${ids} ${n.id}-l` : `${n.id}-l`;
  }

  protected isLocked(n: SettingNode): boolean {
    return this.locked().includes(n.path[0] ?? '');
  }

  protected typeList(n: SettingNode, text: string): void {
    this.drafts.set(n.id, text);
    const entries = entriesOf(text);
    this.set(n, entries.length === 0 ? undefined : entries);
  }

  protected toggle(n: SettingNode, option: string, on: boolean): void {
    const options = this.listNode(n).options ?? [];
    const now = new Set(this.entries(n));
    if (on) now.add(option);
    else now.delete(option);
    const entries = options.filter((o) => now.has(o));
    this.set(n, entries.length === 0 ? undefined : entries);
  }

  private readonly installation = inject(InstallationValues);

  /** A setting whose empty value follows a value of the installation (`InstallationValues`). */
  protected inherits(n: SettingNode): boolean {
    return n.kind === 'number' && this.installation.inherits(n.pointer);
  }

  protected isUrl(n: SettingNode): boolean {
    return n.kind === 'text' && n.url;
  }

  protected show = shownValue;

  protected current(n: SettingNode): unknown {
    return valueAt(this.value(), n.path);
  }

  /** The value in effect: the one set, else the schema default. */
  private effective(n: SettingNode): unknown {
    const v = this.current(n);
    // A stored null is the default too, for a choice that does not offer it: the value its upstream's host decides (withHostDefaults).
    const unset = v === undefined || (v === null && n.kind === 'choice' && !n.options.includes(null));
    return unset && 'fallback' in n ? n.fallback : v;
  }

  protected checked(n: SettingNode): boolean {
    return this.effective(n) === true;
  }

  protected selected(n: SettingNode): number {
    const v = this.effective(n);
    return this.choice(n).options.findIndex((o) => JSON.stringify(o) === JSON.stringify(v));
  }

  /** The value in the field: the one set, else the schema default (R-UI-084); a derived default has none and stays empty. */
  protected text(n: SettingNode): string {
    const v = this.effective(n);
    return v === undefined || v === null ? '' : shownValue(v);
  }

  /** A field the user emptied shows its default again when it is left (R-UI-084); the setting stays unwritten. */
  protected showDefaultAgain(n: SettingNode, event: Event): void {
    const field = event.target as HTMLInputElement | HTMLTextAreaElement;
    if (this.current(n) !== undefined || field.value.trim() !== '') return;
    this.drafts.delete(n.id);
    field.value = n.kind === 'list' ? this.listText(n) : this.text(n);
  }

  protected set(n: SettingNode, value: unknown): void {
    this.value.update((m) => withValue(m, n.path, value));
  }

  protected choose(n: SettingNode, index: string): void {
    this.set(n, index === '' ? undefined : this.choice(n).options[Number(index)]);
  }

  protected type(n: SettingNode, text: string): void {
    this.set(n, n.kind === 'number' ? numberOrText(text) : text === '' ? undefined : text);
  }
}
