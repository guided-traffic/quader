import { Component, computed, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { ApiError, FieldProblem } from '../api/problem';
import { TextField } from './access/fields';
import { ErrorSummary, SummaryItem, fieldErrorAt, fieldMessage } from './field-errors';

/** A refusal of a save as the interceptor builds it: the problems and the lists of text the request sent. */
function refusal(errors: readonly FieldProblem[], lists: Record<string, readonly string[]> = {}): ApiError {
  const e = new ApiError(422, { code: 'validation_failed', errors }, 'req-1', null, { call: { method: 'PATCH', path: '/api/v1/x' } });
  e.sentLists = new Map(Object.entries(lists));
  return e;
}

@Component({
  imports: [ErrorSummary, TextField],
  template: `
    <form (submit)="$event.preventDefault()">
      <quader-error-summary [items]="items()" [error]="error()" />
      <div id="f-description"><quader-text-field label="Description" width="full" [error]="at('/description')" /></div>
      <input id="f-key" [value]="''" />
      <textarea id="f-includePatterns">{{ patterns }}</textarea>
      <button type="submit">Save</button>
    </form>
  `,
})
class Host {
  readonly error = signal<ApiError | null>(null);
  patterns = 'a/*\nb/*\nc/*\nbad[';
  readonly items = computed<readonly SummaryItem[]>(() =>
    [...(this.error()?.fieldErrors ?? [])].map(([pointer, problem]) => ({
      label: pointer,
      message: fieldMessage(problem),
      targetId: `f-${pointer.split('/')[1]}`,
      pointer,
    })),
  );
  at(pointer: string): string | null {
    return fieldErrorAt(this.error(), pointer);
  }
}

/** A field with a live check of its own: its error follows the value, as a form's rule of a name does. */
@Component({
  imports: [TextField],
  template: `<form><quader-text-field label="Name" width="name" [(value)]="name" [error]="check()" /></form>`,
})
class LiveHost {
  readonly name = signal('');
  readonly check = computed(() => (/^[a-z]*$/.test(this.name()) ? null : this.name().includes(' ') ? 'No spaces.' : 'Lower case only.'));
}

async function render(error: ApiError) {
  TestBed.resetTestingModule();
  await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
  const fixture = TestBed.createComponent(Host);
  document.body.appendChild(fixture.nativeElement);
  fixture.componentInstance.error.set(error);
  fixture.detectChanges();
  await fixture.whenStable();
  const root = fixture.nativeElement as HTMLElement;
  const lines = (): string[] => [...root.querySelectorAll('quader-error-summary li')].map((li) => li.textContent!.replace(/[ \n]+/g, ' ').trim());
  const edit = (el: HTMLInputElement | HTMLTextAreaElement, value: string): void => {
    el.value = value;
    el.dispatchEvent(new Event('input', { bubbles: true }));
    fixture.detectChanges();
  };
  const submit = (): void => {
    root.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    fixture.detectChanges();
  };
  return { fixture, root, lines, edit, submit };
}

describe('A refused field after its correction (R-UI-044)', () => {
  it('R-UI-044 a settled pointer leaves the standing problems with every member below it, and the refusal stays one of fields', () => {
    const e = refusal([
      { pointer: '/includePatterns/3', code: 'invalid_value', reason: 'pattern' },
      { pointer: '/key', code: 'required' },
    ]);
    e.settle('/includePatterns');
    expect([...e.fieldErrors.keys()]).toEqual(['/key']);
    expect([...e.refusedFields.keys()]).toEqual(['/includePatterns/3', '/key']);
    expect(e.settled('/includePatterns/3')).toBe(true);
  });

  it('R-UI-044 the error at the control and its line in the summary leave when the value changes, the summary with its last line', async () => {
    const e = refusal([
      { pointer: '/key', code: 'required' },
      { pointer: '/description', code: 'out_of_range', max: 2000, unit: 'characters' },
    ]);
    const { root, lines, edit, submit } = await render(e);
    submit();
    expect(lines()).toEqual(['/key: Fill in this field.', '/description: Enter at most 2,000\u00a0characters.']);
    expect(root.querySelector('quader-text-field .field-error')?.textContent).toContain('2,000');

    edit(root.querySelector<HTMLInputElement>('#f-key')!, 'web');
    expect(lines()).toEqual(['/description: Enter at most 2,000\u00a0characters.']);

    edit(root.querySelector<HTMLInputElement>('quader-text-field input')!, 'shorter');
    expect(root.querySelector('quader-text-field .field-error')).toBeNull();
    expect(root.querySelector('quader-error-summary .summary')).toBeNull();
    // Nothing comes back by itself: only the next refused save shows its problems.
    submit();
    expect(root.querySelector('quader-error-summary .summary')).toBeNull();
  });

  it('R-UI-044 a refused member of a list leaves only when that member changes', async () => {
    const e = refusal([{ pointer: '/includePatterns/3', code: 'invalid_value', reason: 'pattern' }], {
      '/includePatterns': ['a/*', 'b/*', 'c/*', 'bad['],
    });
    const { root, lines, edit } = await render(e);
    const area = root.querySelector<HTMLTextAreaElement>('#f-includePatterns')!;
    edit(area, 'a/*\nb/**\nc/*\nbad[');
    expect(lines()).toHaveLength(1);
    edit(area, 'a/*\nb/**\nc/*\nbad/*');
    expect(lines()).toEqual([]);
  });

  it('R-UI-044 a live check of the new value shows at once, and an error the field never showed is not edited away', async () => {
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({ imports: [LiveHost] }).compileComponents();
    const fixture = TestBed.createComponent(LiveHost);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
    const root = fixture.nativeElement as HTMLElement;
    const input = root.querySelector<HTMLInputElement>('quader-text-field input')!;
    const type = (value: string): void => {
      input.value = value;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      fixture.detectChanges();
    };
    const error = (): string | null => root.querySelector('quader-text-field .field-error')?.textContent?.trim() ?? null;
    type('Web');
    expect(error()).toBeNull();
    input.dispatchEvent(new Event('blur'));
    fixture.detectChanges();
    expect(error()).toBe('Lower case only.');
    type('web team');
    expect(error()).toBe('No spaces.');
    fixture.nativeElement.remove();
  });
});

