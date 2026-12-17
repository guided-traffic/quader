import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * A list of identifiers in a list's cell, "ui, api, ci_exchange, packages, files" (R-UI-171, Q-UI-2348): each identifier with the comma
 * after it is one piece (`.id-item`), so the list wraps between its items and never inside one, and no line starts with a comma. The
 * list's styles (`_list-screens.scss`) keep a piece on one line in a table, where the column's least width is its widest piece, and let it
 * break inside itself on a card only where it is longer than its field's column of values. The cell carries `translate="no"`.
 */
@Component({
  selector: 'quader-id-list',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `@for (id of ids(); track $index) {<span class="id-item">{{ id }}@if (!$last) {,}</span>@if (!$last) {&ngsp;}}`,
})
export class IdList {
  readonly ids = input.required<readonly string[]>();
}
