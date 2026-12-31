import { Component } from '@angular/core';
import { Tooltip } from '../../shared/ui/tooltip';

/**
 * The mark of an installed file whose path or link target lost characters that change the reading direction (R-DEB-039, Q-DEB-73940): the
 * list shows the name in the order of its characters, and the file on the disk has another. It stands under the path in the list of files.
 */
@Component({
  selector: 'quader-deb-path-altered',
  imports: [Tooltip],
  template: `
    <span class="badge warn" tabindex="0" data-testid="deb-path-altered" [quaderTooltip]="help">
      <span class="material-icons" aria-hidden="true">warning</span>
      <ng-container i18n="@@deb.files.altered">Characters left out</ng-container>
    </span>
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class DebPathAltered {
  protected readonly help = $localize`:@@deb.files.altered.help:The path or the link's target holds characters that change the reading direction. They are left out here; the package installs the file with them.`;
}
