/**
 * The lightbox of the illustrations (R-UI-276): the zoom button of a diagram or a screenshot opens it over the page, showing the
 * illustration as large as the window allows; its close button, Escape and a click beside the picture close it, and the focus
 * returns to the button. A diagram is moved into the lightbox and back, never copied: its style element carries the response's
 * nonce and its ids are its own. A screenshot's two pictures are copied, and the stylesheet shows the one of the scheme. The
 * elements are made with createElement and textContent only (Trusted Types, as the rest of the script).
 */
export function wireZoom(doc: Document): void {
  const buttons = doc.querySelectorAll<HTMLButtonElement>('figure .zoom');
  if (buttons.length === 0) return;
  const dialog = doc.createElement('dialog');
  dialog.className = 'lightbox';
  const close = doc.createElement('button');
  close.type = 'button';
  close.className = 'lightbox-close';
  close.setAttribute('aria-label', 'Close');
  const icon = doc.createElement('span');
  icon.className = 'icon';
  icon.setAttribute('aria-hidden', 'true');
  icon.textContent = 'close';
  close.append(icon);
  const body = doc.createElement('div');
  body.className = 'lightbox-body';
  dialog.append(close, body);
  doc.body.append(dialog);

  // What the lightbox shows: a diagram's svg and where it came from, or copies of a screenshot's pictures; and the button to
  // focus again.
  let moved: { svg: Element; home: Element } | null = null;
  let opener: HTMLButtonElement | null = null;

  const shut = (): void => {
    if (dialog.open) {
      if (typeof dialog.close === 'function') dialog.close();
      else dialog.removeAttribute('open');
    }
    restore();
  };
  const restore = (): void => {
    if (moved) {
      moved.home.append(moved.svg);
      (moved.home as HTMLElement).style.removeProperty('min-block-size');
    }
    moved = null;
    body.replaceChildren();
    opener?.focus();
    opener = null;
  };

  dialog.addEventListener('close', restore);
  close.addEventListener('click', shut);
  // A click on the backdrop, outside the picture, closes; the dialog element is the target only there.
  dialog.addEventListener('click', (e) => {
    if (e.target === dialog) shut();
  });

  for (const button of buttons) {
    button.addEventListener('click', () => {
      const figure = button.closest('figure');
      if (!figure) return;
      body.replaceChildren();
      const frame = figure.querySelector('.diagram-frame');
      const svg = frame?.querySelector('svg');
      dialog.classList.toggle('lightbox-diagram', !!svg);
      if (frame && svg) {
        // The empty frame keeps its height, so the page behind the lightbox does not move (CSSOM, which the CSP allows).
        (frame as HTMLElement).style.setProperty('min-block-size', `${(frame as HTMLElement).offsetHeight}px`);
        moved = { svg, home: frame };
        body.append(svg);
      } else {
        for (const img of figure.querySelectorAll('img')) {
          const copy = img.cloneNode(false) as HTMLImageElement;
          copy.removeAttribute('loading');
          body.append(copy);
        }
      }
      opener = button;
      dialog.setAttribute('aria-label', button.getAttribute('aria-label')?.replace(/^Enlarge: /, '') ?? 'Illustration');
      if (typeof dialog.showModal === 'function') dialog.showModal();
      else dialog.setAttribute('open', '');
      close.focus();
    });
  }
}
