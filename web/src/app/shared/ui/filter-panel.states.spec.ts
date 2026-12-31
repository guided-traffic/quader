import { Component, signal } from '@angular/core';
import { describe, it } from 'vitest';
import { SelectField, TextField } from '../access/fields';
import { expectState, openInPage, stable } from '../../testing/states';
import { FilterCategory, FilterPanel } from './filter-panel';
import { PrincipalField } from './principal-field';

/** The filters of a list, one of each kind: a text, a person, a choice and two categories. */
@Component({
  selector: 'quader-filter-drawer-fields',
  imports: [FilterCategory, FilterPanel, PrincipalField, SelectField, TextField],
  template: `
    <quader-filter-panel [(open)]="open" [activeCount]="0">
      <quader-text-field label="File name" name="file" width="name" />
      <quader-principal-field label="Uploaded by" name="by" />
      <quader-select-field label="Format" name="format" width="full" [options]="formats" />
      <quader-filter-category label="Class"><label class="check-row"><input type="checkbox" /> Local</label></quader-filter-category>
      <quader-filter-category label="Visibility"><label class="check-row"><input type="checkbox" /> Public</label></quader-filter-category>
    </quader-filter-panel>
  `,
})
class FilterDrawerFields {
  readonly open = signal(false);
  readonly formats = [{ value: '', label: 'All formats' }];
}

/** Where the last control of a filter ends: the filter's own box counts its margin. */
const lastPixel = (filter: Element): number =>
  Math.max(...Array.from(filter.querySelectorAll('.text-input, .select-input, .check-row'), (el) => el.getBoundingClientRect().bottom));

/** The filter drawer with its fields, at every width and in both languages. */
describe('the filter drawer in a browser (R-UI-085)', () => {
  it('R-UI-085 the fields of the filter drawer stand as far apart as its groups, a person field too', async () => {
    await expectState('filter-drawer-fields', async () => {
      const fixture = await openInPage(FilterDrawerFields);
      fixture.componentInstance.open.set(true);
      await stable(fixture);
      const body = document.querySelector('.filter-body')!;
      const below = Array.from(body.children, (el) => el.nextElementSibling && Math.round(el.nextElementSibling.getBoundingClientRect().top - lastPixel(el))).slice(0, -1);
      if (new Set(below).size !== 1) throw new Error(`the filters stand ${below.join(', ')} px apart`);
    });
  });
});
