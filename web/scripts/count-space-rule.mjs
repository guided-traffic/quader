// A count never breaks away from its noun or unit, nor from the label before it (R-UI-045): "on 1 replica", "12 min", "1.0 KiB",
// "Service accounts: 1" stay on one line at any width.
// The space between them is a no-break space (U+00A0): `&nbsp;` in a template, `\u00a0` in a `$localize` text or in code, the
// character itself in a German target. It holds in every place a text goes (an ICU branch, an attribute, a text of the code), it
// is no element a translator has to keep, and it reads, copies and is found in the page as a space. Run by check-rules.mjs over
// the translation source, the German targets and the code; tested by lint-rules.test.mjs.
// A placeholder of a `$localize` text says by its name whether it is a count. An interpolation of a template has no name, so the rule
// is turned round there: every one after a label's colon is held (brokenTemplateLabels), unless the template marks it as an identifier
// (`translate="no"`) or a time (`<time>`), or NAME_AFTER_LABEL names its text with the reason.
import { NO_COUNT, NOT_NOUN } from './plural-rule.mjs';

export const NBSP = '\u00a0';

/** The units a number stands before, as the UI writes them; none of them is translated. */
const UNITS = 'B kB KiB MiB GiB TiB KB MB GB TB ms s min h d % px Std Min T'.split(' ');
/** A unit, alone or per a span of time or a thing ("GB/h", "MB/s", "GB/day"). */
const UNIT = `(?:${UNITS.join('|')})(?:\\/\\p{L}+)?(?![\\p{L}\\d/-])`;
/** A word per a span of time ("req/h", "refused/h"): a rate, a unit of its own. */
const RATE = /^\p{L}+\/\p{L}+$/u;

/** English words after a number that are no noun of it: it breaks before them as before any word ("1 of 3", "1 to 64"). */
const EN_NOT_NOUN = new Set(
  'beside answers lists pass clears under over of to by and or is are was were be been has have had in on at for with without from until than per as into after before so but if when where while that which who not no nor can could will would may might must shall should do does did means passes switches ignores lies a an the this these those its their it'.split(
    ' ',
  ),
);

/** German words after a number that are no noun of it ("1 von 3", "bis 3 und"). */
const DE_NOT_NOUN = new Set(
  'von bis und oder sowie in im an am auf aus bei mit ohne nach vor für über unter um durch je pro als wie wenn weil dass ob ist sind war wird werden wurde hat haben kann können darf muss soll nicht kein keine nur noch auch davon der die das den dem des ein eine einen einem einer mal nennt schaltet konnte antworten heißt lässt'.split(
    ' ',
  ),
);

const ENTITIES = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&apos;': "'" };
const UNIT_RE = /<unit id="([^"]+)">([\s\S]*?)<\/unit>/g;
const WORD = '[\\p{L}%][\\p{L}\\d/%-]*';

/**
 * The text of a source or a target in plain words: an interpolation is `⟦key⟧` (its equiv and its display), an element's tags vanish
 * (a count inside `<strong>` stands before the space after it), an embedded ICU is `⟦icu⟧` and no count.
 */
function plain(text) {
  return text
    .replace(/<ph ([^>]*)\/>/g, (_, attrs) => {
      const equiv = /equiv="([^"]*)"/.exec(attrs)?.[1] ?? '';
      const disp = /disp="([^"]*)"/.exec(attrs)?.[1] ?? '';
      return equiv.startsWith('ICU') ? '⟦icu⟧' : `⟦${equiv}|${disp}⟧`;
    })
    .replace(/<\/?pc\b[^>]*>/g, '')
    .replace(/&(amp|lt|gt|quot|apos);/g, (e) => ENTITIES[e]);
}

/** A number of the text: digits with their grouping and decimal marks, not part of a name, an ID, a version or a time. */
const NUMBER = '(?<![\\p{L}\\d.,:/_#-])\\d+(?:[.,]\\d+)*(?![.,:]?\\d)';
const COUNT = new RegExp(`(⟦[^⟧]*⟧|${NUMBER})([ \\t\\n]+|${NBSP})(${WORD})`, 'gu');

/** The pairs of a text with the space between a count and the word after it. */
function pairs(text) {
  const words = plain(text);
  return [...words.matchAll(COUNT)].map((m) => ({
    count: m[1],
    space: m[2],
    word: m[3],
    placeholder: m[1].startsWith('⟦'),
    rest: words.slice(m.index + m[0].length),
  }));
}

/** A label and the placeholder after its colon ("Service accounts: ⟦count⟧"): the label's last word, the space, the placeholder. */
const LABELLED = new RegExp(`(${WORD}):([ \\t\\n]+|${NBSP})(⟦[^⟧]*⟧)`, 'gu');

/** The pairs of a text with the space between a label's colon and the placeholder after it. */
function labelled(text) {
  return [...plain(text).matchAll(LABELLED)].map((m) => ({ word: m[1], space: m[2], count: m[3] }));
}

/** The names a `$localize` text gives a placeholder that is a count: it is one before any word but a preposition or a verb. */
const COUNT_NAMES = new Set('count n total amount number shown hidden more rest left max'.split(' '));

/** Whether a placeholder is named as a count. */
function namedCount(count) {
  return COUNT_NAMES.has(count.slice(1, -1).split('|')[0]);
}

/** Whether the word after an English placeholder makes it a count: a unit, a severity's name, `more`, or a plural noun (plural-rule). */
function englishNoun(word, rest) {
  if (new RegExp(`^${UNIT}$`, 'u').test(word) || RATE.test(word) || /^\p{Lu}/u.test(word) || word === 'more') return true;
  const words = [word, ...(rest.match(/^(?:\s+[a-z-]+){0,2}/)?.[0].trim().split(/\s+/).filter(Boolean) ?? [])];
  const plural = words.findIndex((w) => /^[a-z-]+s$/.test(w));
  return plural >= 0 && !words.slice(0, plural + 1).some((w) => NOT_NOUN.has(w) || EN_NOT_NOUN.has(w));
}

/** Whether the word after a German count is its noun: a capitalised word or a unit. */
function germanNoun(word) {
  return /^\p{Lu}/u.test(word) || RATE.test(word) || new RegExp(`^${UNIT}$`, 'u').test(word);
}

/**
 * The units of the translation source with a plain space between a count and its noun or unit: `{ id, words }`. A number before any
 * word but a preposition, a conjunction or a verb is a count; a placeholder is one before a plural noun (with up to two words between,
 * as plural-rule.mjs reads it), a unit, a capitalised word (a severity: "3 Critical") or `more`, unless its unit names no count
 * (NO_COUNT of plural-rule.mjs). A placeholder named as a count after a label's colon is one too ("Service accounts: ⟦count⟧").
 * @param {string} xlf
 */
export function brokenCounts(xlf) {
  const out = [];
  for (const [, id, body] of xlf.matchAll(UNIT_RE)) {
    const source = /<source>([\s\S]*?)<\/source>/.exec(body)?.[1] ?? '';
    for (const p of pairs(source)) {
      if (p.space === NBSP) continue;
      const count = p.placeholder
        ? !NO_COUNT.has(id) && (englishNoun(p.word, p.rest) || (namedCount(p.count) && !EN_NOT_NOUN.has(p.word.toLowerCase())))
        : !EN_NOT_NOUN.has(p.word.toLowerCase());
      if (count) out.push({ id, words: `${show(p.count)} ${p.word}`, count: p.count, word: p.word });
    }
    // A label and its count never part either ("Service accounts: 1" wrapped after the colon in a German list at 1,440 px).
    for (const p of labelled(source)) {
      if (p.space !== NBSP && namedCount(p.count)) out.push({ id, words: `${p.word}: ${show(p.count)}`, count: p.count, word: p.word });
    }
  }
  return out;
}

/**
 * The units of the German file whose target has a plain space between a count and its noun or unit: a number before a capitalised
 * word, a unit or any word but a preposition, a conjunction or a verb; a placeholder before a capitalised word or a unit; and a
 * placeholder that its source keeps with its word (a no-break space after it) before any word ("3 weitere Treffer"), or with its
 * label's colon after any colon ("Servicekonten: ⟦count⟧").
 * @param {string} xlf
 */
export function brokenCountsInTargets(xlf) {
  const out = [];
  for (const [, id, body] of xlf.matchAll(UNIT_RE)) {
    const target = /<target>([\s\S]*?)<\/target>/.exec(body)?.[1];
    if (target === undefined) continue;
    const source = /<source>([\s\S]*?)<\/source>/.exec(body)?.[1] ?? '';
    const kept = new Set(pairs(source).filter((p) => p.placeholder && p.space === NBSP).map((p) => p.count));
    for (const p of pairs(target)) {
      if (p.space === NBSP) continue;
      const count = p.placeholder
        ? !NO_COUNT.has(id) && (germanNoun(p.word) || (kept.has(p.count) && !DE_NOT_NOUN.has(p.word)))
        : germanNoun(p.word) || !DE_NOT_NOUN.has(p.word.toLowerCase());
      if (count) out.push({ id, words: `${show(p.count)} ${p.word}`, count: p.count, word: p.word });
    }
    const label = new Set(labelled(source).filter((p) => p.space === NBSP).map((p) => p.count));
    for (const p of labelled(target)) {
      if (p.space !== NBSP && label.has(p.count)) out.push({ id, words: `${p.word}: ${show(p.count)}`, count: p.count, word: p.word });
    }
  }
  return out;
}

/**
 * The template texts whose interpolation after a colon is a name, a list of names or a sentence, no count: each with the reason. They
 * wrap after the colon as any words do.
 */
export const NAME_AFTER_LABEL = new Map([
  ['agent.mark.fields', 'the names of the fields the assistant filled'],
  ['ci.editor.write-pins', 'the names of the claims'],
  ['general.contact.note', 'the names of the registries'],
  ['limits.section.maximum-given', "a limit profile's name"],
  ['malware.recheck.not-checked', 'the reason, a sentence'],
  ['pkg.malware.not-checked-why', 'the reason, a sentence'],
  ['pkg.vuln.findings-filtered', 'the names of the filters'],
  ['repo.bastions.members', "the members' names"],
]);

/** An element whose content is no count: an identifier (`translate="no"`) or a time (`<time>`). */
const NAMED_ELEMENT = /translate=&quot;no&quot;|equivStart="START_TAG_TIME(?:_\d+)?"/;
const TAG = /<pc\b[^>]*>|<\/pc>|<ph [^>]*\/>/g;

/** A source without the placeholders that stand inside an element whose content is no count. */
function withoutNamed(text) {
  const open = [];
  return text.replace(TAG, (tag) => {
    if (tag.startsWith('<ph')) return open.includes(true) ? '' : tag;
    if (tag === '</pc>') open.pop();
    else open.push(NAMED_ELEMENT.test(tag));
    return tag;
  });
}

/** A label of a template and the interpolation after its colon and a plain space; the label may end in a bracket or a quote. */
const TEMPLATE_LABEL = /([^\s⟦⟧{}]+):[ \t\n]+(⟦INTERPOLATION(?:_\d+)?\|[^⟧]*⟧)/gu;

/**
 * The template texts of the translation source whose interpolation follows a label's colon and a plain space: `{ id, words }`, and
 * `{ id, stale: true }` for an entry of `names` that excuses nothing.
 * @param {string} xlf
 * @param {ReadonlyMap<string, string>} names
 */
export function brokenTemplateLabels(xlf, names = NAME_AFTER_LABEL) {
  const out = [];
  const excused = new Set();
  for (const [, id, body] of xlf.matchAll(UNIT_RE)) {
    const source = /<source>([\s\S]*?)<\/source>/.exec(body)?.[1] ?? '';
    for (const [, word, count] of plain(withoutNamed(source)).matchAll(TEMPLATE_LABEL)) {
      if (names.has(id)) excused.add(id);
      else out.push({ id, words: `${word}: ${show(count)}` });
    }
  }
  for (const id of names.keys()) if (!excused.has(id)) out.push({ id, stale: true });
  return out;
}

/** A placeholder as a reader of the finding knows it: its display, else its name. */
function show(count) {
  if (!count.startsWith('⟦')) return count;
  const [equiv, ...disp] = count.slice(1, -1).split('|');
  return `{${disp.join('|') || equiv}}`;
}

/**
 * A value with its unit in code: `${n} KiB` in a template literal, `{{ n }} ms` in a template, `${n} ${unit}` where the unit is a
 * variable named so.
 */
const CODE_UNIT = new RegExp(`(\\$\\{[^{}\\n]*\\}|\\}\\})[ \\t]+(${UNIT}|\\$\\{[^{}\\n]*\\b(?:units?|UNITS)\\b[^{}\\n]*\\})`, 'u');

/**
 * The lines of a TypeScript or template file that put a plain space between a value and its unit outside a translated text (the
 * translation files hold those): `{ line, text }`. A comment's line is no text of the screen.
 * @param {string} code
 */
export function brokenUnitsInCode(code) {
  const out = [];
  code.split('\n').forEach((text, i) => {
    if (/^\s*(\/\/|\*|\/\*|<!--)/.test(text) || text.includes('$localize') || /\bi18n(-[\w-]+)?=/.test(text)) return;
    if (CODE_UNIT.test(text)) out.push({ line: i + 1, text: text.trim() });
  });
  return out;
}
