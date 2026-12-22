import { Component, signal } from '@angular/core';
import { describe, expect, it } from 'vitest';
import { ApiError } from '../api/problem';
import { openInPage, stable } from '../testing/states';
import { TextField } from './access/fields';

/** A dialog longer than the window, its confirm button at the end and the refused field in the middle, both ends out of view. */
@Component({
  selector: 'quader-refused-below',
  imports: [TextField],
  template: `
    <form (submit)="$event.preventDefault()">
      <div style="block-size: 2000px"></div>
      <quader-text-field label="Message" width="full" name="message" type="textarea" [refusal]="error()" pointer="/message" [error]="check()" />
      <div style="block-size: 2000px"></div>
      <button type="button" class="btn btn-confirm">Save</button>
    </form>
  `,
})
class RefusedBelow {
  readonly error = signal<ApiError | null>(null);
  readonly check = signal<string | null>(null);
}

/** Measured in the states' browser with the app's stylesheet: a few tens of milliseconds, no stack. */
describe('R-UI-044 a refused field out of view', () => {
  for (const [what, refuse] of [
    ['the server refuses', (h: RefusedBelow) => h.error.set(new ApiError(422, { code: 'validation_failed', errors: [{ pointer: '/message', code: 'required', detail: 'x' }] }, 'req-1'))],
    ["the form's own check stops", (h: RefusedBelow) => h.check.set('Say why.')],
  ] as const)
    it(`has the focus and stands in the window with its message once ${what} the save`, async () => {
      const fixture = await openInPage(RefusedBelow);
      const host = fixture.nativeElement as HTMLElement;
      const button = host.querySelector<HTMLButtonElement>('.btn-confirm')!;
      button.scrollIntoView();
      button.click();
      refuse(fixture.componentInstance);
      await stable(fixture);
      const area = host.querySelector('textarea')!;
      expect(document.activeElement).toBe(area);
      for (const el of [area, host.querySelector('.field-error')!]) {
        const r = el.getBoundingClientRect();
        expect(r.top).toBeGreaterThanOrEqual(0);
        expect(r.bottom).toBeLessThanOrEqual(window.innerHeight);
      }
    });
});
