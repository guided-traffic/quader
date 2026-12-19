import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { seriousViolations } from '../../testing/axe';
import { settle } from '../../testing/screen';
import { TabContent, TabGroup, TabPage } from './tabs';

@Component({
  imports: [TabGroup, TabPage, TabContent],
  template: `
    <quader-tab-group [selectedIndex]="index()" (selectedIndexChange)="index.set($event)">
      <quader-tab label="General"><p>general body</p></quader-tab>
      <quader-tab label="Access"><ng-template quaderTabContent><p>access body</p></ng-template></quader-tab>
      @if (extra()) {
        <quader-tab label="Extra"><p>extra body</p></quader-tab>
      }
    </quader-tab-group>
  `,
})
class Host {
  readonly index = signal(0);
  readonly extra = signal(true);
}

@Component({
  imports: [TabGroup, TabPage],
  template: `
    <div [class.hung-below]="below()">
      <quader-tab-group [keepAll]="true">
        <quader-tab label="One line"><p>one</p></quader-tab>
        <quader-tab label="Three lines"><p>one</p><p>two</p><p>three</p></quader-tab>
      </quader-tab-group>
    </div>
  `,
})
class StackedHost {
  readonly below = signal(false);
}

async function render() {
  await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
  const fixture = TestBed.createComponent(Host);
  document.body.appendChild(fixture.nativeElement);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const tabs = () => [...root.querySelectorAll<HTMLElement>('[role="tab"]')];
  return { fixture, root, tabs, host: fixture.componentInstance };
}

describe('Quader tabs', () => {
  it('R-UI-044 is a tablist with the selected tab named for its panel, and passes axe', async () => {
    const { root, tabs } = await render();
    expect(root.querySelector('[role="tablist"]')).toBeTruthy();
    expect(tabs().map((t) => t.textContent?.trim())).toEqual(['General', 'Access', 'Extra']);
    expect(tabs().map((t) => t.getAttribute('aria-selected'))).toEqual(['true', 'false', 'false']);
    const panel = root.querySelector('[role="tabpanel"]:not([inert])')!;
    expect(panel.textContent).toContain('general body');
    expect(panel.getAttribute('aria-labelledby')).toBe(tabs()[0]!.id);
    // Every tab names its panel; the panels of the others are inert and empty.
    const panels = [...root.querySelectorAll('[role="tabpanel"]')];
    expect(tabs().map((t) => t.getAttribute('aria-controls'))).toEqual(panels.map((p) => p.id));
    expect(panels.map((p) => [p.hasAttribute('inert'), p.textContent?.trim()])).toEqual([[false, 'general body'], [true, ''], [true, '']]);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-044 the tabs directive finds nothing to warn about: a panel for every tab, each with its content directive', async () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    try {
      const { fixture, tabs, host } = await render();
      tabs()[1]!.click();
      await settle(fixture);
      host.extra.set(false);
      await settle(fixture);
      expect(warn.mock.calls.map((c) => String(c[0]))).toEqual([]);
    } finally {
      warn.mockRestore();
    }
  });

  it('a click selects a tab and only its content is in the page; the lazy content appears with it', async () => {
    const { fixture, root, tabs, host } = await render();
    tabs()[1]!.click();
    await settle(fixture);
    expect(host.index()).toBe(1);
    expect(root.textContent).toContain('access body');
    expect(root.textContent).not.toContain('general body');
    tabs()[0]!.click();
    await settle(fixture);
    expect(root.textContent).not.toContain('access body');
  });

  it('the arrow keys move between the tabs, with a single tab stop', async () => {
    const { fixture, tabs, host } = await render();
    expect(tabs().map((t) => t.tabIndex)).toEqual([0, -1, -1]);
    tabs()[0]!.focus();
    tabs()[0]!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
    await settle(fixture);
    expect(host.index()).toBe(1);
    expect(document.activeElement).toBe(tabs()[1]);
  });

  it('a selected index past the last tab shows the last one', async () => {
    const { fixture, tabs, host } = await render();
    host.index.set(9);
    await settle(fixture);
    expect(tabs().map((t) => t.getAttribute('aria-selected'))).toEqual(['false', 'false', 'true']);
  });

  it('R-UI-009 keepAll stacks every tab, hidden, so the group is as tall as the tallest; hung below its control only the shown tab takes room', async () => {
    await TestBed.configureTestingModule({ imports: [StackedHost] }).compileComponents();
    const fixture = TestBed.createComponent(StackedHost);
    document.body.appendChild(fixture.nativeElement);
    await settle(fixture);
    const root = fixture.nativeElement as HTMLElement;
    const hidden = () => [...root.querySelectorAll<HTMLElement>('[role="tabpanel"][inert]')];
    expect(hidden().map((p) => p.textContent?.replace(/\s+/g, ''))).toEqual(['onetwothree']);
    expect(hidden().map((p) => [getComputedStyle(p).visibility, getComputedStyle(p).display])).toEqual([['hidden', 'block']]);
    fixture.componentInstance.below.set(true);
    await settle(fixture);
    expect(hidden().map((p) => getComputedStyle(p).display)).toEqual(['none']);
    const shown = root.querySelector<HTMLElement>('[role="tabpanel"]:not([inert])')!;
    expect(getComputedStyle(shown).display).not.toBe('none');
  });
});
