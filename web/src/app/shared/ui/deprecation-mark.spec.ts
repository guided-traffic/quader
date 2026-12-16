import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { DeprecationLike, DeprecationMark, UpstreamGoneLike, YankLike } from './deprecation-mark';

@Component({
  imports: [DeprecationMark],
  template: `<p>
    <quader-deprecation-mark [deprecation]="deprecation()" [yanked]="yanked()" [unlisted]="unlisted()" [upstreamGone]="upstreamGone()" />
  </p>`,
})
class Host {
  readonly deprecation = signal<DeprecationLike | boolean | null>(null);
  readonly yanked = signal<YankLike | boolean | null>(null);
  readonly unlisted = signal(false);
  readonly upstreamGone = signal<UpstreamGoneLike | null>(null);
}

describe('The mark of a deprecated or unlisted version (R-API-085)', () => {
  function render(
    deprecation: DeprecationLike | boolean | null,
    unlisted = false,
    yanked: YankLike | boolean | null = null,
    upstreamGone: UpstreamGoneLike | null = null,
  ): HTMLElement {
    const fixture = TestBed.createComponent(Host);
    fixture.componentInstance.deprecation.set(deprecation);
    fixture.componentInstance.yanked.set(yanked);
    fixture.componentInstance.unlisted.set(unlisted);
    fixture.componentInstance.upstreamGone.set(upstreamGone);
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  it('R-API-085 says Deprecated as a warning badge with the message as its title, as text', () => {
    const root = render({ scope: 'version', message: 'Use <b>2.0</b> instead' });
    const badge = root.querySelector('[data-testid="deprecated-mark"]')!;
    expect(badge.classList).toContain('warn');
    expect(badge.textContent?.trim()).toContain('Deprecated');
    expect(badge.getAttribute('title')).toBe('Use <b>2.0</b> instead');
    expect(root.querySelector('b')).toBeNull();
  });

  it('R-API-085 a list that knows only that there is one marks it without a title; nothing for none', () => {
    expect(render(true).querySelector('[data-testid="deprecated-mark"]')?.getAttribute('title')).toBeNull();
    expect(render(null).textContent?.trim()).toBe('');
  });

  it('R-NUGET-036 Unlisted is a mark of its own word, never a deprecation, and both stand together', () => {
    const root = render({ scope: 'version' }, true);
    expect(root.querySelector('[data-testid="unlisted-mark"]')?.textContent).toContain('Unlisted');
    expect(root.querySelector('[data-testid="unlisted-mark"]')?.classList).not.toContain('warn');
    expect(render(null, true).querySelector('[data-testid="deprecated-mark"]')).toBeNull();
  });

  it('R-API-085 Yanked is a warning badge of its own word with the reason as its title, as text; without a reason it says what a yank does', () => {
    const root = render(null, false, { reason: 'Breaks <i>imports</i> on 3.13' });
    const badge = root.querySelector('[data-testid="yanked-mark"]')!;
    expect(badge.classList).toContain('warn');
    expect(badge.textContent?.trim()).toContain('Yanked');
    expect(badge.getAttribute('title')).toBe('Breaks <i>imports</i> on 3.13');
    expect(root.querySelector('i')).toBeNull();
    expect(root.querySelector('[data-testid="deprecated-mark"]')).toBeNull();
    expect(render(null, false, { reason: '' }).querySelector('[data-testid="yanked-mark"]')?.getAttribute('title')).toContain('exactly this version');
  });

  it('R-REPO-079 a version its upstream no longer offers is a plain mark of its own words, its title the date Quader learned it and that the copy stays served', () => {
    const root = render(null, false, null, { at: '2026-12-14T09:30:00Z' });
    const badge = root.querySelector('[data-testid="upstream-gone-mark"]')!;
    expect(badge.textContent?.trim()).toContain('No longer upstream');
    expect(badge.classList).not.toContain('warn');
    const title = badge.getAttribute('title') ?? '';
    expect(title).toContain('2026');
    expect(title).toContain('stored copy');
    expect(render(null).querySelector('[data-testid="upstream-gone-mark"]')).toBeNull();
  });

  it('R-API-085 a yanked, deprecated and unlisted version carries the three marks in that order', () => {
    const marks = [...render({ scope: 'version' }, true, true).querySelectorAll('[data-testid]')].map((e) => e.getAttribute('data-testid'));
    expect(marks).toEqual(['deprecated-mark', 'yanked-mark', 'unlisted-mark']);
  });
});
