import { Component, ElementRef, Injector, LOCALE_ID, afterNextRender, computed, inject, input, output } from '@angular/core';
import { ApiError, FieldProblem } from '../api/problem';
import { describeProblem } from '../core/http/problem-messages';
import { failureReport } from './failure-report';
import { TechnicalDetails } from './technical-details';

/** One line of the error summary: where, what, and which control to focus. */
export interface SummaryItem {
  readonly label: string;
  readonly message: string;
  readonly targetId: string;
}

/**
 * The sentence of a path pattern refused because the packages of a repository it covers have no path of their own (R-AUTHZ-005,
 * Q-AUTHZ-343): the server names the repository on the problem, and the screen says why and what narrows instead in its own
 * language. Null for any other problem.
 */
export function noPackagePathsMessage(problem: { readonly code: string; readonly repository?: string }): string | null {
  const repository = problem.repository;
  if (problem.code !== 'invalid_pattern' || !repository) return null;
  return $localize`:@@problem.no-package-paths:A path pattern cannot narrow ${repository}:repository:: its packages have no path of their own. Narrow it by package names instead, or leave the paths empty.`;
}

/** The translated message of one field problem; an unknown code shows the server's English detail. */
export function fieldMessage(problem: FieldProblem): string {
  const own = noPackagePathsMessage(problem);
  if (own) return own;
  const text = describeProblem(
    new ApiError(422, { code: problem.code, detail: problem.detail }, null),
  );
  return text.known ? text.text : (problem.detail ?? problem.code);
}

/** The text for the field problem at `pointer` of a failed write, or null. */
export function fieldErrorAt(error: ApiError | null, pointer: string): string | null {
  const problem = error?.fieldErrors.get(pointer);
  return problem ? fieldMessage(problem) : null;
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
    @if (items().length > 0) {
      <div class="summary" role="alert" tabindex="-1">
        <h2 class="title" i18n="@@field-errors.title">Some entries are not valid</h2>
        <ul>
          @for (item of items(); track item.targetId + item.message) {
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

  /** Moves the focus to the summary, after a submit that it reports (R-UI-086). */
  focusSummary(): void {
    afterNextRender(() => (this.host.nativeElement as HTMLElement).querySelector<HTMLElement>('.summary')?.focus(), {
      injector: this.injector,
    });
  }

  protected focus(id: string): void {
    this.reveal.emit(id);
    document.getElementById(id)?.focus();
    afterNextRender(() => document.getElementById(id)?.focus(), { injector: this.injector });
  }
}
