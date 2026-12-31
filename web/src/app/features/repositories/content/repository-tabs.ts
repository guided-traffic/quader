import { Component, computed, inject, input, resource, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { DeliveryRequestsApi } from '../../../api/delivery-requests-api';
import { RemoteDownloadCounts, RemoteDownloadsApi } from '../../../api/remote-downloads-api';
import { LIVE_SLOW_MS, live, refreshResource } from '../../../core/live-refresh';
import { SessionStore } from '../../../core/session-store';
import { formatCount } from '../../../shared/format-count';
import { valueOf } from '../../../shared/paged-resource';
import { Figure, FigureText } from '../../../shared/ui/figure';
import { TabStrip } from '../../../shared/ui/tab-strip';

/**
 * The tabs of a repository's page (R-UI-052): its content, for a remote repository **Upstream** and **Downloads** (remote-curation.md
 * R-CUR-018, Q-CUR-1), and **Details**, always the last (Q-UI-1067).
 */
export type RepositoryTab = 'content' | 'upstream' | 'downloads' | 'cleanup' | 'details';

/** The most open requests the strip counts by itself; more read "100+". */
const REQUESTS_COUNTED = 100;

/**
 * The tab strip of a repository's page (R-UI-052, R-CUR-018, Q-CUR-1, Q-UI-1067): the content, captioned as the list is (**Packages**,
 * **Images**, **Files**), at `…/repositories/{key}`; for a remote repository and a signed-in reader **Upstream** at `…/upstream` and
 * **Downloads** at `…/downloads`; for a holder of `manage` of a local or remote repository **Cleanup** at `…/cleanup` (storage.md
 * R-STOR-037); and **Details** at `…/details` where the repository has any, always last. The tabs are links with
 * `aria-current="page"` as the page System status has them (R-UI-164); the page shows the strip only where it holds two tabs or more
 * (Q-UI-652). **Upstream** carries the count of open requests for those who may answer them (`Upstream 3`), **Downloads** the count
 * of failed rows when there are any (`Downloads · 2 failed`): the tab Downloads (and Upstream) passes the counts it read after every
 * answer while it is open; on every other tab the strip reads them itself, again every 30 s while the window is seen (R-UI-213).
 */
@Component({
  selector: 'quader-repository-tabs',
  imports: [FigureText, RouterLink, TabStrip],
  template: `
    <nav quaderTabStrip class="tab-nav" aria-label="Views of the repository" i18n-aria-label="@@repo.tabs">
      <a class="tab-link" [routerLink]="base()" [attr.aria-current]="current() === 'content' ? 'page' : null">{{ contentLabel() }}</a>
      @if (remote()) {
        <a class="tab-link" [routerLink]="upstreamLink()" [attr.aria-current]="current() === 'upstream' ? 'page' : null"
          ><ng-container i18n="@@repo.tab.upstream">Upstream</ng-container
          >@if (openRequests(); as n) {&ngsp;<quader-figure [figure]="n" [pill]="true" />}</a
        >
        <a class="tab-link" [routerLink]="downloadsLink()" [attr.aria-current]="current() === 'downloads' ? 'page' : null"
          ><ng-container i18n="@@repo.tab.downloads">Downloads</ng-container
          >@if (failed(); as n) {&ngsp;<span class="tab-note" i18n="@@repo.tab.downloads-failed">· {{ n }} failed</span>}</a
        >
      }
      @if (cleanup()) {
        <a class="tab-link" [routerLink]="cleanupLink()" [attr.aria-current]="current() === 'cleanup' ? 'page' : null" i18n="@@repo.tab.cleanup"
          >Cleanup</a
        >
      }
      @if (details()) {
        <a class="tab-link" [routerLink]="detailsLink()" [attr.aria-current]="current() === 'details' ? 'page' : null" i18n="@@repo.tab.details"
          >Details</a
        >
      }
    </nav>
  `,
  styles: `
    :host {
      display: block;
    }
    .tab-note {
      font-weight: 400;
    }
  `,
})
export class RepositoryTabs {
  private readonly api = inject(RemoteDownloadsApi);
  private readonly requests = inject(DeliveryRequestsApi);
  private readonly session = inject(SessionStore);

  readonly project = input.required<string>();
  readonly key = input.required<string>();
  /** The caption of the content tab: the list's own (Packages, Images, Files). */
  readonly contentLabel = input.required<string>();
  readonly current = input.required<RepositoryTab>();
  /** The tabs **Upstream** and **Downloads**: a remote repository, for a signed-in reader (Q-CUR-150). */
  readonly remote = input(false);
  /** The tab **Cleanup**: a local or remote repository, for a holder of `manage` (storage.md R-STOR-037). */
  readonly cleanup = input(false);
  /** The tab **Details**: the repository has a further address, an upstream or members to show (Q-UI-1067). */
  readonly details = input(false);
  /** The queue's counts as the open tab, or the page before the tabs stood, read them last; `null` makes the strip read them itself. */
  readonly counts = input<RemoteDownloadCounts | null>(null);
  /**
   * The open requests as the tab Upstream read them last: a number for those who may answer them, `null` for anyone else;
   * `undefined` makes the strip read them once itself.
   */
  readonly requestCount = input<number | null | undefined>(undefined);

  protected readonly base = computed(() => ['/projects', this.project(), 'repositories', this.key()]);
  protected readonly upstreamLink = computed(() => [...this.base(), 'upstream']);
  protected readonly downloadsLink = computed(() => [...this.base(), 'downloads']);
  protected readonly detailsLink = computed(() => [...this.base(), 'details']);
  protected readonly cleanupLink = computed(() => [...this.base(), 'cleanup']);

  /**
   * The tab that is open passes the counts it read (Downloads after every read of its own, Upstream with its strip's counts); on any
   * other tab, or before that tab answered, the strip reads them itself.
   */
  private readonly given = computed(() => {
    const t = this.current();
    return t === 'downloads' || t === 'upstream' ? this.counts() : null;
  });
  /** The repository whose counts the strip reads itself; null while the open tab passes them. */
  private readonly readsItself = computed(() => (this.remote() && this.given() === null ? `${this.project()}/${this.key()}` : null));

  /** One row of the queue answers the counts, where the page holds none yet; a failure of the read leaves the label as it was. */
  private readonly read = resource({
    params: () => this.readsItself(),
    loader: async ({ params }) => {
      if (!params) return null;
      const held = untracked(this.counts);
      if (held) return held;
      try {
        return (await this.api.list(params, {}, null, 1)).counts;
      } catch {
        return null;
      }
    },
  });

  constructor() {
    // The label follows the queue while the strip reads the counts itself (R-CUR-018, R-UI-213, Q-UI-1103): a failed download shows as
    // "Downloads · 1 failed" on the content and on Details too, read in place while the window is seen.
    live({
      reload: () => {
        const repository = this.readsItself();
        return repository ? refreshResource(this.read, async () => (await this.api.list(repository, {}, null, 1)).counts) : undefined;
      },
      every: () => (this.readsItself() ? LIVE_SLOW_MS : null),
    });
  }

  protected readonly failed = computed(() => {
    const c = this.given() ?? valueOf(this.read) ?? this.counts();
    return c && c.failed > 0 ? formatCount(c.failed) : null;
  });

  /**
   * The open requests, read once by the strip for a holder of `manage` or the administrator, who sees every entry (R-CUR-005); anyone
   * else's list holds only their own entries, which the count does not mean.
   */
  private readonly readRequests = resource({
    params: () => (this.remote() && this.requestCount() === undefined ? `${this.project()}/${this.key()}` : null),
    loader: async ({ params }) => {
      if (!params || this.session.state() !== 'authenticated') return null;
      try {
        const [manage] = await this.session.check([{ repository: params, action: 'manage' }]);
        if (!manage && !this.session.hasRole('admin')) return null;
        const page = await this.requests.list(params, { state: 'open' }, null, REQUESTS_COUNTED);
        return { n: page.items.length, more: page.nextCursor !== null };
      } catch {
        return null;
      }
    },
  });

  protected readonly openRequests = computed<Figure | null>(() => {
    const given = this.requestCount();
    if (given !== undefined) return given && given > 0 ? requestsFigure(formatCount(given)) : null;
    const r = valueOf(this.readRequests);
    if (!r || r.n === 0) return null;
    return requestsFigure(r.more ? `${formatCount(r.n)}+` : formatCount(r.n));
  });
}

/** The count of the tab Upstream with what it counts (R-UI-300): "12", "50+". */
function requestsFigure(text: string): Figure {
  return { text, tip: $localize`:@@repo.tab.upstream.count:Requests that wait for an answer: ${text}:open:` };
}
