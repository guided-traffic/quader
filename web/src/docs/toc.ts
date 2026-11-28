/** A heading of the page as the scroll-spy sees it: its id and its top edge relative to the window. */
export interface HeadingTop {
  readonly id: string;
  readonly top: number;
}

/**
 * The heading the reader is in: the last one whose top has passed the line `offset` pixels below the window's top edge (the
 * sticky header and a margin), or the first while none has.
 */
export function currentHeading(headings: readonly HeadingTop[], offset: number): string | undefined {
  let current = headings[0]?.id;
  for (const h of headings) {
    if (h.top - offset <= 0) current = h.id;
    else break;
  }
  return current;
}

/** Marks the entry of the current heading in the table of contents beside the text, as the reader scrolls. */
export function wireToc(doc: Document, win: Window, offset = 96): void {
  const links = [...doc.querySelectorAll<HTMLAnchorElement>('.docs-toc a[href^="#"]')];
  if (links.length === 0) return;
  const targets = links
    .map((a) => doc.getElementById(decodeURIComponent(a.hash.slice(1))))
    .filter((h): h is HTMLElement => h !== null);
  let queued = false;
  const update = () => {
    queued = false;
    const id = currentHeading(
      targets.map((h) => ({ id: h.id, top: h.getBoundingClientRect().top })),
      offset,
    );
    for (const a of links) {
      const on = a.hash === `#${id}`;
      a.classList.toggle('active', on);
      if (on) a.setAttribute('aria-current', 'location');
      else a.removeAttribute('aria-current');
    }
  };
  win.addEventListener(
    'scroll',
    () => {
      if (!queued) {
        queued = true;
        win.requestAnimationFrame(update);
      }
    },
    { passive: true },
  );
  update();
}
