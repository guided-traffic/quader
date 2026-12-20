import { Component } from '@angular/core';
import { Tooltip } from '../../shared/ui/tooltip';

/**
 * The mark of a Conan archive a remote stored past the bounds of its check (formats/conan.md Q-CONAN-49, H-4391): its members were never
 * compared with the revision's manifest, so a reader learns what was checked and what was not. It stands on the version's page, in the note
 * under its head and on the binary whose archive it is.
 */
@Component({
  selector: 'quader-conan-unchecked-mark',
  imports: [Tooltip],
  template: `
    <span class="badge warn" tabindex="0" data-testid="conan-unchecked" [quaderTooltip]="help">
      <span class="material-icons" aria-hidden="true">warning</span>
      <ng-container i18n="@@pkg.conan.unchecked">Not checked</ng-container>
    </span>
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class ConanUncheckedMark {
  protected readonly help = $localize`:@@pkg.conan.unchecked.help:This archive is larger than Quader unpacks to check it, so its files were not compared with the revision's manifest. The manifest, the recipe and the archive's checksum, where the upstream states one, were checked.`;
}
