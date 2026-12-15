import type { LayoutFinding } from './layout';

/**
 * The render check `contrast` (R-UI-044, Q-UI-2147): every visible text against the colour it is painted on, in the scheme the
 * picture shows, 4.5:1, a large text 3:1 (WCAG 1.4.3), an icon's glyph 3:1 (WCAG 1.4.11). Run in the page once per picture, in light
 * and in dark, as `page.evaluate(lowContrast)`; it carries its helpers inside and reads nothing from this module. A few milliseconds:
 * one walk over the page's text, each element's background read once.
 *
 * The background is the element's own fill and its ancestors', composited until one is opaque. A text on a picture or a gradient is
 * not judged (the check cannot know the colour under it), nor an inactive control's (WCAG exempts it: `disabled`, `aria-disabled`,
 * and the label of such a box), nor one at opacity 0, which is not seen. A colour still in its transition, the scheme switched a moment ago, is measured at its end, as the
 * picture (`animations: 'disabled'`) paints it.
 */
export function lowContrast(): LayoutFinding[] {
  type Rgba = readonly [number, number, number, number];
  for (const a of document.getAnimations()) if (a instanceof CSSTransition) a.finish();

  const parse = (v: string): Rgba | null => {
    const m = /^rgba?\(([\d.]+),\s*([\d.]+),\s*([\d.]+)(?:,\s*([\d.]+))?\)$/.exec(v);
    if (m) return [Number(m[1]), Number(m[2]), Number(m[3]), m[4] === undefined ? 1 : Number(m[4])];
    const c = /^color\(srgb ([\d.e-]+) ([\d.e-]+) ([\d.e-]+)(?: \/ ([\d.]+))?\)$/.exec(v);
    if (c) return [Number(c[1]) * 255, Number(c[2]) * 255, Number(c[3]) * 255, c[4] === undefined ? 1 : Number(c[4])];
    return null;
  };
  const over = (fg: Rgba, bg: Rgba): Rgba => {
    const a = fg[3];
    return [a * fg[0] + (1 - a) * bg[0], a * fg[1] + (1 - a) * bg[1], a * fg[2] + (1 - a) * bg[2], 1];
  };
  const luminance = (c: Rgba): number => {
    const ch = (x: number): number => {
      const s = x / 255;
      return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
    };
    return 0.2126 * ch(c[0]) + 0.7152 * ch(c[1]) + 0.0722 * ch(c[2]);
  };
  const ratio = (a: Rgba, b: Rgba): number => {
    const [x, y] = [luminance(a), luminance(b)];
    return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
  };
  const hex = (c: Rgba): string => '#' + c.slice(0, 3).map((x) => Math.round(x).toString(16).padStart(2, '0')).join('');
  // Below the page's own fill: the browser's canvas of the scheme.
  const canvas: Rgba = matchMedia('(prefers-color-scheme: dark)').matches ? [18, 18, 18, 1] : [255, 255, 255, 1];

  // The opaque colour behind an element's content, or null where a picture or a gradient lies under it.
  const backs = new Map<Element, Rgba | null>();
  const backOf = (el: Element | null): Rgba | null => {
    if (!el) return canvas;
    if (backs.has(el)) return backs.get(el) ?? null;
    const s = getComputedStyle(el);
    let back: Rgba | null;
    if (s.backgroundImage !== 'none') back = null;
    else {
      const own = parse(s.backgroundColor);
      if (!own) back = null;
      else if (own[3] >= 1) back = own;
      else {
        const below = backOf(el.parentElement);
        back = below && (own[3] === 0 ? below : over(own, below));
      }
    }
    backs.set(el, back);
    return back;
  };
  const opacityOf = (el: Element): number => {
    let o = 1;
    for (let e: Element | null = el; e; e = e.parentElement) o *= Number(getComputedStyle(e).opacity);
    return o;
  };
  const inactive = (el: Element): boolean => {
    if (el.closest(':disabled, [aria-disabled="true"]')) return true;
    const label = el.closest('label');
    const control = label && (label.control ?? label.querySelector('input, select, textarea'));
    return !!control && ((control as HTMLInputElement).disabled || control.getAttribute('aria-disabled') === 'true');
  };
  const pathOf = (el: Element): string => {
    const parts: string[] = [];
    for (let e: Element | null = el; e && e !== document.body && parts.length < 4; e = e.parentElement) {
      parts.unshift(
        e.tagName.toLowerCase() +
          Array.from(e.classList)
            .filter((c) => !c.startsWith('ng-'))
            .slice(0, 2)
            .map((c) => '.' + c)
            .join(''),
      );
    }
    return parts.join(' > ');
  };

  const found = new Map<string, LayoutFinding & { count: number }>();
  const seen = new Set<Element>();
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const text = n.nodeValue ?? '';
    const el = n.parentElement;
    if (!/\S/.test(text) || !el || seen.has(el)) continue;
    seen.add(el);
    if (el.closest('script, style, noscript, template, option, .visually-hidden, .cdk-visually-hidden, [hidden]')) continue;
    const r = el.getBoundingClientRect();
    if (r.width <= 1 || r.height <= 1) continue;
    const s = getComputedStyle(el);
    if (s.visibility !== 'visible' || inactive(el)) continue;
    const fg = parse(s.color);
    const back = backOf(el);
    // An element at opacity 0 is not seen (a row's permalink until the pointer is on the row); a faded one is measured as painted.
    const opacity = opacityOf(el);
    if (!fg || !back || fg[3] === 0 || opacity === 0) continue;
    const painted = over([fg[0], fg[1], fg[2], fg[3] * opacity], back);
    const icon = !!el.closest('.material-icons');
    const size = parseFloat(s.fontSize);
    const large = size >= 24 || (size >= 18.66 && Number(s.fontWeight) >= 700);
    const need = icon || large ? 3 : 4.5;
    const q = ratio(painted, back);
    if (q >= need) continue;
    const what = pathOf(el);
    const detail = `${icon ? 'an icon' : 'a text'} of ${q.toFixed(2)}:1 (${hex(painted)} on ${hex(back)}), below ${need}:1`;
    const key = `${what} ${detail}`;
    const known = found.get(key);
    if (known) known.count++;
    else found.set(key, { check: 'contrast', what, text: text.replace(/\s+/g, ' ').trim().slice(0, 80), detail, count: 1 });
  }
  return [...found.values()];
}
