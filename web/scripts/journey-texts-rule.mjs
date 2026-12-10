// Q-UI-1046: a journey names a text of a page by the message ID the page takes it from (`ui('nav.security-dashboard')` of
// e2e/support.ts), not by the words, so a change of the words is followed by the journeys without a search. This rule, run by
// `npm run lint` (check-rules.mjs), fails a journey whose ID the translation source does not hold as a plain text, and an ID whose
// text in the source code differs from the translation source: the journey reads messages.xlf, the English page shows the code's
// words, and the two are one text only after `npm run extract-i18n`.

const ENTITIES = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&apos;': "'" };

/** The plain text of a unit of an XLIFF 2 file, its source or its target: null when the unit is missing or holds an element. */
export function messageText(xlf, id, part = 'source') {
  const start = xlf.indexOf(`<unit id="${id}">`);
  if (start < 0) return null;
  const end = xlf.indexOf('</unit>', start);
  const unit = xlf.slice(start, end);
  const m = new RegExp(`<${part}>([\\s\\S]*?)</${part}>`).exec(unit);
  if (!m || m[1].includes('<')) return null;
  return m[1].replace(/&(amp|lt|gt|quot|apos);/g, (e) => ENTITIES[e]);
}

/**
 * The IDs a journey names: `ui('id')` and `ui('id', 'de')`, with their line. A walk of the renders that names the run's language,
 * `ui('id', locale)`, runs in both (Q-UI-1048), so its ID is held to both files.
 */
export function journeyTextIds(code) {
  const out = [];
  code.split('\n').forEach((line, i) => {
    for (const m of line.matchAll(/\bui\(\s*'([\w.@-]+)'\s*(?:,\s*(?:'(en|de)'|([A-Za-z_$][\w$]*))\s*)?\)/g)) {
      for (const locale of m[3] ? ['en', 'de'] : [m[2] ?? 'en']) out.push({ line: i + 1, id: m[1], locale });
    }
  });
  return out;
}

/** The words the source code gives an ID, where it gives them plainly: `$localize` with `:@@id:` and an element's i18n="@@id". */
export function codeText(sources, id) {
  const esc = id.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const localize = new RegExp(`:@@${esc}:([^\`$]*)\``);
  const element = new RegExp(`\\si18n="[^"]*@@${esc}"[^>]*>([^<{]*)<`);
  for (const code of sources) {
    const l = localize.exec(code);
    // A no-break space is `\u00a0` in a $localize text and `&nbsp;` in a template (R-UI-045): the source holds the character.
    if (l) return l[1].replaceAll('\\u00a0', '\u00a0');
    const e = element.exec(code);
    if (e && e[1].trim() !== '') return e[1].replace(/[ \t\r\n]+/g, ' ').trim().replaceAll('&nbsp;', '\u00a0');
  }
  return null;
}

/** The findings of one journey file: an ID with no plain text in the locale's file, or whose code text differs from the source. */
export function journeyTextFindings(code, en, de, sources) {
  const found = [];
  for (const { line, id, locale } of journeyTextIds(code)) {
    const text = locale === 'de' ? messageText(de, id, 'target') : messageText(en, id);
    if (text === null) {
      found.push({ line, id, problem: `no plain ${locale === 'de' ? 'German target' : 'source'} of the ID in the translation file` });
      continue;
    }
    if (locale === 'en') {
      const words = codeText(sources, id);
      // White space as the page's name takes it: a template's text keeps the spaces around it in messages.xlf (" (signatures)").
      const squeezed = (s) => s.replace(/[ \t\r\n]+/g, ' ').trim();
      if (words !== null && squeezed(words) !== squeezed(text)) {
        found.push({ line, id, problem: `the code says "${words}" and messages.xlf "${text}": run npm run extract-i18n` });
      }
    }
  }
  return found;
}
