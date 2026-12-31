import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { FormatDescriptor, Repository } from '../../../api/repositories-api';
import { personName } from '../../../shared/person-name';
import { formatTime } from '../../../shared/time-format';
import { TimePipe } from '../../../shared/time-pipe';

/** The latest confirmation of the terms of a remote's provider, as the read of the repository names it (R-REPO-062). */
export type TermsConfirmation = NonNullable<Repository['termsConfirmation']>;

/**
 * One line of a remote's upstream details (R-REPO-062, Q-REPO-121420): which provider's terms were confirmed, in which version, when and
 * by whom, with a link to the terms. It names the registry the terms came with, also after the address moved to another host. Without a
 * name (a deleted account, an external reader) the line ends with the date.
 */
@Component({
  selector: 'quader-terms-confirmation',
  imports: [TimePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<p class="hint" data-testid="terms-confirmation">
    @if (by(); as who) {
      <ng-container i18n="@@upstream.terms-confirmed.by"
        ><a [href]="confirmation().url" target="_blank" rel="noopener noreferrer">Terms of <span translate="no">{{ registry() }}</span></a>, version of {{ version() }}, confirmed on {{ confirmation().confirmedAt | time: 'date' }} by <span translate="no">{{ who }}</span>.</ng-container
      >
    } @else {
      <ng-container i18n="@@upstream.terms-confirmed"
        ><a [href]="confirmation().url" target="_blank" rel="noopener noreferrer">Terms of <span translate="no">{{ registry() }}</span></a>, version of {{ version() }}, confirmed on {{ confirmation().confirmedAt | time: 'date' }}.</ng-container
      >
    }
  </p>`,
  styles: `
    p {
      margin: 0;
    }
  `,
})
export class TermsConfirmationLine {
  readonly confirmation = input.required<TermsConfirmation>();
  /** The formats of the installation: the registry is named as its preset is, whichever format's it is. */
  readonly formats = input<readonly FormatDescriptor[]>([]);

  protected readonly registry = computed(() => {
    const id = this.confirmation().preset;
    return this.formats().flatMap((f) => f.upstreamPresets).find((p) => p.id === id)?.displayName ?? id;
  });
  /** The version is the date of the terms, a day without a zone. */
  protected readonly version = computed(() => {
    const v = this.confirmation().version;
    return formatTime(v, { part: 'date', zone: 'UTC' }) || v;
  });
  protected readonly by = computed(() => {
    const who = this.confirmation().confirmedBy;
    return who ? personName(who) : null;
  });
}
