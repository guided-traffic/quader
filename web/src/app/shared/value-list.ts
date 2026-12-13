import { ChangeDetectionStrategy, Component, LOCALE_ID, computed, inject, input } from '@angular/core';
import { CopyButton } from './copy-button';
import { DetailPopover } from './ui/detail-popover';

/**
 * A sentence of the translation split at the place of its value (Q-UI-1213): what stands before and after it, so that a template
 * shows the value as a value of running text (`<code translate="no">`, which breaks at none of its hyphens and dots while it fits on a
 * line of its own) and the words around it as the sentence of the reader's language says them. `sentence` builds the sentence with
 * the text it is given as its value.
 */
export interface AroundValue {
  readonly before: string;
  /** The punctuation mark right after the value ("." of "… sent to auth.docker.io."), which stays on its line (`with-stop`, R-UI-171). */
  readonly stop: string;
  readonly after: string;
}

/** A mark no translation holds, standing for the value while the sentence is split. */
const MARK = '\u0000';
/** A punctuation mark that follows a value and stays on its line. */
const STOP = /^[.,:;)]/;

export function aroundValue(sentence: (value: string) => string): AroundValue {
  const text = sentence(MARK);
  const at = text.indexOf(MARK);
  if (at < 0) return { before: text, stop: '', after: '' };
  const after = text.slice(at + MARK.length);
  const stop = STOP.test(after) ? after[0]! : '';
  return { before: text.slice(0, at), stop, after: after.slice(stop.length) };
}

/**
 * The whole form of a value a sentence names by a shorter name (Q-UI-2063): a provisioning pipeline by its choice's name, its whole
 * principal the detail. The name is a button that opens a card with `label` and `value` and its copy button.
 */
export interface ValueDetail {
  /** What the card calls the value ("Provisioning pipeline"). */
  readonly label: string;
  /** The whole value, copied by the card's button. */
  readonly value: string;
  /** The name of the button that opens the card, for assistive technology. */
  readonly opens: string;
  /** The name of the card's copy button. */
  readonly copyLabel: string;
}

/** A slot of `valueText` that a sentence shows by its name, its whole form behind it (ValueDetail). */
export interface NamedValue {
  readonly name: string;
  readonly detail: ValueDetail;
}

/**
 * A part of a sentence built in code (Q-UI-1213): words, or a value (a host, a key, a repository) with the punctuation mark that follows
 * it, which `<quader-value-text>` keeps on its line (`with-stop`, R-UI-171), and its whole form where the sentence names it by a name.
 */
export type ValuePart =
  | { readonly text: string; readonly value?: undefined; readonly detail?: undefined }
  | { readonly value: string; readonly stop: string; readonly detail?: ValueDetail };

/** A sentence built in code whose values are marked: what `<quader-value-text>` shows. */
export interface ValueText {
  readonly parts: readonly ValuePart[];
}

/** The marks of the slots while a sentence is split: characters of the private use area, which no translation holds. */
const SLOT = (i: number): string => String.fromCharCode(0xe000 + i);
const SLOTS = /[\ue000-\uefff]/g;

/**
 * Builds a sentence whose slots are values (Q-UI-1213): a string slot is a value, set as `<code translate="no">`; a ValueText slot is a
 * phrase with values of its own (a list of reasons), set in its place; a NamedValue is a value shown by its name, its whole form in the
 * card the name opens (Q-UI-2063). `build` is the translation with one placeholder per slot, so the language decides where each value
 * stands.
 */
export function valueText(build: (...slots: string[]) => string, ...slots: readonly (string | ValueText | NamedValue)[]): ValueText {
  const sentence = build(...slots.map((_, i) => SLOT(i)));
  const parts: ValuePart[] = [];
  let at = 0;
  for (const m of sentence.matchAll(SLOTS)) {
    parts.push({ text: sentence.slice(at, m.index) });
    const slot = slots[m[0].charCodeAt(0) - 0xe000];
    if (typeof slot === 'string') parts.push({ value: slot, stop: '' });
    else if (slot && 'detail' in slot) parts.push({ value: slot.name, stop: '', detail: slot.detail });
    else if (slot) parts.push(...slot.parts);
    at = m.index + m[0].length;
  }
  parts.push({ text: sentence.slice(at) });
  return { parts: tidy(parts) };
}

/** Phrases as one, with sep between them ("a; b"). */
export function joinValueTexts(texts: readonly ValueText[], sep: string): ValueText {
  const parts: ValuePart[] = [];
  texts.forEach((t, i) => {
    if (i > 0) parts.push({ text: sep });
    parts.push(...t.parts);
  });
  return { parts: tidy(parts) };
}

/** The sentence as plain text, for a label, a title or a test. */
export function plainText(t: ValueText): string {
  return t.parts.map((p) => (p.value === undefined ? p.text : p.value + p.stop)).join('');
}

/** Joins neighbouring words, drops empty ones and gives each value the punctuation mark that follows it. */
function tidy(parts: readonly ValuePart[]): ValuePart[] {
  const out: ValuePart[] = [];
  for (const p of parts) {
    const last = out[out.length - 1];
    if (p.value === undefined) {
      let text = p.text;
      if (last && last.value !== undefined && last.stop === '' && STOP.test(text)) {
        out[out.length - 1] = { ...last, stop: text[0]! };
        text = text.slice(1);
      }
      if (text === '') continue;
      if (last && last.value === undefined) out[out.length - 1] = { text: last.text + text };
      else out.push({ text });
    } else {
      out.push(p);
    }
  }
  return out;
}

/**
 * A sentence built in code with its values marked (Q-UI-1213, R-UI-171): each value is a `<code translate="no">`, which moves to the
 * next line whole while it fits on one, and a value with the punctuation mark after it stands in `with-stop`. A value with its whole form
 * behind it (ValueDetail, Q-UI-2063) is a quiet button with its name that opens a card with the whole value and its copy button.
 */
@Component({
  selector: 'quader-value-text',
  imports: [CopyButton, DetailPopover],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `@for (p of text().parts; track $index) {@if (p.value === undefined) {{{ p.text }}} @else if (p.detail; as d) {<ng-template #card><span class="value-card"><span>{{ d.label }}</span><span><code translate="no">{{ d.value }}</code><quader-copy-button class="on-line" [value]="d.value" [label]="d.copyLabel" [quiet]="true" /></span></span></ng-template>@if (p.stop) {<span class="with-stop"><button class="value-name" translate="no" [quaderDetailPopover]="card" [attr.aria-label]="d.opens">{{ p.value }}</button>{{ p.stop }}</span>} @else {<button class="value-name" translate="no" [quaderDetailPopover]="card" [attr.aria-label]="d.opens">{{ p.value }}</button>}} @else if (p.stop) {<span class="with-stop"><code translate="no">{{ p.value }}</code>{{ p.stop }}</span>} @else {<code translate="no">{{ p.value }}</code>}}`,
  styles: `
    /* A value's name that opens its whole form: a quiet button in the sentence, dotted as a term with more behind it (Q-UI-2063). */
    .value-name {
      display: inline;
      padding: 0;
      border: 0;
      background: none;
      color: inherit;
      font: inherit;
      font-family: var(--quader-font-mono);
      text-align: start;
      text-decoration: underline dotted;
      text-underline-offset: 3px;
      overflow-wrap: anywhere;
      cursor: pointer;
    }
    .value-name:focus-visible {
      outline: var(--quader-focus-ring);
      outline-offset: 2px;
    }
    .value-card {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
    }
    .value-card code {
      overflow-wrap: anywhere;
    }
  `,
})
export class ValueTextView {
  readonly text = input.required<ValueText>();
}

/**
 * Values as one list of the reader's language, "registry-1.docker.io and auth.docker.io", each a value of running text (Q-UI-1213): a
 * host, a key or a path that stands in a sentence keeps its hyphens and dots on one line while it fits on one. `stop` is the punctuation
 * mark after the list (`AroundValue.stop`): it stands with the last value in `with-stop`, so it never begins a line alone (R-UI-171).
 */
@Component({
  selector: 'quader-value-list',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `@for (p of parts(); track $index) {@if (p.type === 'element') {@if ($last && stop()) {<span class="with-stop"><code translate="no">{{ p.value }}</code>{{ stop() }}</span>} @else {<code translate="no">{{ p.value }}</code>}} @else {{{ p.value }}}}@if (stop() && !endsWithValue()) {{{ stop() }}}`,
})
export class ValueList {
  private readonly locale = inject(LOCALE_ID);
  readonly values = input.required<readonly string[]>();
  readonly stop = input('');
  protected readonly parts = computed(() => new Intl.ListFormat(this.locale, { type: 'conjunction' }).formatToParts(this.values()));
  /** The list ends with a value, as every list of the reader's languages does; the stop follows the list's last part otherwise. */
  protected readonly endsWithValue = computed(() => this.parts().at(-1)?.type === 'element');
}
