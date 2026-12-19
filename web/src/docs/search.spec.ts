import { MAX_RESULTS, SearchIndex, segments, searcher, snippet, wireSearch } from './search';

const index: SearchIndex = {
  base: '/docs/',
  pages: [
    { k: 'use/access-tokens', t: 'Access tokens', s: 'Use' },
    { k: 'formats/npm', t: 'npm', s: 'Formats' },
    { k: 'operate/runbook', t: 'Runbook', s: 'Install and operate' },
  ],
  entries: [
    { p: 0, x: 'Let a tool act as you. A token has a scope.' },
    { p: 0, h: 'Create a token', a: 'create-a-token', x: 'Open the user menu.' },
    { p: 0, h: 'Revoke', a: 'revoke', x: 'Revoking ends every session the token opened.' },
    { p: 1, x: 'Set up the npm client.' },
    { p: 1, h: 'Authenticate', a: 'authenticate', x: 'Write the token into .npmrc with npm config set.' },
    { p: 2, x: 'What to do when a scan stops.' },
    { p: 2, h: 'Tokenizer errors', a: 'tokenizer-errors', x: 'A broken parser.' },
  ],
};

describe('the search of the documentation site', () => {
  it('R-UI-050 ranks the page title before a heading before the text, by prefixes of whole words', () => {
    const s = searcher(index);
    expect(s.search('token').results.map((r) => r.href)).toEqual([
      // the title "Access tokens" (prefix), then the headings "Create a token" (whole word) and "Tokenizer errors" (prefix), then the
      // texts in reading order
      '/docs/use/access-tokens',
      '/docs/use/access-tokens#create-a-token',
      '/docs/operate/runbook#tokenizer-errors',
      '/docs/use/access-tokens#revoke',
      '/docs/formats/npm#authenticate',
    ]);
    // every word of the query must be found; the page's title gives a heading context, but alone never matches it
    expect(s.search('npm token').results.map((r) => r.href)).toEqual(['/docs/formats/npm#authenticate']);
    expect(s.search('npm revoke').total).toBe(0);
    expect(s.search('oken').total).toBe(0);
    expect(s.search('t').total).toBe(0);
    const first = s.search('create tok').results[0]!;
    expect(first).toEqual({
      href: '/docs/use/access-tokens#create-a-token',
      title: 'Create a token',
      where: 'Use › Access tokens',
      snippet: 'Open the user menu.',
    });
    expect(s.search('scope').results[0]!.where).toBe('Use');
  });

  it('R-UI-050 shows at most eight results and says how many there are', () => {
    const many: SearchIndex = {
      base: '/docs/',
      pages: [{ k: 'use/a', t: 'A', s: 'Use' }],
      entries: Array.from({ length: 12 }, (_, i) => ({ p: 0, h: `Step ${i}`, a: `step-${i}`, x: 'repository' })),
    };
    const { results, total } = searcher(many).search('repo');
    expect(results.length).toBe(MAX_RESULTS);
    expect(total).toBe(12);
  });

  it('R-UI-050 cuts the text around the first word found and sets the matches apart', () => {
    const long = `${'word '.repeat(60)}the token is here ${'more '.repeat(60)}`;
    const cut = snippet(long, ['token']);
    expect(cut.startsWith('…') && cut.endsWith('…') && cut.includes('the token is here')).toBe(true);
    expect(cut.length).toBeLessThan(170);
    expect(snippet('Short text.', ['x'])).toBe('Short text.');
    expect(segments('Tokens and a token, untokened', ['token'])).toEqual([
      { text: 'Token', match: true },
      { text: 's and a ', match: false },
      { text: 'token', match: true },
      { text: ', untokened', match: false },
    ]);
  });
});

/** The header of a page as the server writes it, reduced to the search. */
function header(doc = document.implementation.createHTMLDocument('Docs')): Document {
  doc.body.innerHTML = `
    <header><div class="docs-search" role="search" data-index="/docs/_/search-ABCDEFGH.json">
      <div class="search-box"><input id="docs-search" type="text" role="combobox" aria-expanded="false"></div>
      <div class="search-popup" hidden>
        <div class="quader-loading search-loading" role="status" hidden>Loading the search.</div>
        <p class="search-message" role="status" hidden></p>
        <div role="listbox"></div>
      </div>
    </div></header>
    <main><p contenteditable="true">text</p></main>`;
  return doc;
}

function key(target: EventTarget, k: string, init: KeyboardEventInit = {}): KeyboardEvent {
  const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...init });
  target.dispatchEvent(e);
  return e;
}

function type(input: HTMLInputElement, text: string): void {
  input.value = text;
  input.dispatchEvent(new Event('input'));
}

describe('the search field of the documentation site', () => {
  // The test of the window's own document leaves its header and the focus in the field; the next spec file of the worker shares the
  // document, and a test of the focus there found it in this field (FocusOnNavigation, R-UI-044).
  afterEach(() => {
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
    document.body.innerHTML = '';
  });

  it('R-UI-217 shows the spinner while the index loads, then the results; a failure says what the answer carried', async () => {
    const doc = header();
    let resolve!: (i: SearchIndex) => void;
    const urls: string[] = [];
    wireSearch(doc, (url) => {
      urls.push(url);
      return new Promise((r) => (resolve = r));
    });
    const input = doc.querySelector<HTMLInputElement>('input')!;
    const popup = doc.querySelector<HTMLElement>('.search-popup')!;
    const loading = doc.querySelector<HTMLElement>('.search-loading')!;
    input.dispatchEvent(new Event('focus'));
    expect(urls).toEqual(['/docs/_/search-ABCDEFGH.json']);
    type(input, 'to');
    expect(popup.hidden).toBe(false);
    expect(input.getAttribute('aria-expanded')).toBe('true');
    expect(loading.hidden).toBe(false);
    resolve(index);
    await new Promise((r) => setTimeout(r));
    expect(loading.hidden).toBe(true);
    // "to" starts "tokens", "token", "tokenizer" and is the word "to" of the runbook's text
    expect(doc.querySelectorAll('[role="option"]').length).toBe(6);
    expect(urls.length).toBe(1);

    const failing = header();
    wireSearch(failing, () => Promise.reject(new Error('HTTP 503 Service Unavailable (GET /docs/_/search-ABCDEFGH.json)')));
    const field = failing.querySelector<HTMLInputElement>('input')!;
    type(field, 'token');
    await new Promise((r) => setTimeout(r));
    const message = failing.querySelector<HTMLElement>('.search-message')!;
    expect(message.hidden).toBe(false);
    expect(message.textContent).toBe('The search could not load: HTTP 503 Service Unavailable (GET /docs/_/search-ABCDEFGH.json)');
  });

  it('R-UI-050 / and Ctrl+K focus the field, the arrows move, Enter opens, Escape closes and then empties; no result says the query', async () => {
    // The window's own document, which alone takes the focus.
    const doc = header(document);
    wireSearch(doc, () => Promise.resolve(index));
    const input = doc.querySelector<HTMLInputElement>('input')!;
    const popup = doc.querySelector<HTMLElement>('.search-popup')!;

    key(doc.querySelector('[contenteditable]')!, '/');
    expect(doc.activeElement).not.toBe(input);
    expect(key(doc.body, '/').defaultPrevented).toBe(true);
    expect(doc.activeElement).toBe(input);
    input.blur();
    key(doc.body, 'k', { ctrlKey: true });
    expect(doc.activeElement).toBe(input);

    type(input, 'token');
    await new Promise((r) => setTimeout(r));
    const options = [...doc.querySelectorAll<HTMLAnchorElement>('[role="option"]')];
    expect(options.map((o) => o.querySelector('.search-option-title')!.textContent)).toEqual([
      'Access tokens',
      'Create a token',
      'Tokenizer errors',
      'Revoke',
      'Authenticate',
    ]);
    expect(options[1]!.querySelector('b')!.textContent).toBe('token');
    expect(options[1]!.querySelector('.search-option-where')!.textContent).toBe('Use › Access tokens');
    // A line cut with an ellipsis offers its whole text as its title (R-UI-171).
    const lines = [...options[1]!.querySelectorAll('.search-option-title, .search-option-where, .search-option-snippet')];
    expect(lines).toHaveLength(3);
    expect(lines.map((l) => l.getAttribute('title'))).toEqual(lines.map((l) => l.textContent));

    key(input, 'ArrowDown');
    key(input, 'ArrowDown');
    expect(input.getAttribute('aria-activedescendant')).toBe(options[1]!.id);
    expect(options[1]!.getAttribute('aria-selected')).toBe('true');
    key(input, 'ArrowUp');
    key(input, 'ArrowUp');
    expect(input.hasAttribute('aria-activedescendant')).toBe(false);
    for (let i = 0; i < 9; i++) key(input, 'ArrowDown');
    expect(input.getAttribute('aria-activedescendant')).toBe(options[4]!.id);

    const opened: string[] = [];
    options[4]!.addEventListener('click', (e) => {
      e.preventDefault();
      opened.push(options[4]!.getAttribute('href')!);
    });
    key(input, 'Enter');
    expect(opened).toEqual(['/docs/formats/npm#authenticate']);
    expect(popup.hidden).toBe(true);

    type(input, 'zebra crossing');
    expect(doc.querySelector('.search-message')!.textContent).toBe('No results for “zebra crossing”');
    key(input, 'Escape');
    expect(popup.hidden).toBe(true);
    expect(input.value).toBe('zebra crossing');
    key(input, 'Escape');
    expect(input.value).toBe('');
  });
});
