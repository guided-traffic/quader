import { DecimalPipe, NgTemplateOutlet, formatNumber } from '@angular/common';
import { TimePipe } from '../../shared/time-pipe';
import { Component, LOCALE_ID, computed, inject, resource, signal } from '@angular/core';
import { live } from '../../core/live-refresh';
import { RouterLink } from '@angular/router';
import { BackupsApi } from '../../api/backups-api';
import { StorageApi, StorageOverview } from '../../api/storage-api';
import { DeletionsApi, EncryptionApi, SystemApi } from '../../api/system-api';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { formatCount } from '../../shared/format-count';
import { Figure, FigureText } from '../../shared/ui/figure';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { formatSize } from '../packages/format-size';
import { CheckSummary, VerificationMark, checkSummary, lastBackup, roleLoad, share } from './dashboard-model';
import { findingsText } from './backups/backups-model';
import { REFRESH_INTERVAL_MS } from './system-status';
import { alarms, roleGroups, serviceStatus } from './system-status-model';
import { StorageSummary } from '../settings/storage/storage-summary';
import { PageHeader } from '../../shared/ui/page-header';
import { TimeAgo } from '../../shared/ui/time-ago';
import { Loading } from '../../shared/ui/loading';
import { VersionCard } from './version-card';

/**
 * The admin dashboard (Q-OPS-175): the first screen of the admin area, an overview of the installation in cards.
 * The instance bar, the version beside the newest released one (R-OPS-1080), the components (each role's replicas and their load from the heartbeat measurements), the
 * dependencies (PostgreSQL, Valkey, the object store with the content it holds, each with its readiness check), and
 * the counts of content and access with the way to their screens, and the state of the backup (R-UI-165). The card Storage keeps the
 * object store's readiness check and shows the summary of Settings › Storage in its compact form, from the same overview (R-UI-266,
 * Q-UI-1589); the overview's state of the connections words the instance bar's storage alarm, so the card, the bar and the page agree.
 * It refreshes like the status screen, with a pause.
 */
/**
 * The instance bar's word on the storage (R-UI-266, the alerts of R-STOR-060 in words): `none` while no connection is reachable,
 * `unreachable` while the overview names the connections degraded and one is unreachable on a replica, `degraded` while they are
 * degraded otherwise (a detached connection), else nothing. The state is the overview's (Q-STOR-505).
 */
export function storageAlarm(c: StorageOverview['connections'] | undefined): 'none' | 'unreachable' | 'degraded' | null {
  if (c?.state === 'unreachable') return 'none';
  if (c?.state === 'degraded') return c.unreachable.length > 0 ? 'unreachable' : 'degraded';
  return null;
}

@Component({
  selector: 'quader-dashboard',
  imports: [Loading, PageHeader, TimePipe, DecimalPipe, NgTemplateOutlet, RouterLink, ErrorNotice, FigureText, StorageSummary, TimeAgo, VersionCard],
  templateUrl: './dashboard.html',
  styleUrl: './dashboard.scss',
})
export class Dashboard {
  private readonly system = inject(SystemApi);
  private readonly encryptionApi = inject(EncryptionApi);
  private readonly backups = inject(BackupsApi);
  private readonly storageApi = inject(StorageApi);
  private readonly deletionsApi = inject(DeletionsApi);
  protected readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);
  protected readonly size = formatSize;

  // The number of a card's head beside its title (R-UI-300): what of the whole installation it counts.
  protected artifactsFigure(n: number): Figure {
    const text = formatCount(n);
    return { text, tip: n === 1 ? $localize`:@@dashboard.artifacts.count-one:1\u00a0artifact in all repositories` : $localize`:@@dashboard.artifacts.count:${text}:count:\u00a0artifacts in all repositories` };
  }

  protected repositoriesFigure(n: number): Figure {
    const text = formatCount(n);
    return { text, tip: n === 1 ? $localize`:@@dashboard.repositories.count-one:1\u00a0repository in this installation` : $localize`:@@dashboard.repositories.count:${text}:count:\u00a0repositories in this installation` };
  }

  protected packagesFigure(n: number): Figure {
    const text = formatCount(n);
    return { text, tip: n === 1 ? $localize`:@@dashboard.packages.count-one:1\u00a0package in all repositories` : $localize`:@@dashboard.packages.count:${text}:count:\u00a0packages in all repositories` };
  }

  /** How long the slowest replica's check of a dependency took, beside its state (R-UI-300). */
  protected slowestCheck(ms: number): Figure {
    const text = `${formatNumber(ms, this.locale, '1.0-1')}\u00a0ms`;
    return { text, tip: $localize`:@@dashboard.check.slowest:Slowest check: ${text}:time:` };
  }
  /** A resource's value without the throw of its error state, which would stop the whole template. */
  protected readonly valueOf = valueOf;

  protected readonly info = resource({ loader: () => this.system.info() });
  protected readonly replicas = resource({ loader: () => this.system.replicas() });
  protected readonly overview = resource({ loader: () => this.system.overview() });
  /** The running and the newest released version (R-OPS-1080), for a holder of `settings:read`; refused or failing, the card shows the running one. */
  protected readonly release = resource({
    params: () => (this.session.has('settings:read') ? true : undefined),
    loader: () => this.system.releaseCheck(),
  });
  protected readonly encryption = resource({ loader: () => this.encryptionApi.status() });
  /**
   * The storage overview of now, its problems of the last 24 hours (R-STOR-107, R-UI-266, B.13), for a holder of `settings:read`;
   * refused or failing, the card keeps its readiness check and the instance bar says nothing of the connections.
   */
  protected readonly storage = resource({
    params: () => (this.session.has('settings:read') ? true : undefined),
    loader: () => this.storageApi.overview('24h'),
  });
  /**
   * The deletion pause (Q-BAK-130), for a holder of `settings:read`: while it is set, the instance bar says so and leads to its notice on
   * Settings › Storage; refused or failing, the bar says nothing of it.
   */
  protected readonly deletions = resource({
    params: () => (this.session.has('settings:read') ? true : undefined),
    loader: () => this.deletionsApi.pause(),
  });
  protected readonly deletionsPaused = computed(() => valueOf(this.deletions)?.paused === true);
  /** The Backups tab's own summary; refused or failing, the card leaves the backup out (R-UI-165). */
  protected readonly backup = resource({ loader: () => this.backups.summary() });
  protected readonly lastBackup = computed(() => {
    const summary = valueOf(this.backup);
    return summary ? lastBackup(summary) : null;
  });
  /** "3 findings" of the verification's mark (Q-UI-1742). */
  protected verificationFindings(mark: VerificationMark | null): string {
    return mark?.kind === 'findings' ? findingsText(mark.count) : '';
  }
  protected readonly paused = signal(false);
  /**
   * The classes as the repository screens show them, in their order (Q-UI-1203): the server counts a repository of a system-only format
   * as System by the catalog's fact (`byClass.system`, Q-UI-1217), so Local is the count of the list filtered by Local.
   */
  protected readonly classes = [
    { key: 'local', label: $localize`:@@dashboard.class.local:Local` },
    { key: 'remote', label: $localize`:@@dashboard.class.remote:Remote` },
    { key: 'virtual', label: $localize`:@@dashboard.class.virtual:Virtual` },
    { key: 'system', label: $localize`:@@repo.class.system:System` },
  ] as const;

  private readonly groups = computed(() => {
    const info = valueOf(this.info);
    const replicas = valueOf(this.replicas);
    return info && replicas ? roleGroups(info, replicas) : [];
  });
  /**
   * The instance bar's state, from the same rule as the header of the status screen (R-UI-038): the worst condition
   * that is an error or a warning, else "all roles ready"; and whether replicas drain or start, which only informs
   * (Q-UI-600 to Q-UI-602).
   */
  protected readonly status = computed(() => {
    const replicas = valueOf(this.replicas);
    if (!replicas || !valueOf(this.info)) return null;
    const st = serviceStatus(this.groups(), replicas);
    return {
      first: alarms(st)[0] ?? null,
      replacing: st.conditions.some((c) => c.kind === 'replacing'),
      storage: storageAlarm(valueOf(this.storage)?.connections),
    };
  });
  /**
   * One card per role. A live replica of the development role `all` serves every role, so the main roles it covers
   * are not shown as missing next to it.
   */
  protected readonly loads = computed(() => {
    const loads = this.groups().map(roleLoad);
    const all = loads.some((l) => l.role === 'all' && l.live > 0);
    return all ? loads.filter((l) => l.role === 'all' || l.live > 0) : loads;
  });
  protected readonly checks = computed(() => {
    const replicas = valueOf(this.replicas) ?? [];
    return {
      database: checkSummary(replicas, 'database'),
      valkey: checkSummary(replicas, 'valkey'),
      objectStore: checkSummary(replicas, 'objectStore'),
    };
  });
  protected readonly pool = computed(() => {
    const pools = valueOf(this.info)?.database?.pools ?? {};
    const all = Object.values(pools);
    const inUse = all.reduce((a, p) => a + p.inUse, 0);
    const max = all.reduce((a, p) => a + p.max, 0);
    return { inUse, max, share: share(inUse, max) };
  });
  /** The instance's failure, kept while it reads again (R-UI-216); its notice's Retry reads the whole page again (`reload`). */
  protected readonly failure = failureOf([this.info, this.replicas]);
  protected readonly overviewFailure = failureOf(this.overview);

  constructor() {
    // Read again while the page is seen and not paused, at once when it is seen again (R-UI-213).
    live({ reload: () => this.reload(), every: () => REFRESH_INTERVAL_MS, when: () => !this.paused() });
  }

  protected reload(): void {
    this.info.reload();
    this.replicas.reload();
    this.overview.reload();
    this.encryption.reload();
    this.backup.reload();
    this.storage.reload();
    this.deletions.reload();
    this.release.reload();
  }

  protected togglePause(): void {
    this.paused.update((p) => !p);
  }

  /** A bar's width in percent, or null without a known whole. */
  protected percent(part: number, whole: number | null): number | null {
    const s = share(part, whole);
    return s === null ? null : Math.round(s * 100);
  }

  protected checkState(c: CheckSummary): 'ok' | 'bad' | 'none' {
    return c.reporting === 0 ? 'none' : c.failing > 0 ? 'bad' : 'ok';
  }
}
