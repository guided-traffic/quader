import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { expectAccessible, settle } from '../../testing/screen';
import { EmptyState } from './empty-state';
import { PageHeader } from './page-header';

@Component({
  imports: [PageHeader, EmptyState],
  template: `
    <quader-page-header heading="npm-internal" [name]="true" description="Packages built by the web team." [addresses]="addresses">
      <span meta class="badge">npm</span>
      <a actions class="btn btn-confirm" href="#setup">Set up client</a>
    </quader-page-header>
    <quader-empty-state text="This repository holds no packages yet."><a class="btn btn-confirm" href="#setup">Set up client</a></quader-empty-state>
  `,
})
class Host {
  readonly addresses = ['https://quader.example.net/api/npm/web/npm-internal/'];
}

describe('Page header and empty state', () => {
  it('R-UI-067 the header names the object in the h1, says what it is, shows its address and puts its actions at the right end', async () => {
    await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
    const fixture = TestBed.createComponent(Host);
    await settle(fixture);
    const root = fixture.nativeElement as HTMLElement;
    const h1 = root.querySelector('h1')!;
    expect(h1.textContent?.trim()).toBe('npm-internal');
    expect(h1.getAttribute('translate')).toBe('no');
    expect(h1.getAttribute('tabindex')).toBe('-1');
    expect(root.querySelector('.page-header-description')?.textContent).toBe('Packages built by the web team.');
    expect(root.querySelector('.page-header-main .badge')?.textContent).toBe('npm');
    expect(root.querySelector<HTMLInputElement>('.page-header-main quader-address-field input')?.value).toBe(
      'https://quader.example.net/api/npm/web/npm-internal/',
    );
    expect(root.querySelector('.page-header-actions a')?.textContent).toBe('Set up client');
    expect(root.querySelector('quader-empty-state .empty-state-text')?.textContent).toBe('This repository holds no packages yet.');
    expect(root.querySelector('quader-empty-state a.btn')).toBeTruthy();
    await expectAccessible(root);
  });

  it('R-UI-142 R-UI-300 a list page shows its number of entries as a badge after the heading, with what it counts', async () => {
    @Component({
      imports: [PageHeader],
      template: `<quader-page-header heading="Members" [count]="members" /><quader-page-header heading="Groups" />`,
    })
    class Counted {
      readonly members = { value: 2, tip: '2 members of this project' };
    }
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({ imports: [Counted] }).compileComponents();
    const fixture = TestBed.createComponent(Counted);
    await settle(fixture);
    const [members, groups] = [...(fixture.nativeElement as HTMLElement).querySelectorAll('h1')];
    expect(members!.textContent).toBe('Members 2');
    const badge = members!.querySelector('.badge.heading-count')!;
    expect(badge.textContent).toBe('2');
    expect(document.getElementById(badge.getAttribute('aria-describedby')!)?.textContent).toBe('2 members of this project');
    expect(groups!.textContent).toBe('Groups');
    expect(groups!.querySelector('.badge')).toBeNull();
  });

  it('the actions wrap under the name where the header is narrow, as one row of buttons; no rule of a client row is left', async () => {
    await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
    const fixture = TestBed.createComponent(Host);
    await settle(fixture);
    // The test environment lays nothing out; what it can check is the rules that ship with the component. The renders of the
    // repository pages at 390 px are the look.
    const css = [...document.querySelectorAll('style')].map((s) => s.textContent ?? '').join('\n');
    expect(css).toMatch(/quader-page-header \.page-header-row\s*\{[^}]*flex-wrap: wrap/);
    expect(css).toMatch(/quader-page-header \.page-header-actions\s*\{[^}]*flex-wrap: wrap/);
    expect(css).not.toContain('client-row');
  });

  it('R-UI-171 a name in the heading breaks after its slashes, colons, dots, hyphens and underscores, and the version after it stays whole', async () => {
    @Component({
      imports: [PageHeader],
      template: `<quader-page-header heading="@acme/payments.ledger_tools 1.10.2" [name]="true" version="1.10.2" />
        <quader-page-header heading="Members" />`,
    })
    class Named {}
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({ imports: [Named] }).compileComponents();
    const fixture = TestBed.createComponent(Named);
    await settle(fixture);
    const [named, noun] = [...(fixture.nativeElement as HTMLElement).querySelectorAll('h1')];
    // The accessible name is the heading as written: the places to break are <wbr>, not spaces.
    expect(named!.textContent).toBe('@acme/payments.ledger_tools 1.10.2');
    const name = named!.querySelector('.page-header-name')!;
    const pieces = [...name.childNodes].filter((n) => n.nodeType === Node.TEXT_NODE && n.textContent!.trim() !== '').map((n) => n.textContent);
    expect(pieces).toEqual(['@acme/', 'payments.', 'ledger_', 'tools']);
    expect(name.querySelectorAll(':scope > wbr').length).toBe(4);
    expect(named!.querySelector('quader-version-text')?.textContent).toBe('1.10.2');
    expect(named!.querySelector('quader-version-text wbr')).toBeNull();
    expect(noun!.querySelector('wbr')).toBeNull();
    expect(noun!.textContent).toBe('Members');
  });

  it('R-UI-171 a name longer than the heading shows offers Show the whole name and its copy action, its version outside the cut; another name starts cut again', async () => {
    @Component({
      imports: [PageHeader],
      template: `<quader-page-header [heading]="name() + ' 1.10.2'" [name]="true" version="1.10.2" />`,
    })
    class Long {
      readonly name = signal('ledger'.repeat(40));
    }
    // jsdom lays nothing out: a name of more than 60 characters is higher than its lines once it is clamped.
    const scroll = vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(function (this: HTMLElement) {
      return this.classList.contains('page-header-name') ? this.textContent!.length : 0;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(function (this: HTMLElement) {
      if (!this.classList.contains('page-header-name')) return 0;
      return this.classList.contains('clamped') ? Math.min(60, this.textContent!.length) : this.textContent!.length;
    });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    try {
      TestBed.resetTestingModule();
      await TestBed.configureTestingModule({ imports: [Long] }).compileComponents();
      const fixture = TestBed.createComponent(Long);
      await settle(fixture);
      const root = fixture.nativeElement as HTMLElement;
      const h1 = root.querySelector('h1')!;
      const name = h1.querySelector('.page-header-name')!;
      const toggle = () => root.querySelector<HTMLButtonElement>('.page-header-whole button')!;
      expect(name.classList.contains('clamped')).toBe(true);
      // The heading is read whole, cut or not.
      expect(h1.textContent).toBe('ledger'.repeat(40) + ' 1.10.2');
      expect(name.querySelector('quader-version-text')).toBeNull();
      expect(toggle().textContent?.trim()).toBe('Show the whole name');
      expect(toggle().getAttribute('aria-expanded')).toBe('false');
      expect(toggle().getAttribute('aria-controls')).toBe(name.id);
      toggle().click();
      await settle(fixture);
      expect(name.classList.contains('clamped')).toBe(false);
      expect(toggle().textContent?.trim()).toBe('Show less');
      expect(toggle().getAttribute('aria-expanded')).toBe('true');
      const copy = root.querySelector<HTMLButtonElement>('.page-header-whole quader-copy-button button')!;
      expect(copy.getAttribute('aria-label')).toBe('Copy name');
      copy.click();
      await settle(fixture);
      expect(writeText).toHaveBeenCalledWith('ledger'.repeat(40));
      await expectAccessible(root);
      fixture.componentInstance.name.set('payments'.repeat(40));
      await settle(fixture);
      expect(name.classList.contains('clamped')).toBe(true);
      fixture.componentInstance.name.set('payments');
      await settle(fixture);
      expect(root.querySelector('.page-header-whole')).toBeNull();
      expect(name.classList.contains('cut')).toBe(false);
    } finally {
      scroll.mockRestore();
      client.mockRestore();
    }
  });
});
