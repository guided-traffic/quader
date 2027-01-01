import {
  Component,
  DestroyRef,
  ElementRef,
  Injector,
  LOCALE_ID,
  Signal,
  afterNextRender,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { ApiError, FieldProblem } from '../api/problem';
import { describeProblem } from '../core/http/problem-messages';
import { failureReport } from './failure-report';
import { listMemberUnchanged, onSubmitAttempt, settleEdit } from './field-edit';
import { fieldWords } from './field-words';
import { RefusedFocus } from './refused-focus';
import { TechnicalDetails } from './technical-details';

/** One line of the error summary: where, what, and which control to focus. */
export interface SummaryItem {
  readonly label: string;
  readonly message: string;
  readonly targetId: string;
  /**
   * The pointer of the server's problem the line says; absent on a line of the form's own check. A change of the control the line
   * leads to settles it (`ApiError.settle`), and the line leaves (Q-UI-2558).
   */
  readonly pointer?: string;
}

/**
 * The sentence of a path pattern refused because the packages of a repository it covers have no path of their own (R-AUTHZ-005,
 * Q-AUTHZ-343): the server names the repository on the problem, and the screen says why and what narrows instead in its own
 * language. Null for any other problem.
 */
export function noPackagePathsMessage(problem: {
  readonly code: string;
  readonly reason?: string;
  readonly repository?: string;
}): string | null {
  const repository = problem.repository;
  if (problem.code !== 'invalid_value' || problem.reason !== 'pattern' || !repository) return null;
  return $localize`:@@problem.no-package-paths:A path pattern cannot narrow ${repository}:repository:: its packages have no path of their own. Narrow it by package names instead, or leave the paths empty.`;
}

/**
 * The translated message of one field problem (R-UI-044, Q-UI-2557): a member refused as a whole in the words of its problem code, else
 * the code's words from the problem's members (`fieldWords`), else the words of a code a screen made up itself, else a translated
 * sentence that the value is not accepted. The server's English `detail` is never the message: it stands under the technical details
 * of the summary (R-UI-216); a refused member whose problem code the screen does not know reads the status's general sentence.
 */
export function fieldMessage(problem: FieldProblem): string {
  if (problem.code === 'invalid_value' && problem.reason === 'refused' && problem.problem) {
    return describeProblem(new ApiError(422, { code: problem.problem, detail: problem.detail }, null)).text;
  }
  const own = noPackagePathsMessage(problem) ?? fieldWords(problem);
  if (own) return own;
  const text = describeProblem(new ApiError(422, { code: problem.code, detail: problem.detail }, null));
  return text.known ? text.text : $localize`:@@field.not-accepted:This value is not accepted. Check it and try again.`;
}

/**
 * A form's own sentence of a refused problem, where it says more than the words of its code (Q-UI-2563): the bounds of a delegation, the
 * kind of an owner, a pattern a virtual repository ignores. A shared field given the answer and its pointer says the problem in it.
 */
export type ProblemWords = (problem: FieldProblem) => string;

/** The text for the field problem at `pointer` of a failed write, or null: in the form's own `words` where it gives them (Q-UI-2563). */
export function fieldErrorAt(error: ApiError | null, pointer: string, words: ProblemWords = fieldMessage): string | null {
  const problem = error?.fieldErrors.get(pointer);
  return problem ? words(problem) : null;
}

/**
 * The error a shared field shows (R-UI-044, Q-UI-2558, Q-UI-2562, Q-UI-2564), read in the field's injection context. A field that names
 * the refused answer and its member (`refusal`, `pointer`) shows the answer's problem at the pointer or below it until the person changes
 * the field's value: the change settles it on the answer, so the summary and every view built from the answer follow, and only the next
 * refused save brings one back. A form whose sentence of a refusal says more than its code's (`words`) gives it. The field's `check` is
 * the screen's own check of the current value, shown as it stands, never hidden for its sentence; a form whose check is made at a submit
 * clears it when the field changes. A refusal that a save brings takes the focus to the first field refused (`RefusedFocus`).
 */
export function standingFieldError(
  check: Signal<string | null>,
  refusal: Signal<ApiError | null | undefined>,
  pointer: Signal<string | null>,
  words: Signal<ProblemWords | null> = signal(null),
): Signal<string | null> {
  const host = inject(ElementRef<HTMLElement>).nativeElement as HTMLElement;
  const onEdit = (event: Event): void => {
    const e = untracked(refusal);
    const p = untracked(pointer);
    if (e && p && event.target instanceof Element) settleEdit(e, p, event.target);
  };
  host.addEventListener('input', onEdit);
  host.addEventListener('change', onEdit);
  inject(DestroyRef).onDestroy(() => {
    host.removeEventListener('input', onEdit);
    host.removeEventListener('change', onEdit);
  });
  const focus = inject(RefusedFocus);
  effect(() => {
    const e = refusal();
    const p = pointer();
    if (!e || p === null) return;
    untracked(() => {
      if (problemsAt(e.fieldErrors, p).length > 0) focus.fields(e, () => [host]);
    });
  });
  return computed(() => {
    const p = pointer();
    const e = refusal();
    const problem = e && p !== null ? problemsAt(e.fieldErrors, p)[0] : undefined;
    return problem ? (words() ?? fieldMessage)(problem) : check();
  });
}

/**
 * The failure a form without a summary shows as a notice beside its fields (Q-UI-2558, Q-UI-2562): none where the answer refused fields
 * alone and each stands at one of the form's `pointers` or below it, also once the person corrected them (`refusedFields`, which a settle
 * does not shrink); else the failure itself.
 */
export function noticeBeside(error: ApiError | null | undefined, pointers: readonly string[]): ApiError | null {
  if (!error) return null;
  const refused = [...error.refusedFields.keys()];
  return refused.length > 0 && refused.every((p) => pointers.some((f) => p === f || p.startsWith(`${f}/`))) ? null : error;
}

/** The problems at a pointer or below it (`/includePatterns` also matches `/includePatterns/3`). */
export function problemsAt(
  errors: ReadonlyMap<string, FieldProblem>,
  pointer: string,
): readonly FieldProblem[] {
  return [...errors.entries()]
    .filter(([p]) => p === pointer || p.startsWith(`${pointer}/`))
    .map(([, problem]) => problem);
}

/**
 * The error summary at the top of a form (R-UI-044, WCAG 3.3.1): every field problem with a
 * button that moves focus to its control. The summary is an alert, so it is announced when it appears.
 */
@Component({
  selector: 'quader-error-summary',
  imports: [TechnicalDetails],
  template: `
    @if (shown().length > 0) {
      <div class="summary" role="alert" tabindex="-1">
        <h2 class="title" i18n="@@field-errors.title">Some entries are not valid</h2>
        <ul>
          @for (item of shown(); track item.targetId + item.message) {
            <!-- The colon follows the field's name: the line breaks around the button put a space before it ("Priority : …"). -->
            <li>
              <button type="button" class="link" (click)="focus(item.targetId)">{{ item.label }}</button>:&ngsp;{{ item.message }}
            </li>
          }
        </ul>
        <!-- The answer that refused the fields, whole and folded (R-UI-216): its status, call, time and request ID for a report. -->
        @if (report(); as text) {
          <quader-technical-details>
            <pre class="report" translate="no">{{ text }}</pre>
          </quader-technical-details>
        }
      </div>
    }
  `,
  styles: `
    .summary {
      margin-block: var(--quader-space-3);
      padding: var(--quader-space-3) var(--quader-space-4);
      border: 2px solid var(--quader-status-bad);
      border-radius: var(--quader-radius-m);
    }
    .title {
      margin: 0 0 var(--quader-space-2);
      font: var(--quader-type-title-small);
    }
    ul {
      margin: 0;
      padding-inline-start: var(--quader-space-4);
    }
    .report {
      margin: 0;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
      font-size: 0.8125rem;
    }
    .link {
      padding: 0;
      border: 0;
      background: none;
      color: var(--quader-link);
      font: inherit;
      text-decoration: underline;
      cursor: pointer;
    }
  `,
})
export class ErrorSummary {
  readonly items = input.required<readonly SummaryItem[]>();
  /** The answer that refused the fields: its whole report stands folded under the list (R-UI-216). */
  readonly error = input<ApiError | null>(null);
  /**
   * The controls the person changed since the answer or the last attempt to submit, for the lines without a pointer (the form's own
   * check, or a problem a form lists by its field): kept with the answer they were changed under, so a new answer starts afresh.
   */
  private readonly editedTargets = signal<{ readonly error: ApiError | null; readonly ids: readonly string[] }>({ error: null, ids: [] });
  /** The lines that still stand: a line of a problem the person corrected leaves, and the summary with its last line (Q-UI-2558). */
  protected readonly shown = computed(() => {
    const e = this.error();
    const edited = this.editedTargets();
    const ids = edited.error === e ? edited.ids : [];
    return this.items().filter((item) => (item.pointer ? !e?.settled(item.pointer) : !ids.includes(item.targetId)));
  });

  private readonly locale = inject(LOCALE_ID);
  protected readonly report = computed(() => {
    const e = this.error();
    // A refusal the screen made up itself (no call went out) has no answer to report.
    return e?.answer.call ? failureReport([e], this.locale) : null;
  });
  /**
   * A link of the summary was chosen: the screen opens the closed region that holds `id` (R-UI-083), and the field is focused once
   * the region is open.
   */
  readonly reveal = output<string>();

  private readonly host = inject(ElementRef<HTMLElement>);
  private readonly injector = inject(Injector);

  constructor() {
    // A change of a control anywhere on the page: the summary's own lines decide whether it corrects one of them. Bubbling, so a
    // control's own handler has written the value first.
    const onEdit = (event: Event): void => this.edited(event.target);
    document.addEventListener('input', onEdit);
    document.addEventListener('change', onEdit);
    inject(DestroyRef).onDestroy(() => {
      document.removeEventListener('input', onEdit);
      document.removeEventListener('change', onEdit);
    });
    const focus = inject(RefusedFocus);
    effect(() => {
      const e = this.error();
      if (e) untracked(() => focus.summary(e, this.host.nativeElement as HTMLElement));
    });
    onSubmitAttempt(this.host.nativeElement as HTMLElement, () => this.editedTargets.set({ error: null, ids: [] }));
  }

  /**
   * The person changed the value of `target`: each line whose control is `target` or holds it leaves (Q-UI-2558). A line of a server's
   * problem is settled on the answer, so the error at the control leaves with it; a refused member of a list (`/includePatterns/3`)
   * only when that member changed, its line of the textarea differing from the one the refused request sent. A line without a pointer
   * leaves until the next attempt to submit.
   */
  private edited(target: EventTarget | null): void {
    if (!(target instanceof Element)) return;
    const error = this.error();
    // The lines whose control is the changed one or holds it; of a section that holds the control of another line, that line alone.
    const holding = this.items()
      .map((item) => ({ item, control: document.getElementById(item.targetId) }))
      .filter((h): h is { item: SummaryItem; control: HTMLElement } => !!h.control && h.control.contains(target));
    const innermost = holding.filter((h) => !holding.some((o) => o.control !== h.control && h.control.contains(o.control)));
    for (const { item } of innermost) {
      if (!item.pointer) {
        this.editedTargets.update((e) => ({ error, ids: [...(e.error === error ? e.ids : []), item.targetId] }));
      } else if (error && !error.settled(item.pointer) && !listMemberUnchanged(error, item.pointer, target)) {
        error.settle(item.pointer);
      }
    }
  }

  /** Moves the focus to the summary after a submit the form's own check stopped (R-UI-086); after a refused one it moves by itself. */
  focusSummary(): void {
    afterNextRender(() => (this.host.nativeElement as HTMLElement).querySelector<HTMLElement>('.summary')?.focus(), {
      injector: this.injector,
    });
  }

  protected focus(id: string): void {
    this.reveal.emit(id);
    // A target that groups controls (a row of a list) takes no focus itself: its first refused control does.
    const move = (): void => {
      const target = document.getElementById(id);
      (target?.querySelector<HTMLElement>('[aria-invalid="true"]') ?? target)?.focus();
    };
    move();
    afterNextRender(move, { injector: this.injector });
  }
}
