import { Component, computed, input } from '@angular/core';
import { VulnerabilityEpssSource, VulnerabilityFinding, VulnerabilitySeverity } from '../../api/vulnerabilities-api';
import { Figure, FigureText } from '../../shared/ui/figure';
import { formatTime } from '../../shared/time-format';
import { blockReasonLabel, severityClass, severityIcon, severityLabel, statusLabel } from './vuln-labels';

/**
 * A severity as an icon and a word, with the score when there is one (R-VULN-022, R-UI-044; what the score is, R-UI-300): the icon takes the severity's
 * mark tone of the one scale the bar and the trend use, the word stays in the text colour; the colour only reinforces them,
 * and the shapes of the icons differ.
 */
@Component({
  selector: 'quader-severity',
  imports: [FigureText],
  template: `
    <span class="sev" [class]="cls()">
      <span class="material-icons" aria-hidden="true">{{ icon() }}</span>
      <span>{{ label() }}</span>
      @if (score() !== null) {
        {{ ' ' }}@if (explain()) {<quader-figure class="sev-score" [figure]="scoreFigure()" />} @else {<span class="sev-score">{{ scoreText() }}</span>}
      }
    </span>
  `,
})
export class SeverityBadge {
  readonly severity = input.required<VulnerabilitySeverity>();
  readonly score = input<number | null>(null);
  /**
   * The score says what it is by its tooltip (R-UI-300): where no column's help says it for every row, on a finding's and an advisory's
   * own page.
   */
  readonly explain = input(false);

  /** A CVSS base score as CVSS writes it, with one decimal: a finding rated None showed "None 0", a 9.0 "9" (the render of G5-55). */
  protected readonly scoreText = computed(() => this.score()?.toFixed(1) ?? '');
  protected readonly scoreFigure = computed((): Figure => ({
    text: this.scoreText(),
    tip: $localize`:@@vuln.score.tip:CVSS base score: ${this.scoreText()}:score: of 10`,
  }));
  protected readonly label = computed(() => severityLabel(this.severity()));
  protected readonly icon = computed(() => severityIcon(this.severity()));
  protected readonly cls = computed(() => `sev ${severityClass(this.severity())}`);
}

/**
 * The status of a finding: a block shows as *Blocked* with its reason (*malicious package*, *blocked in
 * triage*), a dismissal that ends as *Dismissed until* its end in the reader's form of a time (R-VULN-031), anything else as its
 * status (R-VULN-022). An icon and a word; a positive state (resolved) is the only green.
 */
@Component({
  selector: 'quader-finding-status',
  template: `
    <span class="fstatus" [class]="cls()">
      <span class="fstatus-main"><span class="material-icons" aria-hidden="true">{{ icon() }}</span><span>{{ label() }}</span></span>
      @if (reason(); as r) {
        {{ ' ' }}<span class="fstatus-reason">({{ r }})</span>
      }
      @if (until(); as u) {
        {{ ' ' }}<span class="fstatus-reason fstatus-until">{{ u }}</span>
      }
    </span>
  `,
})
export class FindingStatus {
  readonly finding = input.required<Pick<VulnerabilityFinding, 'status' | 'blocked' | 'blockReason' | 'dismissedUntil'>>();

  protected readonly blocked = computed(() => this.finding().blocked || this.finding().status === 'blocked');
  protected readonly label = computed(() => (this.blocked() ? statusLabel('blocked') : statusLabel(this.finding().status)));
  /**
   * The end of a dismissal beside the status, "until 26.02.2027 23:59:59 (Fr.)", a part of its own that wraps in a narrow column as the
   * reason of a block does. formatTime reads the reader's form of a time, a signal: the words follow a change of it.
   */
  protected readonly until = computed(() => {
    const f = this.finding();
    if (this.blocked() || f.status !== 'dismissed' || !f.dismissedUntil) return null;
    return $localize`:@@vuln.status.until:until ${formatTime(f.dismissedUntil)}:when:`;
  });
  protected readonly reason = computed(() => {
    const f = this.finding();
    if (!this.blocked()) return null;
    return f.blockReason ? blockReasonLabel(f.blockReason) : f.status === 'blocked' ? blockReasonLabel('triage') : null;
  });
  protected readonly icon = computed(() => {
    if (this.blocked()) return 'block';
    switch (this.finding().status) {
      case 'needs_triage':
        return 'pending';
      case 'confirmed':
        return 'fact_check';
      case 'dismissed':
        return 'visibility_off';
      default:
        return 'check_circle';
    }
  });
  protected readonly cls = computed(() => {
    if (this.blocked()) return 'fstatus fstatus-blocked';
    return this.finding().status === 'resolved' ? 'fstatus ok' : 'fstatus';
  });
}

function locale(): string {
  return (typeof $localize !== 'undefined' && $localize.locale) || 'en-US';
}

/**
 * An EPSS score, a probability from 0 to 1, as a percent with three significant digits (R-VULN-030): "94.5 %", "1.18 %", "0.043 %";
 * the file's five decimals stay in the export and the API.
 */
export function epssPercent(score: number): string {
  return new Intl.NumberFormat(locale(), { style: 'percent', maximumSignificantDigits: 3 }).format(score);
}

/** An EPSS percentile, a share from 0 to 1, as the percentile with two decimals: 0.99987 is "99.99". */
export function epssPercentile(share: number): string {
  return (share * 100).toLocaleString(locale(), { maximumFractionDigits: 2 });
}

/** The score of a finding as the list's severity cell shows it, "EPSS 94.5 %"; empty without one. */
export function epssLine(f: Pick<VulnerabilityFinding, 'epss'>): string {
  return f.epss === undefined ? '' : $localize`:@@vuln.epss.line:EPSS ${epssPercent(f.epss)}:score:`;
}

/**
 * The attribution FIRST asks of a product that shows EPSS scores (R-VULN-030, Q-VULN-373), wherever the scores show: the source's name as
 * a link to its page, the model and the day of the stored scores. The day is the file's, a calendar day of UTC.
 */
@Component({
  selector: 'quader-epss-source',
  template: `
    <p class="hint vuln-epss-source">
      <ng-container i18n="@@vuln.epss.source">Exploit probabilities:</ng-container>{{ ' ' }}<a [href]="source().url" target="_blank" rel="noopener noreferrer" [attr.title]="source().attribution" translate="no">{{ source().name }}</a
      >@if (facts(); as f) {<span>, {{ f }}</span>}.
    </p>
  `,
})
export class EpssSourceLine {
  readonly source = input.required<VulnerabilityEpssSource>();

  protected readonly facts = computed(() => {
    const s = this.source();
    const day = s.scoreDate ? formatTime(s.scoreDate, { part: 'date', zone: 'UTC' }) : '';
    if (s.modelVersion && day) return $localize`:@@vuln.epss.facts:model ${s.modelVersion}:model:, scores of ${day}:day:`;
    if (day) return $localize`:@@vuln.epss.facts-day:scores of ${day}:day:`;
    return '';
  });
}
