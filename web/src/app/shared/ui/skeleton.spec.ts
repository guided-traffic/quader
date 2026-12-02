import { Component } from '@angular/core';
import { spokenText } from '../../testing/axe';
import { renderScreen, text } from '../../testing/screen';
import { Skeleton } from './skeleton';

@Component({
  imports: [Skeleton],
  template: `
    <div class="region" aria-busy="true">
      <quader-skeleton class="first">Loading the command.</quader-skeleton>
      <quader-skeleton class="second" width="22rem" height="1rem" />
    </div>
  `,
})
class Bars {}

describe('quader-skeleton (R-UI-217)', () => {
  it("R-UI-217 a bar takes the size of what it stands for: the place's width and a control's height by default, else the ones given", async () => {
    const r = await renderScreen(Bars);
    const first = r.root.querySelector<HTMLElement>('quader-skeleton.first')!;
    const second = r.root.querySelector<HTMLElement>('quader-skeleton.second')!;
    expect([first.style.inlineSize, first.style.blockSize]).toEqual(['100%', 'var(--quader-control-height)']);
    expect([second.style.inlineSize, second.style.blockSize]).toEqual(['22rem', '1rem']);
  });

  it('R-UI-217 its sentence is for assistive technology alone, as a status; a bar without one says nothing', async () => {
    const r = await renderScreen(Bars);
    const sentence = r.root.querySelector('quader-skeleton.first .visually-hidden[role="status"]')!;
    expect(text(sentence)).toBe('Loading the command.');
    expect(spokenText(r.root.querySelector('quader-skeleton.second')!)).toBe('');
  });

  it('R-UI-217 it pulses in the token colour, and stands still under prefers-reduced-motion', async () => {
    await renderScreen(Bars);
    const css = [...document.querySelectorAll('style')].map((s) => s.textContent ?? '').find((t) => t.includes('quader-skeleton-pulse')) ?? '';
    expect(css).toContain('var(--quader-skeleton)');
    expect(css.replace(/\s+/g, ' ')).toMatch(/@media \(prefers-reduced-motion: ?reduce\) ?\{ ?\[?[^{]*\{ ?animation: ?none;?/);
  });
});
