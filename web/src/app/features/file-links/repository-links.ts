import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { FileLink, FileLinksApi } from '../../api/file-links-api';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { fileWords } from '../../shared/blob-name';
import { ErrorNotice } from '../../shared/error-notice';
import { PagedResource } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { FileLinkActs } from './file-link-acts';
import { FileLinkRow } from './file-link-row';
import { FileLinkShown } from './file-link-shown';

/**
 * The closed section **Shared links** of a local repository's details (R-UI-278, Q-UI-104530): every link to a file of the repository
 * that the caller may manage, each with its file, a page at a time with **Load more**. The page shows it to a holder of `deploy` while
 * the repository has a link (`FileLinkReach.anyLink`). It reads when it is opened and again every 30 seconds while it is open (R-UI-213);
 * closed, it asks nothing.
 */
@Component({
  selector: 'quader-repository-links',
  imports: [Busy, Disclosure, ErrorNotice, FileLinkRow, FileLinkShown, Loading],
  providers: [FileLinkActs],
  template: `
    <quader-disclosure
      i18n-heading="@@repo.shared-links.heading"
      heading="Shared links"
      i18n-hint="@@repo.shared-links.hint"
      hint="Every link that opens a file of this repository without signing in."
      [expanded]="open()"
      (expandedChange)="open.set($event)"
    >
      @if (acts.failure(); as f) {
        <quader-error-notice [error]="f" />
      }
      @if (!list.loaded()) {
        @if (list.error(); as f) {
          <quader-error-notice [error]="f" (retry)="list.reload()" />
        } @else if (open()) {
          <quader-loading i18n="@@repo.shared-links.loading">Loading the links of the repository.</quader-loading>
        }
      } @else {
        @if (list.items().length > 0) {
          <ul class="links" data-testid="repo-links">
            @for (l of list.items(); track l.id) {
              <li>
                <quader-file-link-row [link]="l" [fileOf]="repository()" [busy]="busy()" [acting]="acts.actingOn(l.id)" (show)="show(l)" (revoke)="revoke(l)">
                  @if (acts.shown(); as s) {
                    @if (s.link.id === l.id) {
                      <quader-file-link-shown [shown]="s" />
                    }
                  }
                </quader-file-link-row>
              </li>
            }
          </ul>
        } @else if (!list.hasMore()) {
          <p class="muted" data-testid="repo-links-none" i18n="@@repo.shared-links.none">No link opens a file of this repository.</p>
        }
        @if (list.error(); as f) {
          <quader-error-notice [error]="f" (retry)="list.more()" />
        } @else if (list.hasMore()) {
          <p class="links-more">
            <button
              class="btn btn-default"
              type="button"
              data-testid="repo-links-more"
              [disabled]="busy()"
              [quaderBusy]="list.loading()"
              (click)="list.more()"
              i18n="@@list.load-more"
            >
              Load more
            </button>
          </p>
        }
      }
    </quader-disclosure>
  `,
  styles: `
    .links {
      list-style: none;
      margin: 0;
      padding: 0;
    }
    .links-more {
      margin-block: var(--quader-space-3) 0;
    }
  `,
})
export class RepositoryLinks {
  private readonly api = inject(FileLinksApi);
  protected readonly acts = inject(FileLinkActs);

  /** `<project>/<key>` of a local repository. */
  readonly repository = input.required<string>();

  protected readonly open = signal(false);
  protected readonly list = new PagedResource<FileLink>((l) => l.id);
  /** The repository whose links the list holds; another one starts it anew. */
  private listed: string | null = null;
  /** An act or **Load more** runs: a list read again after an act must not meet a page that still loads. */
  protected readonly busy = computed(() => this.acts.acting() !== null || (this.list.loaded() && this.list.loading()));
  private readonly refreshing = live({
    reload: () => (this.list.loaded() || !this.list.error() ? this.list.refresh() : this.list.reload()),
    every: () => LIVE_SLOW_MS,
    when: () => this.open(),
  });

  constructor() {
    effect(() => {
      const repository = this.repository();
      if (!this.open()) return;
      untracked(() => {
        // Opened again, the list reads itself anew as any view shown again (`live`).
        if (this.listed === repository) return;
        this.listed = repository;
        this.acts.shown.set(null);
        this.acts.failure.set(null);
        void this.list.start((cursor, limit) => this.api.list(repository, null, cursor, limit));
      });
    });
  }

  protected async show(l: FileLink): Promise<void> {
    if (!this.busy()) await this.acts.show(this.repository(), l);
  }

  protected async revoke(l: FileLink): Promise<void> {
    if (!this.busy()) await this.acts.revoke(this.repository(), l, fileWords(l.path), () => this.refreshing.now());
  }
}
