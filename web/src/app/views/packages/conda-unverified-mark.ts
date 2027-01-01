import { Component, computed, input } from '@angular/core';
import { Tooltip } from '../../shared/ui/tooltip';

/**
 * The mark of a conda file whose upstream's indexes named no record (formats/conda.md R-CONDA-014, R-CONDA-022, Q-CONDA-41): a remote
 * stored it without checking it against a record's SHA-256 and size, so a reader learns that only a client that pinned its checksum checks
 * it. A copy keeps the mark; in a local repository it says where the file came from. It stands under the file's name in the table **Files**.
 */
@Component({
  selector: 'quader-conda-unverified-mark',
  imports: [Tooltip],
  template: `
    <span class="badge warn" tabindex="0" data-testid="conda-unverified" [quaderTooltip]="help()">
      <span class="material-icons" aria-hidden="true">warning</span>
      <ng-container i18n="@@pkg.conda.unverified">Not checked</ng-container>
    </span>
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class CondaUnverifiedMark {
  /** A remote repository holds the version the mark stands on. */
  readonly remote = input.required<boolean>();

  protected readonly help = computed(() =>
    this.remote()
      ? $localize`:@@pkg.conda.unverified.help:The upstream's index names no record of this file, so Quader stored it without checking it. A client that pinned the file's checksum checks it.`
      : $localize`:@@pkg.conda.unverified.help-local:Nothing confirmed this file's checksum when it was fetched. It was copied here from a remote repository.`,
  );
}
