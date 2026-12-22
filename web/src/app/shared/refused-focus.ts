import { DestroyRef, Injectable, Injector, afterNextRender, inject } from '@angular/core';

import type { ApiError } from '../api/problem';

/** The buttons that send a form. */
export const SUBMIT_BUTTON = 'button[type="submit"], button.btn-confirm, input[type="submit"]';

/** What a refused answer has on the page: the summary of its form, or the elements of its refused fields. */
interface Turn {
  readonly error: ApiError;
  readonly summaries: HTMLElement[];
  readonly fields: (() => readonly HTMLElement[])[];
}

/** The control of a field that takes the focus: the one marked invalid, the chosen radio, then the first the keyboard reaches. */
const CONTROLS = [
  ':is(input, textarea, select, button, [tabindex])[aria-invalid="true"]',
  'input[type="radio"]:checked',
  ':is(input:not([type="hidden"]), textarea, select)',
  'button',
] as const;

/**
 * After a refused save the first refused field comes into view and takes the focus (R-UI-044, Q-UI-2593): the message stood below the
 * fold of a long dialog, and nothing in view said that the save had failed. A form with an error summary moves to the summary, which
 * lists every refused field (R-UI-086); any other to the first refused field in the page's order, whose label, control and message come
 * into view and are read together (`aria-describedby`).
 *
 * The shared fields, `[quaderSettles]` and the summary report here themselves, so no form names it. A save the form's own check stops
 * moves the same way, to the first control marked invalid. It acts once per answer, and only on the answer to a save: a refusal that comes without one (a live preview's), or after the person went on typing, moves nothing.
 */
@Injectable({ providedIn: 'root' })
export class RefusedFocus {
  private readonly injector = inject(Injector);
  private readonly done = new WeakSet<ApiError>();
  private turn: Turn | null = null;
  /** A save was sent and nothing was edited since. */
  private saved = false;

  constructor() {
    const onSubmit = (e: Event): void => this.save(e.target as Element);
    const onClick = (e: Event): void => {
      const button = e.target instanceof Element ? e.target.closest(SUBMIT_BUTTON) : null;
      if (button) this.save(button);
    };
    const onEdit = (): void => void (this.saved = false);
    document.addEventListener('submit', onSubmit, true);
    document.addEventListener('click', onClick, true);
    document.addEventListener('input', onEdit, true);
    document.addEventListener('change', onEdit, true);
    inject(DestroyRef).onDestroy(() => {
      document.removeEventListener('submit', onSubmit, true);
      document.removeEventListener('click', onClick, true);
      document.removeEventListener('input', onEdit, true);
      document.removeEventListener('change', onEdit, true);
    });
  }

  /** The summary in `host` lists the refusals of `error`. */
  summary(error: ApiError, host: HTMLElement): void {
    this.turnOf(error)?.summaries.push(host);
  }

  /** `find` gives the elements that show a refusal of `error`, read once they are drawn. */
  fields(error: ApiError, find: () => readonly HTMLElement[]): void {
    this.turnOf(error)?.fields.push(find);
  }

  private save(from: Element): void {
    this.saved = true;
    const form = from.closest('form') ?? from.closest('[role="dialog"]');
    if (form) afterNextRender(() => this.stopped(form), { injector: this.injector });
  }

  /** The form's own check stopped the save: nothing is sent, and the check's errors stand in the form. */
  private stopped(form: Element): void {
    if (!this.saved || this.turn) return;
    const summary = form.querySelector<HTMLElement>('quader-error-summary .summary');
    const control = summary ?? form.querySelector<HTMLElement>(CONTROLS[0]);
    if (!control || !show(control, control) || summary) return;
    // The control in view may leave its message below the fold.
    for (const id of control.getAttribute('aria-describedby')?.split(' ') ?? []) document.getElementById(id)?.scrollIntoView?.({ block: 'nearest' });
  }

  private turnOf(error: ApiError): Turn | null {
    if (this.turn?.error === error) return this.turn;
    if (this.done.has(error)) return null;
    this.done.add(error);
    if (!this.saved) return null;
    const turn: Turn = { error, summaries: [], fields: [] };
    this.turn = turn;
    afterNextRender(() => this.act(turn), { injector: this.injector });
    return turn;
  }

  private act(turn: Turn): void {
    if (this.turn === turn) this.turn = null;
    if (!this.saved) return;
    this.saved = false;
    const summary = turn.summaries.map((h) => h.querySelector<HTMLElement>('.summary')).find((s) => s !== null);
    if (summary) {
      show(summary, summary);
      return;
    }
    const all = [...new Set(turn.fields.flatMap((find) => find()))].filter((f) => f.isConnected);
    // A field inside another (a form refused as a whole, one member of it besides): the inner one says where.
    const inner = all.filter((f) => !all.some((o) => o !== f && f.contains(o)));
    inner.sort((a, b) => (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1));
    for (const field of inner) {
      const control = controlOf(field);
      if (control && show(field, control)) return;
    }
  }
}

function controlOf(field: HTMLElement): HTMLElement | null {
  for (const selector of CONTROLS) {
    const found = [...field.querySelectorAll<HTMLElement>(selector)].find((c) => !c.matches(':disabled'));
    if (found) return found;
  }
  return null;
}

/** Focuses `control` and brings the whole of `field` into view; false where it cannot take the focus (a control of a closed region). */
function show(field: HTMLElement, control: HTMLElement): boolean {
  control.focus({ preventScroll: true });
  if (document.activeElement !== control) return false;
  field.scrollIntoView?.({ block: 'nearest' });
  return true;
}
