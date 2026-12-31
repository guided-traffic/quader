import german from '../../../locale/messages.de.xlf' with { loader: 'text' };
import { clearTranslations, loadTranslations } from '@angular/localize';
import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { onTestFinished } from 'vitest';
import { DeprecationLike, DeprecationMark, UpstreamGoneLike, YankLike, deprecatedWord, upstreamGoneTitle, yankedWord } from './deprecation-mark';

@Component({
  imports: [DeprecationMark],
  template: `<p>
    <quader-deprecation-mark [format]="format()" [deprecation]="deprecation()" [yanked]="yanked()" [unlisted]="unlisted()" [upstreamGone]="upstreamGone()" [yankedOf]="yankedOf()" />
  </p>`,
})
class Host {
  readonly format = signal('npm');
  readonly deprecation = signal<DeprecationLike | boolean | null>(null);
  readonly yanked = signal<YankLike | boolean | null>(null);
  readonly unlisted = signal(false);
  readonly upstreamGone = signal<UpstreamGoneLike | null>(null);
  readonly yankedOf = signal<'version' | 'file'>('version');
}

describe('The mark of a deprecated or unlisted version (R-API-085)', () => {
  function render(
    deprecation: DeprecationLike | boolean | null,
    unlisted = false,
    yanked: YankLike | boolean | null = null,
    upstreamGone: UpstreamGoneLike | null = null,
    format = 'npm',
    yankedOf: 'version' | 'file' = 'version',
  ): HTMLElement {
    const fixture = TestBed.createComponent(Host);
    fixture.componentInstance.yankedOf.set(yankedOf);
    fixture.componentInstance.format.set(format);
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

  it("R-COMPOSER-025 a Composer package's deprecation says Abandoned, the word of its page; every other format's says Deprecated", () => {
    const badge = render({ scope: 'package' }, false, null, null, 'composer').querySelector('[data-testid="deprecated-mark"]')!;
    expect(badge.textContent).toContain('Abandoned');
    expect(badge.textContent).not.toContain('Deprecated');
    expect(badge.classList).toContain('warn');
    // The word of the version page's banner of each format that deprecates (R-API-085): Composer and pub have one of their own.
    expect(['npm', 'nuget', 'ansible', 'helm', 'go', 'composer', 'pub', '', null].map(deprecatedWord)).toEqual([
      'Deprecated', 'Deprecated', 'Deprecated', 'Deprecated', 'Deprecated', 'Abandoned', 'Discontinued', 'Deprecated', 'Deprecated',
    ]);
    expect(render(null, false, true, null, 'cargo').querySelector('[data-testid="yanked-mark"]')?.textContent).toContain('Yanked');
  });

  it("R-PUB-026 a pub package is Discontinued and a version of it Retracted, pub's words, with what a retraction does as the title", () => {
    const root = render({ scope: 'package' }, false, true, null, 'pub');
    expect(root.querySelector('[data-testid="deprecated-mark"]')?.textContent).toContain('Discontinued');
    const retracted = root.querySelector('[data-testid="yanked-mark"]')!;
    expect(retracted.textContent).toContain('Retracted');
    expect(retracted.getAttribute('title')).toContain('lock file');
    expect(['pypi', 'cargo', 'go', 'pub', '', null].map(yankedWord)).toEqual(['Yanked', 'Yanked', 'Retracted', 'Retracted', 'Yanked', 'Yanked']);
  });

  it("R-HEX-014 a Hex release is Retired, Mix's word, with what a retirement does as the title", () => {
    const retired = render(null, false, true, null, 'hex').querySelector('[data-testid="yanked-mark"]')!;
    expect(retired.textContent).toContain('Retired');
    expect(retired.getAttribute('title')).toBe('Still installed; Mix warns of it.');
    expect(yankedWord('hex')).toBe('Retired');
  });

  it("R-GO-009 a Go module's retracted version is Retracted, the go command's word, in German Zurückgezogen", () => {
    const go = render(null, false, { reason: 'Published by mistake.' }, null, 'go').querySelector('[data-testid="yanked-mark"]')!;
    expect(go.textContent).toContain('Retracted');
    expect(go.textContent).not.toContain('Yanked');
    expect(go.getAttribute('title')).toBe('Published by mistake.');
    loadTranslations({ 'mark.retracted': /<unit id="mark\.retracted">[\s\S]*?<target>([^<]*)<\/target>/.exec(german)![1]! });
    onTestFinished(() => clearTranslations());
    expect(yankedWord('go')).toBe('Zurückgezogen');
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

  it("R-GEMS-024 a yanked file's mark says what the yank does to a file, as its title and its accessible name; a version's has its word alone", () => {
    const file = render(null, false, true, null, 'rubygems', 'file').querySelector('[data-testid="yanked-mark"]')!;
    const said = 'Yanked: new installations do not pick this file; it can still be downloaded.';
    expect([file.getAttribute('title'), file.getAttribute('role'), file.getAttribute('aria-label')]).toEqual([said, 'img', said]);
    const version = render(null, false, true, null, 'rubygems').querySelector('[data-testid="yanked-mark"]')!;
    expect([version.getAttribute('role'), version.getAttribute('aria-label')]).toEqual([null, null]);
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

  it('R-REPO-079 the mark of a revision its upstream no longer lists names the revision in its title, the version\'s mark the version', () => {
    expect(upstreamGoneTitle('2026-12-14T09:30:00Z', 'revision')).toContain('no longer offers this revision; it keeps serving its stored copy.');
    expect(upstreamGoneTitle('2026-12-14T09:30:00Z')).toContain('no longer offers this version;');
  });

  it('R-API-085 a yanked, deprecated and unlisted version carries the three marks in that order', () => {
    const marks = [...render({ scope: 'version' }, true, true).querySelectorAll('[data-testid]')].map((e) => e.getAttribute('data-testid'));
    expect(marks).toEqual(['deprecated-mark', 'yanked-mark', 'unlisted-mark']);
  });
});
