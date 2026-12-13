import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { ItemPropertiesBlock } from './item-properties';

/**
 * The block **Properties** of a version at the main installation (`VERSION_PROPERTIES` of views/acts.ts, Q-UI-1840): the properties of
 * its lead file but the keys that describe that file alone, among the tab Details' sections (storage.md R-STOR-020, Q-STOR-621,
 * Q-UI-2065).
 */
@Component({
  selector: 'quader-version-properties-act',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ItemPropertiesBlock],
  template: `<quader-item-properties [repository]="repository()" [path]="path()" [through]="through()" [shown]="shown()" [level]="2" [version]="true" />`,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class VersionPropertiesAct {
  readonly repository = input('');
  readonly path = input('');
  readonly through = input<readonly string[]>([]);
  readonly shown = input(false);
}
