import { Component, signal } from '@angular/core';
import { describe, expect, it } from 'vitest';
import { openInPage, quiet, stable } from '../../testing/states';
import { Checkbox } from './checkbox';
import { Disclosure } from './disclosure';

/** A section as the maintenance mode's of the general settings: two paragraphs, then the switch. */
@Component({
  selector: 'quader-disclosure-opening',
  imports: [Checkbox, Disclosure],
  template: `
    <quader-disclosure heading="Maintenance mode" hint="Refuse every write during a migration or an incident." [(expanded)]="open">
      <p>In read-only mode every write is refused with 503 and the message below, for example during a storage migration.</p>
      <p>Downloads, sign-in, creating and revoking tokens, and this switch keep working.</p>
      <quader-checkbox [checked]="on()" (checkedChange)="on.set($event)">Read-only maintenance mode</quader-checkbox>
    </quader-disclosure>
  `,
})
class DisclosureOpening {
  readonly open = signal(false);
  readonly on = signal(false);
}

/**
 * A fold that opens (R-UI-067, journey 19's failure of 2026-12-03): what is brought into view inside the region while it opens (a
 * focus, a tab into it, a test's click that scrolls its target into view first) does not move when the region has opened. Measured in
 * the states' browser with the app's stylesheet and its 200 ms of motion: a few hundred milliseconds, no stack.
 */
describe('a fold while it opens (R-UI-067)', () => {
  it('R-UI-067 a control scrolled into view in an opening region stays where it was when the region has opened', async () => {
    const fixture = await openInPage(DisclosureOpening);
    const host = fixture.nativeElement as HTMLElement;
    host.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await stable(fixture);
    const box = host.querySelector<HTMLInputElement>('input[type=checkbox]')!;
    // The region is still at the start of its animation: bringing the box into view must not scroll the region's clipping box,
    // which the animation then scrolls back while the region grows, moving the box under the pointer of a click.
    box.scrollIntoView({ block: 'nearest' });
    const clip = host.querySelector<HTMLElement>('.collapse-region > *')!;
    expect(clip.scrollTop, 'the clipping box of the opening region scrolled').toBe(0);
    // Measured from the region's top, so that a shift of the page above it (a font that arrives) does not count.
    const offset = () => box.getBoundingClientRect().top - clip.getBoundingClientRect().top;
    const before = offset();
    // The region has opened: its transition and the settle of its content have ended, and frames are painted.
    await quiet();
    expect(offset(), 'the box moved in its region while the region opened').toBeCloseTo(before, 0);
  });

  it('R-UI-067 a region its data opens has its whole height at once, and the viewer\'s press on the toggle slides it', async () => {
    const fixture = await openInPage(DisclosureOpening);
    const host = fixture.nativeElement as HTMLElement;
    const region = host.querySelector<HTMLElement>('.collapse-region')!;
    // What runs on the region, its content's settle and the chevron.
    const running = () => [region, region.firstElementChild!, host.querySelector('.chevron')!].flatMap((e) => e.getAnimations()).map((a) => (a as CSSTransition).transitionProperty);
    fixture.componentInstance.open.set(true);
    fixture.detectChanges();
    expect(running(), 'a motion the viewer did not ask for').toEqual([]);
    const whole = region.offsetHeight;
    expect(whole).toBeGreaterThan(50);
    expect(getComputedStyle(region.firstElementChild!).overflow).toBe('visible');
    const toggle = host.querySelector<HTMLButtonElement>('button[aria-expanded]')!;
    toggle.click();
    fixture.detectChanges();
    expect(running()).toEqual(expect.arrayContaining(['grid-template-rows', 'transform']));
    expect(region.offsetHeight, 'the closing region starts at its whole height').toBeGreaterThan(whole / 2);
    await quiet();
    expect(region.offsetHeight).toBe(0);
    toggle.click();
    fixture.detectChanges();
    expect(running()).toEqual(expect.arrayContaining(['grid-template-rows', 'transform']));
    expect(region.offsetHeight, 'the opening region starts closed').toBeLessThan(whole / 2);
    await quiet();
    expect(region.offsetHeight).toBe(whole);
  });
});
