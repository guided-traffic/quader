import { ChangeDetectionStrategy, Component, DestroyRef, inject, input, resource } from '@angular/core';
import { AgentForms } from '../../shared/agent-fill';
import { firstValueFrom } from 'rxjs';
import { SessionStore } from '../../core/session-store';
import { QuaderDialog } from '../../shared/ui/dialog';
import { SignatureAddData, SignatureAddDialog, takesDetachedSignature } from './signature-add-dialog';

/**
 * **Add signature** in the banner of a version a repository's gate refuses for want of its publisher's signature (formats/ansible.md
 * Q-ANS-145, `SIGNATURE_ADD_ACT` of views/acts.ts): drawn only for a format whose signature is a detached one posted to the version
 * (R-SIG-031) and for a reader the server allows `deploy` of the package in the repository, the right the operation asks; absent, never
 * disabled, for anyone else. A signature added calls `changed`, and the page reads the gate's new decision, live while it is checked.
 */
@Component({
  selector: 'quader-signature-add-act',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (allowed.value()) {
      <p [class]="place() === 'banner' ? 'gate-banner-actions' : 'gate-actions'">
        <button class="btn btn-default" type="button" data-testid="signature-add" (click)="open()">
          <ng-container i18n="@@sig.add.action">Add signature</ng-container
          ><span class="visually-hidden" translate="no">&ngsp;{{ repository() }}</span>
        </button>
      </p>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
    /* Under the banner's sentence, beside the banner's other acts (package-version-view.scss). */
    .gate-banner-actions {
      margin-block: var(--quader-space-2) 0;
    }
    /* A line of the gate's box, beside its release (signature-gate.ts, gate-act.ts). */
    .gate-actions {
      margin: 0 0 var(--quader-space-2);
    }
  `,
})
export class SignatureAddAct {
  private readonly session = inject(SessionStore);
  private readonly dialog = inject(QuaderDialog);

  /** `<project>/<key>` of the repository whose gate refuses the artifact, a local or a virtual one. */
  readonly repository = input.required<string>();
  /** In the banner above the version's tabs, or in the gate's box of the tab Signatures. */
  readonly place = input<'banner' | 'gate'>('banner');
  readonly format = input.required<string>();
  readonly package = input.required<string>();
  readonly version = input.required<string>();
  readonly changed = input<() => void>(() => undefined);

  protected readonly allowed = resource({
    params: () => ({ repository: this.repository(), format: this.format(), package: this.package() }),
    loader: async ({ params }): Promise<boolean> => {
      if (!takesDetachedSignature(params.format)) return false;
      try {
        const [allowed] = await this.session.check([{ repository: params.repository, action: 'deploy', package: params.package }]);
        return allowed === true;
      } catch {
        return false;
      }
    },
  });

  constructor() {
    // The dialog opens for the assistant as by the button, where the button is drawn (R-AGENT-011).
    inject(AgentForms).registerOpener(
      'addAnsibleVersionSignature',
      () => (this.allowed.value() ? void this.open() : 'Only a caller who may deploy the package in the repository adds its signature.'),
      inject(DestroyRef),
    );
  }

  protected async open(): Promise<void> {
    const data: SignatureAddData = { repository: this.repository(), format: this.format(), package: this.package(), version: this.version() };
    const ref = this.dialog.open<SignatureAddDialog, SignatureAddData, boolean>(SignatureAddDialog, { data, width: '40rem', maxWidth: '95vw' });
    if (await firstValueFrom(ref.closed)) this.changed()();
  }
}
