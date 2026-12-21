import { wireCopyButtons } from './copy';
import { wireLegal } from './legal';
import { wireNav } from './nav';
import { SCHEME_KEY, SchemeStore, applyStoredScheme, currentScheme, labelToggle, toggleScheme } from './scheme';
import { currentHeading, wireToc } from './toc';
import { wireZoom } from './zoom';

/** A page of the documentation site as the server writes it, reduced to what the script touches. */
function page(): Document {
  const doc = document.implementation.createHTMLDocument('Docs');
  doc.body.innerHTML = `
    <header><button class="nav-toggle" aria-expanded="false"></button>
      <button class="scheme-toggle" aria-pressed="false"><span class="icon">dark_mode</span></button></header>
    <nav id="docs-nav"><a href="/docs/use/">Overview</a></nav>
    <main>
      <h2 id="one">One</h2><h2 id="two">Two</h2><h3 id="three">Three</h3>
      <div class="code-block"><div class="code-head"><span class="code-lang">bash</span></div><pre><code>npm ci\n</code></pre></div>
      <aside class="docs-toc"><a href="#one">One</a><a href="#two">Two</a><a href="#three">Three</a></aside>
    </main>`;
  return doc;
}

function memory(initial: Record<string, string> = {}): SchemeStore & { data: Record<string, string> } {
  const data = { ...initial };
  return { data, getItem: (k) => data[k] ?? null, setItem: (k, v) => void (data[k] = v) };
}

describe('the documentation site script', () => {
  it('R-UI-050 the drawer opens and closes with its button, Escape and a chosen link', () => {
    const doc = page();
    wireNav(doc);
    const button = doc.querySelector<HTMLButtonElement>('.nav-toggle')!;
    button.click();
    expect(doc.body.classList.contains('nav-open')).toBe(true);
    expect(button.getAttribute('aria-expanded')).toBe('true');
    doc.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    expect(doc.body.classList.contains('nav-open')).toBe(false);
    button.click();
    doc.querySelector<HTMLAnchorElement>('#docs-nav a')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    expect(doc.body.classList.contains('nav-open')).toBe(false);
    expect(button.getAttribute('aria-expanded')).toBe('false');
  });

  it('R-UI-050 the table of contents marks the heading the reader is in', () => {
    const tops = [
      { id: 'one', top: -400 },
      { id: 'two', top: 50 },
      { id: 'three', top: 300 },
    ];
    expect(currentHeading(tops, 96)).toBe('two');
    expect(currentHeading(tops, 0)).toBe('one');
    expect(currentHeading([{ id: 'one', top: 500 }], 96)).toBe('one');
    expect(currentHeading([], 96)).toBeUndefined();

    const doc = page();
    const at: Record<string, number> = { one: -400, two: 40, three: 600 };
    for (const id of Object.keys(at)) {
      doc.getElementById(id)!.getBoundingClientRect = () => ({ top: at[id] }) as DOMRect;
    }
    const win = { addEventListener: vi.fn(), requestAnimationFrame: vi.fn() } as unknown as Window;
    wireToc(doc, win);
    const active = [...doc.querySelectorAll('.docs-toc a.active')].map((a) => a.textContent);
    expect(active).toEqual(['Two']);
    expect(doc.querySelector('.docs-toc a[href="#two"]')!.getAttribute('aria-current')).toBe('location');
  });

  it('R-UI-050 the reader’s own scheme wins over the account’s and is kept in the browser', () => {
    const root = document.createElement('html');
    root.dataset['accountScheme'] = 'dark';
    applyStoredScheme(root, memory());
    expect(root.dataset['scheme']).toBeUndefined();
    expect(currentScheme(root, false)).toBe('dark');
    const store = memory();
    expect(toggleScheme(root, store, false)).toBe('light');
    expect(store.data[SCHEME_KEY]).toBe('light');
    const next = document.createElement('html');
    next.dataset['accountScheme'] = 'dark';
    applyStoredScheme(next, store);
    expect(currentScheme(next, true)).toBe('light');
    const broken: SchemeStore = {
      getItem: () => {
        throw new Error('blocked');
      },
      setItem: () => {
        throw new Error('blocked');
      },
    };
    applyStoredScheme(next, broken);
    expect(toggleScheme(next, broken, true)).toBe('dark');
    const button = page().querySelector<HTMLButtonElement>('.scheme-toggle')!;
    labelToggle(button, 'dark');
    expect(button.getAttribute('aria-pressed')).toBe('true');
    expect(button.querySelector('.icon')!.textContent).toBe('light_mode');
  });

  it('R-UI-050 a code block gets a copy button that puts its text on the clipboard', async () => {
    const doc = page();
    const writeText = vi.fn(() => Promise.resolve());
    wireCopyButtons(doc, { writeText });
    const button = doc.querySelector<HTMLButtonElement>('.code-head .copy-button')!;
    expect(button.textContent).toContain('Copy');
    button.click();
    await Promise.resolve();
    expect(writeText).toHaveBeenCalledWith('npm ci\n');
    await Promise.resolve();
    expect(button.textContent).toContain('Copied');
  });
});

describe('the lightbox of the illustrations', () => {
  function illustrated(): Document {
    const doc = document.implementation.createHTMLDocument('Docs');
    doc.body.innerHTML = `
      <figure class="diagram"><div class="diagram-frame"><svg id="d-1"><title>Which rule decides</title></svg></div>
        <button class="zoom" type="button" aria-label="Enlarge: Which rule decides">zoom_in</button></figure>
      <figure class="shot"><button class="zoom shot-open" type="button" aria-label="Enlarge: The tab">
        <img class="shot-light" src="/docs/_/shots/a.light-ABCDEFGH.webp" alt="The tab" loading="lazy">
        <img class="shot-dark" src="/docs/_/shots/a.dark-ABCDEFGH.webp" alt="The tab" loading="lazy"></button></figure>`;
    return doc;
  }

  it('R-UI-276 a diagram moves into the lightbox and back, so its style and ids stay one', () => {
    const doc = illustrated();
    wireZoom(doc);
    const zoom = doc.querySelector<HTMLButtonElement>('.diagram .zoom')!;
    zoom.click();
    const dialog = doc.querySelector<HTMLDialogElement>('dialog.lightbox')!;
    expect(dialog.hasAttribute('open')).toBe(true);
    expect(dialog.getAttribute('aria-label')).toBe('Which rule decides');
    expect(dialog.querySelector('#d-1')).not.toBeNull();
    expect(doc.querySelectorAll('#d-1').length).toBe(1);
    dialog.querySelector<HTMLButtonElement>('.lightbox-close')!.click();
    expect(dialog.hasAttribute('open')).toBe(false);
    expect(doc.querySelector('.diagram-frame #d-1')).not.toBeNull();
  });

  it('R-UI-276 a screenshot shows copies of both pictures, loaded at once, and a click beside them closes it', () => {
    const doc = illustrated();
    wireZoom(doc);
    doc.querySelector<HTMLButtonElement>('.shot .zoom')!.click();
    const dialog = doc.querySelector<HTMLDialogElement>('dialog.lightbox')!;
    const copies = dialog.querySelectorAll('img');
    expect(Array.from(copies).map((i) => i.className)).toEqual(['shot-light', 'shot-dark']);
    expect(copies[0]?.hasAttribute('loading')).toBe(false);
    expect(doc.querySelectorAll('figure.shot img').length).toBe(2);
    dialog.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    expect(dialog.hasAttribute('open')).toBe(false);
    expect(dialog.querySelectorAll('img').length).toBe(0);
  });
});

describe('the drawer of the legal pages', () => {
  // The footer and the dialog as the layout writes them on the public site (internal/manual/layout.html), reduced to what the script
  // touches, in the test's own document, which takes the focus; the page that the drawer reads is a document of the site with its text
  // in the article's content.
  afterEach(() => document.body.replaceChildren());
  function site(): Document {
    const doc = document;
    doc.body.innerHTML = `
      <footer class="docs-footer"><nav class="legal-bar"><ul>
        <li><a href="/imprint" aria-haspopup="dialog">Impressum</a></li><li><a href="/privacy" aria-haspopup="dialog">Privacy notice</a></li>
      </ul></nav></footer>
      <dialog class="docs-drawer" aria-labelledby="docs-drawer-title">
        <div class="docs-drawer-head"><h2 id="docs-drawer-title" class="docs-drawer-title" tabindex="-1"></h2>
          <button class="docs-drawer-close" type="button" aria-label="Close"></button></div>
        <div class="docs-drawer-body"><div class="quader-loading docs-drawer-loading" role="status"></div>
          <div class="docs-article docs-drawer-text"></div></div>
      </dialog>`;
    return doc;
  }
  function legalPage(text: string): Document {
    const doc = document.implementation.createHTMLDocument('Impressum');
    doc.body.innerHTML = `<article class="docs-article"><h1>Impressum</h1><div class="docs-content"><p>${text}</p></div></article>`;
    return doc;
  }
  const flush = () => new Promise((r) => setTimeout(r));

  it('R-UI-226 a click opens the page text in the drawer, read once; its button and a click beside it close it, the focus back on the link', async () => {
    const doc = site();
    const read = vi.fn((url: string) => Promise.resolve(url.endsWith('/imprint') ? legalPage('Example Operations GmbH') : null));
    const go = vi.fn();
    wireLegal(doc, read, go);
    const dialog = doc.querySelector<HTMLDialogElement>('dialog.docs-drawer')!;
    const imprint = doc.querySelector<HTMLAnchorElement>('a[href="/imprint"]')!;

    // A click that asks for a new tab keeps the link's way (seen at the document, which then holds the test's DOM in place).
    let kept = false;
    const stop = (e: Event) => {
      kept = !e.defaultPrevented;
      e.preventDefault();
    };
    doc.addEventListener('click', stop);
    imprint.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, metaKey: true }));
    doc.removeEventListener('click', stop);
    expect(kept).toBe(true);
    expect(dialog.hasAttribute('open')).toBe(false);

    imprint.click();
    expect(dialog.hasAttribute('open')).toBe(true);
    expect(dialog.querySelector('.docs-drawer-title')!.textContent).toBe('Impressum');
    expect(doc.activeElement).toBe(dialog.querySelector('.docs-drawer-title'));
    expect(dialog.querySelector<HTMLElement>('.docs-drawer-loading')!.hidden).toBe(false);
    await flush();
    expect(dialog.querySelector('.docs-drawer-text')!.textContent).toBe('Example Operations GmbH');
    expect(dialog.querySelector<HTMLElement>('.docs-drawer-loading')!.hidden).toBe(true);
    dialog.querySelector<HTMLButtonElement>('.docs-drawer-close')!.click();
    await flush();
    expect(dialog.hasAttribute('open')).toBe(false);
    expect(doc.activeElement).toBe(imprint);

    imprint.click();
    expect(dialog.querySelector('.docs-drawer-text')!.textContent).toBe('Example Operations GmbH');
    expect(read).toHaveBeenCalledTimes(1);
    dialog.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await flush();
    expect(dialog.hasAttribute('open')).toBe(false);

    // A page the site does not answer: the link's way to it.
    doc.querySelector<HTMLAnchorElement>('a[href="/privacy"]')!.click();
    await flush();
    expect(go).toHaveBeenCalledWith(expect.stringMatching(/\/privacy$/));
  });
});
