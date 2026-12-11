import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { CopyButton } from '../copy-button';
import { DetailPopover } from './detail-popover';

/** One hash of a thing: what it is (SHA-256, git blob ID, digest), its whole value and its copy action's label. */
export interface HashFact {
  readonly label: string;
  readonly value: string;
  readonly copyLabel: string;
}

/**
 * A hash is a detail (R-UI-283, Q-UI-1959): a row of a file, an image's part or a stored blob names the thing as a person knows it, and
 * its hashes open from this quiet button in a detail card (R-UI-256), each whole, in the system's monospace face, with its copy action.
 * The button sits at the end of the row's name line; its name says whose checksums it opens.
 */
@Component({
  selector: 'quader-hash-details',
  imports: [CopyButton, DetailPopover],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'quader-hash-details' },
  template: `
    <button class="btn btn-icon btn-tertiary hash-button" [quaderDetailPopover]="card" [attr.aria-label]="label()" [attr.title]="label()">
      <span class="material-icons" aria-hidden="true">fingerprint</span>
    </button>
    <ng-template #card>
      <dl class="hash-facts">
        @for (h of hashes(); track h.label) {
          <dt>{{ h.label }}</dt>
          <dd><code translate="no">{{ h.value }}</code><quader-copy-button class="on-line" [value]="h.value" [label]="h.copyLabel" [quiet]="true" /></dd>
        }
      </dl>
    </ng-template>
  `,
  styles: `
    /* On the middle of the line it stands on, as the help sign is (R-UI-175, _controls.scss): 24 px, margins from --quader-line. */
    :host {
      display: inline-flex;
      flex: none;
      margin-block: calc((var(--quader-line) - 24px) / 2);
      vertical-align: top;
    }
    .hash-button {
      inline-size: 24px;
      block-size: 24px;
      min-block-size: 24px;
      padding: 0;
    }
    .hash-button .material-icons {
      font-size: 1rem;
    }
    .hash-facts {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr);
      gap: var(--quader-space-1) var(--quader-space-3);
      margin: 0;
    }
    .hash-facts dt {
      color: var(--quader-text-muted);
    }
    /* A long hash wraps; its copy button stands on its first line (R-UI-175, .on-line). */
    .hash-facts dd {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin: 0;
      min-inline-size: 0;
    }
    .hash-facts code {
      overflow-wrap: anywhere;
    }
  `,
})
export class HashDetails {
  /** The hashes the card shows, in order. */
  readonly hashes = input.required<readonly HashFact[]>();
  /** The button's accessible name and title: whose checksums it opens ("Checksums of model.gguf"). */
  readonly label = input.required<string>();
}

/** The label of a thing's checksums button: "Checksums of model.gguf". */
export function checksumsOf(name: string): string {
  return $localize`:@@hash.details.of:Checksums of ${name}:name:`;
}

/** A digest with its algorithm (an image's manifest, a layer): "Digest". */
export function digestFact(value: string): HashFact {
  return { label: $localize`:@@hash.digest:Digest`, value, copyLabel: $localize`:@@hash.copy-digest:Copy digest` };
}

/** A file's SHA-256 (the hash every stored file has, R-STOR-020). */
export function sha256Fact(value: string): HashFact {
  return { label: $localize`:@@hash.sha256:SHA-256`, value, copyLabel: $localize`:@@hash.copy-sha256:Copy SHA-256` };
}

/** A file's git blob ID, as git and the Hugging Face Hub name a small file (formats/huggingface.md R-HF-014). */
export function gitBlobFact(value: string): HashFact {
  return { label: $localize`:@@hash.git-blob:Git blob ID`, value, copyLabel: $localize`:@@hash.copy-git-blob:Copy git blob ID` };
}
