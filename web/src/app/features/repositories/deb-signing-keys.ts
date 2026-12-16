import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { TimePipe } from '../../shared/time-pipe';
import { Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { AgentForms, noteFill, rowConfirmation } from '../../shared/agent-fill';
import { DebApi, DebSigningKey, DebSigningKeyState } from '../../api/deb-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { HashDetails, HashFact, fingerprintFact } from '../../shared/ui/hash-details';
import { formatTime } from '../../shared/time-format';
import { Loading } from '../../shared/ui/loading';
import { Busy } from '../../shared/ui/busy';
import { PublicKeyBlock, PublicKeys } from './public-keys';

/** When a key was created: its name wherever the panel names one key, its fingerprint a detail behind its button (R-UI-283, Q-UI-1967). */
function keyDate(k: DebSigningKey): string {
  return formatTime(k.keyCreatedAt, { part: 'date' });
}

const ORDER: Readonly<Record<DebSigningKeyState, number>> = { primary: 0, next: 1, withheld: 2, retired: 3 };

/** The words of a key state; the colour is a second signal, never the only one (R-UI-044). */
export function keyStateText(state: DebSigningKeyState): string {
  switch (state) {
    case 'primary':
      return $localize`:@@deb.key.state.primary:Primary`;
    case 'next':
      return $localize`:@@deb.key.state.next:Next`;
    case 'withheld':
      return $localize`:@@deb.key.state.withheld:Withheld`;
    default:
      return $localize`:@@deb.key.state.retired:Retired`;
  }
}

function stateSentence(state: DebSigningKeyState): string {
  switch (state) {
    case 'primary':
      return $localize`:@@deb.key.state.primary.text:Signs every index and is served to clients.`;
    case 'next':
      return $localize`:@@deb.key.state.next.text:Co-signs every index and is served to clients, until it is promoted or removed.`;
    case 'withheld':
      return $localize`:@@deb.key.state.withheld.text:A restore withheld this key. It neither signs nor is served; its private key is kept until you confirm the retirement or reinstate it.`;
    default:
      return $localize`:@@deb.key.state.retired.text:Neither signs nor is served; its private key is erased. The certificate stays as the record of what signed.`;
  }
}

/** What the panel says about the refusals of the key operations; an unknown code is the shared error notice. */
export function keyErrorText(error: ApiError): string | null {
  switch (error.code) {
    case 'deb_key_in_use':
      return $localize`:@@deb.key.err.in-use:This key is already known to Quader, in this or another repository, in some state. A retired or withheld key cannot come back by import.`;
    case 'deb_key_unsupported':
      return $localize`:@@deb.key.err.unsupported:Quader cannot use this key. It needs an EdDSALegacy (Ed25519) or RSA primary key of at least 3072\u00a0bits that can sign, is not revoked, has no expiry, was not created in the future and has no signing subkeys.`;
    case 'deb_key_state':
      return $localize`:@@deb.key.err.state:The key is not in a state that allows this. Reload the list and try again.`;
    case 'deb_no_next_key':
      return $localize`:@@deb.key.err.no-next:There is no next key to promote.`;
    default:
      return null;
  }
}

/**
 * The signing keys of a local or virtual Debian repository (R-DEB-015, R-DEB-017, R-DEB-032, R-DEB-030): the list of the keys named by
 * their creation time, each with its state, algorithm, origin and the time it entered its state, its fingerprint behind the button of its
 * row (R-UI-283), and the public certificates, and, for someone who may manage the repository, the rotation: create the
 * next key (generated, or imported from an armored secret key), promote it, remove it, and confirm or reinstate a key a restore
 * withheld. A private key is never part of an answer and is never shown; an imported one is sent once, cleared from the form at
 * once and, with its passphrase, kept nowhere. The server enforces the permission; `canManage` only decides what is offered.
 */
@Component({
  selector: 'quader-deb-signing-keys',
  imports: [Busy, Loading, CdkMenu, CdkMenuItem, CdkMenuTrigger, TimePipe, DataTable, ErrorNotice, HashDetails, PublicKeys],
  template: `
    <section class="keys" aria-labelledby="deb-keys-heading">
      <h2 id="deb-keys-heading" class="visually-hidden" i18n="@@deb.keys.heading">Signing keys</h2>
      <p class="hint" i18n="@@deb.keys.intro">
        Every index of this repository is signed. Clients trust the key through the key file the setup snippet installs. To change the
        key without breaking clients, create a next key, let the clients replace their key file while both keys sign, then promote the
        next key.
      </p>

      @if (failure(); as f) {
        <quader-error-notice [error]="f" (retry)="load()" />
      } @else if (keys(); as list) {
        @if (!primary()) {
          <p class="banner-warning" role="status" data-testid="deb-no-primary">
            <span class="material-icons inline warn" aria-hidden="true">warning</span>
            <span i18n="@@deb.keys.no-primary">
              This repository has no primary key, so its builds publish nothing and the last published indexes stay served. Reinstate
              a withheld key, or create a next key and promote it.
            </span>
          </p>
        }
        @if (hasWithheld()) {
          <p class="banner-warning" role="status" data-testid="deb-withheld-note">
            <span class="material-icons inline warn" aria-hidden="true">warning</span>
            <span i18n="@@deb.keys.withheld-note">
              A restore withheld a key because the journal records its retirement. Confirm the retirement to erase the private key, or
              reinstate the key if the entry is wrong.
            </span>
          </p>
        }
        @if (next(); as n) {
          <p class="hint" role="note" data-testid="deb-overlap">
            <span i18n="@@deb.keys.overlap">Both keys sign since</span>&ngsp;<time [attr.datetime]="n.createdAt">{{ n.createdAt | time }}</time>.&ngsp;<span i18n="@@deb.keys.overlap-hint">Quader cannot know which clients replaced their key file. A client that holds only the old key fails to update after the promotion.</span>
          </p>
        }

        <quader-data-table [caption]="caption" [columns]="columns()" [empty]="list.length === 0" data-testid="deb-key-table">
          @for (k of list; track k.fingerprint) {
            <tr [attr.data-state]="k.state">
              <!-- A key is named by when it was created; its fingerprint, to compare through a second channel, stands behind the button
                   (R-DEB-018, R-UI-283). -->
              <th scope="row">
                <span class="key-name"
                  ><time [attr.datetime]="k.keyCreatedAt">{{ k.keyCreatedAt | time }}</time
                  ><quader-hash-details [hashes]="hashes(k)" [label]="fingerprintsLabel(k)"
                /></span>
              </th>
              <td>
                <span class="badge" [class.info]="k.state === 'primary' || k.state === 'next'" [class.warn]="k.state === 'withheld'" [attr.title]="sentence(k.state)">{{ stateText(k.state) }}</span>
              </td>
              <td translate="no">{{ typeText(k) }}</td>
              <td>{{ k.origin === 'imported' ? importedText : generatedText }}</td>
              <td>
                @if (since(k); as at) {
                  <time [attr.datetime]="at">{{ at | time }}</time>
                } @else {
                  –
                }
              </td>
              @if (canManage()) {
                <!-- A next and a withheld key have two actions each: the row's menu (R-UI-163, Q-UI-643); the primary and a retired
                     key have none. Every action that erases a private key asks first. -->
                <td class="actions">
                  @if (k.state === 'next' || k.state === 'withheld') {
                    <button
                      class="btn btn-tertiary btn-icon"
                      type="button"
                      [disabled]="busy()" [quaderBusy]="busy()"
                      [attr.aria-label]="actionsLabel(k)"
                      [cdkMenuTriggerFor]="keyMenu"
                    >
                      <span class="material-icons" aria-hidden="true">more_vert</span>
                    </button>
                    <ng-template #keyMenu>
                      <div class="menu" cdkMenu>
                        @if (k.state === 'next') {
                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="promote(k)" i18n="@@deb.keys.promote">Promote</button>
                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="retire(k)" i18n="@@deb.keys.remove">Remove</button>
                        } @else {
                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="reinstate(k)" i18n="@@deb.keys.reinstate">Reinstate</button>
                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="retire(k)" i18n="@@deb.keys.confirm-retirement">Confirm retirement</button>
                        }
                      </div>
                    </ng-template>
                  }
                </td>
              }
            </tr>
          }
        </quader-data-table>
        <quader-public-keys [keys]="certificates()" [heading]="certificateHeading" [copyLabel]="copyCertificate" />

        @if (actionFailure(); as f) {
          @if (errorText(f); as text) {
            <p class="field-error" role="alert" data-testid="deb-key-error">{{ text }}</p>
          } @else {
            <quader-error-notice [error]="f" />
          }
        }

        @if (canManage()) {
          <h3 i18n="@@deb.keys.next.heading">Next key</h3>
          @if (next()) {
            <p class="hint" i18n="@@deb.keys.next.exists">
              A next key exists. Promote it or remove it before you create another.
            </p>
          } @else {
            <p class="hint" i18n="@@deb.keys.next.intro">
              Creating a next key starts the overlap: from the next build both keys sign every index.
            </p>
            <div class="buttons">
              <button class="btn btn-confirm" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="generate()" data-testid="deb-generate" i18n="@@deb.keys.generate">
                Generate a next key
              </button>
              <button class="btn btn-default" type="button" [disabled]="busy()" (click)="importing.set(!importing())" [attr.aria-expanded]="importing()" i18n="@@deb.keys.import">
                Import a key
              </button>
            </div>
            @if (importing()) {
              <div class="collapse-animated" animate.enter="collapse-in" animate.leave="collapse-out">
              <form data-agent-form="createDebSigningKey" class="import" (submit)="$event.preventDefault(); doImport()" data-testid="deb-import">
                <div class="field">
                  <label class="field-label" for="deb-import-key" i18n="@@deb.keys.import.key">Armored secret key</label>
                  <textarea
                    id="deb-import-key"
                    class="area-input"
                    rows="8"
                    spellcheck="false"
                    autocomplete="off"
                    aria-describedby="deb-import-key-d"
                    [value]="secret()"
                    (input)="secret.set($any($event.target).value)"
                  ></textarea>
                  <p id="deb-import-key-d" class="hint" i18n="@@deb.keys.import.hint">
                    For an archive whose clients already trust a key. It is sent once over this connection and sealed on the server;
                    it is never shown again.
                  </p>
                </div>
                <div class="field">
                  <label class="field-label" for="deb-import-pass" i18n="@@deb.keys.import.pass">Passphrase</label>
                  <input
                    id="deb-import-pass"
                    class="text-input field-w-name"
                    type="password"
                    autocomplete="off"
                    aria-describedby="deb-import-pass-d"
                    [value]="passphrase()"
                    (input)="passphrase.set($any($event.target).value)"
                  />
                  <p id="deb-import-pass-d" class="hint" i18n="@@deb.keys.import.pass-hint">
                    Only if the key is protected. It is used once and never stored.
                  </p>
                </div>
                <button class="btn btn-confirm" type="submit" [disabled]="busy() || secret().trim() === ''" [quaderBusy]="busy()" i18n="@@deb.keys.import.submit">
                  Import as next key
                </button>
              </form>
              </div>
            }
          }
        }
      } @else {
        <quader-loading i18n="@@deb.keys.loading">Loading the keys.</quader-loading>
      }
    </section>
  `,
  styles: `
    .keys {
      margin-block-end: var(--quader-space-6);
    }
    /* The fingerprint's button follows the time on its line (R-UI-175). */
    .key-name quader-hash-details {
      margin-inline-start: var(--quader-space-1);
    }
    h3 {
      margin-block: var(--quader-space-4) var(--quader-space-2);
      font: var(--quader-type-title-small);
    }
    .actions {
      white-space: nowrap;
    }
    .buttons {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-3);
      margin-block: var(--quader-space-3);
    }
    .import {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-3);
      max-width: 40rem;
    }
  `,
})
export class DebSigningKeys {
  private readonly api = inject(DebApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);

  /** The qualified name `<project>/<key>` of the repository. */
  readonly key = input.required<string>();
  /** Whether to offer the changes (the repository's `manage`, which the server enforces). */
  readonly canManage = input(false);

  protected readonly keys = signal<readonly DebSigningKey[] | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly actionFailure = signal<ApiError | null>(null);
  protected readonly busy = signal(false);
  protected readonly importing = signal(false);
  protected readonly secret = signal('');
  protected readonly passphrase = signal('');

  protected readonly primary = computed(() => (this.keys() ?? []).some((k) => k.state === 'primary'));
  protected readonly next = computed(() => (this.keys() ?? []).find((k) => k.state === 'next') ?? null);
  protected readonly hasWithheld = computed(() => (this.keys() ?? []).some((k) => k.state === 'withheld'));

  protected readonly certificateHeading = $localize`:@@deb.keys.certificate:Public certificate`;
  protected readonly copyCertificate = $localize`:@@deb.keys.copy-certificate:Copy public certificate`;
  /** The armored certificates below the table, of every key that is not retired (Q-UI-2062). */
  protected readonly certificates = computed<readonly PublicKeyBlock[]>(() =>
    (this.keys() ?? []).filter((k) => k.state !== 'retired').map((k) => ({ state: keyStateText(k.state), armored: k.publicKey })),
  );
  protected readonly importedText = $localize`:@@deb.keys.origin.imported:Imported`;
  protected readonly generatedText = $localize`:@@deb.keys.origin.generated:Generated`;
  protected readonly caption = $localize`:@@deb.keys.caption:Signing keys of this repository`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'created', label: $localize`:@@deb.keys.col.created:Key created` },
    { id: 'state', label: $localize`:@@deb.keys.col.state:State` },
    { id: 'type', label: $localize`:@@deb.keys.col.type:Type` },
    { id: 'origin', label: $localize`:@@deb.keys.col.origin:Origin` },
    { id: 'since', label: $localize`:@@deb.keys.col.since:In this state since` },
    ...(this.canManage()
      ? [{ id: 'actions', label: $localize`:@@deb.keys.col.actions:Actions`, hideLabel: true }]
      : []),
  ]);
  protected readonly stateText = keyStateText;
  protected readonly sentence = stateSentence;
  protected readonly errorText = keyErrorText;

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    // The confirmation of a row is asked from that row's own button (R-AGENT-011).
    forms.registerOpener('promoteDebSigningKey', () => rowConfirmation('signing key'), destroyed);
    forms.registerOpener('retireDebSigningKey', () => rowConfirmation('signing key'), destroyed);
    // A next key is generated by its button or imported from the user's secret key: the form has nothing the assistant sets (R-AGENT-005).
    forms.register(
      {
        form: 'createDebSigningKey',
        values: () => ({}),
        fill: noteFill(
          'A next key is generated by the button Generate a next key, which the user presses; an imported key is a secret key the user pastes under Import a key, with its passphrase. The assistant fills neither.',
          'The next key is generated by a button or imported from a secret the user pastes.',
        ),
      },
      destroyed,
    );
    effect(() => {
      this.key();
      untracked(() => void this.load());
    });
  }

  /** The menu of a key's row, named by the key as the row names it (R-UI-163, R-UI-283). */
  protected actionsLabel(k: DebSigningKey): string {
    return $localize`:@@deb.keys.actions-of:Actions for the key created ${keyDate(k)}:date:`;
  }

  /** The key's fingerprint, whole, to compare with what a client installed (R-DEB-018). */
  protected hashes(k: DebSigningKey): readonly HashFact[] {
    return [fingerprintFact(k.fingerprint)];
  }

  protected fingerprintsLabel(k: DebSigningKey): string {
    return $localize`:@@deb.keys.fingerprints-of:Fingerprint of the key created ${keyDate(k)}:date:`;
  }

  protected typeText(k: DebSigningKey): string {
    return k.algorithm === 22 ? 'EdDSA Ed25519' : `RSA ${k.bits}`;
  }

  /** The time the key entered its state, as far as the answer says. */
  protected since(k: DebSigningKey): string | null {
    switch (k.state) {
      case 'primary':
        return k.promotedAt ?? k.createdAt;
      case 'next':
        return k.createdAt;
      case 'withheld':
        return k.withheldAt ?? null;
      default:
        return k.retiredAt ?? null;
    }
  }

  /** Reads the keys; a failure before stays until the answer, so its notice stays in place while it reads again (R-UI-216). */
  protected async load(): Promise<void> {
    try {
      const list = await this.api.signingKeys(this.key());
      this.keys.set([...list].sort((a, b) => ORDER[a.state] - ORDER[b.state]));
      this.failure.set(null);
    } catch (e) {
      this.failure.set(asApiError(e));
    }
  }

  /** Runs one key operation, then reads the list again: the server's state is the truth after any answer, also a refusal. */
  private async act(op: () => Promise<unknown>, done: string): Promise<boolean> {
    if (this.busy()) return false;
    this.busy.set(true);
    this.actionFailure.set(null);
    try {
      await op();
      this.notifier.status(done);
      return true;
    } catch (e) {
      this.actionFailure.set(asApiError(e));
      return false;
    } finally {
      this.busy.set(false);
      await this.load();
    }
  }

  protected async generate(): Promise<void> {
    await this.act(
      () => this.api.createSigningKey(this.key(), { generate: true }),
      $localize`:@@deb.keys.done.created:The next key was created. Both keys sign from the next build.`,
    );
  }

  protected async doImport(): Promise<void> {
    const privateKey = this.secret();
    const passphrase = this.passphrase();
    const body = passphrase === '' ? { privateKey } : { privateKey, passphrase };
    const ok = await this.act(
      () => this.api.createSigningKey(this.key(), body),
      $localize`:@@deb.keys.done.imported:The key was imported as the next key. Both keys sign from the next build.`,
    );
    // The secret leaves the form whatever the answer was; a refused key is pasted again.
    this.secret.set('');
    this.passphrase.set('');
    if (ok) this.importing.set(false);
  }

  protected async promote(k: DebSigningKey): Promise<void> {
    const answer = await this.confirm.ask({
      agentForm: 'promoteDebSigningKey',
      title: $localize`:@@deb.keys.promote.title:Promote the next key`,
      lines: [
        $localize`:@@deb.keys.promote.line1:The next key, created ${keyDate(k)}:date:, becomes the primary key. The old primary key is retired: it stops signing, leaves the key file clients fetch and its private key is erased.`,
        $localize`:@@deb.keys.promote.line2:A client that never replaced its key file fails to update from then on.`,
      ],
      confirmLabel: $localize`:@@deb.keys.promote.confirm:Promote`,
    });
    if (answer) {
      await this.act(
        () => this.api.promoteSigningKey(this.key()),
        $localize`:@@deb.keys.done.promoted:The key was promoted.`,
      );
    }
  }

  protected async retire(k: DebSigningKey): Promise<void> {
    const withheld = k.state === 'withheld';
    const answer = await this.confirm.ask({
      agentForm: 'retireDebSigningKey',
      title: withheld
        ? $localize`:@@deb.keys.confirm.title:Confirm the retirement of the key`
        : $localize`:@@deb.keys.remove.title:Remove the next key`,
      lines: [
        withheld
          ? $localize`:@@deb.keys.confirm.line1:The key created ${keyDate(k)}:date: is retired and its private key is erased. This cannot be undone.`
          : $localize`:@@deb.keys.remove.line1:The next key, created ${keyDate(k)}:date:, stops signing and leaves the key file clients fetch. Its private key is erased and the key cannot be imported again.`,
      ],
      confirmLabel: withheld
        ? $localize`:@@deb.keys.confirm.confirm:Retire the key`
        : $localize`:@@deb.keys.remove.confirm:Remove the key`,
    });
    if (answer) {
      await this.act(
        () => this.api.retireSigningKey(this.key(), k.fingerprint),
        $localize`:@@deb.keys.done.retired:The key was retired.`,
      );
    }
  }

  protected async reinstate(k: DebSigningKey): Promise<void> {
    await this.act(
      () => this.api.reinstateSigningKey(this.key(), k.fingerprint),
      $localize`:@@deb.keys.done.reinstated:The key was reinstated.`,
    );
  }
}
