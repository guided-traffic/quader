import {
  ChangeDetectionStrategy,
  Component,
  LOCALE_ID,
  computed,
  inject,
  input,
} from '@angular/core';
import { ConnectionTestRun, ConnectionTestStage } from '../../api/connection-test';
import { Notifier } from '../../core/notifier';
import { TechnicalDetails } from '../technical-details';
import {
  CONNECTION_TEST_WORDS,
  connectionTestReport,
  durationText,
  exchangeStatus,
  factLabel,
  factValue,
  headingText,
  reasonText,
  stageTitle,
  stateText,
} from './connection-test-words';
import { Loading } from './loading';

/** The icon of a stage's state, of the design system's set (R-UI-288): ✓ passed, ✗ failed, ○ not reached, – skipped. */
const ICONS: Readonly<Record<ConnectionTestStage['state'], string>> = {
  passed: 'check_circle',
  failed: 'cancel',
  not_reached: 'radio_button_unchecked',
  skipped: 'remove_circle_outline',
};

/**
 * A connection test in stages (api-and-ui.md R-UI-288), the one view of every test an administrator starts: a heading with the
 * number of stages and how the test stands, then one row per stage in the order the connection is made, each with its icon and its
 * state in words for a screen reader, its title, its time and what it learned; a failed or skipped stage says why in words, and a
 * failed one folds the server's sentence and its last request and answer under **Technical details**. While the test runs, the stages
 * decided so far stand above the spinner of the stage that runs (R-UI-217). **Copy report** copies every stage as text. What the
 * place projects into it (an action that answers the failure, such as Allow <host>) stands under the failed stage's reason.
 *
 *   <quader-connection-test [run]="run()" [running]="testing()" />
 */
@Component({
  selector: 'quader-connection-test',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Loading, TechnicalDetails],
  template: `
    <section
      class="conntest"
      data-testid="connection-test"
      [class.failed]="failed()"
      [class.passed]="passed()"
    >
      <p class="heading" role="status" data-testid="connection-test-heading">
        @if (run().result !== null) {
          <span class="material-icons" aria-hidden="true">{{
            passed() ? 'check_circle' : 'cancel'
          }}</span>
        }
        <strong>{{ heading() }}</strong>
      </p>
      <ol class="stages">
        @for (s of run().stages; track $index) {
          <li class="stage" [class]="'stage state-' + s.state" [attr.data-stage]="s.name">
            <span class="material-icons icon" aria-hidden="true">{{ icons[s.state] }}</span>
            <div class="body">
              <p class="line">
                <span class="title">{{ title(s.name) }}</span
                ><span class="visually-hidden">: {{ state(s.state) }}</span>
                @if (s.state !== 'not_reached') {
                  <span class="time">{{ duration(s.durationMs) }}</span>
                }
              </p>
              @if (reason(s.reason); as r) {
                <p class="reason" data-testid="connection-test-reason">{{ r }}</p>
              }
              @if (s.state === 'failed') {
                <!-- Projected nodes carry the caller's style scope, not this one's: the wrapper spans the body's columns for them. -->
                <div class="slot"><ng-content /></div>
              }
              @if (s.facts.length > 0) {
                <dl class="facts">
                  @for (f of s.facts; track $index) {
                    @let v = value(f.value);
                    <dt>{{ label(f.name) }}</dt>
                    @if (v.word) {
                      <dd>{{ v.text }}</dd>
                    } @else {
                      <dd>
                        <code translate="no">{{ v.text }}</code>
                      </dd>
                    }
                  }
                </dl>
              }
              @if (s.state === 'failed' && (s.detail || s.exchange)) {
                <quader-technical-details [text]="s.detail ?? null">
                  @if (s.exchange; as ex) {
                    <dl class="facts exchange" data-testid="connection-test-exchange">
                      <dt>{{ words.request }}</dt>
                      <dd>
                        <code translate="no">{{ ex.method }} {{ ex.url }}</code>
                      </dd>
                      <dt>{{ words.status }}</dt>
                      <dd>{{ status(ex.status) }}</dd>
                      @if (ex.header.length > 0) {
                        <dt>{{ words.headers }}</dt>
                        <dd>
                          <pre class="raw" translate="no">{{ head(ex.header) }}</pre>
                        </dd>
                      }
                      @if (ex.body) {
                        <dt>{{ words.body }}</dt>
                        <dd>
                          <pre class="raw" translate="no">{{ ex.body }}</pre>
                          @if (ex.bodyCut) {
                            <p class="note">{{ words.bodyCut }}</p>
                          }
                        </dd>
                      }
                    </dl>
                  }
                </quader-technical-details>
              }
            </div>
          </li>
        }
        @if (running() && run().result === null) {
          <li class="stage running">
            <quader-loading [status]="false">{{ runningText() }}</quader-loading>
          </li>
        }
      </ol>
      @if (run().result !== null) {
        <div class="actions">
          <button
            class="btn btn-default"
            type="button"
            data-testid="connection-test-copy"
            (click)="copyReport()"
          >
            <span class="material-icons" aria-hidden="true">content_copy</span>
            {{ words.copy }}
          </button>
        </div>
      }
    </section>
  `,
  styles: `
    :host {
      display: block;
    }
    .heading {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr);
      align-items: start;
      column-gap: var(--quader-space-2);
      margin: 0 0 var(--quader-space-2);
    }
    /* The icon stands on the middle of the sentence's first line (R-UI-175). */
    .heading .material-icons,
    .stage .icon {
      margin-block: calc((var(--quader-line) - 24px) / 2);
    }
    .passed .heading .material-icons {
      color: var(--quader-status-ok);
    }
    .failed .heading .material-icons {
      color: var(--quader-status-bad);
    }
    /*
     * The stages' facts share one term column, as wide as the widest term of all of them (the rule of .fact-groups for stacked lists
     * of facts, the render check facts-lines): the list is one grid of the icon, the term and the value, each stage and its body a
     * subgrid of it, each stage's facts a subgrid of the body. Below 36 rem of content the term stands above its value.
     */
    .stages {
      display: grid;
      grid-template-columns: auto max-content minmax(0, 1fr);
      list-style: none;
      margin: 0;
      padding: 0;
    }
    .stage {
      display: grid;
      grid-column: 1 / -1;
      grid-template-columns: subgrid;
      align-items: start;
      column-gap: var(--quader-space-2);
      padding-block: var(--quader-space-1);
      border-block-start: 1px solid var(--quader-border);
    }
    .stage.running {
      display: block;
    }
    .body {
      display: grid;
      grid-column: 2 / -1;
      grid-template-columns: subgrid;
      column-gap: var(--quader-space-4);
    }
    .body > * {
      grid-column: 1 / -1;
    }
    .body > dl.facts {
      grid-template-columns: subgrid;
    }
    @container content (max-width: 36rem) {
      .stages {
        grid-template-columns: auto minmax(0, 1fr);
      }
    }
    .state-passed .icon {
      color: var(--quader-status-ok);
    }
    .state-failed .icon {
      color: var(--quader-status-bad);
    }
    .state-skipped .icon,
    .state-not_reached .icon,
    .state-not_reached .title {
      color: var(--quader-text-muted);
    }
    .line {
      display: flex;
      gap: var(--quader-space-2);
      align-items: baseline;
      margin: 0;
    }
    .title {
      font-weight: 600;
    }
    .time {
      margin-inline-start: auto;
      color: var(--quader-text-muted);
      font-variant-numeric: tabular-nums;
      white-space: nowrap;
    }
    .reason {
      margin: 0;
    }
    .state-skipped .reason {
      color: var(--quader-text-muted);
    }
    .facts {
      margin: var(--quader-space-1) 0 0;
    }
    /* An address, a certificate's names and a server's sentence break inside themselves: they never push the page sideways (R-UI-173). */
    code,
    dd {
      overflow-wrap: anywhere;
    }
    .raw {
      margin: 0;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
      font-size: 0.8125rem;
    }
    .note {
      margin: 0;
      color: var(--quader-text-muted);
    }
    .actions {
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class ConnectionTest {
  /** The test as it stands: its planned stages, the stages decided so far, the result once it has ended. */
  readonly run = input.required<ConnectionTestRun>();
  /** The test runs: the spinner of the next stage stands under the decided ones. */
  readonly running = input(false);
  /** When the result came, for the report. */
  readonly at = input<Date>(new Date());

  private readonly locale = inject(LOCALE_ID);
  private readonly notifier = inject(Notifier);

  protected readonly icons = ICONS;
  protected readonly words = CONNECTION_TEST_WORDS;
  protected readonly heading = computed(() => headingText(this.run()));
  protected readonly passed = computed(() => this.run().result?.passed === true);
  protected readonly failed = computed(() => this.run().result?.passed === false);
  protected readonly runningText = computed(() => {
    const r = this.run();
    const next = r.planned[r.stages.length];
    return next === undefined
      ? $localize`:@@conntest.running:Testing the connection.`
      : $localize`:@@conntest.running-stage:Testing ${stageTitle(next)}:stage:.`;
  });

  protected title(name: string): string {
    return stageTitle(name);
  }

  protected state(state: ConnectionTestStage['state']): string {
    return stateText(state);
  }

  protected reason(reason: string | null): string | null {
    return reasonText(reason);
  }

  protected label(name: string): string {
    return factLabel(name);
  }

  protected value(value: string): { readonly text: string; readonly word: boolean } {
    return factValue(value);
  }

  protected duration(ms: number): string {
    return durationText(ms, this.locale);
  }

  protected head(header: readonly { readonly name: string; readonly value: string }[]): string {
    return header.map((h) => `${h.name}: ${h.value}`).join('\n');
  }

  protected status(status: number | null): string {
    return exchangeStatus(status);
  }

  protected async copyReport(): Promise<void> {
    try {
      await navigator.clipboard.writeText(connectionTestReport(this.run(), this.at(), this.locale));
      this.notifier.status($localize`:@@copy.done:Copied to the clipboard.`);
    } catch {
      this.notifier.alert(
        $localize`:@@copy.failed:The clipboard is not available. Select the text and copy it.`,
      );
    }
  }
}
