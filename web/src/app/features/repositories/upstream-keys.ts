import { ChangeDetectionStrategy, Component, input, model, output, signal } from '@angular/core';
import { ArchiveKey, ArchiveKeys } from '../../shared/archive-keys';
import { Busy } from '../../shared/ui/busy';

/**
 * The upstream keys of a remote Debian or RPM repository in its format's section (R-DEB-020, R-RPM-017, Q-UI-2064): the keys the stored
 * block holds, each by its user ID, the date it was created and when it ends, its fingerprint behind a button (`upstreamKeyList`, which the
 * server derives from the block), **Remove the keys**, which the page asks about first and sends at once (Q-UI-2097), and **Replace the
 * keys** with a field for a new armored block. The block itself, a keyring of a thousand lines for Debian's archive, is never shown: it stays the value the
 * remote verifies with. The label and the description are the settings schema's.
 */
@Component({
  selector: 'quader-upstream-keys',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ArchiveKeys, Busy],
  template: `
    <div class="field" role="group" [attr.aria-labelledby]="fieldId() + '-label'" data-testid="upstream-keys">
      <span class="field-label" [id]="fieldId() + '-label'">{{ label() }}</span>
      @if (description()) {
        <p class="hint">{{ description() }}</p>
      }
      <quader-archive-keys
        [keys]="keys()"
        [replaceable]="canChange()"
        [fieldId]="fieldId()"
        [error]="error()"
        [(replacement)]="replacement"
        [(open)]="open"
      >
        @if (canChange() && keys().length > 0) {
          <p class="remove">
            <button class="btn btn-danger" type="button" [disabled]="removing()" [quaderBusy]="removing()" (click)="remove.emit()" i18n="@@deb.upstream-keys.remove">
              Remove the keys
            </button>
          </p>
        }
      </quader-archive-keys>
    </div>
  `,
  styles: `
    :host {
      display: block;
      margin-block-end: var(--quader-space-4);
    }
    .remove {
      margin: 0 0 var(--quader-space-2);
    }
  `,
})
export class UpstreamKeys {
  /** The stored keys, read back beside the block (`upstreamKeyList`). */
  readonly keys = input.required<readonly ArchiveKey[]>();
  /** The setting's label and description in the reader's language (the settings schema's). */
  readonly label = input.required<string>();
  readonly description = input('');
  /** The id of the field, the setting's control id, which the section's error summary links to. */
  readonly fieldId = input.required<string>();
  readonly canChange = input(false);
  /** The server's refusal of a new block. */
  readonly error = input<string | null>(null);
  /** The armored block that replaces the keys when the section is saved; empty keeps them. */
  readonly replacement = model('');
  /** The removal of every key runs (`[quaderBusy]`). */
  readonly removing = input(false);
  /** **Remove the keys** was pressed; the page asks and sends. */
  readonly remove = output<void>();
  /** The fold Replace the keys is open. */
  protected readonly open = signal(false);
}
