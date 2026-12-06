import { DecimalPipe, NgTemplateOutlet } from '@angular/common';
import { Component, computed, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { StorageOverview } from '../../../api/storage-api';
import { StorageCapacitySettings } from '../../../api/storage-settings-api';
import { StorageMeter } from './storage-meter';
import { TimePipe } from '../../../shared/time-pipe';
import { formatSize } from '../../packages/format-size';
import { durationText, periodWord } from './storage-history';
import { TileKind, Tone, percentOf, tileTone, tileWord, toneIcon } from './storage-model';

/** The sections of the page a tile leads to; a tile without one is no link (Q-UI-1581). */
const SECTIONS: Partial<Record<TileKind, string>> = {
  connections: 'connections',
  availability: 'availability',
  encryption: 'encryption',
  integrity: 'integrity',
  problems: 'problems',
  stored: 'capacity',
};

interface Tile {
  readonly kind: TileKind;
  readonly label: string;
  readonly state: string;
  readonly word: string;
  readonly tone: Tone;
  readonly section: string | null;
}

/**
 * The summary of the stored content (api-and-ui.md R-UI-262, R-UI-266): six tiles, Connections, Availability, Encryption, Integrity,
 * Problems and Stored, each with its label, its state as a word with its icon and tone, and a line or two of figures with their units.
 * Every state is the overview's (Q-STOR-505, Q-UI-1587); a tile with a section on the page is a link to it (Q-UI-1581). The dashboard
 * shows the same tiles in their compact form, the state and one figure each (Q-UI-1589), so the card and the page word a state once.
 * The tile Problems is the period's (R-STOR-111): its state, how many problems the period held, the open and acknowledged damaged copies
 * and the worst problem (H-2433).
 */
@Component({
  selector: 'quader-storage-summary',
  imports: [DecimalPipe, NgTemplateOutlet, RouterLink, StorageMeter, TimePipe],
  template: `
    <ul class="tiles" [class.compact]="compact()" role="list">
      @for (t of tiles(); track t.kind) {
        <li class="tile" [attr.data-tile]="t.kind">
          @if (t.section) {
            <a class="tile-link" [routerLink]="page" [fragment]="t.section" (click)="go.emit(t.section)">
              <ng-container [ngTemplateOutlet]="body" [ngTemplateOutletContext]="{ $implicit: t }" />
            </a>
          } @else {
            <div class="tile-link">
              <ng-container [ngTemplateOutlet]="body" [ngTemplateOutletContext]="{ $implicit: t }" />
            </div>
          }
        </li>
      }
    </ul>
    <ng-template #body let-t>
      <span class="label">{{ t.label }}</span>
      @if (t.word) {
        <span class="state" [attr.data-tone]="t.tone"
          >@if (icon(t.tone); as i) {<span class="material-icons" aria-hidden="true">{{ i }}</span>}{{ t.word }}</span
        >
      }
      @let o = overview();
      @switch (t.kind) {
        @case ('connections') {
          <span class="figure" i18n="@@storage.tile.connections.reachable"
            >{{ o.connections.reachable }} of {{ o.connections.configured }} reachable</span
          >
          @if (!compact()) {
            @for (u of o.connections.unreachable; track u.id) {
              <span class="figure muted" i18n="@@storage.tile.connections.unreachable-on"
                >{u.configured, plural, =1 {<span translate="no">{{ u.id }}</span> unreachable on {{ u.circuitOpen }} of 1&nbsp;replica} other {<span translate="no">{{ u.id }}</span> unreachable on {{ u.circuitOpen }} of {{ u.configured }}&nbsp;replicas}}</span
              >
            }
            @if (o.connections.detached.length > 0) {
              <span class="figure muted" i18n="@@storage.tile.connections.detached"
                >Detached: <span translate="no">{{ o.connections.detached.join(', ') }}</span></span
              >
            }
          }
        }
        @case ('availability') {
          @if (o.availability.belowTarget.blobs > 0) {
            <span class="figure" i18n="@@storage.tile.availability.below"
              >{o.availability.belowTarget.blobs, plural, =1 {1&nbsp;blob} other {{{ o.availability.belowTarget.blobs | number }}&nbsp;blobs}} ({{
                size(o.availability.belowTarget.bytes)
              }}) below the target</span
            >
          } @else if (o.availability.state === 'one_store') {
            <span class="figure" i18n="@@storage.tile.availability.one">No copy elsewhere</span>
          } @else {
            <span class="figure" i18n="@@storage.tile.availability.every"
              >Every blob on {{ o.availability.target }}&nbsp;connections</span
            >
          }
        }
        @case ('encryption') {
          <span class="figure" i18n="@@storage.tile.encryption.connections"
            >{o.encryption.encrypted.length + o.encryption.plain.length, plural, =1 {{{ o.encryption.encrypted.length }} of 1&nbsp;connection} other {{{ o.encryption.encrypted.length }} of {{ o.encryption.encrypted.length + o.encryption.plain.length }}&nbsp;connections}}</span
          >
          @if (!compact() && o.encryption.encrypted.length > 0) {
            <span class="figure muted" i18n="@@storage.tile.encryption.share">{{ percent(o.encryption.encryptedShare) }}&nbsp;% of the bytes</span>
          }
        }
        @case ('integrity') {
          @switch (o.integrity.state) {
            @case ('damaged') {
              <span class="figure" i18n="@@storage.tile.integrity.damaged-blobs"
                >{o.integrity.damagedNow.blobs, plural, =1 {1&nbsp;blob without a whole copy} other {{{ o.integrity.damagedNow.blobs | number }}&nbsp;blobs without a whole copy}}</span
              >
            }
            @case ('repairing') {
              <span class="figure" i18n="@@storage.tile.integrity.damaged-copies"
                >{o.integrity.damagedNow.copies, plural, =1 {1&nbsp;damaged copy} other {{{ o.integrity.damagedNow.copies | number }}&nbsp;damaged copies}}</span
              >
            }
            @case ('behind') {
              <span class="figure" i18n="@@storage.tile.integrity.overdue"
                >{o.integrity.scrub.overdue, plural, =1 {1&nbsp;copy overdue} other {{{ o.integrity.scrub.overdue | number }}&nbsp;copies overdue}}</span
              >
            }
            @default {
              <span class="figure" i18n="@@storage.tile.integrity.scrub">Scrub {{ percent(o.integrity.scrub.coverage) }}&nbsp;%</span>
            }
          }
          @if (!compact()) {
            @if (o.integrity.authenticatedReads.length > 0) {
              <span class="figure muted" i18n="@@storage.tile.integrity.every-read"
                >Every read checked: <span translate="no">{{ o.integrity.authenticatedReads.join(', ') }}</span></span
              >
            }
            @if (o.integrity.scrub.lastRunAt; as at) {
              <span class="figure muted" i18n="@@storage.tile.integrity.last">Last scrub {{ at | time }}</span>
            }
          }
        }
        @case ('problems') {
          @let pr = o.problems;
          @switch (t.state) {
            @case ('ongoing') {
              @if (o.integrity.damagedNow.blobs > 0) {
                <span class="figure" i18n="@@storage.tile.problems.unavailable"
                  >{o.integrity.damagedNow.blobs, plural, =1 {1&nbsp;blob unavailable} other {{{ o.integrity.damagedNow.blobs | number }}&nbsp;blobs unavailable}}</span
                >
              }
              @for (u of o.connections.unreachable; track u.id) {
                <span class="figure" i18n="@@storage.tile.problems.unreachable"><span translate="no">{{ u.id }}</span> unreachable</span>
              }
              @if (o.integrity.damagedNow.blobs === 0 && o.connections.unreachable.length === 0) {
                <span class="figure" i18n="@@storage.tile.problems.count">{pr.count, plural, =1 {1 in {{ period() }}} other {{{ pr.count }} in {{ period() }}}}</span>
              }
            }
            @case ('open') {
              <span class="figure" i18n="@@storage.tile.problems.open-findings"
                >{pr.open, plural, =1 {1&nbsp;damaged copy open} other {{{ pr.open | number }}&nbsp;damaged copies open}}</span
              >
            }
            @case ('resolved') {
              <span class="figure" i18n="@@storage.tile.problems.resolved-count">{pr.count, plural, =1 {1&nbsp;resolved} other {{{ pr.count }} resolved}}</span>
            }
          }
          @if (!compact()) {
            @if (pr.acknowledged > 0) {
              <span class="figure muted" i18n="@@storage.tile.problems.acknowledged">{{ pr.acknowledged | number }} acknowledged</span>
            }
            @if (worst(); as w) {
              <span class="figure muted">{{ w }}</span>
            }
          }
        }
        @case ('stored') {
          @if (capacity()?.capacityBytes; as cap) {
            <!-- Against the capacity the connections state (storage.md R-STOR-029): the meter in the guard's tone, the share. -->
            <span class="figure strong" i18n="@@storage.tile.stored.of">{{ size(o.stored.bytes) }} of {{ size(cap) }}</span>
            <span class="figure meter-line"
              ><quader-storage-meter [ratio]="o.stored.bytes / cap" [tone]="t.tone" [label]="storedLabel" /><span class="muted"
                >{{ percent(o.stored.bytes / cap) }}&nbsp;%</span
              ></span
            >
          } @else {
            <span class="figure strong">{{ size(o.stored.bytes) }}</span>
          }
          @if (!compact()) {
            <span class="figure muted" i18n="@@storage.tile.stored.blobs"
              >{o.stored.blobs, plural, =1 {in 1&nbsp;blob} other {in {{ o.stored.blobs | number }}&nbsp;blobs}}</span
            >
          }
        }
      }
    </ng-template>
  `,
  styleUrl: './storage-summary.scss',
})
export class StorageSummary {
  /** The overview of now. */
  readonly overview = input.required<StorageOverview>();
  /** The dashboard's form: the state and one figure per tile (Q-UI-1589). */
  readonly compact = input(false);
  /** The capacity guard (R-STOR-029): the tile Stored shows the stored bytes against its capacity; null shows them alone. */
  readonly capacity = input<StorageCapacitySettings | null>(null);
  /** A tile's section was asked for: the page moves to it (the address keeps its fragment). */
  readonly go = output<string>();

  protected readonly page = '/admin/settings/storage';
  protected readonly size = formatSize;
  protected readonly percent = percentOf;
  protected readonly icon = toneIcon;
  protected readonly storedLabel = $localize`:@@storage.tile.stored.meter:Stored bytes of the capacity`;

  /** The period of the problems, as the tile's figure names it. */
  protected readonly period = computed(() => periodWord(this.overview().problems.period));

  /** The worst problem of the period in one line (H-2433): "Worst: archive unreachable 1 h 12 min". */
  protected readonly worst = computed(() => {
    const w = this.overview().problems.worst;
    if (!w) return null;
    const id = w.connection;
    switch (w.kind) {
      case 'unreachable':
        return $localize`:@@storage.tile.problems.worst-unreachable:Worst: ${id}:id: unreachable ${durationText(w.seconds)}:duration:`;
      case 'start_check_failed':
        return $localize`:@@storage.tile.problems.worst-start-check:Worst: ${id}:id: start check failed ${durationText(w.seconds)}:duration:`;
      case 'copies_damaged':
        return $localize`:@@storage.tile.problems.worst-damaged:Worst: ${id}:id: copies damaged`;
      case 'uploads_refused':
        return $localize`:@@storage.tile.problems.worst-uploads:Worst: ${id}:id: uploads refused`;
    }
    return $localize`:@@storage.tile.problems.worst-reads:Worst: ${id}:id: reads not served`;
  });

  protected readonly tiles = computed<readonly Tile[]>(() => {
    const o = this.overview();
    const tile = (kind: TileKind, label: string, state: string): Tile => ({
      kind,
      label,
      state,
      word: tileWord(kind, state),
      tone: tileTone(kind, state),
      section: SECTIONS[kind] ?? null,
    });
    return [
      tile('connections', $localize`:@@storage.tile.connections:Connections`, o.connections.state),
      tile('availability', $localize`:@@storage.tile.availability:Availability`, o.availability.state),
      tile('encryption', $localize`:@@storage.tile.encryption:Encryption`, o.encryption.state),
      tile('integrity', $localize`:@@storage.tile.integrity:Integrity`, o.integrity.state),
      tile('problems', $localize`:@@storage.tile.problems-period:Problems · ${periodWord(o.problems.period)}:period:`, o.problems.state),
      // Against a stated capacity the tile leads to the section Capacity; without one it is the plain figure it was.
      { ...tile('stored', $localize`:@@storage.tile.stored:Stored`, this.capacity()?.state ?? ''), section: this.capacity()?.capacityBytes ? 'capacity' : null },
    ];
  });
}
