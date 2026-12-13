import { ChangeDetectionStrategy, Component, input, model, signal } from '@angular/core';
import { ArchiveKey, ArchiveKeys } from '../../shared/archive-keys';

/**
 * The upstream keys of a remote Debian repository in its format's section (R-DEB-020, Q-UI-2064): the keys the stored block holds, each
 * by its user ID and the date it was created with its fingerprint behind a button (`deb.upstreamKeyList`, which the server derives from
 * the block), and **Replace the keys** with a field for a new armored block. The block itself, a keyring of a thousand lines for Debian's
 * archive, is never shown: it stays the value the remote verifies with. The label and the description are the settings schema's.
 */
@Component({
  selector: 'quader-deb-upstream-keys',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ArchiveKeys],
  template: `
    <div class="field" role="group" [attr.aria-labelledby]="fieldId() + '-label'" data-testid="deb-upstream-keys">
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
      />
    </div>
  `,
  styles: `
    :host {
      display: block;
    }
  `,
})
export class DebUpstreamKeys {
  /** The stored keys, read back beside the block (`deb.upstreamKeyList`). */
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
  /** The fold Replace the keys is open. */
  protected readonly open = signal(false);
}
