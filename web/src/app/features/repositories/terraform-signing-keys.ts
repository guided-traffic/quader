import { Component, DestroyRef, ElementRef, Injector, afterNextRender, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { AgentForms, noteFill, rowConfirmation } from '../../shared/agent-fill';
import { ApiError } from '../../api/problem';
import { TerraformApi, TerraformSigningKey, TerraformSigningKeyCreate, TerraformSigningKeyState } from '../../api/terraform-api';
import { live, slowingWhile } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { Confirm } from '../../shared/confirm-dialog';
import { DraftStore } from '../../shared/drafts';
import { NotKept } from '../../shared/not-kept';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { formatTime } from '../../shared/time-format';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Disclosure } from '../../shared/ui/disclosure';
import { HashDetails, HashFact, fingerprintFact, keyIdFact } from '../../shared/ui/hash-details';
import { Loading } from '../../shared/ui/loading';
import { NEXT_KEY_DRAFT, NextKeyDraft, PublicKeyBlock, PublicKeys, keyCreatedHelp, keyNotKept, nextKeyAgain } from './public-keys';

const ORDER: Readonly<Record<TerraformSigningKeyState, number>> = { primary: 0, next: 1, retired: 2 };

/** The changes of the rotation the panel runs. */
type Act = 'generate' | 'import' | 'resign' | 'promote' | 'remove';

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

/** What the panel says about the refusals of the rotation; an unknown code is the shared error notice. */
export function terraformKeyErrorText(error: ApiError): string | null {
  switch (error.code) {
    case 'terraform_key_in_use':
      return $localize`:@@terraform.key.err.in-use:This key is already known to Quader, in this or another Terraform repository. A retired key cannot come back by import.`;
    case 'terraform_key_unsupported':
      return $localize`:@@terraform.key.err.unsupported:Quader cannot use this key. It needs an ECDSA key (P-256, P-384 or P-521) or an RSA key of at least 3072\u00a0bits that can sign, is not revoked, has no expiry, was not created in the future and has no signing subkeys.`;
    case 'terraform_key_state':
      return $localize`:@@terraform.key.err.state:The keys are not in a state that allows this. Reload the list and try again.`;
    case 'terraform_no_next_key':
      return $localize`:@@terraform.key.err.no-next:There is no next key.`;
    case 'terraform_resign_incomplete':
      return $localize`:@@terraform.key.err.resign-incomplete:The next key has not signed every provider version yet. Sign them with it, then promote it.`;
    default:
      return null;
  }
}

/** The type of a key by the names of its standards, in every language: "ECDSA P-256", "RSA 3072" (Q-TF-9). */
export function terraformKeyTypeText(k: Pick<TerraformSigningKey, 'algorithm' | 'bits'>): string {
  return k.algorithm === 'ecdsa' ? `ECDSA P-${k.bits}` : `RSA ${k.bits}`;
}

/** When a key was created, the name a dialog gives it: its fingerprint is a detail behind the button of its row (R-UI-283). */
function keyDate(k: TerraformSigningKey): string {
  return formatTime(k.keyCreatedAt, { part: 'date' });
}

/** The name of a key's button: "Fingerprints of the key created 14.12.2026" (R-UI-283, Q-UI-1967). */
export function terraformKeyFingerprintsLabel(k: TerraformSigningKey): string {
  return $localize`:@@terraform.keys.fingerprints-of:Fingerprints of the key created ${keyDate(k)}:date:`;
}

/** The sentence of the provider versions a next key has not signed. */
function unsignedText(n: number): string {
  return n === 1
    ? $localize`:@@terraform.keys.rotation.unsigned.one:The next key has not signed 1\u00a0provider version yet.`
    : $localize`:@@terraform.keys.rotation.unsigned.other:The next key has not signed ${n}:count:\u00a0provider versions yet.`;
}

/**
 * The signing keys of a local Terraform repository (formats/terraform.md R-TF-008, R-TF-013, R-TF-021), on the tab **Details** of its
 * page for every reader: the keys that sign the SHA256SUMS of every provider version, each named by its creation time with its state and
 * algorithm, its fingerprint and the key ID the clients print once they verified a signature behind the button of its row (R-UI-283),
 * and the armored public key, which `signing-key.asc` of the repository serves too. For someone who may manage the repository, a folded **Key rotation** below the list (details on demand): create
 * the next key (generated, or imported from an armored secret key), sign every stored provider version with it, promote it, or remove
 * it; a promotion and a removal ask first. While the next key has versions left to sign the list reads itself again (R-UI-213). A private
 * key is never part of an answer and never shown; an imported one is sent once, cleared from the form at once and, with its passphrase,
 * kept nowhere. Creating a key needs a recent sign-in, after which the way chosen is open again (Q-API-1400). The server enforces the
 * permission; `canManage` only decides what is offered.
 */
@Component({
  selector: 'quader-terraform-signing-keys',
  imports: [Busy, DataTable, Disclosure, ErrorNotice, HashDetails, Loading, NotKept, PublicKeys, TimePipe],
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
              <!-- A key is named by when it was created; its fingerprint and key ID stand behind the button (R-UI-283, Q-UI-1967). -->
              <th scope="row">
                <span class="key-name"
                  ><time [attr.datetime]="k.keyCreatedAt">{{ k.keyCreatedAt | time }}</time
                  ><quader-hash-details [hashes]="hashes(k)" [label]="fingerprintsLabel(k)"
                /></span>
              </th>
              <td>
                <span class="badge" [class.info]="k.state !== 'retired'">{{ stateText(k.state) }}</span>
              </td>
              <td translate="no">{{ typeText(k) }}</td>
            </tr>
          }
        </quader-data-table>
        <quader-public-keys [keys]="publicKeys()" [heading]="publicKeyHeading" [copyLabel]="copyPublicKey" />

        @if (canManage()) {
          <quader-disclosure
            class="rotation"
            [level]="3"
            i18n-heading="@@terraform.keys.rotation.heading"
            heading="Key rotation"
            i18n-hint="@@terraform.keys.rotation.hint"
            hint="Replace the signing key without interrupting installs."
            [note]="next() ? rotationNote : ''"
            [(expanded)]="rotationOpen"
            data-testid="terraform-rotation"
          >
            @if (next(); as n) {
              <p class="hint" data-testid="terraform-rotation-state">
                <span i18n="@@terraform.keys.rotation.since">Both keys sign every new provider version since</span>&ngsp;<time [attr.datetime]="n.createdAt">{{ n.createdAt | time }}</time>.
                @if (unsigned() > 0) {
                  {{ unsignedSentence() }}
                } @else {
                  <span i18n="@@terraform.keys.rotation.signed">The next key has signed every provider version: it can be promoted.</span>
                }
              </p>
              <div class="buttons">
                @if (unsigned() > 0) {
                  <button class="btn btn-default" type="button" [disabled]="busy()" [quaderBusy]="acting() === 'resign'" (click)="resign()" data-testid="terraform-resign" i18n="@@terraform.keys.rotation.resign">
                    Sign every version with the next key
                  </button>
                }
                <button class="btn btn-confirm" type="button" [disabled]="busy() || unsigned() > 0" [quaderBusy]="acting() === 'promote'" (click)="promote(n)" data-testid="terraform-promote" i18n="@@terraform.keys.rotation.promote">
                  Promote the next key
                </button>
                <button class="btn btn-default" type="button" [disabled]="busy()" [quaderBusy]="acting() === 'remove'" (click)="retire(n)" data-testid="terraform-remove-next" i18n="@@terraform.keys.rotation.remove">
                  Remove the next key
                </button>
              </div>
            } @else {
              <p class="hint" i18n="@@terraform.keys.rotation.intro">
                A next key signs every new provider version beside the primary key, and a job signs the stored ones with it. Once it has
                signed every version, promote it: the download answers name it from then on, and the old key is retired. Terraform and
                OpenTofu trust the key the answer names, so installs go on working and lock files keep their checksums.
              </p>
              <div class="buttons">
                <button class="btn btn-confirm" type="button" [disabled]="busy()" [quaderBusy]="acting() === 'generate'" (click)="generate()" data-testid="terraform-generate" i18n="@@terraform.keys.rotation.generate">
                  Generate a next key
                </button>
                <button class="btn btn-default" type="button" (click)="importing.set(!importing())" [attr.aria-expanded]="importing()" i18n="@@terraform.keys.rotation.import">
                  Import a key
                </button>
              </div>
              @if (importing()) {
                <div class="collapse-animated" animate.enter="collapse-in" animate.leave="collapse-out">
                  <form data-agent-form="createTerraformSigningKey" class="import" (submit)="$event.preventDefault(); doImport()" data-testid="terraform-import">
                    <div class="field">
                      <label class="field-label" for="terraform-import-key" i18n="@@terraform.keys.import.key">Armored secret key</label>
                      <textarea
                        id="terraform-import-key"
                        class="area-input key-input"
                        rows="8"
                        spellcheck="false"
                        autocomplete="off"
                        aria-describedby="terraform-import-key-d"
                        [value]="secret()"
                        (input)="secret.set($any($event.target).value); keyEdited()"
                      ></textarea>
                      <p id="terraform-import-key-d" class="hint" i18n="@@terraform.keys.import.hint">
                        An ECDSA key (P-256, P-384 or P-521) or an RSA key of at least 3072&nbsp;bits. It is sent once over this connection
                        and sealed on the server; it is never shown again.
                      </p>
                      @if (keyLost() && secret() === '') {
                        <quader-not-kept [text]="keyLostText" />
                      }
                    </div>
                    <div class="field">
                      <label class="field-label" for="terraform-import-pass" i18n="@@terraform.keys.import.pass">Passphrase</label>
                      <input
                        id="terraform-import-pass"
                        class="text-input field-w-name"
                        type="password"
                        autocomplete="off"
                        aria-describedby="terraform-import-pass-d"
                        [value]="passphrase()"
                        (input)="passphrase.set($any($event.target).value); keyEdited()"
                      />
                      <p id="terraform-import-pass-d" class="hint" i18n="@@terraform.keys.import.pass-hint">
                        Only if the key is protected. It is used once and never stored.
                      </p>
                    </div>
                    <button class="btn btn-confirm" type="submit" [disabled]="busy() || secret().trim() === ''" [quaderBusy]="acting() === 'import'" i18n="@@terraform.keys.import.submit">
                      Import as next key
                    </button>
                  </form>
                </div>
              }
            }
            @if (actionFailure(); as f) {
              @if (errorText(f); as text) {
                <p class="field-error" role="alert" data-testid="terraform-key-error">{{ text }}</p>
              } @else {
                <quader-error-notice [error]="f" />
              }
            }
          </quader-disclosure>
        }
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
    /* The fingerprints' button follows the time on its line (R-UI-175). */
    .key-name quader-hash-details {
      margin-inline-start: var(--quader-space-1);
    }
    .rotation {
      display: block;
      margin-block-start: var(--quader-space-4);
    }
    .buttons {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-3);
      margin-block: var(--quader-space-3);
    }
    /* The form is the item of the folding grid: without min-inline-size 0 the passphrase's fixed width would widen the grid's column
       past a narrow panel, since max-inline-size 100% does not count while the column is sized. */
    .import {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-3);
      max-width: 40rem;
      min-inline-size: 0;
    }
    .import .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
    }
    .import .hint {
      margin: 0;
    }
    .import > button {
      align-self: flex-start;
    }
  `,
})
export class TerraformSigningKeys {
  private readonly api = inject(TerraformApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly drafts = inject(DraftStore);
  private readonly injector = inject(Injector);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  /** The qualified name `<project>/<key>` of the repository. */
  readonly repository = input.required<string>();
  /** Whether to offer the rotation (the repository's `manage`, which the server enforces). */
  readonly canManage = input(false);

  protected readonly keys = signal<readonly TerraformSigningKey[] | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly actionFailure = signal<ApiError | null>(null);
  /** The change that runs; one at a time, and only its button shows the spinner (R-UI-217). */
  protected readonly acting = signal<Act | null>(null);
  protected readonly busy = computed(() => this.acting() !== null);
  protected readonly rotationOpen = signal(false);
  protected readonly importing = signal(false);
  protected readonly secret = signal('');
  protected readonly passphrase = signal('');
  /** The form is open again after the sign-in its import asked for, without the key: no draft holds one (R-UI-043). */
  protected readonly keyLost = signal(false);
  protected readonly keyLostText = keyNotKept();

  protected readonly next = computed(() => (this.keys() ?? []).find((k) => k.state === 'next') ?? null);
  protected readonly unsigned = computed(() => this.next()?.unsignedVersions ?? 0);
  protected readonly unsignedSentence = computed(() => unsignedText(this.unsigned()));
  /** The armored public keys below the table, of every key that is not retired (Q-UI-2062). */
  protected readonly publicKeys = computed<readonly PublicKeyBlock[]>(() =>
    (this.keys() ?? []).filter((k) => k.state !== 'retired').map((k) => ({ state: terraformKeyStateText(k.state), armored: k.publicKey })),
  );

  protected readonly caption = $localize`:@@terraform.keys.caption:Signing keys of this repository`;
  protected readonly copyPublicKey = $localize`:@@terraform.keys.copy-public-key:Copy public key`;
  protected readonly publicKeyHeading = $localize`:@@terraform.keys.public-key:Public key`;
  protected readonly rotationNote = $localize`:@@terraform.keys.rotation.note:In progress`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'created', label: $localize`:@@terraform.keys.col.created:Key created`, help: keyCreatedHelp() },
    { id: 'state', label: $localize`:@@terraform.keys.col.state:State` },
    { id: 'type', label: $localize`:@@terraform.keys.col.type:Type` },
  ];
  protected readonly stateText = terraformKeyStateText;
  protected readonly typeText = terraformKeyTypeText;
  /** A refusal of the key typed leaves once the key or its passphrase changes (R-UI-044); another failure stands. */
  protected keyEdited(): void {
    const code = this.actionFailure()?.code;
    if (code === 'terraform_key_in_use' || code === 'terraform_key_unsupported') this.actionFailure.set(null);
  }

  protected readonly errorText = terraformKeyErrorText;

  /** The key's fingerprint and the key ID the clients print once they verified a signature, behind the button of its row. */
  protected hashes(k: TerraformSigningKey): readonly HashFact[] {
    return [fingerprintFact(k.fingerprint), keyIdFact(k.keyId)];
  }

  protected fingerprintsLabel(k: TerraformSigningKey): string {
    return terraformKeyFingerprintsLabel(k);
  }

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    // The confirmation of a row is asked from that row's own button (R-AGENT-011).
    forms.registerOpener('promoteTerraformSigningKey', () => rowConfirmation('signing key'), destroyed);
    forms.registerOpener('retireTerraformSigningKey', () => rowConfirmation('signing key'), destroyed);
    // A next key is generated by its button or imported from the user's secret key: the form has nothing the assistant sets (R-AGENT-005).
    forms.register(
      {
        form: 'createTerraformSigningKey',
        values: () => ({}),
        fill: noteFill(
          'A next key is generated by the button Generate a next key, which the user presses; an imported key is a secret key the user pastes under Import a key, with its passphrase. The assistant fills neither.',
          'The next key is generated by a button or imported from a secret the user pastes.',
        ),
      },
      destroyed,
    );
    effect(() => {
      this.repository();
      untracked(() => void this.load());
    });
    // Once, when the panel first shows what it offers: a draft kept by an act of this page waits for the page that comes after the sign-in.
    const restore = effect(() => {
      if (!this.canManage() || !this.keys()) return;
      restore.destroy();
      untracked(() => this.restoreChoice());
    });
    // While the next key has versions left to sign, the job terraform-resign may be at work: the list reads itself again, fast at
    // first and slower the longer it lasts (R-UI-213). A view without a next key changes only by the person's own act.
    const signing = (): boolean => this.unsigned() > 0;
    const cadence = slowingWhile(signing);
    live({ reload: () => this.reload(), every: () => (signing() ? cadence() : null) });
  }

  /** Reads the keys; a failure before stays until the answer, so its notice stays in place while it reads again (R-UI-216). */
  protected async load(): Promise<void> {
    try {
      await this.reload();
      this.failure.set(null);
    } catch (e) {
      this.failure.set(asApiError(e));
    }
  }

  private async reload(): Promise<void> {
    const list = await this.api.signingKeys(this.repository());
    this.keys.set([...list].sort((a, b) => ORDER[a.state] - ORDER[b.state]));
  }

  /** Runs one change, then reads the list again: the server's state is the truth after any answer, also a refusal. */
  private async act(which: Act, op: () => Promise<unknown>, done: string): Promise<boolean> {
    if (this.busy()) return false;
    this.acting.set(which);
    this.actionFailure.set(null);
    try {
      await op();
      this.notifier.status(done);
      return true;
    } catch (e) {
      const error = asApiError(e);
      this.actionFailure.set(error);
      if ((which === 'generate' || which === 'import') && error.code === 'reauthentication_required') {
        this.drafts.keep({ choice: which } satisfies NextKeyDraft, NEXT_KEY_DRAFT);
      }
      return false;
    } finally {
      this.acting.set(null);
      await this.load();
    }
  }

  /** After the sign-in the creation of a key asked for, the way chosen is open again (R-UI-042); a key to import is pasted again. */
  private restoreChoice(): void {
    const draft = this.drafts.take<NextKeyDraft>(NEXT_KEY_DRAFT);
    if (!draft || this.next()) return;
    this.rotationOpen.set(true);
    if (draft.choice === 'import') {
      this.importing.set(true);
      this.keyLost.set(true);
    }
    this.notifier.status(nextKeyAgain(draft.choice));
    afterNextRender(() => (this.host.querySelector('form.import') ?? this.host.querySelector('.buttons'))?.scrollIntoView?.({ block: 'center' }), {
      injector: this.injector,
    });
  }

  protected async generate(): Promise<void> {
    await this.act(
      'generate',
      () => this.api.createSigningKey(this.repository(), { generate: true }),
      $localize`:@@terraform.keys.done.created:The next key was created. It signs every new provider version, and a job signs the stored ones.`,
    );
  }

  protected async doImport(): Promise<void> {
    const privateKey = this.secret();
    this.keyLost.set(false);
    const passphrase = this.passphrase();
    const body: TerraformSigningKeyCreate = passphrase === '' ? { privateKey } : { privateKey, passphrase };
    const ok = await this.act(
      'import',
      () => this.api.createSigningKey(this.repository(), body),
      $localize`:@@terraform.keys.done.imported:The key was imported as the next key. It signs every new provider version, and a job signs the stored ones.`,
    );
    // The secret leaves the form whatever the answer was; a refused key is pasted again.
    this.secret.set('');
    this.passphrase.set('');
    if (ok) this.importing.set(false);
  }

  protected async resign(): Promise<void> {
    await this.act(
      'resign',
      () => this.api.resign(this.repository()),
      $localize`:@@terraform.keys.done.resign:The job that signs every provider version with the next key was started.`,
    );
  }

  protected async promote(k: TerraformSigningKey): Promise<void> {
    const answer = await this.confirm.ask({
      agentForm: 'promoteTerraformSigningKey',
      title: $localize`:@@terraform.keys.promote.title:Promote the next key`,
      lines: [
        $localize`:@@terraform.keys.promote.line1:The next key, created ${keyDate(k)}:date:, becomes the primary key: every download answer names it from then on. The old primary key is retired and its private key is erased.`,
        $localize`:@@terraform.keys.promote.line2:Terraform and OpenTofu trust the key the answer names, so installs go on working and lock files keep their checksums.`,
      ],
      confirmLabel: $localize`:@@terraform.keys.promote.confirm:Promote`,
    });
    if (answer) {
      await this.act(
        'promote',
        () => this.api.promoteSigningKey(this.repository()),
        $localize`:@@terraform.keys.done.promoted:The next key is the primary key now.`,
      );
    }
  }

  protected async retire(k: TerraformSigningKey): Promise<void> {
    const answer = await this.confirm.ask({
      agentForm: 'retireTerraformSigningKey',
      title: $localize`:@@terraform.keys.remove.title:Remove the next key`,
      lines: [
        $localize`:@@terraform.keys.remove.line1:The next key, created ${keyDate(k)}:date:, stops signing and leaves the key file clients fetch. Its private key and its signatures are erased, and the key cannot be imported again.`,
      ],
      confirmLabel: $localize`:@@terraform.keys.remove.confirm:Remove the key`,
    });
    if (answer) {
      await this.act(
        'remove',
        () => this.api.retireSigningKey(this.repository(), k.fingerprint),
        $localize`:@@terraform.keys.done.removed:The next key was removed.`,
      );
    }
  }
}
