import { join } from 'node:path';
import { compile } from 'sass';
import { expect, test } from './fixture-page';
import { root } from './paths';

/**
 * A region in the middle of its motion (_controls.scss, docs/developer/ui-style-guide.md#opening-and-closing), in the run of
 * `make ui-layout-test`: the engines lay out the row that grows, and clip it, each by itself. Each case stops the motion at a quarter of
 * its time with the app's duration and easing, and asks the page what a pointer meets down to the region's lower edge, so what counts is
 * the text a person sees, whichever box cuts it.
 */

const web = join(root, 'web');
const css = compile(join(web, 'src', 'styles', 'main.scss'), {
  loadPaths: [join(web, 'node_modules'), join(web, 'src', 'styles')],
}).css.replace(/@font-face\s*\{[^}]*\}/g, '');

const TEXT = 'Downloads, sign-in, creating and revoking tokens, and this switch keep working while the storage is migrated to another place.';
const paragraphs = (n: number): string => Array.from({ length: n }, (_, i) => `<p>${i + 1}. ${TEXT}</p>`).join('');

/** The fold's body as disclosure.ts lays it out: `room` before its first line. */
const body = (room: number, content: string): string => `<div><div style="padding-block-start: ${room}px">${content}</div></div>`;

/** What folds: its element, with `open` set by the script as a toggle sets it. */
const FOLDS: readonly (readonly [string, string, string])[] = [
  ['a short section', 'collapse-region', body(12, paragraphs(1))],
  ['a long section', 'collapse-region', body(12, paragraphs(16))],
  ['a fold inside a section', 'collapse-region', body(8, paragraphs(1))],
  ['what a screen adds', 'collapse-animated', body(0, paragraphs(6))],
];

test.describe('R-UI-067 a region that opens shows its content down to its lower edge', () => {
  for (const [name, kind, content] of FOLDS) {
    test(`R-UI-067 ${name}, stopped at a quarter of its motion, ends in its text and not in empty room`, async ({ page }) => {
      await page.emulateMedia({ reducedMotion: 'no-preference' });
      await page.setContent(
        `<!doctype html><html lang="en"><head><style>${css}</style></head><body><main style="inline-size: 480px">` +
          `<div id="fold" class="${kind}">${content}</div></main></body></html>`,
      );
      const found = await page.evaluate(async (kind) => {
        const fold = document.getElementById('fold')!;
        const whole = fold.firstElementChild!.scrollHeight;
        fold.getBoundingClientRect();
        fold.classList.add(kind === 'collapse-region' ? 'open' : 'collapse-in');
        const motion = fold.getAnimations({ subtree: true });
        for (const a of motion) a.pause();
        for (const a of motion) a.currentTime = 50;
        const box = fold.getBoundingClientRect();
        const line = parseFloat(getComputedStyle(fold.querySelector('p')!).lineHeight);
        // The lowest point of the region at which a pointer meets the text.
        let empty = 0;
        while (empty < box.height && !document.elementFromPoint(box.left + 40, box.bottom - 0.5 - empty)?.closest('p')) empty++;
        return { motion: motion.length, whole, height: box.height, line, empty };
      }, kind);
      expect(found.motion, 'nothing moves').toBeGreaterThan(0);
      expect(found.height, 'the region stands in the middle of its motion').toBeGreaterThan(8);
      expect(found.height, 'the region stands in the middle of its motion').toBeLessThan(found.whole / 2);
      expect(found.empty, `empty room below the text of a region of ${found.height} px`).toBeLessThanOrEqual(found.line);
    });
  }

  test('R-UI-067 an open region cuts nothing off, and with reduced motion it stands open at once', async ({ page }) => {
    for (const reducedMotion of ['no-preference', 'reduce'] as const) {
      await page.emulateMedia({ reducedMotion });
      await page.setContent(`<!doctype html><html lang="en"><head><style>${css}</style></head><body><div id="fold" class="collapse-region">${body(12, paragraphs(1))}</div></body></html>`);
      const at = await page.evaluate(async () => {
        const fold = document.getElementById('fold')!;
        const look = () => ({ height: fold.offsetHeight, overflow: [fold, fold.firstElementChild!].map((e) => getComputedStyle(e).overflow) });
        const closed = look().height;
        fold.classList.add('open');
        fold.getBoundingClientRect();
        for (const a of fold.getAnimations({ subtree: true })) if (Number(a.effect!.getComputedTiming().endTime) > 0) a.finish();
        await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
        return { closed, open: look(), whole: fold.firstElementChild!.scrollHeight };
      });
      expect(at).toEqual({ closed: 0, open: { height: at.whole, overflow: ['visible', 'visible'] }, whole: at.whole });
      expect(at.whole).toBeGreaterThan(12);
    }
  });
});
