import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { seriousViolations } from '../../testing/axe';
import { RowDescription } from './row-description';

@Component({
  imports: [RowDescription],
  template: `
    <table>
      <tbody>
        <tr (click)="rowClicks = rowClicks + 1">
          <th scope="row">
            library/ubuntu
            <quader-row-description class="secondary" [text]="text()" of="library/ubuntu" />
          </th>
        </tr>
      </tbody>
    </table>
  `,
})
class Host {
  readonly text = signal(
    'The Ubuntu container image maintained by Canonical. Ubuntu is a Debian-based Linux operating system that runs from the desktop to the cloud.',
  );
  rowClicks = 0;
}

/**
 * jsdom lays nothing out: the clamped text's whole height and its two lines' height are what the browser would measure. `whole` is the
 * text's height without the clamp; a clamped text shows 32 px.
 */
function layout(whole: () => number): () => void {
  const scroll = vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(function (this: HTMLElement) {
    return this.classList.contains('text') ? whole() : 0;
  });
  const client = vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(function (this: HTMLElement) {
    if (!this.classList.contains('text')) return 0;
    return this.classList.contains('clamped') ? Math.min(32, whole()) : whole();
  });
  return () => {
    scroll.mockRestore();
    client.mockRestore();
  };
}

async function render() {
  await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
  const fixture = TestBed.createComponent(Host);
  fixture.detectChanges();
  await fixture.whenStable();
  const settle = async () => {
    fixture.detectChanges();
    await fixture.whenStable();
  };
  return { fixture, root: fixture.nativeElement as HTMLElement, settle };
}

describe('Row description', () => {
  it('R-UI-275 R-UI-292 a description cut at two lines offers Show more, named after its row, which opens it downward and closes it again, and its whole text is its title', async () => {
    const restore = layout(() => 64);
    try {
      const { fixture, root, settle } = await render();
      const text = root.querySelector<HTMLElement>('quader-row-description .text')!;
      expect(text.classList.contains('clamped')).toBe(true);
      expect(text.getAttribute('translate')).toBe('no');
      const toggle = root.querySelector<HTMLButtonElement>('quader-row-description button')!;
      expect(toggle).not.toBeNull();
      expect(toggle.textContent?.trim()).toBe('Show more');
      expect(toggle.getAttribute('aria-label')).toBe('Show more of the description of library/ubuntu');
      expect(toggle.getAttribute('aria-expanded')).toBe('false');
      expect(toggle.getAttribute('aria-controls')).toBe(text.id);
      // Cut, its whole text is its title, as every value cut with an ellipsis (R-UI-173); a list whose description is one line shows
      // the title alone (R-UI-292).
      expect(text.getAttribute('title')).toBe(fixture.componentInstance.text());
      // The measure is the text's own, the same open and closed: opening takes the clamp away and nothing else, so the row grows
      // downward and the column keeps its width.
      const measure = text.style.cssText;
      toggle.click();
      await settle();
      expect(text.classList.contains('clamped')).toBe(false);
      expect(text.style.cssText).toBe(measure);
      expect(toggle.textContent?.trim()).toBe('Show less');
      expect(toggle.getAttribute('aria-label')).toBe('Show less of the description of library/ubuntu');
      expect(toggle.getAttribute('aria-expanded')).toBe('true');
      expect(text.hasAttribute('title')).toBe(false);
      expect(root.querySelector('quader-row-description')!.classList.contains('open')).toBe(true);
      // The toggle is the description's alone: the row's own click (its other expander) is not reached.
      expect(fixture.componentInstance.rowClicks).toBe(0);
      expect(await seriousViolations(root)).toEqual([]);
      toggle.click();
      await settle();
      expect(text.classList.contains('clamped')).toBe(true);
      expect(toggle.textContent?.trim()).toBe('Show more');
    } finally {
      restore();
    }
  });

  it('R-UI-275 a description that fits its two lines shows no toggle, and one whose text grows past them shows it', async () => {
    let whole = 32;
    const restore = layout(() => whole);
    try {
      const { fixture, root, settle } = await render();
      expect(root.querySelector('quader-row-description button')).toBeNull();
      expect(root.querySelector('quader-row-description .text')!.hasAttribute('title')).toBe(false);
      // Measured, not guessed by the length: a longer text is cut only where its laid-out height says so.
      whole = 48;
      fixture.componentInstance.text.set(`${fixture.componentInstance.text()} Fast, secure and simple.`);
      await settle();
      await settle();
      expect(root.querySelector('quader-row-description button')?.textContent?.trim()).toBe('Show more');
    } finally {
      restore();
    }
  });

  it('R-UI-275 a web font that arrives after the text was drawn measures it again, though the width the observer sees stayed the same', async () => {
    // Where the text is as wide as its column (a phone's stacked list), the font's arrival changes its lines and not its width; the
    // `ready` of the moment it was drawn had resolved before the font's load began.
    const fonts = Object.assign(new EventTarget(), { ready: Promise.resolve() });
    const had = Object.getOwnPropertyDescriptor(document, 'fonts');
    Object.defineProperty(document, 'fonts', { configurable: true, value: fonts });
    let whole = 32;
    const restore = layout(() => whole);
    try {
      const { root, settle } = await render();
      expect(root.querySelector('quader-row-description button')).toBeNull();
      whole = 48;
      fonts.dispatchEvent(new Event('loadingdone'));
      await settle();
      expect(root.querySelector('quader-row-description button')?.textContent?.trim()).toBe('Show more');
    } finally {
      restore();
      if (had) Object.defineProperty(document, 'fonts', had);
      else delete (document as { fonts?: unknown }).fonts;
    }
  });
});
