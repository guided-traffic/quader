import { Component, input } from '@angular/core';
import { describe, expect, it } from 'vitest';
import { expectState, openInPage, stable } from '../../testing/states';
import { BreadcrumbStep } from './breadcrumb-step';
import { PageHeader } from './page-header';

/** The top of a version's page: the breadcrumb and the header, as the shell and the page draw them. */
@Component({
  selector: 'quader-named-page',
  imports: [BreadcrumbStep, PageHeader],
  template: `
    <nav class="breadcrumbs" aria-label="Breadcrumb">
      <ol>
        <li><quader-breadcrumb-step label="Packages" [commands]="['/packages']" /></li>
        <li><quader-breadcrumb-step [label]="name()" [literal]="true" [commands]="['/packages', 'long']" /></li>
        <li><quader-breadcrumb-step [label]="name()" [literal]="true" [current]="true" /></li>
      </ol>
    </nav>
    <quader-page-header [heading]="name() + ' 1.4.0'" [name]="true" version="1.4.0" description="Reads the ledger.">
      <button actions class="btn btn-confirm" type="button">Set up client</button>
    </quader-page-header>
  `,
})
class NamedPage {
  readonly name = input.required<string>();
}

/** A name of 1,024 characters without a mark to break after. */
const LONGEST = 'ledger'.repeat(171).slice(0, 1024);

async function opened(name: string) {
  const fixture = await openInPage(NamedPage, { name });
  await document.fonts.ready;
  await stable(fixture);
  return { fixture, root: fixture.nativeElement as HTMLElement };
}

/** The lines a name takes in the heading. */
function lines(root: HTMLElement): number {
  const name = root.querySelector('.page-header-name')!;
  return Math.round(name.getBoundingClientRect().height / parseFloat(getComputedStyle(name).lineHeight));
}

describe('a very long name in the breadcrumb and in the title (R-UI-171)', () => {
  it('R-UI-171 a name of 1,024 characters takes at most three lines of the title, four on a phone, and each step of the breadcrumb one line of its row', async () => {
    await expectState('page-header-long-name', async () => {
      const { root } = await opened(LONGEST);
      expect(lines(root)).toBe(window.innerWidth < 600 ? 4 : 3);
      expect([...root.querySelectorAll('.page-header-whole button')]).toHaveLength(2);
      // The version is no part of what is cut: it stands under the name.
      const name = root.querySelector('.page-header-name')!.getBoundingClientRect();
      expect(root.querySelector('h1 quader-version-text')!.getBoundingClientRect().top).toBeGreaterThanOrEqual(name.bottom - 1);
      const row = root.querySelector('nav.breadcrumbs ol')!.getBoundingClientRect();
      for (const label of root.querySelectorAll('.breadcrumb-label')) {
        const box = label.getBoundingClientRect();
        expect(box.right).toBeLessThanOrEqual(row.right + 1);
        expect(box.height).toBeLessThan(24);
      }
    });
  });

  it('R-UI-171 the whole name opens in place, and the breadcrumb says its whole label at the keyboard\'s focus inside the window', async () => {
    await expectState('page-header-whole-name', async () => {
      const { fixture, root } = await opened(LONGEST);
      root.querySelector<HTMLButtonElement>('.page-header-whole button')!.click();
      await stable(fixture);
      expect(lines(root)).toBeGreaterThan(4);
    });
    await expectState('breadcrumb-whole-label', async () => {
      const { fixture, root } = await opened('ledger-'.repeat(12) + 'reader');
      root.querySelector<HTMLElement>('nav.breadcrumbs a[translate="no"]')!.focus();
      await stable(fixture);
      if (!document.querySelector('quader-tooltip')) throw new Error('the tooltip did not open');
    });
  });

  it('R-UI-171 a name that fits stands on the line of its version, with no button and no tooltip', async () => {
    await expectState('page-header-short-name', async () => {
      const { root } = await opened('payments-ledger');
      expect(lines(root)).toBe(1);
      expect(root.querySelector('.page-header-whole')).toBeNull();
      const top = (s: string) => Math.round(root.querySelector(s)!.getBoundingClientRect().top);
      expect(Math.abs(top('.page-header-name') - top('h1 quader-version-text'))).toBeLessThan(6);
      expect(root.querySelector('nav.breadcrumbs [aria-describedby]')).toBeNull();
      expect(root.querySelector('nav.breadcrumbs [tabindex]')).toBeNull();
    });
  });
});
