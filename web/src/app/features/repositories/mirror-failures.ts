import { Component, ElementRef, effect, inject, input, signal, untracked } from '@angular/core';
import { ApiError } from '../../api/problem';
import { MirrorFailure, RepositoriesApi } from '../../api/repositories-api';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';
import { TimeAgo } from '../../shared/ui/time-ago';
import { ValueTextView } from '../../shared/value-list';
import { DownloadFailure } from './downloads/download-failure';
import { failureSentence, mirrorFollow, readTimeSentence } from './downloads/download-words';

/** The failed packages read at first and by **Load more**; a read again reads as many as are shown, at most the API's largest page. */
export const MIRROR_FAILURES_PAGE = 20;
const MAX_PAGE = 500;
/** The list is read again this often while a pass runs, as the status is (R-UI-213). */
const ACTIVE_MS = 5_000;

/**
 * A mirror's failed packages (repositories-and-proxy.md R-REPO-086, api-and-ui.md R-UI-299), the latest first as the API pages them:
 * each with the sentence of its failure in the queue's words, what the pass does with it (retried in this pass, or not and why;
 * Q-REPO-697), and its details on demand in the form of a failed download's (`<quader-download-failure>`): the stages of the request it
 * failed at, composed from its step (Q-UI-2490), its attempt, its facts and the trace ID. A reader gets what the API answers them: the
 * upstream's own words only who manages the repository or writes its configuration; the others the line that says who reads them. A
 * reader the API refuses the list sees no section. While it is seen it reads itself again in place, every few seconds while a pass runs.
 */
@Component({
  selector: 'quader-mirror-failures',
  imports: [Busy, DownloadFailure, ErrorNotice, Loading, TimeAgo, ValueTextView],
  template: `
    @if (!refused()) {
      <h3 class="heading" id="mirror-failures-heading" tabindex="-1" data-testid="mirror-failures-heading" i18n="@@mirror.failures.heading">Failed packages</h3>
      @if (error(); as e) {
        <quader-error-notice [error]="e" (retry)="load()" />
      } @else if (items(); as list) {
        @if (list.length === 0) {
          <p class="hint" i18n="@@mirror.failures.none">No package keeps a failure now.</p>
        } @else {
          <ul class="failures" data-testid="mirror-failures">
            @for (m of list; track m.name) {
              @let follow = followOf(m);
              <li class="failure" [attr.data-name]="m.name">
                <div class="head">
                  <button
                    type="button"
                    class="btn btn-tertiary btn-icon on-line"
                    [attr.aria-expanded]="isOpen(m)"
                    [attr.aria-controls]="regionId(m)"
                    [attr.aria-label]="openLabel(m)"
                    (click)="toggle(m)"
                  >
                    <span class="material-icons expand-chevron" aria-hidden="true">expand_more</span>
                  </button>
                  <span class="name" translate="no">{{ m.name }}</span>
                  <span class="when"><quader-time-ago [at]="m.at" absolute="title" /></span>
                </div>
                <p class="why"><quader-value-text [text]="sentence(m)" /></p>
                @if (follow) {
                  <p class="follow" data-testid="mirror-failure-follow">
                    {{ follow.text }}@if (follow.at; as at) {&ngsp;<quader-time-ago [at]="at" absolute="title" />}
                  </p>
                }
                <div [id]="regionId(m)" class="collapse-region" [class.open]="isOpen(m)">
                  <div>
                    @if (isOpen(m)) {
                      <quader-download-failure
                        class="details"
                        [failure]="m.failure"
                        [subject]="m.name"
                        [origin]="origin"
                        [state]="follow?.text ?? ''"
                        [request]="true"
                        [followed]="follow"
                      />
                    }
                  </div>
                </div>
              </li>
            }
          </ul>
          @if (next() !== null) {
            <button type="button" class="btn btn-default more" [disabled]="loadingMore()" [quaderBusy]="loadingMore()" (click)="loadMore()">
              <ng-container i18n="@@mirror.failures.more">Load more</ng-container>
            </button>
          }
        }
      } @else {
        <quader-loading i18n="@@mirror.failures.loading">Loading the failed packages.</quader-loading>
      }
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .heading {
      margin-block: var(--quader-space-4) var(--quader-space-2);
      font: var(--quader-type-title-small);
    }
    .heading:focus {
      outline: none;
    }
    .hint {
      margin: 0;
    }
    .failures {
      list-style: none;
      margin: 0;
      padding: 0;
    }
    .failure {
      padding-block: var(--quader-space-2);
      border-block-start: 1px solid var(--quader-border);
    }
    .failure:last-child {
      border-block-end: 1px solid var(--quader-border);
    }
    /* The opener, the package and its time on one line; the time at the line's end, on the next line whole where there is no room. */
    .head {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      column-gap: var(--quader-space-2);
    }
    .name {
      font-weight: 600;
      overflow-wrap: anywhere;
    }
    .when {
      margin-inline-start: auto;
      color: var(--quader-text-muted);
      white-space: nowrap;
    }
    /* The sentence and what follows stand under the package's name, beside the opener's column. */
    .why,
    .follow {
      margin: 0;
      padding-inline-start: calc(2rem + var(--quader-space-2));
      overflow-wrap: anywhere;
    }
    .follow {
      color: var(--quader-text-muted);
    }
    .details {
      display: block;
      padding-block-start: var(--quader-space-2);
      padding-inline-start: calc(2rem + var(--quader-space-2));
    }
    @container content (max-width: 36rem) {
      .why,
      .follow,
      .details {
        padding-inline-start: 0;
      }
    }
    .more {
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class MirrorFailures {
  private readonly api = inject(RepositoriesApi);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  /** The remote repository, `project/key`. */
  readonly key = input.required<string>();
  /** A pass runs: the list is read again every few seconds, else every half minute (R-UI-213). */
  readonly active = input(false);

  protected readonly items = signal<readonly MirrorFailure[] | null>(null);
  protected readonly next = signal<string | null>(null);
  protected readonly error = signal<ApiError | null>(null);
  /** The caller may not read the list (403): no section, as the status shows none to them either. */
  protected readonly refused = signal(false);
  protected readonly loadingMore = signal(false);
  private readonly opened = signal<ReadonlySet<string>>(new Set());
  private generation = 0;

  /** The report's origin, the top bar's word for a mirror's download. */
  protected readonly origin = $localize`:@@upstream-downloads.origin.mirror:Mirror pass`;

  constructor() {
    effect(() => {
      this.key();
      untracked(() => this.load());
    });
    // Read again in place while seen (R-UI-213): the rows shown stay until the answer replaces them, an opened one stays open.
    live({
      reload: () => this.reread(),
      every: () => (this.refused() ? null : this.active() ? ACTIVE_MS : LIVE_SLOW_MS),
    });
  }

  /** Reads the first page; a new repository starts over. A failure stays in place while it reads again (R-UI-216). */
  load(): void {
    const run = ++this.generation;
    this.items.set(null);
    this.next.set(null);
    void this.read(run, null, MIRROR_FAILURES_PAGE, false);
  }

  private async read(run: number, cursor: string | null, limit: number, append: boolean): Promise<void> {
    try {
      const page = await this.api.mirrorFailures(this.key(), cursor, limit);
      if (run !== this.generation) return;
      this.items.set(append ? [...(this.items() ?? []), ...page.items] : page.items);
      this.next.set(page.nextCursor);
      this.error.set(null);
    } catch (e) {
      if (run !== this.generation) return;
      const error = asApiError(e);
      if (error.status === 403) this.refused.set(true);
      else if (!append) this.error.set(error);
      else throw error;
    }
  }

  /** A live read: as many packages as are shown, at least one page; a failure keeps what is shown and is thrown. */
  private async reread(): Promise<void> {
    const shown = this.items();
    if (shown === null) return;
    const run = this.generation;
    const limit = Math.min(MAX_PAGE, Math.max(MIRROR_FAILURES_PAGE, shown.length));
    const page = await this.api.mirrorFailures(this.key(), null, limit);
    if (run !== this.generation) return;
    this.items.set(page.items);
    this.next.set(page.nextCursor);
  }

  protected async loadMore(): Promise<void> {
    const cursor = this.next();
    if (cursor === null || this.loadingMore()) return;
    this.loadingMore.set(true);
    try {
      await this.read(this.generation, cursor, MIRROR_FAILURES_PAGE, true);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.loadingMore.set(false);
    }
  }

  /** Brings the heading into view and the focus onto it: the status's link to the list. */
  show(): void {
    const heading = this.host.querySelector<HTMLElement>('#mirror-failures-heading');
    heading?.scrollIntoView({ block: 'start' });
    heading?.focus({ preventScroll: true });
  }

  protected sentence(m: MirrorFailure) {
    return readTimeSentence(m.failure) ?? failureSentence(m.failure);
  }

  protected followOf(m: MirrorFailure) {
    return mirrorFollow(m);
  }

  protected isOpen(m: MirrorFailure): boolean {
    return this.opened().has(m.name);
  }

  protected toggle(m: MirrorFailure): void {
    this.opened.update((s) => {
      const next = new Set(s);
      if (next.has(m.name)) next.delete(m.name);
      else next.add(m.name);
      return next;
    });
  }

  /** The id of a package's region: its name in letters and digits, with its place so that two names never share one. */
  protected regionId(m: MirrorFailure): string {
    const at = (this.items() ?? []).indexOf(m);
    return `mirror-failure-${at}-${m.name.replace(/[^A-Za-z0-9_-]/g, '_')}`;
  }

  protected openLabel(m: MirrorFailure): string {
    return $localize`:@@mirror.failures.open:Details of ${m.name}:name:`;
  }
}
