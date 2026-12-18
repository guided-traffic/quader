import { Component, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { expectAccessible, settle } from '../../../testing/screen';
import { ProviderTerms, ProviderTermsNote } from './provider-terms';

const anaconda: ProviderTerms = { url: 'https://www.anaconda.com/legal/terms/terms-of-service', note: 'anaconda', version: '2025-07-15' };

@Component({
  imports: [ProviderTermsNote],
  template: `<p>Anaconda main<quader-provider-terms [terms]="terms()" /></p>`,
})
class Host {
  readonly terms = signal<ProviderTerms>(anaconda);
}

describe("The mark of a provider's terms (R-REPO-062)", () => {
  async function render(): Promise<{ fixture: ComponentFixture<Host>; mark: HTMLAnchorElement }> {
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
    const fixture = TestBed.createComponent(Host);
    document.body.appendChild(fixture.nativeElement);
    await settle(fixture);
    return { fixture, mark: (fixture.nativeElement as HTMLElement).querySelector<HTMLAnchorElement>('[data-testid="provider-terms"]')! };
  }
  const bubble = (): Element | null => document.querySelector('quader-tooltip');

  it("R-REPO-062 the mark is a red exclamation mark that links to the terms in a new tab, named by the link and described by the note", async () => {
    const { fixture, mark } = await render();
    expect(mark.tagName).toBe('A');
    expect(mark.textContent?.trim()).toBe('priority_high');
    expect([...mark.classList]).toEqual(expect.arrayContaining(['material-icons', 'inline', 'bad']));
    expect(mark.getAttribute('href')).toBe(anaconda.url);
    expect(mark.target).toBe('_blank');
    expect(mark.rel).toBe('noopener noreferrer');
    expect(mark.getAttribute('aria-label')).toBe("Anaconda's terms of service");
    expect(document.getElementById(mark.getAttribute('aria-describedby')!)?.textContent).toBe(
      "Anaconda's terms of service require a paid plan for an organization of more than 200\u00a0employees and forbid a mirror or a proxy of this channel without Anaconda's authorization.",
    );
    await expectAccessible(fixture.nativeElement);
  });

  it('R-REPO-062 hover and keyboard focus show the note as the tooltip', async () => {
    const { fixture, mark } = await render();
    mark.dispatchEvent(new Event('mouseenter'));
    await settle(fixture);
    expect(bubble()?.textContent).toContain('more than 200\u00a0employees');
    mark.dispatchEvent(new Event('mouseleave'));
    mark.dispatchEvent(new Event('blur'));
    await settle(fixture);

    mark.focus();
    await settle(fixture);
    expect(bubble()?.textContent).toContain("without Anaconda's authorization");
    mark.blur();
    await settle(fixture);
    expect(bubble()).toBeNull();
  });

  it("R-REPO-062 a note this screen does not know keeps the link, named as the provider's terms, without a tooltip", async () => {
    const { fixture, mark } = await render();
    fixture.componentInstance.terms.set({ url: 'https://example.com/terms', note: 'other' as ProviderTerms['note'], version: '1' });
    await settle(fixture);
    expect(mark.getAttribute('href')).toBe('https://example.com/terms');
    expect(mark.getAttribute('aria-label')).toBe("The provider's terms");
    expect(mark.hasAttribute('aria-describedby')).toBe(false);
    mark.dispatchEvent(new Event('mouseenter'));
    await settle(fixture);
    expect(bubble()).toBeNull();
  });
});
