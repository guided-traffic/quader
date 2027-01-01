import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { FAILURE_WORDS } from '../failure-report';
import { TechnicalDetails } from '../technical-details';
import { ValueText, ValueTextView } from '../value-list';
import { Figure, FigureText } from './figure';
import { HashDetails, HashFact } from './hash-details';
import { Loading } from './loading';

/** A stage's state: ✓ passed, ✗ failed, ○ not reached, – skipped (R-UI-288). */
export type StageState = 'passed' | 'failed' | 'skipped' | 'not_reached';

/**
 * A fact of a stage or of its exchange, in the words of the place that shows it: `word` is a word of the reader's language, `code` a
 * value that is data (an address, a name), `raw` a block of data as it came (headers, a body), `muted` a sentence that stands where a
 * value is withheld. `note` is a muted line under the value ("The answer goes on beyond its first KiB."). `hashes` of a stage's fact
 * (a key's ID) open from the button `hashesLabel` names at the value's end (R-UI-283).
 */
export interface StageFact {
  readonly label: string;
  readonly text: string;
  readonly kind: 'word' | 'code' | 'raw' | 'muted';
  readonly note?: string | null;
  readonly hashes?: readonly HashFact[];
  readonly hashesLabel?: string;
}

/**
 * One stage as `<quader-stages>` shows it: `name` is its code (`data-stage`), `title` and `stateText` its words, `time` how long it
 * took (null: none shown), `reason` why it failed or was skipped, in words, `facts` what it learned; a failed stage folds the server's
 * own sentence (`detail`) and its last request and answer (`exchange`) under **Technical details**.
 */
export interface StageRow {
  readonly name: string;
  readonly title: string;
  readonly state: StageState;
  readonly stateText: string;
  readonly time: string | null;
  readonly reason: ValueText | null;
  readonly facts: readonly StageFact[];
  readonly detail: string | null;
  readonly exchange: readonly StageFact[] | null;
}

/** The icon of a stage's state, of the design system's set (R-UI-288). */
const ICONS: Readonly<Record<StageState, string>> = {
  passed: 'check_circle',
  failed: 'cancel',
  not_reached: 'radio_button_unchecked',
  skipped: 'remove_circle_outline',
};

/**
 * A list of stages in order (api-and-ui.md R-UI-288, R-UI-299, Q-UI-2460), the one display of a connection test and of a failed
 * download from a remote: one row per stage with its icon and its state in words for a screen reader, its title, its time and what it
 * learned; a failed or skipped stage says why in words, and a failed one folds the server's sentence and its last request and answer
 * under **Technical details**. While something runs, `running` names the stage that runs, under the spinner (R-UI-217). Each place
 * gives the stages in its own words; what it projects into the list (an action that answers the failure) stands under the failed
 * stage's reason. `testid` prefixes the test IDs of the reason and the exchange.
 *
 *   <quader-stages [stages]="rows()" [running]="null" testid="connection-test" />
 */
@Component({
  selector: 'quader-stages',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [FigureText, HashDetails, Loading, NgTemplateOutlet, TechnicalDetails, ValueTextView],
  template: `
    <ol class="stages">
      @for (s of stages(); track $index) {
        <li class="stage" [class]="'stage state-' + s.state" [attr.data-stage]="s.name">
          <span class="material-icons icon" aria-hidden="true">{{ icons[s.state] }}</span>
          <div class="body">
            <p class="line">
              <span class="title">{{ s.title }}</span
              ><span class="visually-hidden">: {{ s.stateText }}</span>
              @if (s.time !== null) {
                <quader-figure class="time" [figure]="took(s.time)" />
              }
            </p>
            @if (s.reason; as r) {
              <p class="reason" [attr.data-testid]="testid() + '-reason'"><quader-value-text [text]="r" /></p>
            }
            @if (s.state === 'failed') {
              <!-- Projected nodes carry the caller's style scope, not this one's: the wrapper spans the body's columns for them. -->
              <div class="slot"><ng-content /></div>
            }
            @if (s.facts.length > 0) {
              <dl class="facts">
                @for (f of s.facts; track $index) {
                  <dt>{{ f.label }}</dt>
                  @if (f.kind === 'word') {
                    <dd>{{ f.text }}<ng-container [ngTemplateOutlet]="hashes" [ngTemplateOutletContext]="{ $implicit: f }" />@if (f.note) {
                      <p class="note">{{ f.note }}</p>
                    }</dd>
                  } @else {
                    <dd>
                      <code translate="no">{{ f.text }}</code><ng-container [ngTemplateOutlet]="hashes" [ngTemplateOutletContext]="{ $implicit: f }" />
                    </dd>
                  }
                }
              </dl>
            }
            @if (s.state === 'failed' && (s.detail || s.exchange)) {
              <quader-technical-details>
                <dl class="facts exchange" [attr.data-testid]="s.exchange ? testid() + '-exchange' : null">
                  @for (f of s.exchange ?? []; track $index) {
                    <dt>{{ f.label }}</dt>
                    @switch (f.kind) {
                      @case ('word') {
                        <dd>{{ f.text }}</dd>
                      }
                      @case ('code') {
                        <dd>
                          <code translate="no">{{ f.text }}</code>
                          @if (f.note) {
                            <p class="note">{{ f.note }}</p>
                          }
                        </dd>
                      }
                      @case ('raw') {
                        <dd>
                          <pre class="raw" translate="no">{{ f.text }}</pre>
                          @if (f.note) {
                            <p class="note">{{ f.note }}</p>
                          }
                        </dd>
                      }
                      @default {
                        <dd class="note">{{ f.text }}</dd>
                      }
                    }
                  }
                  @if (s.detail) {
                    <!-- The server's English sentence under a name of its own, never as if it were the answer above it (R-UI-214). -->
                    <dt>{{ serverMessage }}</dt>
                    <dd lang="en" translate="no" data-testid="technical-details">{{ s.detail }}</dd>
                  }
                </dl>
              </quader-technical-details>
            }
          </div>
        </li>
      }
      @if (running(); as r) {
        <li class="stage running">
          <quader-loading [status]="false">{{ r }}</quader-loading>
        </li>
      }
    </ol>
    <ng-template #hashes let-f>
      @if (f.hashes?.length) {
        <quader-hash-details class="of-fact" [hashes]="f.hashes" [label]="f.hashesLabel" />
      }
    </ng-template>
  `,
  styles: `
    /* The stages' own width decides the stacked form, so a dialog's narrow list stacks too (R-UI-173). */
    :host {
      display: block;
      container: stages / inline-size;
    }
    /* The icon stands on the middle of the title's first line (R-UI-175). */
    .stage .icon {
      margin-block: calc((var(--quader-line) - 24px) / 2);
    }
    /*
     * The stages' facts share one term column, as wide as the widest term of all of them (the rule of .fact-groups for stacked lists
     * of facts, the render check facts-lines): the list is one grid of the icon, the term and the value, each stage and its body a
     * subgrid of it, each stage's facts a subgrid of the body. Below 36 rem of the list's width the term stands above its value.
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
    @container stages (max-width: 36rem) {
      .stages {
        grid-template-columns: auto minmax(0, 1fr);
      }
      /* The folded exchange as the global facts stack (facts-stacked of _catalog-screens.scss): the upstream's answer gets the line. */
      dl.exchange {
        grid-template-columns: minmax(0, 1fr);
        row-gap: 0;
      }
      dl.exchange dd + dt {
        margin-block-start: var(--quader-space-2);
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
      --quader-figure-gap: auto;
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
    /* An address, a certificate's names, a key's user ID in a reason and a server's sentence break inside themselves: they never push the page sideways (R-UI-173). */
    code,
    dd,
    .reason {
      overflow-wrap: anywhere;
    }
    .raw {
      margin: 0;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
      font-size: 0.8125rem;
    }
    .of-fact {
      margin-inline-start: var(--quader-space-1);
    }
    .note {
      margin: 0;
      color: var(--quader-text-muted);
    }
  `,
})
export class Stages {
  protected readonly serverMessage = FAILURE_WORDS.serverMessage;
  /** The stages in order, in the place's words. */
  readonly stages = input.required<readonly StageRow[]>();
  /** What runs now, under the spinner below the stages decided so far; null while nothing runs. */
  readonly running = input<string | null>(null);
  /** The prefix of the test IDs of a stage's reason and its exchange. */
  readonly testid = input('stages');

  protected readonly icons = ICONS;
  /** A stage's time with the sentence that says so (R-UI-300). */
  protected took(time: string): Figure {
    return { text: time, tip: $localize`:@@stages.time.tip:This stage took ${time}:time:` };
  }
}
