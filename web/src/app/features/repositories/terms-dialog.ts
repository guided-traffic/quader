import { ChangeDetectionStrategy, Component, Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { ApiError } from '../../api/problem';
import { asApiError } from '../../shared/paged-resource';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle, QuaderDialog } from '../../shared/ui/dialog';
import { ProviderTerms } from './upstream/provider-terms';
import { providerTermsConfirm, providerTermsLink, providerTermsNote } from './upstream/upstream-words';

/**
 * What a refusal `upstream_terms_required` names (R-REPO-062, Q-API-596): the terms of the upstream's provider and the preset they come
 * from.
 */
export interface TermsData {
  readonly terms: ProviderTerms;
  readonly preset: { readonly id: string; readonly displayName: string };
}

/** The terms of a refusal `upstream_terms_required`; null for every other error. */
export function termsOf(error: ApiError): TermsData | null {
  const p = error.problem;
  if (error.status !== 422 || p?.code !== 'upstream_terms_required') return null;
  const t = p['terms'] as Partial<ProviderTerms> | undefined;
  const preset = p['preset'] as Partial<TermsData['preset']> | undefined;
  if (typeof t?.url !== 'string' || typeof t.note !== 'string' || typeof t.version !== 'string') return null;
  if (typeof preset?.id !== 'string' || typeof preset.displayName !== 'string') return null;
  return {
    terms: { url: t.url, note: t.note as ProviderTerms['note'], version: t.version },
    preset: { id: preset.id, displayName: preset.displayName },
  };
}

/**
 * Asks before a remote uses an upstream whose provider attaches terms to its use through a proxy (R-REPO-062, Q-UI-2321): the conditions
 * in one sentence, the link to the terms, one button that states the confirmation, and Cancel. No second button for a case the terms
 * still forbid: Anaconda's conditions hold together. Closes with `true` to send the write again with the confirmation.
 */
@Component({
  selector: 'quader-terms-dialog',
  imports: [DialogClose, DialogTitle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h2 quaderDialogTitle data-agent-form="updateRepository" i18n="@@upstream.provider-terms.title">
      Use <span translate="no">{{ data.preset.displayName }}</span> under its provider's terms?
    </h2>
    <div class="dialog-body" data-testid="terms-dialog">
      @if (note; as n) {
        <p>{{ n }}</p>
      }
      <p><a [href]="data.terms.url" target="_blank" rel="noopener noreferrer">{{ link }}</a></p>
      <p class="hint" i18n="@@upstream.provider-terms.audit">Quader keeps your name and the time with the repository and in the audit log.</p>
    </div>
    <div class="dialog-actions">
      <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@confirm.cancel">Cancel</button>
      <button class="btn btn-confirm" type="button" data-testid="terms-confirm" (click)="confirm()">{{ confirmLabel }}</button>
    </div>
  `,
  styles: `
    .dialog-body p {
      margin-block: 0 var(--quader-space-2);
    }
    /* The confirmation states what is confirmed (Q-UI-2329): one line in the dialog's 40rem, on a phone's line it wraps inside it. */
    .btn-confirm {
      max-inline-size: 100%;
      padding-block: var(--quader-space-1);
      white-space: normal;
      text-align: center;
    }
  `,
})
export class TermsDialog {
  protected readonly data = inject<TermsData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<true, TermsDialog>>(DialogRef);

  protected readonly note = providerTermsNote(this.data.terms.note);
  protected readonly link = providerTermsLink(this.data.terms.note);
  protected readonly confirmLabel = providerTermsConfirm(this.data.terms.note);

  protected confirm(): void {
    this.ref.close(true);
  }
}

/**
 * Runs a write; a refusal `upstream_terms_required` opens the dialog and, confirmed, runs the write again with the terms' version
 * (`termsAccepted`, R-REPO-062, Q-REPO-652). A write that asks for no terms runs as it always did. Every other failure is thrown as it
 * came, and so is a second refusal of the version just confirmed. The write makes a request of its own each time it is called: one with
 * an Idempotency-Key takes a new key, since the version changes the query, which the server refuses under a key it knows (R-API-014). It
 * wraps the shadowing's confirmation, so a write that asks both asks the terms first.
 */
@Injectable({ providedIn: 'root' })
export class TermsConfirm {
  private readonly dialog = inject(QuaderDialog);

  /** The write's result, or null when the dialog was cancelled. */
  async run<T>(write: (termsAccepted: string | null) => Promise<T>): Promise<T | null> {
    let accepted: string | null = null;
    for (;;) {
      try {
        return await write(accepted);
      } catch (e) {
        const data = termsOf(asApiError(e));
        if (!data || data.terms.version === accepted) throw e;
        const ref = this.dialog.open<TermsDialog, TermsData, true>(TermsDialog, { data, width: '40rem' });
        if (!(await firstValueFrom(ref.closed))) return null;
        accepted = data.terms.version;
      }
    }
  }
}
