import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Component, DestroyRef, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { FindingFilter, StorageApi, StorageFinding, StoragePeriod } from '../../../api/storage-api';
import { Notifier } from '../../../core/notifier';
import { FailureToasts } from '../../../shared/failure-dialog';
import { PagedResource, asApiError } from '../../../shared/paged-resource';
import { TimePipe } from '../../../shared/time-pipe';
import { Busy } from '../../../shared/ui/busy';
import { DataTable, TableColumn } from '../../../shared/ui/data-table';
import { QuaderDialog } from '../../../shared/ui/dialog';
import { formatSize } from '../../packages/format-size';
import { blobName } from '../../../shared/blob-name';
import { HashDetails, HashFact, checksumsOf, sha256Fact } from '../../../shared/ui/hash-details';
import { AcknowledgeDialog } from './acknowledge-dialog';
import { FindingState, findingState, findingStateWord, findingTone, periodColumns, reasonWord, sourceWord } from './storage-history';
import { AgentForms, lacks, rowDialog } from '../../../shared/agent-fill';

/** The findings one page shows; **Load more** reads the next. */
export const FINDINGS_PAGE = 10;

/** The filter's states (Q-UI-1603): the open ones, or every finding of the period. */
export type FindingsShown = 'open' | 'all';

/**
 * The findings of the period in the section Integrity (api-and-ui.md R-UI-265, Q-UI-1604; storage.md R-STOR-108, R-STOR-111): each
 * copy found damaged with when, the connection, the blob by the first item that holds it (its digest behind the checksums button), its bytes, what found it and
 * why, and its state. **Open** is the default while open findings exist, otherwise **All** (Q-UI-1603). A holder of `settings:write`
 * has **Check again** (reads every copy whole now, writes no object) and **Acknowledge** (records that a person knows of it, repairs
 * nothing, Q-STOR-530) on an unresolved finding (Q-UI-1606). The list grows the page (R-UI-215) and reads again in place (R-UI-213).
 */
@Component({
  selector: 'quader-storage-findings',
  imports: [Busy, CdkMenu, CdkMenuItem, CdkMenuTrigger, DataTable, HashDetails, RouterLink, TimePipe],
  template: `
    <div class="findings-head">
      <h3 class="sub-heading" id="storage-findings-heading" i18n="@@storage.findings.heading">Findings</h3>
      <div class="filter segmented" role="group" i18n-aria-label="@@storage.findings.filter" aria-label="Findings shown">
        <button class="btn btn-default btn-sm" type="button" [attr.aria-pressed]="shown() === 'open'" (click)="show('open')" i18n="@@storage.findings.open">Open</button>
        <button class="btn btn-default btn-sm" type="button" [attr.aria-pressed]="shown() === 'all'" (click)="show('all')" i18n="@@storage.findings.all">All</button>
      </div>
    </div>
    <!-- When and Connection line up with the problems' list of the section Problems below (R-UI-277). -->
    <quader-data-table
      [caption]="caption"
      [columns]="columns()"
      group="storage-period"
      [loaded]="list.loaded()"
      [loading]="list.loading()"
      [loadingText]="loadingText"
      [error]="list.error()"
      [empty]="list.items().length === 0"
      [emptyText]="emptyText()"
      [hasMore]="list.hasMore()"
      (more)="list.more()"
      (retry)="list.reload()"
    >
      @for (f of list.items(); track f.id) {
        @let st = state(f);
        <tr>
          <th scope="row" class="when">{{ f.detectedAt | time }}</th>
          <td class="wrap" translate="no">{{ f.connection }}</td>
          <!-- The blob by the first item that holds it, a path breaking anywhere (R-UI-174); its digest behind the button (R-UI-283). -->
          <td class="item-cell lines-cell">
            <div class="lines">
              <span class="line blob-name">
                <span>
                  @if (f.items[0]; as i) {
                    @if (i.trashed) {
                      <span class="secondary" translate="no">{{ name(f) }}</span>
                    } @else {
                      <a [routerLink]="itemLink(i)" translate="no">{{ name(f) }}</a>
                    }
                    @if (f.itemCount > 1) {
                      &ngsp;<span class="secondary" i18n="@@storage.findings.more-items">+ {{ f.itemCount - 1 }}&nbsp;more</span>
                    }
                  } @else {
                    {{ name(f) }}
                  }
                </span>
                <quader-hash-details [hashes]="[digest(f)]" [label]="hashLabel(f)" />
              </span>
            </div>
          </td>
          <td class="figure">{{ size(f.storedSize) }}</td>
          <td>{{ source(f.source) }} · {{ reason(f.reason) }}</td>
          <td class="lines-cell">
            <div class="lines">
              <span class="line" [class.warn]="tone(f, st) === 'warn'" [class.bad]="tone(f, st) === 'bad'">
                @if (tone(f, st) !== 'neutral') {
                  <span class="material-icons" aria-hidden="true">{{ tone(f, st) === 'bad' ? 'error' : 'warning' }}</span>
                }{{ stateWord(st) }}</span
              >
              @if (f.unavailable && st === 'open') {
                <span class="line state-words" i18n="@@storage.findings.no-other-copy">No other copy</span>
              }
              @if (f.acknowledged; as a) {
                <span class="line state-words">
                  @if (a.by; as by) {
                    <ng-container i18n="@@storage.findings.acknowledged-by">by <span translate="no">{{ by.name }}</span>, {{ a.at | time }}</ng-container>
                  } @else {
                    {{ a.at | time }}
                  }
                </span>
                @if (a.note) {
                  <span class="line note-text">{{ a.note }}</span>
                }
              }
            </div>
          </td>
          @if (canWrite()) {
            <td class="actions">
              <!-- An unresolved finding's two acts are the row's menu (R-UI-163, Q-UI-1606); a resolved one has none. -->
              @if (!f.resolution) {
                <button
                  class="btn btn-tertiary btn-icon"
                  type="button"
                  [quaderBusy]="checking() === f.id"
                  [attr.aria-label]="actionsLabel(f)"
                  [cdkMenuTriggerFor]="rowMenu"
                >
                  <span class="material-icons" aria-hidden="true">more_vert</span>
                </button>
                <ng-template #rowMenu>
                  <div class="menu" cdkMenu>
                    <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="recheck(f)" i18n="@@storage.findings.check">Check again</button>
                    <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="acknowledge(f)" i18n="@@storage.findings.acknowledge">
                      Acknowledge
                    </button>
                  </div>
                </ng-template>
              }
            </td>
          }
        </tr>
      }
    </quader-data-table>
  `,
  styleUrl: './storage-sections.scss',
  styles: `
    .findings-head {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: var(--quader-space-2) var(--quader-space-4);
      margin-block: var(--quader-space-4) var(--quader-space-2);

      .sub-heading {
        margin: 0;
      }
    }
    .note-text {
      overflow-wrap: anywhere;
    }
  `,
})
export class FindingsList {
  private readonly api = inject(StorageApi);
  private readonly dialog = inject(QuaderDialog);
  private readonly notifier = inject(Notifier);
  private readonly failureToasts = inject(FailureToasts);

  readonly period = input.required<StoragePeriod>();
  /** Whether open findings exist in the period (the overview's): the filter starts at Open then, at All otherwise (Q-UI-1603). */
  readonly anyOpen = input(false);
  readonly canWrite = input(false);
  /** A recheck or an acknowledgement changed a finding: the page reads its figures again. */
  readonly changed = output<void>();

  protected readonly list = new PagedResource<StorageFinding>((f) => String(f.id), FINDINGS_PAGE);
  /** The filter the person chose; null while the default applies. */
  private readonly chosen = signal<FindingsShown | null>(null);
  protected readonly shown = computed<FindingsShown>(() => this.chosen() ?? (this.anyOpen() ? 'open' : 'all'));
  protected readonly checking = signal<number | null>(null);

  protected readonly size = formatSize;
  protected readonly source = sourceWord;
  protected readonly reason = reasonWord;
  protected readonly state = findingState;
  protected readonly stateWord = findingStateWord;
  protected readonly caption = $localize`:@@storage.findings.caption:Damaged copies of the period`;
  protected readonly loadingText = $localize`:@@storage.findings.loading:Loading the findings.`;
  // Each least width holds what its cells say and no more (CLAUDE.md, "a field is as wide as its expected input"): the seven columns need
  // 1,084 px with their padding, so the list is a table in the content panel at 1,440 px with the sidebar open and the page's scrollbar
  // (1,113 px), its first two columns on the problems' lines (`periodColumns`), and stacks only below (R-UI-265, Q-UI-1613).
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    ...periodColumns(),
    { id: 'blob', label: $localize`:@@storage.col.blob:Blob`, width: '10rem', prefer: true },
    { id: 'bytes', label: $localize`:@@storage.col.bytes:Bytes`, width: '4.5rem' },
    { id: 'found', label: $localize`:@@storage.col.found-by:Found by`, width: '11.5rem' },
    { id: 'state', label: $localize`:@@storage.col.finding-state:State`, width: '9rem' },
    ...(this.canWrite() ? [{ id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true }] : []),
  ]);
  protected readonly emptyText = computed(() =>
    this.shown() === 'open'
      ? $localize`:@@storage.findings.empty-open:No open damaged copy in this period.`
      : $localize`:@@storage.findings.empty:No damaged copy in this period.`,
  );

  constructor() {
    // Each finding's Acknowledge stands in its row (R-AGENT-011).
    inject(AgentForms).registerOpener('acknowledgeStorageFinding', () => (this.canWrite() ? rowDialog('damaged copy', 'Acknowledge') : lacks('settings:write')), inject(DestroyRef));
    // A new period or filter is a new question: its load shows, never the rows of the one before (R-UI-217).
    effect(() => {
      const fetch = this.api.findings(this.period(), this.filter());
      untracked(() => void this.list.start(fetch));
    });
  }

  private filter(): FindingFilter {
    return { state: this.shown() === 'open' ? 'open' : 'all' };
  }

  /** Reads the rows shown again in place (R-UI-213). */
  refresh(): Promise<void> {
    return this.list.refresh(this.api.findings(untracked(() => this.period()), untracked(() => this.filter())));
  }

  protected show(s: FindingsShown): void {
    this.chosen.set(s);
  }

  protected tone(f: StorageFinding, st: FindingState): 'bad' | 'warn' | 'neutral' {
    return findingTone(st, f.unavailable);
  }

  /** The blob by the first file that holds it, "inventory-0.3.0.tgz in web/npm-local", or "A blob no artifact holds" (R-UI-283). */
  protected name(f: StorageFinding): string {
    return blobName(f.items[0] ?? null);
  }

  protected digest(f: StorageFinding): HashFact {
    return sha256Fact(f.sha256);
  }

  protected hashLabel(f: StorageFinding): string {
    return checksumsOf(this.name(f));
  }

  protected itemLink(i: StorageFinding['items'][number]): string[] {
    return ['/projects', i.project, 'repositories', i.repository, 'files', ...i.path.split('/')];
  }

  protected actionsLabel(f: StorageFinding): string {
    return $localize`:@@storage.findings.actions-label:Actions for the damaged copy of ${this.name(f)}:blob: on ${f.connection}:connection:`;
  }

  /** **Check again** (R-STOR-027): reads every copy of the blob whole now; the finding follows what the copy is then. */
  protected async recheck(f: StorageFinding): Promise<void> {
    this.checking.set(f.id);
    try {
      const out = await this.api.recheck(f.sha256);
      this.notifier.status(
        out.contentStatus === 'ok'
          ? $localize`:@@storage.findings.checked-ok:A connection holds ${this.name(f)}:blob: whole.`
          : $localize`:@@storage.findings.checked-still:No connection holds ${this.name(f)}:blob: whole yet.`,
      );
      await this.refresh();
      this.changed.emit();
    } catch (e) {
      this.failureToasts.alert(asApiError(e));
    } finally {
      this.checking.set(null);
    }
  }

  /** **Acknowledge** (R-STOR-111, Q-UI-1607): the dialog, then the row as the server answered it. */
  protected async acknowledge(f: StorageFinding): Promise<void> {
    const ref = this.dialog.open<AcknowledgeDialog, StorageFinding, StorageFinding>(AcknowledgeDialog, { data: f, width: '32rem' });
    const done = await firstValueFrom(ref.closed);
    if (!done) return;
    this.list.replace((x) => x.id === done.id, done);
    this.notifier.status($localize`:@@storage.findings.acknowledged:The damaged copy is acknowledged. It stays open until its copy is repaired.`);
    this.changed.emit();
  }
}
