import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ApiError } from '../../api/problem';
import { SIGNATURE_BLOCK_KINDS, SignatureBlock, SignatureBlockKind, SignatureImpact, SignatureRelease, SignaturesApi } from '../../api/signatures-api';
import { impactItems, impactQuestion, releaseArtifact } from '../../views/signatures/gate-words';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { personName } from '../person-name';
import { Checkbox } from '../ui/checkbox';
import { TimeAgo } from '../ui/time-ago';
import { SelectField, SelectOption, TextField } from '../access/fields';
import { ErrorNotice } from '../error-notice';
import { fieldErrorAt } from '../field-errors';
import { asApiError } from '../paged-resource';
import { DialogClose, DialogRef, DialogTitle } from '../ui/dialog';
import { blockKindWords } from '../../views/signatures/signature-words';
import { Busy } from '../ui/busy';
import { AgentMark } from '../agent-fill';
import { agentFill, oneOf, text } from '../agent-fill-map';
import { guarded } from '../agent-fill-fields';

/** The releases the dialog lists; more are behind the link to the list of every release of the signer (one scrollbar per page). */
export const BLOCK_RELEASES_SHOWN = 5;

/**
 * **Block signer** (R-SIG-020): the kind (a certificate's or an OpenPGP key's fingerprint, an issuer and a serial, npm's or a raw key's
 * ID, a Sigstore identity with its issuer), the value and a reason. A block acts at once on every signature of the signer in every
 * scope: their badge falls to **Signed · signer not trusted** and the details say who blocked it, when and why. Its impact (R-SIG-071)
 * lists apart the artifacts of the signer that releases keep serving, with **Withdraw these releases** offered and not chosen for the
 * holder of the triage right: a block withdraws no release by itself (Q-SIG-424).
 */
@Component({
  selector: 'quader-block-dialog',
  imports: [AgentMark, Busy, Checkbox, DialogClose, DialogTitle, ErrorNotice, RouterLink, SelectField, TextField, TimeAgo],
  template: `
    <h2 quaderDialogTitle data-agent-form="createSignatureBlock" i18n="@@sig.block.heading">Block signer</h2>
    <form data-agent-form="createSignatureBlock" (submit)="submit($event)" novalidate>
      <div class="dialog-body">
        @if (otherError(); as e) {
          <quader-error-notice [error]="e" />
        }
        <quader-select-field i18n-label="@@sig.block.kind" label="Kind" name="kind" [options]="kindOptions" [value]="kind()" (valueChange)="kind.set($any($event))" />
        <quader-agent-mark [on]="marks.has('kind')" />
        @if (kind() === 'identity') {
          <quader-text-field width="full" i18n-label="@@sig.block.issuer" label="OIDC issuer" name="issuer" [(value)]="issuer" [required]="true" [error]="err('/issuer')" />
          <quader-agent-mark [on]="marks.has('issuer')" />
        }
        <quader-text-field width="full" i18n-label="@@sig.block.value" label="Value" name="value" [(value)]="value" [required]="true" [error]="err('/value')" [hint]="valueHint()" />
        <quader-agent-mark [on]="marks.has('value')" />
        <quader-text-field width="full" type="textarea" i18n-label="@@sig.block.reason" label="Reason" name="reason" [(value)]="reason" [required]="true" [error]="err('/reason')"
          i18n-hint="@@sig.block.reason-hint" hint="Shown at every signature of this signer." />
        <quader-agent-mark [on]="marks.has('reason')" />
        <p class="hint" i18n="@@sig.block.effect">The block acts at once on every signature of this signer, in every project.</p>
        <!-- What the block refuses in the repositories that serve only verified artifacts (R-SIG-071, R-SIG-074): asked before it is
             saved, and nothing is asked when it refuses nothing. -->
        @if (impact(); as i) {
          @if (i.artifacts > 0) {
            <div class="banner-warning" role="alert" data-testid="block-impact">
              <span class="material-icons inline warn" aria-hidden="true">warning</span>
              <div>
                <p>{{ question(i) }}</p>
                <ul class="impact-items">
                  @for (item of items(i); track item) {
                    <li translate="no">{{ item }}</li>
                  }
                </ul>
              </div>
            </div>
          }
          <!-- The artifacts of the signer that releases keep serving (Q-SIG-424): listed, bounded, with the whole list one link away and
               their withdrawal offered, never chosen for the author. -->
          @if (i.releasedCount > 0) {
            <div class="banner-warning released" role="alert" data-testid="block-released">
              <span class="material-icons inline warn" aria-hidden="true">lock_open</span>
              <div class="released-body">
                <!-- Where the releases come from, why the block does not refuse them, and how they end (Q-SIG-424): in the words of the
                     screens that grant and withdraw a release (gate-act.ts, signature-refusals.ts, signature-releases.ts). -->
                <p data-testid="block-released-origin">
                  @if (i.releasedCount === 1) {
                    <ng-container i18n="@@sig.block.released-origin-one"
                      >Someone released 1&nbsp;artifact of this signer by hand with <strong>Release for this repository</strong>, at a refused
                      download under Security audit › Signatures or on the artifact's page, because the repository did not pass it for its
                      signatures. A release lets an artifact through whatever its signatures say, so the block does not refuse it.</ng-container
                    >
                  } @else {
                    <ng-container i18n="@@sig.block.released-origin"
                      >Someone released {{ i.releasedCount }}&nbsp;artifacts of this signer by hand with
                      <strong>Release for this repository</strong>, at a refused download under Security audit › Signatures or on the
                      artifact's page, because the repository did not pass them for their signatures. A release lets an artifact through
                      whatever its signatures say, so the block does not refuse them.</ng-container
                    >
                  }
                </p>
                @if (i.released.length > 0) {
                  <ul class="released-items">
                    @for (r of shownReleases(i); track r.repository + ' ' + r.sha256) {
                      <li>
                        <span class="released-name" translate="no">{{ artifact(r) }}</span>&ngsp;<a
                          class="secondary"
                          translate="no"
                          [routerLink]="releasesLink"
                          [queryParams]="{ repository: r.repository }"
                          fragment="releases"
                          target="_blank"
                          [attr.title]="releasesOfRepository"
                          >{{ r.repository }}</a
                        >
                        <span class="secondary released-meta"
                          ><span translate="no">{{ r.reason }}</span> · <ng-container i18n="@@malware.released-by">by {{ principal(r.releasedBy) }}</ng-container
                          >&ngsp;<quader-time-ago [at]="r.releasedAt" absolute="title"
                        /></span>
                      </li>
                    }
                  </ul>
                }
                @if (i.released.length > shown) {
                  <p>
                    <a [routerLink]="releasesLink" [queryParams]="releasesQuery()" fragment="releases" target="_blank" i18n="@@sig.block.releases-all"
                      >All {{ i.released.length }}&nbsp;releases of this signer</a
                    >
                  </p>
                }
                @if (i.releasedCount > i.released.length) {
                  <p class="secondary" i18n="@@sig.block.releases-hidden">{{ i.releasedCount - i.released.length }}&nbsp;more in repositories you cannot read.</p>
                }
                <p data-testid="block-released-end">
                  @if (canWithdraw() && i.released.length > 0) {
                    <ng-container i18n="@@sig.block.released-end-here"
                      >They are served until their release is withdrawn: here with <strong>Withdraw these releases</strong>, or later with
                      <strong>Withdraw release</strong> under
                      <a [routerLink]="releasesLink" fragment="releases" target="_blank">Security audit › Signatures › Releases</a>.</ng-container
                    >
                  } @else {
                    <ng-container i18n="@@sig.block.released-end"
                      >They are served until their release is withdrawn with <strong>Withdraw release</strong> under
                      <a [routerLink]="releasesLink" fragment="releases" target="_blank">Security audit › Signatures › Releases</a>.</ng-container
                    >
                  }
                </p>
                @if (canWithdraw() && i.released.length > 0) {
                  <quader-checkbox class="withdraw-choice" [checked]="withdraw()" (checkedChange)="withdraw.set($event)" data-testid="block-withdraw"
                    ><ng-container i18n="@@sig.block.withdraw">Withdraw these releases</ng-container></quader-checkbox
                  >
                  <p class="hint" i18n="@@sig.block.withdraw-hint">Their artifacts are refused from the next download, unless a signature the repository accepts arrives.</p>
                }
              </div>
            </div>
          }
        }
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@sig.form.cancel">Cancel</button>
        <button class="btn btn-danger" type="submit" [disabled]="busy()" [quaderBusy]="busy()">
          @if (impact()?.artifacts) {
            <ng-container i18n="@@sig.block.submit-anyway">Block signer and refuse them</ng-container>
          } @else {
            <ng-container i18n="@@sig.block.submit">Block signer</ng-container>
          }
        </button>
      </div>
    </form>
  `,
  styleUrl: '../access/access.scss',
  styles: `
    .impact-items {
      margin: var(--quader-space-1) 0 0;
      padding-inline-start: var(--quader-space-5);
    }
    .released-body {
      display: grid;
      gap: var(--quader-space-2);
      min-inline-size: 0;
    }
    .released-items {
      display: grid;
      gap: var(--quader-space-2);
      margin: 0;
      padding-inline-start: var(--quader-space-5);
      overflow-wrap: anywhere;
    }
    .released-name {
      font-weight: 600;
    }
    .released-meta {
      display: block;
    }
    .withdraw-choice + .hint {
      margin: 0;
    }
  `,
})
export class BlockDialog {
  private readonly api = inject(SignaturesApi);
  private readonly ref = inject<DialogRef<SignatureBlock, BlockDialog>>(DialogRef);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);

  protected readonly kindOptions: readonly SelectOption[] = SIGNATURE_BLOCK_KINDS.map((k) => ({ value: k, label: blockKindWords(k) }));
  protected readonly kind = signal<SignatureBlockKind>('fingerprint');
  protected readonly value = signal('');
  protected readonly issuer = signal('');
  protected readonly reason = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  /**
   * The assistant's fill (R-AGENT-011): the kind first, since an identity asks for its issuer; the releases to withdraw are offered
   * after the impact and never chosen for the person (Q-SIG-424), who blocks.
   */
  protected readonly marks = agentFill(
    'createSignatureBlock',
    {
      kind: oneOf(this.kind, SIGNATURE_BLOCK_KINDS),
      issuer: guarded(text(this.issuer, { max: 512 }), () => (this.kind() === 'identity' ? null : 'no value unless the kind is identity')),
      value: text(this.value, { max: 1024 }),
      reason: text(this.reason, { max: 1000 }),
    },
    {
      values: () => {
        const kind = this.kind();
        return { kind, value: this.value().trim(), reason: this.reason().trim(), ...(kind === 'identity' ? { issuer: this.issuer().trim() } : {}) };
      },
      missing: (member) =>
        member === 'withdrawReleases'
          ? 'The releases of the signer are offered for withdrawal once the block\'s impact is read, and only the user ticks them.'
          : `The block has no field for ${member}.`,
    },
  );
  /** The impact shown for the block as it was asked; a change of the kind, the value or the issuer asks again. */
  protected readonly impact = signal<SignatureImpact | null>(null);
  private askedFor = '';
  protected readonly question = impactQuestion;
  protected readonly items = impactItems;
  /** The title of a release's repository, a link to its releases in the security dashboard. */
  protected readonly releasesOfRepository = $localize`:@@sig.block.releases-of-repository:The releases of this repository under Security audit › Signatures`;
  protected readonly artifact = releaseArtifact;
  protected readonly principal = personName;
  protected readonly shown = BLOCK_RELEASES_SHOWN;
  protected readonly releasesLink = ['/security', 'signatures'];
  /** Whether the releases the impact lists are withdrawn with the block: offered to the holder of the triage right, never chosen for them. */
  protected readonly withdraw = signal(false);
  protected readonly canWithdraw = computed(() => this.session.has('vulnerabilities:triage'));
  /** The list of every release of the signer the dialog names, in the security dashboard's view (Q-SIG-424). */
  protected readonly releasesQuery = computed(() => {
    const kind = this.kind();
    return { signerKind: kind, signer: this.value().trim(), ...(kind === 'identity' && this.issuer().trim() ? { signerIssuer: this.issuer().trim() } : {}) };
  });
  protected readonly otherError = computed(() => {
    const e = this.error();
    return e && e.fieldErrors.size === 0 ? e : null;
  });
  protected readonly valueHint = computed(() => {
    switch (this.kind()) {
      case 'fingerprint':
        return $localize`:@@sig.block.hint-fingerprint:The SHA-256 fingerprint of a certificate, or an OpenPGP key's fingerprint.`;
      case 'serial':
        return $localize`:@@sig.block.hint-serial:The issuer's name and the certificate's serial, separated by a vertical bar.`;
      case 'keyid':
        return $localize`:@@sig.block.hint-keyid:npm's key ID, or the SHA-256 of a raw public key.`;
      default:
        return $localize`:@@sig.block.hint-identity:The identity, exact or as a pattern of the whole identity.`;
    }
  });

  protected shownReleases(i: SignatureImpact): readonly SignatureRelease[] {
    return i.released.slice(0, BLOCK_RELEASES_SHOWN);
  }

  protected err(pointer: string): string | null {
    return fieldErrorAt(this.error(), pointer);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      const kind = this.kind();
      const block = { kind, value: this.value().trim(), ...(kind === 'identity' ? { issuer: this.issuer().trim() } : {}) };
      const key = JSON.stringify(block);
      if (key !== this.askedFor && block.value !== '') {
        this.askedFor = key;
        this.impact.set(null);
        this.withdraw.set(false);
        const impact = await this.api.impact({ block }).catch(() => null);
        if (impact && (impact.artifacts > 0 || impact.releasedCount > 0)) {
          this.impact.set(impact);
          return;
        }
      }
      const released = this.withdraw() && this.canWithdraw() ? (this.impact()?.released ?? []) : [];
      const created = await this.api.createBlock({
        kind,
        value: this.value().trim(),
        reason: this.reason().trim(),
        ...(kind === 'identity' ? { issuer: this.issuer().trim() } : {}),
        ...(released.length > 0 ? { withdrawReleases: released.map((r) => ({ repository: r.repository, sha256: r.sha256 })) } : {}),
      });
      this.notifier.status(
        released.length === 1
          ? $localize`:@@sig.block.created-withdrawn-one:Signer blocked and 1\u00a0release withdrawn. Its signatures read "Signed · signer not trusted" once the trust is recomputed.`
          : released.length > 0
          ? $localize`:@@sig.block.created-withdrawn:Signer blocked and ${released.length}:count:\u00a0releases withdrawn. Its signatures read "Signed · signer not trusted" once the trust is recomputed.`
          : $localize`:@@sig.block.created:Signer blocked. Its signatures read "Signed · signer not trusted" once the trust is recomputed.`,
      );
      this.ref.close(created);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
