// Q-ARCH-1108: a render answers a call with a body only through the typed helpers of e2e/renders/answer.ts (`answer`, `amend`,
// `problem` against the schemas generated from api/openapi.yaml; `answerAs`, `amendAs` against the type the application reads a
// call outside it as), whose bodies `npm run lint` type-checks with web/e2e. A `route.fulfill(…)` elsewhere under e2e/renders/ may
// pass the server's answer on (`{ response }`), set a status or headers, and nothing else: a `body`, a `json`, a `path`, a spread or
// an argument that is not an object literal is reported, since TypeScript checks no body written there. A body that no type
// describes (a format's own protocol, a page of HTML) is marked on the line of the call or in the comment above it with
// `answer-untyped: <why>`. Run by check-rules.mjs, tested by lint-rules.test.mjs.

import { readString, skipBalanced, skipNonCode, skipSpace } from './test-names-rule.mjs';

/** The members a `fulfill` outside the helpers may set: none of them writes a body. */
const ALLOWED = new Set(['response', 'status', 'headers', 'contentType']);

/** The mark of a body no schema of the API describes, with its reason. */
const UNTYPED = /answer-untyped:\s*\S/;

/**
 * The `fulfill(` calls of a render's source that write a body past the typed helpers, each with its 1-based line and the reason.
 * @param {string} text
 * @returns {{ line: number, problem: string }[]}
 */
export function untypedAnswers(text) {
  const lines = text.split('\n');
  const found = [];
  const call = /\.fulfill\s*\(/y;
  for (let at = 0; at < text.length; ) {
    const skipped = skipNonCode(text, at);
    if (skipped !== at) {
      at = skipped;
      continue;
    }
    call.lastIndex = at;
    const m = call.exec(text);
    if (!m) {
      at += 1;
      continue;
    }
    const open = m.index + m[0].length - 1;
    const close = skipBalanced(text, open);
    at = m.index + m[0].length;
    if (close < 0) continue;
    const line = text.slice(0, m.index).split('\n').length;
    if (marked(lines, line)) continue;
    const problem = bodyOf(text.slice(open + 1, close - 1));
    if (problem) found.push({ line, problem });
  }
  return found;
}

// Whether the call's line, or the comment lines directly above it, carry the mark.
function marked(lines, line) {
  if (UNTYPED.test(lines[line - 1] ?? '')) return true;
  for (let i = line - 2; i >= 0; i -= 1) {
    const l = (lines[i] ?? '').trim();
    if (!l.startsWith('//') && !l.startsWith('*') && !l.startsWith('/*')) return false;
    if (UNTYPED.test(l)) return true;
  }
  return false;
}

// What the argument of a fulfill writes past the helpers, or null.
function bodyOf(argument) {
  const start = skipSpace(argument, 0);
  if (argument[start] !== '{') return 'an argument that is not an object literal; answer through answer.ts';
  const end = skipBalanced(argument, start);
  if (end < 0 || skipSpace(argument, end) < argument.length) return 'an argument that is not an object literal; answer through answer.ts';
  for (const key of topLevelKeys(argument.slice(start + 1, end - 1))) {
    if (key === '...') return 'a spread in the answer; answer through answer.ts';
    if (!ALLOWED.has(key)) return `a ${key} past the typed helpers; answer through answer.ts, or mark a body no schema describes with answer-untyped: <why>`;
  }
  return null;
}

// The keys of an object literal's members, '...' for a spread.
function topLevelKeys(body) {
  const keys = [];
  let i = skipSpace(body, 0);
  while (i < body.length) {
    if (body.startsWith('...', i)) keys.push('...');
    else {
      const literal = readString(body, i);
      const key = literal ? literal.value : /^[\w$]+/.exec(body.slice(i))?.[0];
      if (key) keys.push(key);
    }
    // To the comma that ends the member, over nested brackets and strings.
    let depth = 0;
    while (i < body.length) {
      const skipped = skipNonCode(body, i);
      if (skipped !== i) {
        i = skipped;
        continue;
      }
      const c = body[i];
      if (c === '(' || c === '[' || c === '{') depth += 1;
      else if (c === ')' || c === ']' || c === '}') depth -= 1;
      else if (c === ',' && depth === 0) break;
      i += 1;
    }
    i = skipSpace(body, i + 1);
  }
  return keys;
}
