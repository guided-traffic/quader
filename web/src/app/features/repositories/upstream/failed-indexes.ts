import { Component, computed, input, output } from '@angular/core';
import { RemoteDownloadFailure } from '../../../api/remote-downloads-api';
import { TechnicalDetails } from '../../../shared/technical-details';
import { formatTime } from '../../../shared/time-format';
import { ValueTextView } from '../../../shared/value-list';
import { failureSentence } from '../downloads/download-words';

/** A level a lookup left out because its last read failed (remote-curation.md Q-CUR-9860), as the lookup's answer or its row names it. */
export interface FailedIndex {
  readonly level: string;
  /** When a lookup reads the level again by itself; null where the answer that named the failure did not say it. */
  readonly retryAt: string | null;
  readonly failure: RemoteDownloadFailure | null;
}

/**
 * The level of a read as a sentence names it: its parts joined by a slash with spaces (`10 / BaseOS / x86_64 / os`); null for the
 * top of an RPM tree (`.`), which is the upstream itself.
 */
export function firstReadLevel(level: string): string | null {
  if (level === '.') return null;
  return level
    .split('/')
    .map((p) => decodeURIComponent(p))
    .join(' / ');
}

/** The levels the member `failedIndexes` of a `catalogue_not_indexed` names; none where the answer has no such member. */
export function failedIndexesOf(named: unknown): readonly FailedIndex[] {
  if (!Array.isArray(named)) return [];
  return (named as readonly Partial<FailedIndex>[]).flatMap((f) =>
    typeof f.level === 'string' ? [{ level: f.level, retryAt: f.retryAt ?? null, failure: f.failure ?? null }] : [],
  );
}

/**
 * The levels a lookup left out, above its answer (Q-UI-20610): each with why its read failed, when a lookup reads it again by itself,
 * and **Try again** for whoever may fill the repository. Beside a package found it says that a level may list more of it.
 */
@Component({
  selector: 'quader-failed-indexes',
  imports: [TechnicalDetails, ValueTextView],
  template: `
    <div class="banner-warning" role="status" data-testid="upstream-first-read-failed">
      <span class="material-icons inline warn" aria-hidden="true">warning</span>
      <ul>
        @for (l of lines(); track l.level) {
          <li>
            <p>
              {{ l.text }}
              @if (l.why; as why) {
                <quader-value-text [text]="why" />
              }
            </p>
            @if (mayRead() && l.held) {
              <p data-testid="upstream-first-read-held">{{ l.held }}</p>
            }
            <!-- The screen's sentence from the failure's code; the server's English under Technical details (R-UI-214). -->
            @if (l.failure; as f) {
              <quader-technical-details [text]="f.detail" [code]="f.code" />
            }
            @if (mayRead()) {
              <p>
                <button class="btn btn-default" type="button" data-testid="upstream-first-read-again" [disabled]="reading()" (click)="again.emit(l.level)">
                  <ng-container i18n="@@upstream.lookup.first-read.again">Try again</ng-container><span class="visually-hidden" translate="no">&ngsp;{{ l.name }}</span>
                </button>
              </p>
            }
          </li>
        }
      </ul>
    </div>
  `,
  styles: `
    .banner-warning ul {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-3);
      min-inline-size: 0;
      margin: 0;
      padding: 0;
      list-style: none;
    }
    li {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--quader-space-2);
    }
    p {
      overflow-wrap: anywhere;
    }
  `,
})
export class FailedIndexes {
  readonly indexes = input.required<readonly FailedIndex[]>();
  /** The viewer may start a read of the index (the server decides again). */
  readonly mayRead = input(false);
  /** A read runs: no other is started beside it. */
  readonly reading = input(false);
  /** **Try again** of a level. */
  readonly again = output<string>();

  protected readonly lines = computed(() =>
    this.indexes().map((f) => {
      const level = firstReadLevel(f.level);
      return {
        level: f.level,
        name: level ?? '',
        text:
          level === null
            ? $localize`:@@upstream.lookup.first-read.failed-top:Reading the upstream's package index failed, so this lookup leaves it out.`
            : $localize`:@@upstream.lookup.first-read.failed:Reading the package index of ${level}:level: failed, so this lookup leaves it out.`,
        failure: f.failure,
        why: f.failure && failureSentence(f.failure),
        held: f.retryAt === null ? null : heldText(f.retryAt),
      };
    }),
  );
}

/** When a lookup starts a read that failed again by itself (Q-CUR-301): the end of its hour, in the viewer's language. */
function heldText(retryAt: string): string {
  const at = formatTime(retryAt, { part: 'minutes' });
  return $localize`:@@upstream.lookup.first-read.held:A lookup starts this read again after ${at}:time:; Try again starts it now.`;
}
