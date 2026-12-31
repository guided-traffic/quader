import { DecimalPipe } from '@angular/common';
import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { AgentForms, noteFill } from '../../shared/agent-fill';
import { FileLink, FileLinksApi } from '../../api/file-links-api';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { ErrorNotice } from '../../shared/error-notice';
import { PagedResource, asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DIALOG_DATA, DialogClose, DialogTitle } from '../../shared/ui/dialog';
import { Loading } from '../../shared/ui/loading';
import { FileLinkActs } from './file-link-acts';
import { FileLinkRow } from './file-link-row';
import { FileLinkShown } from './file-link-shown';
import { fileTitle } from '../../shared/blob-name';

export interface FileLinkDialogData {
  /** The qualified name of the repository that holds the file. */
  readonly repository: string;
  /** The file's path in that repository. */
  readonly path: string;
  /** What names the file where its upstream names it by a content address (Q-UI-2625). */
  readonly label?: string;
}

/**
 * **Share by link** of one stored file (R-UI-278, R-API-088, storage.md R-STOR-112): **Create link** makes a link that opens the file to
 * whoever holds it, without signing in, until it is revoked or the file is deleted; the link is shown at once with the copy button for
 * each address it works at (every deployment of a Bastion that distributes the repository first, then this installation, bastion.md
 * R-BAS-139). Below, the file's links a page at a time with **Load more** and their number, those nobody ended first as the API orders
 * them: each with its hint, who made it when, how often and when it was last used, and its state; a link whose creator can no longer
 * download or publish it is paused with the sentence why (Q-UI-1865). The caller's own live link is shown again
 * with **Show link**; every live link, the caller's or another's, is revoked with **Revoke** after the product's confirmation (Q-UI-1866).
 * The list reads itself again while the dialog is open, so a count that changes by others' downloads changes here (R-UI-213).
 */
@Component({
  selector: 'quader-file-link-dialog',
  imports: [Busy, DecimalPipe, DialogClose, DialogTitle, ErrorNotice, FileLinkRow, FileLinkShown, Loading],
  providers: [FileLinkActs],
  template: `
    <h2 quaderDialogTitle data-agent-form="createFileLink">
      <ng-container i18n="@@file-links.title">Share <span translate="no">{{ name }}</span> by link</ng-container>
    </h2>
    <div class="dialog-body">
      <p class="lead" i18n="@@file-links.lead">
        A link opens this file to whoever holds it, without signing in, until you revoke it or the file is deleted. Anyone you send it
        to can pass it on.
      </p>
      @if (acts.shown(); as s) {
        <quader-file-link-shown class="shown" [shown]="s" />
      }
      @if (acts.failure(); as f) {
        <quader-error-notice [error]="f" />
      }
      <div class="links-head">
        <div class="links-title">
          <h3 i18n="@@file-links.list">Links to this file</h3>
          @if (list.items().length > 0) {
            <span class="muted" data-testid="links-count">
              @if (list.hasMore()) {
                <ng-container i18n="@@file-links.count.partial">Showing {{ list.items().length | number }} of {{ total() | number }}&nbsp;links.</ng-container>
              } @else {
                <ng-container i18n="@@file-links.count">{total(), plural, =1 {1&nbsp;link} other {{{ total() | number }}&nbsp;links}}</ng-container>
              }
            </span>
          }
        </div>
        <button class="btn btn-confirm" type="button" data-testid="link-create" [disabled]="busy()" [quaderBusy]="creating()" (click)="create()">
          <span class="material-icons" aria-hidden="true">add_link</span>
          <ng-container i18n="@@file-links.create">Create link</ng-container>
        </button>
      </div>
      @if (!list.loaded()) {
        @if (list.error(); as f) {
          <quader-error-notice [error]="f" (retry)="list.reload()" />
        } @else {
          <quader-loading i18n="@@file-links.loading">Loading the links of the file.</quader-loading>
        }
      } @else {
        @if (list.items().length === 0) {
          <p class="muted" data-testid="links-none" i18n="@@file-links.none">No link opens this file yet.</p>
        } @else {
          <ul class="links" data-testid="links">
            @for (l of list.items(); track l.id) {
              <li>
                <quader-file-link-row [link]="l" [busy]="busy()" [acting]="acts.actingOn(l.id)" (show)="show(l)" (revoke)="revoke(l)" />
              </li>
            }
          </ul>
        }
        @if (list.error(); as f) {
          <quader-error-notice [error]="f" (retry)="list.more()" />
        } @else if (list.hasMore()) {
          <p class="links-more">
            <button
              class="btn btn-default"
              type="button"
              data-testid="links-more"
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
    </div>
    <div class="dialog-actions">
      <button class="btn btn-default" type="button" quaderDialogClose i18n="@@file-links.close">Close</button>
    </div>
  `,
  styles: `
    /* A file's name is one long word: it breaks rather than widen the dialog. */
    h2 {
      overflow-wrap: anywhere;
    }
    h3 {
      margin: 0;
      font: var(--quader-type-title-small);
    }
    .lead {
      margin-block: 0 var(--quader-space-3);
    }
    .shown {
      margin-block-end: var(--quader-space-4);
    }
    /* On a narrow screen the number wraps below the heading and the button stays on the heading's line (R-UI-175): the title's first
       line is padded to the button's 32 px. */
    .links-head {
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      gap: var(--quader-space-2);
      margin-block: var(--quader-space-2);
    }
    .links-title {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: 0 var(--quader-space-2);
      min-width: 0;
      padding-block: calc((32px - 1lh) / 2);
    }
    .links-head .btn {
      flex: none;
    }
    .links-more {
      margin-block: var(--quader-space-3) 0;
    }
    .links {
      list-style: none;
      margin: 0;
      padding: 0;
    }
  `,
})
export class FileLinkDialog {
  protected readonly data = inject<FileLinkDialogData>(DIALOG_DATA);
  private readonly api = inject(FileLinksApi);
  private readonly notifier = inject(Notifier);
  protected readonly acts = inject(FileLinkActs);

  protected readonly name = fileTitle(this.data.path, this.data.label);
  protected readonly list = new PagedResource<FileLink>((l) => l.id);
  /** The number of the file's links as the last page says it. */
  protected readonly total = signal(0);
  protected readonly creating = signal(false);
  /** An act or **Load more** runs: a list read again after an act must not meet a page that still loads. */
  protected readonly busy = computed(() => this.creating() || this.acts.acting() !== null || (this.list.loaded() && this.list.loading()));
  /**
   * The downloads and the last use change by others' downloads while the dialog is open: the pages shown are read again, and a list that
   * could not be read at first is asked for again (R-UI-213).
   */
  private readonly refreshing = live({
    reload: () => (this.list.loaded() || !this.list.error() ? this.list.refresh() : this.list.reload()),
    every: () => LIVE_SLOW_MS,
  });

  constructor() {
    // A link is made for the dialog's file and has nothing to fill (R-AGENT-011).
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.register(
      {
        form: 'createFileLink',
        values: () => ({ path: this.data.path }),
        fill: noteFill(
          `The dialog makes links to the file it opened for, ${this.data.path}, and has nothing to fill: the user presses Create link.`,
          'The dialog makes links to the file it opened for.',
        ),
      },
      destroyed,
    );
    void this.list.start(async (cursor, limit) => {
      const page = await this.api.list(this.data.repository, this.data.path, cursor, limit);
      this.total.set(page.total ?? 0);
      return page;
    });
  }

  /** Reads the list again after the person's act: the pages shown in place, or from its start where none has arrived yet. */
  private reread(): Promise<void> {
    return this.list.loaded() ? this.refreshing.now() : this.list.reload();
  }

  protected async create(): Promise<void> {
    if (this.busy()) return;
    this.creating.set(true);
    this.acts.failure.set(null);
    try {
      const link = await this.api.create(this.data.repository, this.data.path);
      await this.acts.present(this.data.repository, link, true);
      this.notifier.status($localize`:@@file-links.created-status:A link to ${this.name}:name: was created.`);
      await this.reread();
    } catch (e) {
      this.acts.failure.set(asApiError(e));
    } finally {
      this.creating.set(false);
    }
  }

  protected async show(l: FileLink): Promise<void> {
    if (!this.busy()) await this.acts.show(this.data.repository, l);
  }

  protected async revoke(l: FileLink): Promise<void> {
    if (!this.busy()) await this.acts.revoke(this.data.repository, l, this.name, () => this.reread());
  }
}
