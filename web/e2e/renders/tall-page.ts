import type { LayoutFinding } from './layout';

/**
 * How much longer the page may scroll than its visible content needs before `tall-page` names it, in CSS px. On 97 pictures that
 * scroll, of 11 screens at three widths, the excess was 0 or 1 px (2026-12-13): the shell's panel is a flex column, so no margin
 * of its last box is lost. What may legitimately stand below the last visible box elsewhere is such a margin outside a flex
 * column (a page without the shell, a block's last margin: 24 to 32 px in the app's spacing) and the half-open stage of a fold
 * that animates; 64 px is twice that margin and a fifth of a phone's window, so the check stays quiet on what the layout means and
 * names what a person sees as empty page: the closed fold of a Debian remote's keyring left 38,000 px (R-UI-215).
 */
export const TALL_PAGE_MARGIN = 64;

/**
 * The page scrolls further than its visible content needs (R-UI-215; run in the page, in the window's first height, light scheme,
 * beside `emptyScroll`): the scroller is the shell's panel (`main.content`), or the window where the page has no shell. Its
 * scroll height is compared with the bottom of the content a person can see: every element that is not `visibility: hidden` (a
 * closed `.collapse-region` and everything in it), not placed `fixed`, not for assistive technology only, and that paints something
 * of its own (it holds no element, or a text of its own, or it draws a background or a bottom border), cut at the bottom of each
 * ancestor that clips or scrolls it. A box that only wraps others is as low as what it holds: in WebKit a closed region whose
 * content is not clipped grows its track to that content, and the visible fold around it is as tall as the hidden text area. A box clipped away still lengthened Chromium's panel when nothing
 * contained its paint: a closed fold's text area of a Debian remote's keyring made the page scroll into 38,000 px of nothing, until
 * a closed `.collapse-region` contained its paint. `emptyScroll` counts every box, hidden ones too, so it cannot see this;
 * `tall-page` counts what is seen. One walk over the page's elements, a style and a box each; no layout is changed. A function run
 * in the page sees no module scope: the caller passes the margin (`page.evaluate(tallPage, TALL_PAGE_MARGIN)`).
 */
export function tallPage(margin: number): LayoutFinding[] {
  const panel = document.querySelector<HTMLElement>('main.content');
  const scroller = panel ?? (document.scrollingElement as HTMLElement | null);
  if (!scroller || scroller.scrollHeight <= scroller.clientHeight + 1) return [];
  const top = panel ? panel.getBoundingClientRect().top + panel.clientTop - panel.scrollTop : -window.scrollY;
  let bottom = 0;
  let largest: { el: Element; bottom: number } | null = null;
  // Depth first, each element with the lowest bottom an ancestor lets it show above.
  const walk = (el: Element, clip: number): void => {
    for (const child of Array.from(el.children)) {
      const style = getComputedStyle(child);
      if (style.display === 'none' || style.position === 'fixed') continue;
      if (child.matches('.visually-hidden, .cdk-visually-hidden')) continue;
      const r = child.getBoundingClientRect();
      const paints =
        child.childElementCount === 0 ||
        Array.from(child.childNodes).some((n) => n.nodeType === Node.TEXT_NODE && /\S/.test(n.textContent ?? '')) ||
        style.backgroundImage !== 'none' ||
        !/^(transparent|rgba\(0, 0, 0, 0\))$/.test(style.backgroundColor) ||
        (parseFloat(style.borderBottomWidth) > 0 && style.borderBottomStyle !== 'none');
      const shown = paints && style.visibility !== 'hidden' && r.height >= 1 && r.width >= 2;
      if (shown) {
        const b = Math.min(r.bottom, clip) - top;
        if (b > bottom) {
          bottom = b;
          largest = { el: child, bottom: b };
        }
      }
      // A box that clips or scrolls its content holds it inside its padding box; `display: contents` has no box.
      const clips = style.display !== 'contents' && (style.overflowY !== 'visible' || style.contain.includes('paint'));
      walk(child, clips ? Math.min(clip, r.bottom - parseFloat(style.borderBottomWidth)) : clip);
    }
  };
  walk(scroller === document.scrollingElement ? document.body : scroller, Infinity);
  const needs = Math.max(scroller.clientHeight, bottom + parseFloat(getComputedStyle(scroller).paddingBottom));
  const excess = Math.round(scroller.scrollHeight - needs);
  if (excess <= margin) return [];
  const last = largest as { el: Element; bottom: number } | null;
  const path = (e: Element | null): string => {
    const parts: string[] = [];
    for (let x = e; x && x !== scroller && x !== document.body && parts.length < 4; x = x.parentElement) {
      const classes = Array.from(x.classList).filter((c) => !c.startsWith('ng-'));
      parts.unshift(x.tagName.toLowerCase() + classes.slice(0, 2).map((c) => '.' + c).join(''));
    }
    return parts.join(' > ');
  };
  return [
    {
      check: 'tall-page',
      what: panel ? 'main.content' : 'html',
      text: '',
      detail:
        `the page scrolls ${excess.toLocaleString('en')} px further than its visible content needs` +
        (last ? `; the lowest visible box is ${path(last.el)} at ${Math.round(last.bottom).toLocaleString('en')} px` : ''),
      count: 1,
    },
  ];
}
