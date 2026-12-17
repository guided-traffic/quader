import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { UpstreamPreset } from '../../../api/repositories-api';
import { providerTermsLink, providerTermsNote } from './upstream-words';

/** The terms an upstream's provider attaches to its use through a proxy, as the server names them (R-REPO-062). */
export type ProviderTerms = NonNullable<UpstreamPreset['terms']>;

/**
 * The note and the link of a provider's terms beside a registry that carries them (R-REPO-062, Q-UI-2322): the creation flow's one-click
 * choice, the upstream registries' list and a registry's page. One line of the hint's size: the choice stays one click, the terms stand
 * where it is made.
 */
@Component({
  selector: 'quader-provider-terms',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p class="hint" data-testid="provider-terms">
      @if (note(); as n) {
        {{ n }}&ngsp;
      }
      <a [href]="terms().url" target="_blank" rel="noopener noreferrer">{{ link() }}</a>
    </p>
  `,
  styles: `
    :host {
      display: block;
    }
    p {
      margin: 0;
    }
  `,
})
export class ProviderTermsNote {
  readonly terms = input.required<ProviderTerms>();

  protected readonly note = computed(() => providerTermsNote(this.terms().note));
  protected readonly link = computed(() => providerTermsLink(this.terms().note));
}
