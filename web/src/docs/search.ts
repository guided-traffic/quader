/**
 * The header's search of the documentation site (R-UI-050, Q-UI-1675): the index the server renders with the pages
 * (`internal/manual/search.go`), fetched from its hashed name when the reader first uses the field, searched here in the browser.
 *
 * Ranking: every word of the query must start a word of the entry (a prefix match); a word found in the page's title counts most,
 * in the section's heading next, in the text least, a whole word a little more than a prefix; equal entries keep the reading order.
 * Keyboard as the application's search: `/` or Ctrl+K (⌘K) focuses the field, the arrows move through the results, Enter opens one,
 * Escape closes the list and a second Escape empties the field.
 */

/** A page of the index: its address below the base, its title and its section's title. */
export interface IndexPage {
  readonly k: string;
  readonly t: string;
  readonly s: string;
}

/** An entry: the page's own (no heading) or a `##` section of it, with its plain text. */
export interface IndexEntry {
  readonly p: number;
  readonly h?: string;
  readonly a?: string;
  readonly x: string;
}

export interface SearchIndex {
  readonly base: string;
  readonly pages: readonly IndexPage[];
  readonly entries: readonly IndexEntry[];
}

/** A result as the list shows it. */
export interface SearchResult {
  readonly href: string;
  /** The heading, or the page's title for the page's own entry. */
  readonly title: string;
  /** Where it stands: the section, and the page for a heading. */
  readonly where: string;
  /** A piece of the text around the first word found in it, or its start. */
  readonly snippet: string;
}

/** How much a query word counts by where it is found. */
const TITLE = 3;
const HEADING = 2;
const TEXT = 1;
const WHOLE_WORD = 0.25;

/** The most results the list shows; it says how many more there are. */
export const MAX_RESULTS = 8;
/** The fewest characters a query needs. */
export const MIN_QUERY = 2;
const SNIPPET = 120;

/** The words of a text as the search compares them: lower case, split at everything that is no letter or digit. */
export function words(text: string): string[] {
  return text
    .toLowerCase()
    .split(/[^\p{L}\p{N}]+/u)
    .filter((w) => w !== '');
}

/** A field of an entry: its distinct words, sorted, for a binary search of a prefix. */
type Field = readonly string[];

function field(text: string): Field {
  return [...new Set(words(text))].sort();
}

/** How a query word is found in a field: 0 not at all, 1 as a prefix, 2 as a whole word. */
function find(f: Field, w: string): 0 | 1 | 2 {
  let lo = 0;
  let hi = f.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (f[mid]! < w) lo = mid + 1;
    else hi = mid;
  }
  const at = f[lo];
  if (at === undefined || !at.startsWith(w)) return 0;
  return at === w ? 2 : 1;
}

interface Prepared {
  readonly entry: IndexEntry;
  readonly page: IndexPage;
  readonly title: Field;
  readonly heading: Field;
  readonly text: Field;
}

/** An index made ready for searching. */
export interface Searcher {
  search(query: string): { results: SearchResult[]; total: number };
}

/** Prepares an index: each entry's words by field, once. */
export function searcher(index: SearchIndex): Searcher {
  const prepared: Prepared[] = index.entries.map((entry) => {
    const page = index.pages[entry.p]!;
    return {
      entry,
      page,
      title: field(page.t),
      heading: field(entry.h ?? ''),
      text: field(entry.x),
    };
  });
  return {
    search(query: string) {
      const terms = [...new Set(words(query))];
      if (terms.length === 0 || query.trim().length < MIN_QUERY) return { results: [], total: 0 };
      const hits: { p: Prepared; score: number; order: number }[] = [];
      prepared.forEach((p, order) => {
        const score = scoreOf(p, terms);
        if (score > 0) hits.push({ p, score, order });
      });
      hits.sort((a, b) => b.score - a.score || a.order - b.order);
      return { results: hits.slice(0, MAX_RESULTS).map((h) => result(index.base, h.p, terms)), total: hits.length };
    },
  };
}

/**
 * The score of an entry for the query's words, 0 when one of them is missing. The page's own entry has the title; a heading's entry
 * has its heading and its text, and the page's title only as context: a heading's entry that the title alone would match is left to
 * the page's own entry.
 */
function scoreOf(p: Prepared, terms: readonly string[]): number {
  const own = p.entry.h === undefined;
  let score = 0;
  let inOwnFields = false;
  for (const t of terms) {
    let best = 0;
    const consider = (f: Field, weight: number, ownField: boolean) => {
      const how = find(f, t);
      if (how === 0) return;
      const s = weight + (how === 2 ? WHOLE_WORD : 0);
      if (s > best) best = s;
      if (ownField) inOwnFields = true;
    };
    if (own) {
      consider(p.title, TITLE, true);
    } else {
      consider(p.heading, HEADING, true);
      consider(p.title, TEXT, false);
    }
    consider(p.text, TEXT, true);
    if (best === 0) return 0;
    score += best;
  }
  return inOwnFields ? score : 0;
}

function result(base: string, p: Prepared, terms: readonly string[]): SearchResult {
  const heading = p.entry.h;
  return {
    href: base + p.page.k + (p.entry.a ? `#${p.entry.a}` : ''),
    title: heading ?? p.page.t,
    where: heading === undefined ? p.page.s : `${p.page.s} › ${p.page.t}`,
    snippet: snippet(p.entry.x, terms),
  };
}

/** A piece of the text around the first query word that starts one of its words, or its start; cut at words, with an ellipsis. */
export function snippet(text: string, terms: readonly string[]): string {
  const lower = text.toLowerCase();
  let at = -1;
  for (const t of terms) {
    const re = new RegExp(`(^|[^\\p{L}\\p{N}])${escapeRegExp(t)}`, 'u');
    const m = re.exec(lower);
    if (m && (at < 0 || m.index < at)) at = m.index + m[1]!.length;
  }
  if (text.length <= SNIPPET) return text;
  let start = at < 0 ? 0 : Math.max(0, at - SNIPPET / 4);
  if (start > 0) {
    const space = text.indexOf(' ', start);
    start = space < 0 || space > at ? start : space + 1;
  }
  let end = Math.min(text.length, start + SNIPPET);
  if (end < text.length) {
    const space = text.lastIndexOf(' ', end);
    if (space > start) end = space;
  }
  return (start > 0 ? '…' : '') + text.slice(start, end) + (end < text.length ? '…' : '');
}

function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/** A text split into the pieces the query's words start (match) and the rest, for the list to set the matches in bold. */
export function segments(text: string, terms: readonly string[]): { text: string; match: boolean }[] {
  if (terms.length === 0) return [{ text, match: false }];
  const alternatives = [...terms].sort((a, b) => b.length - a.length).map(escapeRegExp).join('|');
  const re = new RegExp(`(?<![\\p{L}\\p{N}])(?:${alternatives})`, 'giu');
  const out: { text: string; match: boolean }[] = [];
  let last = 0;
  for (const m of text.matchAll(re)) {
    if (m.index > last) out.push({ text: text.slice(last, m.index), match: false });
    out.push({ text: m[0], match: true });
    last = m.index + m[0].length;
  }
  if (last < text.length) out.push({ text: text.slice(last), match: false });
  return out;
}

/** Fetches the index; a failure says everything the answer carried. */
export type IndexLoader = (url: string) => Promise<SearchIndex>;

export const fetchIndex: IndexLoader = async (url) => {
  const res = await fetch(url, { credentials: 'same-origin', headers: { Accept: 'application/json' } });
  if (!res.ok) throw new Error(`HTTP ${res.status}${res.statusText ? ` ${res.statusText}` : ''} (GET ${url})`);
  return (await res.json()) as SearchIndex;
};

function editable(target: EventTarget | null): boolean {
  const el = target as HTMLElement | null;
  if (!el || typeof el.closest !== 'function') return false;
  return el.isContentEditable || el.closest('input, textarea, select, [contenteditable=""], [contenteditable="true"]') !== null;
}

/** Wires the header's search field of a page. */
export function wireSearch(doc: Document, load: IndexLoader = fetchIndex): void {
  const box = doc.querySelector<HTMLElement>('.docs-search');
  const input = box?.querySelector<HTMLInputElement>('input');
  const popup = box?.querySelector<HTMLElement>('.search-popup');
  const list = box?.querySelector<HTMLElement>('[role="listbox"]');
  const loading = box?.querySelector<HTMLElement>('.search-loading');
  const message = box?.querySelector<HTMLElement>('.search-message');
  const url = box?.dataset['index'];
  if (!box || !input || !popup || !list || !loading || !message || !url) return;

  let ready: Searcher | undefined;
  let pending: Promise<void> | undefined;
  let failure = '';
  let options: HTMLAnchorElement[] = [];
  let active = -1;

  const setOpen = (open: boolean) => {
    popup.hidden = !open;
    input.setAttribute('aria-expanded', String(open));
    if (!open) setActive(-1);
  };
  const setActive = (i: number) => {
    active = i;
    options.forEach((o, j) => {
      o.classList.toggle('active', j === i);
      o.setAttribute('aria-selected', String(j === i));
    });
    if (i >= 0 && options[i]) {
      input.setAttribute('aria-activedescendant', options[i].id);
      options[i].scrollIntoView?.({ block: 'nearest' });
    } else input.removeAttribute('aria-activedescendant');
  };
  const say = (text: string) => {
    message.textContent = text;
    message.hidden = text === '';
  };

  const render = () => {
    const query = input.value;
    list.replaceChildren();
    options = [];
    if (query.trim().length < MIN_QUERY) {
      setOpen(false);
      return;
    }
    setOpen(true);
    if (!ready) {
      loading.hidden = failure !== '';
      say(failure === '' ? '' : `The search could not load: ${failure}`);
      return;
    }
    loading.hidden = true;
    const terms = [...new Set(words(query))];
    const { results, total } = ready.search(query);
    if (total === 0) {
      say(`No results for “${query.trim()}”`);
      return;
    }
    say(total > results.length ? `${results.length} of ${total} results; type more to narrow them.` : '');
    results.forEach((r, i) => {
      const a = doc.createElement('a');
      a.id = `docs-search-option-${i}`;
      a.className = 'search-option';
      a.href = r.href;
      a.tabIndex = -1;
      a.setAttribute('role', 'option');
      a.setAttribute('aria-selected', 'false');
      // Each line is cut with an ellipsis where the list is narrower; its title offers it whole (R-UI-171).
      const title = doc.createElement('span');
      title.className = 'search-option-title';
      title.title = r.title;
      for (const s of segments(r.title, terms)) title.append(s.match ? bold(doc, s.text) : doc.createTextNode(s.text));
      const where = doc.createElement('span');
      where.className = 'search-option-where';
      where.title = r.where;
      where.textContent = r.where;
      const head = doc.createElement('span');
      head.className = 'search-option-head';
      head.append(title, where);
      const text = doc.createElement('span');
      text.className = 'search-option-snippet';
      text.title = r.snippet;
      for (const s of segments(r.snippet, terms)) text.append(s.match ? bold(doc, s.text) : doc.createTextNode(s.text));
      a.append(head, text);
      a.addEventListener('mousemove', () => setActive(i));
      a.addEventListener('click', () => setOpen(false));
      list.append(a);
      options.push(a);
    });
  };

  const ensure = () => {
    if (ready || pending) return;
    failure = '';
    pending = load(url)
      .then((index) => {
        ready = searcher(index);
      })
      .catch((e: unknown) => {
        failure = e instanceof Error ? e.message : String(e);
      })
      .finally(() => {
        pending = undefined;
        if (!popup.hidden || input.value.trim().length >= MIN_QUERY) render();
      });
  };

  input.addEventListener('focus', () => {
    ensure();
    if (input.value.trim().length >= MIN_QUERY) render();
  });
  input.addEventListener('input', () => {
    ensure();
    render();
  });
  input.addEventListener('keydown', (e) => {
    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault();
        if (popup.hidden) render();
        else if (options.length > 0) setActive(Math.min(active + 1, options.length - 1));
        return;
      case 'ArrowUp':
        if (popup.hidden) return;
        e.preventDefault();
        setActive(active <= 0 ? -1 : active - 1);
        return;
      case 'Enter': {
        e.preventDefault();
        const chosen = options[active] ?? options[0];
        if (chosen && !popup.hidden) chosen.click();
        return;
      }
      case 'Escape':
        if (!popup.hidden) {
          e.preventDefault();
          e.stopPropagation();
          setOpen(false);
        } else if (input.value !== '') {
          e.preventDefault();
          e.stopPropagation();
          input.value = '';
        }
        return;
      case 'Tab':
        setOpen(false);
        return;
    }
  });
  // The pointer keeps the focus in the field, so a click reaches its result.
  popup.addEventListener('mousedown', (e) => e.preventDefault());
  input.addEventListener('blur', () => setOpen(false));
  doc.addEventListener('keydown', (e) => {
    const slash = e.key === '/' && !e.ctrlKey && !e.metaKey && !e.altKey;
    const k = (e.key === 'k' || e.key === 'K') && (e.ctrlKey || e.metaKey) && !e.altKey;
    if ((slash && !editable(e.target)) || k) {
      e.preventDefault();
      input.focus();
      input.select();
    }
  });
}

function bold(doc: Document, text: string): HTMLElement {
  const b = doc.createElement('b');
  b.textContent = text;
  return b;
}
