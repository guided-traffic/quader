import { DestroyRef, Directive, ElementRef, Signal, afterNextRender, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { ApiError } from '../api/problem';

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
      if (target?.closest('button[type="submit"], button.btn-confirm, input[type="submit"]')) attempt();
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
 * The error of a shared field as it stands after the person's edits (R-UI-044, Q-UI-2558): once the value of a control inside the
 * field changes (an `input` or a `change` that bubbles to the host), the error that stood then leaves, and it does not come back until
 * the next attempt to submit the field's form, which shows what the next answer or check says. An error of another text (a live check
 * of the new value) shows at once, and once the error has changed after the edit (gone, or another text), the same text coming back
 * shows too; a field outside any form has no submit, so only such a new text shows. An error the field did not
 * show at the edit (`shown`, the field's rule of when it reveals one) is not edited away: the person never saw it. Every shared field
 * with an `error` input reads its error through it, so no form wires it.
 */
export function editedAway(error: Signal<string | null>, shown: Signal<boolean> = signal(true)): Signal<string | null> {
  const host = inject(ElementRef<HTMLElement>).nativeElement as HTMLElement;
  /** The error the person edited away: undefined while there was no edit since the last submit. */
  const away = signal<string | null | undefined>(undefined);
  const onEdit = (): void => {
    // A second edit keeps the error the first one edited away: the field's error has not been asked again since.
    if (untracked(away) === undefined) away.set(untracked(shown) ? untracked(error) : null);
  };
  host.addEventListener('input', onEdit);
  host.addEventListener('change', onEdit);
  inject(DestroyRef).onDestroy(() => {
    host.removeEventListener('input', onEdit);
    host.removeEventListener('change', onEdit);
  });
  onSubmitAttempt(host, () => away.set(undefined));
  // Once the field's error is another (none, or a check's other sentence), the edited-away error is over: the same sentence coming
  // back later is a check of the new value and shows.
  effect(() => {
    const e = error();
    if (untracked(away) !== undefined && e !== untracked(away)) away.set(undefined);
  });
  return computed(() => {
    const e = error();
    return e !== null && e === away() ? null : e;
  });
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

  protected edited(target: EventTarget | null): void {
    const error = this.quaderSettles();
    if (!error || !(target instanceof Element)) return;
    const at = target.closest('[data-pointer]');
    const pointer = at && this.host.contains(at) ? at.getAttribute('data-pointer') : null;
    if (pointer) settleEdit(error, pointer, target);
  }
}
