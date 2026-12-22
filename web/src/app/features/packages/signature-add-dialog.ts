import { Component, computed, inject, signal } from '@angular/core';
import { agentFill, refusedField } from '../../shared/agent-fill-map';
import { AnsibleApi } from '../../api/ansible-api';
import { ApiError } from '../../api/problem';
import { asFailure } from '../../core/http/failure';
import { ErrorNotice } from '../../shared/error-notice';
import { Busy } from '../../shared/ui/busy';
import { DIALOG_DATA, DialogRef, DialogTitle } from '../../shared/ui/dialog';
import { fileSize } from '../../shared/file-size';
import { FigureText } from '../../shared/ui/figure';

/** What Add signature is opened with: the local repository that holds the version, and the version (Q-ANS-145). */
export interface SignatureAddData {
  /** `<project>/<key>` of the local repository. */
  readonly repository: string;
  readonly format: string;
  /** The package as its format names it (`<namespace>.<name>` for a collection). */
  readonly package: string;
  readonly version: string;
}

/** The formats whose gate takes a detached signature posted to a stored version (signatures.md R-SIG-031): Ansible Galaxy's alone. */
export function takesDetachedSignature(format: string): boolean {
  return format === 'ansible';
}

/**
 * Add signature (ansible.md Q-ANS-145, signatures.md R-SIG-031): one signature file, chosen with a button or dropped, sent as it is
 * to the version through the management API. The browser reads nothing of it but its name and size for the dialog and its text for the
 * request: the server checks what it can without a key (a refusal is the error notice with every fact of the answer, R-UI-216, and the
 * file stays chosen), the signature job the rest. Closed with `true` once the signature is stored, so that the page reads the gate's new
 * decision.
 */
@Component({
  selector: 'quader-signature-add-dialog',
  imports: [FigureText, DialogTitle, Busy, ErrorNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="addAnsibleVersionSignature" i18n="@@sig.add.title">Add signature</h2>
    <div class="dialog-body">
      <p class="lead" i18n="@@sig.add.lead">
        The signature of <span class="subject" translate="no">{{ data.package }} {{ data.version }}</span> in
        <span class="subject" translate="no">{{ data.repository }}</span>.
      </p>
      <div class="drop" [class.over]="over()" (dragover)="$event.preventDefault(); over.set(!busy())" (dragleave)="over.set(false)" (drop)="drop($event)">
        @if (file(); as f) {
          <span class="chosen">
            <span class="name" translate="no">{{ f.name }}</span>
            <quader-figure class="size" [figure]="size(f.size)" />
          </span>
          @if (!busy()) {
            <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@sig.add.choose-other">Choose another file</button>
          }
        } @else {
          <span i18n="@@sig.add.drop">Drop the signature file here, or</span>
          <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@sig.add.choose">Choose file</button>
        }
        <input
          #chooser
          type="file"
          accept=".asc,application/pgp-signature"
          class="visually-hidden"
          tabindex="-1"
          aria-hidden="true"
          (change)="choose($any($event.target).files)"
        />
      </div>
      <p class="hint" i18n="@@sig.add.hint">
        A detached, ASCII-armored OpenPGP signature of the collection's MANIFEST.json, as <code class="cmd" translate="no">gpg --armor --detach-sign</code> makes it.
      </p>
      @if (failure(); as f) {
        <quader-error-notice [error]="f" [text]="refusal()" />
      }
    </div>
    <div class="dialog-actions">
      <button class="btn btn-tertiary" type="button" (click)="ref.close(false)" i18n="@@sig.add.cancel">Cancel</button>
      <button class="btn btn-confirm" type="button" [disabled]="busy() || !file()" [quaderBusy]="busy()" (click)="send()" i18n="@@sig.add.send">
        Add signature
      </button>
    </div>
  `,
  styles: `
    .lead {
      margin-block: 0 var(--quader-space-3);
      overflow-wrap: anywhere;
    }
    .subject {
      font-weight: 600;
    }
    /* The button stands on the first line of the file's name, which may wrap (the layout check's on-line rule). */
    .drop {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: var(--quader-space-3);
      padding: var(--quader-space-4);
      border: 2px dashed var(--quader-border-strong);
      border-radius: var(--quader-radius-l);
      margin-block-end: var(--quader-space-2);
    }
    .drop.over {
      border-color: var(--quader-accent);
    }
    .chosen {
      display: flex;
      flex-direction: column;
      flex: 1 1 12rem;
      min-inline-size: 0;
    }
    .name {
      overflow-wrap: anywhere;
    }
    .size {
      color: var(--quader-text-muted);
    }
    .hint {
      margin-block: 0 var(--quader-space-3);
    }
    /* The command breaks before or after it, never inside. */
    .cmd {
      white-space: nowrap;
    }
    quader-error-notice {
      display: block;
    }
  `,
})
export class SignatureAddDialog {
  protected readonly data = inject<SignatureAddData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<boolean, SignatureAddDialog>>(DialogRef);
  private readonly ansible = inject(AnsibleApi);

  protected readonly file = signal<File | null>(null);
  protected readonly busy = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  /** The server refuses the signature member itself for an empty file alone: the notice says so in the file's words (Q-UI-2586). */
  protected readonly refusal = computed(() =>
    this.failure()?.fieldErrors.has('/signature') ? $localize`:@@sig.add.empty:The file is empty. Choose the signature file that gpg wrote.` : null,
  );
  protected readonly over = signal(false);
  /** The assistant's fill (R-AGENT-011): the signature is a file the person chooses; the dialog takes nothing else. */
  protected readonly marks = agentFill(
    'addAnsibleVersionSignature',
    { signature: refusedField('The signature is a file the user chooses or drops in this dialog: the assistant attaches no file.') },
    { values: () => ({}) },
  );

  protected readonly size = fileSize;

  protected choose(list: FileList | null): void {
    const f = list?.[0];
    if (f) this.pick(f);
  }

  protected drop(event: DragEvent): void {
    event.preventDefault();
    this.over.set(false);
    const f = event.dataTransfer?.files?.[0];
    if (f && !this.busy()) this.pick(f);
  }

  private pick(f: File): void {
    this.file.set(f);
    this.failure.set(null);
  }

  protected async send(): Promise<void> {
    const f = this.file();
    if (!f || this.busy()) return;
    this.busy.set(true);
    this.failure.set(null);
    try {
      await addSignature(this.ansible, this.data, await f.text());
      this.ref.close(true);
    } catch (e) {
      this.failure.set(asFailure(e));
    } finally {
      this.busy.set(false);
    }
  }
}

/** Posts a signature to a version with its format's operation (R-SIG-031); a format without one is refused before anything is sent. */
export async function addSignature(ansible: AnsibleApi, to: SignatureAddData, signature: string): Promise<void> {
  if (!takesDetachedSignature(to.format)) throw new Error(`no detached signature for the format ${to.format}`);
  await ansible.addSignature(to.repository, to.package, to.version, signature);
}
