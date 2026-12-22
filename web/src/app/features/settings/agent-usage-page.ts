import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { AgentSettingsApi, AgentUsageList, AgentUsagePeriod, AgentUsageQuery, AgentUsageRow, AgentUsageSort } from '../../api/agent-settings-api';
import { ApiError } from '../../api/problem';
import { knownSort } from '../../api/query';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { TextField } from '../../shared/access/fields';
import { formatCount } from '../../shared/format-count';
import { asApiError } from '../../shared/paged-resource';
import { DataTable, TableColumn, TableSort } from '../../shared/ui/data-table';
import { PageHeader } from '../../shared/ui/page-header';
import { TimeAgo } from '../../shared/ui/time-ago';

/** The choices of the period: the named ones of the API, and a range of days. */
type PeriodChoice = AgentUsagePeriod | 'range';

const PERIODS: readonly PeriodChoice[] = ['today', '7d', '30d', '90d', 'range'];

/** The sorts of the columns' headers, both directions of each. */
const SORTS: readonly AgentUsageSort[] = [
  'name', '-name', 'turns', '-turns', 'promptTokens', '-promptTokens', 'completionTokens', '-completionTokens', 'toolCalls', '-toolCalls', 'lastUsedAt', '-lastUsedAt',
];

/** A UTC day, YYYY-MM-DD. */
function utcDay(t: Date): string {
  return t.toISOString().slice(0, 10);
}

/**
 * **Settings › Assistant › Usage** (agent.md R-AGENT-009, Q-UI-2224): what each user used of the assistant in a period, today, the
 * last 7, 30 or 90 days or a range of UTC days; per user the questions, the tokens the model read (in) and wrote (out), the tool calls
 * and the last use, sortable by each figure, the visitors who are not signed in as one row; the period's sums above the table. The page
 * grows with its rows and loads more on request (R-UI-215); every load shows the spinner (R-UI-217); it reads again by itself while it
 * is seen (R-UI-213). For a holder of `usage:read`.
 */
@Component({
  selector: 'quader-agent-usage-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DataTable, PageHeader, TextField, TimeAgo],
  template: `
    <quader-page-header [heading]="heading" [description]="description">
      <div actions class="period segmented" role="group" i18n-aria-label="@@agent.usage.period" aria-label="Period">
        @for (p of periods; track p) {
          <button class="btn btn-default" type="button" [attr.aria-pressed]="period() === p" [attr.data-period]="p" (click)="choose(p)">
            {{ periodText(p) }}
          </button>
        }
      </div>
    </quader-page-header>
    @if (period() === 'range') {
      <form data-agent-form="none" class="range" (submit)="applyRange($event)" novalidate>
        <quader-text-field [label]="fromLabel" type="date" width="number" name="from" [(value)]="from" [error]="rangeError()" />
        <quader-text-field [label]="toLabel" type="date" width="number" name="to" [(value)]="to" />
        <button class="btn btn-default" type="submit" i18n="@@agent.usage.range.show">Show</button>
      </form>
    }
    @if (list(); as l) {
      <dl class="sums" data-testid="agent-usage-sums">
        <div>
          <dt i18n="@@agent.usage.sum.turns">Questions</dt>
          <dd>{{ count(l.sums.turns) }}</dd>
        </div>
        <div>
          <dt i18n="@@agent.usage.sum.in">Tokens in</dt>
          <dd>{{ count(l.sums.promptTokens) }}</dd>
        </div>
        <div>
          <dt i18n="@@agent.usage.sum.out">Tokens out</dt>
          <dd>{{ count(l.sums.completionTokens) }}</dd>
        </div>
        <div>
          <dt i18n="@@agent.usage.sum.tools">Tool calls</dt>
          <dd>{{ count(l.sums.toolCalls) }}</dd>
        </div>
      </dl>
    }
    <quader-data-table
      class="agent-usage"
      [caption]="caption"
      [columns]="columns"
      [sort]="sort()"
      (sortChange)="sortBy($event)"
      [loaded]="list() !== null || failure() !== null"
      [loading]="loading()"
      [loadingText]="loadingText"
      [error]="failure()"
      (retry)="reload()"
      [empty]="rows().length === 0"
      [emptyText]="emptyText"
      [hasMore]="cursor() !== null"
      (more)="more()"
    >
      @for (r of rows(); track r.ref ?? 'anonymous') {
        <tr>
          <th scope="row" class="wrap-name">
            @if (r.kind === 'anonymous') {
              <span class="muted" i18n="@@agent.usage.anonymous">Visitors who are not signed in</span>
            } @else {
              <span class="who">{{ r.displayName || r.name }}</span>
              @if (r.displayName) {
                <span class="login muted" translate="no">{{ r.name }}</span>
              }
            }
          </th>
          <td class="num">{{ count(r.turns) }}</td>
          <td class="num">{{ count(r.promptTokens) }}</td>
          <td class="num">{{ count(r.completionTokens) }}</td>
          <td class="num narrow-drop">{{ count(r.toolCalls) }}</td>
          <td><quader-time-ago [at]="r.lastUsedAt" absolute="title" /></td>
        </tr>
      }
    </quader-data-table>
  `,
  styles: `
    .range {
      display: flex;
      flex-wrap: wrap;
      align-items: flex-end;
      gap: var(--quader-space-3);
      margin-block-end: var(--quader-space-3);
    }
    .range .btn {
      margin-block-end: var(--quader-space-3);
    }
    .sums {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2) var(--quader-space-6);
      margin: 0 0 var(--quader-space-4);
    }
    .sums dt {
      color: var(--quader-text-muted);
      font-size: 0.875rem;
    }
    .sums dd {
      margin: 0;
      font-size: 1.25rem;
      font-weight: 600;
      font-variant-numeric: tabular-nums;
    }
    .who,
    .login {
      display: block;
    }
    .login {
      font-size: 0.875rem;
      font-weight: 400;
    }
  `,
})
export class AgentUsagePage {
  private readonly api = inject(AgentSettingsApi);

  protected readonly heading = $localize`:@@agent.usage.heading:Assistant usage`;
  protected readonly description = $localize`:@@agent.usage.description:What each user asked the assistant and how many tokens the model read and wrote for them, counted in UTC days.`;
  protected readonly caption = $localize`:@@agent.usage.caption:Assistant usage per user`;
  protected readonly loadingText = $localize`:@@agent.usage.loading:Loading the assistant's usage.`;
  protected readonly emptyText = $localize`:@@agent.usage.empty:Nobody used the assistant in this period.`;
  protected readonly fromLabel = $localize`:@@agent.usage.from:From`;
  protected readonly toLabel = $localize`:@@agent.usage.to:To`;
  protected readonly periods = PERIODS;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@agent.usage.col.user:User`, sortable: true, prefer: true },
    { id: 'turns', label: $localize`:@@agent.usage.col.turns:Questions`, sortable: true, numeric: true },
    {
      id: 'promptTokens',
      label: $localize`:@@agent.usage.col.in:Tokens in`,
      sortable: true,
      numeric: true,
      help: $localize`:@@agent.usage.col.in-help:What the model read: the question, the conversation before it and what the tools returned.`,
    },
    {
      id: 'completionTokens',
      label: $localize`:@@agent.usage.col.out:Tokens out`,
      sortable: true,
      numeric: true,
      help: $localize`:@@agent.usage.col.out-help:What the model wrote: the answers and its calls of the tools.`,
    },
    { id: 'toolCalls', label: $localize`:@@agent.usage.col.tools:Tool calls`, sortable: true, numeric: true, narrow: true },
    { id: 'lastUsedAt', label: $localize`:@@agent.usage.col.last:Last used`, sortable: true },
  ];

  protected readonly period = signal<PeriodChoice>('7d');
  protected readonly from = signal(utcDay(new Date(Date.now() - 29 * 86_400_000)));
  protected readonly to = signal(utcDay(new Date()));
  /** The range the table shows, once Show was pressed. */
  private readonly range = signal<{ from: string; to: string } | null>(null);
  /** Show was pressed: from then on the range says, as its days change, when it is not two days in order. */
  private readonly rangeTried = signal(false);
  protected readonly rangeError = computed(() => {
    if (!this.rangeTried()) return null;
    const from = this.from().trim();
    const to = this.to().trim();
    return !/^\d{4}-\d{2}-\d{2}$/.test(from) || !/^\d{4}-\d{2}-\d{2}$/.test(to) || to < from
      ? $localize`:@@agent.usage.range.problem:Choose two days, the second not before the first.`
      : null;
  });
  protected readonly sort = signal<TableSort>({ column: 'promptTokens', direction: 'desc' });

  protected readonly list = signal<AgentUsageList | null>(null);
  protected readonly rows = signal<readonly AgentUsageRow[]>([]);
  protected readonly cursor = signal<string | null>(null);
  protected readonly loading = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  /** The question in force: a newer one makes an answer of an older one void. */
  private asked = 0;

  private readonly query = computed<AgentUsageQuery | null>(() => {
    const s = this.sort();
    const sort = knownSort((s.direction === 'desc' ? '-' : '') + s.column, SORTS);
    const p = this.period();
    if (p !== 'range') return { period: p, sort };
    const r = this.range();
    return r ? { from: r.from, to: r.to, sort } : null;
  });

  constructor() {
    void this.reload();
    live({ reload: () => this.reload(true), every: () => LIVE_SLOW_MS });
  }

  protected count(n: number): string {
    return formatCount(n);
  }

  protected periodText(p: PeriodChoice): string {
    switch (p) {
      case 'today':
        return $localize`:@@agent.usage.period.today:Today`;
      case '7d':
        return $localize`:@@agent.usage.period.7d:7\u00a0days`;
      case '30d':
        return $localize`:@@agent.usage.period.30d:30\u00a0days`;
      case '90d':
        return $localize`:@@agent.usage.period.90d:90\u00a0days`;
      case 'range':
        return $localize`:@@agent.usage.period.range:From – to`;
    }
  }

  protected choose(p: PeriodChoice): void {
    if (this.period() === p) return;
    this.period.set(p);
    if (p !== 'range' || this.range() !== null) void this.reload();
  }

  protected applyRange(event: Event): void {
    event.preventDefault();
    const from = this.from().trim();
    const to = this.to().trim();
    this.rangeTried.set(true);
    if (this.rangeError()) return;
    this.range.set({ from, to });
    void this.reload();
  }

  protected sortBy(s: TableSort): void {
    this.sort.set(s);
    void this.reload();
  }

  /** Reads the first page of the question in force; `quiet` keeps the rows in place while it reads (the live refresh). */
  protected async reload(quiet = false): Promise<void> {
    const q = this.query();
    if (q === null) return;
    // A live read would drop the pages loaded after the first; the reader asked for them and reads them as they are.
    if (quiet && (this.loading() || this.rows().length > (this.list()?.items.length ?? 0))) return;
    const asked = ++this.asked;
    if (!quiet) {
      this.loading.set(true);
      this.list.set(null);
      this.rows.set([]);
    }
    try {
      const l = await this.api.usage(q);
      if (asked !== this.asked) return;
      this.list.set(l);
      this.rows.set(l.items);
      this.cursor.set(l.nextCursor);
      this.failure.set(null);
    } catch (e) {
      if (asked === this.asked) this.failure.set(asApiError(e));
    } finally {
      if (asked === this.asked) this.loading.set(false);
    }
  }

  protected async more(): Promise<void> {
    const q = this.query();
    const c = this.cursor();
    if (q === null || c === null || this.loading()) return;
    const asked = this.asked;
    this.loading.set(true);
    try {
      const l = await this.api.usage({ ...q, cursor: c });
      if (asked !== this.asked) return;
      this.rows.update((r) => [...r, ...l.items]);
      this.cursor.set(l.nextCursor);
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.loading.set(false);
    }
  }
}
