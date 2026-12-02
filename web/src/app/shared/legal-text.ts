import { Component, LOCALE_ID, computed, inject, input } from '@angular/core';
import { LegalPageName } from '../api/legal-api';
import type { PackageReadme } from '../api/packages-api';
import { LegalStore } from '../core/legal-store';
import { PackageReadmeView } from '../views/packages/package-readme';
import { Loading } from './ui/loading';

/**
 * The operator's text of the imprint or the privacy notice (R-UI-225): rendered and sanitized by the server, bound through the README
 * view (the second and third layer of R-UI-008). A text in the other language says so above it and carries its `lang`. The page at
 * `/legal/…` and the drawer of the legal bar (R-UI-226) show it alike; the spinner shows only while the first read is under way.
 */
@Component({
  selector: 'quader-legal-text',
  imports: [Loading, PackageReadmeView],
  template: `
    @if (page(); as p) {
      @if (p.lang !== locale) {
        <p class="legal-language" role="note">
          @if (p.lang === 'de') {
            <ng-container i18n="@@legal.only-german">This page is available in German only.</ng-container>
          } @else {
            <ng-container i18n="@@legal.only-english">This page is available in English only.</ng-container>
          }
        </p>
      }
      <quader-package-readme class="legal-text" [attr.lang]="p.lang" [readme]="readme()" />
    } @else if (!legal.settled()) {
      <quader-loading size="page" i18n="@@legal.loading">Loading the page.</quader-loading>
    }
  `,
  styles: `
    :host {
      display: block;
    }

    /* The text keeps a line length that reads, on the page as in the drawer. */
    .legal-text,
    .legal-language {
      display: block;
      max-inline-size: 48rem;
    }

    .legal-language {
      margin: 0 0 var(--quader-space-4);
      color: var(--quader-text-muted);
    }
  `,
})
export class LegalText {
  protected readonly legal = inject(LegalStore);
  protected readonly locale: 'en' | 'de' = inject(LOCALE_ID).startsWith('de') ? 'de' : 'en';

  /** Which of the two pages. */
  readonly name = input.required<LegalPageName>();

  protected readonly page = computed(() => this.legal.page(this.name()));
  protected readonly readme = computed<PackageReadme | null>(() => {
    const p = this.page();
    return p ? { contentType: 'text/markdown', html: p.html, truncated: false, externalImagesBlocked: 0 } : null;
  });
}
