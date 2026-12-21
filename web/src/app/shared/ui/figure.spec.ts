import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { expectAccessible, settle } from '../../testing/screen';
import { Count, CountPill, Figure, FigureText, NamedCount } from './figure';
import { Disclosure } from './disclosure';
import { PageHeader } from './page-header';

@Component({
  imports: [FigureText, CountPill],
  template: `
    <p class="alone">Layers <quader-figure [figure]="size" /></p>
    <h2 class="heading">Members <quader-count [count]="members()" /></h2>
    <button type="button" class="control">Queued <quader-count [count]="queued" /></button>
  `,
})
class Host {
  readonly size: Figure = { text: '3.4 MiB', tip: 'Size of the file: 3.4 MiB' };
  readonly members = signal<Count>({ value: 1234, tip: '1,234 members of this project' });
  readonly queued: Count = { value: 3, tip: '3 downloads in this state' };
}

@Component({
  imports: [PageHeader, Disclosure],
  template: `
    <quader-page-header heading="Upstream registries" [counts]="counts" />
    <quader-disclosure heading="Tokens" [level]="3" [count]="tokens"><p>Two tokens.</p></quader-disclosure>
  `,
})
class Counted {
  readonly counts: readonly NamedCount[] = [
    { value: 22, noun: 'formats' },
    { value: 50, noun: 'central registries' },
  ];
  readonly tokens: Count = { value: 2, tip: '2 tokens of this account' };
}

const descriptionOf = (el: Element): string =>
  (el.getAttribute('aria-describedby') ?? '')
    .split(' ')
    .map((id) => document.getElementById(id)?.textContent ?? '')
    .join(' ');

describe('A number that says what it is', () => {
  async function render<T>(type: new () => T) {
    await TestBed.configureTestingModule({ imports: [type] }).compileComponents();
    const fixture = TestBed.createComponent(type);
    document.body.appendChild(fixture.nativeElement);
    await settle(fixture);
    return { fixture, root: fixture.nativeElement as HTMLElement };
  }

  it('R-UI-300 a figure by itself is a tab stop described by its sentence; a count is the pill, grouped as the reader reads it', async () => {
    const { root } = await render(Host);
    const alone = root.querySelector<HTMLElement>('.alone .figure')!;
    expect(alone.textContent).toBe('3.4 MiB');
    expect(alone.getAttribute('tabindex')).toBe('0');
    expect(descriptionOf(alone)).toBe('Size of the file: 3.4 MiB');
    expect(alone.classList.contains('badge')).toBe(false);
    const pill = root.querySelector<HTMLElement>('.heading .figure')!;
    expect(pill.textContent).toBe('1,234');
    expect([...pill.classList]).toEqual(expect.arrayContaining(['badge', 'heading-count']));
    expect(pill.getAttribute('translate')).toBe('no');
    expect(descriptionOf(pill)).toBe('1,234 members of this project');
    await expectAccessible(root);
  });

  it('R-UI-300 a count inside a control is no tab stop: the control is described by its sentence, and its keyboard focus shows it', async () => {
    const { fixture, root } = await render(Host);
    const control = root.querySelector<HTMLButtonElement>('.control')!;
    const pill = control.querySelector<HTMLElement>('.figure')!;
    expect(pill.hasAttribute('tabindex')).toBe(false);
    expect(pill.hasAttribute('aria-describedby')).toBe(false);
    expect(descriptionOf(control)).toBe('3 downloads in this state');
    control.focus();
    control.dispatchEvent(new Event('focus'));
    await settle(fixture);
    expect(document.querySelector('quader-tooltip')?.textContent).toBe('3 downloads in this state');
    control.dispatchEvent(new Event('blur'));
    await settle(fixture);
    expect(document.querySelector('quader-tooltip')).toBeNull();
    // A press with the pointer does what the control does and shows nothing.
    control.dispatchEvent(new Event('pointerdown'));
    control.dispatchEvent(new Event('focus'));
    await settle(fixture);
    expect(document.querySelector('quader-tooltip')).toBeNull();
  });

  it('R-UI-300 a header with more than one count names each by its word, and a section heading takes its count with its sentence', async () => {
    const { root } = await render(Counted);
    const counts = [...root.querySelectorAll('.page-header-counts .badge')].map((b) => b.textContent);
    expect(counts).toEqual(['22\u00a0formats', '50\u00a0central registries']);
    expect(root.querySelector('h1')!.textContent).toBe('Upstream registries');
    const toggle = root.querySelector<HTMLElement>('quader-disclosure button')!;
    expect(toggle.querySelector('.heading-count')?.textContent).toBe('2');
    expect(descriptionOf(toggle)).toBe('2 tokens of this account');
    await expectAccessible(root);
  });
});
