import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ProgressBar } from './progress-bar';
import { barText, runningFigures, secondsLeft, shareText } from '../upstream-downloads/download-words';

// The progress bar of a transfer (Q-UI-2522) and the words of its figures (Q-UI-2523, R-UI-300). Unit tier, milliseconds.

@Component({
  imports: [ProgressBar],
  template: `<quader-progress-bar [value]="value()" [max]="max()" label="Progress of llama3 8b" [valueText]="text()" [tip]="text()" />`,
})
class Host {
  readonly value = signal(300);
  readonly max = signal<number | null>(1000);
  readonly text = signal('30% of 1000 B');
}

function render(): { host: Host; bar: () => HTMLProgressElement; draw: () => void } {
  const fixture = TestBed.createComponent(Host);
  fixture.detectChanges();
  const bar = (): HTMLProgressElement => fixture.nativeElement.querySelector('progress');
  return { host: fixture.componentInstance, bar, draw: () => fixture.detectChanges() };
}

describe('The progress bar of a transfer', () => {
  it('R-UI-211 R-CUR-018 with a total it shows the bytes against it, named and with its value in words; never more than the whole', () => {
    const { host, bar, draw } = render();
    expect(bar().getAttribute('value')).toBe('300');
    expect(bar().getAttribute('max')).toBe('1000');
    expect(bar().getAttribute('aria-label')).toBe('Progress of llama3 8b');
    expect(bar().getAttribute('aria-valuetext')).toBe('30% of 1000 B');
    // Reached on the keyboard, so its tooltip shows on focus; the tooltip describes it.
    expect(bar().tabIndex).toBe(0);
    expect(bar().getAttribute('aria-describedby')).toBeTruthy();
    host.value.set(1500);
    draw();
    expect(bar().getAttribute('value')).toBe('1000');
  });

  it('R-UI-211 R-CUR-018 without a total it is indeterminate: no value and no maximum', () => {
    const { host, bar, draw } = render();
    host.max.set(null);
    draw();
    expect(bar().hasAttribute('value')).toBe(false);
    expect(bar().hasAttribute('max')).toBe(false);
    expect(bar().matches(':indeterminate')).toBe(true);
  });
});

describe("A transfer's figures", () => {
  it('R-UI-300 each figure says what it is; the share is never 100% before the last byte; the time left needs the whole and a speed', () => {
    expect(shareText(999, 1000, 'en')).toBe('99%');
    expect(shareText(1000, 1000, 'en')).toBe('100%');
    expect(shareText(420, 1000, 'de')).toBe('42\u00a0%');
    expect(barText({ bytes: 512, total: 1024 })).toBe('50% of 1.0\u00a0KiB');
    expect(barText({ bytes: 512, total: null })).toBe('512\u00a0B so far; the whole size is not known yet');
    expect(secondsLeft({ bytes: 100, total: 1100, bytesPerSecond: 10, elapsedSeconds: 10 })).toBe(100);
    expect(secondsLeft({ bytes: 100, total: null, bytesPerSecond: 10, elapsedSeconds: 10 })).toBeNull();
    expect(secondsLeft({ bytes: 100, total: 1100, bytesPerSecond: null, elapsedSeconds: 10 })).toBeNull();
    const figures = runningFigures({ bytes: 12 * 1024 ** 3, total: 30 * 1024 ** 3, bytesPerSecond: 22 * 1024 ** 2, elapsedSeconds: 547 });
    expect(figures.map((f) => f.tip)).toEqual([
      'Downloaded so far: 12.0\u00a0GiB of 30.0\u00a0GiB',
      'Current speed: 22.0\u00a0MiB/s',
      'Running for 9\u00a0min 7\u00a0s',
      'About 13\u00a0min 58\u00a0s left at the current speed',
    ]);
    expect(figures.map((f) => f.text)).toEqual(['12.0\u00a0GiB of 30.0\u00a0GiB', '22.0\u00a0MiB/s', '9\u00a0min 7\u00a0s', 'about 13\u00a0min 58\u00a0s left']);
  });
});
