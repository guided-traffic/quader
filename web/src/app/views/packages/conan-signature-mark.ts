import { Component, computed, input } from '@angular/core';
import { SignatureStatus } from '../../api/signatures-api';
import { SignatureBadge } from '../signatures/signature-badge';
import { hasSignatureBadge, signatureStateWord } from '../signatures/signature-words';

/**
 * The signature of one Conan recipe revision or package revision on the tab Revisions (formats/conan.md R-CONAN-029, Q-CONAN-34,
 * Q-CONAN-77): its manifest's state as every format's file says it, the badge of R-SIG-035 or the muted word of a state without one
 * (**Scheme not supported** for a package signing plugin's file), and under it the plugin's method and provider as its file names them.
 */
@Component({
  selector: 'quader-conan-signature-mark',
  imports: [SignatureBadge],
  template: `
    @if (badged()) {
      <quader-signature-badge [state]="status().state" [reason]="status().untrustedReason" [stale]="status().stale" />
    } @else {
      <span class="muted" data-testid="conan-signature" [attr.data-state]="status().state">{{ word() }}</span>
    }
    @for (s of schemes(); track s) {
      <span class="secondary block" translate="no">{{ s }}</span>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
    .muted {
      color: var(--quader-text-muted);
    }
  `,
})
export class ConanSignatureMark {
  readonly status = input.required<SignatureStatus>();
  /** The schemes of the signatures as their file names them, "openssl-dgst (acme)": a plugin's method and provider. */
  readonly schemes = input<readonly string[]>([]);

  protected readonly badged = computed(() => hasSignatureBadge(this.status()));
  protected readonly word = computed(() => signatureStateWord(this.status().state, this.status().untrustedReason));
}
