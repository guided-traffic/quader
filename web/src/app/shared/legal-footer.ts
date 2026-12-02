import { Component, DestroyRef, inject } from '@angular/core';
import { BannerStore } from '../core/banner-store';
import { LegalStore } from '../core/legal-store';
import { LegalBar } from './legal-bar';

/**
 * The footer of the imprint and the privacy notice (R-UI-226): the legal bar at the end of the content panel of every screen and at the
 * end of every screen that stands alone (sign-in, signed out), part of the page and never fixed, so the page keeps its one scrollbar
 * (R-UI-215). No bar at all while neither page has a text, and nothing until the first answer, so no bar blinks in and out. It reads
 * with the banner store, at its cadence: watching the banner is what starts the reads.
 */
@Component({
  selector: 'quader-legal-footer',
  imports: [LegalBar],
  template: `
    @if (!legal.empty()) {
      <quader-legal-bar />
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
