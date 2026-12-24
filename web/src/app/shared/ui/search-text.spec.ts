import { LiveAnnouncer } from '@angular/cdk/a11y';
import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { seriousViolations } from '../../testing/axe';
import { ListHead } from './list-head';

@Component({
  imports: [ListHead],
  template: `<main><quader-list-head searchLabel="Filter things" [filters]="false" [searchMax]="max()" [search]="search()" (searchChange)="searched.push($event); search.set($event)" /></main>`,
})
class Host {
  readonly search = signal('');
  readonly max = signal<number | null>(256);
  readonly searched: string[] = [];
}

async function render() {
  await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
  const fixture = TestBed.createComponent(Host);
  const root = fixture.nativeElement as HTMLElement;
  document.body.appendChild(root);
  await fixture.whenStable();
  const announced: string[] = [];
  vi.spyOn(TestBed.inject(LiveAnnouncer), 'announce').mockImplementation(async (message) => void announced.push(String(message)));
  const field = root.querySelector('input')!;
  const enter = async (value: string, init: InputEventInit = {}): Promise<void> => {
    field.value = value;
    field.dispatchEvent(new InputEvent('input', { bubbles: true, ...init }));
    field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    await fixture.whenStable();
  };
  const hint = (): string => root.querySelector('quader-search-text-hint')!.textContent!.trim();
  return { fixture, root, host: fixture.componentInstance, field, enter, hint, announced };
}

/** A search text of a list and what the server takes of it (R-API-011): the shared head's field, which every list has. */
describe('The bound of a search field', () => {
  afterEach(() => document.body.replaceChildren());

  it('R-API-011 R-UI-100 a longer text is cut to 256 characters before it is searched, and one muted line describes the field with it', async () => {
    const { root, host, field, enter, hint, announced } = await render();
    await enter('a'.repeat(256));
    expect(host.searched).toEqual(['a'.repeat(256)]);
    expect(hint()).toBe('');
    expect(field.getAttribute('aria-describedby')).toBeNull();
    // Nothing of the hint is in the accessibility tree of a list whose text is whole.
    expect(root.querySelector('[role="note"], quader-search-text-hint[aria-label]')).toBeNull();

    await enter(`${'b'.repeat(255)} and more`);
    // Its last character is a space, which the list does not search for: the hint stands all the same.
    expect(host.searched.at(-1)).toBe('b'.repeat(255));
    expect(field.value).toBe(`${'b'.repeat(255)} `);
    expect(hint()).toBe('The text was cut to 256\u00a0characters, the most this search takes.');
    expect(document.getElementById(field.getAttribute('aria-describedby')!)!.textContent).toBe(hint());
    expect(root.querySelector('[role="note"]')!.getAttribute('aria-label')).toBe('Note on the search text');
    expect(announced).toEqual([hint()]);
    expect(field.getAttribute('aria-invalid')).toBeNull();
    expect(await seriousViolations(root)).toEqual([]);

    await enter('b'.repeat(200));
    expect(hint()).toBe('');
  });

  it('R-API-011 the field counts characters as the server does, an emoji as one, and drops a NUL', async () => {
    const { host, enter, hint } = await render();
    await enter('📦'.repeat(256));
    expect(host.searched).toEqual(['📦'.repeat(256)]);
    expect(hint()).toBe('');
    await enter('📦'.repeat(257));
    expect(hint()).not.toBe('');
    expect(host.search()).toBe('📦'.repeat(256));
    await enter('a\0b');
    expect(host.search()).toBe('ab');
    expect(hint()).toBe('');
  });

  it('R-API-011 the hint goes with the text it speaks of: a list that clears its filters shows none', async () => {
    const { fixture, host, field, enter, hint } = await render();
    await enter('c'.repeat(300));
    expect(hint()).not.toBe('');
    host.search.set('');
    await fixture.whenStable();
    expect(field.value).toBe('');
    expect(hint()).toBe('');
  });

  it('R-API-011 a text being composed is cut when the composition ends, and the list hears it then', async () => {
    const { fixture, host, field, hint } = await render();
    field.value = 'あ'.repeat(257);
    field.dispatchEvent(new InputEvent('input', { bubbles: true, isComposing: true }));
    await fixture.whenStable();
    expect(field.value).toHaveLength(257);
    field.dispatchEvent(new CompositionEvent('compositionend', { bubbles: true }));
    field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    await fixture.whenStable();
    expect(host.searched).toEqual(['あ'.repeat(256)]);
    expect(hint()).not.toBe('');
  });

  it('R-UI-100 a list that filters by a path takes a longer one', async () => {
    const { fixture, host, enter, hint } = await render();
    host.max.set(null);
    await fixture.whenStable();
    await enter('p/'.repeat(300));
    expect(host.searched).toEqual(['p/'.repeat(300)]);
    expect(hint()).toBe('');
  });
});
