import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { IndexState, IndexStateApi } from '../../api/index-state-api';
import { FormatDescriptor } from '../../api/repositories-api';
import { ApiError } from '../../api/problem';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Loading } from '../../shared/ui/loading';
import { runtimeVerdict } from '../../shared/vulnerability/runtime-words';
import { endOfLifeColumn, unitName } from './repository-index-state';

/** The words of a remote repository's list of what it holds of its upstream's indexes (R-UI-291). */
export interface UpstreamWords {
  readonly intro: string;
  /** The heading of the first column. */
  readonly column: string;
  readonly caption: string;
  /** What a remote that has fetched no index yet says. */
  readonly empty: string;
  /** The hint of the closed section. */
  readonly hint: string;
}

/** The words of a format whose remotes name what they hold (Q-DEB-30090): Debian's suites; null for every other format, whose remotes the page does not ask. */
export function upstreamWords(format: string | undefined): UpstreamWords | null {
  if (format !== 'deb') return null;
  return {
    intro: $localize`:@@upstream-index.deb.intro:A suite whose release has reached its end of life gets no more security updates.`,
    column: $localize`:@@index-state.deb.col.unit:Suite`,
    caption: $localize`:@@upstream-index.deb.caption:Suites fetched from the upstream`,
    empty: $localize`:@@upstream-index.deb.empty:No suite has been fetched yet. A suite appears here after its first fetch.`,
    hint: $localize`:@@upstream-index.deb.hint:The suites fetched from the upstream, and the end of life of their releases.`,
  };
}

/**
 * What a remote repository holds of its upstream's indexes (R-UI-291, R-API-090, Q-DEB-30090): each suite of a Debian remote with the
 * release its codename names and the server's verdict on its end of life (Q-VULN-340), the date the upstream gave its release file and
 * when Quader stored it. The upstream builds and signs these indexes, so there is no state of a build. The list is read again by itself
 * (R-UI-213).
 */
@Component({
  selector: 'quader-repository-upstream-index',
  imports: [Loading, TimePipe, DataTable, ErrorNotice],
  template: `
    @if (words(); as w) {
      <section class="index" aria-labelledby="upstream-index-heading">
        <h2 id="upstream-index-heading" class="visually-hidden">{{ w.caption }}</h2>
        <p class="hint">{{ w.intro }}</p>
        @if (failure(); as f) {
          <quader-error-notice [error]="f" (retry)="load()" />
        } @else if (state(); as s) {
          <quader-data-table [caption]="w.caption" [columns]="columns()" [empty]="units().length === 0" [emptyText]="w.empty" data-testid="upstream-index-table">
            @for (unit of units(); track unit.unit) {
              <tr>
                <th scope="row" [attr.translate]="unit.unit === '' ? null : 'no'">{{ name(unit) }}</th>
                <td data-testid="upstream-index-release">
                  @if (unit.release; as r) {
                    <span translate="no">{{ r.name }}</span>:&ngsp;<span [class.ended]="r.state === 'end_of_life'">{{ verdict(r) }}</span>
                  } @else {
                    –
                  }
                </td>
                <td>
                  @if (unit.publishedAt; as at) {
                    <time [attr.datetime]="at">{{ at | time }}</time>
                  } @else {
                    –
                  }
                </td>
                <td>
                  <time [attr.datetime]="unit.storedAt">{{ unit.storedAt | time }}</time>
                </td>
              </tr>
            }
          </quader-data-table>
        } @else {
          <quader-loading i18n="@@upstream-index.loading">Loading the suites.</quader-loading>
        }
      </section>
    }
  `,
  styles: `
    .index {
      margin-block-end: var(--quader-space-6);
    }
    .index > .hint {
      margin-block-end: var(--quader-space-3);
    }
    .ended {
      color: var(--quader-status-warn);
    }
  `,
})
export class RepositoryUpstreamIndex {
  private readonly api = inject(IndexStateApi);

  /** The qualified name `<project>/<key>` of the repository. */
  readonly key = input.required<string>();
  readonly format = input<FormatDescriptor | null>(null);

  protected readonly state = signal<IndexState | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly units = computed(() => this.state()?.upstream ?? []);
  protected readonly words = computed(() => upstreamWords(this.format()?.name));
  protected readonly columns = computed((): readonly TableColumn[] => [
    { id: 'unit', label: this.words()?.column ?? '' },
    endOfLifeColumn(),
    {
      id: 'published-at',
      label: $localize`:@@index-state.col.published-at:Published`,
      help: $localize`:@@upstream-index.help.published:The date the upstream gave the suite's release file.`,
    },
    {
      id: 'stored-at',
      label: $localize`:@@upstream-index.col.stored:Stored`,
      help: $localize`:@@upstream-index.help.stored:When Quader stored this state of the suite.`,
    },
  ]);

  protected readonly name = unitName;
  protected readonly verdict = runtimeVerdict;

  private generation = 0;

  constructor() {
    effect(() => {
      this.key();
      untracked(() => void this.load());
    });
    live({ reload: () => (this.state() === null ? Promise.resolve() : this.read(this.generation)), every: () => LIVE_SLOW_MS });
  }

  /** Reads the list; a failure before stays until the answer, so its notice stays in place while it reads again (R-UI-216). */
  protected async load(): Promise<void> {
    const run = ++this.generation;
    try {
      await this.read(run);
    } catch (e) {
      if (run === this.generation) this.failure.set(asApiError(e));
    }
  }

  private async read(run: number): Promise<void> {
    const state = await this.api.state(this.key());
    if (run !== this.generation) return;
    this.state.set(state);
    this.failure.set(null);
  }
}
