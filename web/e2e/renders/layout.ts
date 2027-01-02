/**
 * The layout checks of `make ui-renders` (R-UI-170 to R-UI-174, docs/developer/web-ui.md#renders-of-every-screen): what the
 * owner and the development agent kept finding by eye in the pictures, measured in the page once per picture. Each finding
 * fails the screen, unless `allowed` below names it with its reason.
 *
 * `layoutFindings` runs in the page (`page.evaluate`), so it carries its helpers inside and reads nothing from this module.
 */

/** One defect of the layout, as the render report and failures.txt name it. */
export interface LayoutFinding {
  /**
   * Which check found it: `icon-apart`, `broken`, `row-offset`, `row-actions`, `stacked-offset`, `stacked-place`, `label-apart`,
   * `empty-cell`, `cell-overflow`, `card-overflow`, `clipped`, `label-cut`, `cramped`, `stacked-fits`, `sideways`, `empty-scroll`, `tab-scrollbar`, `english`,
   * `inner-scroll`, `heading-broken`, `overlay-out`, `card-over-mark`, `cut`, `separator-start`, `legal-apart`, `loading-place`, `loading-scroll`,
   * `name-over`, `column-lines`, `column-side`, `switch-apart`, `facts-apart`, `facts-lines`, `copy-apart`, `field-apart`, `box-apart`, `hash-primary`,
   * `direction-control`, `sidebar-scroll`, `header-word`, `picture` (render.spec.ts),
   * `contrast` (contrast.ts), `press-moved` and `load-moved` (presses.ts).
   */
  readonly check: string;
  /** The element, as a path of up to four tags with their first two classes. */
  readonly what: string;
  /** Its text, shortened. */
  readonly text: string;
  /** What was measured. */
  readonly detail: string;
  /** How many elements of the same path showed it in this picture; the first one is described. */
  readonly count: number;
}

/**
 * The findings of the picture's present state (run in the page). Cheap: one walk over the elements of each kind, no waiting,
 * no change of the page but the measurement of a stacked table and of a stacked row's column names, which is undone in the same
 * task (no frame is painted between).
 */
export function layoutFindings(): LayoutFinding[] {
  // A style of the measurement carries the page's nonce: a page served with its content security policy (the Bastion's, R-BAS-117)
  // refuses a style without it, and the measurement would see the page unchanged (Q-UI-1447).
  const measureStyle = (): HTMLStyleElement => {
    const style = document.createElement('style');
    const nonce =
      document.querySelector('quader-root')?.getAttribute('ngcspnonce') ??
      document.querySelector('meta[name="csp-nonce"]')?.getAttribute('content');
    if (nonce) style.nonce = nonce;
    return style;
  };
  const found = new Map<
    string,
    { check: string; what: string; text: string; detail: string; count: number }
  >();
  const add = (check: string, el: Element, text: string, detail: string): void => {
    const what = pathOf(el);
    const key = `${check} ${what}`;
    const known = found.get(key);
    if (known) known.count++;
    else
      found.set(key, {
        check,
        what,
        text: text.replace(/\s+/g, ' ').trim().slice(0, 80),
        detail,
        count: 1,
      });
  };

  function pathOf(el: Element): string {
    const parts: string[] = [];
    for (
      let e: Element | null = el;
      e && e !== document.body && parts.length < 4;
      e = e.parentElement
    ) {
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
  }

  const ICON =
    '.material-icons, quader-format-icon, quader-format-mark, quader-visibility-icon, quader-project-mark, quader-avatar';
  const inIcon = (el: Element | null): boolean => !!el?.closest(ICON);

  /** Shown: has a box, is not hidden, and is not text for assistive technology only. */
  function shown(el: Element): boolean {
    const r = el.getBoundingClientRect();
    // A box of a pixel is clipped to nothing (a stacked list's header that sorts nothing, kept for assistive technology).
    if (r.width <= 1 || r.height <= 1) return false;
    if (el.closest('.visually-hidden, .cdk-visually-hidden, [hidden]')) return false;
    return getComputedStyle(el).visibility !== 'hidden';
  }

  /**
   * The boxes of the visible text inside an element, line by line in document order, without the glyphs of icons; with
   * `primary`, without a second line the element has by design (`.secondary`, the description under a name).
   */
  function textRects(el: Element, primary = false): DOMRect[] {
    const rects: DOMRect[] = [];
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    const range = document.createRange();
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      if (!/\S/.test(n.nodeValue ?? '')) continue;
      const parent = n.parentElement;
      if (!parent || inIcon(parent) || !shown(parent)) continue;
      if (primary && parent.closest('.secondary')) continue;
      range.selectNodeContents(n);
      for (const r of Array.from(range.getClientRects()))
        if (r.width > 0.5 && r.height > 0) rects.push(r);
    }
    return rects;
  }

  /** How many lines boxes hold: two boxes share a line when they overlap by half the lower one's height. */
  function lineCount(rects: readonly DOMRect[]): number {
    const lines: { top: number; bottom: number }[] = [];
    for (const r of [...rects].sort((a, b) => a.top - b.top)) {
      const line = lines.find(
        (l) =>
          Math.min(l.bottom, r.bottom) - Math.max(l.top, r.top) >=
          Math.min(l.bottom - l.top, r.height) / 2,
      );
      if (line) {
        line.top = Math.min(line.top, r.top);
        line.bottom = Math.max(line.bottom, r.bottom);
      } else lines.push({ top: r.top, bottom: r.bottom });
    }
    return lines.length;
  }

  // The text of a finding is what the element shows: its text and its elements' text, without an icon's glyph name and without a
  // comment, whose `textContent` is the comment itself (the anchor Angular leaves for a block, `<!--container-->`, read
  // "For a remote repository without upstream keys container" as a fold's label, Q-UI-810).
  const textOf = (el: Element): string =>
    Array.from(el.childNodes)
      .map((n) => {
        if (n.nodeType === Node.TEXT_NODE) return n.textContent ?? '';
        if (n.nodeType === Node.ELEMENT_NODE && !inIcon(n as Element)) return n.textContent ?? '';
        return '';
      })
      .join(' ');

  /** The words an element shows a sighted reader, one space between them: without an icon's glyph and text for assistive technology. */
  function visibleText(el: Element): string {
    let words = '';
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const parent = n.parentElement;
      if (!parent || inIcon(parent) || parent.closest('.visually-hidden, .cdk-visually-hidden, [hidden]')) continue;
      words += n.nodeValue ?? '';
    }
    return words.replace(/\s+/g, ' ').trim();
  }

  /** Measures a text in a face (the width of an ellipsis), without a change of the page. */
  const measureCanvas = document.createElement('canvas').getContext('2d')!;

  // ---- icon-apart and off-line: a control or an icon off the line of its text (R-UI-170, R-UI-175) ---------------------------
  // A unit is a control or an icon: what a person sees as one thing beside a text (UNIT below). A unit inside a unit is a part of
  // the outer one: the glyph of a button is the button, so the button's box is measured, not its glyph. Its text is the nearest
  // text in its row: the next sibling with visible text outside every unit, else the previous one, else the same among the
  // siblings of its parent, and so on up to the row's box (Q-UI-721). How a box lays its children out decides what a row is:
  //   - a flex row: one row, unless a wrapping row put them on two of its lines;
  //   - a flex column, a grid's other row, a block above or below: the unit is laid out above or below its text on purpose, and
  //     the search stops there;
  //   - a grid's cell that is not next to the unit's, another cell between them: the two are laid out apart on purpose (a top
  //     bar's name at its start and its actions at its end, the Bastion's name of two lines among them), and the search stops;
  //   - running text (inline boxes in a block): one row, unless the line broke between them;
  //   - a table's cell bounds the search: the row of a table is the check `row-offset`'s.
  // Its middle must be the middle of the text's first line within LINE_TOLERANCE px, the line measured on its text in the face of the
  // text's block (lineBox: a value in the system's monospace face that starts the line stands by that face's metrics); a unit after its text may instead stand on
  // the text's last line (it continues the text: a "new window" mark after a link of two lines); a picture (an avatar, a project's
  // mark, a grade's shield) at least 1.5 lines high beside a text of two lines or more is centred on the first two lines or on the
  // whole text (a card's figure); a control beside a framed box (a code block, a list of members) stands on the box, not on the
  // text inside it, and is not measured (Q-UI-724). A unit that shares no height with the line is `icon-apart`; one that shares some but stands off its middle is
  // `off-line`. A control that a wrapping row moved to its next line (a toolbar at 390 px) is not a finding; an icon, a mark, a
  // status or a copy button moved away from its text is.
  const LINE_TOLERANCE = 1;
  const UNIT = [
    'button:not(.link)',
    'a.btn',
    '[role="button"]:not(.link)',
    '[role="switch"]',
    '[role="checkbox"]',
    '[role="radio"]',
    'input[type="checkbox"]',
    'input[type="radio"]',
    'select',
    'input.text-input',
    '.badge',
    'span:is(.ok, .warn, .bad):has(> .material-icons)',
    '.chip',
    'quader-avatar',
    'quader-project-mark',
    'quader-format-mark',
    'quader-format-icon',
    'quader-own-picture',
    'quader-visibility-icon',
    'quader-copy-button',
    'quader-grade-shield',
    '.picture',
    '.material-icons',
  ].join(', ');
  /**
   * The units that belong to their text: moved to another line than it, they are a defect wherever they stand. A unit with a word
   * of its own (a badge, a status, a chip) says what it is wherever it stands, and may wrap to a line of its own like a word. The
   * help sign explains the name before it (R-UI-267): alone on a line it explains nothing.
   */
  const ATTACHED =
    '.material-icons, quader-format-icon, quader-format-mark, quader-visibility-icon, quader-project-mark, quader-own-picture, quader-avatar, quader-copy-button, quader-grade-shield, .picture, input[type="checkbox"], input[type="radio"], .help-sign';
  const PICTURE = 'quader-avatar, quader-project-mark, quader-own-picture, quader-format-mark, quader-grade-shield, .picture';
  /** The marks that lead a list's row, flush with the top of their name (R-UI-020, R-UI-102). */
  const TOP_FLUSH = '.icon-name > :is(quader-format-mark, quader-project-mark.medium)';
  const range = document.createRange();

  /** Shown for the search of a text: a box of `display: contents` has no box of its own, but its children do. */
  const visibleBox = (el: Element): boolean => {
    const s = getComputedStyle(el);
    if (s.display === 'contents')
      return (
        s.visibility !== 'hidden' && !el.closest('.visually-hidden, .cdk-visually-hidden, [hidden]')
      );
    return shown(el);
  };
  const positioned = (el: Element): boolean =>
    /^(absolute|fixed)$/.test(getComputedStyle(el).position);
  /** The box of a unit: a host of `display: inline` around a box (a copy button's host) is measured by what it holds. */
  const boxOf = (unit: Element): DOMRect => {
    if (getComputedStyle(unit).display !== 'inline' || unit.children.length === 0)
      return unit.getBoundingClientRect();
    const rects = Array.from(unit.children)
      .filter(shown)
      .map((c) => c.getBoundingClientRect());
    if (rects.length === 0) return unit.getBoundingClientRect();
    const top = Math.min(...rects.map((r) => r.top));
    const bottom = Math.max(...rects.map((r) => r.bottom));
    const left = Math.min(...rects.map((r) => r.left));
    const right = Math.max(...rects.map((r) => r.right));
    return new DOMRect(left, top, right - left, bottom - top);
  };
  /** The font family of the text a box of lines() holds. */
  const faceOf = new WeakMap<DOMRect, string>();
  /**
   * The box a line is measured on: its first box in the face of the block that holds the text (`of`), else its first box. A value in
   * another face (a `code` in the system's monospace face, Q-UI-1211) sits on the line's baseline, but its face's content area
   * stands around that baseline by the face's own ascent and descent, which differ per system: measured on such a box, the
   * permission explanation's row stood within the tolerance with Menlo on macOS and 1.5 px off on the CI runners (Q-UI-722).
   */
  const lineBox = (line: DOMRect[], of: Node): DOMRect | undefined => {
    const el = of.nodeType === Node.ELEMENT_NODE ? (of as Element) : of.parentElement;
    const face = el ? getComputedStyle(el).fontFamily : '';
    return line.find((r) => faceOf.get(r) === face) ?? line[0];
  };
  /** The visible text of a node outside every unit and every positioned box, as its lines (top to bottom), each a list of boxes. */
  function lines(node: Node): DOMRect[][] {
    const rects: DOMRect[] = [];
    const take = (t: Node): void => {
      if (!/\S/.test(t.nodeValue ?? '')) return;
      const p = t.parentElement;
      if (!p || p.closest(UNIT) || !shown(p)) return;
      for (let e: Element | null = p; e && e !== node; e = e.parentElement)
        if (positioned(e)) return;
      // A text cut to its first lines (`-webkit-line-clamp`) still has boxes for the lines nobody sees, under the box that cuts it.
      let end = Infinity;
      for (let e: Element | null = p; e; e = e === node ? null : e.parentElement)
        if (getComputedStyle(e).webkitLineClamp !== 'none')
          end = Math.min(end, e.getBoundingClientRect().bottom);
      range.selectNodeContents(t);
      const face = getComputedStyle(p).fontFamily;
      for (const r of Array.from(range.getClientRects()))
        if (r.width > 0.5 && r.height > 0 && middle(r) < end) {
          rects.push(r);
          faceOf.set(r, face);
        }
    };
    if (node.nodeType === Node.TEXT_NODE) take(node);
    else if (node.nodeType === Node.ELEMENT_NODE) {
      const e = node as Element;
      if (e.matches(UNIT) || !visibleBox(e) || positioned(e)) return [];
      const walker = document.createTreeWalker(e, NodeFilter.SHOW_TEXT);
      for (let n = walker.nextNode(); n; n = walker.nextNode()) take(n);
    }
    const out: { top: number; bottom: number; rects: DOMRect[] }[] = [];
    for (const r of rects) {
      const line = out.find(
        (l) =>
          Math.min(l.bottom, r.bottom) - Math.max(l.top, r.top) >=
          Math.min(l.bottom - l.top, r.height) / 2,
      );
      if (line) {
        line.top = Math.min(line.top, r.top);
        line.bottom = Math.max(line.bottom, r.bottom);
        line.rects.push(r);
      } else out.push({ top: r.top, bottom: r.bottom, rects: [r] });
    }
    return out.sort((a, b) => a.top - b.top).map((l) => l.rects);
  }
  const middle = (r: DOMRect): number => (r.top + r.bottom) / 2;
  const overlaps = (a: DOMRect, b: DOMRect): boolean =>
    Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > 0;
  /** On one line: they share at least half the height of the lower of the two (a badge that wrapped touches the line above). */
  const sameLine = (a: DOMRect, b: DOMRect): boolean =>
    Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) >= Math.min(a.height, b.height) / 2;
  /**
   * A framed box: a block with a border or a filled background of its own and padding (a code block, a list of members, a field).
   * A control beside one stands on the box, as two boxes side by side do, not on the first line of the text inside it.
   */
  const framed = (el: Element): boolean => {
    const s = getComputedStyle(el);
    if (/^inline/.test(s.display) || s.display === 'contents') return false;
    const fill =
      s.backgroundColor !== 'rgba(0, 0, 0, 0)' &&
      s.backgroundColor !== 'transparent' &&
      parseFloat(s.paddingTop) >= 4;
    return parseFloat(s.borderTopWidth) > 0 || fill;
  };
  /**
   * Whether the unit stands beside a framed box of the sibling: the sibling is one, or holds one at the unit's height (a list of
   * members under its heading, with Add and Remove beside the list). The first 200 boxes of the sibling are looked at.
   */
  const inFrame = (n: Node, box: DOMRect): boolean => {
    if (n.nodeType !== Node.ELEMENT_NODE) return false;
    const walker = document.createTreeWalker(n, NodeFilter.SHOW_ELEMENT);
    let seen = 0;
    for (let e: Node | null = n; e && seen < 200; e = walker.nextNode(), seen++) {
      const el = e as Element;
      if (!el.matches(UNIT) && framed(el) && overlaps(el.getBoundingClientRect(), box)) return true;
    }
    return false;
  };
  const inline = (n: Node): boolean =>
    n.nodeType === Node.TEXT_NODE ||
    (n.nodeType === Node.ELEMENT_NODE && /^inline/.test(getComputedStyle(n as Element).display));
  /** The box that lays out a box's children: a box of `display: contents` hands them to its parent. */
  const layoutBox = (el: Element): Element => {
    let e: Element = el;
    while (e.parentElement && getComputedStyle(e).display === 'contents') e = e.parentElement;
    return e;
  };
  const nodeBox = (n: Node): DOMRect | null => {
    if (n.nodeType === Node.ELEMENT_NODE) return (n as Element).getBoundingClientRect();
    range.selectNodeContents(n);
    return range.getBoundingClientRect();
  };

  /** Where a unit's text is, or why there is none to measure it against. */
  type Text = {
    node: Node;
    side: 'after' | 'before';
    lines: DOMRect[][];
    wrapped: boolean;
    framed: boolean;
  };
  function textOfUnit(unit: Element, box: DOMRect): Text | 'stacked' | null {
    let branch: Element = unit;
    for (let depth = 0; depth < 8; depth++) {
      const parent = branch.parentElement;
      if (
        !parent ||
        parent === document.body ||
        parent.matches('main, [role="dialog"], tr, tbody, thead, table')
      )
        return null;
      const lay = layoutBox(parent);
      const ls = getComputedStyle(lay);
      const kids = Array.from(parent.childNodes);
      const at = kids.indexOf(branch);
      const order: [ChildNode, 'after' | 'before'][] = [
        ...kids.slice(at + 1).map((n) => [n, 'after'] as [ChildNode, 'after']),
        ...kids
          .slice(0, at)
          .reverse()
          .map((n) => [n, 'before'] as [ChildNode, 'before']),
      ];
      let stacked = false;
      for (const [n, side] of order) {
        // Whether the sibling holds text at all, cheaply (no layout): a sibling with text decides where the search ends.
        if (!/\S/.test(n.textContent ?? '')) continue;
        // How the box lays the unit's branch and the sibling out, decided before the sibling's text is measured: a block of a
        // whole page beside a header's button is not walked.
        let arrangement: 'row' | 'text' | 'stack';
        if (/flex/.test(ls.display))
          arrangement = ls.flexDirection.startsWith('column') ? 'stack' : 'row';
        else if (/grid/.test(ls.display)) {
          const nb = nodeBox(n);
          const between =
            side === 'after'
              ? kids.slice(at + 1, kids.indexOf(n))
              : kids.slice(kids.indexOf(n) + 1, at);
          const apart = between.some((c) => c.nodeType === Node.ELEMENT_NODE);
          arrangement =
            ls.gridTemplateColumns.trim().split(/\s+/).length < 2 ||
            !nb ||
            !overlaps(nb, box) ||
            apart
              ? 'stack'
              : 'row';
        } else arrangement = inline(branch) && inline(n) ? 'text' : 'stack';
        if (arrangement === 'stack') {
          // A block above or below the unit, a column, a grid's other row: laid out so on purpose.
          if (
            n.nodeType === Node.TEXT_NODE ||
            (n.nodeType === Node.ELEMENT_NODE &&
              !(n as Element).matches(UNIT) &&
              visibleBox(n as Element))
          )
            stacked = true;
          continue;
        }
        const ls2 = lines(n);
        if (ls2.length === 0) continue;
        const lineBox = (side === 'after' ? ls2[0] : ls2[ls2.length - 1])?.[0];
        if (!lineBox) continue;
        // Two lines of a wrapping row (a toolbar that wrapped, or an icon that left its text), or a line of running text that
        // broke between the unit and its text.
        const wrapped =
          arrangement === 'row'
            ? /flex/.test(ls.display) &&
              ls.flexWrap !== 'nowrap' &&
              !ls2.some((l) => l.some((r) => overlaps(r, box)))
            : !sameLine(lineBox, box);
        return {
          node: n,
          side,
          lines: ls2,
          wrapped,
          framed: arrangement === 'row' && inFrame(n, box),
        };
      }
      if (stacked) return 'stacked';
      // A column of controls without a text (Add, Remove and Move between two lists): the controls stand above and below each other
      // beside the boxes they act on, as a toolbar of their own, and are not paired with a text further away.
      if (
        depth === 0 &&
        /flex/.test(ls.display) &&
        ls.flexDirection.startsWith('column') &&
        Array.from(parent.children).filter((c) => c.matches(UNIT)).length > 1
      ) {
        return 'stacked';
      }
      // A table's cell is the end of the search: the row is the check row-offset's.
      if (parent.matches('td, th')) return null;
      branch = parent;
    }
    return null;
  }

  const outermost = (el: Element): boolean => !el.parentElement?.closest(UNIT);
  const unitsSeen = new Set<Element>();
  const nameOf = (unit: Element): string =>
    unit.getAttribute('aria-label') ??
    ((unit.textContent ?? '').replace(/\s+/g, ' ').trim().slice(0, 30) ||
      unit.tagName.toLowerCase());
  for (const unit of Array.from(document.querySelectorAll(UNIT))) {
    if (!outermost(unit) || !shown(unit) || positioned(unit)) continue;
    const box = boxOf(unit);
    const found = textOfUnit(unit, box);
    if (found === null || found === 'stacked') continue;
    unitsSeen.add(unit);
    const textName = (found.node.textContent ?? '').replace(/\s+/g, ' ').trim();
    const first = found.lines[0] ?? [];
    const last = found.lines[found.lines.length - 1] ?? [];
    const firstBox = first[0];
    if (!firstBox) continue;
    if (found.framed) continue;
    if (found.wrapped) {
      if (unit.matches(ATTACHED)) {
        const near = found.side === 'after' ? firstBox : (last[last.length - 1] ?? firstBox);
        add(
          'icon-apart',
          unit,
          textName,
          `"${nameOf(unit)}" stands at y ${Math.round(box.top)}, its text's line at y ${Math.round(near.top)}`,
        );
      }
      continue;
    }
    // The mark that leads a list's row stands flush with the top of its name's first line, beside one line or more (the owner,
    // 2026-12-02: "Format-Icons bitte bündig TOP"; R-UI-020, R-UI-102): its top is the top of the text's box, never a middle.
    if (unit.matches(TOP_FLUSH)) {
      const textTop = nodeBox(found.node)?.top ?? firstBox.top;
      const gap = box.top - textTop;
      if (Math.abs(gap) > LINE_TOLERANCE) {
        add(
          'off-line',
          unit,
          textName,
          `the top of "${nameOf(unit)}" is ${Math.abs(gap).toFixed(1)} px ${gap > 0 ? 'below' : 'above'} the top of its text's first line`,
        );
      }
      continue;
    }
    const m = middle(box);
    // Each line on its box in the face of its text's block (lineBox): a value in the monospace face that starts it is no measure.
    const targets = [middle(lineBox(first, found.node) ?? firstBox)];
    if (found.side === 'before') {
      const lastBox = lineBox(last.slice().reverse(), found.node);
      if (lastBox) targets.push(middle(lastBox));
    }
    // A picture of two lines and more: centred on the first two lines (a name and its key), or on its whole text (a card's figure).
    // Its text is every text beside it on that side: a name and its key may be two boxes of one grid (the project switcher).
    if (unit.matches(PICTURE) && box.height >= 1.5 * firstBox.height) {
      const kids = Array.from(found.node.parentNode?.childNodes ?? []);
      const at = kids.indexOf(found.node as ChildNode);
      const beside = found.side === 'after' ? kids.slice(at) : kids.slice(0, at + 1);
      const all = beside.flatMap((n) => lines(n)).sort((a, b) => a[0]!.top - b[0]!.top);
      const line2 = all.find((l) => l[0]!.top >= firstBox.bottom - 1)?.[0];
      if (line2) targets.push((firstBox.top + line2.bottom) / 2);
      // The whole text is the boxes beside it, its buttons included (a profile's picture beside a sentence and its buttons).
      const boxes = beside.map(nodeBox).filter((r): r is DOMRect => !!r && r.height > 0);
      if (boxes.length > 0 && (line2 || boxes.some((r) => r.height > 1.5 * firstBox.height))) {
        targets.push(
          (Math.min(...boxes.map((r) => r.top)) + Math.max(...boxes.map((r) => r.bottom))) / 2,
        );
      }
    }
    const off = targets.map((t) => m - t).reduce((a, b) => (Math.abs(b) < Math.abs(a) ? b : a));
    if (Math.abs(off) <= LINE_TOLERANCE) continue;
    if (
      !overlaps(box, firstBox) &&
      !(found.side === 'before' && last[0] && overlaps(box, last[0]))
    ) {
      add(
        'icon-apart',
        unit,
        textName,
        `"${nameOf(unit)}" stands at y ${Math.round(box.top)}, its text's line at y ${Math.round(firstBox.top)}`,
      );
    } else {
      add(
        'off-line',
        unit,
        textName,
        `the middle of "${nameOf(unit)}" (${Math.round(box.height)} px high) is ${Math.abs(off).toFixed(1)} px ${off > 0 ? 'below' : 'above'} the middle of its text's first line`,
      );
    }
  }

  // ---- broken: a short thing broken across lines (R-UI-171) ---------------------------------------------------------------
  // What the style guide keeps on one line: a status or a badge, a chip, a button's label (not a button that is a row's name in
  // the look of a link, `button.link`, which wraps as a name does, nor the toggle that is a section's heading), a tab, a list's header
  // (not one that may wrap, `th.wrap-label`, Q-UI-1666, which breaks between its words: broken-word below measures it), a date or a
  // time (`time`; the relative
  // time and its absolute one in brackets may stand on two lines, Q-UI-431), a key or an identifier in a cell (`translate="no"`;
  // not a name that may break beside its icon, Q-UI-425, nor a key a list lets wrap, Q-UI-303, nor its `.secondary` line), a
  // number with its unit, a format, a class and a level. A notice or a verdict in a paragraph (`p.warn`) is a sentence and wraps.
  // A table of a document (the manual, a guide, a README) is prose, not a list, and is not measured.
  const stackedTable = (el: Element): boolean => {
    const t = el.closest('table');
    return !!t && getComputedStyle(t).display !== 'table';
  };
  // In a block of a stacked list an identifier longer than its field's column of values cannot stand on one line, and breaks there
  // (Q-UI-1050): an image's media type of 45 characters at 390 px. Measured, not named: one that would fit and broke is a finding. An
  // item of a list of identifiers (`.id-item`, Q-UI-2348), a time (Q-UI-2370) and a badge are measured against their cell's column of values.
  const widerThanItsField = (el: Element): boolean => {
    const cell = el.matches('td') ? el : el.matches('.id-item, time, .badge') ? el.closest('td') : null;
    if (!cell || !stackedTable(cell)) return false;
    const before = getComputedStyle(cell, '::before');
    const name =
      before.content !== 'none' && before.display !== 'inline' ? parseFloat(before.width) || 0 : 0;
    const cs = getComputedStyle(cell);
    const room =
      cell.getBoundingClientRect().width -
      parseFloat(cs.paddingLeft) -
      parseFloat(cs.paddingRight) -
      name;
    // A time and a badge are a box as wide as their field's column of values at most (`max-inline-size: 100%`, Q-UI-2370): one is wider than its field
    // where it is wider on one line than that box. It breaks at its spaces, which its lines' widths leave out, so it is measured on one
    // line, for a moment within this task.
    if (el instanceof HTMLElement && el.matches('time, .badge')) {
      if (getComputedStyle(el).maxInlineSize !== '100%') return false;
      const box = el.getBoundingClientRect().width;
      const { whiteSpace, maxInlineSize } = el.style;
      el.style.whiteSpace = 'nowrap';
      el.style.maxInlineSize = 'none';
      const wide = el.getBoundingClientRect().width;
      Object.assign(el.style, { whiteSpace, maxInlineSize });
      // The browser breaks it where it is any part of a pixel wider than its box.
      return wide > box + 0.01;
    }
    return textRects(el, true).reduce((sum, r) => sum + r.width, 0) > room;
  };
  const oneLine: readonly [string, string][] = [
    ['status', '.badge, span.ok, span.warn, span.bad, .chip'],
    // Not the toggle of a section's heading (`h2 > button.toggle`): its label is the heading and wraps as a heading does (a
    // guide's "Remove a version, import tasks and tombstones" at 390 px, in two lines on the runner and in one on a Mac). Nor the sort
    // button of a header that may wrap (`th.wrap-label`, Q-UI-1666): its label is the header's, which broken-word measures as a cell.
    [
      'button',
      'button:not(.link):not(:is(h1, h2, h3, h4) > .toggle):not(th.wrap-label .th-sort), a.btn, [role="tab"]',
    ],
    ['header', 'table.data thead th:not(.wrap-label)'],
    ['time', 'time'],
    // A cell that holds a list of identifiers (`<quader-id-list>`, Q-UI-2348) wraps between its items: each item is measured, not
    // the cell, in a cell that wraps (`td.wrap`, a policy's actions) too.
    [
      'identifier',
      'td[translate="no"]:not(.wrap):not(:has(.id-item)), th[scope="row"][translate="no"]:not(.wrap-name), table.data .id-item',
    ],
    // A number and its unit stay on one line; the label of a column of figures is no number. A header that may wrap (`th.wrap-label`:
    // every sortable header, and one declared `wrap`, Q-UI-1666) is measured by broken-word for a word broken inside itself,
    // as `header` leaves it; a right-aligned one ("From the cache" over the usage's figures) was a number in two lines here. A header
    // that may not wrap stays `header`'s.
    ['number', 'td.num, th.num:not(.wrap-label)'],
    ['format', '.format-name, .format-word, .class-name, .type-cell, td.level, td.level-cell'],
  ];
  for (const [kind, selector] of oneLine) {
    for (const el of Array.from(document.querySelectorAll(selector))) {
      if (!shown(el)) continue;
      if (
        kind === 'identifier' &&
        (el.querySelector('.icon-name, .wrap-name') ||
          (el.matches('th') && stackedTable(el)) ||
          widerThanItsField(el))
      )
        continue;
      if (kind === 'header' && stackedTable(el)) continue;
      if ((kind === 'time' || (kind === 'status' && el.matches('.badge'))) && lineCount(textRects(el, true)) > 1 && widerThanItsField(el)) continue;
      const lines = lineCount(textRects(el, true));
      if (lines > 1)
        add(
          'broken',
          el,
          textOf(el),
          `a ${kind} in ${lines} lines, ${Math.round(el.getBoundingClientRect().width)} px wide`,
        );
    }
  }

  // ---- broken-word: a short word of a list's cell or of a card's fact broken inside itself (R-UI-171) ----------------------
  // A column narrower than a word of ten letters ("Platfor" / "m enginee" / "ring", a project in the audit log). A long token (an
  // identifier, a path, a hash) may break where it must when no column holds it (Q-UI-425): the run of characters without a space
  // around the break is such a token when it is longer than 16 characters, and so is the text of `code`. A fact's value (`dl > dd`)
  // is measured too (G4-10): there a long token broken is a defect as well where the term's column took more room than the value's,
  // so that the value was squeezed beside a term that did not need the room ("3rdpartylicenses.txt" beside "Licences of the bundled
  // software" on the System page at 390 px).
  // The term of a fact's value: the `dt` before it, where the list lays them out side by side; null where it stands above.
  const termOf = (dd: Element): Element | null => {
    let el = dd.previousElementSibling;
    while (el && el.tagName !== 'DT') el = el.previousElementSibling;
    if (!el) return null;
    const a = el.getBoundingClientRect();
    const b = dd.getBoundingClientRect();
    return a.right <= b.left + 1 && a.bottom > b.top ? el : null;
  };
  // A list's header that may wrap (`th.wrap-label`, Q-UI-1666) is measured as a cell: it breaks between its words, never inside one.
  for (const cell of Array.from(
    document.querySelectorAll(
      'table.data > tbody > tr > :is(td, th), table.data > thead > tr > th.wrap-label, dl > dd',
    ),
  )) {
    if (
      !shown(cell) ||
      (cell.matches('td, th') && stackedTable(cell)) ||
      lineCount(textRects(cell)) < 2
    )
      continue;
    const term = cell.matches('dd') ? termOf(cell) : null;
    const squeezed =
      term !== null && term.getBoundingClientRect().width > cell.getBoundingClientRect().width + 1;
    const walker = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT);
    const range = document.createRange();
    let broken: string | null = null;
    for (let n = walker.nextNode(); n && !broken; n = walker.nextNode()) {
      const text = n.nodeValue ?? '';
      const parent = n.parentElement;
      if (!/\S/.test(text) || !parent || inIcon(parent) || !shown(parent) || parent.closest('code'))
        continue;
      let top: number | null = null;
      for (let i = 0; i < text.length && !broken; i++) {
        range.setStart(n, i);
        range.setEnd(n, i + 1);
        // The last box, as for a heading (`heading-broken`): the first letter after a soft hyphen has the hyphen's box before its own.
        const rects = range.getClientRects();
        const r = rects[rects.length - 1];
        if (!r) continue;
        if (
          top !== null &&
          r.top > top + 2 &&
          /[\p{L}\p{N}]/u.test(text[i - 1] ?? '') &&
          /[\p{L}\p{N}]/u.test(text[i] ?? '')
        ) {
          const before = /\S*$/u.exec(text.slice(0, i))?.[0] ?? '';
          const after = /^\S*/u.exec(text.slice(i))?.[0] ?? '';
          if (before.length + after.length <= 16 || squeezed) broken = `${before}|${after}`;
        }
        top = r.top;
      }
    }
    if (broken) {
      const [head, tail] = broken.split('|');
      add(
        'broken',
        cell,
        textOf(cell),
        `the word "${head}${tail}" broken inside itself ("${head}" / "${tail}"), the cell ${Math.round(cell.getBoundingClientRect().width)} px wide`,
      );
    }
  }

  // ---- row-offset and row-actions: a row laid out differently from its neighbours (R-UI-172, R-UI-176) ---------------------
  // In a table's row the first line of every cell's text and every control of a cell without text (an action cell, a check box's
  // cell) have one middle, the row's name's, within LINE_TOLERANCE px: the baseline is not compared, because a smaller text centred
  // in a badge has the same middle and another baseline. A control in a cell with text is measured against that text above
  // (`off-line`), so a defect is named once. A row that stands as a block (R-UI-174) is measured on its first line: the name and the
  // actions. Every table is measured but a document's (the manual, a guide, a README: `.readme`); its head as well as its body.
  // Then the action cells of one list (`table.data`): the same construction in every row that has one (a menu, a word, an icon),
  // as R-UI-163 asks.
  for (const table of Array.from(document.querySelectorAll<HTMLTableElement>('table'))) {
    if (!shown(table) || table.closest('.readme')) continue;
    const signatures = new Map<string, number>();
    let example: Element | null = null;
    for (const row of Array.from(table.rows)) {
      if (row.closest('table') !== table || !shown(row)) continue;
      const anchors: { cell: Element; rect: DOMRect; what: string }[] = [];
      for (const cell of Array.from(row.cells)) {
        if (!shown(cell)) continue;
        // The sort button of a header that may wrap (`th.wrap-label`, Q-UI-1666) holds the header's text: the cell stands on the first
        // line of its label, as a header of plain text does (Q-UI-1666), not on the middle of a button of two lines.
        const sort = cell.matches('th.wrap-label') ? cell.querySelector('.th-sort') : null;
        const label = sort && shown(sort) ? textRects(sort, true).sort((a, b) => a.top - b.top)[0] : undefined;
        if (label) {
          anchors.push({ cell, rect: label, what: '' });
          continue;
        }
        const text = lines(cell)[0]?.[0];
        const units = Array.from(cell.querySelectorAll(UNIT)).filter(
          (unit) =>
            outermost(unit) && shown(unit) && !positioned(unit) && unit.closest('table') === table,
        );
        // A control on a line of its own above the cell's text (a state's badge with the rule that decided it or a link under it,
        // Q-CUR-157) is the cell's first line, and the text under it its second: its middle is above the text's top. A control beside
        // the text shares the text's line and is measured against it (`off-line`).
        const first = units
          .map((unit) => ({ unit, rect: boxOf(unit) }))
          .sort((a, b) => a.rect.top - b.rect.top)[0];
        if (text && !(first && middle(first.rect) < text.top)) {
          anchors.push({ cell, rect: text, what: '' });
          continue;
        }
        if (text && first) {
          anchors.push({ cell, rect: first.rect, what: nameOf(first.unit) });
          continue;
        }
        // A cell without text: its controls, each once (one measured against a text of its row already is named there).
        for (const unit of units)
          if (!unitsSeen.has(unit)) anchors.push({ cell, rect: boxOf(unit), what: nameOf(unit) });
      }
      const ref =
        anchors.find((a) => a.what === '' && a.cell.matches('th[scope="row"]')) ??
        anchors.find((a) => a.what === '') ??
        anchors[0];
      if (ref && anchors.length > 1) {
        const refText = (ref.cell.textContent ?? '').replace(/\s+/g, ' ').trim().slice(0, 30);
        const stackedRow = getComputedStyle(row).display !== 'table-row';
        for (const a of anchors) {
          // A stacked row's later lines: each cell there is a fact with its column's name, not a part of the first line.
          if (a === ref || (stackedRow && a.rect.top >= ref.rect.bottom)) continue;
          const off = middle(a.rect) - middle(ref.rect);
          if (Math.abs(off) > LINE_TOLERANCE) {
            add(
              'row-offset',
              a.cell,
              a.what || (a.cell.textContent ?? ''),
              `${a.what ? `the middle of "${a.what}"` : "the middle of the cell's first line"} is ${Math.abs(off).toFixed(1)} px ${off > 0 ? 'below' : 'above'} that of "${refText}" of its row`,
            );
          }
        }
      }
      if (!table.matches('table.data') || row.parentElement?.tagName !== 'TBODY') continue;
      const actions = row.querySelector(':scope > td.actions');
      if (!actions) continue;
      const kinds = Array.from(actions.querySelectorAll('button, a.btn'))
        .filter(shown)
        .map((b) => {
          if (b.getAttribute('aria-haspopup')) return 'menu';
          return textRects(b).length > 0 ? 'word' : 'icon';
        })
        .sort()
        .join('+');
      if (!kinds) continue;
      signatures.set(kinds, (signatures.get(kinds) ?? 0) + 1);
      example ??= actions;
    }
    if (signatures.size > 1 && example) {
      add(
        'row-actions',
        example,
        '',
        `the action cells of one table are built ${signatures.size} ways: ${[...signatures].map(([k, n]) => `${k} (${n})`).join(', ')}`,
      );
    }
  }

  // ---- stacked-offset and label-apart: the facts of a stacked row (R-UI-174, R-UI-175, Q-UI-762) ---------------------------
  // After its first line a row that stands as a block is a run of facts, each its column's name (`td[data-label]::before`) and
  // its value. The value's first line stands on the name's line (`label-apart`: a meter's box under its "Now"), and the facts side
  // by side on one line of the block have their names on one middle within LINE_TOLERANCE px (`stacked-offset`: an ended token's
  // "Ended", centred with its two lines against "Limit" and "Last used", a line above them); a value of two lines grows downwards.
  // The name is a pseudo-element, measured by a span of its text in its place (`nameBoxes`). A value whose first piece is wider than the room
  // beside the name (a long key that does not break, a link of the house, which is a box of its own) starts on the next line by
  // right, and is no finding: measured, not named by a selector.
  // The first piece of a value, in the order it is read: the first word of its first text, or its first box that does not break
  // inside (an inline-block, an inline flex or grid box, a picture, a control). A block, a flex or grid box and a list are looked
  // into: they put the value on a line of its own, and the question is whether what starts them would fit beside the name.
  const ATOMIC = /^inline-(block|flex|grid|table)$/;
  function firstPiece(node: Node): number | null {
    for (let n = node.firstChild; n; n = n.nextSibling) {
      if (n.nodeType === Node.TEXT_NODE) {
        const text = n.nodeValue ?? '';
        const start = text.search(/\S/);
        if (start < 0) continue;
        const end = text.slice(start).search(/\s/);
        range.setStart(n, start);
        range.setEnd(n, end < 0 ? text.length : start + end);
        return range.getBoundingClientRect().width;
      }
      if (n.nodeType !== Node.ELEMENT_NODE) continue;
      const e = n as Element;
      const d = getComputedStyle(e).display;
      if (d === 'none' || positioned(e) || e.closest('.visually-hidden, .cdk-visually-hidden'))
        continue;
      if (ATOMIC.test(d) || e.matches('img, svg, input, select, textarea') || e.matches(UNIT)) {
        const r = e.getBoundingClientRect();
        if (r.width > 0) return r.width;
        continue;
      }
      const inner = firstPiece(e);
      if (inner !== null) return inner;
    }
    return null;
  }
  // Where a value starts: the left of its first text, or of its first box that holds no text of its own and is seen (a control, an
  // icon, a meter's bar), in reading order. A box that holds text is looked into: its text is where the reader's eye lands.
  function firstLeft(node: Node): number | null {
    for (let n = node.firstChild; n; n = n.nextSibling) {
      if (n.nodeType === Node.TEXT_NODE) {
        if (!/\S/.test(n.nodeValue ?? '')) continue;
        range.selectNodeContents(n);
        const r = Array.from(range.getClientRects()).find((x) => x.width > 0.5 && x.height > 0);
        if (r) return r.left;
        continue;
      }
      if (n.nodeType !== Node.ELEMENT_NODE) continue;
      const e = n as Element;
      if (
        getComputedStyle(e).display === 'none' ||
        positioned(e) ||
        e.closest('.visually-hidden, .cdk-visually-hidden')
      )
        continue;
      const r = e.getBoundingClientRect();
      if (
        e.matches(UNIT) ||
        e.matches('img, svg, input, select, textarea, button') ||
        (!/\S/.test(e.textContent ?? '') && r.width > 0.5 && r.height > 0.5)
      ) {
        if (r.width > 0.5) return r.left;
        continue;
      }
      const inner = firstLeft(e);
      if (inner !== null) return inner;
    }
    return null;
  }
  // The column's name of a cell, as it stands: the pseudo-element has no box to measure, so for the measurement it is replaced by
  // a span of the same text in the same place (an inline box of a block cell, an item of a flex or grid cell) and put back in
  // the same task. A mark of no width beside the name wrapped to its own line in a flex cell and measured a line too low.
  // Every name of the page is measured at once: the spans of all cells stand in together, one layout places them, and each is read
  // against its cell, so a cell that a span above it moved is read where it stood. One cell at a time cost two layouts of the page
  // a cell: 43 s for the 1,744 names of the usage table at 390 px, where at once, with the same boxes to the pixel, took 85 ms.
  const MEASURED = 'data-quader-layout-name';
  const nameStyle = measureStyle();
  nameStyle.textContent = `[${MEASURED}]::before { content: none !important; }`;
  document.head.append(nameStyle);
  // The span takes the pseudo-element's box as well as its text: in the shared table's blocks the name is a cell of its own, as wide as
  // the list's column of names (Q-UI-1050), and the value stands beside that column, not beside the name's last letter. It takes the
  // name's `white-space` too: a name inherits it from its cell, and a number's cell (`td.num`) is nowrap, so a name there stood on one
  // line over its figure at 390 px (2026-11-26) where the span, which wraps, would have measured it in its column.
  const NAME_BOX = [
    'display',
    'inline-size',
    'box-sizing',
    'padding-inline-end',
    'vertical-align',
    'flex',
    'overflow-wrap',
    'white-space',
    'color',
  ] as const;
  // The name's text is measured as it stands, letter by letter: a name wraps between its words where its column is narrower than it,
  // never inside a word (Q-UI-1068). "Veröffentlicht" stood as "Veröffentli" / "cht" in the column of names of the list around it
  // (a Debian repository's versions opened in its packages at 390 px in German, 2026-11-24): `broken` is the word and where it broke.
  type NameBox = { text: DOMRect; column: DOMRect; broken: string | null };
  function nameBoxes(cells: readonly Element[]): Map<Element, NameBox> {
    const boxes = new Map<Element, NameBox>();
    const named = cells.filter((cell) => (cell.getAttribute('data-label') ?? '') !== '');
    const stood = named.map((cell) => cell.getBoundingClientRect());
    const spans = named.map((cell) => {
      const label = cell.getAttribute('data-label') ?? '';
      const before = getComputedStyle(cell, '::before');
      const span = document.createElement('span');
      span.textContent = `${label} `;
      for (const p of NAME_BOX) {
        // An inline name has no width of its own: its computed width is `auto`, which the span keeps.
        if (p === 'inline-size' && before.display === 'inline') continue;
        span.style.setProperty(p, before.getPropertyValue(p));
      }
      return span;
    });
    named.forEach((cell, i) => {
      cell.setAttribute(MEASURED, '');
      cell.prepend(spans[i]!);
    });
    named.forEach((cell, i) => {
      const label = cell.getAttribute('data-label') ?? '';
      const node = spans[i]!.firstChild!;
      const now = cell.getBoundingClientRect();
      const dx = stood[i]!.left - now.left;
      const dy = stood[i]!.top - now.top;
      const at = (r: DOMRect): DOMRect => new DOMRect(r.x + dx, r.y + dy, r.width, r.height);
      range.setStart(node, 0);
      range.setEnd(node, label.length);
      const text = at(range.getBoundingClientRect());
      const column = at(spans[i]!.getBoundingClientRect());
      let broken: string | null = null;
      let top: number | null = null;
      for (let k = 0; k < label.length && !broken; k++) {
        range.setStart(node, k);
        range.setEnd(node, k + 1);
        const r = range.getClientRects()[0];
        if (!r) continue;
        if (
          top !== null &&
          r.top > top + 2 &&
          /[\p{L}\p{N}]/u.test(label[k - 1] ?? '') &&
          /[\p{L}\p{N}]/u.test(label[k] ?? '')
        ) {
          broken = `${/\S*$/u.exec(label.slice(0, k))?.[0] ?? ''}|${/^\S*/u.exec(label.slice(k))?.[0] ?? ''}`;
        }
        top = r.top;
      }
      boxes.set(cell, { text, column, broken });
    });
    named.forEach((cell, i) => {
      spans[i]!.remove();
      cell.removeAttribute(MEASURED);
    });
    return boxes;
  }
  // ---- stacked-place: a field of a stacked list at the same place in every block (R-UI-174, Q-UI-1050) -------------------------
  // The fields of a stacked row stand a line each, the names in one column and the values in the next, so a reader finds a field at
  // the same place in every card of the list: every name of a list starts at one x from its card's start and every value at another,
  // within LINE_TOLERANCE px, and no two fields of a card share a line. Side by side, as many to a line as fit, "Format" stood beside "Project" in one
  // block and beside "Class" in the next (T-25's renders, 2026-11-23).
  const places = new Map<Element, { name: number; value: number; label: string }>();
  const stackedRows = Array.from(
    document.querySelectorAll<HTMLTableRowElement>(
      '.quader-data-table.stacked table.data > tbody > tr',
    ),
  ).filter(shown);
  const namedCells = (row: HTMLTableRowElement): Element[] =>
    Array.from(row.cells).filter(
      (cell) =>
        cell.matches('td[data-label]:not(.actions)') &&
        shown(cell) &&
        getComputedStyle(cell, '::before').content !== 'none',
    );
  const names = nameBoxes(stackedRows.flatMap(namedCells));
  for (const row of stackedRows) {
    // A row's check box (a selection column, a cell of the box alone and no column's name) stands on the card's head before the
    // name (R-UI-174, Q-UI-2355): the shared `<quader-checkbox>` took a line of its own under the token's name in Tokens of the admin
    // area, at every width where the list stacked (2026-12-17).
    const head = row.querySelector(':scope > th[scope="row"]');
    if (head && shown(head)) {
      const first = head.getBoundingClientRect().top + parseFloat(getComputedStyle(head).paddingTop);
      const height = parseFloat(getComputedStyle(head).lineHeight);
      const line = first + (Number.isNaN(height) ? 16 : height);
      for (const cell of Array.from(row.cells)) {
        if (cell === head || cell.hasAttribute('data-label') || !shown(cell) || (cell.textContent ?? '').trim() !== '') continue;
        const boxes = cell.querySelectorAll('input[type="checkbox"]');
        if (boxes.length !== 1 || !shown(boxes[0]!)) continue;
        const box = boxes[0]!.getBoundingClientRect();
        if (middle(box) > line + LINE_TOLERANCE || box.right > head.getBoundingClientRect().left + LINE_TOLERANCE) {
          add(
            'stacked-place',
            cell,
            head.textContent ?? '',
            `the row's check box stands ${Math.round(box.top - first)} px below the top of the name's line and ${Math.round(box.left - head.getBoundingClientRect().left)} px from the name's start, not before it on the card's head`,
          );
        }
      }
    }
    const facts: {
      cell: Element;
      box: DOMRect;
      value: DOMRect | null;
      name: DOMRect;
      piece: number | null;
      room: number;
    }[] = [];
    for (const cell of namedCells(row)) {
      const parts = [lines(cell)[0]?.reduce((a, b) => (a.top <= b.top ? a : b)) ?? null];
      for (const unit of Array.from(cell.querySelectorAll(UNIT)))
        if (outermost(unit) && shown(unit) && !positioned(unit)) {
          // A badge of several lines starts with its first one: its box reaches below the name's line.
          const text = unit.matches('.badge') ? textRects(unit, true) : [];
          parts.push(lineCount(text) > 1 ? text.reduce((a, b) => (a.top <= b.top ? a : b)) : boxOf(unit));
        }
      const value = parts
        .filter((r): r is DOMRect => r !== null)
        .reduce<DOMRect | null>((a, b) => (a && a.top <= b.top ? a : b), null);
      const piece = firstPiece(cell);
      const measured = names.get(cell);
      if (!measured) continue;
      if (measured.broken) {
        const [head, tail] = measured.broken.split('|');
        add(
          'broken',
          cell,
          cell.getAttribute('data-label') ?? '',
          `the column's name "${head}${tail}" broken inside its word ("${head}" / "${tail}"), the column of names ${Math.round(measured.column.width)} px wide`,
        );
      }
      const name = measured.text;
      // The room beside the name: a cell of a block may grow to the block's width, so the row's width less the cell's padding and the
      // name's box (its column, in the shared table's blocks).
      const cs = getComputedStyle(cell);
      const rs = getComputedStyle(row);
      const rowWidth =
        row.getBoundingClientRect().width -
        parseFloat(rs.paddingLeft) -
        parseFloat(rs.paddingRight);
      const nameWidth =
        measured.column.right -
        (cell.getBoundingClientRect().left +
          parseFloat(cs.paddingLeft) +
          parseFloat(cs.borderLeftWidth));
      const room = rowWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight) - nameWidth;
      facts.push({ cell, box: cell.getBoundingClientRect(), value, name, piece, room });
      // Where the value starts: the left of its first piece in reading order.
      const start = firstLeft(cell);
      // ---- name-over: a column's name that runs into its value (R-UI-174) -----------------------------------------------------------
      // The name's text ends before its value starts when the two share a line: a name that cannot wrap (it inherited `nowrap` from a
      // number's cell) runs past its column and under the figure beside it ("From the upstream in the last hour" of a place's usage
      // at 390 px, 2026-11-26).
      if (
        start !== null &&
        value &&
        name.right > start + LINE_TOLERANCE &&
        Math.min(name.bottom, value.bottom) - Math.max(name.top, value.top) > 0
      ) {
        add(
          'name-over',
          cell,
          cell.getAttribute('data-label') ?? '',
          `the column's name "${cell.getAttribute('data-label') ?? ''}" runs ${Math.round(name.right - start)} px into its value, which starts at the end of the ${Math.round(measured.column.width)} px column of names`,
        );
      }
      if (start !== null) {
        const table = cell.closest('.quader-data-table');
        if (table) {
          // From the card's own start: the cards of a list stand side by side (Q-UI-2310), each its fields at the same place.
          const card = row.getBoundingClientRect().left;
          const place = {
            name: name.left - card,
            value: start - card,
            label: cell.getAttribute('data-label') ?? '',
          };
          const known = places.get(table);
          if (!known) places.set(table, place);
          else if (
            Math.abs(place.name - known.name) > LINE_TOLERANCE ||
            Math.abs(place.value - known.value) > LINE_TOLERANCE
          ) {
            add(
              'stacked-place',
              cell,
              cell.textContent ?? '',
              `"${place.label}" has its name at ${Math.round(place.name - known.name)} px and its value at ${Math.round(place.value - known.value)} px from where "${known.label}" of the same list has them`,
            );
          }
        }
      }
    }
    for (const f of facts) {
      // A value whose first piece (its first word, or its first box that does not break: a link of the house, a badge) is wider
      // than the room beside the name could not stand there: on a line of its own is its right place.
      // "Under the name" is the value's middle below the name's bottom, not its top against that bottom: the box of a line of text is
      // its font's content area, which outgrows a line of 1rem by a pixel or two and by a different amount in each engine (Firefox
      // measured the name 18 px high where Chromium measured 17, so a value on the next line started 2 px above the name's bottom).
      if (
        f.value &&
        (f.value.top + f.value.bottom) / 2 >= f.name.bottom &&
        (f.piece === null || f.piece <= f.room)
      ) {
        add(
          'label-apart',
          f.cell,
          f.cell.textContent ?? '',
          `the value starts ${Math.round(f.value.top - f.name.top)} px below the column's name, on a line of its own, though its first piece (${Math.round(f.piece ?? 0)} px) fits the ${Math.round(f.room)} px beside the name`,
        );
      }
      // The other way: the value's first line above its name, the name beside a later line. A link of two lines is a box of its own
      // whose baseline was its last line's, so "Through" stood beside a policy's second line (who may publish at 390 px, 2026-12-10).
      if (f.value && (f.value.top + f.value.bottom) / 2 < f.name.top) {
        add(
          'label-apart',
          f.cell,
          f.cell.textContent ?? '',
          `the column's name stands ${Math.round(f.name.top - f.value.top)} px below the value's first line, beside a later line of it`,
        );
      }
    }
    // The facts of one line of the block: their boxes share height, as the boxes of two lines do not.
    const byTop = [...facts].sort((a, b) => a.box.top - b.box.top);
    let line: typeof facts = [];
    let bottom = 0;
    const measureLine = (): void => {
      const [first, ...rest] = line;
      if (!first) return;
      for (const f of rest) {
        // A field beside another on one line of the block has its place by the widths of the values before it (Q-UI-1050).
        if (f.cell.closest('.quader-data-table')) {
          add(
            'stacked-place',
            f.cell,
            f.cell.textContent ?? '',
            `"${f.cell.getAttribute('data-label') ?? ''}" stands beside "${first.cell.getAttribute('data-label') ?? ''}" on one line of the block`,
          );
        }
        const off = middle(f.name) - middle(first.name);
        if (Math.abs(off) > LINE_TOLERANCE) {
          const firstName = first.cell.getAttribute('data-label') ?? '';
          add(
            'stacked-offset',
            f.cell,
            f.cell.textContent ?? '',
            `the column's name "${f.cell.getAttribute('data-label') ?? ''}" is ${Math.abs(off).toFixed(1)} px ${off > 0 ? 'below' : 'above'} "${firstName}" on its line of the block`,
          );
        }
      }
    };
    for (const f of byTop) {
      if (line.length > 0 && f.box.top >= bottom - LINE_TOLERANCE) {
        measureLine();
        line = [];
      }
      bottom = line.length === 0 ? f.box.bottom : Math.max(bottom, f.box.bottom);
      line.push(f);
    }
    measureLine();
  }
  nameStyle.remove();

  // ---- cell-overflow: a cell's text or icon reaching past its cell into the next (R-UI-173) --------------------------------------
  // A table lays its columns out by their least widths; content that claims a least width of 0 (a grid column of minmax(0, 1fr), a
  // flex item of min-inline-size 0) lets the table make its column narrower than its longest word, and the word runs under the
  // value of the next column (the System page's replicas at 1,280 px, 2026-11-23). A table that stands as blocks and content
  // that a box inside the cell clips or scrolls are left out: what is cut is the check clipped's.
  for (const cell of Array.from(
    document.querySelectorAll<HTMLElement>(
      'main table td, main table th, [role="dialog"] table td, [role="dialog"] table th',
    ),
  )) {
    if (cell.closest('.quader-data-table.stacked') || !shown(cell)) continue;
    const edge = cell.getBoundingClientRect().right + 1;
    const clips = (el: Element | null): boolean => {
      for (let e = el; e && e !== cell; e = e.parentElement) {
        if (
          getComputedStyle(e).overflowX !== 'visible' ||
          getComputedStyle(e).position === 'absolute' ||
          getComputedStyle(e).position === 'fixed'
        )
          return true;
      }
      return false;
    };
    const walker = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT);
    let worst: { el: Element; past: number; text: string } | null = null;
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const text = n.textContent ?? '';
      const el = n.parentElement;
      if (!text.trim() || !el || !shown(el) || clips(el)) continue;
      const range = document.createRange();
      range.selectNodeContents(n);
      const past = Math.max(...Array.from(range.getClientRects()).map((r) => r.right)) - edge;
      if (past > 0 && (!worst || past > worst.past))
        worst = { el: inIcon(el) ? el.closest(ICON)! : el, past, text };
    }
    if (worst)
      add(
        'cell-overflow',
        worst.el,
        worst.text,
        `${Math.round(worst.past + 1)} px past the right edge of its cell`,
      );
  }

  // ---- card-overflow: a card or a panel whose text or control reaches past its frame (R-UI-174, Q-UI-2375, Q-UI-2594) --------------
  // A card stands in the page with room, so `sideways` does not see what runs past the card's frame, and `cell-overflow` leaves a stacked
  // list out: a signing key's time stood past its card at 390 px in German (Q-UI-2370), and so did "Löschen" on a Bastion's card. A frame
  // is a card of a stacked list, or any box with a border seen on both sides (a card, a panel, a table's frame, a fieldset) that is no
  // control and no table's cell. Every line of a text, every unit and every framed box it holds stands inside its padding box, within
  // 1 px, on both sides. What a box inside the frame scrolls or clips is left out (the checks `clipped` and `cut`), and so are a frame that
  // scrolls or cuts its own content (a code block, a read-only address) and a box placed over the page; a row of one cell across the list
  // (an opened row's expansion) has no frame. The element that reaches furthest is named, once per frame, and once for frames in frames.
  const seen = (color: string): boolean => color !== 'transparent' && !/^rgba\(.*, 0\)$/.test(color);
  const bordered = (el: Element, s: CSSStyleDeclaration): boolean =>
    parseFloat(s.borderLeftWidth) > 0 && parseFloat(s.borderRightWidth) > 0 && seen(s.borderLeftColor) && seen(s.borderRightColor) && shown(el);
  const cards = new Set<Element>(document.querySelectorAll('.quader-data-table.stacked table.data > tbody > tr'));
  const framedBoxes = Array.from(document.querySelectorAll<HTMLElement>('main *, .cdk-overlay-pane *')).filter((el) => {
    if (cards.has(el)) return bordered(el, getComputedStyle(el));
    if (el.closest(`svg, ${UNIT}`)) return false;
    const s = getComputedStyle(el);
    return !/^(inline|contents|table-.*)$/.test(s.display) && bordered(el, s);
  });
  const overflowing = new Set<Element>();
  for (const card of framedBoxes) {
    const cs = getComputedStyle(card);
    if (/auto|scroll/.test(cs.overflowX) || cs.textOverflow === 'ellipsis' || card.matches('input, textarea, select')) continue;
    const box = card.getBoundingClientRect();
    const frame = {
      left: box.left + parseFloat(cs.borderLeftWidth),
      right: box.right - parseFloat(cs.borderRightWidth),
    };
    /** Whether a box from `el` up to the card scrolls or clips what `el` holds, or is placed over the page. */
    const held = (el: Element | null): boolean => {
      for (let e = el; e && e !== card; e = e.parentElement) {
        const s = getComputedStyle(e);
        if (s.overflowX !== 'visible' || s.clipPath.startsWith('inset(') || positioned(e)) return true;
      }
      return false;
    };
    let worst: { el: Element; past: number; side: string; text: string } | null = null;
    const measure = (el: Element, r: { left: number; right: number }, text: string): void => {
      for (const [side, past] of [
        ['left', frame.left - r.left],
        ['right', r.right - frame.right],
      ] as const)
        if (past > 1 && (!worst || past > worst.past)) worst = { el, past, side, text };
    };
    const walker = document.createTreeWalker(card, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const el = n.parentElement;
      if (!/\S/.test(n.nodeValue ?? '') || !el || inIcon(el) || !shown(el) || held(el)) continue;
      range.selectNodeContents(n);
      for (const r of Array.from(range.getClientRects())) if (r.width > 0.5) measure(el, r, n.nodeValue ?? '');
    }
    for (const unit of Array.from(card.querySelectorAll(UNIT))) {
      if (!outermost(unit) || !shown(unit) || positioned(unit) || held(unit.parentElement)) continue;
      measure(unit, boxOf(unit), textOf(unit));
    }
    for (const inner of framedBoxes)
      if (inner !== card && card.contains(inner) && !positioned(inner) && !held(inner.parentElement)) measure(inner, inner.getBoundingClientRect(), textOf(inner));
    const found = worst as { el: Element; past: number; side: string; text: string } | null;
    if (!found || overflowing.has(found.el)) continue;
    overflowing.add(found.el);
    add('card-overflow', found.el, found.text, `${Math.round(found.past)} px past the ${found.side} edge of its card's frame`);
  }

  // ---- clipped: a text cut although there is room beside it (R-UI-173) ----------------------------------------------------
  // An element cut with an ellipsis, or a read-only field's value cut (an address, a command), where the box that holds it has the
  // room the whole text needs to the element's right, up to the next element on its line (a copy button); a field with its joined
  // button is measured as one. A field the user types
  // into is as wide as its expected input (R-UI-085) and scrolls a longer value.
  const room = (el: Element): number => {
    const box = el.parentElement?.closest('td, th, li, p, div, dd, label, section, form');
    if (!box) return 0;
    const s = getComputedStyle(box);
    let right =
      box.getBoundingClientRect().right -
      parseFloat(s.paddingRight) -
      parseFloat(s.borderRightWidth);
    // A control after it on its line (a copy button beside a cut digest) holds its room: the room ends where it starts, and the gap
    // of the flex or grid row they share is spacing, not room (a squeezed filter chip's text cut by the 4 px of the gap before its
    // remove button, chain 18's run on Linux, 2026-12-14).
    // A control after a box the text ends (a squeezed filter chip's value, the end of its text, beside the button that removes the
    // chip, Q-UI-2412) holds its room the same way.
    const own = el.getBoundingClientRect();
    let held = false;
    for (let at: Element | null = el; at && at !== box && !held; at = at.parentElement) {
      const row = at.parentElement ? getComputedStyle(at.parentElement) : null;
      const gap = row && /flex|grid/.test(row.display) ? parseFloat(row.columnGap) || 0 : 0;
      for (let next = at.nextElementSibling; next && !held; next = next.nextElementSibling) {
        // A host of `display: contents` (the deprecation mark beside a suggestion's name) has no box: its first child's is on the line.
        const boxed = getComputedStyle(next).display === 'contents' ? next.firstElementChild : next;
        if (!boxed) continue;
        const r = boxed.getBoundingClientRect();
        if (r.width > 0 && r.top < own.bottom && r.bottom > own.top && r.left >= own.right - 1) {
          right = Math.min(right, r.left - gap);
          held = true;
        }
      }
    }
    // The padding and border of a box the text fills to its end (a badge whose name is cut at the cell's edge) are that box's, not room
    // beside the text: the room starts where the outermost such box ends.
    let end = own.right;
    for (let up = el.parentElement; up && up !== box; up = up.parentElement) {
      const r = up.getBoundingClientRect();
      if (r.width === 0) continue;
      const u = getComputedStyle(up);
      if (Math.abs(r.right - parseFloat(u.paddingRight) - parseFloat(u.borderRightWidth) - end) > 1) break;
      end = r.right;
    }
    return right - end;
  };
  // The whole page: the content and its dialogs, and the shell around them, the top bar, the sidebar with the project switcher above
  // its navigation, the breadcrumbs, a banner, the menus and the notices. Measured in `main` and the dialogs only, the checks passed a
  // project's long name cut in the switcher with its whole text nowhere (Q-UI-2416).
  for (const el of Array.from(document.querySelectorAll<HTMLElement>('body *'))) {
    const isField =
      el instanceof HTMLInputElement &&
      el.readOnly &&
      /^(text|url|search|email|)$/.test(el.type) &&
      el.value !== '';
    // An inline box has no ellipsis of its own (`text-overflow` applies to a block container), though Firefox gives it a scroll width.
    if (!isField) {
      const s = getComputedStyle(el);
      if (s.textOverflow !== 'ellipsis' || s.display === 'inline') continue;
    }
    const cut = el.scrollWidth - el.clientWidth;
    if (cut <= 1 || !shown(el)) continue;
    const free = room(el.closest('quader-address-field') ?? el);
    if (free >= cut)
      add(
        'clipped',
        el,
        isField ? (el as HTMLInputElement).value : (el.textContent ?? ''),
        `${cut} px of it cut, ${Math.round(free)} px free beside it`,
      );
    if (!isField) labelCut(el, cut);
  }

  // ---- label-cut: a control's words cut by an ellipsis (R-UI-171, Q-UI-2412, Q-UI-2416) ---------------------------------------------
  // A chip and a button keep their words on one line (R-UI-171), and `clipped` passes an ellipsis wherever its box has no room beside
  // it. A control's words are cut only where the ellipsis is the design: a name or a value longer than the control has room for (a
  // principal's chip, a version in its switch, a filter's value in a chip squeezed alone on its line, Q-UI-2134), whose whole text the
  // control offers as a title or a tooltip. Found: a cut whose whole text no title and no tooltip of the control offers, and a cut that
  // reaches a filter chip's name (`.chip-label`), which stands whole beside its cut value: the audit log's chip "Outcome: maybe" stood
  // as "Outco…" at 1,440 px, its whole text in the tooltip and no room beside it (Q-UI-2412). A link and an option are controls too:
  // the project switcher's panel and the search's suggestions cut a long name or key with its whole text nowhere (Q-UI-2416); an entry
  // of the sidebar keeps a recent repository's key whole in its title (Q-UI-661).
  function labelCut(el: HTMLElement, cut: number): void {
    const control = el.closest(
      'button, a[href], [role="button"], [role="link"], [role="tab"], [role="option"], [role="menuitem"], .chip, .search-chip',
    );
    if (!control) return;
    const words = visibleText(el);
    if (!words) return;
    // The whole text a sighted reader reaches: a title, or the tooltip's description (`quaderTooltip` links it with
    // `aria-describedby`), of the cut element or of a box up to the control.
    let offered = false;
    for (let e: Element | null = el; e && !offered; e = e === control ? null : e.parentElement) {
      const described = (e.getAttribute('aria-describedby') ?? '')
        .split(/\s+/)
        .map((id) => (id ? (document.getElementById(id)?.textContent ?? '') : ''))
        .join(' ');
      offered = [e.getAttribute('title') ?? '', described].some((t) => t.replace(/\s+/g, ' ').includes(words));
    }
    const kind = control.matches('.chip, .search-chip')
      ? 'a chip'
      : control.matches('[role="option"], [role="menuitem"]')
        ? 'an option'
        : control.matches('a.nav-link')
          ? 'an entry of the sidebar'
          : control.matches('button, .btn, [role="button"], [role="tab"]')
            ? 'a button'
            : 'a link';
    if (!offered) {
      add('label-cut', el, words, `the words of ${kind} cut by an ellipsis (${cut} px of them), its whole text in no title and no tooltip`);
      return;
    }
    // A filter chip's name cut by an ellipsis of its own, or reaching into the place of the ellipsis that cuts the chip's text, which
    // takes the place of the last letters before the line's end.
    if (el.matches('.chip-label')) {
      add('label-cut', el, words, `a filter chip's name cut by an ellipsis (${cut} px of it); its value is what a squeezed chip cuts`);
      return;
    }
    const name = el.querySelector('.chip-label');
    if (!name) return;
    const s = getComputedStyle(el);
    const end = el.getBoundingClientRect().right - parseFloat(s.borderRightWidth) - parseFloat(s.paddingRight);
    const r = document.createRange();
    r.selectNodeContents(name);
    const reach = Math.max(...Array.from(r.getClientRects()).map((b) => b.right), -Infinity);
    measureCanvas.font = `${s.fontStyle} ${s.fontWeight} ${s.fontSize} ${s.fontFamily}`;
    const ellipsis = measureCanvas.measureText('\u2026').width;
    if (reach > end - ellipsis + 0.5)
      add(
        'label-cut',
        el,
        words,
        `a filter chip's name cut by an ellipsis: it reaches ${Math.round(reach - (end - ellipsis))} px into the ellipsis's place; its value is what a squeezed chip cuts`,
      );
  }

  // ---- joined: a button joined to a field is as high as the field (R-UI-175) ---------------------------------------------------
  // A field with its copy button is one box: the button's edges are the input's. The line rule gave the joined button of a
  // command in an opened row its margins, and the row's stretch made it 48 px beside an input of 32 (2026-11-19).
  for (const host of Array.from(document.querySelectorAll('quader-address-field'))) {
    const field = host.querySelector('input');
    const button = host.querySelector('button');
    if (!field || !button || !shown(field) || !shown(button)) continue;
    const f = field.getBoundingClientRect();
    const b = button.getBoundingClientRect();
    if (Math.abs(f.top - b.top) > 1 || Math.abs(f.bottom - b.bottom) > 1) {
      add(
        'joined',
        host,
        field.value,
        `the joined button is ${Math.round(b.height)} px high (y ${Math.round(b.top)} to ${Math.round(b.bottom)}), its field ${Math.round(f.height)} px (y ${Math.round(f.top)} to ${Math.round(f.bottom)})`,
      );
    }
  }

  // ---- empty-cell: a list's cell without a value that shows nothing (R-UI-146, Q-UI-561) ------------------------------------
  // A cell without a value is the en dash (`<quader-no-value>`), heard as "None": an empty cell reads as not loaded. A cell of a column
  // whose header is for assistive technology only (an action, a check box, a download) may stay empty, as a row without that action
  // has nothing there; so may a cell across the row (an opened row's region). The projects' **Your role** was empty for an
  // administrator who is no member (2026-11-23).
  for (const table of Array.from(document.querySelectorAll<HTMLTableElement>('table.data'))) {
    if (!shown(table) || table.closest('.readme')) continue;
    const heads = Array.from(table.tHead?.rows[0]?.cells ?? []);
    for (const row of Array.from(table.tBodies).flatMap((b) => Array.from(b.rows))) {
      if (row.closest('table') !== table) continue;
      Array.from(row.cells).forEach((cell, i) => {
        if (cell.tagName !== 'TD' || cell.colSpan > 1 || cell.matches('.actions')) return;
        const head = heads[i];
        if (
          !head ||
          head.querySelector(
            ':scope > .th-inner > .visually-hidden, :scope > .th-inner > .th-sort > .visually-hidden',
          )
        )
          return;
        if (
          (cell.textContent ?? '').trim() !== '' ||
          cell.querySelector('*:not(:empty), input, img, svg')
        )
          return;
        add(
          'empty-cell',
          cell,
          head.textContent ?? '',
          `the cell of "${(head.textContent ?? '').trim()}" shows nothing; a cell without a value is the dash`,
        );
      });
    }
  }

  /** The content box's left and width of a cell. */
  const contentBox = (cell: Element): { left: number; width: number } => {
    const r = cell.getBoundingClientRect();
    const cs = getComputedStyle(cell);
    const left = r.left + parseFloat(cs.borderLeftWidth) + parseFloat(cs.paddingLeft);
    return {
      left,
      width: r.right - parseFloat(cs.borderRightWidth) - parseFloat(cs.paddingRight) - left,
    };
  };

  /** The visible text of a cell, without an icon's glyph name, a `.secondary` line and text for assistive technology only. */
  const primaryText = (cell: Element): string => {
    let text = '';
    const walker = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const parent = n.parentElement;
      if (!parent || inIcon(parent) || !shown(parent) || parent.closest('.secondary')) continue;
      text += n.nodeValue ?? '';
    }
    return text.replace(/\s+/g, ' ').trim();
  };
  // ---- column-side: a column's cells stand on the side of its header (R-UI-172, Q-UI-2155) --------------------------------------
  // A column whose header stands at its end (a figure's, `th.num`, or a column at the row's end, `th.end`) has its values at the end
  // under it, and a column whose header stands at its start has its values at the start: a trash can's sizes stood at the start under
  // "Size" at the end, the cells carrying a class no stylesheet knew (SW-35, SW-40). The header's side is its `text-align`, the side
  // its column declares; a cell's side is where its content stands in its content box (its text, its units, the boxes that hold
  // neither, a box drawn without words and a box of the line that keeps its width: a usage meter's bar at 0 % before its figure at
  // the end, a switch whose word "On" leaves the room of "Off"), measured, so that a cell laid out by a flex row is judged as it is
  // seen. A cell whose content touches both sides (the column's widest value) or neither
  // (centred) shows no side and is not counted; nor is a column whose header shows no word (an action's, a check box's) or is
  // centred. Read before `cramped` changes the page's style, from the layout the walks above read.
  const sideOf = (el: Element): 'start' | 'end' | null => {
    const s = getComputedStyle(el);
    const rtl = s.direction === 'rtl';
    switch (s.textAlign) {
      case 'start':
        return 'start';
      case 'end':
        return 'end';
      case 'left':
        return rtl ? 'end' : 'start';
      case 'right':
        return rtl ? 'start' : 'end';
      default:
        return null;
    }
  };
  // A box that stands as content whatever it holds: one drawn without words (a meter's bar, its fill at 0 % empty), and a box of
  // the line that keeps its own width (a switch, as wide as its track whatever its state).
  const boxed = (el: Element): boolean => {
    const s = getComputedStyle(el);
    return (
      /^inline-(block|flex|grid)$/.test(s.display) ||
      (el.children.length > 0 && !/\S/.test(el.textContent ?? '') &&
        (s.backgroundImage !== 'none' || !/^(transparent|rgba\(0, 0, 0, 0\))$/.test(s.backgroundColor)))
    );
  };
  const nameOfTable = (table: HTMLTableElement): string => {
    const caption = (table.caption?.textContent ?? '').replace(/\s+/g, ' ').trim();
    if (caption) return caption;
    const label = table.getAttribute('aria-label') ?? '';
    if (label) return label;
    const id = table.closest('[data-testid]')?.getAttribute('data-testid');
    return id ?? pathOf(table);
  };
  for (const table of Array.from(
    document.querySelectorAll<HTMLTableElement>('main table, [role="dialog"] table'),
  )) {
    if (
      !shown(table) ||
      table.closest('.readme, .quader-data-table.stacked') ||
      getComputedStyle(table).display !== 'table'
    )
      continue;
    const heads = Array.from(table.tHead?.rows[0]?.cells ?? []);
    if (heads.length === 0 || heads.some((h) => h.colSpan !== 1)) continue;
    const sides = heads.map((head) =>
      shown(head) && textRects(head, true).length > 0 ? sideOf(head) : null,
    );
    if (sides.every((s) => s === null)) continue;
    const against = new Map<number, { first: Element; count: number; of: number }>();
    for (const body of Array.from(table.tBodies)) {
      for (const row of Array.from(body.rows)) {
        if (row.closest('table') !== table || !shown(row) || row.cells.length !== heads.length)
          continue;
        if (Array.from(row.cells).some((c) => c.colSpan !== 1)) continue;
        Array.from(row.cells).forEach((cell, i) => {
          const side = sides[i];
          if (!side || !shown(cell)) return;
          const box = contentBox(cell);
          let left = Infinity;
          let right = -Infinity;
          for (const r of textRects(cell)) {
            left = Math.min(left, r.left);
            right = Math.max(right, r.right);
          }
          for (const el of Array.from(cell.querySelectorAll('*'))) {
            const leaf = el.children.length === 0 && !/\S/.test(el.textContent ?? '');
            if (!el.matches(UNIT) && !leaf && !boxed(el)) continue;
            if (!shown(el) || positioned(el)) continue;
            const r = el.getBoundingClientRect();
            left = Math.min(left, r.left);
            right = Math.max(right, r.right);
          }
          if (left > right) return;
          const atStart = left - box.left <= 1;
          const atEnd = box.left + box.width - right <= 1;
          if (atStart === atEnd) return;
          const known = against.get(i) ?? { first: cell, count: 0, of: 0 };
          known.of++;
          if ((side === 'end') !== atEnd) {
            if (known.count === 0) known.first = cell;
            known.count++;
          }
          against.set(i, known);
        });
      }
    }
    for (const [i, a] of against) {
      if (a.count === 0) continue;
      const side = sides[i]!;
      const head = primaryText(heads[i]!);
      add(
        'column-side',
        a.first,
        head,
        `the column "${head}" of the table "${nameOfTable(table)}" has its header at the ${side} and ${a.count} of its ${a.of} values at the ${side === 'end' ? 'start' : 'end'}`,
      );
    }
  }

  // ---- cramped: a short text wrapped beside a column that has room to spare (R-UI-173, Q-UI-1060) -------------------------
  // In a table that stands as a table, a short text (a summary, a count with its unit: at most CRAMPED_CHARS characters of its first
  // line's text, a `.secondary` line left out) in two or more lines, while the other columns together have the room its one line needs
  // and use none of it: a column is as wide as its widest content in every row, its head included, only where something set its width
  // (a fixed column), and the rest of its width is room that no row uses. W-5 saw "3 findings ·" / "0 fixable" in a column of the
  // versions at 1,024 px beside such a column (2026-11-20). A column that has a wrapped text of its own has no room to give. Measured as
  // `stacked-fits` measures: the cell is set on one line for the measurement (`white-space: nowrap`), and set back in the same task; a
  // cell whose lines stay under it has them by its layout (a mark in a block under a name, a line break), not by a wrap.
  const CRAMPED_CHARS = 40;
  const CRAMPED = 'data-quader-layout-cramped';
  const crampedStyle = measureStyle();
  crampedStyle.textContent = `[${CRAMPED}], [${CRAMPED}] * { white-space: nowrap !important; }`;
  /**
   * How far a cell's content reaches from its content box's left: its text, its units (a badge with its padding, an icon, a control)
   * and the boxes that hold neither an element nor text (a meter's bar, a picture). A block that holds only text is as wide as the cell
   * whatever its text, so its text is measured, not its box.
   */
  const reach = (cell: Element, left: number): number => {
    let right = left;
    for (const r of textRects(cell)) right = Math.max(right, r.right);
    for (const el of Array.from(cell.querySelectorAll('*'))) {
      if (!el.matches(UNIT) && (el.children.length > 0 || /\S/.test(el.textContent ?? '')))
        continue;
      if (!shown(el) || positioned(el)) continue;
      right = Math.max(right, el.getBoundingClientRect().right);
    }
    return right - left;
  };
  for (const table of Array.from(
    document.querySelectorAll<HTMLTableElement>('main table, [role="dialog"] table'),
  )) {
    if (!shown(table) || table.closest('.readme') || getComputedStyle(table).display !== 'table')
      continue;
    const rowsOf = (t: HTMLTableElement): HTMLTableRowElement[] =>
      Array.from(t.rows).filter(
        (row) =>
          row.closest('table') === t &&
          shown(row) &&
          Array.from(row.cells).every((c) => c.colSpan === 1),
      );
    // A table of a group shares its column widths with the group's other tables of the same columns, and its leading columns with those
    // whose headers read the same there (R-UI-277): room a shared column of this table leaves is used by a row of another, and is no
    // room to give. A mate's cells count in the columns it shares.
    const host = table.closest('.quader-data-table[data-table-group]');
    const labelsOf = (t: HTMLTableElement): string[] => {
      const cells = t.tHead?.rows[0]?.cells;
      return cells ? Array.from(cells).map(primaryText) : [];
    };
    const own = labelsOf(table);
    const shares = (t: HTMLTableElement): number => {
      const labels = labelsOf(t);
      if (labels.length === own.length && labels.every((l, i) => l === own[i])) return own.length;
      let n = 0;
      while (n < own.length && labels[n] === own[n]) n++;
      return n >= 2 ? n : 0;
    };
    const mates = host
      ? Array.from(
          document.querySelectorAll<HTMLTableElement>(
            `.quader-data-table[data-table-group="${CSS.escape(host.getAttribute('data-table-group') ?? '')}"] table.data`,
          ),
        )
          .filter((t) => t !== table && shown(t) && getComputedStyle(t).display === 'table')
          .map((t) => ({ t, upto: shares(t) }))
          .filter((m) => m.upto > 0)
      : [];
    const rows = [
      ...rowsOf(table).map((row) => ({ row, upto: Infinity })),
      ...mates.flatMap((m) => rowsOf(m.t).map((row) => ({ row, upto: m.upto }))),
    ];
    const columns = new Map<
      number,
      { width: number; used: number; wraps: boolean; long: boolean; name: string }
    >();
    const candidates: { cell: Element; column: number; text: string }[] = [];
    for (const { row, upto } of rows) {
      Array.from(row.cells).forEach((cell, i) => {
        if (i >= upto || !shown(cell)) return;
        const box = contentBox(cell);
        const col = columns.get(i) ?? {
          width: box.width,
          used: 0,
          wraps: false,
          long: false,
          name: '',
        };
        col.width = Math.max(col.width, box.width);
        col.used = Math.max(col.used, reach(cell, box.left));
        // A column of relative times keeps the width of the widest one of the language (Q-UI-1069): what its rows' ages leave of it is
        // held for the ages of another day, not room to give.
        if (cell.matches('th.time-column'))
          col.used = Math.max(col.used, parseFloat(getComputedStyle(cell).minInlineSize) || 0);
        if (row.parentElement?.tagName === 'THEAD') col.name ||= primaryText(cell);
        const lines = lineCount(textRects(cell, true));
        if (lines > 1) {
          col.wraps = true;
          const short = primaryText(cell);
          // A column of long values that wrap (an owner's path, a description) is as wide as the list gives it, and a short value of it
          // wraps at that width as the long ones do: nothing of it is cramped.
          if (short.length > CRAMPED_CHARS) col.long = true;
          else if (row.parentElement?.tagName === 'TBODY' && short.length > 0 && row.closest('table') === table)
            candidates.push({ cell, column: i, text: short });
        }
        columns.set(i, col);
      });
    }
    if (candidates.length === 0) continue;
    // The room the other columns have and use in no row, in a column without a wrapped text of its own. Where the table shares only its
    // leading columns with tables of other columns, the line after them is the group's: room on one side of it is not room for the other.
    const lead = Math.min(own.length, ...mates.map((m) => m.upto));
    const givers = (except: number): { name: string; px: number }[] =>
      [...columns]
        .filter(([i, c]) => i !== except && (i < lead) === (except < lead) &&!c.wraps && c.width - c.used >= 1)
        .map(([i, c]) => ({ name: c.name || `column ${i + 1}`, px: c.width - c.used }));
    // One cell per column: the one that needs the most room for its one line.
    const measured = new Map<number, { cell: Element; text: string; need: number }>();
    document.head.append(crampedStyle);
    for (const c of candidates) {
      const before = contentBox(c.cell).width;
      c.cell.setAttribute(CRAMPED, '');
      const box = contentBox(c.cell);
      // Lines that stay under `nowrap` are laid out so (a block under the text, a line break): nothing wrapped, nothing to give.
      const need = lineCount(textRects(c.cell, true)) > 1 ? 0 : reach(c.cell, box.left) - before;
      c.cell.removeAttribute(CRAMPED);
      const known = measured.get(c.column);
      if (need > 0 && !columns.get(c.column)?.long && (!known || need > known.need))
        measured.set(c.column, { cell: c.cell, text: c.text, need });
    }
    crampedStyle.remove();
    for (const [column, m] of measured) {
      const from = givers(column);
      const room = from.reduce((sum, g) => sum + g.px, 0);
      if (room >= m.need) {
        const where = from.map((g) => `"${g.name}" ${Math.round(g.px)}`).join(', ');
        add(
          'cramped',
          m.cell,
          m.text,
          `a short text in ${lineCount(textRects(m.cell, true))} lines needs ${Math.round(m.need)} px more for one line, and the other columns have ${Math.round(room)} px that no row uses (${where})`,
        );
      }
    }
  }

  // ---- tab-scrollbar: a tab strip that shows a scrollbar (R-UI-173, Q-UI-1074) ---------------------------------------------
  // A strip wider than its place scrolls without one, with a fade at the edge; a scrollbar stood under the last tab of a version's
  // strip at 390 px in German. Measured as the room a scrollbar takes below the strip's content, so an overlay scrollbar, which
  // takes none, is not one.
  for (const strip of Array.from(
    document.querySelectorAll<HTMLElement>('.tab-nav, [role="tablist"]'),
  )) {
    if (!shown(strip)) continue;
    const style = getComputedStyle(strip);
    const bar =
      strip.offsetHeight -
      strip.clientHeight -
      parseFloat(style.borderTopWidth) -
      parseFloat(style.borderBottomWidth);
    if (bar >= 1)
      add(
        'tab-scrollbar',
        strip,
        strip.getAttribute('aria-label') ?? '',
        `a scrollbar of ${Math.round(bar)} px under the tabs`,
      );
  }

  // ---- heading-broken: a heading broken inside a word (R-UI-171, Q-UI-1091) ------------------------------------------------
  // "Authentifizierungseinstellung" / "en", the German heading of the authentication settings at 390 px. A heading wraps between its
  // words, after a hyphen, and at a soft hyphen, where the browser draws the hyphen (a German compound longer than a line carries
  // them, web/src/locale/GLOSSARY.md); never between two letters or digits. A name (`translate="no"`) or `code` longer than 16
  // characters is a token that breaks where it must, as in a list's cell (Q-UI-425).
  for (const heading of Array.from(
    document.querySelectorAll('h1, h2, h3, h4, h5, h6, [role="heading"]'),
  )) {
    if (!shown(heading) || lineCount(textRects(heading)) < 2) continue;
    const walker = document.createTreeWalker(heading, NodeFilter.SHOW_TEXT);
    const range = document.createRange();
    let broken: string | null = null;
    for (let n = walker.nextNode(); n && !broken; n = walker.nextNode()) {
      const text = n.nodeValue ?? '';
      const parent = n.parentElement;
      if (!/\S/.test(text) || !parent || inIcon(parent) || !shown(parent)) continue;
      const token = parent.closest('code, [translate="no"]') !== null;
      let top: number | null = null;
      for (let i = 0; i < text.length && !broken; i++) {
        range.setStart(n, i);
        range.setEnd(n, i + 1);
        // The last box: Chromium gives the first letter after a soft hyphen a second box, the hyphen's at the end of the line above.
        const rects = range.getClientRects();
        const r = rects[rects.length - 1];
        if (!r) continue;
        if (
          top !== null &&
          r.top > top + 2 &&
          /[\p{L}\p{N}]/u.test(text[i - 1] ?? '') &&
          /[\p{L}\p{N}]/u.test(text[i] ?? '')
        ) {
          const before = /\S*$/u.exec(text.slice(0, i))?.[0] ?? '';
          const after = /^\S*/u.exec(text.slice(i))?.[0] ?? '';
          if (!token || before.length + after.length <= 16) broken = `${before}|${after}`;
        }
        top = r.top;
      }
    }
    if (broken) {
      const [head, tail] = broken.split('|');
      add(
        'heading-broken',
        heading,
        textOf(heading),
        `the word "${head}${tail}" broken inside itself ("${head}" / "${tail}"), the heading ${Math.round(heading.getBoundingClientRect().width)} px wide`,
      );
    }
  }

  // One walk over every element's style for the checks below: what stands over the page (a box placed `fixed`, a list in the top
  // layer), what cuts its content (an `overflow-x` of `hidden` or `clip`, a `clip-path: inset(…)`), and the regions of an overlay that
  // scroll sideways.
  let topLayer = true;
  try {
    document.querySelector(':popover-open');
  } catch {
    // An engine without popovers has no top layer to measure.
    topLayer = false;
  }
  const OVERLAY = `.cdk-overlay-pane, [role="dialog"]${topLayer ? ', :popover-open' : ''}`;
  // A document's table, which keeps its columns and may scroll: the documentation site's (`div.table-wrap`), a README's or a guide's
  // (`.readme`, its wrapper `div.readme-table`).
  const DOCUMENT_TABLE = '.table-wrap, .readme-table, .readme';
  const fixedBoxes: Element[] = [];
  const clippers: Element[] = [];
  const winWidth = document.documentElement.clientWidth;
  const winHeight = document.documentElement.clientHeight;
  for (const el of Array.from(document.body.querySelectorAll('*'))) {
    const s = getComputedStyle(el);
    if (s.display === 'none') continue;
    if (s.position === 'fixed') fixedBoxes.push(el);
    const ox = s.overflowX;
    if (ox === 'hidden' || ox === 'clip' || s.clipPath.startsWith('inset(')) clippers.push(el);
    // ---- sideways in an overlay: a region of a dialog, a drawer or a menu that scrolls sideways (R-UI-173) -------------------
    // From 1,024 px, as a region of the page: a table wider than its dialog scrolled in the dialog's body (the states of 2026-11-25).
    // Named as `sideways` names a region of the page (its tag, its classes, its label), so a code block is allowed by the same entry.
    if (
      winWidth >= 1024 &&
      (ox === 'auto' || ox === 'scroll') &&
      el.clientWidth > 0 &&
      el.scrollWidth - el.clientWidth > 1 &&
      el.closest(OVERLAY)
    ) {
      const label = el.getAttribute('aria-label') ?? el.getAttribute('aria-labelledby') ?? '';
      const what = `${el.tagName.toLowerCase()}.${Array.from(el.classList).join('.')}${label ? ` [${label}]` : ''}`;
      found.set(`sideways ${what}`, {
        check: 'sideways',
        what,
        text: '',
        detail: `the region scrolls ${el.scrollWidth - el.clientWidth} px sideways in an overlay`,
        count: 1,
      });
    }
    // ---- sideways below 1,024 px: a data table that scrolls in its region (R-UI-174, Q-UI-2191) --------------------------------
    // There a tab strip, a code block and a document's table may scroll, but a data table stacks where its columns do not fit. A table
    // wider than the region's content box that no document holds (DOCUMENT_TABLE) is named, in the page and in an overlay alike.
    if (winWidth < 1024 && (ox === 'auto' || ox === 'scroll') && el.clientWidth > 0 && el.scrollWidth - el.clientWidth > 1) {
      const room = el.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight);
      const tables = [...(el instanceof HTMLTableElement ? [el] : []), ...Array.from(el.querySelectorAll('table'))];
      const wide = tables.find((t) => !t.closest(DOCUMENT_TABLE) && t.getBoundingClientRect().width > room + 1);
      if (wide) {
        const label = el.getAttribute('aria-label') ?? el.getAttribute('aria-labelledby') ?? '';
        const what = `${el.tagName.toLowerCase()}.${Array.from(el.classList).join('.')}${label ? ` [${label}]` : ''}`;
        found.set(`sideways ${what}`, {
          check: 'sideways',
          what,
          text: wide.querySelector('caption')?.textContent?.trim() ?? '',
          detail: `the data table scrolls ${el.scrollWidth - el.clientWidth} px sideways at ${winWidth} px: it stacks where its columns do not fit`,
          count: 1,
        });
      }
    }
  }
  /** Whether an element holds something to see: a text or a unit. */
  const holds = (el: Element): boolean =>
    /\S/.test(el.textContent ?? '') || el.matches(UNIT) || el.querySelector(UNIT) !== null;
  /**
   * The box an element shows its content in, horizontally: its padding box where it clips its overflow, and the inset of its
   * `clip-path` from its border box (`inset(t r b l)` in px or %, without its rounding).
   */
  function clipBox(el: Element): { left: number; right: number; top: number; bottom: number } {
    const r = el.getBoundingClientRect();
    const s = getComputedStyle(el);
    let left = r.left;
    let right = r.right;
    let top = r.top;
    let bottom = r.bottom;
    if (s.overflowX === 'hidden' || s.overflowX === 'clip') {
      left = r.left + parseFloat(s.borderLeftWidth);
      right = r.right - parseFloat(s.borderRightWidth);
    }
    const inset = /^inset\(([^)]*)\)/.exec(s.clipPath);
    if (inset) {
      const parts = inset[1]!
        .split(/\s+round\s+/)[0]!
        .trim()
        .split(/\s+/);
      const [t, rr = t, b = t, l = rr] = parts;
      const len = (v: string | undefined, of: number): number =>
        !v ? 0 : v.endsWith('%') ? (parseFloat(v) / 100) * of : parseFloat(v) || 0;
      left = Math.max(left, r.left + len(l, r.width));
      right = Math.min(right, r.right - len(rr, r.width));
      top = Math.max(top, r.top + len(t, r.height));
      bottom = Math.min(bottom, r.bottom - len(b, r.height));
    }
    return { left, right, top, bottom };
  }
  const clipsOrScrolls = (s: CSSStyleDeclaration): boolean =>
    s.overflowX !== 'visible' || s.overflowY !== 'visible' || s.clipPath.startsWith('inset(');

  // ---- overlay-out: an overlay outside the window, or its content outside the overlay (R-UI-173) ----------------------------------
  // Measured in the window's first size: the render does not grow the window while an overlay holds content (render.spec.ts). A box
  // over the page (a pane of the overlay container: a dialog, a drawer, a menu, a tooltip; a box placed `fixed`; a list in the top
  // layer) that holds a text or a unit stands inside the window, within 1 px. Inside a pane or a dialog no element reaches more than
  // 1 px past the pane's sides, nor past its top and bottom unless it is itself placed over the page (a field's list hangs below a
  // dialog's last field, as a list opens): W-12's person-search list, 24 rem wide in a drawer of 21 (2026-11-18), stood past the
  // drawer's edge. What a region inside it scrolls or cuts is that region's (`sideways`, `inner-scroll`, `cut`), unless the element
  // is placed over the page, which no region cuts. The outermost element that reaches past is named, not each one inside it.
  const overBoxes = new Set<Element>([
    ...fixedBoxes,
    ...Array.from(
      document.querySelectorAll(`.cdk-overlay-pane${topLayer ? ', :popover-open' : ''}`),
    ),
  ]);
  for (const box of overBoxes) {
    if (!shown(box) || !holds(box)) continue;
    const r = box.getBoundingClientRect();
    const past = [
      ['left', -r.left],
      ['right', r.right - winWidth],
      ['top', -r.top],
      ['bottom', r.bottom - winHeight],
    ].filter(([, px]) => (px as number) > 1) as [string, number][];
    if (past.length > 0) {
      add(
        'overlay-out',
        box,
        textOf(box),
        `${past.map(([side, px]) => `${Math.round(px)} px past the window's ${side} edge`).join(', ')} (the window ${winWidth} x ${winHeight} px)`,
      );
    }
  }
  // A card or a panel hung from a control (a detail card, a client's commands, the status badges) keeps the window's gutter of 16 px at
  // its sides (OVERLAY_GUTTER of overlay-gutters.ts, Q-UI-2192): the CDK's own push left a card as wide as the window less its gutters at
  // 0 px, inside the window and so not past it.
  const GUTTER = 16;
  for (const box of Array.from(document.querySelectorAll('.cdk-overlay-pane.client-command-pane, .cdk-overlay-pane:has(> quader-detail-popover-panel)'))) {
    if (!shown(box) || !holds(box)) continue;
    const r = box.getBoundingClientRect();
    const near = [
      ['left', GUTTER - r.left],
      ['right', r.right - (winWidth - GUTTER)],
    ].filter(([, px]) => (px as number) > 1 && (px as number) <= GUTTER + 1) as [string, number][];
    if (near.length > 0) {
      add(
        'overlay-out',
        box,
        textOf(box),
        `${near.map(([side, px]) => `${Math.round(px)} px into the window's ${side} gutter of ${GUTTER} px`).join(', ')} (the window ${winWidth} x ${winHeight} px)`,
      );
    }
  }
  // ---- card-over-mark: a details card over the button it explains (R-UI-256) -------------------------------------------------------
  // An open details card stands under, above or beside its button; where no side has its width with the gap of 4 px and the gutter, as
  // in a phone's window, a card too tall for under and above may cover it.
  for (const card of Array.from(document.querySelectorAll('quader-detail-popover-panel[id]'))) {
    const button = document.querySelector(`[aria-controls="${CSS.escape(card.id)}"]`);
    if (!button || !shown(card) || !shown(button)) continue;
    const c = card.closest('.cdk-overlay-pane')?.getBoundingClientRect() ?? card.getBoundingClientRect();
    const b = button.getBoundingClientRect();
    const wide = Math.min(c.right, b.right) - Math.max(c.left, b.left);
    const high = Math.min(c.bottom, b.bottom) - Math.max(c.top, b.top);
    if (wide <= 1 || high <= 1) continue;
    const needs = c.width + 4 + GUTTER;
    const side = winWidth - b.right >= needs ? 'right' : b.left >= needs ? 'left' : null;
    if (!side) continue;
    add(
      'card-over-mark',
      button,
      textOf(button),
      `the card covers ${Math.round(wide)} x ${Math.round(high)} px of its button, with room for its ${Math.round(c.width)} px on the ${side} (the window ${winWidth} x ${winHeight} px)`,
    );
  }
  const over = (el: Element): boolean =>
    overBoxes.has(el) || getComputedStyle(el).position === 'fixed';
  const panes = Array.from(document.querySelectorAll(OVERLAY)).filter(
    (p) => !p.parentElement?.closest(OVERLAY) && shown(p),
  );
  for (const pane of panes) {
    const pr = pane.getBoundingClientRect();
    /** How far an element reaches past the pane, or null where a region between them cuts or scrolls it. */
    const reachPast = (el: Element): { side: string; px: number } | null => {
      // Placed over the page itself or inside a box that is: no region of the pane cuts it. Otherwise a box between it and the
      // pane, or the pane itself, that cuts or scrolls holds it.
      let placed = over(el);
      for (let e: Element | null = el.parentElement; e; e = e.parentElement) {
        if (!placed && clipsOrScrolls(getComputedStyle(e))) return null;
        if (e === pane) break;
        if (over(e)) placed = true;
      }
      const r = el.getBoundingClientRect();
      const sides: [string, number][] = [
        ['left', pr.left - r.left],
        ['right', r.right - pr.right],
      ];
      if (!placed) sides.push(['top', pr.top - r.top], ['bottom', r.bottom - pr.bottom]);
      const worst = sides.reduce((a, b) => (b[1] > a[1] ? b : a));
      return worst[1] > 1 ? { side: worst[0], px: worst[1] } : null;
    };
    for (const el of Array.from(pane.querySelectorAll('*'))) {
      if (!shown(el) || inIcon(el.parentElement)) continue;
      const out = reachPast(el);
      if (!out) continue;
      const parent = el.parentElement;
      if (parent && parent !== pane && !over(el) && shown(parent) && reachPast(parent)) continue;
      add(
        'overlay-out',
        el,
        textOf(el),
        `${Math.round(out.px)} px past the ${out.side} edge of the ${pathOf(pane).split(' > ').at(-1)} it stands in`,
      );
    }
  }

  // ---- cut: a text cut by the box that holds it (R-UI-173) -------------------------------------------------------------------------
  // A line of a text reaches more than 1 px past the box of its nearest ancestor that cuts it sideways (an `overflow-x` of `hidden`
  // or `clip`: its padding box; a `clip-path: inset(…)`: the inset of its border box). "ov 18, 2026": a part of a line of facts that
  // wrapped inside itself started its second line where the clip hides the separating dot, and lost its first letters (2026-11-19,
  // `.dot-separated` of _controls.scss). Left out: a text cut with an ellipsis (the check `clipped`), a text in a region that scrolls
  // (`sideways`), a line outside the box above or below it (a closed section), text for assistive technology only, an icon's glyph,
  // and a text inside a box placed out of the flow, which the clip of an ancestor need not hold.
  for (const clipper of clippers) {
    if (!shown(clipper) || getComputedStyle(clipper).textOverflow === 'ellipsis') continue;
    const v = clipBox(clipper);
    const walker = document.createTreeWalker(clipper, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      if (!/\S/.test(n.nodeValue ?? '')) continue;
      const parent = n.parentElement;
      if (!parent || inIcon(parent) || !shown(parent)) continue;
      // The nearest box between the text and the clipper that cuts, scrolls or is placed out of the flow decides instead.
      let mine = true;
      for (let e: Element | null = parent; e && e !== clipper; e = e.parentElement) {
        const s = getComputedStyle(e);
        if (
          clipsOrScrolls(s) ||
          s.textOverflow === 'ellipsis' ||
          s.position === 'absolute' ||
          s.position === 'fixed'
        ) {
          mine = false;
          break;
        }
      }
      if (!mine) continue;
      range.selectNodeContents(n);
      for (const r of Array.from(range.getClientRects())) {
        if (r.width <= 0.5 || Math.min(r.bottom, v.bottom) - Math.max(r.top, v.top) < r.height / 2)
          continue;
        const left = v.left - r.left;
        const right = r.right - v.right;
        if (left <= 1 && right <= 1) continue;
        add(
          'cut',
          parent,
          n.nodeValue ?? '',
          left > right
            ? `a line of its text starts ${Math.round(left)} px left of where ${pathOf(clipper).split(' > ').at(-1)} shows it, and loses its first letters`
            : `a line of its text ends ${Math.round(right)} px right of where ${pathOf(clipper).split(' > ').at(-1)} shows it, and loses its last letters`,
        );
        break;
      }
    }
  }

  // ---- separator-start: a separator drawn by CSS at the start of a line (R-UI-171) --------------------------------------------------
  // The app draws a separator before the thing it separates only as the middle dot of `.dot-before` and of each part of `.dot-separated`
  // (_controls.scss); any other is the `::after` of the thing before it (a breadcrumb's slash), which ends a line and never starts one.
  // The lint rule of check-rules.mjs (separator-rule.mjs) refuses a separator drawn any other way, so this list is complete. A separator
  // stands at the start of a line when the text before it in its line's box stands on an earlier line, or nothing does:
  // "repositories" / "· found 1 hour ago" on the page Malware (2026-11-23).
  // The pseudo-element has no box: for the measurement every one is replaced by a span of its text with its box's properties, all at
  // once, measured in one layout and put back in the same task (one span at a time cost two layouts each: 4 s for the downloads panel's
  // rows). A separator the clip of an ancestor hides (each line's first dot of `.dot-separated`) is no finding.
  const SEPARATORS = ['"·"', '"/"', '"›"'];
  const SEPARATOR = 'data-quader-layout-separator';
  const STAND_IN = 'data-quader-layout-separator-span';
  const separatorStyle = measureStyle();
  separatorStyle.textContent = `[${SEPARATOR}]::before { content: none !important; }`;
  const separators = Array.from(document.querySelectorAll('.dot-before, .dot-separated > *'))
    .filter((el) => SEPARATORS.includes(getComputedStyle(el, '::before').content) && shown(el))
    .map((el) => {
      const before = getComputedStyle(el, '::before');
      const span = document.createElement('span');
      span.setAttribute(STAND_IN, '');
      span.textContent = before.content.slice(1, -1);
      for (const p of [
        'display',
        'inline-size',
        'margin-inline-start',
        'margin-inline-end',
        'text-indent',
        'text-align',
      ]) {
        if (p === 'inline-size' && before.display === 'inline') continue;
        span.style.setProperty(p, before.getPropertyValue(p));
      }
      return { el, span, glyph: span.textContent };
    });
  if (separators.length > 0) document.head.append(separatorStyle);
  for (const { el, span } of separators) {
    el.setAttribute(SEPARATOR, '');
    el.prepend(span);
  }
  const startLines: { el: Element; glyph: string; detail: string }[] = [];
  for (const { el, span, glyph } of separators) {
    range.selectNodeContents(span.firstChild!);
    const sep = Array.from(range.getClientRects()).find((r) => r.width > 0.5);
    if (!sep) continue;
    // Hidden by a clip: its middle outside the visible box of an ancestor that cuts.
    let hidden = false;
    for (let e: Element | null = el; e && e !== document.body; e = e.parentElement) {
      const s = getComputedStyle(e);
      if (s.overflowX !== 'hidden' && s.overflowX !== 'clip' && !s.clipPath.startsWith('inset('))
        continue;
      const v = clipBox(e);
      const mid = (sep.left + sep.right) / 2;
      if (mid < v.left || mid > v.right) {
        hidden = true;
        break;
      }
    }
    if (hidden) continue;
    // The box whose lines hold it: the nearest ancestor that is not an inline box.
    let lineBox: Element | null = el.parentElement;
    while (lineBox && /^(inline|contents)$/.test(getComputedStyle(lineBox).display))
      lineBox = lineBox.parentElement;
    if (!lineBox) continue;
    // The last line of visible text before it in that box, the other separators' spans left out.
    let last: DOMRect | null = null;
    let lastText = '';
    const walker = document.createTreeWalker(lineBox, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      if (el.contains(n) || el.compareDocumentPosition(n) & Node.DOCUMENT_POSITION_FOLLOWING) break;
      if (!/\S/.test(n.nodeValue ?? '')) continue;
      const parent = n.parentElement;
      if (!parent || parent.hasAttribute(STAND_IN) || inIcon(parent) || !shown(parent)) continue;
      range.selectNodeContents(n);
      const rects = Array.from(range.getClientRects()).filter((r) => r.width > 0.5);
      if (rects.length > 0) {
        last = rects[rects.length - 1]!;
        lastText = n.nodeValue ?? '';
      }
    }
    if (last && sameLine(last, sep)) continue;
    startLines.push({
      el,
      glyph,
      detail: last
        ? `the separator "${glyph}" starts a line at y ${Math.round(sep.top)}; what it follows ("${lastText.replace(/\s+/g, ' ').trim().slice(-30)}") ends on the line at y ${Math.round(last.top)}`
        : `the separator "${glyph}" starts the first line of its box, with nothing before it`,
    });
  }
  for (const { el, span } of separators) {
    span.remove();
    el.removeAttribute(SEPARATOR);
  }
  separatorStyle.remove();
  for (const f of startLines) add('separator-start', f.el, textOf(f.el), f.detail);

  // ---- legal-apart: the imprint and the privacy notice on two lines, or the support note's hairline at a line's start (R-UI-226) ----
  // The owner, 2026-12-02: "Auf keinen Fall brechen wir zwischen Impressum und Datenschutzhinweise um. … Wenn das nicht geht wird aber
  // zwischen der Werbung und Impressum umgebrochen." The legal links of a bar share one line; where the group wrapped below the note,
  // the hairline before it (`after-note` of _legal-bar.scss, 8 px left of the group) lies outside the clip of the bar's line.
  for (const nav of Array.from(document.querySelectorAll('quader-legal-bar nav.legal-links'))) {
    if (!shown(nav)) continue;
    const links = Array.from(nav.querySelectorAll('li')).map((li) => li.getBoundingClientRect());
    if (links.length > 1 && !links.every((r) => sameLine(r, links[0]!)))
      add('legal-apart', nav, textOf(nav), `the legal links stand on ${new Set(links.map((r) => Math.round(r.top))).size} lines`);
    const note = nav.previousElementSibling;
    if (!note?.classList.contains('support-note')) continue;
    const group = nav.getBoundingClientRect();
    if (sameLine(group, note.getBoundingClientRect())) continue;
    // Hidden when an ancestor that cuts sideways shows nothing at its x, as a separator of `.dot-separated` is (above).
    const hairline = group.left - 8;
    let hidden = false;
    for (let e: Element | null = nav.parentElement; e && e !== document.body && !hidden; e = e.parentElement) {
      const s = getComputedStyle(e);
      if (s.overflowX !== 'hidden' && s.overflowX !== 'clip') continue;
      const v = clipBox(e);
      hidden = hairline < v.left || hairline > v.right;
    }
    if (!hidden)
      add('legal-apart', nav, textOf(nav), `the hairline before the legal links shows at the start of their line (x ${Math.round(hairline)})`);
  }

  // An English sentence in a German page (R-UI-214): three English server sentences stood in German pages on one day (the
  // upstream search's hint, a failed bulk's detail, the vulnerability trend's basis). In a page whose language is German, a shown
  // text of at least six words of which three are English function words is a finding, unless it stands in code, in a text marked
  // as another language (`lang="en"`: a technical detail, a format's English texts, the manual) or as not to be translated
  // (`translate="no"`: names, upstream texts, what a person typed). A heuristic: a German sentence holds none of these words, a
  // short English phrase is not seen, and a server's sentence wrongly marked `translate="no"` is the lint rule's to find.
  if ((document.documentElement.lang || '').toLowerCase().startsWith('de')) {
    const ENGLISH = new Set([
      'the',
      'and',
      'of',
      'is',
      'are',
      'to',
      'with',
      'which',
      'its',
      'until',
      'that',
      'this',
      'be',
      'has',
      'have',
      'for',
      'when',
      'from',
      'your',
      'you',
      'not',
      'been',
      'does',
      'there',
      'their',
      'than',
      'would',
      'should',
      'could',
      'it',
    ]);
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const parent = n.parentElement;
      if (!parent || !shown(parent)) continue;
      if (parent.closest('code, pre, kbd, samp, script, style, textarea, [translate="no"]'))
        continue;
      if (!(parent.closest('[lang]')?.getAttribute('lang') ?? '').toLowerCase().startsWith('de'))
        continue;
      const words = (n.nodeValue ?? '').toLowerCase().match(/[a-zäöüß']+/g) ?? [];
      if (words.length < 6) continue;
      const english = words.filter((w) => ENGLISH.has(w)).length;
      if (english >= 3)
        add(
          'english',
          parent,
          n.nodeValue ?? '',
          `an English sentence in a German page: ${english} of its ${words.length} words are English function words`,
        );
    }
  }

  // Tables stacked on one page share the column lines of the columns they agree on (R-UI-277, the owner on 2026-11-29: "3 Tabellen mit
  // ähnlichem Inhalt, unter einander, und trotzdem hast du sie unterschiedlich ausgerichtet"): two data tables shown as tables whose
  // headers read the same in their first n ≥ 2 columns, in the page or in one overlay, start each of those columns but the first, and
  // the column after them where both have one, within a pixel of the same x. The headers' words are compared without their icons (a
  // sort arrow says the sort, not the column), so a table that forgot its group is found as one whose group failed. A table in a block
  // of a stacked list stands by that list's rules and is not compared, nor is one its group marks as laid out alone (`data-lines-own`:
  // the group's tables do not fit their shared lines into the narrowest room); one that shares its lines only with the tables of its
  // own columns (`data-lines-columns`) is compared only with tables whose headers read the same throughout.
  // Two such tables that do not name one group (`data-table-group`) are found whatever their widths: tables of no group line up only
  // while their values happen to be equally wide, so a check of the positions alone saw them only with unlucky data.
  const lineTables: { host: Element; context: string; starts: number[]; labels: string[]; columnsOnly: boolean; group: string }[] = [];
  const headWords = (th: Element): string => {
    const words: string[] = [];
    const walker = document.createTreeWalker(th, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode())
      if (!n.parentElement?.closest('.material-icons')) words.push(n.nodeValue ?? '');
    return words.join(' ').replace(/\s+/g, ' ').trim();
  };
  for (const host of Array.from(document.querySelectorAll('.quader-data-table:not(.stacked)'))) {
    if (
      !shown(host) ||
      host.parentElement?.closest('.quader-data-table.stacked') ||
      host.hasAttribute('data-lines-own')
    )
      continue;
    const heads = Array.from(
      host.querySelectorAll(':scope > .table-frame > .table-scroll > table.data > thead > tr > th'),
    ).filter((th) => th.getBoundingClientRect().width > 1);
    if (heads.length < 2) continue;
    const overlay = host.closest('.cdk-overlay-pane');
    lineTables.push({
      host,
      context: overlay ? pathOf(overlay) : 'page',
      labels: heads.map(headWords),
      starts: heads.map((th) => th.getBoundingClientRect().left),
      columnsOnly: host.hasAttribute('data-lines-columns'),
      group: host.getAttribute('data-table-group') ?? '',
    });
  }
  lineTables.forEach((other, k) => {
    for (const first of lineTables.slice(0, k)) {
      if (first.context !== other.context) continue;
      let n = 0;
      while (n < first.labels.length && first.labels[n] === other.labels[n]) n++;
      const same = n === first.labels.length && n === other.labels.length;
      if (n < 2) continue;
      if (!other.group || other.group !== first.group) {
        const groups = [first, other].map((t) => (t.group ? `the group ${t.group}` : 'no group'));
        add(
          'column-lines',
          other.host,
          other.host.querySelector('caption')?.textContent ?? '',
          `its ${same ? 'columns read' : `first ${n} columns read`} the same as the table above's, but the two are in ` +
            `${groups[0] === groups[1] ? groups[0] : `${groups[0]} and ${groups[1]}`}: name one group for both (R-UI-277)`,
        );
        return;
      }
      if ((first.columnsOnly || other.columnsOnly) && !same) continue;
      // The first column starts where its table does: a table in an indented section starts further right by design. The column after
      // the shared ones starts where the last of them ends.
      const upto = Math.min(n + 1, first.starts.length, other.starts.length);
      const at = other.starts.findIndex((x, i) => i > 0 && i < upto && Math.abs(x - first.starts[i]!) > 1);
      if (at < 0) continue;
      add(
        'column-lines',
        other.host,
        other.host.querySelector('caption')?.textContent ?? '',
        `column ${at + 1} (${other.labels[at] || 'unnamed'}) starts at ${Math.round(other.starts[at]!)} px, in the table above whose ` +
          `${same ? 'columns read the same' : `first ${n} columns read the same`} at ${Math.round(first.starts[at]!)} px: the tables ` +
          `share no column lines though they are in one group (R-UI-277)`,
      );
      return;
    }
  });

  // ---- switch-apart: the switches of one column stand on one line (the owner, 2026-12-03) ----------------------------------------------
  // "Die Toogels unterschiedlich eingerückt, je nachdem wie breit das Wort "An" oder "Aus" ist?": in a column aligned to its end, a
  // switch before a word of its own width stood as far left as its word was wide. The switch shows no word since 2026-12-17 (Q-UI-2267)
  // and holds its spinner in its knob while it saves. In one column of a table, in its own rows (not a nested table's), the tracks
  // start within a pixel of the same x, and each switch's box (the track's parent) is as wide as the others, saving or not: anything
  // the switch put beside its track again would move a track or widen a box.
  for (const table of Array.from(document.querySelectorAll('table'))) {
    const columns = new Map<number, { el: Element; track: number; width: number }[]>();
    for (const sw of Array.from(table.querySelectorAll('[role="switch"]'))) {
      const cell = sw.closest('td, th') as HTMLTableCellElement | null;
      if (!cell || cell.closest('table') !== table || !shown(sw)) continue;
      const list = columns.get(cell.cellIndex) ?? [];
      list.push({ el: sw, track: sw.getBoundingClientRect().left, width: sw.parentElement!.getBoundingClientRect().width });
      columns.set(cell.cellIndex, list);
    }
    for (const [index, list] of columns) {
      if (list.length < 2) continue;
      const spread = (xs: number[]): number => Math.max(...xs) - Math.min(...xs);
      const tracks = spread(list.map((s) => s.track));
      const widths = spread(list.map((s) => s.width));
      const apart = [
        ...(tracks > 1 ? [`the switches start ${Math.round(tracks)} px apart`] : []),
        ...(widths > 1 ? [`the switches' boxes differ in width by ${Math.round(widths)} px`] : []),
      ];
      if (apart.length === 0) continue;
      const cell = list[0]!.el.closest('td, th')!;
      add(
        'switch-apart',
        cell,
        cell.textContent ?? '',
        `in column ${index + 1} ${apart.join(', ')}: the switches of a column take one width and start on one line, saving or not`,
      );
    }
  }

  // ---- facts-apart: a term and its value side by side start on one line (R-UI-175) --------------------------------------------
  // A list of facts laid out as a grid of terms and values, the two side by side and stretched in their row: the value's first line
  // stands on its term's first line, also where the term wraps. The mirror status at 390 px in German (2026-12-03): the narrow lists'
  // rule put a space above each term (`dd + dt`) while the panel kept two columns, and every value stood 8 px above its term. A term
  // above its value (one column), a list that centres or aligns its rows by baseline, and a hidden pair are left out: measured, not
  // named by a selector.
  const contentTop = (el: Element, r: DOMRect): number => {
    const s = getComputedStyle(el);
    return r.top + parseFloat(s.borderTopWidth) + parseFloat(s.paddingTop);
  };
  const stretched = (el: Element): boolean => ['normal', 'stretch', 'start', 'flex-start', 'self-start', 'auto'].includes(getComputedStyle(el).alignSelf);
  for (const dl of document.querySelectorAll('dl')) {
    if (getComputedStyle(dl).display !== 'grid') continue;
    for (const dt of dl.querySelectorAll(':scope > dt')) {
      const dd = dt.nextElementSibling;
      if (!dd || dd.tagName !== 'DD' || !stretched(dt) || !stretched(dd)) continue;
      const t = dt.getBoundingClientRect();
      const d = dd.getBoundingClientRect();
      if (t.width === 0 || d.width === 0 || t.height === 0 || d.height === 0 || d.left < t.right - 1) continue;
      const off = contentTop(dd, d) - contentTop(dt, t);
      if (Math.abs(off) > LINE_TOLERANCE) {
        add(
          'facts-apart',
          dd,
          `${dt.textContent ?? ''}: ${dd.textContent ?? ''}`,
          `the value starts ${Math.round(Math.abs(off))} px ${off < 0 ? 'above' : 'below'} its term "${(dt.textContent ?? '').trim().slice(0, 40)}" beside it`,
        );
      }
    }
  }

  // ---- facts-lines: the stacked lists of facts of one panel share their value column (the owner's rule of 2026-11-29) -------------
  // Lists of facts side by side with their terms, children of one element and standing one under the other (a panel's groups under
  // their headings): each list's values start where the first list's do, within 1 px. The mirror status at 390 px in German
  // (2026-12-03): its group Grenze put its values at 163 px, every other group at 187 px, each list as wide as its own longest term. A
  // list whose terms stand above their values, and lists side by side (cards of a row), are left out. Inside a `.fact-groups` the lists
  // of its blocks count too (2026-12-04: a signature report's "Herkunft" at 131 px, its signature's facts at 185 px, each list a child
  // of another element, so a comparison of siblings alone found nothing).
  const valueStart = (dl: Element): number | null => {
    if (getComputedStyle(dl).display !== 'grid') return null;
    for (const dt of dl.querySelectorAll(':scope > dt')) {
      const dd = dt.nextElementSibling;
      if (!dd || dd.tagName !== 'DD') continue;
      const t = dt.getBoundingClientRect();
      const d = dd.getBoundingClientRect();
      if (t.width === 0 || d.width === 0) continue;
      return d.left >= t.right - 1 ? d.left : null;
    }
    return null;
  };
  // A `.fact-groups` promises one value column to its lists at any depth, a list in a block of it too (a signature report's signatures,
  // each a subgrid with its facts), but not to the lists of a fold inside it, whose own heading makes them a section of their own, nor
  // to those in a row of a table inside it (an image's platform opened in its row of a version's tab Details), which no grid of the
  // group reaches through the table.
  const groupLists = (group: Element): Element[] =>
    [...group.querySelectorAll('dl')].filter((dl) => {
      const own = dl.closest('quader-disclosure, table');
      return dl.parentElement?.closest('.fact-groups') === group && !(own !== null && group.contains(own));
    });
  const parents = new Set<Element>();
  for (const dl of document.querySelectorAll('dl')) if (dl.parentElement) parents.add(dl.parentElement);
  for (const group of document.querySelectorAll('.fact-groups')) parents.add(group);
  for (const parent of parents) {
    const lists = (parent.matches('.fact-groups') ? groupLists(parent) : [...parent.querySelectorAll(':scope > dl')])
      .map((dl) => ({ dl, box: dl.getBoundingClientRect(), start: valueStart(dl) }))
      .filter((l): l is { dl: Element; box: DOMRect; start: number } => l.start !== null && l.box.height > 0);
    const [first, ...rest] = lists;
    if (!first) continue;
    for (const l of rest) {
      const stacked = l.box.top >= first.box.bottom - 1 && l.box.left < first.box.right && first.box.left < l.box.right;
      if (stacked && Math.abs(l.start - first.start) > 1) {
        add(
          'facts-lines',
          l.dl,
          l.dl.textContent ?? '',
          `its values start at ${Math.round(l.start - first.box.left)} px, the values of the list above in the same panel at ` +
            `${Math.round(first.start - first.box.left)} px: stacked lists of facts share their value column (one grid, its lists a subgrid)`,
        );
        break;
      }
    }
  }

  // ---- copy-apart: the copy buttons of a column of fields and windows stand on one line (R-UI-175) -----------------------------
  // A field's joined copy button (`quader-address-field`) and a snippet window's (`quader-code-window`) in one section that end on the
  // same edge, within 1 px, are one column: their buttons' centres stand within 1 px of each other. The ClamAV setup of 2026-12-03: the
  // lines' buttons centred 16 px inside the edge, the windows' 21 px, inside their border and their padding. Fields and windows that
  // end at different places are not one column and are left out.
  const columns = new Map<Element, { holder: Element; right: number; centre: number }[]>();
  for (const btn of document.querySelectorAll(
    'quader-address-field > quader-copy-button .btn, quader-code-window .actions > quader-copy-button .btn',
  )) {
    const holder = btn.closest('quader-address-field, quader-code-window');
    if (!holder) continue;
    const b = btn.getBoundingClientRect();
    const h = holder.getBoundingClientRect();
    if (b.width === 0 || b.height === 0 || h.width === 0) continue;
    const section = btn.closest('section, [role="dialog"], .client-command-panel, main') ?? document.body;
    const list = columns.get(section) ?? [];
    list.push({ holder, right: h.right, centre: (b.left + b.right) / 2 });
    columns.set(section, list);
  }
  for (const list of columns.values()) {
    const fields = list.filter((c) => c.holder.tagName === 'QUADER-ADDRESS-FIELD');
    const windows = list.filter((c) => c.holder.tagName === 'QUADER-CODE-WINDOW');
    for (const f of fields) {
      const w = windows.find((x) => Math.abs(x.right - f.right) <= 1);
      if (w && Math.abs(w.centre - f.centre) > 1) {
        add(
          'copy-apart',
          f.holder,
          f.holder.querySelector('input')?.value ?? '',
          `the field's copy button is centred ${Math.round(f.right - f.centre)} px inside the column's edge, the window's in the same column ` +
            `${Math.round(w.right - w.centre)} px: a column of copy buttons stands on one line`,
        );
        break;
      }
    }
  }

  // ---- field-apart: the controls of a form stand a field's room apart (Q-UI-2451, the owner, 2026-12-20) -----------------------
  // "Es fehlt Platz zwischen 'Externer Benutzer' und 'Mit dem Identitätsanbieter verknüpfen'": a field keeps 12 px below itself, a check
  // box none, and New user's select stood against the box above it. Of two controls of a form that follow each other as siblings (a
  // field, a check box, a group in a fieldset; a line of the assistant between them that shows nothing is left out), stacked one under the
  // other, the later one starts the form's rhythm, FIELD_APART_PX, below the earlier one's last pixel, within half a pixel. Two check boxes
  // of a group stand closer by design and are not measured; controls side by side are no column. Until 2026-12-22 the check asked for
  // 8 px and passed a screen that spaced its fields by 8 (Q-UI-2566).
  /** The form's rhythm, `--quader-space-3` of _tokens.scss (the function runs in the page and sees no module scope). */
  const FIELD_APART_PX = 12;
  const FIELD = 'quader-text-field, quader-select-field, quader-size-field, quader-principal-field, .field';
  const CONTROL = `${FIELD}, quader-checkbox, fieldset`;
  /** Whether `d`, or an element between it and `host`, is out of the flow: placed absolute or fixed, or shown in the top layer. */
  const floating = (d: Element, host: Element): boolean => {
    for (let x: Element | null = d; x && x !== host; x = x.parentElement) {
      const position: string = getComputedStyle(x).position;
      if (position === 'absolute' || position === 'fixed' || x.matches(':popover-open')) return true;
    }
    return false;
  };
  /** Whether an element draws something of its own: it holds no element, or a text of its own, or a background or a border. */
  const paints = (d: Element): boolean => {
    if (d.childElementCount === 0) return true;
    if (Array.from(d.childNodes).some((n) => n.nodeType === Node.TEXT_NODE && /\S/.test(n.textContent ?? ''))) return true;
    const style = getComputedStyle(d);
    return (
      style.backgroundImage !== 'none' ||
      !/^(transparent|rgba\(0, 0, 0, 0\))$/.test(style.backgroundColor) ||
      ['top', 'right', 'bottom', 'left'].some((side) => parseFloat(style.getPropertyValue(`border-${side}-width`)) > 0)
    );
  };
  for (const el of document.querySelectorAll(CONTROL)) {
    // The `.field` inside a field's component is the component; a control inside a check box's row is the box.
    if (el.parentElement?.closest('quader-text-field, quader-select-field, quader-size-field, quader-principal-field, quader-checkbox')) continue;
    if (!shown(el)) continue;
    let prev = el.previousElementSibling;
    while (prev && (prev.tagName === 'QUADER-AGENT-MARK' || prev.tagName === 'TEMPLATE') && !shown(prev)) prev = prev.previousElementSibling;
    if (!prev || !prev.matches(CONTROL) || !shown(prev)) continue;
    if (prev.tagName === 'QUADER-CHECKBOX' && el.tagName === 'QUADER-CHECKBOX') continue;
    const a = prev.getBoundingClientRect();
    const b = el.getBoundingClientRect();
    if (b.top < a.top + a.height / 2 || Math.min(a.right, b.right) - Math.max(a.left, b.left) <= 0) continue;
    // The earlier control's last pixel, not its box: a host of `display: inline-block` (quader-select-field) holds its field's margin.
    // What floats over the form (an open list of suggestions, absolute or in the top layer) takes no room and is left out with its content.
    // A pixel is what an element paints: a box that only holds others and draws nothing of its own (the help sign's button, a target of
    // 24 px on a line of 21 that reaches 1.5 px below the box's row) is as low as what it holds.
    let bottom = a.top;
    for (const d of [prev, ...prev.querySelectorAll('*')]) {
      if (d !== prev && (!shown(d) || floating(d, prev))) continue;
      const r = d.getBoundingClientRect();
      if (r.height > 0 && paints(d)) bottom = Math.max(bottom, r.bottom);
    }
    const gap = b.top - bottom;
    if (gap >= FIELD_APART_PX - 0.5) continue;
    const kind = (x: Element): string => (x.tagName === 'QUADER-CHECKBOX' ? 'check box' : x.tagName === 'FIELDSET' ? 'group' : 'field');
    add(
      'field-apart',
      el,
      visibleText(el),
      `the ${kind(el)} starts ${Math.round(gap)} px below the ${kind(prev)} before it: the controls of a form stand ${FIELD_APART_PX} px ` +
        'apart (--quader-space-3), a field keeps it below itself and a box or a group that a field follows before it',
    );
  }

  // ---- box-apart: an action or a box after a list or a card stands apart from it (R-UI-176, Q-UI-59600) ---------------------------
  // **Re-encrypt now** stood 0 px under the list of key IDs (Q-UI-2357): a data table draws an edge and has no margin of its own, so what a
  // screen puts after it stands against it unless the screen gives it a paragraph's or a rule's space. Measured is what follows a box that
  // draws its edge: a data table, or a block framed above and below (a card, a panel, a group, a code block). What follows is the next
  // block that shows something, a sibling of the box or of the element the box ends; what stands beside it, floats, or lies outside
  // the frame, the dialog, the list's item, the row or the region that scrolls over the box is none. An action (what follows starts with
  // a button or a field) and another box keep BOX_APART_PX, the least room the shared styles put under a list (`.table-more`, the gap of its cards). Two boxes of
  // one kind (the same element with the same first class: the conditions of a mapping, a tester's candidates) are the members of a list
  // that sets its own gap and keep KIND_APART_PX. A line of text may belong to its box (a list's note, a snippet's hint) and keeps
  // NOTE_APART_PX: against the box it stands only where nobody gave it room.
  /** The least room under a box, `--quader-space-3` of _tokens.scss; between two of a kind `--quader-space-2`; before a note `--quader-space-1`. */
  const BOX_APART_PX = 12;
  const KIND_APART_PX = 8;
  const NOTE_APART_PX = 4;
  const TABLE = 'quader-data-table, table.data';
  const ACTION = 'button, a.btn, summary, [role="button"]';
  const edged = (el: Element): boolean => {
    const style = getComputedStyle(el);
    return parseFloat(style.borderTopWidth) > 0 && parseFloat(style.borderBottomWidth) > 0;
  };
  /** Of one kind: the same component, or the same element with the same first class of the app's; two plain boxes are none. */
  const alike = (a: Element, b: Element): boolean => {
    const name = (el: Element): string | undefined => Array.from(el.classList).find((c) => !c.startsWith('ng-'));
    return a.tagName === b.tagName && (a.tagName.includes('-') || name(a) !== undefined) && name(a) === name(b);
  };
  /** In the flow and shown: a host of `display: contents` by what it holds. */
  const inFlow = (el: Element): boolean =>
    !/^(absolute|fixed)$/.test(getComputedStyle(el).position) &&
    (getComputedStyle(el).display === 'contents' ? Array.from(el.children).some(inFlow) : shown(el));
  /** The box that ends an element: the element, or a table's last part (its frame, its **Load more**). */
  const lastEdge = (el: Element): number =>
    el.tagName === 'QUADER-DATA-TABLE'
      ? Math.max(...Array.from(el.children).filter(inFlow).map((c) => c.getBoundingClientRect().bottom))
      : el.getBoundingClientRect().bottom;
  /** A section's rule: a line at its top and nothing else of its own (a page's `<quader-disclosure>`). */
  const ruled = (el: Element): boolean => {
    const style = getComputedStyle(el);
    return (
      el.childElementCount > 0 &&
      parseFloat(style.borderTopWidth) > 0 &&
      parseFloat(style.borderBottomWidth) + parseFloat(style.borderLeftWidth) + parseFloat(style.borderRightWidth) === 0 &&
      /^(transparent|rgba\(0, 0, 0, 0\))$/.test(style.backgroundColor)
    );
  };
  /** Whether what an element shows starts with a control: a button or a field, its label first. */
  function opensWithControl(el: Element): boolean {
    for (let e: Element | undefined = el; e; e = Array.from(e.children).find(inFlow)) {
      if (e.matches(`${ACTION}, ${CONTROL}`)) return true;
      if (Array.from(e.childNodes).some((n) => n.nodeType === Node.TEXT_NODE && /\S/.test(n.textContent ?? ''))) return false;
    }
    return false;
  }
  /** How far a control reaches over the line it stands on (`on-line`, R-UI-175): its negative margin above, where it has one below too. */
  const aboveLine = (el: Element): number => {
    const style = getComputedStyle(el);
    return parseFloat(style.marginBottom) < 0 ? Math.min(0, parseFloat(style.marginTop)) : 0;
  };
  /**
   * The first thing an element paints, from its top: an action with its own box, else a box with an edge or a fill, else a text. A control
   * on the line of a text, or its component, is measured from the line (`aboveLine`). With `rules` false a section's rule is passed over:
   * under the last line of a table the two lines are one, and what the section says is measured.
   */
  function firstPainted(el: Element, rules: boolean): { el: Element; top: number } | null {
    if (el.matches(ACTION) || (getComputedStyle(el).display !== 'contents' && paints(el) && (rules || !ruled(el))))
      return { el, top: el.getBoundingClientRect().top - aboveLine(el) };
    let first: { el: Element; top: number } | null = null;
    for (const c of Array.from(el.children)) {
      if (!inFlow(c)) continue;
      const f = firstPainted(c, rules);
      if (f && (!first || f.top < first.top - 0.5)) first = f;
    }
    return first && { el: first.el, top: first.top - aboveLine(el) };
  }
  for (const el of document.querySelectorAll('main *, .cdk-overlay-pane *')) {
    const table = el.matches(TABLE);
    // The table inside a list's component is the component; a framed control is a control (`joined`, `field-apart`), an option of a
    // group of radio buttons too.
    if (!table && (!edged(el) || !/^(block|flex|grid|flow-root)$/.test(getComputedStyle(el).display))) continue;
    if (el.parentElement?.closest(`quader-data-table, table, ${ACTION}`) || el.matches(`${UNIT}, ${ACTION}, .text-input, label, input, textarea, hr`)) continue;
    if (!inFlow(el)) continue;
    let branch: Element = el;
    let next: Element | null = null;
    for (;;) {
      next = branch.nextElementSibling;
      while (next && !inFlow(next)) next = next.nextElementSibling;
      const parent: Element | null = branch.parentElement;
      if (next || !parent || parent.matches('main, li, dd, .cdk-overlay-pane, [role="dialog"]') || edged(parent)) break;
      // A region that scrolls over the box, or cuts it: what follows the region stands under the region's edge.
      if (getComputedStyle(parent).overflowY !== 'visible' && parent.scrollHeight > parent.clientHeight + 1) break;
      // Side by side: what a wrapping row puts under the box keeps the row's own gap.
      const style = getComputedStyle(parent);
      if (/flex/.test(style.display) && !style.flexDirection.startsWith('column')) break;
      branch = parent;
    }
    const row = branch.parentElement ? getComputedStyle(branch.parentElement) : null;
    if (!next || (row && /flex/.test(row.display) && !row.flexDirection.startsWith('column'))) continue;
    const lined = table && !el.matches('.stacked') && !el.querySelector(':scope > .table-more');
    const first = firstPainted(next, !lined);
    if (!first) continue;
    const a = el.getBoundingClientRect();
    const b = first.el.getBoundingClientRect();
    if (first.top < a.top + a.height / 2 || Math.min(a.right, b.right) - Math.max(a.left, b.left) <= 0) continue;
    const action = first.el.closest(ACTION) || opensWithControl(next);
    const box = first.el.closest(TABLE) || edged(first.el) || ruled(first.el);
    const kind = box && alike(branch, next);
    const least = kind ? KIND_APART_PX : action || box ? BOX_APART_PX : NOTE_APART_PX;
    const gap = first.top - lastEdge(el);
    if (gap >= least - 0.5) continue;
    add(
      'box-apart',
      next,
      visibleText(next),
      `the ${action ? 'action' : box ? 'box' : 'text'} starts ${Math.round(gap)} px below the ${table ? 'list' : 'framed box'} before it (${pathOf(el)}): ` +
        (kind
          ? `boxes of one kind stand ${KIND_APART_PX} px apart (--quader-space-2) or more`
          : action || box
            ? `an action or a box after a list or a card stands ${BOX_APART_PX} px below it (--quader-space-3) or more`
            : `a text after a list or a card stands ${NOTE_APART_PX} px below it (--quader-space-1) or more, a paragraph's space where it is no note of it`),
    );
  }

  return [...found.values()];
}

/**
 * How far the window and the shell's panel scroll past their last content (run in the page, in the window's first height, before
 * the render grows it): something positioned (a text for assistive technology only) whose containing block is not the box it
 * belongs to stands where nothing else does and makes the panel, or the window, longer than the page, and the user scrolls into an
 * empty page (R-UI-173).
 */
export function emptyScroll(): { window: number; panel: number } {
  const main = document.querySelector('main.content');
  const doc = document.scrollingElement;
  if (!main || !doc) return { window: 0, panel: 0 };
  const top = main.getBoundingClientRect().top - main.scrollTop;
  let bottom = 0;
  for (const el of Array.from(main.querySelectorAll('*'))) {
    const r = el.getBoundingClientRect();
    if (r.height < 1 || r.width < 2 || el.closest('.visually-hidden, .cdk-visually-hidden'))
      continue;
    bottom = Math.max(bottom, r.bottom - top);
  }
  const panel =
    main.scrollHeight > main.clientHeight + 1
      ? main.scrollHeight - bottom - parseFloat(getComputedStyle(main).paddingBottom)
      : 0;
  return {
    window: Math.max(0, doc.scrollHeight - doc.clientHeight),
    panel: Math.max(0, Math.round(panel)),
  };
}

/** How far the content panel (or the page) scrolls sideways, and the element that pushes it past the panel's right edge (`panelOverflow`). */
export interface PanelOverflow {
  /** In CSS px; 0 where it does not. */
  readonly overflowX: number;
  /** The element as a path of up to four tags with their first two classes, and how far it reaches past the edge. */
  readonly offender: { readonly what: string; readonly overflowX: number } | null;
}

/**
 * `sideways` of the panel (R-UI-173; run in the page, in the window the picture shows): how far the content panel (`main`) or the page
 * scrolls sideways, and when it does, its offender: the innermost element that reaches furthest past the panel's right edge, hidden
 * ones included (a closed section keeps its box). An element a box between it and the panel scrolls or clips (an `overflow-x` other
 * than `visible`, a `clip-path: inset(…)`) pushes nothing: that box holds it, and is measured itself. An element placed `fixed`, or
 * `absolute` below its containing block, escapes the boxes it passes on the way there (Q-UI-2374: the tab strip of `admin-ci` at 390 px
 * in German was named, whose last tab scrolls inside it, where a `nowrap` line with its help sign pushed the panel).
 */
export function panelOverflow(): PanelOverflow {
  const main = document.querySelector('main');
  const doc = document.scrollingElement;
  const overflowX = Math.max(main ? main.scrollWidth - main.clientWidth : 0, doc ? doc.scrollWidth - doc.clientWidth : 0);
  if (overflowX <= 1 || !main) return { overflowX, offender: null };
  /** Whether a box between the element and the panel scrolls or clips it. */
  const held = (el: Element): boolean => {
    let s = getComputedStyle(el);
    if (s.position === 'fixed') return false;
    // Placed `absolute`, it escapes every box until its containing block, the nearest that is positioned.
    let free = s.position === 'absolute';
    for (let e = el.parentElement; e && e !== main; e = e.parentElement) {
      s = getComputedStyle(e);
      if (free && s.position !== 'static') free = false;
      if (!free && (s.overflowX !== 'visible' || s.clipPath.startsWith('inset('))) return true;
      if (s.position === 'fixed') return false;
      if (s.position === 'absolute') free = true;
    }
    return false;
  };
  const edge = main.getBoundingClientRect().left + main.clientWidth;
  let best: { el: Element; over: number; depth: number } | null = null;
  for (const el of Array.from(main.querySelectorAll('*'))) {
    const over = Math.round(el.getBoundingClientRect().right - edge);
    if (over <= 1 || (best && over < best.over) || held(el)) continue;
    let depth = 0;
    for (let e: Element | null = el; e && e !== main; e = e.parentElement) depth++;
    if (!best || over > best.over || depth > best.depth) best = { el, over, depth };
  }
  if (!best) return { overflowX, offender: null };
  const parts: string[] = [];
  for (let e: Element | null = best.el; e && e !== main && parts.length < 4; e = e.parentElement) {
    parts.unshift(
      e.tagName.toLowerCase() +
        Array.from(e.classList)
          .slice(0, 2)
          .map((c) => '.' + c)
          .join(''),
    );
  }
  return { overflowX, offender: { what: parts.join(' > '), overflowX: best.over } };
}

/** The finding `sideways` of a panel or a page that scrolls sideways (`panelOverflow`), as the render reports it; null where neither does. */
export function panelSideways(m: PanelOverflow): LayoutFinding | null {
  if (m.overflowX <= 1) return null;
  return {
    check: 'sideways',
    what: m.offender?.what ?? 'main',
    text: '',
    detail: `the content is ${m.overflowX} px wider than the panel${m.offender ? `; its widest element reaches ${m.offender.overflowX} px past the edge` : ''}`,
    count: 1,
  };
}

/**
 * One scrollbar per page (R-UI-215, Q-UI-1113; run in the page, in the window's first height, before the render grows it, where a
 * region whose height follows the window still scrolls): inside the page (`main.content`) nothing scrolls up and down by itself,
 * but a boxed list of at most 24 rem with a frame above and below that no other scrolling box holds, a navigation column that sticks
 * beside the page, a popup, and a field that takes typed text. A textarea built to grow with its lines (`area-grow`, a list of a
 * format's settings) is the exception among the fields: one that scrolls is a finding, in the page and in an overlay, framed or not.
 * Inside an overlay (a dialog, a drawer, a menu, a popup) one element may scroll; another that scrolls inside it is the finding. An
 * element scrolls when its overflow upwards and downwards is `auto` or `scroll` and its content is taller than its box, or a
 * `max-block-size` caps it (a region built to scroll, which the seed's data may not fill). The side bar (`sidebar-scroll`), the window
 * (`empty-scroll`) and a sideways scroll (`sideways`) are other checks'.
 */
export function innerScroll(): LayoutFinding[] {
  function pathOf(el: Element): string {
    const parts: string[] = [];
    for (
      let e: Element | null = el;
      e && e !== document.body && parts.length < 4;
      e = e.parentElement
    ) {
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
  }
  function shown(el: Element): boolean {
    const r = el.getBoundingClientRect();
    if (r.width <= 1 || r.height <= 1) return false;
    if (el.closest('.visually-hidden, .cdk-visually-hidden, [hidden]')) return false;
    return getComputedStyle(el).visibility !== 'hidden';
  }
  /** How far it scrolls up and down, or null where it does not; a box built to scroll (capped) counts with 0 px. */
  function scrolls(el: Element): number | null {
    // A textarea built to grow with its lines (`area-grow`, a list of the format's settings) holds them all: one that scrolls is a finding.
    if (el instanceof HTMLTextAreaElement && el.classList.contains('area-grow')) {
      const over = el.scrollHeight - el.clientHeight;
      return over > 1 ? over : null;
    }
    if (
      el instanceof HTMLTextAreaElement ||
      el instanceof HTMLSelectElement ||
      el instanceof HTMLInputElement
    )
      return null;
    const style = getComputedStyle(el);
    if (style.overflowY !== 'auto' && style.overflowY !== 'scroll') return null;
    const over = el.scrollHeight - el.clientHeight;
    if (over > 1) return over;
    return style.maxHeight !== 'none' ? 0 : null;
  }
  const px = (n: number): string => Math.round(n).toLocaleString('en');
  const box = 24 * parseFloat(getComputedStyle(document.documentElement).fontSize);
  const found = new Map<string, LayoutFinding & { count: number }>();
  const add = (el: Element, detail: string): void => {
    const what = pathOf(el);
    const known = found.get(what);
    if (known) known.count++;
    else
      found.set(what, {
        check: 'inner-scroll',
        what,
        text: (el.getAttribute('aria-label') ?? '').slice(0, 80),
        detail,
        count: 1,
      });
  };
  const main = document.querySelector('main.content');
  const overlays = Array.from(document.querySelectorAll('.cdk-overlay-container'));
  const elements = [
    ...(main ? Array.from(main.querySelectorAll('*')) : []),
    ...overlays.flatMap((o) => Array.from(o.querySelectorAll('*'))),
  ];
  for (const el of elements) {
    const over = scrolls(el);
    if (over === null || !shown(el)) continue;
    const overlay = el.closest('.cdk-overlay-container');
    // The ancestors up to the page or the overlay: one that scrolls too makes this one the finding, wherever it stands.
    let popup = false;
    let sticky = false;
    let outer: Element | null = null;
    for (let e: Element | null = el; e && e !== main && e !== overlay; e = e.parentElement) {
      const style = getComputedStyle(e);
      if (style.position === 'absolute' || style.position === 'fixed') popup = true;
      if (style.position === 'sticky') sticky = true;
      if (e !== el && outer === null && scrolls(e) !== null) outer = e;
    }
    if (outer) {
      add(
        el,
        `scrolls ${px(over)} px inside ${pathOf(outer).split(' > ').at(-1)}, which scrolls too`,
      );
      continue;
    }
    if (el instanceof HTMLTextAreaElement) {
      add(el, `scrolls ${px(over)} px of its own although it grows with its lines (${px(el.clientHeight)} px high)`);
      continue;
    }
    // An overlay's, or a popup's, one scroll.
    if (overlay || popup) continue;
    // A navigation column that sticks beside the page.
    if (
      sticky &&
      (el.matches('nav, [role="navigation"], [role="tree"]') ||
        el.querySelector('nav, [role="navigation"], [role="tree"]'))
    )
      continue;
    const style = getComputedStyle(el);
    const framed =
      parseFloat(style.borderTopWidth) >= 1 && parseFloat(style.borderBottomWidth) >= 1;
    if (framed && el.clientHeight <= box) continue;
    const why = framed ? `framed, above the ${px(box)} px of a boxed list` : 'no frame';
    add(
      el,
      `scrolls ${px(over)} px of its own in the page (${px(el.clientHeight)} px high, ${why}); the page scrolls instead`,
    );
  }
  return [...found.values()];
}

/**
 * `sidebar-scroll`: the side bar's navigation scrolls up and down by itself (R-UI-215, Q-UI-2228, Q-UI-2229; run in the page, in the
 * window's first height, light scheme, at 1,440 px only, where the window is 900 px high). Only the group of the current page starts
 * open, so the navigation fits there; a shorter window may scroll it to reach its entries and is not judged. A closed drawer has no
 * `aside.sidebar`.
 */
export function sidebarScroll(): LayoutFinding[] {
  const nav = document.querySelector('aside.sidebar nav');
  if (!nav) return [];
  const style = getComputedStyle(nav);
  if (style.overflowY !== 'auto' && style.overflowY !== 'scroll') return [];
  const over = nav.scrollHeight - nav.clientHeight;
  if (over <= 1) return [];
  return [
    {
      check: 'sidebar-scroll',
      what: 'aside.sidebar > nav',
      text: (nav.getAttribute('aria-label') ?? '').slice(0, 80),
      detail: `the side bar's navigation scrolls ${Math.round(over).toLocaleString('en')} px of its own (${Math.round(nav.clientHeight).toLocaleString('en')} px high); only the group of the current page starts open`,
      count: 1,
    },
  ];
}

/**
 * `hash-primary`: a hash that stands as a primary feature of a screen (R-UI-283, Q-UI-1958; run in the page once per picture, light
 * scheme). The owner, 2026-12-11: "Hashes sind ab sofort immer Detail." Visible text that looks like a hash (an algorithm-prefixed
 * digest, `sha256:4f2a…` or an SRI `sha512-…`; a run of twelve hex digits or more, letters and digits mixed; seven to eleven cut with
 * an ellipsis; an image's commit tag `sha-4f2a9c1`, formats/oci.md Q-OCI-356; a key fingerprint in groups of four hex digits or in
 * colon-separated pairs) is a finding unless it stands in a detail place: an opened `<details>` (not its `summary`), the body of a `quader-disclosure`, a detail popover, a tooltip, a code block (`pre`,
 * a snippet or an API request as it is copied) or an element marked `[data-detail]` (a Details tab, a dialog of technical details). A
 * detail place does not make a list's cell, a heading, a caption or a link's text of its own a place for a hash (Q-UI-2173): a key's
 * fingerprint as the column of a table on the tab Details is a finding, a find's digest inside the row it opens is not. A
 * value of a hash's shape that is no hash is marked `[data-not-hash]` (a request ID the error notice shows for support, R-UI-042), and an
 * artifact's own text the screen quotes as it stands `[data-quoted]` (an image's labels and environment: a label may be a commit). A
 * hash in typographic quotes is the reader's own words echoed back (a search's query). A
 * hash inside a URL (its word holds `://`) is an address and stays; a hex run joined to a word by `-`, `_`, `.` or `+` is a part of a
 * name the user gave (an image's tag `main-1a2b3c4d5e6f`, a pseudo-version), not a hash the screen shows; in a link's or a button's text
 * or name a whole step of a path is a hash all the same, since the path names what the control opens (Q-UI-2567), and a gem's file whose name
 * ends in a content address (`acme-1.0-a6fa4896.gem`) is one everywhere, since its upstream gave the name (Q-UI-2625). What a screen reader names a thing by
 * is read too: an `aria-label`, an image's `alt` and visually hidden text (a row's icon button was named "<hash>: Download"); a `title`
 * is a tooltip, a detail.
 */
export function hashPrimary(): LayoutFinding[] {
  function pathOf(el: Element): string {
    const parts: string[] = [];
    for (
      let e: Element | null = el;
      e && e !== document.body && parts.length < 4;
      e = e.parentElement
    ) {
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
  }
  function shown(el: Element): boolean {
    const r = el.getBoundingClientRect();
    if (r.width <= 1 || r.height <= 1) return false;
    if (el.closest('.visually-hidden, .cdk-visually-hidden, [hidden]')) return false;
    return getComputedStyle(el).visibility !== 'hidden';
  }
  /** Text as it is copied, an artifact's own text quoted and a value that is no hash: a hash stands there whatever holds it. */
  const COPIED = '[data-not-hash], [data-quoted], pre, .code-block';
  /** The places a hash may stand: details on demand, an opened `<details>` among them. */
  const DETAIL = '[data-detail], quader-disclosure .collapse-region, .detail-popover, quader-tooltip, [role="tooltip"], details';
  /** What names a thing: a list's cell, a heading, a caption, a link's text and the line that opens a `<details>` (R-UI-283). */
  const NAMING = 'th, td, caption, h1, h2, h3, h4, h5, h6, [role="heading"], a, summary';
  /** A link or a button: what its text or its name says is what a person picks, so a hash as a part of a path there names it too. */
  const ACTS = 'a, button, [role="link"], [role="button"]';
  const detail = (el: Element): boolean => {
    if (el.closest(COPIED)) return true;
    const place = el.closest(DETAIL);
    if (!place) return false;
    // A cell, a heading or a link inside the detail place names a thing by the hash; a detail place inside a cell (the row a find
    // opens) is the place, not the cell.
    const naming = el.closest(NAMING);
    return !naming || !place.contains(naming);
  };
  // The shapes of a hash, each bounded so that a part of a word or of a name is none.
  const before = String.raw`(?<![\w\-.+/:@])`;
  const after = String.raw`(?![\w\-])`;
  const SHAPES = [
    // The algorithm in any case (an SSH key's `SHA256:` fingerprint), its digest in hex or base64.
    new RegExp(
      String.raw`(?<![\w\-.+])(?:sha(?:1|224|256|384|512)|md5|blake2b|blake3)[:\-][A-Za-z0-9+/=]{6,}`,
      'gi',
    ),
    // Hex in one case: a word of lower and upper case letters is no hash.
    new RegExp(`${before}(?=[0-9a-f]*\\d)(?=[0-9a-f]*[a-f])[0-9a-f]{12,}${after}`, 'g'),
    new RegExp(`${before}(?=[0-9A-F]*\\d)(?=[0-9A-F]*[A-F])[0-9A-F]{12,}${after}`, 'g'),
    new RegExp(`${before}(?=[0-9a-f]*\\d)(?=[0-9a-f]*[a-f])[0-9a-f]{7,11}(?:…|\\.\\.\\.)`, 'g'),
    // An image's tag of `sha-` and a commit, whose prefix says that seven digits are a hash (formats/oci.md Q-OCI-356).
    new RegExp(`${before}sha-[0-9a-f]{7,64}${after}`, 'g'),
    new RegExp(String.raw`(?<![\w:])[0-9A-Fa-f]{4}(?:[  ][0-9A-Fa-f]{4}){3,}(?!\w)`, 'g'),
    new RegExp(String.raw`(?<![\w:])[0-9A-Fa-f]{2}(?::[0-9A-Fa-f]{2}){7,}(?![\w:])`, 'g'),
    // The content address after a gem's version, by which rubygems.org names a file built for one Ruby (formats/rubygems.md Q-GEMS-63);
    // `acme-20251224.gem` is the version 20251224.
    new RegExp(String.raw`(?<=-\d[0-9A-Za-z.]*-)[0-9a-f]{8,64}(?=\.gem(?:spec\.rz)?(?!\w))`, 'g'),
  ];
  /**
   * A hash that is a whole step of a path (`acme-net/2.4.1/_/_/<revision>/export/conanfile.py`): read in a link's or a button's text
   * and name, where the path names the file a person opens (Conan's tab Files named every file so until CONAN-10, Q-UI-2567). Elsewhere
   * a path is a value the screen shows, not the name of what a control opens, and the shapes above leave a hex run joined by `/` alone.
   */
  const PATH_STEP = [
    new RegExp(String.raw`(?:(?<=/)|(?<!\S))(?=[0-9a-f]*\d)(?=[0-9a-f]*[a-f])[0-9a-f]{12,}(?=/)`, 'g'),
    new RegExp(String.raw`(?<=/)(?=[0-9a-f]*\d)(?=[0-9a-f]*[a-f])[0-9a-f]{12,}(?![\w\-.+])`, 'g'),
    new RegExp(String.raw`(?:(?<=/)|(?<!\S))(?=[0-9A-F]*\d)(?=[0-9A-F]*[A-F])[0-9A-F]{12,}(?=/)`, 'g'),
    new RegExp(String.raw`(?<=/)(?=[0-9A-F]*\d)(?=[0-9A-F]*[A-F])[0-9A-F]{12,}(?![\w\-.+])`, 'g'),
    new RegExp(String.raw`(?<=/)sha-[0-9a-f]{7,64}(?![\w\-.+])`, 'g'),
  ];
  /** The first hash of a text that is no part of a URL; null for none. `path`: a hash as a step of a path counts too (PATH_STEP). */
  const hashIn = (raw: string, path = false): string | null => {
    // The reader's own words echoed back in typographic quotes (a search's query, English “…”, German „…“) are no hash the screen shows.
    const text = raw.replace(/[“„][^”“]*[”“]/g, (q) => ' '.repeat(q.length));
    for (const shape of path ? [...SHAPES, ...PATH_STEP] : SHAPES) {
      shape.lastIndex = 0;
      for (let m = shape.exec(text); m; m = shape.exec(text)) {
        // A hash inside a URL is a part of an address: the word around it holds `://`.
        const start = text.lastIndexOf(' ', m.index) + 1;
        const end = text.indexOf(' ', m.index);
        if (!text.slice(start, end < 0 ? undefined : end).includes('://')) return m[0];
      }
    }
    return null;
  };
  const found = new Map<string, LayoutFinding & { count: number }>();
  /**
   * A value the break helpers show in pieces (`quader-version-text`, `quader-parts-text`: a span per piece, a `<wbr>` after each) is
   * read whole, once, at its host: piece by piece "sha256:" is no hash and twelve hex digits without a letter are none either, and
   * the downloads panel's digest cut to `sha256:<12 hex>` went unseen in its pieces (Q-UI-2173).
   */
  const PIECES = 'quader-version-text, quader-parts-text';
  const read = new Set<Element>();
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const host = n.parentElement?.closest(PIECES) ?? null;
    if (host && read.has(host)) continue;
    if (host) read.add(host);
    const text = host ? (host.textContent ?? '') : (n.nodeValue ?? '');
    if (text.length < 7) continue;
    const parent = host ?? n.parentElement;
    if (!parent || parent.closest('script, style, template') || detail(parent) || !shown(parent))
      continue;
    const hit = hashIn(text, parent.closest(ACTS) !== null);
    if (hit === null) continue;
    const what = pathOf(parent);
    const known = found.get(what);
    if (known) known.count++;
    else
      found.set(what, {
        check: 'hash-primary',
        what,
        text: text.replace(/\s+/g, ' ').trim().slice(0, 80),
        detail: `shows the hash "${hit.slice(0, 24)}" outside a detail (a Details tab, a disclosure, a popover, a tooltip, a code block, [data-detail])`,
        count: 1,
      });
  }
  // The names a screen reader speaks: a hash there names the thing as much as one shown. A tooltip's description and an announcement
  // are no names.
  const SPOKEN = 'quader-tooltip, [role="tooltip"], .cdk-describedby-message-container, .cdk-live-announcer-element';
  const heard = (el: Element): boolean =>
    !el.closest(`[hidden], [inert], [aria-hidden="true"], ${SPOKEN}`) && el.checkVisibility({ visibilityProperty: true });
  const names: [Element, string, string][] = [];
  for (const el of document.body.querySelectorAll('[aria-label]')) names.push([el, el.getAttribute('aria-label') ?? '', 'aria-label']);
  for (const el of document.body.querySelectorAll('img[alt]')) names.push([el, el.getAttribute('alt') ?? '', 'alt']);
  for (const el of document.body.querySelectorAll('.visually-hidden, .cdk-visually-hidden'))
    names.push([el, el.textContent ?? '', 'visually hidden text']);
  for (const [el, name, how] of names) {
    if (name.length < 7 || detail(el) || !heard(el)) continue;
    const hit = hashIn(name, el.closest(ACTS) !== null);
    if (hit === null) continue;
    const what = `${pathOf(el)} (${how})`;
    const known = found.get(what);
    if (known) known.count++;
    else
      found.set(what, {
        check: 'hash-primary',
        what,
        text: name.replace(/\s+/g, ' ').trim().slice(0, 80),
        detail: `is named by the hash "${hit.slice(0, 24)}" for a screen reader, outside a detail`,
        count: 1,
      });
  }
  return [...found.values()];
}

/**
 * `direction-control`: a text, a `title` or an `aria-label` that holds a character which shows the others in another order (R-UI-14180;
 * run in the page once per picture, light scheme): an embedding, an override, an isolate, an end of one or a separator of lines anywhere, a
 * mark (ALM, LRM, RLM) in a text without a letter or a digit of a right-to-left script, as `shownText` of
 * src/app/shared/direction-marks.ts writes them. It looks at the built application in a real browser, whatever wrote the text. A README's
 * prose keeps them (Q-UI-3430).
 */
export function directionControl(): LayoutFinding[] {
  const ALWAYS = /[\u2028-\u202e\u2066-\u2069]/;
  const MARK = /[\u061c\u200e\u200f]/;
  const RTL = /(?=[\p{L}\p{N}])[\u0590-\u08ff\ufb1d-\ufdff\ufe70-\ufefc\u{10800}-\u{10fff}\u{1e800}-\u{1efff}]/u;
  const found = new Map<string, LayoutFinding & { count: number }>();
  const read = (el: Element, text: string, how: string): void => {
    const hit = ALWAYS.exec(text) ?? (RTL.test(text) ? null : MARK.exec(text));
    if (!hit || el.closest('script, style, template, .readme')) return;
    const classes = Array.from(el.classList).filter((c) => !c.startsWith('ng-')).slice(0, 2);
    const what = [el.parentElement?.tagName.toLowerCase(), [el.tagName.toLowerCase(), ...classes].join('.')].filter(Boolean).join(' > ') + how;
    const known = found.get(what);
    if (known) known.count++;
    else {
      const code = `U+${hit[0].codePointAt(0)!.toString(16).toUpperCase().padStart(4, '0')}`;
      found.set(what, { check: 'direction-control', what, text: text.replace(/\s+/g, ' ').trim().slice(0, 80), detail: `holds ${code}, which shows the text in another order; it stands as its sign (shownText)`, count: 1 });
    }
  };
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let n = walker.nextNode(); n; n = walker.nextNode()) if (n.parentElement) read(n.parentElement, n.nodeValue ?? '', '');
  for (const name of ['title', 'aria-label']) for (const el of document.body.querySelectorAll(`[${name}]`)) read(el, el.getAttribute(name) ?? '', ` (${name})`);
  read(document.documentElement, document.title, " (the tab's title)");
  return [...found.values()];
}

/**
 * `stacked-fits`: a data table whose rows stand as blocks although its columns fit (R-UI-174, Q-UI-680; run in the page, in the window's
 * first height, before the render grows it). Measured as the data table measures itself: its columns at their least widths against the
 * room of its scroll region, the table taken out of its blocks for the measurement and back in the same task. In the window a person
 * has, as the table decides in it: a long list makes the page scroll whether it stacks or not, and the panel's scrollbar takes its width
 * from the room. In the window the render grows to the page's length, a list whose blocks reach past the render's cap kept the scrollbar,
 * and taken out of its blocks it no longer did: the folder of 200 files at 1,024 px needed 709 px and was measured against 712, where
 * the person's window gives it 697 (2026-11-27). The tables of a group stack together (R-UI-277) and stand as blocks with the one of them
 * whose columns do not fit: such a table is no finding while a fellow of its group needs more room than it has.
 */
export function stackedFits(): LayoutFinding[] {
  function pathOf(el: Element): string {
    const parts: string[] = [];
    for (
      let e: Element | null = el;
      e && e !== document.body && parts.length < 4;
      e = e.parentElement
    ) {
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
  }
  /**
   * What a stacked table's columns need at their least widths, measured as a table and set back in the same task, and its room, with the
   * closed details of its rows hidden as the data table measures itself (`as-table`, Q-UI-2545), so nothing moves after it. A table
   * whose screen shows its stacked rows elsewhere (`stacked-elsewhere`, the upstream registries' cards, Q-UI-2271) has no frame while
   * stacked and so no height: it is measured too, its room read with the frame laid out, so cards shown where the table fits are found.
   */
  function measure(host: HTMLElement): { need: number; has: number } | null {
    const table = host.querySelector<HTMLElement>('table.data');
    const region = host.querySelector<HTMLElement>('.table-scroll');
    const box = host.getBoundingClientRect();
    if (
      !table ||
      !region ||
      box.width <= 1 ||
      (box.height <= 1 && !host.classList.contains('stacked-elsewhere')) ||
      host.closest('.visually-hidden, .cdk-visually-hidden, [hidden]') ||
      getComputedStyle(host).visibility === 'hidden'
    )
      return null;
    host.classList.replace('stacked', 'as-table');
    const width = table.style.inlineSize;
    table.style.inlineSize = '0px';
    const need = table.getBoundingClientRect().width;
    table.style.inlineSize = width;
    const has = region.clientWidth;
    host.classList.replace('as-table', 'stacked');
    return { need, has };
  }
  const found = new Map<string, LayoutFinding & { count: number }>();
  const stacked = Array.from(document.querySelectorAll<HTMLElement>('.quader-data-table.stacked'));
  const measured = new Map(stacked.map((h) => [h, measure(h)] as const));
  // The groups that hold a table whose columns do not fit: their tables stand as blocks with it (R-UI-277).
  const together = new Set(
    stacked
      .filter((h) => h.hasAttribute('data-table-group'))
      .filter((h) => {
        const m = measured.get(h);
        return m != null && m.need > m.has;
      })
      .map((h) => h.getAttribute('data-table-group') ?? ''),
  );
  for (const host of stacked) {
    const m = measured.get(host);
    if (!m) continue;
    const { need, has } = m;
    if (need > has) continue;
    if (host.hasAttribute('data-table-group') && together.has(host.getAttribute('data-table-group') ?? '')) continue;
    const what = pathOf(host);
    const known = found.get(what);
    if (known) known.count++;
    else {
      const text = (host.querySelector('caption')?.textContent ?? '')
        .replace(/\s+/g, ' ')
        .trim()
        .slice(0, 80);
      found.set(what, {
        check: 'stacked-fits',
        what,
        text,
        detail: `stacked, but its columns need ${Math.round(need)} px and have ${has}`,
        count: 1,
      });
    }
  }
  return [...found.values()];
}

/**
 * `header-word`: a list that stands as cards because a header's word is wider than its column's values (R-UI-174, Q-UI-2583; run in the
 * page, in the window's first height, as `stackedFits`). A header breaks between its words, after a hyphen and at a soft hyphen of its
 * translation (Q-UI-1666, Q-UI-2569); a word without one, the last with its sort arrow and help sign, is its column's least width, and
 * "Schweregrad" held the German vulnerability report's column 47 px wider than its values, so the list stood as cards at 1,024 px. A
 * header wider than its values costs a list nothing while the list stands as a table, and most such words have no joint to mark
 * ("Version", "Latest"): the check judges a list that stands as cards. It measures the list as the list measures itself (its columns at
 * their least widths against its region, `stackedFits`), then each header at its least width (`min-content`), each value of its column
 * on one line and the column's declared least width; a list whose columns would fit without the width its header words add over their
 * values is a finding, which names the words to mark. Everything changed for the measurement is set back in the same task.
 */
export function headerWords(): LayoutFinding[] {
  // A translation marks its compounds' joints (German, Q-UI-1091); English has no joints to mark, so an English page is not judged.
  if (/^en(-|$)/i.test(document.documentElement.lang)) return [];
  const SLACK = 1;
  function pathOf(el: Element): string {
    const parts: string[] = [];
    for (let e: Element | null = el; e && e !== document.body && parts.length < 4; e = e.parentElement) {
      parts.unshift(
        e.tagName.toLowerCase() +
          Array.from(e.classList)
            .filter((c) => !c.startsWith('ng-') && !['quader-measure-heads', 'quader-measure-any', 'quader-measure-wrap', 'as-table'].includes(c))
            .slice(0, 2)
            .map((c) => '.' + c)
            .join(''),
      );
    }
    return parts.join(' > ');
  }
  /** The texts a header shows, without its icons (the sort arrow), its help sign and its text for assistive technology only. */
  function labelNodes(th: Element): Text[] {
    const nodes: Text[] = [];
    const walker = document.createTreeWalker(th, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const parent = n.parentElement;
      if (!parent || !/\S/.test(n.nodeValue ?? '')) continue;
      if (parent.closest('.material-icons, quader-help, .visually-hidden, .cdk-visually-hidden, [hidden]')) continue;
      nodes.push(n as Text);
    }
    return nodes;
  }
  /** A word of a header: its text, the text node it stands in and where in it. */
  type Word = { word: string; node: Text; at: number };
  /**
   * The word that is a header's least width: of its texts split after a space, a hyphen or a soft hyphen, the widest piece, the last one
   * measured with the arrow and the sign it never parts from. A header that does not wrap is one piece. Null where that piece is more
   * than one word (a header that does not wrap, of words).
   */
  function widestWord(th: Element): Word | null {
    const nodes = labelNodes(th);
    if (!th.classList.contains('wrap-label')) {
      const label = nodes.map((n) => n.nodeValue ?? '').join('');
      if (nodes.length !== 1 || /\s/.test(label.trim())) return null;
      return { word: label.trim(), node: nodes[0]!, at: label.search(/\S/) };
    }
    const range = document.createRange();
    let top: Word & { width: number } = { word: '', node: nodes[0]!, at: 0, width: -1 };
    // The last piece, with what stands beside it on its line: the arrow and the help sign.
    const last = th.querySelector('.th-text, .th-label');
    for (const n of nodes) {
      const text = n.nodeValue ?? '';
      let start = 0;
      for (const piece of text.split(/(?<=[\s\-\u00AD])/)) {
        range.setStart(n, start);
        range.setEnd(n, start + piece.length);
        const at = start + piece.search(/\S/);
        start += piece.length;
        if (!/\S/.test(piece)) continue;
        let width = range.getBoundingClientRect().width;
        if (n === nodes[nodes.length - 1] && start === text.length && last) {
          // From the piece's start to the end of its header's text box: the arrow and the sign on its line.
          const rects = Array.from(range.getClientRects());
          const r = rects[rects.length - 1];
          if (r) width = Math.max(width, th.querySelector('.th-inner')!.getBoundingClientRect().right - r.left);
        }
        if (width > top.width) top = { word: piece.trim().replace(/[\-\u00AD]+$/, ''), node: n, at, width };
      }
    }
    return top.word === '' ? null : top;
  }
  const hosts = Array.from(document.querySelectorAll<HTMLElement>('.quader-data-table')).filter((h) => {
    if (!h.classList.contains('stacked')) return false;
    const r = h.getBoundingClientRect();
    return (
      r.width > 1 &&
      (r.height > 1 || h.classList.contains('stacked-elsewhere')) &&
      !h.closest('.visually-hidden, .cdk-visually-hidden, [hidden]') &&
      getComputedStyle(h).visibility !== 'hidden'
    );
  });
  if (hosts.length === 0) return [];
  const style = document.createElement('style');
  const nonce =
    document.querySelector('quader-root')?.getAttribute('ngcspnonce') ??
    document.querySelector('meta[name="csp-nonce"]')?.getAttribute('content');
  if (nonce) style.nonce = nonce;
  // A header that may wrap (one that does not, as if its column were declared `wrap`); one that may break anywhere besides, what any
  // mark can give at most. Its icons (the arrow's ligature) stay whole.
  const heads = '.quader-measure-heads > .table-frame > .table-scroll > table.data > thead';
  style.textContent = `
    ${heads} th.quader-measure-wrap, ${heads} th.quader-measure-wrap *:not(.material-icons) { white-space: normal !important; }
    ${heads} th.quader-measure-any, ${heads} th.quader-measure-any *:not(.material-icons) {
      white-space: normal !important; overflow-wrap: anywhere !important; word-break: break-all !important; }`;
  document.head.append(style);
  /** Where a mark may stand in a word: between two letters, with at least this many on either side. */
  const PART = 3;
  /** The letters a word has at least before it is judged: no header word of fewer is a compound with a joint to mark (Q-UI-2583). */
  const LETTERS = 8;
  /** Header words of LETTERS or more without a joint that leaves PART letters on either side: each named a list and stays whole. */
  const WHOLE = new Set(['Anfragen', 'Berechtigungen', 'Beschreibung', 'Repositories', 'Upstream', 'Zuordnungen']);
  const found: LayoutFinding[] = [];
  const widths = new Map<HTMLTableElement, string>();
  const texts = new Map<Text, string>();
  try {
    for (const host of hosts) {
      const table = host.querySelector<HTMLTableElement>(':scope > .table-frame > .table-scroll > table.data');
      const region = host.querySelector<HTMLElement>(':scope > .table-frame > .table-scroll');
      const head = table?.tHead?.rows[0];
      if (!table || !region || !head) continue;
      // The list's need and room, as `stackedFits` measures them, as a table.
      widths.set(table, table.style.inlineSize);
      host.classList.replace('stacked', 'as-table');
      host.classList.add('quader-measure-heads');
      table.style.inlineSize = '0px';
      const least = (): number => table.getBoundingClientRect().width;
      const need = least();
      const has = region.clientWidth;
      // The headers whose word, free to break anywhere, gives the list's need more than the slack: the only ones a mark can help.
      const words: (Word & { th: HTMLElement; over: number; wraps: boolean; mark: number })[] = [];
      for (const th of Array.from(head.cells)) {
        if (th.getBoundingClientRect().width <= 1) continue;
        const word = widestWord(th);
        if (word === null || word.word.replace(/[^\p{L}]/gu, '').length < LETTERS || WHOLE.has(word.word)) continue;
        th.classList.add('quader-measure-any');
        const over = need - least();
        th.classList.remove('quader-measure-any');
        if (over > SLACK) words.push({ ...word, th, over, wraps: th.classList.contains('wrap-label'), mark: -1 });
      }
      for (const w of words) w.th.classList.add('quader-measure-any');
      const any = least();
      for (const w of words) w.th.classList.remove('quader-measure-any');
      // Where even that leaves the list too wide, no mark makes it fit. Else each word's best single mark, between two letters, measured.
      let loose = any;
      if (words.length > 0 && need > has && any <= has) {
        for (const w of words) {
          const text = w.node.nodeValue ?? '';
          texts.set(w.node, text);
          if (!w.wraps) w.th.classList.add('quader-measure-wrap');
          let best = need;
          for (let k = PART; k <= w.word.length - PART; k++) {
            w.node.nodeValue = text.slice(0, w.at + k) + '\u00AD' + text.slice(w.at + k);
            const n = least();
            if (n < best) [best, w.mark] = [n, k];
          }
          w.node.nodeValue = text;
          w.over = need - best;
        }
        for (const w of words) if (w.mark > 0) w.node.nodeValue = (w.node.nodeValue ?? '').slice(0, w.at + w.mark) + '\u00AD' + (w.node.nodeValue ?? '').slice(w.at + w.mark);
        loose = least();
        for (const w of words) {
          w.node.nodeValue = texts.get(w.node)!;
          texts.delete(w.node);
          w.th.classList.remove('quader-measure-wrap');
        }
      }
      table.style.inlineSize = widths.get(table)!;
      host.classList.remove('quader-measure-heads');
      host.classList.replace('as-table', 'stacked');
      const caption = (table.caption?.textContent ?? '').replace(/\s+/g, ' ').trim().slice(0, 80);
      const helping = words.filter((w) => w.over > SLACK);
      if (need <= has || helping.length === 0 || loose > has) continue;
      const named = helping.map((w) => `"${w.word}" (${Math.round(w.over)} px${w.wraps ? '' : ', a header that does not wrap: declare its column `wrap`'})`);
      found.push({
        check: 'header-word',
        what: pathOf(host),
        text: caption,
        detail:
          `stands as cards: its columns need ${Math.round(need)} px and have ${has}, ${Math.round(loose)} with one mark in its header ` +
          `${helping.length === 1 ? 'word' : 'words'} ${named.join(', ')}: mark the ${helping.length === 1 ? 'word' : 'words'} at a joint ` +
          'with a soft hyphen (&#xAD;) in the translation',
        count: 1,
      });
    }
  } finally {
    for (const [node, text] of texts) node.nodeValue = text;
    for (const h of hosts) {
      h.querySelectorAll('.quader-measure-any, .quader-measure-wrap').forEach((th) => th.classList.remove('quader-measure-any', 'quader-measure-wrap'));
      h.classList.remove('quader-measure-heads');
      h.classList.replace('as-table', 'stacked');
    }
    for (const [table, width] of widths) table.style.inlineSize = width;
    style.remove();
  }
  return found;
}

/**
 * Where a page's load stands (R-UI-252, Q-UI-1568; run in the page, in the window's first height, before the render grows it): a load
 * of the whole page (`quader-loading-page` in the shell's panel, not a list's in its table) has its spinner and sentence in the middle
 * of the panel's width and in the middle of what the panel shows below the load's top (the page's title, its tabs and an error that
 * stays stand above it); the first paint (`quader-boot`) in the middle of the window. While either shows, neither the panel nor the
 * window scrolls, unless what stands above the load is itself taller than the panel. `loading-place` names a load off the middle by more
 * than LOADING_TOLERANCE px, `loading-scroll` a page that scrolls
 * while it loads.
 */
export function loadingPlace(): LayoutFinding[] {
  const LOADING_TOLERANCE = 4;
  const found: LayoutFinding[] = [];
  const px = (n: number): string => String(Math.round(n));
  const shown = (el: Element): boolean => {
    const r = el.getBoundingClientRect();
    return (
      r.width > 1 &&
      r.height > 1 &&
      getComputedStyle(el).visibility !== 'hidden' &&
      !el.closest('[hidden]')
    );
  };
  /** The box of what the load shows: its spinner and its sentence together. */
  const content = (
    el: Element,
  ): { left: number; right: number; top: number; bottom: number } | null => {
    const parts = Array.from(el.querySelectorAll('.quader-spinner, .quader-loading-text'))
      .filter(shown)
      .map((p) => p.getBoundingClientRect());
    if (parts.length === 0) return null;
    return {
      left: Math.min(...parts.map((r) => r.left)),
      right: Math.max(...parts.map((r) => r.right)),
      top: Math.min(...parts.map((r) => r.top)),
      bottom: Math.max(...parts.map((r) => r.bottom)),
    };
  };
  const doc = document.scrollingElement;
  const main = document.querySelector('main');
  let loading = false;
  // Whether what the page holds besides its load fits the panel: a page whose content above its load (a long error at 390 px) is taller
  // than the panel scrolls for that content, not for its load.
  let fits = true;
  const measure = (
    el: Element,
    area: { left: number; right: number; top: number; bottom: number },
    where: string,
  ): void => {
    const c = content(el);
    if (!c) return;
    loading = true;
    const dx = (c.left + c.right) / 2 - (area.left + area.right) / 2;
    const dy = (c.top + c.bottom) / 2 - (area.top + area.bottom) / 2;
    if (Math.abs(dx) > LOADING_TOLERANCE || Math.abs(dy) > LOADING_TOLERANCE) {
      const what =
        el.tagName.toLowerCase() +
        Array.from(el.classList)
          .filter((k) => !k.startsWith('ng-'))
          .slice(0, 2)
          .map((k) => '.' + k)
          .join('');
      found.push({
        check: 'loading-place',
        what,
        text: (el.textContent ?? '').replace(/\s+/g, ' ').trim().slice(0, 80),
        detail: `the load stands ${px(dx)} px beside and ${px(dy)} px below the middle of ${where}`,
        count: 1,
      });
    }
  };
  for (const el of Array.from(document.querySelectorAll('.quader-boot'))) {
    if (!shown(el)) continue;
    measure(
      el,
      { left: 0, right: window.innerWidth, top: 0, bottom: window.innerHeight },
      'the window',
    );
  }
  if (main?.classList.contains('content')) {
    const m = main.getBoundingClientRect();
    const style = getComputedStyle(main);
    const left = m.left + main.clientLeft + parseFloat(style.paddingLeft);
    const right = m.left + main.clientLeft + main.clientWidth - parseFloat(style.paddingRight);
    // The page's area ends where the legal line starts, else at the panel's padding.
    const footer = main.querySelector(':scope > quader-legal-footer');
    const end =
      footer && shown(footer)
        ? footer.getBoundingClientRect().top
        : m.top + main.clientTop + main.clientHeight - parseFloat(style.paddingBottom);
    for (const el of Array.from(
      main.querySelectorAll('.quader-loading-page:not(.table-status, .quader-boot)'),
    )) {
      // Inside a dialog or a list: another check's.
      if (!shown(el) || el.closest('.cdk-overlay-container, quader-data-table')) continue;
      // The area starts below what stands before the load in the page (the title, the tabs, an error), with its margin.
      let start = m.top + main.clientTop + parseFloat(style.paddingTop);
      for (let e: Element | null = el; e && e !== main; e = e.parentElement) {
        for (let s = e.previousElementSibling; s; s = s.previousElementSibling) {
          if (!shown(s)) continue;
          start = Math.max(
            start,
            s.getBoundingClientRect().bottom + parseFloat(getComputedStyle(s).marginBottom),
          );
        }
      }
      measure(el, { left, right, top: start, bottom: end }, 'the panel below what stands above it');
      const c = content(el);
      const legal = footer && shown(footer) ? footer.getBoundingClientRect().height : 0;
      if (
        c &&
        start - m.top + (c.bottom - c.top) + legal + parseFloat(style.paddingBottom) >
          main.clientHeight + 1
      )
        fits = false;
    }
  }
  if (loading) {
    const panel =
      main && main.classList.contains('content') ? main.scrollHeight - main.clientHeight : 0;
    const win = doc ? doc.scrollHeight - doc.clientHeight : 0;
    if ((panel > 1 && fits) || win > 1) {
      found.push({
        check: 'loading-scroll',
        what: panel > 1 ? 'main.content' : 'html',
        text: '',
        detail: `a page that loads scrolls ${px(Math.max(panel, win))} px`,
        count: 1,
      });
    }
  }
  return found;
}

/**
 * How far a code block may scroll sideways and still be allowed (Q-UI-995): about three windows of 1,440 px, room for a long command
 * or a URL with its query; a line longer than that is a value the page should have shortened.
 */
export const CODE_BLOCK_SCROLL = 4_000;

/**
 * Findings that are right as they are, each with its reason. A finding matches when its check is the same and every pattern
 * given matches (`screen` the screen's id, `what` the element's path, `text` its text, `detail` what was measured). Keep this
 * list short and exact: an entry that allows a whole check, or a whole screen, hides the next defect of its kind. An entry names
 * the element by its place (`what`), not by the words it shows: the German pass renders the same screens in another language.
 */
export const allowed: readonly {
  readonly check: string;
  readonly screen?: RegExp;
  readonly what?: RegExp;
  readonly text?: RegExp;
  readonly detail?: RegExp;
  /**
   * The most px the finding may measure (the first number of `detail`, "the region scrolls 2,400 px sideways") to be allowed: a
   * code block that scrolls a long line is right, one wider than a few screens is not (a Debian remote's stored document carried a
   * keyring of 77,000 characters on one line, a block of about 602,000 px, which the exemption hid for three days, Q-UI-995).
   */
  readonly atMost?: number;
  readonly why: string;
}[] = [
  {
    check: 'row-actions',
    screen: /^all-repositories/,
    what: /td\.actions/,
    detail:
      /^the action cells of one table are built 2 ways: (icon\+menu \(\d+\), menu \(\d+\)|menu \(\d+\), icon\+menu \(\d+\))$/,
    why: 'on the list of every project a system repository of upstream answers no client, so its row keeps the menu alone beside the Set up client icon and menu of every other row (Q-UI-896, Q-UI-1042, R-UI-292)',
  },
  {
    check: 'row-actions',
    screen: /^repositories-upstream/,
    what: /td\.actions/,
    detail:
      /^the action cells of one table are built 2 ways: (icon\+menu \(1\), menu \(2\)|menu \(2\), icon\+menu \(1\))$/,
    why: 'in the section of the system repositories, upstream/clamav has Set up client while ClamAV definition updates is on, and scanner-grype and scanner-trivy, which answer no client, have the menu alone (Q-UI-908)',
  },
  {
    // Matched by its place, never by its words: the label is translated ("Add selector", "Selektor hinzufügen"), and a rule that
    // matched the English words reported the German pass's button as a defect.
    check: 'broken',
    screen: /policy-new$/,
    what: /div\.selector-buttons > button\.btn\.btn-default$/,
    why: "a button that appends a repository's key names the key, and a key longer than a phone's line breaks inside the button rather than push the page sideways (policy-editor.scss)",
  },
  {
    // The confirmation of a provider's terms states what is confirmed in the owner's words (R-REPO-062, Q-UI-2329): one line from
    // 1,024 px, on a phone's line it breaks inside the button rather than push the dialog sideways. Matched by its place and its width.
    check: 'broken',
    screen: /-terms(-chocolatey|-ollama)?$/,
    what: /quader-terms-dialog > div\.dialog-actions > button\.btn\.btn-confirm$/,
    detail: /^a button in [23] lines, [1-3]\d\d px wide$/,
    why: "the button that confirms Anaconda's, Chocolatey's or Ollama's terms names the confirmation, longer than a phone's line (terms-dialog.ts)",
  },
  {
    // The act that lists an address a Bastion connects from (R-UI-243). Matched by its place and its width.
    check: 'broken',
    screen: /^admin-bastions/,
    what: /quader-bastion-egress(?: > div\.line\.offer)? > button\.[\w.-]*contact[\w.-]*$/,
    detail: /^a button in 2 lines, [12]\d\d px wide$/,
    why: 'the button names the IPv6 address it adds, longer than a phone\'s line, and whoever adds it reads the whole of it (bastion-egress.ts)',
  },
  {
    // The toggle of a script a package file carries (R-RPM-8530, R-APK-11560, R-CONDA-11570): a trigger's name says which packages or folders it
    // watches, a link script's its path.
    // disclosure.states.spec.ts holds the place to the component's elements.
    check: 'broken',
    screen: /^package-version-(rpm|apk|conda)-/,
    what: /quader-disclosure\.script\.inline > div\.disclosure > div\.inline-line > button\.inline-toggle\.named$/,
    detail: /^a button in [2-6] lines, \d+ px wide$/,
    why: "a script's row is named by its path, or by the packages or folders it watches, a list of up to 128 bytes, which wraps as a heading does (disclosure.ts)",
  },
  {
    check: 'sideways',
    what: /^pre\.code-block/,
    atMost: CODE_BLOCK_SCROLL,
    why: 'a code block keeps its lines as they are copied (a request, a command, a configuration) and scrolls a long one in its own region, up to a few screens',
  },
  {
    // The CI snippet of a mapping (R-CI-027) is pasted into a pipeline file as it stands: a code block of its own (mapping-editor.scss).
    check: 'sideways',
    screen: /^admin-ci-mapping-/,
    what: /^pre\.snippet/,
    atMost: CODE_BLOCK_SCROLL,
    why: "a mapping's CI snippet keeps its lines as they are pasted into a pipeline file and scrolls a long one in its own region, up to a few screens",
  },
  {
    // A README's code block is the README renderer's `pre` without a class: it keeps a line as it is copied, as a code block does.
    check: 'sideways',
    screen: /^package-version-/,
    what: /^pre\.$/,
    atMost: CODE_BLOCK_SCROLL,
    why: "a README's code block keeps a command as it is copied (a chart's `helm install …`, R-OCI-042) and scrolls a long line in its own region, up to a few screens",
  },
  {
    // A Bastion card's acts stay at the right of the head's first line, on the middle of the name (Q-UI-1641, amended 2026-11-28). The
    // name is the text of the fold's button, which the check does not read as text (a control's words are the control's), so where the
    // hosts or the marks wrap under the name the check pairs the acts with that second line, one line (20 to 39 px) below them.
    check: 'off-line',
    screen: /^admin-bastions/,
    what: /^section\.card(\.folded)? > div\.head > div\.row-actions > button/,
    detail: /\(32 px high\) is [23]\d(\.\d)? px above the middle of its text's first line/,
    why: "a Bastion card's acts stand on the name's line; the name is the fold button's text, and the text the check pairs them with is the hosts' or the marks' line wrapped under it (Q-UI-1641)",
  },
  {
    check: 'sideways',
    what: /^div\.readme-table/,
    why: "a document's table (a README, a guide) keeps its columns and scrolls in its own region where the page is narrower",
  },
  {
    // The documentation site (R-UI-050): its tables and its code blocks, as a README's.
    check: 'sideways',
    screen: /^docs-/,
    what: /^div\.table-wrap$/,
    why: 'a table of the documentation keeps its columns and scrolls in its own region where the text column is narrower',
  },
  {
    check: 'sideways',
    screen: /^docs-/,
    what: /^pre\.$/,
    atMost: CODE_BLOCK_SCROLL,
    why: 'a code block of the documentation keeps a command as it is copied and scrolls a long line in its own region, up to a few screens',
  },
];

/** The first number of a finding's measurement, without its thousands' separators. */
function measuredPx(detail: string): number {
  const m = /(\d[\d,]*)/.exec(detail);
  return m ? Number(m[1]!.replace(/,/g, '')) : 0;
}

/** Splits a picture's findings into the defects and the allowed ones. */
export function judge(
  screen: string,
  findings: readonly LayoutFinding[],
): { defects: LayoutFinding[]; allowed: (LayoutFinding & { why: string })[] } {
  const defects: LayoutFinding[] = [];
  const kept: (LayoutFinding & { why: string })[] = [];
  for (const f of findings) {
    const rule = allowed.find(
      (a) =>
        a.check === f.check &&
        (!a.screen || a.screen.test(screen)) &&
        (!a.what || a.what.test(f.what)) &&
        (!a.text || a.text.test(f.text)) &&
        (!a.detail || a.detail.test(f.detail)) &&
        (a.atMost === undefined || measuredPx(f.detail) <= a.atMost),
    );
    if (rule) kept.push({ ...f, why: rule.why });
    else defects.push(f);
  }
  return { defects, allowed: kept };
}

/** One line of failures.txt for a finding. */
export function findingLine(f: LayoutFinding, where: string): string {
  return `layout ${f.check} (${where}): ${f.what}${f.text ? ` "${f.text}"` : ''}: ${f.detail}${f.count > 1 ? ` (and ${f.count - 1} more like it)` : ''}`;
}
