import { ChangeDetectionStrategy, Component, effect, inject, input, signal, untracked } from '@angular/core';
import { ExplainApi, ExplainRequest, PermissionExplanation } from '../../api/explain-api';
import { ApiError } from '../../api/problem';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { Explanation } from './explanation';

/**
 * **Why?** beside a verdict of a screen about the reader itself (R-UI-028, Q-AUTHZ-401): a quiet disclosure that asks
 * `POST /api/v1/authz/explain` for the caller's own credential when it is opened, not before, and shows the explanation in its short
 * form. It answers a question at one moment and does not read again by itself; **Ask again** asks once more.
 */
@Component({
  selector: 'quader-explain-why',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Busy, Disclosure, ErrorNotice, Explanation, Loading],
  template: `
    <quader-disclosure [inline]="true" [heading]="label()" [(expanded)]="open" data-testid="explain-why">
      @if (open()) {
        <div class="why">
          @if (failure(); as e) {
            <quader-error-notice [error]="e" (retry)="ask()" />
          } @else if (answer(); as a) {
            <quader-explanation [answer]="a" [compact]="true" [self]="true" />
            <p>
              <button class="btn btn-tertiary btn-sm" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="ask()" i18n="@@why.ask-again">
                Ask again
              </button>
            </p>
          } @else {
            <quader-loading i18n="@@why.loading">Asking why.</quader-loading>
          }
        </div>
      }
    </quader-disclosure>
  `,
  styles: `
    :host {
      display: block;
      min-inline-size: 0;
    }
    .why {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-2);
      padding-inline-start: var(--quader-space-3);
      border-inline-start: 2px solid var(--quader-border);
    }
    p {
      margin: 0;
    }
  `,
})
export class ExplainWhy {
  private readonly api = inject(ExplainApi);

  /** The question about the caller itself: no `principal`, a `token` only of its own. */
  readonly question = input.required<ExplainRequest>();
  readonly label = input($localize`:@@why.label:Why?`);

  protected readonly open = signal(false);
  protected readonly answer = signal<PermissionExplanation | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly busy = signal(false);

  constructor() {
    // Asked when opened, and again when the question changes while it is open; closed, it keeps the last answer.
    effect(() => {
      this.question();
      if (!this.open()) return;
      untracked(() => void this.ask());
    });
  }

  protected async ask(): Promise<void> {
    this.busy.set(true);
    try {
      this.answer.set(await this.api.explain(this.question()));
      this.failure.set(null);
    } catch (e) {
      this.answer.set(null);
      this.failure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
