import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** A piece of a sentence: the screen's own words, or a name a person typed (R-UI-214), which the page marks `translate="no"`. */
export interface SentencePart {
  readonly text: string;
  readonly name: boolean;
}

// Two characters of the private use area around a name: a translation keeps a placeholder's value as it is, so the marks pass
// `$localize` and a sentence built of other sentences, and `sentenceParts` finds the name again in the reader's language.
const OPEN = '\uE000';
const CLOSE = '\uE001';
const MARKS = /[\uE000\uE001]/g;

/**
 * A typed name (a group, a project, a repository, a profile someone named) to put into a `$localize` sentence (R-UI-214, Q-UI-1901):
 * the sentence's `quader-sentence` shows it marked `translate="no"`, so a browser's translator leaves it as it was written and the
 * German render pass tells it from the page's words. `sentenceText` gives the plain text, for an attribute or a test.
 */
export function typedName(name: string): string {
  return `${OPEN}${name.replace(MARKS, '')}${CLOSE}`;
}

/** The pieces of a sentence that holds typed names, in order; empty pieces are left out. */
export function sentenceParts(sentence: string): SentencePart[] {
  const parts: SentencePart[] = [];
  let rest = sentence;
  while (rest.length > 0) {
    const open = rest.indexOf(OPEN);
    const close = open < 0 ? -1 : rest.indexOf(CLOSE, open + 1);
    if (open < 0 || close < 0) {
      parts.push({ text: rest.replace(MARKS, ''), name: false });
      break;
    }
    if (open > 0) parts.push({ text: rest.slice(0, open), name: false });
    if (close > open + 1) parts.push({ text: rest.slice(open + 1, close), name: true });
    rest = rest.slice(close + 1);
  }
  return parts;
}

/** The sentence as plain text, without the marks of its names. */
export function sentenceText(sentence: string): string {
  return sentence.replace(MARKS, '');
}

/**
 * A sentence of the screen with the typed names in it marked `translate="no"` (R-UI-214, Q-UI-1901): "Applies: the rule for the group
 * <span translate="no">contractors</span> at <span translate="no">web/npm-remote</span>, profile Restricted." Inline, so it stands in
 * the paragraph or the item that holds it.
 */
@Component({
  selector: 'quader-sentence',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `@for (p of parts(); track $index) {@if (p.name) {<span translate="no">{{ p.text }}</span>} @else {{{ p.text }}}}`,
})
export class Sentence {
  /** The sentence, its typed names wrapped by `typedName`. */
  readonly text = input.required<string>();
  protected readonly parts = computed(() => sentenceParts(this.text()));
}
