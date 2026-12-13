import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { GrowArea } from './grow-area';

@Component({
  imports: [GrowArea],
  template: `
    <textarea id="grows" rows="3" quaderGrow [value]="text()"></textarea>
    <textarea id="fixed" rows="3" [quaderGrow]="false" [value]="text()"></textarea>
  `,
})
class Host {
  readonly text = signal('');
}

describe('A textarea that grows with its text (R-UI-215)', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it('R-UI-215 its height is its text wrapped at its width, at least its rows: bound, typed and at a new width; not laid out it waits', async () => {
    // jsdom has no layout: a line holds a tenth of the width in characters and is 20 px high, the rows' least is three lines, and a
    // stand-in observer hands a new width over, whose height is set in the frame after it.
    const observers: ResizeObserverCallback[] = [];
    const frames: FrameRequestCallback[] = [];
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => frames.push(callback));
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(callback: ResizeObserverCallback) {
          observers.push(callback);
        }
        readonly observe = vi.fn();
        readonly disconnect = vi.fn();
      },
    );
    let width = 200;
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(function (this: HTMLElement) {
      return this instanceof HTMLTextAreaElement ? width : 0;
    });
    vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(function (this: HTMLElement) {
      if (!(this instanceof HTMLTextAreaElement)) return 0;
      const perLine = width / 10;
      const lines = this.value.split('\n').reduce((n, l) => n + Math.max(1, Math.ceil(l.length / perLine)), 0);
      return Math.max(this.rows, lines) * 20;
    });

    await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const grows = root.querySelector<HTMLTextAreaElement>('#grows')!;
    const fixed = root.querySelector<HTMLTextAreaElement>('#fixed')!;
    expect(grows.classList).toContain('area-grow');
    expect(grows.style.blockSize).toBe('60px');

    // One entry of 50 characters is one line of text and three lines at 200 px: the wrapped lines count, not the line breaks.
    fixture.componentInstance.text.set('x'.repeat(50) + '\n' + 'y'.repeat(10) + '\n' + 'z');
    fixture.detectChanges();
    await fixture.whenStable();
    expect(grows.style.blockSize).toBe('100px');

    // Typed: the input event sizes it at once.
    grows.value = 'a\nb\nc\nd\ne\nf';
    grows.dispatchEvent(new Event('input'));
    expect(grows.style.blockSize).toBe('120px');

    // A narrower width wraps the lines anew.
    grows.value = 'x'.repeat(50);
    grows.dispatchEvent(new Event('input'));
    expect(grows.style.blockSize).toBe('60px');
    width = 100;
    for (const callback of observers) callback([], {} as ResizeObserver);
    expect(grows.style.blockSize).toBe('60px');
    for (const frame of frames.splice(0)) frame(0);
    expect(grows.style.blockSize).toBe('100px');

    // Not laid out (inside a section that shows nothing): it keeps what it had until it has a width.
    width = 0;
    grows.value = 'one\ntwo\nthree\nfour\nfive\nsix\nseven';
    grows.dispatchEvent(new Event('input'));
    expect(grows.style.blockSize).toBe('100px');

    // Off: neither the mark of the render check nor a height of its own.
    expect(fixed.classList).not.toContain('area-grow');
    expect(fixed.style.blockSize).toBe('');
  });
});
