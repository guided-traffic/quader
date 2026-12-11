import { Component, effect, inject, input, signal, untracked } from '@angular/core';
import { ApiError } from '../../api/problem';
import { TerraformApi, TerraformSigningKey, TerraformSigningKeyState } from '../../api/terraform-api';
import { CopyButton } from '../../shared/copy-button';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { groupedFingerprint } from './deb-signing-keys';

const ORDER: Readonly<Record<TerraformSigningKeyState, number>> = { primary: 0, next: 1, retired: 2 };

/** The words of a key state; the colour is a second signal, never the only one (R-UI-044). */
export function terraformKeyStateText(state: TerraformSigningKeyState): string {
  switch (state) {
    case 'primary':
      return $localize`:@@terraform.key.state.primary:Primary`;
    case 'next':
      return $localize`:@@terraform.key.state.next:Next`;
    default:
      return $localize`:@@terraform.key.state.retired:Retired`;
  }
}

/**
 * The signing keys of a local Terraform repository (formats/terraform.md R-TF-008, R-TF-013), on the tab **Details** of its page for
 * every reader: the key that signs the SHA256SUMS of every provider version with its fingerprint, the key ID the clients print once they
 * verified a signature, its algorithm, state and creation time, and its armored public key, which `signing-key.asc` of the repository
 * serves too. Read-only: Quader made the key with the repository, and nothing on the screen changes it. The list is read once; a key
 * changes only by a rotation, which no screen starts.
 */
@Component({
  selector: 'quader-terraform-signing-keys',
  imports: [CopyButton, DataTable, Disclosure, ErrorNotice, Loading, TimePipe],
  template: `
    <section class="keys" aria-labelledby="terraform-keys-heading" data-testid="terraform-keys">
      <h2 id="terraform-keys-heading" i18n="@@terraform.keys.heading">Signing keys</h2>
      <p class="hint" i18n="@@terraform.keys.intro">
        Quader signs the checksums of every provider version with this key. Terraform and OpenTofu fetch it from the repository and
        name its key ID when they installed a provider whose signature they verified.
      </p>
      @if (failure(); as f) {
        <quader-error-notice [error]="f" (retry)="load()" />
      } @else if (keys(); as list) {
        <quader-data-table [caption]="caption" [columns]="columns" [empty]="list.length === 0" data-testid="terraform-key-table">
          @for (k of list; track k.fingerprint) {
            <tr [attr.data-state]="k.state">
              <th scope="row">
                <code translate="no" [attr.title]="k.fingerprint">{{ grouped(k.fingerprint) }}</code>
                <quader-copy-button [value]="k.fingerprint" [label]="copyFingerprint" />
                @if (k.state !== 'retired') {
                  <quader-disclosure [inline]="true" i18n-heading="@@terraform.keys.public-key" heading="Public key">
                    <pre class="code-block" translate="no" tabindex="0">{{ k.publicKey }}</pre>
                    <quader-copy-button [value]="k.publicKey" [label]="copyPublicKey" />
                  </quader-disclosure>
                }
              </th>
              <td translate="no"><code>{{ k.keyId }}</code></td>
              <td>
                <span class="badge" [class.info]="k.state !== 'retired'">{{ stateText(k.state) }}</span>
              </td>
              <td translate="no">RSA {{ k.bits }}</td>
              <td><time [attr.datetime]="k.keyCreatedAt">{{ k.keyCreatedAt | time }}</time></td>
            </tr>
          }
        </quader-data-table>
      } @else {
        <quader-loading i18n="@@terraform.keys.loading">Loading the signing keys.</quader-loading>
      }
    </section>
  `,
  styles: `
    h2 {
      margin-block: 0 var(--quader-space-2);
      font: var(--quader-type-title-medium);
    }
    /* A fingerprint grouped by fours breaks between its groups like running text, and its copy button follows its last line. */
    th > code {
      display: inline;
    }
  `,
})
export class TerraformSigningKeys {
  private readonly api = inject(TerraformApi);

  /** The qualified name `<project>/<key>` of the repository. */
  readonly repository = input.required<string>();

  protected readonly keys = signal<readonly TerraformSigningKey[] | null>(null);
  protected readonly failure = signal<ApiError | null>(null);

  protected readonly caption = $localize`:@@terraform.keys.caption:Signing keys of this repository`;
  protected readonly copyFingerprint = $localize`:@@terraform.keys.copy-fingerprint:Copy fingerprint`;
  protected readonly copyPublicKey = $localize`:@@terraform.keys.copy-public-key:Copy public key`;
  protected readonly columns: readonly TableColumn[] = [
    // The fingerprint wraps by its groups of four and holds **Public key** on one line beside the narrower columns (R-UI-171).
    { id: 'fingerprint', label: $localize`:@@terraform.keys.col.fingerprint:Fingerprint`, width: '10rem' },
    { id: 'key-id', label: $localize`:@@terraform.keys.col.key-id:Key ID` },
    { id: 'state', label: $localize`:@@terraform.keys.col.state:State` },
    { id: 'type', label: $localize`:@@terraform.keys.col.type:Type` },
    { id: 'created', label: $localize`:@@terraform.keys.col.created:Key created` },
  ];
  protected readonly grouped = groupedFingerprint;
  protected readonly stateText = terraformKeyStateText;

  constructor() {
    effect(() => {
      this.repository();
      untracked(() => void this.load());
    });
  }

  /** Reads the keys; a failure before stays until the answer, so its notice stays in place while it reads again (R-UI-216). */
  protected async load(): Promise<void> {
    try {
      const list = await this.api.signingKeys(this.repository());
      this.keys.set([...list].sort((a, b) => ORDER[a.state] - ORDER[b.state]));
      this.failure.set(null);
    } catch (e) {
      this.failure.set(asApiError(e));
    }
  }
}
