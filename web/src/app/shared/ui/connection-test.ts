import { ChangeDetectionStrategy, Component, LOCALE_ID, computed, inject, input } from '@angular/core';
import { ConnectionTestExchange, ConnectionTestRun, ConnectionTestStage } from '../../api/connection-test';
import { Notifier } from '../../core/notifier';
import { valueText } from '../value-list';
import {
  CONNECTION_TEST_WORDS,
  connectionTestReport,
  durationText,
  exchangeStatus,
  headingText,
  stageFacts,
  stageReason,
  stageTitle,
  stateText,
} from './connection-test-words';
import { StageFact, StageRow, Stages } from './stages';

/**
 * A connection test in stages (api-and-ui.md R-UI-288), the one view of every test an administrator starts: a heading with the
 * number of stages and how the test stands, then one row per stage in the order the connection is made, each with its icon and its
 * state in words for a screen reader, its title, its time and what it learned; a failed or skipped stage says why in words, and a
 * failed one folds the server's sentence and its last request and answer under **Technical details**. While the test runs, the stages
 * decided so far stand above the spinner of the stage that runs (R-UI-217). **Copy report** copies every stage as text. What the
 * place projects into it (an action that answers the failure, such as Allow <host>) stands under the failed stage's reason. The list of
 * stages is `<quader-stages>`, which a failed download's row shows too (R-UI-299, Q-UI-2460).
 *
 *   <quader-connection-test [run]="run()" [running]="testing()" />
 */
@Component({
  selector: 'quader-connection-test',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Stages],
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
      <quader-stages [stages]="rows()" [running]="runningText()" testid="connection-test"><ng-content /></quader-stages>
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
    .heading .material-icons {
      margin-block: calc((var(--quader-line) - 24px) / 2);
    }
    .passed .heading .material-icons {
      color: var(--quader-status-ok);
    }
    .failed .heading .material-icons {
      color: var(--quader-status-bad);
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

  protected readonly words = CONNECTION_TEST_WORDS;
  protected readonly heading = computed(() => headingText(this.run()));
  protected readonly passed = computed(() => this.run().result?.passed === true);
  protected readonly failed = computed(() => this.run().result?.passed === false);
  /** The stages in the connection test's words (`<quader-stages>`, Q-UI-2460). */
  protected readonly rows = computed(() => this.run().stages.map((s) => this.row(s)));
  /** The stage that runs, under the spinner; null once the test has ended or while it does not run. */
  protected readonly runningText = computed(() => {
    const r = this.run();
    if (!this.running() || r.result !== null) return null;
    const next = r.planned[r.stages.length];
    return next === undefined
      ? $localize`:@@conntest.running:Testing the connection.`
      : $localize`:@@conntest.running-stage:Testing ${stageTitle(next)}:stage:.`;
  });

  private row(s: ConnectionTestStage): StageRow {
    const reason = stageReason(s);
    return {
      name: s.name,
      title: stageTitle(s.name),
      state: s.state,
      stateText: stateText(s.state),
      time: s.state === 'not_reached' ? null : durationText(s.durationMs, this.locale),
      reason: reason === null ? null : valueText(() => reason),
      facts: stageFacts(s, this.locale).map((f): StageFact => ({ label: f.label, text: f.text, kind: f.word ? 'word' : 'code', note: f.note, hashes: f.hashes, hashesLabel: this.words.keyDetails })),
      detail: s.detail ?? null,
      exchange: s.exchange ? exchangeFacts(s.exchange) : null,
    };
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

/** A failed stage's last request and answer, folded: the request, the status, the headers and the body as they came, a binary one named. */
function exchangeFacts(ex: ConnectionTestExchange): readonly StageFact[] {
  const w = CONNECTION_TEST_WORDS;
  const out: StageFact[] = [
    { label: w.request, text: `${ex.method} ${ex.url}`, kind: 'code' },
    { label: w.status, text: exchangeStatus(ex.status), kind: 'word' },
  ];
  if (ex.header.length > 0) {
    out.push({ label: w.headers, text: ex.header.map((h) => `${h.name}: ${h.value}`).join('\n'), kind: 'raw' });
  }
  if (ex.bodyBinary) out.push({ label: w.body, text: w.bodyBinary, kind: 'muted' });
  if (ex.body) out.push({ label: w.body, text: ex.body, kind: 'raw', note: ex.bodyCut ? w.bodyCut : null });
  return out;
}
