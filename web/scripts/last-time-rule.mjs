// R-UI-045: a relative time can itself begin with "last" ("last week", "last month"), so the words of a sentence before it are a verb
// ("used last week", "written yesterday") or "most recently", never "last" or "last" with its verb, which read "last used last week". A
// label of its own (a column's heading, a fact's name in a <dt>) is no part of the time's sentence and keeps its words. The rule reads
// the templates of both applications, the <ng-container>s and <span>s between a text and its time included. Run by check-rules.mjs over
// src, tested by lint-rules.test.mjs.

/** "last", with at most one word after it, straight before a relative time. */
const LAST_BEFORE_TIME = /\blast(?:\s+[a-z]+)?(?:\s|&[a-z]+;|<\/?(?:ng-container|span)\b[^<>]*>)*<quader-time-ago\b/gi;

/**
 * The places of a source or a template where "last" stands before a relative time, each as its 1-based line and the text.
 * @param {string} text
 * @returns {{ line: number, text: string }[]}
 */
export function lastBeforeRelativeTime(text) {
  return [...text.matchAll(LAST_BEFORE_TIME)].map((m) => ({ line: text.slice(0, m.index).split('\n').length, text: m[0].replace(/\s+/g, ' ') }));
}
