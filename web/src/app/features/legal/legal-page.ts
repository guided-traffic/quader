import { Component, computed, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { LegalPageName } from '../../api/legal-api';
import { QuaderMark } from '../../shared/brand/quader-mark';
import { LegalText } from '../../shared/legal-text';
import { PageHeader } from '../../shared/ui/page-header';

/**
 * The imprint or the privacy notice (R-UI-225, R-UI-226) at `/legal/imprint` and `/legal/privacy`, the address of a direct link, a
 * bookmark and a crawler: the heading and the operator's text (`<quader-legal-text>`, which the legal bar's drawer shows too). In the
 * shell for a caller who runs the application, alone with the wordmark for everyone else (`legalBare`). The route's guard has read the
 * pages, so the spinner shows only while a read after a rollout is under way.
 */
@Component({
  selector: 'quader-legal-page',
  imports: [LegalText, PageHeader, QuaderMark, RouterLink],
  template: `
    @if (bare()) {
      <div class="bare-panel">
        <a class="bare-logo-link" routerLink="/" i18n-aria-label="@@legal.home" aria-label="Start page">
          <quader-mark class="bare-logo" [wordmark]="true" />
        </a>
        <h1 tabindex="-1">{{ heading() }}</h1>
        <quader-legal-text [name]="name()" />
      </div>
    } @else {
      <quader-page-header [heading]="heading()" />
      <quader-legal-text [name]="name()" />
    }
  `,
  styles: `
    :host {
      display: block;
    }

    .bare-panel h1 {
      text-align: center;
    }

    .bare-logo-link {
      display: flex;
      justify-content: center;
      inline-size: fit-content;
      margin-inline: auto;
      border-radius: var(--quader-radius-small, 4px);

      &:focus-visible {
        outline: var(--quader-focus-ring);
        outline-offset: 2px;
      }
    }
  `,
})
export class LegalPage {
  private readonly data = toSignal(inject(ActivatedRoute).data, { requireSync: true });

  protected readonly name = computed<LegalPageName>(() => (this.data()['legal'] === 'privacy' ? 'privacy' : 'imprint'));
  protected readonly bare = computed(() => this.data()['bare'] === true);
  protected readonly heading = computed(() =>
    this.name() === 'imprint'
      ? $localize`:@@legal.imprint:Imprint`
      : $localize`:@@legal.privacy:Privacy notice`,
  );
}
