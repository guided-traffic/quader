import { DecimalPipe } from '@angular/common';
import { Disclosure } from '../../shared/ui/disclosure';
import { Component, computed, inject, input, resource } from '@angular/core';
import { LIVE_IDLE_MS, live, refreshResource } from '../../core/live-refresh';
import { RouterLink } from '@angular/router';
import {
  OPEN_STATUSES,
  VulnerabilitiesApi,
  VulnerabilityCheckState,
  VulnerabilitySourceState,
  VulnerabilitySummary,
} from '../../api/vulnerabilities-api';
import { SessionStore } from '../../core/session-store';
import { repositoryCommands } from '../../core/project-links';
import { splitRef } from '../../api/refs';
import { VULN_CONTEXT } from './vuln-context';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { BAR_SEVERITIES, BarQueries, SeverityBar } from '../../shared/vulnerability/severity-bar';
import { timeAgo } from '../../shared/ui/time-ago';
import { Loading } from '../../shared/ui/loading';
import { checkWord } from '../../shared/vulnerability/grade-words';

/** One count of the header: a link that applies its filter (R-VULN-022). */
export interface SummaryCount {
  readonly id: string;
  readonly label: string;
  readonly icon: string;
  readonly cls: string;
  readonly count: number;
  /** The query of the link; the scope (project, repository, format) is kept, every other filter is replaced. */
  readonly query: Readonly<Record<string, string | readonly string[]>>;
}

/**
 * A repository a reason names: its qualified name and where it leads. A reason of its settings (Q-VULN-345) leads to its section
 * Vulnerability scanning (fragment `vulnerabilities`) where the reader may change it, else nowhere; a reason of what it holds (Q-VULN-346)
 * leads to the repository.
 */
export interface ReasonRepository {
  readonly name: string;
  readonly link: readonly string[] | null;
  readonly fragment?: string;
}

/**
 * One reason of the repositories that are not covered, as the coverage line lists it (Q-VULN-343, Q-UI-1881): for a reason the
 * repository's own settings decide, the repositories the summary names and how many more it holds; for a reason of the installation,
 * whether the reader may open the advisory sources.
 */
export interface CoverageReason {
  readonly state: VulnerabilityCheckState;
  readonly text: string;
  readonly repositories: readonly ReasonRepository[];
  readonly more: number;
  readonly sources: boolean;
}

/** The reasons of the installation, which the advisory sources' page states (Q-UI-1881): what the configuration imports and switches. */
const INSTALLATION_REASONS: readonly VulnerabilityCheckState[] = ['off_installation', 'ecosystem_not_imported'];

/** The reasons of what a repository holds (Q-VULN-346): its named repositories link to the repository itself, which shows what it holds. */
const HELD_REASONS: readonly VulnerabilityCheckState[] = ['no_release', 'not_an_image'];

/** A line of the banner about the advisory data of one ecosystem. */
export interface DataNotice {
  readonly key: string;
  readonly text: string;
}

/**
 * The header of the report (R-VULN-022): the open findings by severity as the severity bar whose segments are filter links
 * (R-UI-092, Q-UI-376), the counts of malicious findings, of findings to triage and of blocked versions as filter links, a banner when an ecosystem's
 * advisory data is stale, was never imported completely or its sync fails, and the coverage line. The counts are the
 * API's, narrowed to what the caller may read; the failing state needs the sources, which need `settings:read`.
 *
 * The banner is for whoever can act on it (Q-UI-966): a holder of `settings:read`, who reaches the advisory sources from it. Every
 * other reader finds the same lines in the closed section **About these counts** at the end of the summary, whose note says
 * that the data is not current; the coverage line stands there for everyone (R-UI-067: details behind one disclosure), and when
 * repositories are not covered it ends in a colon and lists why, one short line per reason (Q-UI-1870).
 */
@Component({
  selector: 'quader-vuln-summary',
  imports: [Loading, DecimalPipe, Disclosure, RouterLink, ErrorNotice, SeverityBar],
  template: `
    @if (failure(); as f) {
      <quader-error-notice [error]="f" (retry)="failure.retry()" />
    }
    @if (canSources()) {
      @if (sourcesFailure(); as f) {
        <quader-error-notice [error]="f" (retry)="sourcesFailure.retry()" />
      }
      @for (n of notices(); track n.key) {
        <p class="banner-warning" role="note">
          <span class="material-icons inline warn" aria-hidden="true">warning</span>
          <span
            >{{ n.text }}
            <a routerLink="/admin/advisory-sources" i18n="@@vuln.banner.sources">Open the advisory sources</a>
          </span>
        </p>
      }
    }
    @if (!summary.hasValue() && summary.isLoading() && !failure()) {
      <quader-loading i18n="@@vuln.summary.loading">Loading the summary.</quader-loading>
    }
    @if (summary.hasValue() && bySeverity(); as severities) {
      <quader-severity-bar class="vuln-bar" [counts]="severities" [queries]="barQueries()" />
    }
    @if (counts().length > 0) {
      <ul class="vuln-counts" aria-label="Open findings by state" i18n-aria-label="@@vuln.counts.state-label">
        @for (c of counts(); track c.id) {
          <li>
            <a class="vuln-count" [class]="c.cls" [routerLink]="[]" [queryParams]="c.query">
              <span class="vuln-count-number">{{ c.count | number }}</span>
              {{ ' ' }}
              <span class="vuln-count-label">
                <span class="material-icons" aria-hidden="true">{{ c.icon }}</span>
                <span>{{ c.label }}</span>
              </span>
            </a>
          </li>
        }
      </ul>
    }
    <!-- What the counts rest on, on demand (Q-UI-966): the state of the advisory data for a reader who cannot act on it, and the
         coverage for everyone. -->
    @if (summary.hasValue() && coverageText(); as line) {
      <quader-disclosure
        class="vuln-about"
        remember="vulnerabilities.about"
        i18n-heading="@@vuln.about.heading"
        heading="About these counts"
        i18n-hint="@@vuln.about.hint"
        hint="How current the advisory data is, and which repositories are scanned."
        [note]="aboutNote()"
      >
        @if (!canSources()) {
          @for (n of notices(); track n.key) {
            <p class="vuln-data-note" role="note">
              <span class="material-icons inline warn" aria-hidden="true">warning</span>
              <span>{{ n.text }}</span>
            </p>
          }
        }
        <p class="vuln-coverage">{{ line }}{{ reasons().length > 0 ? ':' : '.' }}</p>
        @if (reasons().length > 0) {
          <ul class="vuln-coverage-reasons" aria-label="Why repositories are not covered" i18n-aria-label="@@vuln.coverage.reasons-label">
            @for (r of reasons(); track r.state) {
              <li>
                {{ r.text }}@if (r.repositories.length > 0) {:
                  <span class="vuln-reason-repositories" translate="no"
                    >@for (repo of r.repositories; track repo.name; let last = $last) {
                      @if (repo.link; as link) {
                        <a [routerLink]="link" [fragment]="repo.fragment">{{ repo.name }}</a>
                      } @else {
                        <span>{{ repo.name }}</span>
                      }
                      @if (!last) {, }
                    }</span
                  >
                  @if (r.more > 0) {
                    &ngsp;<span>{{ moreText(r.more) }}</span>
                  }
                }
                @if (r.sources) {.
                  <a routerLink="/admin/advisory-sources" i18n="@@vuln.banner.sources">Open the advisory sources</a>
                }
              </li>
            }
          </ul>
        }
      </quader-disclosure>
    }
  `,
})
export class ReportSummary {
  private readonly api = inject(VulnerabilitiesApi);
  private readonly session = inject(SessionStore);
  protected readonly ctx = inject(VULN_CONTEXT);

  /** The projects whose findings are counted (Q-UI-129). */
  readonly project = input<readonly string[]>([]);
  readonly repository = input<readonly string[]>([]);
  readonly format = input<readonly string[]>([]);
  /** Counts up when the screen changed findings, so that the counts are read again. */
  readonly refresh = input(0);

  protected readonly canSources = computed(() => this.session.has('settings:read'));

  protected readonly summary = resource({
    params: () => ({ project: this.project(), repository: this.repository(), format: this.format(), refresh: this.refresh() }),
    loader: ({ params }) => this.api.summary({ project: params.project, repository: params.repository, format: params.format }),
  });
  protected readonly sources = resource({
    params: () => (this.canSources() ? { refresh: this.refresh() } : undefined),
    loader: () => this.api.sources(),
  });

  /** The counts' failure, kept while its notice reads them again (R-UI-216); the sources that failed with them are read again too. */
  protected readonly failure = failureOf(this.summary, { also: [this.sources] });
  /**
   * The advisory sources' failure: without it the banners of failed synchronisations were missing, as if every source were current
   * (R-UI-216).
   */
  protected readonly sourcesFailure = failureOf(this.sources);

  constructor() {
    // A scan or an advisory sync changes the counts: read again every minute in place while the page is seen (R-UI-213).
    live({
      reload: () =>
        Promise.all([
          refreshResource(this.summary, () => this.api.summary({ project: this.project(), repository: this.repository(), format: this.format() })),
          this.sources.hasValue() ? refreshResource(this.sources, () => this.api.sources()) : Promise.resolve(),
        ]),
      every: () => LIVE_IDLE_MS,
    });
  }

  private readonly scope = computed<Record<string, readonly string[]>>(() => {
    const out: Record<string, readonly string[]> = {};
    if (this.project().length > 0) out['project'] = this.project();
    if (this.repository().length > 0) out['repository'] = this.repository();
    if (this.format().length > 0) out['format'] = this.format();
    return out;
  });

  /** The open findings by severity, for the bar. */
  protected readonly bySeverity = computed(() => valueOf(this.summary)?.bySeverity ?? null);

  /** The filter of each segment of the bar: its severity among the open findings, Low with None (Q-VULN-153). */
  protected readonly barQueries = computed<BarQueries>(() => {
    const scope = this.scope();
    const open = [...OPEN_STATUSES];
    const out = {} as Record<(typeof BAR_SEVERITIES)[number], Record<string, readonly string[]>>;
    for (const sev of BAR_SEVERITIES) out[sev] = { ...scope, severity: sev === 'low' ? ['low', 'none'] : [sev], status: open };
    return out;
  });

  protected readonly counts = computed<readonly SummaryCount[]>(() => {
    const s = valueOf(this.summary);
    if (!s) return [];
    const scope = this.scope();
    const open = [...OPEN_STATUSES];
    return [
      {
        id: 'malicious',
        label: $localize`:@@vuln.counts.malicious:Malicious`,
        icon: 'bug_report',
        cls: 'count-kind',
        count: s.byKind.malicious,
        query: { ...scope, kind: 'malicious', status: open },
      },
      {
        id: 'needs-triage',
        label: $localize`:@@vuln.counts.needs-triage:Needs triage`,
        icon: 'pending',
        cls: 'count-kind',
        count: s.needsTriage,
        query: { ...scope, status: ['needs_triage'] },
      },
      {
        id: 'blocked',
        label: $localize`:@@vuln.counts.blocked:Blocked versions`,
        icon: 'block',
        cls: 'count-kind',
        count: s.blockedVersions,
        query: { ...scope, blocked: 'true' },
      },
    ];
  });

  /** The notices of the banner: stale, never imported completely, failing (R-VULN-022). */
  protected readonly notices = computed<readonly DataNotice[]>(() => {
    const s = valueOf(this.summary);
    if (!s) return [];
    return dataNotices(s, valueOf(this.sources) ?? []);
  });

  /** The closed section's note for a reader who sees no banner: the data the counts rest on is not current. */
  protected readonly aboutNote = computed(() =>
    !this.canSources() && this.notices().length > 0 ? $localize`:@@vuln.about.note:Advisory data not current` : '',
  );

  protected readonly coverageText = computed(() => {
    const c = valueOf(this.summary)?.coverage;
    if (!c) return null;
    // A repository of images waits for the database for images, not for advisory data (Q-VULN-273); its part is there while one does.
    // "1 internal name only": the count before a noun is said in the singular for one.
    const internal =
      c.internal === 1
        ? $localize`:@@vuln.coverage.internal-one:1\u00a0internal name only`
        : $localize`:@@vuln.coverage.internal:${c.internal}:count:\u00a0internal names only`;
    return c.pendingDatabase > 0
      ? $localize`:@@vuln.coverage.with-database:Coverage of the repositories you can read: ${c.evaluated}:scanned: scanned, ${internal}:internal:, ${c.pendingData}:pending: waiting for advisory data, ${c.pendingDatabase}:pendingDatabase: waiting for the vulnerability database for images, ${c.notCovered}:notCovered: not covered`
      : $localize`:@@vuln.coverage:Coverage of the repositories you can read: ${c.evaluated}:scanned: scanned, ${internal}:internal:, ${c.pendingData}:pending: waiting for advisory data, ${c.notCovered}:notCovered: not covered`;
  });

  /**
   * Why the repositories of "N not covered" are not covered, in the server's order (the most first, Q-VULN-343): one short line each
   * (Q-UI-1881). A reason the repository's own settings decide names the repositories the summary names (Q-VULN-345), each a link to its
   * section **Vulnerability scanning** for a reader who may change it, else its name; a reason of what it holds (Q-VULN-346) links each to
   * the repository, which every reader of the summary may open; a reason of the installation leads a holder of
   * `settings:read` to the advisory sources, and a plain reader reads the sentence alone, since nothing of the admin area is theirs. A
   * format without the adapter is no setting and links nowhere.
   */
  protected readonly reasons = computed<readonly CoverageReason[]>(() =>
    (valueOf(this.summary)?.coverage.notCoveredReasons ?? []).map((r) => {
      const names = r.repositories ?? [];
      return {
        state: r.state,
        text: notCoveredReasonText(r.state, r.count),
        repositories: names.map((name) =>
          HELD_REASONS.includes(r.state)
            ? { name, link: repositoryCommands(name) }
            : { name, link: this.settingsLink(name), fragment: 'vulnerabilities' },
        ),
        more: names.length > 0 ? Math.max(0, r.count - names.length) : 0,
        sources: INSTALLATION_REASONS.includes(r.state) && this.canSources(),
      };
    }),
  );

  /** The settings page of a repository the reader may change, else null (R-AUTHZ-026: the capability or the project's Owner). */
  private settingsLink(name: string): readonly string[] | null {
    const { project, key } = splitRef(name);
    return this.session.canWriteRepositories(project) ? ['/projects', project, 'repositories', key, 'settings'] : null;
  }

  /** "and 2 more" after the names of a reason. */
  protected moreText(n: number): string {
    return $localize`:@@vuln.coverage.reason.more:and ${n}:count:\u00a0more`;
  }
}

/**
 * One reason of the repositories that are not covered, with their count (Q-UI-1870): what the repositories are or how they are set, in
 * words a plain user reads, the count said in the singular for one. A state the server adds later is said by its word of R-VULN-039.
 */
export function notCoveredReasonText(state: VulnerabilityCheckState, count: number): string {
  const one = count === 1;
  switch (state) {
    case 'format_not_scanned':
      return one
        ? $localize`:@@vuln.coverage.reason.format-one:1 has no vulnerability check for its format`
        : $localize`:@@vuln.coverage.reason.format:${count}:count: have no vulnerability check for their format`;
    case 'off_installation':
      return one
        ? $localize`:@@vuln.coverage.reason.off-installation-one:1 is not scanned because scanning is off for this installation`
        : $localize`:@@vuln.coverage.reason.off-installation:${count}:count: are not scanned because scanning is off for this installation`;
    case 'ecosystem_not_imported':
      return one
        ? $localize`:@@vuln.coverage.reason.not-imported-one:1 is not scanned because this installation does not import the advisory data of its ecosystem`
        : $localize`:@@vuln.coverage.reason.not-imported:${count}:count: are not scanned because this installation does not import the advisory data of their ecosystem`;
    case 'off_repository':
      return one
        ? $localize`:@@vuln.coverage.reason.off-repository-one:1 has scanning switched off in its own settings`
        : $localize`:@@vuln.coverage.reason.off-repository:${count}:count: have scanning switched off in their own settings`;
    case 'not_matched':
      return one
        ? $localize`:@@vuln.coverage.reason.not-matched-one:1 is set not to match public advisories`
        : $localize`:@@vuln.coverage.reason.not-matched:${count}:count: are set not to match public advisories`;
    case 'unknown_upstream':
      return one
        ? $localize`:@@vuln.coverage.reason.unknown-upstream-one:1 has an upstream that is not a known public registry`
        : $localize`:@@vuln.coverage.reason.unknown-upstream:${count}:count: have an upstream that is not a known public registry`;
    case 'no_release':
      return count === 1
        ? $localize`:@@vuln.coverage.reason.no-release-one:1\u00a0holds only packages outside the releases the advisories name`
        : $localize`:@@vuln.coverage.reason.no-release:${count}:count:\u00a0hold only packages outside the releases the advisories name`;
    case 'not_an_image':
      return one
        ? $localize`:@@vuln.coverage.reason.not-an-image-one:1\u00a0holds no container image, only other artifacts`
        : $localize`:@@vuln.coverage.reason.not-an-image:${count}:count:\u00a0hold no container image, only other artifacts`;
    default:
      return `${count} · ${checkWord(state)}`;
  }
}

/** The ecosystem of the vulnerability database for images (the trivy source's): its banner names the database, not advisory data. */
const IMAGE_ECOSYSTEM = 'OCI';

/** The banner's line about the vulnerability database for images: not imported yet, or stale; null while it is current. */
function imageDatabaseNotice(d: VulnerabilitySummary['data'][number], now: number): DataNotice | null {
  if (d.state === 'empty') {
    return {
      key: `${d.ecosystem}:empty`,
      text: $localize`:@@vuln.banner.image-database-pending:No vulnerability database for images has been imported yet. Images are not scanned until it has.`,
    };
  }
  if (d.stale) {
    const age = d.syncedAt ? timeAgo(d.syncedAt, now) : '–';
    return {
      key: `${d.ecosystem}:stale`,
      text: $localize`:@@vuln.banner.image-database-stale:The vulnerability database for images is stale, it was last synchronised ${age}:age:.`,
    };
  }
  return null;
}

/** Builds the banner's lines from the summary's data ages and the sources' failures (exported for the specs). */
export function dataNotices(
  summary: VulnerabilitySummary,
  sources: readonly VulnerabilitySourceState[],
  now: number = Date.now(),
): DataNotice[] {
  const out: DataNotice[] = [];
  for (const d of summary.data) {
    if (d.ecosystem === IMAGE_ECOSYSTEM) {
      const notice = imageDatabaseNotice(d, now);
      if (notice) out.push(notice);
    } else if (d.state === 'empty') {
      out.push({
        key: `${d.ecosystem}:empty`,
        text: $localize`:@@vuln.banner.pending:The advisory data of ${d.ecosystem}:ecosystem: has not been imported completely yet. Versions of ${d.ecosystem}:ecosystemAgain: are not evaluated until it has.`,
      });
    } else if (d.stale) {
      const age = d.syncedAt ? timeAgo(d.syncedAt, now) : '–';
      out.push({
        key: `${d.ecosystem}:stale`,
        text: $localize`:@@vuln.banner.stale:The advisory data of ${d.ecosystem}:ecosystem: is stale, it was last synchronised ${age}:age:.`,
      });
    }
  }
  for (const s of sources) {
    if (s.failures > 0 && s.source === 'osv') {
      const name = s.ecosystem || s.source;
      out.push({
        key: `${name}:failing`,
        text:
          s.failures === 1
            ? $localize`:@@vuln.banner.failing-one:The last synchronisation of ${name}:ecosystem: failed.`
            : $localize`:@@vuln.banner.failing:The last ${s.failures}:failures:\u00a0synchronisations of ${name}:ecosystem: failed.`,
      });
    }
  }
  return out;
}
