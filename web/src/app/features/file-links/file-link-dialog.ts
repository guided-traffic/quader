import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { DecimalPipe } from '@angular/common';
import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { AgentForms, noteFill, rowConfirmation } from '../../shared/agent-fill';
import { FileLink, FileLinksApi, RevealedFileLink } from '../../api/file-links-api';
import { ApiError } from '../../api/problem';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { AddressField } from '../../shared/address-field';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { PagedResource, asApiError } from '../../shared/paged-resource';
import { personName } from '../../shared/person-name';
import { Busy } from '../../shared/ui/busy';
import { DIALOG_DATA, DialogClose, DialogTitle } from '../../shared/ui/dialog';
import { Loading } from '../../shared/ui/loading';
import { TimeAgo } from '../../shared/ui/time-ago';
import { DESTINATIONS, RepositoryDestinations } from '../../views/packages/destinations';
import { LinkAddress, linkAddresses, linkLive, linkShowable, linkStateReason, linkStateWord } from './file-link-model';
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
  imports: [AddressField, Busy, CdkMenu, CdkMenuItem, CdkMenuTrigger, DecimalPipe, DialogClose, DialogTitle, ErrorNotice, Loading, TimeAgo],
  template: `
    <h2 quaderDialogTitle data-agent-form="createFileLink">
      <ng-container i18n="@@file-links.title">Share <span translate="no">{{ name }}</span> by link</ng-container>
    </h2>
    <div class="dialog-body">
      <p class="lead" i18n="@@file-links.lead">
        A link opens this file to whoever holds it, without signing in, until you revoke it or the file is deleted. Anyone you send it
        to can pass it on.
      </p>
      @if (shown(); as s) {
        <section class="link-shown" aria-labelledby="link-shown-heading" data-testid="link-shown">
          <h3 id="link-shown-heading">
            @if (s.created) {
              <ng-container i18n="@@file-links.created">New link</ng-container>
            } @else {
              <ng-container i18n="@@file-links.shown">Link <span translate="no">{{ s.link.hint }}…</span></ng-container>
            }
          </h3>
          @for (a of s.addresses; track a.url) {
            <div class="address">
              <span class="field-label">{{ a.label }}</span>
              <quader-address-field [value]="a.url" [label]="a.label" [copyLabel]="copyLabel(a)" />
            </div>
          }
        </section>
      }
      @if (failure(); as f) {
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
              <li class="link-row" [class.ended]="!live(l)">
                <div class="link-main">
                  <code class="hint" translate="no">{{ l.hint }}…</code>&ngsp;<span
                    class="badge"
                    [class.ok]="l.state === 'active'"
                    [class.warn]="l.state === 'creatorWithoutAccess'"
                    >{{ stateWord(l.state) }}</span
                  >
                </div>
                <div class="link-facts muted">
                  <span
                    ><ng-container i18n="@@file-links.created-at">Created</ng-container>&ngsp;<quader-time-ago [at]="l.createdAt" />@if (l.createdBy) {
                      &ngsp;<ng-container i18n="@@file-links.by">by</ng-container>&ngsp;<span translate="no" [attr.title]="l.createdBy">{{ person(l.createdBy) }}</span>
                    }</span
                  >
                  <span i18n="@@file-links.downloads">{l.downloads, plural, =0 {Not used yet} =1 {1&nbsp;download} other {{{ l.downloads }}&nbsp;downloads}}</span>
                  @if (l.lastUsedAt; as at) {
                    <span><ng-container i18n="@@file-links.last-used">last</ng-container>&ngsp;<quader-time-ago [at]="at" /></span>
                  }
                  @if (l.revokedAt; as at) {
                    <span
                      >{{ endedWord(l) }}&ngsp;<quader-time-ago [at]="at" />@if (l.revokedBy) {
                        &ngsp;<ng-container i18n="@@file-links.by">by</ng-container>&ngsp;<span translate="no" [attr.title]="l.revokedBy">{{ person(l.revokedBy) }}</span>
                      }</span
                    >
                  }
                </div>
                @if (reason(l.state); as why) {
                  <p class="link-reason" data-testid="link-reason">{{ why }}</p>
                }
                @if (live(l)) {
                  <!-- The frequent act stands on its own, the rare and final one behind the row's menu (R-UI-163); only the link's
                       creator is shown it again (Q-UI-1866). -->
                  <div class="link-acts">
                    @if (showable(l)) {
                      <button class="btn btn-default btn-sm" type="button" [disabled]="busy()" [quaderBusy]="acting() === l.id + ':show'" (click)="show(l)">
                        <ng-container i18n="@@file-links.show">Show link</ng-container>
                      </button>
                    }
                    <button
                      class="btn btn-tertiary btn-icon btn-sm"
                      type="button"
                      [disabled]="busy()"
                      [quaderBusy]="acting() === l.id + ':revoke'"
                      [attr.aria-label]="moreLabel(l)"
                      [cdkMenuTriggerFor]="linkMenu"
                    >
                      <span class="material-icons" aria-hidden="true">more_vert</span>
                    </button>
                    <ng-template #linkMenu>
                      <div class="menu" cdkMenu>
                        <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="revoke(l)" i18n="@@file-links.revoke"
                          >Revoke</button>
                      </div>
                    </ng-template>
                  </div>
                }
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
    .link-shown {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      margin-block-end: var(--quader-space-4);
      padding: var(--quader-space-3);
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-m);
    }
    .address {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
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
    /* A link on two lines: its hint and state with its acts at the line's end, then who made it, its use and its end. */
    .link-row {
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      gap: var(--quader-space-1) var(--quader-space-3);
      align-items: center;
      padding-block: var(--quader-space-2);
      border-block-start: 1px solid var(--quader-border);
    }
    .link-main {
      grid-row: 1;
    }
    /* The monospace hint does not make its line taller than the row's text: the state's badge is centred on that line (R-UI-175). */
    .hint {
      line-height: 1;
    }
    .link-acts {
      grid-row: 1;
      grid-column: 2;
      display: flex;
      align-items: center;
      gap: var(--quader-space-2);
    }
    .link-facts {
      grid-row: 2;
      grid-column: 1 / -1;
      display: flex;
      flex-wrap: wrap;
      gap: 0 var(--quader-space-3);
      font-size: var(--quader-text-muted-size);
    }
    /* Why a paused link opens nothing: at the facts' size, in the text's colour, since it is what the row says. */
    .link-reason {
      grid-row: 3;
      grid-column: 1 / -1;
      margin: 0;
      font-size: var(--quader-text-muted-size);
    }
  `,
})
export class FileLinkDialog {
  protected readonly data = inject<FileLinkDialogData>(DIALOG_DATA);
  private readonly api = inject(FileLinksApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly destinationReads = inject(DESTINATIONS, { optional: true });

  protected readonly name = fileTitle(this.data.path, this.data.label);
  protected readonly list = new PagedResource<FileLink>((l) => l.id);
  /** The number of the file's links as the last page says it. */
  protected readonly total = signal(0);
  protected readonly failure = signal<ApiError | null>(null);
  /** The link shown with its addresses: the one just created, or one shown again. */
  protected readonly shown = signal<{ readonly link: RevealedFileLink; readonly addresses: readonly LinkAddress[]; readonly created: boolean } | null>(null);
  protected readonly creating = signal(false);
  /** The act that runs on a row: `<id>:show` or `<id>:revoke`. */
  protected readonly acting = signal<string | null>(null);
  /** An act or **Load more** runs: a list read again after an act must not meet a page that still loads. */
  protected readonly busy = computed(() => this.creating() || this.acting() !== null || (this.list.loaded() && this.list.loading()));
  private destinations: Promise<RepositoryDestinations | null> | null = null;
  /**
   * The downloads and the last use change by others' downloads while the dialog is open: the pages shown are read again, and a list that
   * could not be read at first is asked for again (R-UI-213).
   */
  private readonly refreshing = live({
    reload: () => (this.list.loaded() || !this.list.error() ? this.list.refresh() : this.list.reload()),
    every: () => LIVE_SLOW_MS,
  });

  protected readonly stateWord = linkStateWord;
  protected readonly reason = linkStateReason;
  protected readonly live = linkLive;
  protected readonly showable = linkShowable;
  protected readonly person = personName;

  constructor() {
    // A link is made for the dialog's file and has nothing to fill; a revoke is asked from the link's row (R-AGENT-011).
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
    forms.registerOpener('revokeFileLink', () => rowConfirmation('link'), destroyed);
    void this.list.start(async (cursor, limit) => {
      const page = await this.api.list(this.data.repository, this.data.path, cursor, limit);
      this.total.set(page.total ?? 0);
      return page;
    });
  }

  protected moreLabel(l: FileLink): string {
    return $localize`:@@file-links.more:More actions for the link ${l.hint}:hint:…`;
  }

  protected copyLabel(a: LinkAddress): string {
    return $localize`:@@file-links.copy:Copy the link at ${a.label}:where:`;
  }

  protected endedWord(l: FileLink): string {
    return l.state === 'fileDeleted'
      ? $localize`:@@file-links.ended.file-deleted:File deleted`
      : $localize`:@@file-links.ended.revoked:Revoked`;
  }

  /** Reads the list again after the person's act: the pages shown in place, or from its start where none has arrived yet. */
  private reread(): Promise<void> {
    return this.list.loaded() ? this.refreshing.now() : this.list.reload();
  }

  protected async create(): Promise<void> {
    if (this.busy()) return;
    this.creating.set(true);
    this.failure.set(null);
    try {
      const link = await this.api.create(this.data.repository, this.data.path);
      this.shown.set({ link, addresses: await this.addresses(link), created: true });
      this.notifier.status($localize`:@@file-links.created-status:A link to ${this.name}:name: was created.`);
      await this.reread();
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.creating.set(false);
    }
  }

  protected async show(l: FileLink): Promise<void> {
    if (this.busy()) return;
    this.acting.set(`${l.id}:show`);
    this.failure.set(null);
    try {
      const link = await this.api.reveal(this.data.repository, l.id);
      this.shown.set({ link, addresses: await this.addresses(link), created: false });
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.acting.set(null);
    }
  }

  protected async revoke(l: FileLink): Promise<void> {
    if (this.busy()) return;
    const ok = await this.confirm.ask({
      agentForm: 'revokeFileLink',
      title: $localize`:@@file-links.revoke.title:Revoke the link ${l.hint}:hint:…?`,
      lines: [
        $localize`:@@file-links.revoke.line:Whoever holds the link can no longer download ${this.name}:name:, here and through every Bastion within seconds. A revoked link cannot be used again; create a new one to share the file again.`,
      ],
      confirmLabel: $localize`:@@file-links.revoke.confirm:Revoke link`,
    });
    if (!ok) return;
    this.acting.set(`${l.id}:revoke`);
    this.failure.set(null);
    try {
      await this.api.revoke(this.data.repository, l.id);
      if (this.shown()?.link.id === l.id) this.shown.set(null);
      this.notifier.status($localize`:@@file-links.revoked-status:The link ${l.hint}:hint:… was revoked.`);
      await this.reread();
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.acting.set(null);
    }
  }

  /** The addresses of a live link: the repository's destinations are read once per dialog; a failed read leaves this installation's. */
  private async addresses(link: RevealedFileLink): Promise<readonly LinkAddress[]> {
    this.destinations ??= this.destinationReads ? this.destinationReads.of(this.data.repository).catch(() => null) : Promise.resolve(null);
    return linkAddresses(link, await this.destinations);
  }
}
