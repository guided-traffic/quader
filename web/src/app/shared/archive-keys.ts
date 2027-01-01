import { ChangeDetectionStrategy, Component, input, model } from '@angular/core';
import { ProblemWords, standingFieldError } from './field-errors';
import type { ApiError } from '../api/problem';
import { TimePipe } from './time-pipe';
import { Disclosure } from './ui/disclosure';
import { GrowArea } from './ui/grow-area';
import { HashDetails, HashFact, fingerprintFact, fingerprintsOf } from './ui/hash-details';

/** One OpenPGP key of an archive's keyring as the API lists it (`UpstreamArchiveKey`). */
export interface ArchiveKey {
  readonly fingerprint: string;
  readonly userId: string;
  readonly created: string;
  /** When the key ends; absent for one without an end. */
  readonly expiresAt?: string | null;
}

/** How long before its end a key's date stands out, as long as the alert `QuaderUpstreamKeysExpiring` warns ahead. */
const SOON_MS = 30 * 24 * 60 * 60 * 1000;

/**
 * The keys a Debian or an RPM archive is verified with (R-DEB-020, R-RPM-017, Q-UI-2064): each named by what a person recognises, its user
 * ID and the date it was created, with how long it is valid, its fingerprint a detail behind the button at the end of its name
 * (R-UI-283), to compare with what the archive publishes. A keyring of a thousand lines is a few lines here. **Replace the keys** takes a new armored block where the reader may change them; an
 * empty field keeps the keys. The field is the caller's (`replacement`), with the id an error summary links to (`fieldId`); what the
 * caller projects stands between the keys and the fold.
 */
@Component({
  selector: 'quader-archive-keys',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Disclosure, GrowArea, HashDetails, TimePipe],
  template: `
    @if (keys().length === 0) {
      <p class="hint" i18n="@@wellknown.keys.none">No key is stored.</p>
    } @else {
      <ul class="archive-keys" data-testid="archive-keys">
        @for (k of keys(); track k.fingerprint) {
          <li>
            <span class="key-name"
              ><span translate="no">{{ nameOf(k) }}</span
              ><quader-hash-details [hashes]="[fact(k.fingerprint)]" [label]="fingerprintsLabel(k)"
            /></span>
            <span class="key-created"
              ><ng-container i18n="@@archive-keys.created">Created</ng-container>&ngsp;<time [attr.datetime]="k.created">{{
                k.created | time: 'date'
              }}</time></span
            >
            @if (k.expiresAt; as at) {
              @let end = endOf(at);
              <span class="key-end" [class.soon]="end === 'soon'" [class.ended]="end === 'ended'" data-testid="archive-key-end"
                >@switch (end) {
                  @case ('ended') {<ng-container i18n="@@archive-keys.ended-on">Ended on</ng-container>}
                  @case ('soon') {<ng-container i18n="@@archive-keys.ends-on">Ends on</ng-container>}
                  @default {<ng-container i18n="@@archive-keys.valid-until">Valid until</ng-container>}
                }&ngsp;<time [attr.datetime]="at">{{ at | time: 'date' }}</time></span
              >
            }
          </li>
        }
      </ul>
    }
    <!-- What the caller does with the keys besides replacing them (a remote's Remove the keys). -->
    <ng-content />
    @if (replaceable()) {
      <quader-disclosure [inline]="true" i18n-heading="@@wellknown.keys.replace" heading="Replace the keys" [(expanded)]="open">
        <div class="field">
          <label class="field-label" [for]="fieldId()" i18n="@@wellknown.keys.block">Armored public keys</label>
          <textarea
            class="area-input key-input"
            quaderGrow
            [rows]="rows"
            [id]="fieldId()"
            autocomplete="off"
            spellcheck="false"
            [value]="replacement()"
            [attr.aria-invalid]="standingError() ? 'true' : null"
            [attr.aria-describedby]="fieldId() + '-hint' + (standingError() ? ' ' + fieldId() + '-error' : '')"
            (input)="replacement.set($any($event.target).value)"
          ></textarea>
          <p class="hint" [id]="fieldId() + '-hint'" i18n="@@wellknown.keys.block-hint">Paste the archive's public keys as one armored block. Empty keeps the keys above.</p>
          @if (standingError(); as e) {
            <p class="field-error" [id]="fieldId() + '-error'">{{ e }}</p>
          }
        </div>
      </quader-disclosure>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .archive-keys {
      margin: 0 0 var(--quader-space-2);
      padding: 0;
      list-style: none;
    }
    li {
      display: flex;
      flex-direction: column;
      min-inline-size: 0;
    }
    li + li {
      margin-block-start: var(--quader-space-2);
    }
    /* The user ID wraps where it must; the fingerprint's button stays at the end of its last line (R-UI-175). */
    .key-name {
      overflow-wrap: anywhere;
    }
    .key-name quader-hash-details {
      margin-inline-start: var(--quader-space-1);
    }
    .key-created,
    .key-end {
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }
    .key-end.soon {
      color: var(--quader-status-warn);
    }
    .key-end.ended {
      color: var(--quader-status-bad);
    }
  `,
})
export class ArchiveKeys {
  /** The stored keys, in their order. */
  readonly keys = input.required<readonly ArchiveKey[]>();
  /** The reader may replace them: the fold **Replace the keys** with its field. */
  readonly replaceable = input(false);
  /** The id of the field, which an error summary links to. */
  readonly fieldId = input('archive-keys-block');
  /** The form's own sentence under the field, shown as it stands (as the visibility level's); the answer's refusal is `refusal`. */
  readonly error = input<string | null>(null);
  /** The refused answer whose problem at `pointer` the field shows until its value changes (Q-UI-2562); null while there is none. */
  readonly refusal = input<ApiError | null | undefined>(null);
  /** The member of the request the field edits: the answer's problem there or below it is the field's. */
  readonly pointer = input<string | null>(null);
  /** The form's own sentence of the answer's problem at `pointer`; null says it in its code's words (`fieldMessage`). */
  readonly words = input<ProblemWords | null>(null);
  /** The answer's refusal until the person changes the value, else the screen's check as it stands (`standingFieldError`, Q-UI-2564). */
  protected readonly standingError = standingFieldError(this.error, this.refusal, this.pointer, this.words);
  /** The armored block that replaces the keys; empty keeps them. */
  readonly replacement = model('');
  /** The fold is open. */
  readonly open = model(false);

  /** The least rows of the field; it grows with its lines (R-UI-215, `quaderGrow`). */
  protected readonly rows = 8;
  private readonly noUserId = $localize`:@@archive-keys.no-user-id:Key without a user ID`;

  protected nameOf(k: ArchiveKey): string {
    return k.userId.trim() === '' ? this.noUserId : k.userId;
  }

  /** How the end of a key stands now: past, within 30 days, or later. */
  protected endOf(at: string): 'ended' | 'soon' | 'later' {
    const left = Date.parse(at) - Date.now();
    return left <= 0 ? 'ended' : left <= SOON_MS ? 'soon' : 'later';
  }

  protected fact(fingerprint: string): HashFact {
    return fingerprintFact(fingerprint);
  }

  protected fingerprintsLabel(k: ArchiveKey): string {
    return fingerprintsOf(this.nameOf(k));
  }
}
