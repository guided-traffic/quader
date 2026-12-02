/**
 * The drawer of the public site's legal pages (R-UI-226 on the site of R-ARCH-039; the owner, 2026-12-02): a plain click on a link
 * of the legal bar opens the page's text in the dialog the layout holds (`dialog.docs-drawer`), which slides in from the right. Its
 * close button, Escape and a click beside it slide it out, and the focus returns to the link; the page behind does not scroll while it
 * is open (docs.scss). The text is the page's own document, read from the site's origin and parsed by the browser
 * (`XMLHttpRequest` with `responseType = 'document'`, no script sink under the CSP's Trusted Types), its `.docs-content` moved in by
 * importNode; a page read once is kept. A click that asks for a new tab, and a read that fails, keep the link's way to the page.
 */

/** Reads a document of the site; null when it does not answer it. */
export type ReadDocument = (url: string) => Promise<Document | null>;

/** The browser's parse of a document of the site's origin, without a script sink. */
export const readDocument: ReadDocument = (url) =>
  new Promise((resolve) => {
    const xhr = new XMLHttpRequest();
    xhr.open('GET', url);
    xhr.responseType = 'document';
    xhr.onload = () => resolve(xhr.status === 200 ? xhr.responseXML : null);
    xhr.onerror = () => resolve(null);
    xhr.send();
  });

export function wireLegal(doc: Document, read: ReadDocument = readDocument, go: (url: string) => void = (url) => location.assign(url)): void {
  const dialog = doc.querySelector<HTMLDialogElement>('dialog.docs-drawer');
  const links = doc.querySelectorAll<HTMLAnchorElement>('.docs-footer .legal-bar a[href]');
  if (!dialog || links.length === 0) return;
  const title = dialog.querySelector<HTMLElement>('.docs-drawer-title')!;
  const text = dialog.querySelector<HTMLElement>('.docs-drawer-text')!;
  const loading = dialog.querySelector<HTMLElement>('.docs-drawer-loading')!;
  const kept = new Map<string, Node[]>();
  let opener: HTMLAnchorElement | null = null;
  let shown = '';

  const restore = (): void => {
    dialog.classList.remove('closing');
    opener?.focus();
    opener = null;
  };
  dialog.addEventListener('close', restore);
  // Slides out first where the browser animates (a reduced-motion setting and a test's DOM have no motion to wait for).
  const shut = async (): Promise<void> => {
    if (!dialog.open || dialog.classList.contains('closing')) return;
    dialog.classList.add('closing');
    const motions = typeof dialog.getAnimations === 'function' ? dialog.getAnimations({ subtree: false }) : [];
    await Promise.all(motions.map((m) => m.finished.catch(() => undefined)));
    if (typeof dialog.close === 'function') dialog.close();
    else {
      dialog.removeAttribute('open');
      restore();
    }
  };
  dialog.querySelector('.docs-drawer-close')?.addEventListener('click', () => void shut());
  dialog.addEventListener('cancel', (e) => {
    e.preventDefault();
    void shut();
  });
  // A click on the backdrop, beside the drawer: the dialog element is the target only there, its content fills it otherwise.
  dialog.addEventListener('click', (e) => {
    if (e.target === dialog) void shut();
  });

  const show = (nodes: Node[]): void => {
    text.replaceChildren(...nodes.map((n) => doc.importNode(n, true)));
    loading.hidden = true;
  };

  for (const link of links) {
    link.addEventListener('click', (e) => {
      if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
      e.preventDefault();
      const url = link.href;
      opener = link;
      shown = url;
      title.textContent = link.textContent;
      const cached = kept.get(url);
      if (cached) show(cached);
      else {
        text.replaceChildren();
        loading.hidden = false;
      }
      if (typeof dialog.showModal === 'function') dialog.showModal();
      else dialog.setAttribute('open', '');
      title.focus();
      if (cached) return;
      void read(url).then((page) => {
        const content = page?.querySelector('.docs-article .docs-content');
        if (!content) {
          go(url);
          return;
        }
        const nodes = [...content.childNodes];
        kept.set(url, nodes);
        // Another link was chosen meanwhile: its text stands.
        if (shown === url) show(nodes);
      });
    });
  }
}
