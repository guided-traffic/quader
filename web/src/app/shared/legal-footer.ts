import { Component, DestroyRef, inject } from '@angular/core';
import { BannerStore } from '../core/banner-store';
import { LegalStore } from '../core/legal-store';
import { LegalBar } from './legal-bar';

/**
 * The footer of the main application (R-UI-226): the legal bar at the end of the content panel of every screen and at the end of every
 * screen that stands alone (sign-in, signed out), part of the page and never fixed, so the page keeps its one scrollbar (R-UI-215). It
 * always carries the support note of the owner's company, which no setting turns off, and the imprint and the privacy notice that have a
 * text; it stands from the first answer of the legal pages on (or their failure), so the bar does not grow by its links after it
 * appeared. It reads with the banner store, at its cadence: watching the banner is what starts the reads.
 */
@Component({
  selector: 'quader-legal-footer',
  imports: [LegalBar],
  template: `
    @if (legal.settled()) {
      <quader-legal-bar [supportNote]="true" />
    }
  `,
  styles: `
    :host {
      display: block;
    }
  `,
})
export class LegalFooter {
  protected readonly legal = inject(LegalStore);

  constructor() {
    inject(BannerStore).watch(inject(DestroyRef));
  }
}
