import { Component, input } from '@angular/core';
import { DocumentBlock } from '../../shared/document-block';
import { Disclosure } from '../../shared/ui/disclosure';

/** A key of a signing-key panel whose armored public part a reader may open: the word of its state names it. */
export interface PublicKeyBlock {
  readonly state: string;
  readonly armored: string;
}

/**
 * The help of the column **Key created** of both signing-key panels (Q-UI-2574): a key Quader generates is dated an hour before the
 * transaction that makes it (`keyLead` of internal/repokeys/custody.go, Q-DEB-30), so the column reads an hour earlier than the moment the
 * key was made and than its **In this state since**; the help says why, for every row.
 */
export function keyCreatedHelp(): string {
  return $localize`:@@signing-keys.col.created-help:Quader dates a key it generates one hour before it makes it, so that a client whose clock runs up to an hour behind still accepts its signatures.`;
}

/**
 * What both signing-key panels keep over the sign-in that creating the next key asked for (R-UI-042, Q-API-1400): which way was chosen,
 * never the key or its passphrase (R-UI-043).
 */
export interface NextKeyDraft {
  readonly choice: 'generate' | 'import';
}

/** The section of the page under which that draft waits; the page opens the panel's section while it holds one. */
export const NEXT_KEY_DRAFT = 'signing-keys';

/** What stands under the empty key after that sign-in. */
export function keyNotKept(): string {
  return $localize`:@@signing-keys.again.lost:The key was not kept while you signed in again: enter it again, with its passphrase if it has one.`;
}

/** What a panel says once it opened again after that sign-in. */
export function nextKeyAgain(choice: NextKeyDraft['choice']): string {
  return choice === 'import'
    ? $localize`:@@signing-keys.again.import:You are signed in again. Paste the key again: the browser never keeps it.`
    : $localize`:@@signing-keys.again.generate:You are signed in again. Generate the next key again.`;
}

/**
 * The armored public keys of a signing-key panel (Terraform's R-TF-021, Debian's R-DEB-015), below the panel's table and at its full
 * width (Q-UI-2062): one fold per key, named by its state where there is more than one, the key in a block that wraps its lines, with
 * its copy button. In a cell of the table the opened key widened the table past the panel and scrolled it sideways.
 */
@Component({
  selector: 'quader-public-keys',
  imports: [Disclosure, DocumentBlock],
  template: `
    @for (k of keys(); track $index) {
      <quader-disclosure class="public-key" [inline]="true" [heading]="heading()" [note]="keys().length > 1 ? k.state : ''">
        <quader-document-block [document]="k.armored" [copyLabel]="copyLabel()" />
      </quader-disclosure>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
    }
    :host:not(:empty) {
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class PublicKeys {
  readonly keys = input.required<readonly PublicKeyBlock[]>();
  /** The fold's heading: "Public key", "Public certificate". */
  readonly heading = input.required<string>();
  readonly copyLabel = input.required<string>();
}
