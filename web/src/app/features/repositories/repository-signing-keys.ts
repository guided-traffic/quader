import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { TimePipe } from '../../shared/time-pipe';
import { Component, DestroyRef, ElementRef, Injector, afterNextRender, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { AgentForms, noteFill, rowConfirmation } from '../../shared/agent-fill';
import { FormatDescriptor } from '../../api/repositories-api';
import { KeyRotation, SigningKey, SigningKeyList, SigningKeyState, SigningKeysApi } from '../../api/signing-keys-api';
import { ServerAddress, protocolPath } from '../../core/server-address';
import { CopyButton } from '../../shared/copy-button';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { Confirm } from '../../shared/confirm-dialog';
import { DraftStore } from '../../shared/drafts';
import { NotKept } from '../../shared/not-kept';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { HashDetails, HashFact, fingerprintFact, keyIdFact } from '../../shared/ui/hash-details';
import { formatTime } from '../../shared/time-format';
import { Loading } from '../../shared/ui/loading';
import { Busy } from '../../shared/ui/busy';
import { NEXT_KEY_DRAFT, NextKeyDraft, PublicKeyBlock, PublicKeys, keyCreatedHelp, keyNotKept, nextKeyAgain } from './public-keys';
import { CodeWindow } from '../../shared/code/code-window';

/** When a key was created: its name wherever the panel names one key, its fingerprint a detail behind its button (R-UI-283, Q-UI-1967). */
function keyDate(k: SigningKey): string {
  return formatTime(k.keyCreatedAt, { part: 'date' });
}

const ORDER: Readonly<Record<SigningKeyState, number>> = { primary: 0, next: 1, withheld: 2, retired: 3 };

/** The words of a key state; the colour is a second signal, never the only one (R-UI-044). */
export function keyStateText(state: SigningKeyState): string {
  switch (state) {
    case 'primary':
      return $localize`:@@signing-key.state.primary:Primary`;
    case 'next':
      return $localize`:@@signing-key.state.next:Next`;
    case 'withheld':
      return $localize`:@@signing-key.state.withheld:Withheld`;
    default:
      return $localize`:@@signing-key.state.retired:Retired`;
  }
}

/**
 * The commands a client runs during an announcement to take the next key (formats/rpm.md R-RPM-008): the key file fetched again to the
 * path the setup wrote it to (R-RPM-025), with the token of QUADER_TOKEN off the command line under the user name the setup writes when
 * it knows none (any name reads with a token), and imported again for zypper. Null for another format, whose clients take the key from
 * the setup's own step again, or without an address.
 */
export function keyRefetchCommand(format: string | undefined, key: string, url: string | null): string | null {
  if (format !== 'rpm' || url === null) return null;
  const file = `/etc/pki/rpm-gpg/RPM-GPG-KEY-quader-${key.replace('/', '-')}`;
  return [
    `printf 'user = "%s:%s"\\n' quader "\${QUADER_TOKEN}" | sudo curl -fsS --config - -o ${file} ${url}`,
    `sudo rpm --import ${file}  # zypper`,
  ].join('\n');
}

const DAY_MS = 86_400_000;

/**
 * How long the next key has been served, in the promotion's confirmation (formats/rpm.md R-RPM-008, R-UI-290, Q-UI-2406): whole days
 * from `createdAt`, when the repository took the key as its next key. From that transaction the key file serves it (a key change builds
 * at once), so it is the announcement; `keyCreatedAt`, the key's own creation, may lie years back for an imported key. For co-sign the
 * same span is how long both keys have signed.
 */
export function rotationSpanText(rotation: KeyRotation, since: string, now: number): string {
  const days = Math.max(0, Math.floor((now - Date.parse(since)) / DAY_MS));
  if (rotation === 'co-sign') {
    if (days === 0) return $localize`:@@signing-keys.promote.span.co-sign.none:Both keys have signed for less than a day.`;
    if (days === 1) return $localize`:@@signing-keys.promote.span.co-sign.one:Both keys have signed for 1\u00a0day.`;
    return $localize`:@@signing-keys.promote.span.co-sign:Both keys have signed for ${days}:days:\u00a0days.`;
  }
  if (days === 0) return $localize`:@@signing-keys.promote.span.announce.none:The key file has announced the next key for less than a day.`;
  if (days === 1) return $localize`:@@signing-keys.promote.span.announce.one:The key file has announced the next key for 1\u00a0day.`;
  return $localize`:@@signing-keys.promote.span.announce:The key file has announced the next key for ${days}:days:\u00a0days.`;
}

function stateSentence(state: SigningKeyState, rotation: KeyRotation): string {
  switch (state) {
    case 'primary':
      return $localize`:@@signing-key.state.primary.text:Signs every index and is served to clients.`;
    case 'next':
      return rotation === 'co-sign'
        ? $localize`:@@signing-keys.state.next.co-sign:Co-signs every index and is served to clients, until it is promoted or removed.`
        : $localize`:@@signing-keys.state.next.announce:Is served to clients beside the primary key and signs nothing, until it is promoted or removed.`;
    case 'withheld':
      return $localize`:@@signing-key.state.withheld.text:A restore withheld this key. It neither signs nor is served; its private key is kept until you confirm the retirement or reinstate it.`;
    default:
      return $localize`:@@signing-key.state.retired.text:Neither signs nor is served; its private key is erased. The certificate stays as the record of what signed.`;
  }
}

type KeyKind = SigningKeyList['kind'];

/**
 * What the panel says about the refusals of the key operations; an unknown code is the shared error notice. The refusal of an import names
 * the rules of the format's key kind (R-REPO-080): OpenPGP's certificate, or apk's raw RSA key (R-APK-010, Q-UI-2365).
 */
export function keyErrorText(error: ApiError, kind: KeyKind = 'openpgp'): string | null {
  switch (error.code) {
    case 'signing_key_known':
      return $localize`:@@signing-key.err.in-use:This key is already known to Quader, in this or another repository, in some state. A retired or withheld key cannot come back by import.`;
    case 'signing_key_unsupported':
      return kind === 'rsa'
        ? $localize`:@@signing-key.err.unsupported.rsa:Quader cannot use this key. It needs an RSA private key of 2048 to 8192\u00a0bits in PEM, as PKCS#1 or PKCS#8; an encrypted PKCS#8 key needs PBKDF2 of at most 1,000,000\u00a0iterations and AES-CBC, and its passphrase.`
        : $localize`:@@signing-key.err.unsupported:Quader cannot use this key. It needs an EdDSALegacy (Ed25519) or RSA primary key of at least 3072\u00a0bits that can sign, is not revoked, has no expiry, was not created in the future and has no signing subkeys.`;
    case 'signing_key_state':
      return $localize`:@@signing-keys.err.state:The key is not in a state that allows this, or there is no next key to promote. The list shows the keys as they are now.`;
    default:
      return null;
  }
}

/**
 * The signing keys of a local or virtual repository whose format signs its index (R-UI-290, R-API-089, R-REPO-080): the list of the
 * keys named by their creation time, each with its state, algorithm, origin and the time it entered its state, its fingerprint behind the
 * button of its row (R-UI-283), the public certificates and the address of the key file clients fetch (apk's kind `rsa`: one file per
 * served key, its key id beside the fingerprint, Q-UI-2365), and, for someone who may manage
 * the repository, the rotation as the format's model has it (co-sign: both keys sign while the next key exists; announce: the next key
 * is served and signs nothing until it is promoted): create the next key (generated, or imported from an armored secret key), promote
 * it, remove it, and confirm or reinstate a key a restore withheld. A private key is never part of an answer and is never shown; an imported one is sent once, cleared from the form at
 * once and, with its passphrase, kept nowhere. Creating a key needs a recent sign-in, after which the way chosen is open again (Q-API-1400).
 * The server enforces the permission; `canManage` only decides what is offered.
 */
@Component({
  selector: 'quader-repository-signing-keys',
  imports: [Busy, Loading, CdkMenu, CdkMenuItem, CdkMenuTrigger, CopyButton, TimePipe, DataTable, ErrorNotice, HashDetails, NotKept, PublicKeys, CodeWindow],
  template: `
    <section class="keys" aria-labelledby="signing-keys-heading">
      <h2 id="signing-keys-heading" class="visually-hidden" i18n="@@signing-keys.heading">Signing keys</h2>

      @if (failure(); as f) {
        <quader-error-notice [error]="f" (retry)="load()" />
      } @else if (keys(); as list) {
        <!-- What the format's rotation means for clients, in one sentence (R-UI-290). -->
        @if (rotation() === 'co-sign') {
          <p class="hint" i18n="@@signing-keys.intro">
            Every index of this repository is signed. Clients trust the key through the key file the setup snippet installs. To change the
            key without breaking clients, create a next key, let the clients replace their key file while both keys sign, then promote the
            next key.
          </p>
        } @else {
          <p class="hint" i18n="@@signing-keys.intro.announce">
            Every index of this repository is signed by its primary key alone. To change the key, create a next key: the key file then
            announces it beside the primary key. Clients that keep the key in a file fetch the file again before you promote the next
            key; a client that holds only the old key fails to update after the promotion.
          </p>
        }
        @if (!primary()) {
          <p class="banner-warning" role="status" data-testid="signing-no-primary">
            <span class="material-icons inline warn" aria-hidden="true">warning</span>
            <span i18n="@@signing-keys.no-primary">
              This repository has no primary key, so its builds publish nothing and the last published indexes stay served. Reinstate
              a withheld key, or create a next key and promote it.
            </span>
          </p>
        }
        @if (hasWithheld()) {
          <p class="banner-warning" role="status" data-testid="signing-withheld-note">
            <span class="material-icons inline warn" aria-hidden="true">warning</span>
            <span i18n="@@signing-keys.withheld-note">
              A restore withheld a key because the journal records its retirement. Confirm the retirement to erase the private key, or
              reinstate the key if the entry is wrong.
            </span>
          </p>
        }
        @if (next(); as n) {
          <p class="hint" role="note" data-testid="signing-overlap">
            @if (rotation() === 'co-sign') {
              <span i18n="@@signing-keys.overlap">Both keys sign since</span>&ngsp;<time [attr.datetime]="n.createdAt">{{ n.createdAt | time }}</time>.&ngsp;<span i18n="@@signing-keys.overlap-hint">Quader cannot know which clients replaced their key file. A client that holds only the old key fails to update after the promotion.</span>
            } @else {
              <span i18n="@@signing-keys.announced">The next key is announced since</span>&ngsp;<time [attr.datetime]="n.createdAt">{{ n.createdAt | time }}</time>.&ngsp;<span i18n="@@signing-keys.announced-hint">Quader cannot know which clients fetched the key file again. A client that holds only the old key fails to update after the promotion.</span>
            }
          </p>
          @if (refetch(); as command) {
            <!-- The command a client of the setup's key file runs during the announcement (formats/rpm.md R-RPM-008, R-RPM-025). -->
            <p class="hint" i18n="@@signing-keys.refetch">Each client fetches the key file again with this command; zypper also imports it.</p>
            <quader-code-window [content]="command" language="shell" [fileName]="null" data-testid="signing-refetch" />
          }
        }

        <quader-data-table [caption]="caption" [columns]="columns()" [empty]="list.length === 0" data-testid="signing-key-table">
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
                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="promote(k)" i18n="@@signing-keys.promote">Promote</button>
                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="retire(k)" i18n="@@signing-keys.remove">Remove</button>
                        } @else {
                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="reinstate(k)" i18n="@@signing-keys.reinstate">Reinstate</button>
                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="retire(k)" i18n="@@signing-keys.confirm-retirement">Confirm retirement</button>
                        }
                      </div>
                    </ng-template>
                  }
                </td>
              }
            </tr>
          }
        </quader-data-table>
        <quader-public-keys [keys]="certificates()" [heading]="certificateHeading()" [copyLabel]="copyCertificate()" />
        @for (file of keyFiles(); track file.url) {
          <!-- The key file's address, as the setup names it (R-UI-290); the address breaks where it must, its Copy stays beside it. -->
          <p class="key-file" data-testid="signing-key-file">
            <span>{{ file.label }}</span>&ngsp;<span class="key-file-line"
              ><code translate="no">{{ file.url }}</code
              ><quader-copy-button class="on-line" [value]="file.url" [label]="file.copy" [quiet]="true"
            /></span>
          </p>
        }

        @if (actionFailure(); as f) {
          @if (errorText(f); as text) {
            <p class="field-error" role="alert" data-testid="signing-key-error">{{ text }}</p>
          } @else {
            <quader-error-notice [error]="f" />
          }
        }

        @if (canManage()) {
          <h3 i18n="@@signing-keys.next.heading">Next key</h3>
          @if (next()) {
            <p class="hint" i18n="@@signing-keys.next.exists">
              A next key exists. Promote it or remove it before you create another.
            </p>
          } @else {
            @if (rotation() === 'co-sign') {
              <p class="hint" i18n="@@signing-keys.next.intro">
                Creating a next key starts the overlap: from the next build both keys sign every index.
              </p>
            } @else {
              <p class="hint" i18n="@@signing-keys.next.intro.announce">
                Creating a next key announces it: from the next build the key file serves it beside the primary key. It signs once you
                promote it.
              </p>
            }
            <div class="buttons">
              <button class="btn btn-confirm" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="generate()" data-testid="signing-generate" i18n="@@signing-keys.generate">
                Generate a next key
              </button>
              <button class="btn btn-default" type="button" [disabled]="busy()" (click)="importing.set(!importing())" [attr.aria-expanded]="importing()" i18n="@@signing-keys.import">
                Import a key
              </button>
            </div>
            @if (importing()) {
              <div class="collapse-animated" animate.enter="collapse-in" animate.leave="collapse-out">
              <form data-agent-form="createNextSigningKey" class="import" (submit)="$event.preventDefault(); doImport()" data-testid="signing-import">
                <div class="field">
                  <label class="field-label" for="signing-import-key">{{ kind() === 'rsa' ? pemKeyLabel : armoredKeyLabel }}</label>
                  <textarea
                    id="signing-import-key"
                    class="area-input"
                    rows="8"
                    spellcheck="false"
                    autocomplete="off"
                    aria-describedby="signing-import-key-d"
                    [value]="secret()"
                    (input)="secret.set($any($event.target).value); keyEdited()"
                  ></textarea>
                  <p id="signing-import-key-d" class="hint" i18n="@@signing-keys.import.hint">
                    For an archive whose clients already trust a key. It is sent once over this connection and sealed on the server;
                    it is never shown again.
                  </p>
                  @if (keyLost() && secret() === '') {
                    <quader-not-kept [text]="keyLostText" />
                  }
                </div>
                <div class="field">
                  <label class="field-label" for="signing-import-pass" i18n="@@signing-keys.import.pass">Passphrase</label>
                  <input
                    id="signing-import-pass"
                    class="text-input field-w-name"
                    type="password"
                    autocomplete="off"
                    aria-describedby="signing-import-pass-d"
                    [value]="passphrase()"
                    (input)="passphrase.set($any($event.target).value); keyEdited()"
                  />
                  <p id="signing-import-pass-d" class="hint" i18n="@@signing-keys.import.pass-hint">
                    Only if the key is protected. It is used once and never stored.
                  </p>
                </div>
                <button class="btn btn-confirm" type="submit" [disabled]="busy() || secret().trim() === ''" [quaderBusy]="busy()" i18n="@@signing-keys.import.submit">
                  Import as next key
                </button>
              </form>
              </div>
            }
          }
        }
      } @else {
        <quader-loading i18n="@@signing-keys.loading">Loading the keys.</quader-loading>
      }
    </section>
  `,
  styles: `
    .keys {
      margin-block-end: var(--quader-space-6);
    }
    .keys quader-code-window {
      display: block;
      margin-block-end: var(--quader-space-3);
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
    .key-file-line {
      display: inline-flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
      max-inline-size: 100%;
    }
    .key-file-line code {
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }
    .key-file-line quader-copy-button {
      flex: none;
    }
    .buttons {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-3);
      margin-block: var(--quader-space-3);
    }
    /* As the Terraform panel's: without min-inline-size 0 the passphrase's fixed width widens the folding grid past a narrow panel. */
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
export class RepositorySigningKeys {
  private readonly api = inject(SigningKeysApi);
  private readonly address = inject(ServerAddress);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly drafts = inject(DraftStore);
  private readonly injector = inject(Injector);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  /** The qualified name `<project>/<key>` of the repository. */
  readonly key = input.required<string>();
  /** Whether to offer the changes (the repository's `manage`, which the server enforces). */
  readonly canManage = input(false);
  /** The repository's format, whose protocol path the key file's address is built from; without it no address is shown. */
  readonly format = input<FormatDescriptor | null>(null);

  protected readonly keys = signal<readonly SigningKey[] | null>(null);
  /** The rotation of the format, as the list answers it; co-sign until the first answer. */
  protected readonly rotation = signal<KeyRotation>('co-sign');
  /** The key kind of the format, as the list answers it; openpgp until the first answer. */
  protected readonly kind = signal<KeyKind>('openpgp');
  private readonly baseUrl = signal<string | null>(null);
  /**
   * The addresses of the key files clients fetch, built from the configured base URL; none without one (Q-UI-75). An OpenPGP format serves
   * one file with every served certificate at `signing-key.asc` of the repository (R-DEB-018, R-RPM-006); apk serves one PEM file per
   * served key at `-/keys/<keyName>`, the primary's and, during a rotation, the next key's (R-APK-011, Q-UI-2365); Hex serves the
   * primary key alone at `public_key`, which a client holds as its one key (formats/hex.md R-HEX-006, Q-HEX-10).
   */
  protected readonly keyFiles = computed<readonly { label: string; url: string; copy: string }[]>(() => {
    const base = this.baseUrl();
    const format = this.format();
    if (!base || !format) return [];
    const root = `${base}${protocolPath(format, this.key())}`;
    if (this.kind() !== 'rsa') {
      return [{ label: $localize`:@@signing-keys.key-file:Key file`, url: `${root}signing-key.asc`, copy: $localize`:@@signing-keys.copy-key-file:Copy the key file's address` }];
    }
    if (format.name === 'hex') {
      return this.primary()
        ? [{ label: $localize`:@@signing-keys.key-file.public-key:Public key file`, url: `${root}public_key`, copy: $localize`:@@signing-keys.copy-key-file.public-key:Copy the public key file's address` }]
        : [];
    }
    return (this.keys() ?? [])
      .filter((k) => (k.state === 'primary' || k.state === 'next') && k.keyName)
      .map((k) =>
        k.state === 'primary'
          ? { label: $localize`:@@signing-keys.key-file.primary:Key file of the primary key`, url: `${root}-/keys/${k.keyName}`, copy: $localize`:@@signing-keys.copy-key-file.primary:Copy the address of the primary key's file` }
          : { label: $localize`:@@signing-keys.key-file.next:Key file of the next key`, url: `${root}-/keys/${k.keyName}`, copy: $localize`:@@signing-keys.copy-key-file.next:Copy the address of the next key's file` },
      );
  });
  protected readonly armoredKeyLabel = $localize`:@@signing-keys.import.key:Armored secret key`;
  protected readonly pemKeyLabel = $localize`:@@signing-keys.import.key.pem:PEM private key`;
  /** The command that fetches the key file again, for a format whose setup keeps the key in a file of the client; null for another. */
  protected readonly refetch = computed(() =>
    keyRefetchCommand(this.format()?.name, this.key(), this.kind() === 'rsa' ? null : (this.keyFiles()[0]?.url ?? null)),
  );
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly actionFailure = signal<ApiError | null>(null);
  protected readonly busy = signal(false);
  protected readonly importing = signal(false);
  protected readonly secret = signal('');
  protected readonly passphrase = signal('');
  /** The form is open again after the sign-in its import asked for, without the key: no draft holds one (R-UI-043). */
  protected readonly keyLost = signal(false);
  protected readonly keyLostText = keyNotKept();

  protected readonly primary = computed(() => (this.keys() ?? []).some((k) => k.state === 'primary'));
  protected readonly next = computed(() => (this.keys() ?? []).find((k) => k.state === 'next') ?? null);
  protected readonly hasWithheld = computed(() => (this.keys() ?? []).some((k) => k.state === 'withheld'));

  // OpenPGP calls a public key with its identities a certificate; an RSA key of apk is a PEM public key and no more (Q-UI-2365).
  protected readonly certificateHeading = computed(() =>
    this.kind() === 'rsa' ? $localize`:@@signing-keys.public-key:Public key` : $localize`:@@signing-keys.certificate:Public certificate`,
  );
  protected readonly copyCertificate = computed(() =>
    this.kind() === 'rsa'
      ? $localize`:@@signing-keys.copy-public-key:Copy public key`
      : $localize`:@@signing-keys.copy-certificate:Copy public certificate`,
  );
  /** The armored certificates below the table, of every key that is not retired (Q-UI-2062). */
  protected readonly certificates = computed<readonly PublicKeyBlock[]>(() =>
    (this.keys() ?? []).filter((k) => k.state !== 'retired').map((k) => ({ state: keyStateText(k.state), armored: k.publicKey })),
  );
  protected readonly importedText = $localize`:@@signing-keys.origin.imported:Imported`;
  protected readonly generatedText = $localize`:@@signing-keys.origin.generated:Generated`;
  protected readonly caption = $localize`:@@signing-keys.caption:Signing keys of this repository`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'created', label: $localize`:@@signing-keys.col.created:Key created`, help: keyCreatedHelp() },
    { id: 'state', label: $localize`:@@signing-keys.col.state:State` },
    { id: 'type', label: $localize`:@@signing-keys.col.type:Type` },
    { id: 'origin', label: $localize`:@@signing-keys.col.origin:Origin` },
    { id: 'since', label: $localize`:@@signing-keys.col.since:In this state since` },
    ...(this.canManage()
      ? [{ id: 'actions', label: $localize`:@@signing-keys.col.actions:Actions`, hideLabel: true }]
      : []),
  ]);
  protected readonly stateText = keyStateText;
  protected sentence(state: SigningKeyState): string {
    return stateSentence(state, this.rotation());
  }
  /** A refusal of the key typed leaves once the key or its passphrase changes (R-UI-044); another failure stands. */
  protected keyEdited(): void {
    const code = this.actionFailure()?.code;
    if (code === 'signing_key_known' || code === 'signing_key_unsupported') this.actionFailure.set(null);
  }

  protected errorText(error: ApiError): string | null {
    return keyErrorText(error, this.kind());
  }

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    // The confirmation of a row is asked from that row's own button (R-AGENT-011).
    forms.registerOpener('promoteSigningKey', () => rowConfirmation('signing key'), destroyed);
    forms.registerOpener('retireSigningKey', () => rowConfirmation('signing key'), destroyed);
    // A next key is generated by its button or imported from the user's secret key: the form has nothing the assistant sets (R-AGENT-005).
    forms.register(
      {
        form: 'createNextSigningKey',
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
    // Once, when the panel first shows what it offers: a draft kept by an act of this page waits for the page that comes after the sign-in.
    const restore = effect(() => {
      if (!this.canManage() || !this.keys()) return;
      restore.destroy();
      untracked(() => this.restoreChoice());
    });
    void this.address.baseUrl().then(
      (base) => this.baseUrl.set(base),
      () => this.baseUrl.set(null),
    );
  }

  /** The menu of a key's row, named by the key as the row names it (R-UI-163, R-UI-283). */
  protected actionsLabel(k: SigningKey): string {
    return $localize`:@@signing-keys.actions-of:Actions for the key created ${keyDate(k)}:date:`;
  }

  /**
   * The key's fingerprint, whole, to compare with what a client installed (R-DEB-018); for apk's kind `rsa` also the key id a v3 index's
   * signature names, which `apk adbdump` prints (R-APK-010, Q-API-610), for Hex the fingerprint Mix prints (formats/hex.md R-HEX-006).
   */
  protected hashes(k: SigningKey): readonly HashFact[] {
    // Hex's client names a key by OpenSSH's fingerprint, which `mix hex.repo show hexpm` prints (formats/hex.md R-HEX-006).
    if (this.format()?.name === 'hex') {
      return k.sshFingerprint
        ? [fingerprintFact(k.fingerprint), fingerprintFact(k.sshFingerprint, $localize`:@@hash.mix-fingerprint:Fingerprint in Mix`)]
        : [fingerprintFact(k.fingerprint)];
    }
    return k.keyId ? [fingerprintFact(k.fingerprint), keyIdFact(k.keyId)] : [fingerprintFact(k.fingerprint)];
  }

  protected fingerprintsLabel(k: SigningKey): string {
    return $localize`:@@signing-keys.fingerprints-of:Fingerprint of the key created ${keyDate(k)}:date:`;
  }

  protected typeText(k: SigningKey): string {
    return k.algorithm === 22 ? 'EdDSA Ed25519' : `RSA ${k.bits}`;
  }

  /** The time the key entered its state, as far as the answer says. */
  protected since(k: SigningKey): string | null {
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
      const list = await this.api.list(this.key());
      this.rotation.set(list.rotation);
      this.kind.set(list.kind);
      this.keys.set([...list.keys].sort((a, b) => ORDER[a.state] - ORDER[b.state]));
      this.failure.set(null);
    } catch (e) {
      this.failure.set(asApiError(e));
    }
  }

  /** Runs one key operation, then reads the list again: the server's state is the truth after any answer, also a refusal. */
  private async act(op: () => Promise<unknown>, done: string, creates?: NextKeyDraft['choice']): Promise<boolean> {
    if (this.busy()) return false;
    this.busy.set(true);
    this.actionFailure.set(null);
    try {
      await op();
      this.notifier.status(done);
      return true;
    } catch (e) {
      const error = asApiError(e);
      this.actionFailure.set(error);
      if (creates && error.code === 'reauthentication_required') this.drafts.keep({ choice: creates } satisfies NextKeyDraft, NEXT_KEY_DRAFT);
      return false;
    } finally {
      this.busy.set(false);
      await this.load();
    }
  }

  protected async generate(): Promise<void> {
    await this.act(
      () => this.api.createNext(this.key(), { generate: true }),
      this.rotation() === 'co-sign'
        ? $localize`:@@signing-keys.done.created:The next key was created. Both keys sign from the next build.`
        : $localize`:@@signing-keys.done.created.announce:The next key was created. The key file announces it from the next build.`,
      'generate',
    );
  }

  /** After the sign-in the creation of a key asked for, the way chosen is open again (R-UI-042); a key to import is pasted again. */
  private restoreChoice(): void {
    const draft = this.drafts.take<NextKeyDraft>(NEXT_KEY_DRAFT);
    if (!draft || this.next()) return;
    if (draft.choice === 'import') {
      this.importing.set(true);
      this.keyLost.set(true);
    }
    this.notifier.status(nextKeyAgain(draft.choice));
    afterNextRender(() => (this.host.querySelector('form.import') ?? this.host.querySelector('.buttons'))?.scrollIntoView?.({ block: 'center' }), {
      injector: this.injector,
    });
  }

  protected async doImport(): Promise<void> {
    const privateKey = this.secret();
    this.keyLost.set(false);
    const passphrase = this.passphrase();
    const body = passphrase === '' ? { privateKey } : { privateKey, passphrase };
    const ok = await this.act(
      () => this.api.createNext(this.key(), body),
      this.rotation() === 'co-sign'
        ? $localize`:@@signing-keys.done.imported:The key was imported as the next key. Both keys sign from the next build.`
        : $localize`:@@signing-keys.done.imported.announce:The key was imported as the next key. The key file announces it from the next build.`,
      'import',
    );
    // The secret leaves the form whatever the answer was; a refused key is pasted again.
    this.secret.set('');
    this.passphrase.set('');
    if (ok) this.importing.set(false);
  }

  protected async promote(k: SigningKey): Promise<void> {
    const answer = await this.confirm.ask({
      agentForm: 'promoteSigningKey',
      title: $localize`:@@signing-keys.promote.title:Promote the next key`,
      lines: [
        $localize`:@@signing-keys.promote.line1:The next key, created ${keyDate(k)}:date:, becomes the primary key. The old primary key is retired: it stops signing, leaves the key file clients fetch and its private key is erased.`,
        rotationSpanText(this.rotation(), k.createdAt, Date.now()),
        $localize`:@@signing-keys.promote.line2:A client that never replaced its key file fails to update from then on.`,
      ],
      confirmLabel: $localize`:@@signing-keys.promote.confirm:Promote`,
    });
    if (answer) {
      await this.act(
        () => this.api.promote(this.key()),
        $localize`:@@signing-keys.done.promoted:The key was promoted.`,
      );
    }
  }

  protected async retire(k: SigningKey): Promise<void> {
    const withheld = k.state === 'withheld';
    const answer = await this.confirm.ask({
      agentForm: 'retireSigningKey',
      title: withheld
        ? $localize`:@@signing-keys.confirm.title:Confirm the retirement of the key`
        : $localize`:@@signing-keys.remove.title:Remove the next key`,
      lines: [
        withheld
          ? $localize`:@@signing-keys.confirm.line1:The key created ${keyDate(k)}:date: is retired and its private key is erased. This cannot be undone.`
          : $localize`:@@signing-keys.remove.line1:The next key, created ${keyDate(k)}:date:, stops signing and leaves the key file clients fetch. Its private key is erased and the key cannot be imported again.`,
      ],
      confirmLabel: withheld
        ? $localize`:@@signing-keys.confirm.confirm:Retire the key`
        : $localize`:@@signing-keys.remove.confirm:Remove the key`,
    });
    if (answer) {
      await this.act(
        () => this.api.retire(this.key(), k.fingerprint),
        $localize`:@@signing-keys.done.retired:The key was retired.`,
      );
    }
  }

  protected async reinstate(k: SigningKey): Promise<void> {
    await this.act(
      () => this.api.reinstate(this.key(), k.fingerprint),
      $localize`:@@signing-keys.done.reinstated:The key was reinstated.`,
    );
  }
}
