import { DestroyRef, Directive, ElementRef, afterNextRender, effect, inject, input, untracked } from '@angular/core';

import { ApiError } from '../api/problem';
import { RefusedFocus, SUBMIT_BUTTON } from './refused-focus';

/**
 * Calls `attempt` on every attempt to submit the form that holds `host` (its `submit`, or a click on its submit or confirm button, so a
 * form saved by a button's click is covered too), and `outside` once when `host` stands in no form. Undone when the caller is destroyed.
 */
export function onSubmitAttempt(host: HTMLElement, attempt: () => void, outside: () => void = () => undefined): void {
  let release = (): void => undefined;
  afterNextRender(() => {
    const form = host.closest('form');
    if (!form) {
      outside();
      return;
    }
    const onSubmit = (): void => attempt();
    const onClick = (e: Event): void => {
      const target = e.target as Element | null;
      if (target?.closest(SUBMIT_BUTTON)) attempt();
    };
    form.addEventListener('submit', onSubmit, true);
    form.addEventListener('click', onClick, true);
    release = () => {
      form.removeEventListener('submit', onSubmit, true);
      form.removeEventListener('click', onClick, true);
    };
  });
  inject(DestroyRef).onDestroy(() => release());
}

/**
 * A field whose value a click changes rather than typing (a chip removed, a suggestion added) says so to its page: a bubbling `change`
 * from its host (R-UI-044, Q-UI-2578). The field's own refusal (`standingFieldError`), `[quaderSettles]` and the error summary settle on
 * it as on a typed edit; without it a refusal stood at the field until the next save.
 */
export function announceEdit(host: HTMLElement): void {
  host.dispatchEvent(new Event('change', { bubbles: true }));
}

/**
 * The person changed the value at `pointer`, in the control `target`: the refusal there leaves (R-UI-044, Q-UI-2558). A refused member of
 * a list the textarea `target` holds one per line (`/includePatterns/3`) leaves only when its line differs from the one the refused
 * request sent; the other members' stand.
 */
export function settleEdit(error: ApiError, pointer: string, target: Element): void {
  const sent = error.sentLists.get(pointer);
  if (!(target instanceof HTMLTextAreaElement) || !sent) {
    error.settle(pointer);
    return;
  }
  for (const member of error.fieldErrors.keys()) {
    if (member === pointer || (member.startsWith(`${pointer}/`) && !listMemberUnchanged(error, member, target))) error.settle(member);
  }
}

/**
 * Whether `pointer` is a member of a list that the textarea `target` holds one per line and that line is still the one the refused
 * request sent: a change of another line leaves that member's problem standing (Q-UI-2558). False for any other pointer or control.
 */
export function listMemberUnchanged(error: ApiError, pointer: string, target: Element): boolean {
  const cut = pointer.lastIndexOf('/');
  const index = Number(pointer.slice(cut + 1));
  const sent = error.sentLists.get(pointer.slice(0, cut));
  if (!(target instanceof HTMLTextAreaElement) || !sent || !Number.isInteger(index) || index >= sent.length) return false;
  const lines = target.value
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l !== '');
  return lines[index] === sent[index]?.trim();
}

/**
 * The clearing of a form that draws its field errors itself and shows no `ErrorSummary` (R-UI-044, Q-UI-2558): set on the form with the
 * refused answer, `[quaderSettles]="failure()"`; a field's element names its pointer, `data-pointer="/minSize"`. An `input` or a `change`
 * inside an element with a pointer settles that pointer's refusal (the nearest such element counts), so the error the form draws from
 * `ApiError.fieldErrors` leaves at once, and the next refused save shows what its answer says.
 */
@Directive({
  selector: '[quaderSettles]',
  host: { '(input)': 'edited($event.target)', '(change)': 'edited($event.target)' },
})
export class SettlesOnEdit {
  /** The refused answer whose field errors the form draws; null while there is none. */
  readonly quaderSettles = input<ApiError | null | undefined>(null);
  private readonly host = inject(ElementRef<HTMLElement>).nativeElement as HTMLElement;

  constructor() {
    const focus = inject(RefusedFocus);
    effect(() => {
      const error = this.quaderSettles();
      if (error) untracked(() => focus.fields(error, () => this.refused(error)));
    });
  }

  /** The elements of the form whose pointer the answer refuses, there or below it. */
  private refused(error: ApiError): readonly HTMLElement[] {
    const pointers = [...error.fieldErrors.keys()];
    const own = this.host.hasAttribute('data-pointer') ? [this.host] : [];
    return [...own, ...this.host.querySelectorAll<HTMLElement>('[data-pointer]')].filter((el) => {
      const at = el.getAttribute('data-pointer') ?? '';
      return pointers.some((p) => p === at || p.startsWith(`${at}/`));
    });
  }

  protected edited(target: EventTarget | null): void {
    const error = this.quaderSettles();
    if (!error || !(target instanceof Element)) return;
    const at = target.closest('[data-pointer]');
    const pointer = at && this.host.contains(at) ? at.getAttribute('data-pointer') : null;
    if (pointer) settleEdit(error, pointer, target);
  }
}
