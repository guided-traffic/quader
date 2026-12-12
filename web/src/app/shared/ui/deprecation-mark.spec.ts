import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { DeprecationLike, DeprecationMark, YankLike } from './deprecation-mark';

@Component({
  imports: [DeprecationMark],
  template: `<p><quader-deprecation-mark [deprecation]="deprecation()" [yanked]="yanked()" [unlisted]="unlisted()" /></p>`,
})
class Host {
  readonly deprecation = signal<DeprecationLike | boolean | null>(null);
  readonly yanked = signal<YankLike | boolean | null>(null);
  readonly unlisted = signal(false);
}

describe('The mark of a deprecated or unlisted version (R-API-085)', () => {
  function render(deprecation: DeprecationLike | boolean | null, unlisted = false, yanked: YankLike | boolean | null = null): HTMLElement {
    const fixture = TestBed.createComponent(Host);
    fixture.componentInstance.deprecation.set(deprecation);
    fixture.componentInstance.yanked.set(yanked);
    fixture.componentInstance.unlisted.set(unlisted);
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

  it('R-API-085 a yanked, deprecated and unlisted version carries the three marks in that order', () => {
    const marks = [...render({ scope: 'version' }, true, true).querySelectorAll('[data-testid]')].map((e) => e.getAttribute('data-testid'));
    expect(marks).toEqual(['deprecated-mark', 'yanked-mark', 'unlisted-mark']);
  });
});
