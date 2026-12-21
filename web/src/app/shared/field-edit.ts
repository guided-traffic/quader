import { DestroyRef, ElementRef, Signal, afterNextRender, computed, inject, signal, untracked } from '@angular/core';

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
 * of the new value) shows at once; a field outside any form has no submit, so only such a new text shows. An error the field did not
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
  return computed(() => {
    const e = error();
    return e !== null && e === away() ? null : e;
  });
}
