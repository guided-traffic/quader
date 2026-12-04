import { Component, computed, input } from '@angular/core';
import { AuditTimeline } from '../../api/audit-api';
import { formatTime } from '../../shared/time-format';
import { CellStrip, StripCell, countLevel, levelRanges } from '../../shared/ui/cell-strip';

/** The length of a cell in words, as the legend names it: "hour", "6 hours", "day", "week". */
export function cellWord(seconds: number): string {
  switch (seconds) {
    case 60:
      return $localize`:@@audit.strip.cell.minute:minute`;
    case 3_600:
      return $localize`:@@audit.strip.cell.hour:hour`;
    case 86_400:
      return $localize`:@@audit.strip.cell.day:day`;
    case 604_800:
      return $localize`:@@audit.strip.cell.week:week`;
  }
  // A cell of one day, hour or minute is named above; several by their number.
  const days = seconds / 86_400;
  const hours = seconds / 3_600;
  if (Number.isInteger(days) && days > 1) return $localize`:@@audit.strip.cell.days:${days}:count:\u00a0days`;
  if (Number.isInteger(hours) && hours > 1) return $localize`:@@audit.strip.cell.hours:${hours}:count:\u00a0hours`;
  return $localize`:@@audit.strip.cell.minutes:${seconds / 60}:count:\u00a0minutes`;
}

/** A count in the screen's language: 1,234 in English, 1.234 in German. */
export function countOf(n: number): string {
  return new Intl.NumberFormat((typeof $localize !== 'undefined' && $localize.locale) || 'en-US').format(n);
}

/** A number of events in words: "1 event", "214 events". */
export function eventsWord(n: number): string {
  return n === 1 ? $localize`:@@audit.strip.one-event:1\u00a0event` : $localize`:@@audit.strip.events:${countOf(n)}:count:\u00a0events`;
}

/** A cell's interval and its count, the cell's tooltip: "04.12.2026 (Fri.) 08:13 – 09:13: 12 events". */
export function cellText(start: string, seconds: number, events: number, zone?: string): string {
  const end = new Date(Date.parse(start) + seconds * 1000);
  const from = `${formatTime(start, { part: 'date', zone })} ${formatTime(start, { part: 'minutes', zone })}`;
  const sameDay = formatTime(start, { part: 'date', zone }) === formatTime(end, { part: 'date', zone });
  const to = sameDay
    ? formatTime(end, { part: 'minutes', zone })
    : `${formatTime(end, { part: 'date', zone })} ${formatTime(end, { part: 'minutes', zone })}`;
  return `${from} – ${to}: ${eventsWord(events)}`;
}

/**
 * The strip above the audit log (api-and-ui.md R-UI-037, the owner's word of 2026-12-04): how many events the list's search and filters
 * choose in each cell of the horizon, from one aggregate of the server (`GET /api/v1/audit/timeline`), so that a reader sees whether a
 * user, a token or a network was busy all along or in one burst. The storage page's strip (`quader-cell-strip`, R-UI-265) in its
 * `hover` form: a cell's shade is its count against the strip's largest in four levels, an empty cell is the card's ground with its
 * border, so one event is never taken for none; its tooltip names its interval and count. The legend says what each shade counts and the
 * axis names the first and the last moment. A cell is no click target.
 */
@Component({
  selector: 'quader-audit-strip',
  imports: [CellStrip],
  template: `
    @if (timeline(); as t) {
      <div class="strip-head">
        <span class="strip-title">{{ title() }}</span>
        <ul class="legend" [attr.aria-label]="legendLabel">
          <li><span class="swatch" data-level="0"></span>0</li>
          @for (r of ranges(); track r[0]) {
            <li>
              <span class="swatch" [attr.data-level]="r[0]"></span>{{ r[1] === r[2] ? count(r[1]) : count(r[1]) + '–' + count(r[2]) }}
            </li>
          }
        </ul>
      </div>
      <quader-cell-strip mode="hover" [cells]="cells()" [label]="title()" [summary]="summary()" />
      <span class="strip-axis" aria-hidden="true"
        ><span>{{ edge(t.from) }}</span><span>{{ edge(t.to) }}</span></span
      >
    }
  `,
  styles: `
    :host {
      display: block;
      margin-block-end: var(--quader-space-4);
    }
    .strip-head {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: var(--quader-space-1) var(--quader-space-3);
      margin-block-end: var(--quader-space-1);
    }
    .strip-title {
      font-weight: 600;
    }
    .legend {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-1) var(--quader-space-3);
      margin: 0;
      padding: 0;
      list-style: none;
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }
    .legend li {
      display: inline-flex;
      align-items: center;
      gap: var(--quader-space-1);
      white-space: nowrap;
    }
    .swatch {
      display: inline-block;
      inline-size: 0.75rem;
      block-size: 0.75rem;
      border-radius: 2px;
      background: var(--quader-card-bg);
      box-shadow: inset 0 0 0 1px var(--quader-border);
    }
    .swatch[data-level='1'] {
      background: color-mix(in srgb, var(--quader-chart-usage) 30%, var(--quader-card-bg));
      box-shadow: none;
    }
    .swatch[data-level='2'] {
      background: color-mix(in srgb, var(--quader-chart-usage) 52%, var(--quader-card-bg));
      box-shadow: none;
    }
    .swatch[data-level='3'] {
      background: color-mix(in srgb, var(--quader-chart-usage) 76%, var(--quader-card-bg));
      box-shadow: none;
    }
    .swatch[data-level='4'] {
      background: var(--quader-chart-usage);
      box-shadow: none;
    }
    .strip-axis {
      display: flex;
      justify-content: space-between;
      gap: var(--quader-space-3);
      margin-block-start: var(--quader-space-1);
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }
  `,
})
export class AuditStrip {
  /** The counts of the range; null while the first answer is read. */
  readonly timeline = input<AuditTimeline | null>(null);
  /** The time zone the log shows its times in: UTC, or the browser's. */
  readonly zone = input<string | undefined>(undefined);

  protected readonly legendLabel = $localize`:@@audit.strip.legend:Events per cell by shade`;
  protected readonly most = computed(() => Math.max(0, ...(this.timeline()?.cells.map((c) => c.events) ?? [0])));
  protected readonly ranges = computed(() => levelRanges(this.most()));
  protected readonly title = computed(() => {
    const t = this.timeline();
    return t ? $localize`:@@audit.strip.title:Events per ${cellWord(t.cellSeconds)}:cell:` : '';
  });
  protected readonly cells = computed<readonly StripCell[]>(() => {
    const t = this.timeline();
    if (!t) return [];
    const most = this.most();
    const zone = this.zone();
    return t.cells.map((c) => ({ key: c.start, level: countLevel(c.events, most), text: cellText(c.start, t.cellSeconds, c.events, zone) }));
  });
  /** The strip as a whole for assistive technology: its events, its cells, and the busiest cell. */
  protected readonly summary = computed(() => {
    const t = this.timeline();
    if (!t) return '';
    const total = t.cells.reduce((sum, c) => sum + c.events, 0);
    if (total === 0) return $localize`:@@audit.strip.none:No event in this time range.`;
    const busiest = t.cells.reduce((a, b) => (b.events > a.events ? b : a));
    return $localize`:@@audit.strip.summary:${eventsWord(total)}:events: in this time range, the most ${cellText(busiest.start, t.cellSeconds, busiest.events, this.zone())}:busiest:.`;
  });

  protected readonly count = countOf;

  protected edge(at: string): string {
    const t = this.timeline();
    const zone = this.zone();
    return t && t.cellSeconds < 86_400
      ? `${formatTime(at, { part: 'date', zone })} ${formatTime(at, { part: 'minutes', zone })}`
      : formatTime(at, { part: 'date', zone });
  }
}
