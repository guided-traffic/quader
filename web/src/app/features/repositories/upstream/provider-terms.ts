import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { UpstreamPreset } from '../../../api/repositories-api';
import { Tooltip } from '../../../shared/ui/tooltip';
import { providerTermsLink, providerTermsNote } from './upstream-words';

/** The terms an upstream's provider attaches to its use through a proxy, as the server names them (R-REPO-062). */
export type ProviderTerms = NonNullable<UpstreamPreset['terms']>;

/**
 * The mark of a provider's terms beside a registry that carries them (R-REPO-062, Q-UI-2322): a red exclamation mark of an inline
 * icon's size on a line that is there anyway (the list's name, the presets' label, the registry's switch), so it adds no height. Hover
 * and keyboard focus show the note as its tooltip; the mark is the link to the provider's terms, named by the link's text, with the
 * note as its description. The confirmation of the terms is the dialog's (`terms-dialog.ts`), not this mark's.
 */
@Component({
  selector: 'quader-provider-terms',
  imports: [Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<a
    class="material-icons inline bad"
    data-testid="provider-terms"
    [href]="terms().url"
    target="_blank"
    rel="noopener noreferrer"
    [attr.aria-label]="link()"
    [quaderTooltip]="note() ?? ''"
    >priority_high</a
  >`,
  // Red in both schemes and never underlined: the page's rule for a link (_shell.scss) would draw it in the link's colour.
  styles: `
    :host a.material-icons.bad {
      color: var(--quader-status-bad);
      text-decoration: none;
    }
  `,
})
export class ProviderTermsNote {
  readonly terms = input.required<ProviderTerms>();

  protected readonly note = computed(() => providerTermsNote(this.terms().note));
  protected readonly link = computed(() => providerTermsLink(this.terms().note));
}
