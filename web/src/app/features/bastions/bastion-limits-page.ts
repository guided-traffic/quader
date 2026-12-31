import { ChangeDetectionStrategy, Component, Injectable, LOCALE_ID, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { BastionView, BastionsApi } from '../../api/bastions-api';
import { LimitPlace } from '../../api/limits-api';
import { ApiError } from '../../api/problem';
import { LIVE_IDLE_MS, live } from '../../core/live-refresh';
import { SessionStore } from '../../core/session-store';
import { asApiError } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { PageHeader } from '../../shared/ui/page-header';
import { TabStrip } from '../../shared/ui/tab-strip';
import { TimeAgo } from '../../shared/ui/time-ago';
import { formatCount } from '../limits/figures';
import { LimitRules } from '../limits/limit-rules';
import { bastionState, belowMinimumLines, blockedText, overNumberLine, stateLines, unnamedBlocks } from './bastion-shared-state';
import { BastionStateLines } from './bastion-state-lines';
import { ReportedBlock, blockReasonText, judgedAt, reportedBlocks } from './bastion-state';

/**
 * The registration the tabs of a Bastion's limits page read (R-UI-241): its name from the address, and the registration with the state
 * its replicas reported, read by the frame and again every minute while the page is seen (R-UI-213).
 */
@Injectable()
export class BastionPageState {
  readonly name = signal('');
  readonly bastion = signal<BastionView | null>(null);
  readonly failure = signal<ApiError | null>(null);
  /** Set by the frame: reads the registration again. */
  reload: () => Promise<void> = async () => undefined;
}

/**
 * **Download limits of <name>** (R-UI-241), `/admin/bastions/{name}/limits` for the holders of `limits:read`: the header and the tabs
 * **Rules** and **Blocks**, whose pages are the outlet. Reached from the card's **Rules of
 * this Bastion** and from its line of callers limited and addresses blocked (R-UI-240).
 */
@Component({
  selector: 'quader-bastion-limits-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [PageHeader, RouterLink, RouterLinkActive, RouterOutlet, TabStrip],
  providers: [BastionPageState],
  template: `
    <quader-page-header [heading]="heading()" [description]="description" />
    <nav quaderTabStrip class="tab-nav" i18n-aria-label="@@bastion.limits-page.nav" aria-label="Download limits of this Bastion">
      <a class="tab-link" [routerLink]="base()" routerLinkActive [routerLinkActiveOptions]="{ exact: true }" ariaCurrentWhenActive="page" i18n="@@limits.tab.rules">Rules</a>
      <a class="tab-link" [routerLink]="[base(), 'blocks']" routerLinkActive ariaCurrentWhenActive="page" i18n="@@limits.tab.blocks">Blocks</a>
    </nav>
    <router-outlet />
  `,
})
export class BastionLimitsPage {
  private readonly api = inject(BastionsApi);
  private readonly session = inject(SessionStore);
  protected readonly state = inject(BastionPageState);

  /** The registration's name from the address. */
  readonly name = input.required<string>();

  protected readonly heading = computed(() => $localize`:@@bastion.limits-page.heading:Download limits of ${this.name()}:name:`);
  protected readonly description = $localize`:@@bastion.limits-page.description:What each caller may download through this Bastion, and how fast.`;
  protected readonly base = computed(() => `/admin/bastions/${encodeURIComponent(this.name())}/limits`);

  constructor() {
    effect(() => {
      const name = this.name();
      untracked(() => {
        this.state.name.set(name);
        this.state.bastion.set(null);
        void this.load();
      });
    });
    this.state.reload = () => this.load();
    // The blocks and the state come from the replicas' reports, which change without the viewer (R-UI-213).
    live({ reload: () => this.load(), every: () => (this.reads() ? LIVE_IDLE_MS : null) });
  }

  /** Whether the viewer reads the registration: its limits and its state with `limits:read`, every member with `endpoints:read` (R-BAS-093). */
  private readonly reads = (): boolean => this.session.has('limits:read') || this.session.has('endpoints:read');

  /** Reads the registration; a viewer with neither permission cannot, and the tab **Blocks** says why with the answer. */
  private async load(): Promise<void> {
    try {
      const { value } = await this.api.get(this.state.name());
      this.state.failure.set(null);
      this.state.bastion.set(value);
    } catch (e) {
      this.state.failure.set(asApiError(e));
    }
  }
}

/**
 * The tab **Rules** of a Bastion's limits page (R-UI-241): the rule table of R-UI-179 for the Bastion's place, with **Add rule** for a
 * holder of `limits:write`. Which budget counts what (this Bastion's, the installation's) is the manual's, not a paragraph over the
 * table (Q-UI-1661). The five kind rules of the preset come first, marked **From the
 * preset** (`limit-rules.ts`); the dialog is the instance's, with **Every administrator** among the kinds (R-LIM-043).
 */
@Component({
  selector: 'quader-bastion-rules-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [LimitRules],
  template: `
    @if (canWrite()) {
      <div class="tab-head">
        <button class="btn btn-confirm" type="button" (click)="rules()?.add()" i18n="@@limits.rules.add">Add rule</button>
      </div>
    }
    <quader-limit-rules [place]="place()" [canWrite]="canWrite()" />
  `,
  styles: `
    /* Add rule at the table's end as on the instance's tab Rules. */
    .tab-head {
      display: flex;
      justify-content: flex-end;
      margin-block-end: var(--quader-space-3);
    }
  `,
})
export class BastionRulesTab {
  private readonly session = inject(SessionStore);
  private readonly state = inject(BastionPageState);

  protected readonly rules = viewChild(LimitRules);
  protected readonly canWrite = computed(() => this.session.has('limits:write'));
  protected readonly place = computed<LimitPlace>(() => ({ kind: 'bastion', bastion: this.state.name() }));
}

/**
 * The tab **Blocks** of a Bastion's limits page (R-UI-241): the active blocks the replicas reported (at most 100 each, R-LIM-045), with
 * the address, its end, the reason and the replica; read-only, since a Bastion's blocks are its own and end there. Above them stands how
 * many addresses are blocked and whose the state is, as the card's row **Now** says it (Q-UI-85430), and which deployment runs fewer
 * replicas than it should: a holder of `limits:read` alone has no card. Under them stands how many blocks hold that no replica names.
 */
@Component({
  selector: 'quader-bastion-blocks-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [BastionStateLines, DataTable, TimeAgo],
  template: `
    @if (blocked(); as text) {
      <div class="state" data-testid="bastion-blocks-state">
        <p class="figure">{{ text }}</p>
        <quader-bastion-state-lines [lines]="lines()" />
      </div>
    }
    <quader-data-table
      [caption]="caption()"
      [columns]="columns"
      [loaded]="state.bastion() !== null"
      [loading]="state.bastion() === null && !state.failure()"
      loadingText="Loading the blocks."
      i18n-loadingText="@@limits.blocks.loading"
      [error]="state.bastion() === null ? state.failure() : null"
      (retry)="state.reload()"
      [empty]="blocks().length === 0"
      [emptyText]="emptyText"
    >
      @for (b of blocks(); track b.replica + b.address) {
        <tr>
          <th scope="row" class="wrap-name" translate="no">{{ b.address }}</th>
          <td><quader-time-ago [at]="b.until" absolute="title" [now]="now()" /></td>
          <td>{{ reasonText(b.reason) }}</td>
          <td class="wrap-name replica" translate="no">{{ b.replica }}</td>
        </tr>
      }
    </quader-data-table>
    @if (more(); as text) {
      <p class="hint more" data-testid="bastion-blocks-more">{{ text }}</p>
    }
  `,
  styles: `
    .state {
      margin-block-end: var(--quader-space-3);
    }
    .state > .figure {
      margin: 0;
      font-weight: 600;
    }
    .more {
      margin-block: var(--quader-space-3) 0;
    }
    td.replica {
      overflow-wrap: anywhere;
    }
  `,
})
export class BastionBlocksTab {
  protected readonly state = inject(BastionPageState);

  protected readonly caption = computed(() => $localize`:@@bastion.blocks.caption:Blocks at Bastion ${this.state.name()}:name:`);
  protected readonly emptyText = $localize`:@@bastion.blocks.empty:No replica reported a block in the last hour.`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'address', label: $localize`:@@bastion.blocks.col-address:Address`, width: '12rem', prefer: true },
    { id: 'until', label: $localize`:@@bastion.blocks.col-until:Until`, width: '8rem' },
    { id: 'reason', label: $localize`:@@bastion.blocks.col-reason:Reason`, width: '10rem' },
    { id: 'replica', label: $localize`:@@bastion.blocks.col-replica:Replica`, width: '12rem' },
  ];

  protected readonly reasonText = blockReasonText;

  protected readonly blocks = computed<readonly ReportedBlock[]>(() => {
    const b = this.state.bastion();
    return b ? reportedBlocks(b, judgedAt(b)) : [];
  });
  private readonly locale = inject(LOCALE_ID);
  private readonly shown = computed(() => {
    const b = this.state.bastion();
    return b ? bastionState(b, judgedAt(b)) : null;
  });
  /** "3 addresses blocked", or that nobody could count them, as the head of the tab; empty without a report. */
  protected readonly blocked = computed(() => {
    const s = this.shown();
    const text = s ? blockedText(s.blocked, this.locale) : '';
    return text.charAt(0).toLocaleUpperCase(this.locale) + text.slice(1);
  });
  protected readonly lines = computed(() => {
    const b = this.state.bastion();
    const warnings = b ? [overNumberLine(b, this.locale), ...belowMinimumLines(b, this.locale)].filter((t) => t !== '').map((text) => ({ text, warn: true })) : [];
    return [...stateLines(this.shown()?.deployments ?? []), ...warnings];
  });
  /** The blocks the replicas count together and none of them names: those that set them no longer run. */
  protected readonly more = computed(() => {
    const b = this.state.bastion();
    if (!b) return '';
    const { count, gone } = unnamedBlocks(b, judgedAt(b));
    if (count === 0) return '';
    if (!gone) return count === 1 ? $localize`:@@bastion.blocks.more-one:1\u00a0more block holds.` : $localize`:@@bastion.blocks.more:${formatCount(count, this.locale)}:count:\u00a0more blocks hold.`;
    return count === 1
      ? $localize`:@@bastion.blocks.more-gone-one:1\u00a0more block holds; the replica that set it no longer runs.`
      : $localize`:@@bastion.blocks.more-gone:${formatCount(count, this.locale)}:count:\u00a0more blocks hold; the replica that set them no longer runs.`;
  });
  /** The blocks are judged at the server's time of the read, never the browser's (Q-UI-1701). */
  protected readonly now = computed(() => {
    const b = this.state.bastion();
    return b ? judgedAt(b) : null;
  });
}
