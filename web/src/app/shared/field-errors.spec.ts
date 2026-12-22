import { Component, Type, computed, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { ApiError, FieldProblem } from '../api/problem';
import { TextField } from './access/fields';
import { SettlesOnEdit } from './field-edit';
import { PROJECT_FIELDS } from '../features/projects/project-dialog';
import { PROJECT_QUOTA_FIELDS } from '../features/projects/project-storage-quota';
import { INVALIDATE_FIELDS } from '../features/repositories/remote-cache';
import { REPOSITORY_QUOTA_FIELDS } from '../features/repositories/repository-storage-quota';
import { BANNER_FIELDS, MODE_FIELDS } from '../features/settings/general-settings';
import { TRASH_FIELDS } from '../features/settings/storage/trash-section';
import { ErrorSummary, ProblemWords, SummaryItem, fieldErrorAt, fieldMessage, noticeBeside } from './field-errors';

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

/** A summary whose lines lead to a section of several controls (`/scope`) and to one control inside it (`/scope/actions`). */
@Component({
  imports: [ErrorSummary],
  template: `
    <form>
      <quader-error-summary [items]="items()" [error]="error()" />
      <fieldset id="f-scope">
        <input id="f-scope-name" name="name" />
        <input id="f-scope-actions" name="actions" />
      </fieldset>
    </form>
  `,
})
class SectionHost {
  readonly error = signal<ApiError | null>(null);
  readonly items = computed<readonly SummaryItem[]>(() =>
    [...(this.error()?.fieldErrors ?? [])].map(([pointer, problem]) => ({
      label: pointer,
      message: fieldMessage(problem),
      targetId: pointer === '/scope' ? 'f-scope' : 'f-scope-actions',
      pointer,
    })),
  );
}

/** A form that draws its errors itself and shows no summary: the directive settles a field's pointer on its edit. */
@Component({
  imports: [SettlesOnEdit],
  template: `
    <form [quaderSettles]="error()">
      <div data-pointer="/minSize"><input id="min" /></div>
      @if (at('/minSize'); as text) {
        <p class="field-error" id="min-error">{{ text }}</p>
      }
      <div data-pointer="/linkLifeSeconds"><input id="life" /></div>
      @if (at('/linkLifeSeconds'); as text) {
        <p class="field-error" id="life-error">{{ text }}</p>
      }
    </form>
  `,
})
class OwnErrorsHost {
  readonly error = signal<ApiError | null>(null);
  at(pointer: string): string | null {
    return fieldErrorAt(this.error(), pointer);
  }
}

/**
 * A form without a summary whose shared fields are given the answer and their pointers (Q-UI-2562): the name with a check of the
 * screen, the description with none.
 */
@Component({
  imports: [TextField],
  template: `
    <form (submit)="$event.preventDefault()">
      <quader-text-field label="Name" width="name" [(value)]="name" [error]="check()" [refusal]="error()" pointer="/name" />
      <quader-text-field label="Description" width="full" [(value)]="description" [refusal]="error()" pointer="/description" />
      <button type="submit">Save</button>
    </form>
  `,
})
class RefusalHost {
  readonly error = signal<ApiError | null>(null);
  readonly name = signal('web');
  readonly description = signal('');
  readonly check = computed(() => (/^[a-z]*$/.test(this.name()) ? null : 'Lower case only.'));
}

/** A shared field given a form's own words for the answer's problem (Q-UI-2563). */
@Component({
  imports: [TextField],
  template: `
    <form (submit)="$event.preventDefault()">
      <quader-text-field label="Owner" width="name" [(value)]="owner" [refusal]="error()" pointer="/owner" [words]="words" />
      <button type="submit">Add</button>
    </form>
  `,
})
class WordsHost {
  readonly error = signal<ApiError | null>(null);
  readonly owner = signal('ci');
  readonly words: ProblemWords = (p) => (p.code === 'invalid_value' ? 'No user or group has this name.' : fieldMessage(p));
}

async function mount<T>(type: Type<T>) {
  TestBed.resetTestingModule();
  await TestBed.configureTestingModule({ imports: [type] }).compileComponents();
  const fixture = TestBed.createComponent(type);
  document.body.appendChild(fixture.nativeElement);
  return fixture;
}

function typeInto(fixture: { detectChanges(): void }, el: HTMLInputElement, value: string): void {
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
  fixture.detectChanges();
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

  it('R-UI-044 a live check of the screen shows the sentence of each value as it stands, and leaves once the value passes', async () => {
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
    // A check is the screen's own: the same sentence for the next wrong value stands (Q-UI-2564).
    type('web teams');
    expect(error()).toBe('No spaces.');
    type('web');
    expect(error()).toBeNull();
    fixture.nativeElement.remove();
  });

  it('R-UI-044 a line that leads to a section leaves on an edit inside it, unless a line of the edited control itself stands', async () => {
    const fixture = await mount(SectionHost);
    fixture.componentInstance.error.set(
      refusal([
        { pointer: '/scope', code: 'invalid_value', reason: 'at_least_one' },
        { pointer: '/scope/actions', code: 'required' },
      ]),
    );
    fixture.detectChanges();
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const lines = (): number => root.querySelectorAll('quader-error-summary li').length;
    expect(lines()).toBe(2);
    typeInto(fixture, root.querySelector<HTMLInputElement>('#f-scope-actions')!, 'read');
    expect(fixture.componentInstance.error()!.settled('/scope/actions')).toBe(true);
    expect(fixture.componentInstance.error()!.settled('/scope')).toBe(false);
    typeInto(fixture, root.querySelector<HTMLInputElement>('#f-scope-name')!, 'web');
    expect(lines()).toBe(0);
    fixture.nativeElement.remove();
  });

  it('R-UI-044 a form that draws its own errors loses the error of the edited field, and the others stand', async () => {
    const fixture = await mount(OwnErrorsHost);
    fixture.componentInstance.error.set(
      refusal([
        { pointer: '/minSize', code: 'out_of_range', min: 1, unit: 'bytes' },
        { pointer: '/linkLifeSeconds', code: 'required' },
      ]),
    );
    fixture.detectChanges();
    const root = fixture.nativeElement as HTMLElement;
    expect(root.querySelector('#min-error')).not.toBeNull();
    typeInto(fixture, root.querySelector<HTMLInputElement>('#min')!, '5');
    expect(root.querySelector('#min-error')).toBeNull();
    expect(root.querySelector('#life-error')?.textContent).toContain('Fill in this field.');
    fixture.nativeElement.remove();
  });
});

describe('A shared field given the answer and its pointer (R-UI-044)', () => {
  async function mountRefusal() {
    const fixture = await mount(RefusalHost);
    fixture.detectChanges();
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const [name, description] = [...root.querySelectorAll('quader-text-field')] as HTMLElement[];
    const errorOf = (field: HTMLElement): string | null => field.querySelector('.field-error')?.textContent?.trim() ?? null;
    const submit = (): void => {
      root.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
      fixture.detectChanges();
    };
    return { fixture, name: name!, description: description!, errorOf, submit, input: name!.querySelector('input')! };
  }

  it('R-UI-044 an edit settles the answer\'s refusal, the check of the screen shows at once, and a stopped submit brings nothing back', async () => {
    const { fixture, name, description, errorOf, submit, input } = await mountRefusal();
    const problem: FieldProblem = { pointer: '/name', code: 'required' };
    const e = refusal([problem, { pointer: '/description', code: 'required' }]);
    submit();
    fixture.componentInstance.error.set(e);
    fixture.detectChanges();
    expect(errorOf(name)).toBe(fieldMessage(problem));
    expect(errorOf(description)).toBe(fieldMessage(problem));
    typeInto(fixture, input, 'Web');
    expect(e.settled('/name')).toBe(true);
    expect(errorOf(name)).toBe('Lower case only.');
    typeInto(fixture, input, 'web');
    expect(errorOf(name)).toBeNull();
    // The submit sends nothing here, as one a check stops: the settled refusal stays away, the other field's stands.
    submit();
    expect(errorOf(name)).toBeNull();
    expect(errorOf(description)).toBe(fieldMessage(problem));
    fixture.nativeElement.remove();
  });

  it('R-UI-044 a check of the screen whose sentence stays the same through the next values stands at each of them', async () => {
    const { fixture, name, errorOf, submit, input } = await mountRefusal();
    submit();
    typeInto(fixture, input, 'Web');
    expect(errorOf(name)).toBe('Lower case only.');
    typeInto(fixture, input, 'Webs');
    expect(errorOf(name)).toBe('Lower case only.');
    fixture.nativeElement.remove();
  });
});

describe('A shared field says the problem in the form\'s own words (R-UI-044)', () => {
  it('R-UI-044 the form\'s words say the refused problem at the field, and leave with it on an edit', async () => {
    const fixture = await mount(WordsHost);
    fixture.detectChanges();
    await fixture.whenStable();
    (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('button')!.click();
    fixture.componentInstance.error.set(refusal([{ pointer: '/owner', code: 'invalid_value', reason: 'refused' }]));
    fixture.detectChanges();
    const root = fixture.nativeElement as HTMLElement;
    const error = (): string | null => root.querySelector('.field-error')?.textContent?.trim() ?? null;
    expect(error()).toBe('No user or group has this name.');
    typeInto(fixture, root.querySelector('input')!, 'ci-team');
    expect(error()).toBeNull();
    fixture.nativeElement.remove();
  });
});

describe('A form\'s notice beside its fields (R-UI-044)', () => {
  const conflict = new ApiError(409, { code: 'conflict' }, 'req-2', null, { call: { method: 'PATCH', path: '/api/v1/x' } });
  // Per form whose notice now follows the refused members: one member at a field of the form, and one that is not.
  const forms: readonly [string, readonly string[], string, string][] = [
    ['banner', BANNER_FIELDS, '/title', '/endsAt'],
    ['maintenance mode', MODE_FIELDS, '/retryAfterSeconds', '/enabled'],
    ['trash', TRASH_FIELDS, '/trash/retentionDays', '/trash/enabled'],
    ['project quota', PROJECT_QUOTA_FIELDS, '/quotaBytes', '/quotaWarnPercent'],
    ['project', PROJECT_FIELDS, '/key', '/visibility'],
    ['cache invalidation', INVALIDATE_FIELDS, '/path', '/repository'],
    ['repository quota', REPOSITORY_QUOTA_FIELDS, '/storage/quota', '/storage/blobStore'],
  ];
  it.each(forms)('R-UI-044 the %s form shows no notice for a refusal its fields say, also once corrected, and one for any other', (_, fields, atField, elsewhere) => {
    const atFields = refusal([{ pointer: atField, code: 'required' }]);
    expect(noticeBeside(atFields, fields)).toBeNull();
    atFields.settle(atField);
    expect(noticeBeside(atFields, fields)).toBeNull();
    const beside = refusal([{ pointer: atField, code: 'required' }, { pointer: elsewhere, code: 'required' }]);
    expect(noticeBeside(beside, fields)).toBe(beside);
    expect(noticeBeside(conflict, fields)).toBe(conflict);
    expect(noticeBeside(null, fields)).toBeNull();
  });
});
