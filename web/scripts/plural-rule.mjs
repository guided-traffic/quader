// A count is said in the singular for one (#107b): "1 filter active", never "1 filters active". A text of the translation source in which
// a placeholder stands before a plural English noun ("{count} filters", "{shown} of {total} entries") is either an ICU plural of its
// template, or its code chooses the text by the count (a `=== 1`, `> 1` or the like in the lines before it, or a call of `one(`), or it
// is a reviewed exception below. Run by check-rules.mjs over src/locale/messages.xlf, tested by lint-rules.test.mjs.

/** Words after a placeholder that make it no count before a noun: a verb or a word that follows a name. */
export const NOT_NOUN = new Set(
  'is was has does applies allows stops waits starts limits fails becomes includes cannot in sync scanner updater instead its this ones lies takes refuses installs serves provisions it'.split(
    ' ',
  ),
);

/** A choice by the count in the code before the text. */
const GUARD = /===\s*1\b|!==\s*1\b|(?<![-=])>\s*1\b|<\s*2\b|>=\s*2\b|<=\s*1\b|\bone\(/;

/** The lines before a text in which its choice by the count stands. */
const LOOKBACK = 15;

/**
 * The texts whose placeholder before a plural noun is no count but a name: each with the reason. count-space-rule.mjs reads them too:
 * a name before its noun needs no no-break space.
 */
export const NO_COUNT = new Map([
  ['guides.format.heading', "a format's name, no count"],
  ['guides.format.heading.words', "a format's name, no count"],
  ['malware.model.malicious', "a model file's form (pickle, safetensors), no count"],
  ['malware.model.clean-pickle', "a model file's form (pickle, safetensors), no count"],
  ['key-failure.security', 'a host name, no count'],
  ['ns.description.project', "a format's name, no count"],
  ['ns.description.all', "a format's name, no count"],
  ['ns.description.project.words', "a format's name, no count"],
  ['ns.description.all.words', "a format's name, no count"],
  ['repo.settings.format-heading', "a format's name, no count"],
  ['repo.settings.format-heading.words', "a format's name, no count"],
  ['repo.links.not-applicable', "a format's name, no count"],
  ['repo.list.ask', 'the owners by name, no count'],
  ['repo.format.heading-plain', "a format's name, no count"],
  ['storage.tile.problems.worst-damaged', "a connection's ID, no count"],
  ['storage.tile.problems.worst-uploads', "a connection's ID, no count"],
  ['storage.tile.problems.worst-reads', "a connection's ID, no count"],
  ['user.delete-text', "a user's name, no count"],
  ['storage.tile.problems.worst-start-check', "a connection's ID, no count"],
  ['wellknown.contact.link', "a registry's name, no count"],
  ['wellknown.contact.plain', "a registry's name, no count"],
]);

/**
 * The texts whose count before a plural noun is never one: each with the reason. A new entry needs a reason a reader can check
 * against the code it names.
 */
export const NEVER_ONE = new Map([
  ['limits.wait.minutes', 'from 90 seconds on, so at least 2 minutes'],
  ['pkg.model.fact.parameters-count', "a model's parameter count with its magnitude as the model names it (744B, 361.82 M), never one"],
  ['downloads.why.archive-ratio', 'a bound of the readers, 100; nuget.archive.max_compression_ratio at 1 would refuse every package'],
  ['downloads.why.archive-entries', 'a bound of the readers, thousands; nuget.archive.max_entries at 1 would refuse every package'],
  ['bastion.replicas.ok-half', 'two addresses share the Bastion (sharing 2)'],
  ['bastion.replicas.ok-part', 'more than two addresses share the Bastion'],
  ['bastion.sign.seen.names', 'the bound of names of the main installation, a constant (256)'],
  ['bastion.sign.seen.anon-5m', 'shown above twice the figure and a reserve of 1,000 (requestReserve in internal/bastionmain/tally.go)'],
  ['bastion.sign.seen.anon-1h', 'shown above twice the figure and a reserve of 1,000 (requestReserve in internal/bastionmain/tally.go)'],
  ['bastion.sign.seen.flights-5m', 'shown above twice the slots and a reserve of 32 (slotReserve in internal/bastionmain/tally.go)'],
  ['bastion.sign.seen.checks', 'shown above 60 checks about unknown credentials (unknownMost in internal/bastionmain/tally.go)'],
  ['bastion.sign.seen.names-walked', 'shown above 300 names (namesMost in internal/bastionmain/tally.go)'],
  ['bastion.sign.seen.credentials', 'shown above 500 requests (refusedMost in internal/bastionmain/tally.go)'],
  ['bastion.projects.all', 'shown when the projects are more than the rows shown'],
  ['file-links.count.partial', 'shown while a next page exists, so the total is more than a page'],
  ['general.banner.message-hint', 'a bound of characters, a constant'],
  ['general.mode.message-hint', 'a bound of characters, a constant'],
  ['agent.settings.service-hint', 'a bound of characters, a constant (SERVICE_MAX, 64)'],
  ['agent.problem.service', 'a bound of characters, a constant (SERVICE_MAX, 64)'],
  ['search-text.cut', 'a bound of characters, a constant (SEARCH_TEXT_MAX 256, SHORT_SEARCH_MAX 100, DOC_SEARCH_MAX 512 in search-text.ts)'],
  ['upstream.results.total-window', 'shown when the hits pass the window, so at least 2'],
  ['upstream.results.window', 'the window of an upstream that counts no hits, a constant (pub.dev 10, rubygems.org 30)'],
  ['audit.download.all', 'shown when the items are more than the rows shown'],
  ['audit.download.items-more', 'more than the rows shown, a count of at least one row and more'],
  ['storage.tile.availability.every', 'a target of one store is "No copy elsewhere", so at least 2'],
  ['document.shortened', 'the length of a shortened document, thousands of characters'],
  ['failure.body-cut', 'the length of a cut body, larger than the part shown'],
  ['list-head.more-label', 'shown when chips are hidden beside a shown one, so at least 2'],
  ['files.filter-partial', 'the entries of a full first page, while more are to load'],
  ['repo.content.grade-sort-partial', 'the entries of a full first page, while more are to load'],
  ['repo.content.oci.all-versions', "an image's tags beyond a full page, so at least 2"],
  ['repo.content.all-versions', 'the versions beyond a full page, so at least 2'],
  ['repo.content.hf.all-versions', "a model's commits beyond a full page, so at least 2"],
  ['problem.deb_index_full', 'the most packages one index holds, a constant (500,000, readerBounds in internal/formatdata/deb/bounds.go)'],
  ['deb.files.cut', 'the files of a package beyond the first ones kept, so more than one'],
  ['pkg.history.show-all', 'shown when steps are hidden beside the shown ones'],
  ['sig.block.releases-all', 'shown when the releases are more than the rows shown'],
  ['sig.gate.platforms-all', 'shown when platforms are hidden beside the shown ones'],
  ['conntest.heading.passed', 'a connection test has at least its four stages Address, DNS, TCP and TLS (outbound NewConnectionTest)'],
  ['conntest.heading.passed-skipped', 'a test that works has passed Address and TCP at least: neither is ever skipped (outbound conntest.go)'],
]);

const ENTITIES = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&apos;': "'" };
const UNIT = /<unit id="([^"]+)">([\s\S]*?)<\/unit>/g;
const COUNT_NOUN = /\{\{PH\}\}\s+((?:[a-z-]+\s+){0,2}?)([a-z-]+s)\b/g;

/**
 * The units of the translation source whose source puts a placeholder before a plural noun without a choice by the count: their IDs
 * with the words. `lines(file)` answers the lines of a file of the web workspace (relative to it), or null.
 * @param {string} xlf
 * @param {(file: string) => string[] | null} lines
 * @returns {{ id: string, words: string }[]}
 */
export function countsWithoutOne(xlf, lines) {
  const out = [];
  for (const [, id, body] of xlf.matchAll(UNIT)) {
    if (id.endsWith('-one') || NEVER_ONE.has(id) || NO_COUNT.has(id)) continue;
    const source = /<source>([\s\S]*?)<\/source>/.exec(body)?.[1] ?? '';
    if (/\bplural\s*,/.test(source)) continue;
    const plain = source
      .replace(/<ph [^>]*\/>/g, '{{PH}}')
      .replace(/<[^>]+>/g, '')
      .replace(/&(amp|lt|gt|quot|apos);/g, (e) => ENTITIES[e]);
    const hit = [...plain.matchAll(COUNT_NOUN)].find((m) => {
      const words = `${m[1]}${m[2]}`.trim().split(/\s+/);
      return !words.some((w) => NOT_NOUN.has(w));
    });
    if (!hit) continue;
    const guarded = [...body.matchAll(/<note category="location">([^<:]+):([\d,]+)<\/note>/g)].some(([, file, at]) => {
      const text = lines(file);
      if (!text) return false;
      const line = Number(at.split(',')[0]);
      return GUARD.test(text.slice(Math.max(0, line - 1 - LOOKBACK), line + 1).join('\n'));
    });
    if (!guarded) out.push({ id, words: hit[0].replace('{{PH}}', '{n}') });
  }
  return out;
}
