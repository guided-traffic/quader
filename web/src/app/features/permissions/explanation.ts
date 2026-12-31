import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ExplanationSource, ExplanationStep, PermissionExplanation } from '../../api/explain-api';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Disclosure } from '../../shared/ui/disclosure';
import { formatCount } from '../../shared/format-count';
import { Count } from '../../shared/ui/figure';
import { ValueText, ValueTextView } from '../../shared/value-list';
import {
  LinkRights,
  decidingSteps,
  decisionWord,
  explanationText,
  hiddenWhereAsked,
  principalLink,
  scopeText,
  sourceLink,
  sourceText,
  stepSentence,
  summary,
} from './explanation-words';

/** A step as the list shows it: its sentence, its icon, the links of its sources and of the owners it names. */
interface StepView {
  readonly step: ExplanationStep;
  readonly sentence: ValueText;
  readonly icon: string;
  readonly tone: 'ok' | 'bad' | 'neutral' | 'warn';
  readonly sources: readonly { readonly text: ValueText; readonly link: readonly string[] | null; readonly via: string | null }[];
  readonly owners: readonly string[];
}

/**
 * The answer of an explanation (R-UI-028, R-AUTHZ-024): the decision as icon and word with its reason code, one sentence of who can or
 * cannot do what where, then the evaluator's checks as an ordered list in evaluation order, each with its sources linked to the page
 * that holds them (a policy, a project's members, a CI mapping, a principal), the step that decided marked; **Copy as text** and
 * **Copy as JSON** for a support ticket. `compact` (the **Why?** of a screen, simple by default): the decision, the sentence and the
 * deciding step, the whole trace behind **Every check**.
 */
@Component({
  selector: 'quader-explanation',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Disclosure, NgTemplateOutlet, RouterLink, ValueTextView],
  template: `
    <div class="explanation" data-testid="explanation" [attr.data-decision]="answer().decision">
      <p class="decision" [class.ok]="answer().decision === 'allow'" [class.bad]="answer().decision === 'deny'">
        <span class="material-icons" aria-hidden="true">{{ answer().decision === 'allow' ? 'check_circle' : 'cancel' }}</span>
        <strong>{{ word() }}</strong>&ngsp;<code translate="no" class="reason">{{ answer().reason }}</code>
        @if (answer().status !== 200) {
          &ngsp;<span class="status" translate="no">{{ answer().status }}</span>
        }
      </p>
      <p class="summary"><quader-value-text [text]="sentence()" /></p>
      @if (answer().conditional) {
        <p class="muted" data-testid="explanation-conditional" i18n="@@why.conditional-note">
          Some of the mapping's jobs may hold it: a grant renders from the job's claims. The answer for one job needs one of its tokens.
        </p>
      }
      @if (compact()) {
        @for (v of deciding(); track $index) {
          <div class="row deciding" data-testid="explanation-deciding">
            <ng-container *ngTemplateOutlet="stepBody; context: { $implicit: v }" />
          </div>
        }
        <quader-disclosure [inline]="true" i18n-heading="@@why.every-check" heading="Every check" [count]="checksCount(views().length)" [(expanded)]="traceOpen">
          @if (traceOpen()) {
            <ng-container *ngTemplateOutlet="trace" />
          }
        </quader-disclosure>
      } @else {
        <ng-container *ngTemplateOutlet="trace" />
      }
    </div>

    <ng-template #trace>
      <dl class="facts">
        <dt i18n="@@why.fact.principals">Principals</dt>
        <dd>
          @for (p of answer().subject.principals; track p) {
            @if (linkOf(p); as l) {
              <a [routerLink]="l" translate="no">{{ p }}</a>
            } @else {
              <code translate="no">{{ p }}</code>
            }
            {{ $last ? '' : ' ' }}
          } @empty {
            <span class="muted" i18n="@@why.fact.no-principals">None</span>
          }
        </dd>
        @if (answer().subject.projectRole; as r) {
          <dt i18n="@@why.fact.role">Project role</dt>
          <dd>
            <ng-container i18n="@@why.fact.role-value"><code translate="no">{{ r.role }}</code> in <a [routerLink]="['/projects', r.project, 'members']" translate="no">{{ r.project }}</a>, through {{ r.via.join(', ') }}</ng-container>
          </dd>
        }
        @if (answer().subject.token; as t) {
          <dt i18n="@@why.fact.token">Token</dt>
          <dd><code translate="no">{{ t.id }}</code> · <span translate="no">{{ t.type }}</span></dd>
        }
        @if (answer().subject.scope; as s) {
          <dt i18n="@@why.fact.scope">Scope</dt>
          <dd data-testid="explanation-scope">{{ scope(s) }}</dd>
        }
        @if (answer().subject.projectIdentity; as id) {
          <dt i18n="@@why.fact.project-identity">CI project</dt>
          <dd><code translate="no">{{ id }}</code></dd>
        }
        <dt i18n="@@why.fact.endpoint">Endpoint</dt>
        <dd>
          @if (answer().coordinate.endpoint; as e) {
            <code translate="no">{{ e }}</code>
          } @else if (hiddenWhereAsked(answer())) {
            <ng-container i18n="@@why.fact.asked-endpoint">The one you ask on</ng-container>
          } @else {
            <span class="muted" i18n="@@why.fact.no-endpoint">None: the decision applies no exposure rule</span>
          }
        </dd>
      </dl>
      <ol class="steps" [attr.aria-label]="stepsLabel">
        @for (v of views(); track $index) {
          <li [class.decides]="v.step.decides" data-testid="explanation-step" [attr.data-check]="v.step.check">
            <div class="row">
              <ng-container *ngTemplateOutlet="stepBody; context: { $implicit: v }" />
            </div>
          </li>
        }
      </ol>
      <p class="copy">
        <button class="btn btn-default btn-sm" type="button" (click)="copy('text')">
          <span class="material-icons" aria-hidden="true">content_copy</span>
          <ng-container i18n="@@why.copy-text">Copy as text</ng-container>
        </button>
        <button class="btn btn-default btn-sm" type="button" (click)="copy('json')">
          <span class="material-icons" aria-hidden="true">data_object</span>
          <ng-container i18n="@@why.copy-json">Copy as JSON</ng-container>
        </button>
      </p>
    </ng-template>

    <ng-template #stepBody let-v>
      <span class="material-icons step-icon" [class]="v.tone" aria-hidden="true">{{ v.icon }}</span>
      <div class="step-text">
        <p class="line">
          @if (several() && v.step.action) {
            <code translate="no" class="action">{{ v.step.action }}</code>&ngsp;
          }
          <quader-value-text [text]="v.sentence" />
          @if (v.step.decides) {
            &ngsp;<span class="badge decides-badge" i18n="@@why.decides">Decides</span>
          }
        </p>
        @if (v.sources.length > 0) {
          <ul class="sources">
            @for (s of v.sources; track $index) {
              <li>
                @if (s.link) {
                  <a [routerLink]="s.link"><quader-value-text [text]="s.text" /></a>
                } @else {
                  <quader-value-text [text]="s.text" />
                }
              </li>
            }
          </ul>
        }
        @if (v.owners.length > 0) {
          <ul class="sources" data-testid="explanation-owners">
            @for (o of v.owners; track o) {
              <li>
                @if (linkOf(o); as l) {
                  <a [routerLink]="l" translate="no">{{ o }}</a>
                } @else {
                  <code translate="no">{{ o }}</code>
                }
              </li>
            }
          </ul>
        }
        @if (v.step.check === 'exposure' && (v.step.rule || v.step.exposure)) {
          <p class="line muted">
            @if (v.step.rule) {
              <ng-container i18n="@@why.rule">Rule</ng-container>&ngsp;<code translate="no">{{ v.step.rule }}</code>
            }
            @if (v.step.exposure) {
              &ngsp;<code translate="no">{{ v.step.exposure }}</code>
            }
          </p>
        }
      </div>
    </ng-template>
  `,
  styles: `
    :host {
      display: block;
      min-inline-size: 0;
    }
    .explanation {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      min-inline-size: 0;
    }
    p {
      margin: 0;
    }
    .decision {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1) var(--quader-space-2);
    }
    .decision.ok .material-icons {
      color: var(--quader-status-ok);
    }
    .decision.bad .material-icons {
      color: var(--quader-status-bad);
    }
    .reason,
    .status {
      color: var(--quader-text-muted);
    }
    .summary {
      overflow-wrap: anywhere;
    }
    .facts {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr);
      gap: var(--quader-space-1) var(--quader-space-4);
      margin: var(--quader-space-2) 0;
    }
    .facts dt {
      font-weight: 600;
    }
    .facts dd {
      margin: 0;
      overflow-wrap: anywhere;
    }
    .steps {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      margin: 0;
      padding-inline-start: var(--quader-space-5);
    }
    .steps li::marker {
      color: var(--quader-text-muted);
    }
    .row {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      min-inline-size: 0;
    }
    .steps li.decides .line {
      font-weight: 600;
    }
    .step-icon {
      flex: none;
      font-size: 1.25rem;
    }
    .step-icon.ok {
      color: var(--quader-status-ok);
    }
    .step-icon.bad {
      color: var(--quader-status-bad);
    }
    .step-icon.warn {
      color: var(--quader-status-warn);
    }
    .step-icon.neutral {
      color: var(--quader-text-muted);
    }
    .step-text {
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }
    .sources {
      margin: var(--quader-space-1) 0 0;
      padding-inline-start: var(--quader-space-4);
      font-weight: 400;
    }
    /* A long name breaks in running text, so the list's marker stays on its first line (an inline-block value put it on its last). */
    .sources code {
      display: inline;
      overflow-wrap: anywhere;
    }
    .action {
      font-weight: 600;
    }
    .decides-badge {
      font-weight: 400;
    }
    .copy {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-2);
    }
    .copy .material-icons {
      font-size: 1rem;
      margin-inline-end: var(--quader-space-1);
    }
    @media (max-width: 40rem) {
      .facts {
        grid-template-columns: minmax(0, 1fr);
      }
      .facts dd {
        margin-block-end: var(--quader-space-2);
      }
    }
  `,
})
export class Explanation {
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);

  readonly answer = input.required<PermissionExplanation>();
  /** The decision, its sentence and the deciding step; the whole trace behind **Every check**. */
  readonly compact = input(false);
  /** The reader asked about itself or its own token (Q-AUTHZ-401): the sentence says "you". */
  readonly self = input(false);

  protected readonly traceOpen = signal(false);
  protected readonly stepsLabel = $localize`:@@why.steps:The checks in the order they are evaluated`;
  protected readonly word = computed(() => decisionWord(this.answer()));
  protected readonly sentence = computed(() => summary(this.answer(), this.self()));
  protected readonly several = computed(() => this.answer().coordinate.actions.length > 1);

  private readonly rights: LinkRights = {
    policies: this.session.has('policies:read'),
    identities: this.session.has('identities:read'),
    roles: this.session.has('roles:read'),
    ci: this.session.has('ci:read'),
    projectPolicies: (p) => this.session.has('policies:read') || this.session.isOwnerOf(p),
    projectCi: (p) => this.session.has('ci:read') || this.session.isOwnerOf(p),
  };

  protected readonly views = computed<readonly StepView[]>(() => this.answer().steps.map((s) => this.view(s)));
  protected readonly deciding = computed(() => {
    const decides = new Set(decidingSteps(this.answer()));
    return this.views().filter((v) => decides.has(v.step));
  });

  private view(step: ExplanationStep): StepView {
    const x = this.answer();
    const owners = [...(step.ownership?.owners ?? []), ...(step.ownership?.reservation?.owners ?? [])].map((o) => o.owner);
    return {
      step,
      sentence: stepSentence(step, x),
      ...toneOf(step),
      sources: step.sources.map((s: ExplanationSource) => ({ text: sourceText(s), link: sourceLink(s, this.rights), via: s.via ?? null })),
      owners: [...new Set(owners)],
    };
  }

  protected linkOf(ref: string): readonly string[] | null {
    return principalLink(ref, this.rights);
  }

  protected scope(s: NonNullable<PermissionExplanation['subject']['scope']>): string {
    return scopeText(s);
  }

  protected readonly hiddenWhereAsked = hiddenWhereAsked;

  protected async copy(kind: 'text' | 'json'): Promise<void> {
    const value = kind === 'json' ? JSON.stringify(this.answer(), null, 2) : explanationText(this.answer());
    try {
      await navigator.clipboard.writeText(value);
      this.notifier.status($localize`:@@copy.done:Copied to the clipboard.`);
    } catch {
      this.notifier.alert($localize`:@@copy.failed:The clipboard is not available. Select the text and copy it.`);
    }
  }

  /** What the number beside **Every check** counts (R-UI-300). */
  protected checksCount(n: number): Count {
    return { value: n, tip: n === 1 ? $localize`:@@why.every-check.count-one:1\u00a0check led to this decision` : $localize`:@@why.every-check.count:${formatCount(n)}:count:\u00a0checks led to this decision` };
  }
}

/** The icon and its tone of a step: allowed, refused, a fact, a skipped check, a CI template. */
function toneOf(s: ExplanationStep): { icon: string; tone: StepView['tone'] } {
  switch (s.result) {
    case 'allow':
      return { icon: 'check', tone: 'ok' };
    case 'deny':
      return { icon: 'close', tone: 'bad' };
    case 'conditional':
      return { icon: 'help_outline', tone: 'warn' };
    case 'skip':
      return { icon: 'remove', tone: 'neutral' };
    default:
      return { icon: 'info', tone: 'neutral' };
  }
}
